package handler_test

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"uniworker/internal/auth"
	"uniworker/internal/db"
)

func TestAgentEndpoints(t *testing.T) {
	srv, store, secret := newStrictTestServer(t)
	router := srv.Router()
	ctx := t.Context()

	runners, err := store.ListRunners(ctx)
	if err != nil || len(runners) == 0 {
		t.Fatalf("需要至少一台电脑: %v", err)
	}
	runnerID := runners[0].ID
	if err := store.SyncRunnerAgents(ctx, runnerID, []db.RunnerAgentInstance{
		{AgentKey: "codex", Name: "Codex", Version: "1.2.0", Status: "online", Enabled: true},
	}); err != nil {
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
		req.Header.Set("X-Factory-ID", "hz-01")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s expected %d got %d: %s", method, path, want, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}

	if body := call(admin, "GET", "/agents", "", 200); !strings.Contains(body, "codex") {
		t.Fatalf("矩阵必须包含上报的实例: %s", body)
	}
	call(admin, "GET", "/runners/"+runnerID+"/agents", "", 200)
	call(admin, "GET", "/runners/missing/agents", "", 404)

	// 目录：读人人可，写仅管理员；写入后矩阵带出最新版本
	call(user, "POST", "/agents/catalog", `{"agentKey":"codex","latestVersion":"1.3.0"}`, 403)
	call(admin, "POST", "/agents/catalog", `{"agentKey":"codex","name":"Codex","latestVersion":"1.3.0","installHint":"npm i -g codex"}`, 200)
	if body := call(admin, "GET", "/agents", "", 200); !strings.Contains(body, "1.3.0") {
		t.Fatalf("矩阵必须带出目录的最新版本: %s", body)
	}

	// 服务端 Agent：登记仅管理员；沙箱目录必须落在白名单根内
	call(user, "POST", "/server-agents", `{"id":"sa-1","name":"x","binary":"echo"}`, 403)
	call(admin, "POST", "/server-agents", `{"id":"sa-1","name":"x","binary":"echo","sandboxDir":"/etc"}`, 400)
	srv.Cfg.AgentSandboxRoots = []string{"/srv/agents"}
	call(admin, "POST", "/server-agents", `{"id":"sa-1","name":"本机 echo","binary":"echo","sandboxDir":"/srv/agents/a"}`, 200)
	call(admin, "POST", "/server-agents", `{"id":"sa-2","name":"越界","binary":"echo","sandboxDir":"/srv/agents/../etc"}`, 400)

	// 读取不得回显任何密钥
	body := call(admin, "GET", "/server-agents", "", 200)
	if !strings.Contains(body, "keyConfigured") || strings.Contains(body, "llm_api_key") {
		t.Fatalf("不得回显密钥: %s", body)
	}

	call(admin, "POST", "/server-agents/sa-1/archive", "", 200)
	call(admin, "POST", "/server-agents/missing/archive", "", 404)
	call(admin, "POST", "/server-agents/sa-1/restore", "", 200)

	// 探活：只跑 --version，不注入任何凭证
	probe := call(admin, "POST", "/server-agents/sa-1/probe", "", 200)
	if !strings.Contains(probe, `"ok":true`) || !strings.Contains(probe, "echo") {
		t.Fatalf("探活应返回可执行文件路径: %s", probe)
	}
}
