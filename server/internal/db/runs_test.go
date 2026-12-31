package db

import (
	"path/filepath"
	"testing"

	"uniworker/internal/auth"
)

func TestListRunsAndSearchNodes(t *testing.T) {
	st, err := Open("sqlite", filepath.Join(t.TempDir(), "runs.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := t.Context()

	for _, tc := range []struct{ id, owner string }{{"t-1", "u-1"}, {"t-2", "u-2"}} {
		if _, err := st.CreateTask(ctx, Task{ID: tc.id, EmployeeID: "se-001", RequesterID: tc.owner, Status: "done", Title: "任务 " + tc.id, Prompt: "p"}); err != nil {
			t.Fatal(err)
		}
	}
	starts := []string{"2026-01-01 10:00:00", "2026-01-02 10:00:00", "2026-01-03 10:00:00"}
	for i, started := range starts {
		if err := st.CreateRun(ctx, TaskRun{ID: "run-" + string(rune('a'+i)), TaskID: "t-1", EmployeeID: "se-001", Attempt: i + 1, Status: "done", Model: "m", StartedAt: started, FinishedAt: started}); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.CreateRun(ctx, TaskRun{ID: "run-x", TaskID: "t-2", EmployeeID: "se-002", Attempt: 1, Status: "done", Model: "m", StartedAt: "2026-01-04 10:00:00", FinishedAt: "2026-01-04 10:00:00"}); err != nil {
		t.Fatal(err)
	}

	owner := auth.Principal{UserID: "u-1", Role: "user"}
	admin := auth.Principal{UserID: "u-admin", Role: "admin"}

	runs, err := st.ListRuns(ctx, owner, "", "", "", "", 0)
	if err != nil || len(runs) != 3 {
		t.Fatalf("owner must see only its own 3 runs: %d %v", len(runs), err)
	}
	if runs[0].ID != "run-c" {
		t.Fatalf("runs must be newest first, got %s", runs[0].ID)
	}
	if all, err := st.ListRuns(ctx, admin, "", "", "", "", 0); err != nil || len(all) != 4 {
		t.Fatalf("admin must see all 4 runs: %d %v", len(all), err)
	}

	page1, err := st.ListRuns(ctx, owner, "", "", "", "", 2)
	if err != nil || len(page1) != 2 {
		t.Fatalf("page1: %d %v", len(page1), err)
	}
	last := page1[len(page1)-1]
	page2, err := st.ListRuns(ctx, owner, "", "", last.StartedAt, last.ID, 2)
	if err != nil || len(page2) != 1 || page2[0].ID != "run-a" {
		t.Fatalf("page2 must continue after the cursor: %+v %v", page2, err)
	}

	if got, err := st.ListRuns(ctx, owner, "t-2", "", "", "", 0); err != nil || len(got) != 0 {
		t.Fatalf("owner must not see another task's runs: %+v %v", got, err)
	}

	if err := st.AppendTraceEvent(ctx, TraceEvent{RunID: "run-a", TaskID: "t-1", Name: "db_run_readonly_sql", Kind: "tool", Detail: "查询订单表", IO: `{"sql":"select 100% from orders"}`, CreatedAt: "2026-01-01 10:00:05"}); err != nil {
		t.Fatal(err)
	}
	if err := st.AppendTraceEvent(ctx, TraceEvent{RunID: "run-x", TaskID: "t-2", Name: "secret_step", Kind: "tool", Detail: "别人的节点", CreatedAt: "2026-01-04 10:00:05"}); err != nil {
		t.Fatal(err)
	}

	hits, err := st.SearchNodes(ctx, owner, "订单", "", "", 0)
	if err != nil || len(hits) != 1 || hits[0].Name != "db_run_readonly_sql" {
		t.Fatalf("owner search must find only its own node: %+v %v", hits, err)
	}
	if hits, err = st.SearchNodes(ctx, owner, "别人的节点", "", "", 0); err != nil || len(hits) != 0 {
		t.Fatalf("owner must not see another task's nodes: %+v %v", hits, err)
	}
	if hits, err = st.SearchNodes(ctx, owner, "100%", "", "", 0); err != nil || len(hits) != 1 {
		t.Fatalf("literal %% must match the IO payload: %+v %v", hits, err)
	}
	if hits, err = st.SearchNodes(ctx, owner, "%%", "", "", 0); err != nil || len(hits) != 0 {
		t.Fatalf("wildcards must be escaped, got %+v %v", hits, err)
	}
	if hits, err = st.SearchNodes(ctx, owner, "db_run", "llm", "", 0); err != nil || len(hits) != 0 {
		t.Fatalf("kind filter must apply: %+v %v", hits, err)
	}

	run, err := st.GetRun(ctx, owner, "run-a")
	if err != nil || run.TaskTitle != "任务 t-1" {
		t.Fatalf("get run: %+v %v", run, err)
	}
	if _, err = st.GetRun(ctx, owner, "run-x"); err == nil {
		t.Fatal("owner must not read another task's run")
	}
	steps, err := st.ListRunSteps(ctx, "run-a")
	if err != nil || len(steps) != 1 || steps[0].Name != "db_run_readonly_sql" {
		t.Fatalf("run steps: %+v %v", steps, err)
	}
}
