package handler_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"uniworker/internal/auth"
)

func TestIdentityResolveEndpoint(t *testing.T) {
	srv, store, secret := newStrictTestServer(t)
	router := srv.Router()
	if err := store.BackfillIdentities(t.Context(), "hz-01"); err != nil {
		t.Fatal(err)
	}
	tok, err := auth.IssueToken(secret, auth.Principal{UserID: "u-admin", Role: "admin"}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	call := func(path string, want int) string {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/v1"+path, nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("X-Factory-ID", "hz-01")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("GET %s expected %d got %d: %s", path, want, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}

	call("/identity/resolve", 400)
	call("/identity/resolve?loc=uw://", 400)
	call("/identity/resolve?loc=0193f6a2-7c1e-7b3a-9d41-5e8f0a2b6c17", 404)

	body := call("/identity/resolve?loc=SE-001", 200)
	if !strings.Contains(body, `"type":"employee"`) || !strings.Contains(body, `"via":"code"`) {
		t.Fatalf("员工编号必须能解析: %s", body)
	}
	if !strings.Contains(body, `"idForm":"uw:hz-01:employee:`) || !strings.Contains(body, `"pathForm":"uw://hz-01/employee/`) {
		t.Fatalf("必须同时返回两种定位符: %s", body)
	}
}

func TestIdentityRulesAndDuplicates(t *testing.T) {
	srv, store, secret := newStrictTestServer(t)
	router := srv.Router()
	if err := store.BackfillIdentities(t.Context(), "hz-01"); err != nil {
		t.Fatal(err)
	}
	tok, err := auth.IssueToken(secret, auth.Principal{UserID: "u-admin", Role: "admin"}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	call := func(path string, want int) string {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/v1"+path, nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("X-Factory-ID", "hz-01")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("GET %s expected %d got %d: %s", path, want, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}

	rules := call("/identity/rules", 200)
	if !strings.Contains(rules, `"type":"employee"`) || !strings.Contains(rules, `"name":"unique"`) {
		t.Fatalf("规则必须来自 uwrn.Specs: %s", rules)
	}
	if !strings.Contains(rules, `"type":"mcp"`) || !strings.Contains(rules, `"parent":"host"`) {
		t.Fatalf("MCP 的作用域必须是所属电脑: %s", rules)
	}
	if dups := call("/identity/duplicates", 200); !strings.Contains(dups, `"groups"`) {
		t.Fatalf("重名体检必须返回 groups: %s", dups)
	}
}
