package runtime_test

import (
	"context"
	"strings"
	"testing"

	"uniworker/internal/auth"
	"uniworker/internal/channel"
	"uniworker/internal/config"
	"uniworker/internal/db"
	"uniworker/internal/guard"
	"uniworker/internal/runtime"
)

func setupTestEnv(t *testing.T) (*config.Config, *db.Store, *runtime.Engine) {
	t.Helper()
	cfg := config.Load()
	cfg.DBDriver = "sqlite"
	cfg.DBDSN = ":memory:"
	cfg.EmployeesDir = "../../../employees"
	store, err := db.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Seed(context.Background(), cfg.EmployeesDir); err != nil {
		t.Fatalf("seed db: %v", err)
	}
	bus := runtime.NewEventBus()
	eng := runtime.NewTestEngine(cfg, store, bus)
	return cfg, store, eng
}

func TestEinoHITLInterruptPersistAndResumeAcrossRestart(t *testing.T) {
	cfg, store, eng1 := setupTestEnv(t)
	ctx := context.Background()

	requester := auth.Principal{UserID: "u-songjia", Username: "songjia", DisplayName: "宋佳", Role: "user", Dept: "销售部", Status: "active"}
	task, err := eng1.StartTask(ctx, "se-009", "合同预审真实 Eino 中断测试", "预审某医疗合同草案条款", "单元测试", requester)
	if err != nil {
		t.Fatalf("StartTask failed: %v", err)
	}
	if task.Status != "waiting_approval" {
		t.Fatalf("expected waiting_approval, got %s", task.Status)
	}
	if task.Approval == nil || task.Approval.ID == "" {
		t.Fatalf("expected pending approval created")
	}

	// Verify checkpoint was genuinely persisted into SQL table eino_checkpoints
	raw, ok, err := store.GetCheckpoint(ctx, task.CheckpointID)
	if err != nil || !ok || len(raw) == 0 {
		t.Fatalf("expected persisted eino checkpoint %s, ok=%v err=%v len=%d", task.CheckpointID, ok, err, len(raw))
	}

	// Simulate FULL process restart: construct brand-new Engine sharing only DB
	eng2 := runtime.NewTestEngine(cfg, store, runtime.NewEventBus())
	approver := auth.Principal{UserID: "u-luming", Username: "luming", DisplayName: "陆明（法务总监）", Role: "approver", Dept: "法务合规", Status: "active"}
	edited := `{"contractNo":"CT-2026-EDITED","acceptSuggestedDiff":true,"cap":"15%"}`

	if err = store.SetSetting(ctx, "resource_grants", `{"approval:se-009":[]}`); err != nil {
		t.Fatal(err)
	}
	if _, err = eng2.ResumeApproval(ctx, task.Approval.ID, approver, true, edited, ""); err == nil {
		t.Fatal("unassigned reviewer accepted")
	}
	if err = store.SetSetting(ctx, "resource_grants", `{"approval:se-009":["u-luming"]}`); err != nil {
		t.Fatal(err)
	}
	resumed, err := eng2.ResumeApproval(ctx, task.Approval.ID, approver, true, edited, "批准并收紧违约金上限至15%")
	if err != nil {
		t.Fatalf("ResumeApproval failed across restart: %v", err)
	}
	if resumed.Status != "done" {
		t.Fatalf("expected resumed task status done, got %s", resumed.Status)
	}

	// Verify CAS prevents double-approval
	if _, err := eng2.ResumeApproval(ctx, task.Approval.ID, approver, true, "", "duplicate"); err == nil {
		t.Fatalf("expected duplicate approval to be rejected by CAS lock")
	}
}

func TestOriginalRequesterPermissionReCheck(t *testing.T) {
	_, store, eng := setupTestEnv(t)
	ctx := context.Background()

	requester := auth.Principal{UserID: "u-songjia", Username: "songjia", DisplayName: "宋佳", Role: "user", Dept: "销售部", Status: "active"}
	task, err := eng.StartTask(ctx, "se-009", "越权恢复拦截测试", "预审合同", "单元测试", requester)
	if err != nil {
		t.Fatalf("StartTask failed: %v", err)
	}

	// Disable original requester BEFORE admin tries to approve
	if err := store.SetUserStatus(ctx, "u-songjia", "disabled"); err != nil {
		t.Fatalf("disable user: %v", err)
	}
	adminApprover := auth.Principal{UserID: "u-admin", Username: "admin", DisplayName: "林工", Role: "admin", Dept: "架构组", Status: "active"}
	if _, err := eng.ResumeApproval(ctx, task.Approval.ID, adminApprover, true, "", "try borrow admin"); err == nil {
		t.Fatalf("SECURITY VIOLATION: expected resume to be blocked when original requester is disabled")
	} else if !strings.Contains(err.Error(), "原发起人") {
		t.Fatalf("unexpected error message: %v", err)
	}
}

