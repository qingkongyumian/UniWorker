package db

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"uniworker/internal/uwrn"
)

func refsTestStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open("sqlite", filepath.Join(t.TempDir(), "refs.db"))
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
	if err := st.BackfillIdentities(ctx, "hz-01"); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestSelectionUIDRoundTrip(t *testing.T) {
	st := refsTestStore(t)
	ctx := t.Context()

	var runnerID string
	if err := st.queryRow(ctx, `SELECT id FROM runners LIMIT 1`).Scan(&runnerID); err != nil {
		t.Fatal(err)
	}
	hostUID := uwrn.DeriveUID("hz-01", uwrn.Host, runnerID)

	raw := `{"agent":"eino","host":"` + runnerID + `","skills":["import:x"],"tools":["h__m__t"]}`
	uidForm := st.selectionToUIDs(ctx, raw)

	var doc selectionDoc
	if err := json.Unmarshal([]byte(uidForm), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Host != hostUID {
		t.Fatalf("host 必须换成 uid: %s", doc.Host)
	}
	if doc.Agent != uwrn.DeriveUID("hz-01", uwrn.Agent, "eino") {
		t.Fatalf("内置 agent 也有身份，必须换成 uid: %s", doc.Agent)
	}
	if doc.Skills[0] != "import:x" {
		t.Fatalf("没有身份的技能必须保持原样: %+v", doc.Skills)
	}
	if len(doc.Tools) != 1 || doc.Tools[0] != "h__m__t" {
		t.Fatalf("工具是复合授权键，必须保持: %+v", doc.Tools)
	}
	if doc.Names[hostUID] == "" {
		t.Fatalf("必须带名称快照: %+v", doc.Names)
	}

	back := st.selectionFromUIDs(ctx, uidForm)
	var round selectionDoc
	if err := json.Unmarshal([]byte(back), &round); err != nil {
		t.Fatal(err)
	}
	if round.Host != runnerID || round.Agent != "eino" || round.Tools[0] != "h__m__t" {
		t.Fatalf("读回必须还原成 legacy id: %+v", round)
	}
	if round.Names != nil {
		t.Fatalf("读回不应把名称快照带给引擎: %+v", round.Names)
	}

	if again := st.selectionToUIDs(ctx, uidForm); again != uidForm {
		t.Fatalf("重复转换必须幂等:\n%s\n%s", uidForm, again)
	}
}

func TestSelectionStorageRespectsSwitch(t *testing.T) {
	st := refsTestStore(t)
	ctx := t.Context()
	var runnerID string
	if err := st.queryRow(ctx, `SELECT id FROM runners LIMIT 1`).Scan(&runnerID); err != nil {
		t.Fatal(err)
	}
	raw := `{"agent":"eino","host":"` + runnerID + `","skills":[],"tools":[]}`

	// 开关关闭：存取都是 legacy 形态
	if err := st.SaveTaskSelection(ctx, "t-1", raw); err != nil {
		t.Fatal(err)
	}
	var stored string
	if err := st.queryRow(ctx, `SELECT selection FROM task_resources WHERE task_id='t-1'`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != raw {
		t.Fatalf("关闭时必须原样存储: %s", stored)
	}

	// 开关打开：存 uid，读回 legacy
	t.Setenv("UNIWORKER_IDENTITY_REFS", "1")
	if err := st.SaveTaskSelection(ctx, "t-2", raw); err != nil {
		t.Fatal(err)
	}
	if err := st.queryRow(ctx, `SELECT selection FROM task_resources WHERE task_id='t-2'`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored == raw {
		t.Fatalf("开启后必须存 uid: %s", stored)
	}
	got, err := st.Selection(ctx, "t-2")
	if err != nil {
		t.Fatal(err)
	}
	var doc selectionDoc
	if err := json.Unmarshal([]byte(got), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Host != runnerID {
		t.Fatalf("读取必须还原成 legacy id: %+v", doc)
	}

	if err := st.RecordRunContext(ctx, "t-2", "run-1", raw, "目标"); err != nil {
		t.Fatal(err)
	}
	selection, goal, _, err := st.RunContext(ctx, "t-2", "run-1")
	if err != nil || goal != "目标" {
		t.Fatalf("运行上下文读取失败: %q %q %v", selection, goal, err)
	}
	if err := json.Unmarshal([]byte(selection), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Host != runnerID {
		t.Fatalf("运行上下文必须还原成 legacy id: %+v", doc)
	}
}

func TestGrantKeysDualReadAndRewrite(t *testing.T) {
	st := refsTestStore(t)
	ctx := t.Context()
	emp, err := st.IdentityOf(ctx, uwrn.Employee, "se-001")
	if err != nil {
		t.Fatal(err)
	}

	// legacy 键要能双读到 uid
	expanded := st.ExpandGrantKeys(ctx, map[string][]string{"employee:se-001": {"u-1"}})
	if _, ok := expanded["employee:se-001"]; !ok {
		t.Fatal("legacy 键必须保留")
	}
	if _, ok := expanded["employee:"+emp.UID]; !ok {
		t.Fatalf("legacy 键必须能双读到 uid: %+v", expanded)
	}

	// uid 键要能双读到 legacy
	reverse := st.ExpandGrantKeys(ctx, map[string][]string{"employee:" + emp.UID: {"u-1"}})
	if _, ok := reverse["employee:se-001"]; !ok {
		t.Fatalf("uid 键必须能双读到 legacy id: %+v", reverse)
	}

	// 复合键不动
	if got := st.ExpandGrantKeys(ctx, map[string][]string{"tool:h__m__t": {"u-1"}}); len(got) != 1 {
		t.Fatalf("复合授权键不应被展开: %+v", got)
	}

	// 改写成 uid 形态，且幂等
	if _, err := st.exec(ctx, `INSERT INTO app_settings(k,v) VALUES('resource_grants',?) ON CONFLICT(k) DO UPDATE SET v=excluded.v`,
		`{"employee:se-001":["u-1"],"api:run":["u-2"]}`); err != nil {
		t.Fatal(err)
	}
	if err := st.RewriteGrantsToUIDs(ctx); err != nil {
		t.Fatal(err)
	}
	raw, err := st.SelectionGrants(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]string{}
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatal(err)
	}
	if _, ok := got["employee:"+emp.UID]; !ok {
		t.Fatalf("授权键必须改写成 uid: %+v", got)
	}
	if _, ok := got["api:run"]; !ok {
		t.Fatalf("没有资源身份的键必须保持: %+v", got)
	}
	if err := st.RewriteGrantsToUIDs(ctx); err != nil {
		t.Fatal(err)
	}
	again, err := st.SelectionGrants(ctx)
	if err != nil || again != raw {
		t.Fatalf("改写必须幂等:\n%s\n%s", raw, again)
	}
}
