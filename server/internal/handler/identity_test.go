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

func TestChannelAcceptsEmployeeLocator(t *testing.T) {
	srv, store, secret := newStrictTestServer(t)
	router := srv.Router()
	ctx := t.Context()
	if err := store.BackfillIdentities(ctx, "hz-01"); err != nil {
		t.Fatal(err)
	}
	res, err := store.ResolveLocator(ctx, "hz-01", "SE-001")
	if err != nil {
		t.Fatal(err)
	}
	host, err := store.ResolveLocator(ctx, "hz-01", "uw://hz-01/host/"+firstHostHandle(t, store))
	if err != nil {
		t.Fatal(err)
	}
	tok, err := auth.IssueToken(secret, auth.Principal{UserID: "u-admin", Role: "admin"}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	create := func(name, employeeID string, want int) string {
		t.Helper()
		body := `{"channel":"feishu","name":"` + name + `","appOrBotId":"cli_` + name + `","defaultEmployeeId":"` + employeeID + `"}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/channels", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("X-Factory-ID", "hz-01")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("POST /channels (%s) expected %d got %d: %s", name, want, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}

	// legacy id 原样写入
	if body := create("legacy", "se-001", 201); !strings.Contains(body, `"defaultEmployeeId":"se-001"`) {
		t.Fatalf("legacy id 必须原样写入: %s", body)
	}
	// 路径定位符与 ID 定位符都要解析成 legacy id
	if body := create("path", res.PathForm, 201); !strings.Contains(body, `"defaultEmployeeId":"se-001"`) {
		t.Fatalf("路径定位符必须解析成 legacy id: %s", body)
	}
	if body := create("idform", res.IDForm, 201); !strings.Contains(body, `"defaultEmployeeId":"se-001"`) {
		t.Fatalf("ID 定位符必须解析成 legacy id: %s", body)
	}
	// 类型不符与解析不到都必须拒绝
	create("wrongtype", host.PathForm, 400)
	create("unknown", "uw:hz-01:employee:0193f6a2-7c1e-7b3a-9d41-5e8f0a2b6c17", 400)
}

func firstHostHandle(t *testing.T, store *db.Store) string {
	t.Helper()
	rows, err := store.DB.QueryContext(t.Context(), `SELECT handle FROM resource_uids WHERE type='host' ORDER BY id LIMIT 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var h string
	if !rows.Next() {
		t.Fatal("没有可用的电脑标识")
	}
	if err := rows.Scan(&h); err != nil {
		t.Fatal(err)
	}
	return h
}