func TestSubagentForcedReadOnly(t *testing.T) {
	_, store, eng := setupTestEnv(t)
	emp, err := store.GetEmployee(context.Background(), "se-009")
	if err != nil {
		t.Fatalf("get se-009: %v", err)
	}
	fullTools := runtime.BuildToolsForEmployee(emp, store, eng.Redactor, false)
	subTools := runtime.BuildToolsForEmployee(emp, store, eng.Redactor, true)
	if len(subTools) >= len(fullTools) {
		t.Fatalf("expected subagent tools (%d) to strip HITL write tools from full tools (%d)", len(subTools), len(fullTools))
	}
}

func TestEinoPregelCyclicSQLSelfCorrectionGraph(t *testing.T) {
	_, store, eng := setupTestEnv(t)
	ctx := context.Background()

	// Intentionally pass a broken SQL on attempt 1 (wrong column name) -> Eino Pregel graph loops back & fixes!
	res, err := runtime.RunSelfCorrectingSQLGraph(ctx, store, eng.Ckpt, "统计各大区回款率", "SELECT nonexistent_col FROM dwd_contract_signed")
	if err != nil {
		t.Fatalf("sql graph err: %v", err)
	}
	if !res.OK {
		t.Fatalf("expected self-correction to succeed, err=%s", res.Error)
	}
	if res.Attempts != 2 {
		t.Fatalf("expected exactly 2 attempts via cyclic retry edge, got %d", res.Attempts)
	}
	if len(res.Rows) != 4 {
		t.Fatalf("expected 4 region rows from real SQLite analytics table, got %d", len(res.Rows))
	}
}

func TestSQLReadOnlyGuardAndPIIRedactor(t *testing.T) {
	badQueries := []string{
		"DELETE FROM users WHERE id = 1",
		"DROP TABLE employees",
		"SELECT * FROM dwd_contract_signed; DROP TABLE users",
		"UPDATE employees SET used_tokens = 0",
		"PRAGMA table_info(users)",
	}
	for _, q := range badQueries {
		if _, err := guard.ValidateReadOnlySQL(q, 1000); err == nil {
			t.Fatalf("expected SQL guard to reject: %s", q)
		}
	}
	safe, err := guard.ValidateReadOnlySQL("SELECT * FROM dwd_contract_signed", 1000)
	if err != nil || !strings.Contains(safe, "LIMIT 1000") {
		t.Fatalf("expected LIMIT 1000 enforced, got %q err=%v", safe, err)
	}

	rd := guard.NewRedactor(guard.DefaultRules)
	in := "手机 13812345678 身份证 31010119880512431X 密钥 sk-secret1234567890 内网 10.0.0.2 邮箱 test@example.org"
	res := rd.Redact(in)
	if strings.Contains(res.Text, "13812345678") || strings.Contains(res.Text, "sk-secret") || strings.Contains(res.Text, "10.0.0.2") {
		t.Fatalf("PII leaked in redacted output: %s", res.Text)
	}
	if res.TotalHits < 5 {
		t.Fatalf("expected >=5 redaction hits, got %d", res.TotalHits)
	}
}

func TestIMInboxIdempotency(t *testing.T) {
	_, store, eng := setupTestEnv(t)
	router := channel.NewRouter(store, eng)
	if err := store.BindSender(context.Background(), "im-feishu", "ou_123", "u-songjia"); err != nil {
		t.Fatal(err)
	}
	msg := channel.InboundMessage{
		BindingID: "im-feishu", Channel: channel.ChannelFeishu, ExternalMsgID: "msg-dup-001",
		ExternalUserID: "ou_123", SenderName: "测试员工", ChatID: "oc_1", ChatType: "group", MentionedBot: true,
		Text: "请问司龄满3年年假怎么结转？",
	}
	unknown := msg
	unknown.ExternalUserID = "unmapped"
	if _, _, err := router.HandleInbound(context.Background(), unknown); err == nil {
		t.Fatal("unmapped IM sender accepted")
	}
	t1, dup1, err := router.HandleInbound(context.Background(), msg)
	if err != nil || dup1 || t1 == nil {
		t.Fatalf("first message failed: task=%v dup=%v err=%v", t1, dup1, err)
	}
	if t1.RequesterID != "u-songjia" || t1.EmployeeID != "se-008" {
		t.Fatal("channel did not preserve sender and route")
	}
	t2, dup2, err := router.HandleInbound(context.Background(), msg)
	if err != nil || !dup2 || t2 != nil {
		t.Fatalf("expected second delivery to be deduplicated, got task=%v dup=%v err=%v", t2, dup2, err)
	}
}

