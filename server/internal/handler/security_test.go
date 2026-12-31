package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"uniworker/internal/auth"
	"uniworker/internal/channel"
	"uniworker/internal/config"
	"uniworker/internal/daemonws"
	"uniworker/internal/db"
	"uniworker/internal/handler"
	"uniworker/internal/runtime"
)

func newStrictTestServer(t *testing.T) (*handler.Server, *db.Store, string) {
	t.Helper()
	dsn := filepath.Join(t.TempDir(), "test.db")
	store, err := db.Open("sqlite", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	ctx := context.Background()
	if err := store.Seed(ctx, "../../../employees"); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := store.SeedFactories(ctx); err != nil {
		t.Fatalf("seed factories: %v", err)
	}
	if err := store.SyncStrictAuthPasswords(ctx, true, false, "StrongTestPass!2026"); err != nil {
		t.Fatalf("sync strict passwords: %v", err)
	}
	secret := strings.Repeat("a", 48)
	cfg := &config.Config{
		Addr:              ":0",
		DBDriver:          "sqlite",
		DBDSN:             dsn,
		JWTSecret:         secret,
		EmployeesDir:      "../../../employees",
		SkillsDir:         "../../../skills",
		PublicURL:         "http://192.0.2.1",
		AuthStrict:        true,
		AllowDemoSSO:      false,
		SeedDemoPasswords: false,
		AllowPrivateProbe: false,
	}
	bus := runtime.NewEventBus()
	eng := runtime.NewEngine(cfg, store, bus)
	srv := &handler.Server{
		Cfg:      cfg,
		Store:    store,
		Engine:   eng,
		Bus:      bus,
		IMRouter: channel.NewRouter(store, eng),
		Daemon:   daemonws.NewHub(store),
	}
	return srv, store, secret
}

func TestStrictModeBlocksSSODemo(t *testing.T) {
	srv, _, _ := newStrictTestServer(t)
	ts := srv.Router()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/sso-demo", strings.NewReader(`{"provider":"feishu"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	ts.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for disabled sso-demo, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestStrictModeProtectsMCPGatewayAndMetrics(t *testing.T) {
	srv, _, secret := newStrictTestServer(t)
	ts := srv.Router()

	for _, ep := range []struct{ method, path string }{
		{http.MethodPost, "/mcp/agent"},
		{http.MethodGet, "/metrics"},
		{http.MethodGet, "/api/v1/employees"},
	} {
		req := httptest.NewRequest(ep.method, ep.path, nil)
		rec := httptest.NewRecorder()
		ts.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s without token: expected 401, got %d", ep.method, ep.path, rec.Code)
		}
	}

	tok, err := auth.IssueToken(secret, auth.Principal{
		UserID: "u-admin", Username: "admin", DisplayName: "Admin", Role: "admin", Status: "active",
	}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	ts.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /metrics with JWT: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("missing nosniff header")
	}
	if rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("missing X-Frame-Options: DENY header")
	}
}

func TestSQLReadOnlyWhitelistBlocksSystemTables(t *testing.T) {
	_, store, _ := newStrictTestServer(t)
	ctx := context.Background()

	blocked := []string{
		"SELECT * FROM users",
		"SELECT password_hash FROM users LIMIT 10",
		"SELECT * FROM settings",
		"SELECT name FROM sqlite_master WHERE type='table'",
		"SELECT * FROM runner_enroll_tokens",
		"SELECT * FROM dwd_contract_signed UNION SELECT * FROM users",
	}
	for _, q := range blocked {
		if _, _, _, err := store.RunReadOnlySQL(ctx, q); err == nil {
			t.Fatalf("expected SQL to be blocked by allowlist: %s", q)
		}
	}

	allowed := []string{
		"SELECT region_name, contract_amount FROM dwd_contract_signed",
		"WITH t AS (SELECT region_name FROM dwd_contract_signed) SELECT * FROM t",
		"SELECT c.region_name, p.paid_amount FROM dwd_contract_signed c LEFT JOIN dwd_payment_receipt p ON c.contract_id = p.contract_id",
	}
	for _, q := range allowed {
		if _, _, _, err := store.RunReadOnlySQL(ctx, q); err != nil {
			t.Fatalf("expected analytics SQL to be allowed (%s), got err: %v", q, err)
		}
	}
}

