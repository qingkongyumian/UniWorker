package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"uniworker/internal/daemonws"
	"uniworker/internal/db"
)

func TestAgentYAMLPolicyParsing(t *testing.T) {
	raw := `
mcp_servers:
  - name: dbx
    enabled: true
    transport: stdio
    lifecycle: on_demand
    policy:
      readOnlySql: true
      redactPii: true
      requireHitl: false
      maxBytes: 32768
      allowedPaths:
        - /tmp
`
	var cfg AgentConfig
	if err := yaml.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatal(err)
	}
	if len(cfg.MCPServers) != 1 {
		t.Fatalf("expected 1 server")
	}
	p := cfg.MCPServers[0].Policy
	if !p.ReadOnlySQL || !p.RedactPII || p.RequireHITL || p.MaxBytes != 32768 || len(p.AllowedPaths) != 1 {
		t.Fatalf("unexpected parsed policy: %+v", p)
	}
}

func TestBridgeLocalSQLBlockAndPathJail(t *testing.T) {
	b := NewMCPBridge([]MCPServerCfg{{
		Name:      "dbx",
		Enabled:   true,
		Transport: "stdio",
		Command:   "/nonexistent",
		Policy:    defaultSafePolicyForName("dbx"),
	}, {
		Name:      "fs",
		Enabled:   true,
		Transport: "stdio",
		Command:   "/nonexistent",
		Policy:    defaultSafePolicyForName("fs"),
	}}, nil)
	b.entries["fs"].cfg.Policy.AllowedPaths = []string{filepath.Join(t.TempDir(), "safe")}

	res := b.CallTool(context.Background(), daemonws.MCPCallRequest{
		CallID:   "c1",
		MCPName:  "dbx",
		ToolName: "query_sql",
		Args:     map[string]any{"sql": "DROP TABLE cust_orders"},
	})
	if res.OK || res.BlockedBy != "sql_readonly_ast" {
		t.Fatalf("expected sql_readonly_ast block, got %+v", res)
	}

	res2 := b.CallTool(context.Background(), daemonws.MCPCallRequest{
		CallID:   "c2",
		MCPName:  "fs",
		ToolName: "read_file",
		Args:     map[string]any{"path": "/etc/passwd"},
	})
	if res2.OK || res2.BlockedBy != "path_jail" || !strings.Contains(res2.Error, "越界") {
		t.Fatalf("expected path_jail block, got %+v", res2)
	}
}

func TestDropInAndMultiFormatDiscovery(t *testing.T) {
	home := t.TempDir()
	// 1. Qoder JSON
	_ = os.MkdirAll(filepath.Join(home, ".qoder"), 0o755)
	_ = os.WriteFile(filepath.Join(home, ".qoder", "mcp.json"), []byte(`{"mcpServers":{"qoder-kb":{"command":"qoder-mcp","args":["serve"]}}}`), 0o600)
	// 2. VS Code "servers" format + httpUrl
	_ = os.MkdirAll(filepath.Join(home, ".config", "Code", "User"), 0o755)
	_ = os.WriteFile(filepath.Join(home, ".config", "Code", "User", "mcp.json"), []byte(`{"servers":{"vs-docs":{"httpUrl":"http://127.0.0.1:4000/mcp"}}}`), 0o600)
	// 3. Codex TOML
	_ = os.MkdirAll(filepath.Join(home, ".codex"), 0o755)
	_ = os.WriteFile(filepath.Join(home, ".codex", "config.toml"), []byte("[mcp_servers.dbx]\ncommand = \"dbx\"\nargs = [\"mcp\", \"--ro\"]\n"), 0o600)

	found := discoverLocalMCPsFromHome(home)
	names := map[string]bool{}
	for _, f := range found {
		names[f.Name] = true
	}
	for _, want := range []string{"qoder-kb", "vs-docs", "dbx"} {
		if !names[want] {
			t.Fatalf("expected discovered MCP %q, got %+v", want, found)
		}
	}

	// 4. Drop-in mcp.d/*.json & *.yaml merge
	cfgDir := t.TempDir()
	_ = os.MkdirAll(dropInDir(cfgDir), 0o755)
	_ = os.WriteFile(filepath.Join(dropInDir(cfgDir), "self.json"), []byte(`{"mcpServers":{"self-tool":{"url":"http://127.0.0.1:5000/mcp"}}}`), 0o600)
	_ = os.WriteFile(filepath.Join(dropInDir(cfgDir), "custom.yaml"), []byte("name: custom-db\nenabled: true\ntransport: stdio\ncommand: dbx\npolicy:\n  readOnlySql: true\n  redactPii: true\n"), 0o600)

	base := &AgentConfig{}
	merged := mergeEffectiveMCPs(base, cfgDir)
	if len(merged) != 2 {
		t.Fatalf("expected 2 merged drop-in MCPs, got %+v", merged)
	}
}

func TestBridgeHotReloadAddUpdateRemove(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var syncEvents int
	var lastNames []string
	b := NewMCPBridge(nil, func(snaps []db.RunnerMCPServer) {
		syncEvents++
		lastNames = nil
		for _, s := range snaps {
			lastNames = append(lastNames, s.MCPName)
		}
	})

	// Add two MCPs via Reload (disabled to avoid spawning missing binaries)
	b.Reload(ctx, []MCPServerCfg{
		{Name: "alpha", Enabled: false, Transport: "stdio", Command: "echo"},
		{Name: "beta", Enabled: false, Transport: "stdio", Command: "echo"},
	})
	if syncEvents != 1 || len(b.Snapshot()) != 2 {
		t.Fatalf("expected 2 entries after hot add, got %d events=%d", len(b.Snapshot()), syncEvents)
	}

	// Remove alpha via Reload
	b.Reload(ctx, []MCPServerCfg{
		{Name: "beta", Enabled: false, Transport: "stdio", Command: "echo"},
	})
	if syncEvents != 2 || len(b.Snapshot()) != 1 || lastNames[0] != "beta" {
		t.Fatalf("expected only beta after hot remove, got %+v events=%d", lastNames, syncEvents)
	}
}

func TestBlockedCallHonorsDeadlineBeforeDispatch(t *testing.T) {
	b := NewMCPBridge([]MCPServerCfg{{Name: "queue", Enabled: true, Transport: "stdio", Command: "/should-not-run"}}, nil)
	entry := b.entries["queue"]
	entry.mu.Lock()
	defer entry.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	result := make(chan daemonws.MCPCallResult, 1)
	go func() { result <- b.CallTool(ctx, daemonws.MCPCallRequest{CallID: "test", MCPName: "queue"}) }()
	select {
	case res := <-result:
		if res.OK || res.CallID != "test" || !strings.Contains(res.Error, "排队超时") {
			t.Fatalf("unexpected queue result %#v", res)
		}
	case <-time.After(time.Second):
		t.Fatal("deadline exceeded waiting for mutex")
	}
}
