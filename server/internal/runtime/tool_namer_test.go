package runtime

import (
	"context"
	"path/filepath"
	"testing"

	"uniworker/internal/config"
	"uniworker/internal/db"
)

func TestHandleToolNamer(t *testing.T) {
	st, err := db.Open("sqlite", filepath.Join(t.TempDir(), "namer.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	if err := st.Seed(ctx, "../../../employees"); err != nil {
		t.Fatal(err)
	}
	if err := st.SeedFactories(ctx); err != nil {
		t.Fatal(err)
	}
	var runnerID string
	if err := st.DB.QueryRowContext(ctx, `SELECT id FROM runners LIMIT 1`).Scan(&runnerID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.ExecContext(ctx, `INSERT INTO runner_mcp_servers(id,runner_id,mcp_name,transport,lifecycle,tools_schema_json,policies_json,health_status,last_probe_at,last_error,enabled,updated_at) VALUES('mcp-1',?,'postgres','stdio','on_demand','[]','{}','online','','',1,'2026-01-01 00:00:00')`, runnerID); err != nil {
		t.Fatal(err)
	}
	if err := st.BackfillIdentities(ctx, "hz-01"); err != nil {
		t.Fatal(err)
	}

	eng := &Engine{Cfg: &config.Config{}, Store: st}
	namer := eng.handleToolNamer()
	info := EdgeMCPToolInfo{RunnerID: runnerID, MCPName: "postgres", ToolName: "db_run_readonly_sql", FullName: runnerID + "__postgres__db_run_readonly_sql"}

	taken := map[string]bool{}
	first := namer(ctx, info, taken)
	if first != "postgres__db_run_readonly_sql" {
		t.Fatalf("首选应是 <mcp>__<tool>: %s", first)
	}
	taken[first] = true
	second := namer(ctx, info, taken)
	if second != runnerID+"__postgres__db_run_readonly_sql" && second == first {
		t.Fatalf("冲突时必须加作用域前缀: %s", second)
	}
	if len(second) > 64 {
		t.Fatalf("模型可见函数名不得超过 64 字符: %d", len(second))
	}
}