func TestLoginRateLimiterAndDemoPasswordLockout(t *testing.T) {
	srv, _, _ := newStrictTestServer(t)
	ts := srv.Router()

	// Seeded non-admin account must NOT accept uniworker123 in strict mode
	body, _ := json.Marshal(map[string]string{"username": "songjia", "password": "uniworker123"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
	req.RemoteAddr = "203.0.113.10:12345"
	rec := httptest.NewRecorder()
	ts.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for locked demo user, got %d", rec.Code)
	}

	// Trigger 9 more failed attempts (total 10), then 11th must return 429
	for i := 0; i < 9; i++ {
		bad, _ := json.Marshal(map[string]string{"username": "admin", "password": "wrong-password"})
		r := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(bad))
		r.RemoteAddr = "203.0.113.10:12345"
		w := httptest.NewRecorder()
		ts.ServeHTTP(w, r)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: expected 401, got %d", i+2, w.Code)
		}
	}
	r := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"username":"admin","password":"StrongTestPass!2026"}`))
	r.RemoteAddr = "203.0.113.10:12345"
	w := httptest.NewRecorder()
	ts.ServeHTTP(w, r)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("attempt 11: expected 429 Too Many Requests, got %d", w.Code)
	}
}

func TestRBACBlocksNormalUserOnAdminAndApproverEndpoints(t *testing.T) {
	srv, _, secret := newStrictTestServer(t)
	ts := srv.Router()

	userTok, err := auth.IssueToken(secret, auth.Principal{
		UserID: "u-songjia", Username: "songjia", DisplayName: "宋佳", Role: "user", Status: "active",
	}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	checks := []struct {
		method, path, body string
	}{
		{http.MethodPut, "/api/v1/settings", `{"llmModel":"x"}`},
		{http.MethodPost, "/api/v1/approvals/ap-1/decision", `{"approve":true}`},
		{http.MethodPost, "/api/v1/factories/clone", `{"code":"X1","name":"X","region":"华东"}`},
		{http.MethodPatch, "/api/v1/guard/rules/r1/toggle", `{}`},
		{http.MethodPost, "/api/v1/channels", `{"channel":"feishu","name":"x"}`},
		{http.MethodPost, "/api/v1/connectors", `{"name":"evil","endpoint":"http://127.0.0.1:5001"}`},
		{http.MethodPost, "/api/v1/runners/rn-edge-prod/revoke", `{}`},
		{http.MethodPost, "/api/v1/employees", `{"name":"x","duty":"y"}`},
		{http.MethodPut, "/api/v1/employees/se-001/spec", `{"yamlSpec":"x"}`},
		{http.MethodPost, "/api/v1/runners/enroll-token", `{"networkZone":"dev"}`},
		{http.MethodGet, "/api/v1/audit", ``},
		{http.MethodPut, "/api/v1/branding", `{"orgName":"X"}`},
	}
	for _, c := range checks {
		req := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
		req.Header.Set("Authorization", "Bearer "+userTok)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		ts.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s %s as role=user: expected 403, got %d: %s", c.method, c.path, rec.Code, rec.Body.String())
		}
	}
}

func TestSSRFProtectionOnProbeConnector(t *testing.T) {
	srv, _, secret := newStrictTestServer(t)
	ts := srv.Router()

	adminTok, err := auth.IssueToken(secret, auth.Principal{
		UserID: "u-admin", Username: "admin", DisplayName: "Admin", Role: "admin", Status: "active",
	}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	badURLs := []string{
		"http://127.0.0.1:5001",
		"http://169.254.169.254/latest/meta-data/",
		"http://10.0.0.1:8080",
		"file:///etc/passwd",
	}
	for _, ep := range badURLs {
		cb, _ := json.Marshal(map[string]string{"name": "ssrf-test", "endpoint": ep})
		cr := httptest.NewRequest(http.MethodPost, "/api/v1/connectors", bytes.NewReader(cb))
		cr.Header.Set("Authorization", "Bearer "+adminTok)
		cr.Header.Set("Content-Type", "application/json")
		cw := httptest.NewRecorder()
		ts.ServeHTTP(cw, cr)
		if cw.Code != http.StatusCreated {
			t.Fatalf("create connector failed: %d %s", cw.Code, cw.Body.String())
		}
		var created struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(cw.Body.Bytes(), &created)

		pr := httptest.NewRequest(http.MethodPost, "/api/v1/connectors/"+created.ID+"/probe", nil)
		pr.Header.Set("Authorization", "Bearer "+adminTok)
		pw := httptest.NewRecorder()
		ts.ServeHTTP(pw, pr)
		if pw.Code != http.StatusForbidden {
			t.Fatalf("probe %s: expected 403 SSRF block, got %d: %s", ep, pw.Code, pw.Body.String())
		}
	}
}

func TestLiveSetupAndEnrollment(t *testing.T) {
	srv, store, secret := newStrictTestServer(t)
	srv.Cfg.LLMAPIKey = ""
	srv.Cfg.LLMBaseURL = ""
	ctx := context.Background()
	if _, err := srv.Engine.StartTask(ctx, "se-001", "", "check", "", auth.Principal{UserID: "u-admin"}); err == nil {
		t.Fatal("model missing, task should not execute")
	}
	var n int
	if err := store.DB.QueryRow("SELECT count(*) FROM task_runs").Scan(&n); err != nil || n != 0 {
		t.Fatalf("unexpected run %d %v", n, err)
	}
	token, err := auth.IssueToken(secret, auth.Principal{UserID: "u-admin", Username: "admin", Role: "admin", Status: "active"}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	router := srv.Router()
	for _, lease := range []int{0, 300} {
		body, _ := json.Marshal(map[string]any{"networkZone": "客户 VPN", "ttlSeconds": lease})
		req := httptest.NewRequest("POST", "/api/v1/runners/enroll-token", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		var r struct{ LinuxCommand, WinCommand, Token string }
		if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &r) != nil || r.Token == "" {
			t.Fatalf("bad token response %d", w.Code)
		}
		for script, cmd := range map[string]string{"agent.sh": r.LinuxCommand, "agent.ps1": r.WinCommand} {
			if !strings.Contains(cmd, script) || !strings.Contains(cmd, r.Token) || !strings.Contains(cmd, "'客户 VPN'") || strings.Contains(cmd, " -ttl ") != (lease > 0) {
				t.Fatalf("invalid %s lease=%d", script, lease)
			}
		}
	}
	req := httptest.NewRequest("POST", "/api/v1/channels/feishu/simulate", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != 404 {
		t.Fatalf("unexpected simulation endpoint status %d", w.Code)
	}
}

func TestSaveSettingsEncryptsAPIKeyAtRest(t *testing.T) {
	srv, store, secret := newStrictTestServer(t)
	token, err := auth.IssueToken(secret, auth.Principal{UserID: "u-admin", Username: "admin", Role: "admin", Status: "active"}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	router := srv.Router()

	payload := `{"llmBaseUrl":"https://93.184.216.34/v1","llmModel":"deepseek-ai/DeepSeek-V3.2","llmApiKey":"sk-test-secret-999"}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/settings", strings.NewReader(payload))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("PUT /api/v1/settings expected 200, got %d: %s", w.Code, w.Body.String())
	}

	raw := store.GetSetting(context.Background(), "llm_api_key")
	if !strings.HasPrefix(raw, "enc:v1:") || strings.Contains(raw, "sk-test-secret-999") {
		t.Fatalf("expected encrypted api key in db, got %q", raw)
	}
	if got := store.GetSecretSetting(context.Background(), "llm_api_key"); got != "sk-test-secret-999" {
		t.Fatalf("expected decrypted api key, got %q", got)
	}

	greq := httptest.NewRequest(http.MethodGet, "/api/v1/settings", nil)
	greq.Header.Set("Authorization", "Bearer "+token)
	gw := httptest.NewRecorder()
	router.ServeHTTP(gw, greq)
	if gw.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/settings expected 200, got %d: %s", gw.Code, gw.Body.String())
	}
	if strings.Contains(gw.Body.String(), "sk-test-secret-999") {
		t.Fatalf("GET /api/v1/settings leaked api key: %s", gw.Body.String())
	}
	var resp struct {
		LLMKeySet   bool   `json:"llmKeySet"`
		RuntimeMode string `json:"runtimeMode"`
	}
	if err := json.Unmarshal(gw.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.LLMKeySet || resp.RuntimeMode != "openai_live" {
		t.Fatalf("unexpected settings response: %+v", resp)
	}
}