func TestBlueprintCounts(t *testing.T) {
	_, store, _ := setupTestEnv(t)
	emps, err := store.ListEmployees(context.Background())
	if err != nil {
		t.Fatalf("list employees: %v", err)
	}
	if len(emps) != 14 {
		t.Fatalf("expected 14 employees, got %d", len(emps))
	}
	counts := map[string]int{}
	for _, e := range emps {
		counts[e.Category]++
	}
	want := map[string]int{"研发提效": 5, "交付运维": 2, "商务法务": 2, "职能支持": 5}
	for k, v := range want {
		if counts[k] != v {
			t.Fatalf("category %s expected %d, got %d", k, v, counts[k])
		}
	}
}

type fakeEdgeCaller struct {
	tools []runtime.EdgeMCPToolInfo
}

func (f fakeEdgeCaller) ListEdgeTools(_ context.Context, _ auth.Principal) []runtime.EdgeMCPToolInfo {
	return f.tools
}
func (f fakeEdgeCaller) CallEdgeTool(_ context.Context, _ auth.Principal, _, _, _ string, _ map[string]any) (string, error) {
	return "ok", nil
}

func TestBuildEdgeToolsPreservesJSONSchemaAndAllowlist(t *testing.T) {
	caller := fakeEdgeCaller{
		tools: []runtime.EdgeMCPToolInfo{
			{
				RunnerID:    "rn-very-long-runner-identifier-1234567890",
				NetworkZone: "customer-vpn",
				MCPName:     "dbx",
				ToolName:    "execute_readonly_sql_query_with_params",
				FullName:    "rn-very-long-runner-identifier-1234567890__dbx__execute_readonly_sql_query_with_params",
				Description: "run sql",
				ReadOnly:    true,
				InputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"sql":      map[string]any{"type": "string", "description": "SQL query"},
						"database": map[string]any{"type": "string", "description": "Target DB"},
					},
					"required": []any{"sql"},
				},
			},
			{
				RunnerID:    "rn-other",
				NetworkZone: "office",
				MCPName:     "fs",
				ToolName:    "write_file",
				FullName:    "rn-other__fs__write_file",
				ReadOnly:    false,
			},
		},
	}
	emp := &db.Employee{
		NetworkZone:    "customer-vpn",
		ToolsAllowlist: []db.ToolPolicy{{Name: "execute_*", Connector: "dbx"}},
	}
	tools := runtime.BuildEdgeTools(context.Background(), caller, emp, auth.Principal{UserID: "u-1"}, false)
	if len(tools) != 1 {
		t.Fatalf("expected 1 filtered tool, got %d", len(tools))
	}
	ti, err := tools[0].Info(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(ti.Name) > 64 {
		t.Fatalf("tool name exceeds 64 chars: %d %q", len(ti.Name), ti.Name)
	}
	js, err := ti.ParamsOneOf.ToJSONSchema()
	if err != nil {
		t.Fatalf("ToJSONSchema failed: %v", err)
	}
	if js.Properties == nil {
		t.Fatal("expected preserved schema properties")
	}
	if _, ok := js.Properties.Get("sql"); !ok {
		t.Fatal("missing sql property in preserved schema")
	}
	if _, ok := js.Properties.Get("database"); !ok {
		t.Fatal("missing database property in preserved schema")
	}
}

func TestResourceIntersection(t *testing.T) {
	_, store, eng := setupTestEnv(t)
	ctx := context.Background()
	emp, err := store.GetEmployee(ctx, "se-001")
	if err != nil {
		t.Fatal(err)
	}
	emp.NetworkZone = "default"
	p := auth.Principal{UserID: "u-songjia", Role: "user"}
	caller := fakeEdgeCaller{tools: []runtime.EdgeMCPToolInfo{{RunnerID: "host", MCPName: "db", ToolName: "query", FullName: "host__db__query", ReadOnly: true}}}
	eng.SetEdgeMCPCaller(caller)
	sel := runtime.Selection{Agent: "eino", Host: "host", Tools: []string{"host__db__query"}, Skills: []string{}}
	if _, err = eng.Plan(ctx, emp, p, sel); err == nil {
		t.Fatal("default tool access")
	}
	if err = store.SetSetting(ctx, "resource_grants", `{"host:host":["*"],"tool:host__db__query":["se-001"]}`); err != nil {
		t.Fatal(err)
	}
	if _, err = eng.Plan(ctx, emp, p, sel); err != nil {
		t.Fatal(err)
	}
	sel.Host = "other"
	if _, err = eng.Plan(ctx, emp, p, sel); err == nil {
		t.Fatal("cross-host")
	}
	sel.Host = "host"
	if err = store.SetSetting(ctx, "resource_grants", `{"host:host":["*"],"tool:host__db__query":["se-002"]}`); err != nil {
		t.Fatal(err)
	}
	if _, err = eng.Plan(ctx, emp, p, sel); err == nil {
		t.Fatal("revocation ignored")
	}
}
