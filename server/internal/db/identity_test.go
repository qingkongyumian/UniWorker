package db

import (
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"uniworker/internal/uwrn"
)

func identSnapshot(t *testing.T, st *Store) string {
	t.Helper()
	rows, err := st.query(t.Context(), `SELECT type,id,uid,code,handle,scope FROM resource_uids ORDER BY type,id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var sb strings.Builder
	for rows.Next() {
		var typ, id, uid, code, handle, scope string
		if err := rows.Scan(&typ, &id, &uid, &code, &handle, &scope); err != nil {
			t.Fatal(err)
		}
		sb.WriteString(strings.Join([]string{typ, id, uid, code, handle, scope}, "|") + "\n")
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return sb.String()
}

func TestBackfillIdentitiesIdempotent(t *testing.T) {
	st, err := Open("sqlite", filepath.Join(t.TempDir(), "identity.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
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
	// 覆盖 MCP 与工具的父子作用域
	if _, err := st.exec(ctx, `INSERT INTO runner_mcp_servers(id,runner_id,mcp_name,transport,lifecycle,tools_schema_json,policies_json,health_status,last_probe_at,last_error,enabled,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		"mcp-test", runnerID, "postgres", "stdio", "on_demand",
		`[{"name":"db_run_readonly_sql","description":"","readOnly":true}]`, "{}", "online", "", "", 1, "2026-01-01 00:00:00"); err != nil {
		t.Fatal(err)
	}
	// 两台同名电脑，验证 handle 冲突时自动加后缀
	if err := st.UpsertRunner(ctx, RunnerNode{ID: "rn-dup", Name: "同名电脑", Kind: "local_daemon", NetworkZone: "default", Status: "online", OwnerUserID: "u-admin"}); err != nil {
		t.Fatal(err)
	}

	if err := st.BackfillIdentities(ctx, "hz-01"); err != nil {
		t.Fatal(err)
	}
	first := identSnapshot(t, st)
	if !strings.Contains(first, "mcp-test") || !strings.Contains(first, "db_run_readonly_sql") {
		t.Fatalf("mcp 与 tool 必须被回填:\n%s", first)
	}

	if err := st.BackfillIdentities(ctx, "hz-01"); err != nil {
		t.Fatal(err)
	}
	if second := identSnapshot(t, st); second != first {
		t.Fatal("回填必须幂等：第二次运行不得改变任何 uid / code / handle")
	}

	// uid 必须是确定性派生，重复回填得到同一个值
	host, err := st.IdentityOf(ctx, uwrn.Host, runnerID)
	if err != nil {
		t.Fatal(err)
	}
	if host.UID != uwrn.DeriveUID("hz-01", uwrn.Host, runnerID) {
		t.Fatalf("uid 必须由 DeriveUID 派生: %s", host.UID)
	}
	if host.Code == "" || !strings.HasPrefix(host.Code, "PC-") {
		t.Fatalf("host 必须有 PC- 编号: %q", host.Code)
	}

	// 同名资源在同一作用域内 handle 自动区分
	var handles []string
	rows, err := st.query(ctx, `SELECT handle FROM resource_uids WHERE type='host' AND id IN (?, 'rn-dup')`, runnerID)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			t.Fatal(err)
		}
		handles = append(handles, h)
	}
	rows.Close()
	if len(handles) != 2 || handles[0] == handles[1] {
		t.Fatalf("同名电脑的 handle 必须不同: %v", handles)
	}

	// 工具的 scope 必须是所属 MCP 的 uid
	tool, err := st.IdentityOf(ctx, uwrn.Tool, "mcp-test/db_run_readonly_sql")
	if err != nil {
		t.Fatal(err)
	}
	mcp, err := st.IdentityOf(ctx, uwrn.MCP, "mcp-test")
	if err != nil {
		t.Fatal(err)
	}
	if tool.Scope != mcp.UID || mcp.Scope != host.UID {
		t.Fatalf("作用域链必须是 tool→mcp→host: %s %s %s", tool.Scope, mcp.Scope, host.UID)
	}
}