func TestAuditQueryFiltersAndPagination(t *testing.T) {
	srv, store, secret := newStrictTestServer(t)
	ctx := context.Background()
	store.AppendAudit(ctx, "u-admin", "管理员", "runner.policy", "runner", "rn-hz-dt-7035", "visibility=owner_only")
	store.AppendAudit(ctx, "u-admin", "管理员", "runner.mcp_call", "runner", "rn-wsl-local", "dbx.query ok=true")
	store.AppendAudit(ctx, "u-alice", "Alice", "employee.created", "employee", "SE-099", "数据分析师")
	store.AppendAudit(ctx, "u-admin", "管理员", "auth.login", "user", "u-admin", "ip=1.2.3.4")

	token, err := auth.IssueToken(secret, auth.Principal{UserID: "u-admin", Username: "admin", Role: "admin", Status: "active"}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	router := srv.Router()

	get := func(path string) db.AuditQueryResult {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d: %s", path, w.Code, w.Body.String())
		}
		var out db.AuditQueryResult
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	r1 := get("/api/v1/audit?paged=1&category=runner")
	if r1.Total != 2 || len(r1.Items) != 2 {
		t.Fatalf("category=runner expected 2, got total=%d len=%d", r1.Total, len(r1.Items))
	}

	r2 := get("/api/v1/audit?paged=1&resourceId=rn-hz-dt-7035")
	if r2.Total != 1 || r2.Items[0].Action != "runner.policy" {
		t.Fatalf("resourceId filter unexpected: %+v", r2)
	}

	r3 := get("/api/v1/audit?paged=1&q=" + url.QueryEscape("数据分析师"))
	if r3.Total != 1 || r3.Items[0].ActorName != "Alice" {
		t.Fatalf("keyword filter unexpected: %+v", r3)
	}

	r4 := get("/api/v1/audit?paged=1&category=runner,employee&page=1&pageSize=2")
	if r4.Total != 3 || len(r4.Items) != 2 || r4.Page != 1 || r4.PageSize != 2 {
		t.Fatalf("multi-category pagination p1 unexpected: total=%d len=%d", r4.Total, len(r4.Items))
	}
	r5 := get("/api/v1/audit?paged=1&category=runner,employee&page=2&pageSize=2")
	if r5.Total != 3 || len(r5.Items) != 1 || r5.Page != 2 {
		t.Fatalf("multi-category pagination p2 unexpected: total=%d len=%d", r5.Total, len(r5.Items))
	}
}

func TestPasswordChangeAndLogoutImmediatelyRevokeJWT(t *testing.T) {
	srv, _, _ := newStrictTestServer(t)
	router := srv.Router()

	login := func(pw string) string {
		t.Helper()
		b, _ := json.Marshal(map[string]string{"username": "admin", "password": pw})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(b))
		req.RemoteAddr = "198.51.100.10:5555"
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("login failed: %d %s", w.Code, w.Body.String())
		}
		var out struct{ Token string `json:"token"` }
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return out.Token
	}

	tok1 := login("StrongTestPass!2026")
	loReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	loReq.Header.Set("Authorization", "Bearer "+tok1)
	loW := httptest.NewRecorder()
	router.ServeHTTP(loW, loReq)
	if loW.Code != http.StatusOK {
		t.Fatalf("logout failed: %d", loW.Code)
	}
	meReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	meReq.Header.Set("Authorization", "Bearer "+tok1)
	meW := httptest.NewRecorder()
	router.ServeHTTP(meW, meReq)
	if meW.Code != http.StatusUnauthorized {
		t.Fatalf("logged-out token should return 401, got %d", meW.Code)
	}

	tok2 := login("StrongTestPass!2026")
	cpReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/change-password", strings.NewReader(`{"currentPassword":"StrongTestPass!2026","newPassword":"NewStrongPass!2027"}`))
	cpReq.Header.Set("Authorization", "Bearer "+tok2)
	cpReq.Header.Set("Content-Type", "application/json")
	cpW := httptest.NewRecorder()
	router.ServeHTTP(cpW, cpReq)
	if cpW.Code != http.StatusOK {
		t.Fatalf("change-password failed: %d %s", cpW.Code, cpW.Body.String())
	}
	meReq2 := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	meReq2.Header.Set("Authorization", "Bearer "+tok2)
	meW2 := httptest.NewRecorder()
	router.ServeHTTP(meW2, meReq2)
	if meW2.Code != http.StatusUnauthorized {
		t.Fatalf("pre-password-change token should return 401, got %d", meW2.Code)
	}
}

func TestUntrustedPublicXFFCannotBypassLoginRateLimit(t *testing.T) {
	srv, _, _ := newStrictTestServer(t)
	router := srv.Router()

	for i := 0; i < 10; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"username":"admin","password":"bad"}`))
		req.RemoteAddr = "198.51.100.77:4321"
		req.Header.Set("X-Forwarded-For", "203.0.113."+string(rune('1'+i)))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d expected 401, got %d", i+1, w.Code)
		}
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"username":"admin","password":"StrongTestPass!2026"}`))
	req.RemoteAddr = "198.51.100.77:4321"
	req.Header.Set("X-Forwarded-For", "203.0.113.250")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("spoofed XFF bypassed login rate limit: got %d", w.Code)
	}
}
