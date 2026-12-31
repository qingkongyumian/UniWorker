package handler_test

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"uniworker/internal/auth"
)

func TestEmployeeMemoryEndpoints(t *testing.T) {
	srv, _, secret := newStrictTestServer(t)
	dir := t.TempDir()
	srv.Cfg.EmployeesDir = dir
	router := srv.Router()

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
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s expected %d got %d: %s", method, path, want, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}

	if got := call(admin, "GET", "/employees/se-001/memory", "", 200); !strings.Contains(got, `"bytes":0`) {
		t.Fatalf("missing memory must read as empty, got %s", got)
	}
	call(user, "PUT", "/employees/se-001/memory", `{"body":"x"}`, 403)

	const body = "- 销售额口径排除内部测试单"
	call(admin, "PUT", "/employees/se-001/memory", `{"body":"`+body+`"}`, 200)
	raw, err := os.ReadFile(filepath.Join(dir, "se-001", "memory.md"))
	if err != nil || string(raw) != body {
		t.Fatalf("memory not written to disk: %v %q", err, raw)
	}
	if got := call(admin, "GET", "/employees/se-001/memory", "", 200); !strings.Contains(got, body) {
		t.Fatalf("memory not returned: %s", got)
	}

	call(admin, "PUT", "/employees/se-001/memory", `{"body":"`+strings.Repeat("记", 9000)+`"}`, 400)
	call(admin, "PUT", "/employees/se-999/memory", `{"body":"x"}`, 404)

	audit := call(admin, "GET", "/audit?paged=1&resourceType=employee&resourceId=se-001", "", 200)
	if !strings.Contains(audit, "employee.memory.updated") || !strings.Contains(audit, "bytes=") {
		t.Fatalf("audit must record the memory update with its size: %s", audit)
	}
	if strings.Contains(audit, body) {
		t.Fatalf("audit must not contain the memory content: %s", audit)
	}
}
