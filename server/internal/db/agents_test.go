package db

import (
	"path/filepath"
	"testing"
)

func agentTestStore(t *testing.T) (*Store, string) {
	t.Helper()
	st, err := Open("sqlite", filepath.Join(t.TempDir(), "agents.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := t.Context()
	if err := st.Seed(ctx, "../../../employees"); err != nil {
		t.Fatal(err)
	}
	if err := st.SeedFactories(ctx); err != nil {
		t.Fatal(err)
	}
	var runnerID string
	if err := st.queryRow(ctx, `SELECT id FROM runners LIMIT 1`).Scan(&runnerID); err != nil {
		t.Fatal(err)
	}
	return st, runnerID
}

func TestSyncRunnerAgents(t *testing.T) {
	st, runnerID := agentTestStore(t)
	ctx := t.Context()

	if err := st.SyncRunnerAgents(ctx, runnerID, []RunnerAgentInstance{
		{AgentKey: "codex", Name: "Codex", Version: "1.2.0", Status: "online", Enabled: true},
		{AgentKey: "claude", Name: "Claude", Handle: "claude-2", Version: "0.9", Status: "online", Enabled: true},
	}); err != nil {
		t.Fatal(err)
	}
	list, err := st.RunnerAgents(ctx, runnerID)
	if err != nil || len(list) != 2 {
		t.Fatalf("首次上报应有两台实例: %d %v", len(list), err)
	}

	// 目录给出最新版本后，落后版本算 drift
	if err := st.SaveAgentCatalog(ctx, AgentCatalogEntry{AgentKey: "codex", Name: "Codex", LatestVersion: "1.3.0", InstallHint: "npm i -g codex"}); err != nil {
		t.Fatal(err)
	}
	list, err = st.RunnerAgents(ctx, runnerID)
	if err != nil {
		t.Fatal(err)
	}
	byKey := map[string]RunnerAgentInstance{}
	for _, a := range list {
		byKey[a.AgentKey] = a
	}
	if byKey["codex"].LatestVersion != "1.3.0" || !byKey["codex"].Drift() {
		t.Fatalf("codex 应落后于目录版本: %+v", byKey["codex"])
	}
	if byKey["claude"].LatestVersion != "" || byKey["claude"].Drift() {
		t.Fatalf("没有目录条目时不应算 drift: %+v", byKey["claude"])
	}

	// 再次上报只带 codex：claude 标记缺失但不删除
	if err := st.SyncRunnerAgents(ctx, runnerID, []RunnerAgentInstance{
		{AgentKey: "codex", Name: "Codex", Version: "1.3.0", Status: "online", Enabled: true},
	}); err != nil {
		t.Fatal(err)
	}
	list, err = st.RunnerAgents(ctx, runnerID)
	if err != nil || len(list) != 2 {
		t.Fatalf("缺失的实例不应被删除: %d %v", len(list), err)
	}
	byKey = map[string]RunnerAgentInstance{}
	for _, a := range list {
		byKey[a.AgentKey] = a
	}
	if byKey["claude"].Enabled || byKey["claude"].Status != "missing" {
		t.Fatalf("缺失实例必须标记为 missing/disabled: %+v", byKey["claude"])
	}
	if byKey["codex"].Drift() {
		t.Fatalf("升级到目录版本后不应再算 drift: %+v", byKey["codex"])
	}

	matrix, err := st.AgentMatrix(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, row := range matrix {
		if row.RunnerID == runnerID {
			found = true
			if len(row.Instances) != 2 {
				t.Fatalf("矩阵行应带实例: %+v", row)
			}
		}
	}
	if !found {
		t.Fatal("矩阵必须包含上报过的电脑")
	}

	if err := st.SyncRunnerAgents(ctx, runnerID, []RunnerAgentInstance{{AgentKey: "  ", Name: "空"}}); err != nil {
		t.Fatal(err)
	}
	if list, err = st.RunnerAgents(ctx, runnerID); err != nil || len(list) != 2 {
		t.Fatalf("无效上报不应新增实例: %+v %v", list, err)
	}
	for _, a := range list {
		if a.Enabled || a.Status != "missing" {
			t.Fatalf("上报里没有的实例必须标记缺失: %+v", a)
		}
	}
}

func TestServerAgents(t *testing.T) {
	st, _ := agentTestStore(t)
	ctx := t.Context()

	if err := st.SaveServerAgent(ctx, ServerAgent{ID: "sa-1", Name: "本机 Codex", Binary: "codex", ProviderID: "prv-1", SandboxDir: "/srv/agent"}); err != nil {
		t.Fatal(err)
	}
	list, err := st.ServerAgents(ctx)
	if err != nil || len(list) != 1 || list[0].Kind != "cli" || list[0].CredentialMode != "env" || list[0].Slots != 1 {
		t.Fatalf("注册结果不对: %+v %v", list, err)
	}

	// 同 id 覆盖，不产生第二行
	if err := st.SaveServerAgent(ctx, ServerAgent{ID: "sa-1", Name: "本机 Codex", Binary: "codex", Version: "1.3.0", ProviderID: "prv-1"}); err != nil {
		t.Fatal(err)
	}
	if list, err = st.ServerAgents(ctx); err != nil || len(list) != 1 || list[0].Version != "1.3.0" {
		t.Fatalf("重复注册必须覆盖: %+v %v", list, err)
	}

	if err := st.SaveServerAgent(ctx, ServerAgent{ID: "", Name: "缺标识"}); err == nil {
		t.Fatal("缺少标识必须被拒绝")
	}
	if err := st.SetServerAgentArchived(ctx, "sa-1", true); err != nil {
		t.Fatal(err)
	}
	if list, err = st.ServerAgents(ctx); err != nil || list[0].ArchivedAt == "" {
		t.Fatalf("归档必须记录时间: %+v %v", list, err)
	}
	if err := st.SetServerAgentArchived(ctx, "missing", true); err == nil {
		t.Fatal("归档不存在的 Agent 必须报错")
	}
}
