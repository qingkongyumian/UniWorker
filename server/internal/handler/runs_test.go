package handler_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"uniworker/internal/auth"
	"uniworker/internal/db"
)

func TestRunsEndpoints(t *testing.T) {
	srv, store, secret := newStrictTestServer(t)
	router := srv.Router()
	ctx := t.Context()

	if _, err := store.CreateTask(ctx, db.Task{ID: "run-task", EmployeeID: "se-001", RequesterID: "u-admin", Status: "done", Title: "执行记录验证", Prompt: "p"}); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateRun(ctx, db.TaskRun{ID: "run-1", TaskID: "run-task", EmployeeID: "se-001", Attempt: 1, Status: "done", Model: "m", StartedAt: "2026-01-01 10:00:00", FinishedAt: "2026-01-01 10:01:00"}); err != nil {
		t.Fatal(err)
	}
	if err := store.AppendTraceEvent(ctx, db.TraceEvent{RunID: "run-1", TaskID: "run-task", Name: "db_run_readonly_sql", Kind: "tool", Detail: "查询订单表"}); err != nil {
		t.Fatal(err)
	}

	token := func(id, role string) string {
		tok, err := auth.IssueToken(secret, auth.Principal{UserID: id, Role: role}, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	admin, other := token("u-admin", "admin"), token("u-songjia", "user")

	call := func(tok, path string, want int) string {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/v1"+path, nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("GET %s expected %d got %d: %s", path, want, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}

	body := call(admin, "/runs", 200)
	if !strings.Contains(body, "run-1") || !strings.Contains(body, "执行记录验证") {
		t.Fatalf("admin must see the run with its task title: %s", body)
	}
	if got := call(other, "/runs", 200); strings.Contains(got, "run-1") {
		t.Fatalf("other user must not see the run: %s", got)
	}
	call(other, "/runs/run-1", 404)

	detail := call(admin, "/runs/run-1", 200)
	if !strings.Contains(detail, "db_run_readonly_sql") || !strings.Contains(detail, "snapshot") {
		t.Fatalf("run detail must carry steps and snapshot: %s", detail)
	}

	call(admin, "/runs/nodes", 400)
	nodes := call(admin, "/runs/nodes?q=订单", 200)
	if !strings.Contains(nodes, "db_run_readonly_sql") {
		t.Fatalf("node search must find the node: %s", nodes)
	}
	if got := call(other, "/runs/nodes?q=订单", 200); strings.Contains(got, "db_run_readonly_sql") {
		t.Fatalf("other user must not see the node: %s", got)
	}
}