func TestResolveLocatorAndRename(t *testing.T) {
	st, err := Open("sqlite", filepath.Join(t.TempDir(), "resolve.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := t.Context()

	if err := st.Seed(ctx, "../../../employees"); err != nil {
		t.Fatal(err)
	}
	if err := st.SeedFactories(ctx); err != nil {
		t.Fatal(err)
	}
	var runnerID, runnerName string
	if err := st.queryRow(ctx, `SELECT id, name FROM runners LIMIT 1`).Scan(&runnerID, &runnerName); err != nil {
		t.Fatal(err)
	}
	if _, err := st.exec(ctx, `INSERT INTO runner_mcp_servers(id,runner_id,mcp_name,transport,lifecycle,tools_schema_json,policies_json,health_status,last_probe_at,last_error,enabled,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		"mcp-test", runnerID, "postgres", "stdio", "on_demand",
		`[{"name":"db_run_readonly_sql","description":"","readOnly":true}]`, "{}", "online", "", "", 1, "2026-01-01 00:00:00"); err != nil {
		t.Fatal(err)
	}
	if err := st.BackfillIdentities(ctx, "hz-01"); err != nil {
		t.Fatal(err)
	}

	host, err := st.IdentityOf(ctx, uwrn.Host, runnerID)
	if err != nil {
		t.Fatal(err)
	}
	mcp, err := st.IdentityOf(ctx, uwrn.MCP, "mcp-test")
	if err != nil {
		t.Fatal(err)
	}

	// 四种形态都要能解析到同一个资源
	for _, tc := range []struct{ loc, via string }{
		{host.UID, "uid"},
		{"uw:hz-01:host:" + host.UID, "id"},
		{"uw://hz-01/host/" + host.Handle, "path"},
		{host.Code, "code"},
	} {
		res, err := st.ResolveLocator(ctx, "hz-01", tc.loc)
		if err != nil {
			t.Fatalf("解析 %q 失败: %v", tc.loc, err)
		}
		if res.UID != host.UID || res.Via != tc.via {
			t.Fatalf("解析 %q 得到 %s/%s，期望 %s/%s", tc.loc, res.UID, res.Via, host.UID, tc.via)
		}
	}

	// 工具路径要能一路解析
	toolPath := "uw://hz-01/host/" + host.Handle + "/mcp/" + mcp.Handle + "/tool/db_run_readonly_sql"
	res, err := st.ResolveLocator(ctx, "hz-01", toolPath)
	if err != nil || res.Type != uwrn.Tool || res.ID != "mcp-test/db_run_readonly_sql" {
		t.Fatalf("工具路径解析失败: %+v %v", res, err)
	}
	if res.PathForm != toolPath {
		t.Fatalf("pathForm 应回写完整路径: %s", res.PathForm)
	}

	// 非法定位符与未知 uid
	if _, err := st.ResolveLocator(ctx, "hz-01", "uw://"); !errors.Is(err, uwrn.ErrBadLocator) {
		t.Fatalf("非法定位符必须报 ErrBadLocator: %v", err)
	}
	if _, err := st.ResolveLocator(ctx, "hz-01", "0193f6a2-7c1e-7b3a-9d41-5e8f0a2b6c17"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("未知 uid 必须报 ErrNoRows: %v", err)
	}

	// 改名后旧路径仍可解析，并标记为已退役
	if err := st.RenameHandle(ctx, uwrn.Host, runnerID, "renamed-host"); err != nil {
		t.Fatal(err)
	}
	old, err := st.ResolveLocator(ctx, "hz-01", "uw://hz-01/host/"+host.Handle)
	if err != nil {
		t.Fatalf("旧 handle 必须仍能解析: %v", err)
	}
	if !old.Retired || old.Via != "alias" {
		t.Fatalf("旧 handle 必须标记为 alias/retired: %+v", old)
	}
	if _, err := st.ResolveLocator(ctx, "hz-01", "uw://hz-01/host/renamed-host"); err != nil {
		t.Fatalf("新 handle 必须可解析: %v", err)
	}
	if err := st.RenameHandle(ctx, uwrn.Host, runnerID, "Bad__Handle"); err == nil {
		t.Fatal("非法 handle 必须被拒绝")
	}
	if err := st.RenameHandle(ctx, uwrn.Host, runnerID, host.Handle); err == nil {
		t.Fatal("改回已被占用的旧 handle 必须被拒绝（它已是别名）")
	}
}
