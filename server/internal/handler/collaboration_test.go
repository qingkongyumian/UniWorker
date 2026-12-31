package handler_test

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"uniworker/internal/auth"
	"uniworker/internal/db"
)

func TestPermissionBoundaries(t *testing.T) {
	srv, store, secret := newStrictTestServer(t)
	router := srv.Router()
	ctx := context.Background()
	task, err := store.CreateTask(ctx, db.Task{ID: "private-test", EmployeeID: "se-001", RequesterID: "u-admin", Status: "done", Prompt: "private-goal"})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Say(ctx, task.ID, "r", "assistant", "private-message"); err != nil {
		t.Fatal(err)
	}
	token := func(id, role string) string {
		tok, err := auth.IssueToken(secret, auth.Principal{UserID: id, Role: role}, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	admin, user := token("u-admin", "admin"), token("u-songjia", "user")
	call := func(tok, method, path, body string, want int) string {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s expected %d got %d", method, path, want, rec.Code)
		}
		return rec.Body.String()
	}
	if strings.Contains(call(user, "GET", "/search?q=private", "", 200), "private-message") || !strings.Contains(call(admin, "GET", "/search?q=private", "", 200), "private-message") {
		t.Fatal("search scope")
	}
	call(user, "GET", "/analytics", "", 200)
	call(admin, "PUT", "/resources", `{"key":"api:analytics","ids":[]}`, 200)
	call(user, "GET", "/analytics", "", 403)
	call(admin, "GET", "/analytics", "", 200)
	call(admin, "PUT", "/resources", `{"key":"api:work","ids":[]}`, 200)
	call(user, "GET", "/work", "", 200)
	call(user, "POST", "/work", "{}", 403)
	if strings.Contains(call(user, "GET", "/tasks", "", 200), "private-goal") {
		t.Fatal("task leak")
	}
	for _, p := range []string{"", "/messages", "/events"} {
		call(user, "GET", "/tasks/private-test"+p, "", 404)
	}
	for _, p := range []string{"/cancel", "/messages", "/handoff"} {
		call(user, "POST", "/tasks/private-test"+p, "{}", 404)
	}
	call(admin, "GET", "/tasks/private-test/messages", "", 200)
	for _, p := range []string{"/users", "/channels", "/connectors", "/audit", "/guard/rules"} {
		call(user, "GET", p, "", 403)
	}
	call(user, "PUT", "/resources", "{}", 403)
	call(admin, "PUT", "/resources", `{"key":"employee:se-001","ids":[]}`, 200)
	call(user, "GET", "/employees/se-001", "", 403)
	call(user, "POST", "/tasks", `{"employeeId":"se-001","prompt":"test"}`, 400)
	call(admin, "POST", "/users", `{"userId":"u-songjia","role":"approver","status":"active"}`, 200)
	call(user, "GET", "/tasks", "", 401)
	call(admin, "POST", "/users", `{"userId":"u-admin","role":"user","status":"disabled"}`, 400)
}
