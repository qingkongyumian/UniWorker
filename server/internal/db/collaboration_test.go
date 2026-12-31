package db

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	"uniworker/internal/auth"
)

func TestConcurrentRetryAndPaging(t *testing.T) {
	s, err := Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	task, err := s.CreateTask(ctx, Task{EmployeeID: "emp", Status: "failed", Prompt: "first", CheckpointID: "before"})
	if err != nil {
		t.Fatal(err)
	}
	var wins atomic.Int32
	var wg sync.WaitGroup
	for _, id := range []string{"a", "b"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if s.BeginTurn(ctx, task, id, "model", id, "retry", "{}", false) == nil {
				wins.Add(1)
			}
		}()
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("expected one turn", wins.Load())
	}
	for i := 0; i < 24; i++ {
		if err = s.Say(ctx, task.ID, "r", "assistant", "text"); err != nil {
			t.Fatal(err)
		}
	}
	ms, err := s.Messages(ctx, task.ID, 0)
	if err != nil || len(ms) != 20 || ms[0].Seq != 26 {
		t.Fatal(err, len(ms))
	}
	earlier, err := s.Messages(ctx, task.ID, ms[19].Seq)
	if err != nil || len(earlier) != 6 || earlier[5].Body != "first" {
		t.Fatal("legacy task or page cursor", err)
	}
}

func TestInboxReadPositionIsPerUserAndMonotonic(t *testing.T) {
	s, err := Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	task, err := s.CreateTask(ctx, Task{EmployeeID: "emp", RequesterID: "self", Status: "done"})
	if err != nil {
		t.Fatal(err)
	}
	check := func(id string, want bool) {
		t.Helper()
		rows, err := s.TaskSummaries(ctx, auth.Principal{Role: "admin", UserID: id})
		if err != nil || len(rows) != 1 || rows[0].Unread != want {
			t.Fatal(id, err, rows)
		}
	}
	for i := 0; i < 2; i++ {
		if err = s.Say(ctx, task.ID, "r", "assistant", "answer"); err != nil {
			t.Fatal(err)
		}
	}
	check("self", true)
	for _, n := range []int{2, 1, 500} {
		if err = s.MarkSeen(ctx, task.ID, "self", n); err != nil {
			t.Fatal(err)
		}
	}
	check("self", false)
	check("other", true)
	if err = s.Say(ctx, task.ID, "r", "assistant", "more"); err != nil {
		t.Fatal(err)
	}
	check("self", true)
}

func TestDelegationAndDecisionRace(t *testing.T) {
	s, err := Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := t.Context()
	a, err := s.CreateApproval(ctx, ApprovalRecord{TaskID: "task", OriginalRequesterID: "u-requester"}, 120, 10)
	if err != nil {
		t.Fatal(err)
	}
	var wins atomic.Int32
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		if err := s.MarkApprovalReturnedOrDelegated(ctx, a.ID, "pending", "transfer", "new-reviewer", ""); err == nil {
			wins.Add(1)
		}
	}()
	go func() {
		defer wg.Done()
		if ok, err := s.DecideApprovalCAS(ctx, a.ID, "approved", "first", "yes", "", ""); err == nil && ok {
			wins.Add(1)
		}
	}()
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatalf("accepted %d concurrent changes", wins.Load())
	}
	if ok, err := s.DecideApprovalCAS(ctx, a.ID, "approved", "first", "", "", ""); err != nil || ok {
		t.Fatal("stale reviewer succeeded", err)
	}
}

func TestRetryDeliveryOnce(t *testing.T) {
	s, err := Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := t.Context()
	v := Plan{ID: "p", Due: 12, Owner: "u"}
	if s.CreatePlan(ctx, v, "") != nil || s.ClaimDelivery(ctx, v, "tick", 0) != nil {
		t.Fatal("claim failed")
	}
	if err := s.FinishDelivery(ctx, Delivery{Plan: v.ID, Key: "tick", Retryable: true, Outcome: "failed"}); err != nil {
		t.Fatal(err)
	}
	if s.RetryDelivery(ctx, v, "tick", "retry1") != nil || s.RetryDelivery(ctx, v, "tick", "retry2") == nil {
		t.Fatal("delivery replay")
	}
	if err := s.FinishDelivery(ctx, Delivery{Plan: v.ID, Key: "retry1", Outcome: "已派发", Task: "created"}); err != nil {
		t.Fatal(err)
	}
	if s.RetryDelivery(ctx, v, "retry1", "retry3") == nil {
		t.Fatal("replayed successful task")
	}
}

func TestPrivateChatIsolationAndLease(t *testing.T) {
	s, err := Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := t.Context()
	c := Chat{Employee: "e", Title: "classified"}
	lease, err := s.ClaimChat(ctx, "member", &c)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ClaimChat(ctx, "member", &c); err == nil {
		t.Fatal("concurrent turn")
	}
	if err = s.FinishChat(ctx, "member", c, lease, "question", Delivery{Result: "answer"}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ClaimChat(ctx, "member", &c); err == nil {
		t.Fatal("stale turn")
	}
	c.Version++
	if _, err = s.ClaimChat(ctx, "u-admin", &c); err == nil {
		t.Fatal("other user acquired lease")
	}
	if rows, err := s.ChatTurns(ctx, "u-admin", c.ID, 0); err != nil || len(rows) > 0 {
		t.Fatal("private answer visible", err)
	}
	if rows, err := s.ChatTurns(ctx, "member", c.ID, 0); err != nil || len(rows) != 1 || rows[0].Answer != "answer" {
		t.Fatal("missing answer", err)
	}
	if rows, err := s.SearchMessages(ctx, auth.Principal{Role: "admin"}, "answer"); err != nil || len(rows) != 0 {
		t.Fatal("private chat appeared in task search")
	}
	if rows, err := s.ListTasks(ctx); err != nil || len(rows) != 0 {
		t.Fatal("private chat started task")
	}
}

func TestArtifactHistory(t *testing.T) {
	s, err := Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := t.Context()
	task, err := s.CreateTask(ctx, Task{EmployeeID: "emp", Status: "done"})
	if err != nil {
		t.Fatal(err)
	}
	first, err := s.UpsertArtifact(ctx, ArtifactRecord{TaskID: task.ID, Payload: map[string]any{"markdown": "original"}})
	if err != nil {
		t.Fatal(err)
	}
	next, err := s.UpdateArtifactPayload(ctx, first.ID, "edit", map[string]any{"markdown": "edited"}, "person")
	if err != nil || next.Version != 2 || next.ID == first.ID {
		t.Fatal(err)
	}
	if _, err = s.UpdateArtifactPayload(ctx, first.ID, "stale", nil, "person"); err == nil {
		t.Fatal("stale edit")
	}
	v, err := s.UpsertArtifact(ctx, ArtifactRecord{TaskID: task.ID, Payload: map[string]any{"markdown": "new"}})
	if err != nil || v.Version != 3 {
		t.Fatal(err)
	}
	for n, want := range map[int]string{2: "original", 3: "edited"} {
		old, err := s.PreviousArtifact(ctx, task.ID, n)
		if err != nil || old.Payload["markdown"] != want {
			t.Fatal("history", err)
		}
	}
	if _, err = s.PreviousArtifact(ctx, "other", 3); err == nil {
		t.Fatal("cross task")
	}
}
