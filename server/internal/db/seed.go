package db

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"uniworker/internal/guard"
)

// Seed populates initial demo data idempotently on first startup.
func (s *Store) Seed(ctx context.Context, employeesDir string) error {
	// 1. Demo Users (passwords hashed with bcrypt; local pilot convenience)
	users := []struct {
		id, user, name, role, dept string
	}{
		{"u-admin", "admin", "林工（架构主管）", "admin", "架构组"},
		{"u-songjia", "songjia", "宋佳", "user", "销售部"},
		{"u-luming", "luming", "陆明（法务总监）", "approver", "法务合规"},
		{"u-majie", "majie", "马杰（DevOps）", "approver", "DevOps"},
		{"u-gaoyuan", "gaoyuan", "高远（运维负责人）", "approver", "运维组"},
		{"u-zhoujie", "zhoujie", "周洁", "user", "实施部"},
		{"u-xunuo", "xunuo", "许诺", "user", "战略运营"},
		{"u-yeqing", "yeqing", "叶青", "approver", "经营分析"},
		{"u-liuting", "liuting", "刘婷", "user", "业务分析"},
		{"u-hebin", "hebin", "何斌", "user", "售前部"},
		{"u-wuhao", "wuhao", "吴浩", "user", "QA 组"},
		{"u-chentao", "chentao", "陈涛", "user", "产品研发"},
		{"u-linyue", "linyue", "林悦", "user", "产品设计"},
		{"u-hanxue", "hanxue", "韩雪", "approver", "综合行政"},
	}
	for _, u := range users {
		_ = s.EnsureDemoUser(ctx, u.id, u.user, u.name, u.role, u.dept, "uniworker123")
	}

	// 2. Redaction rules
	var rc int
	_ = s.queryRow(ctx, `SELECT COUNT(*) FROM redaction_rules`).Scan(&rc)
	if rc == 0 {
		for _, r := range guard.DefaultRules {
			_, _ = s.exec(ctx, `INSERT INTO redaction_rules (id, name, pattern, replacement, enabled, hits_today) VALUES (?,?,?,?,?,?)`,
				r.ID, r.Name, r.Pattern, r.Replacement, boolToInt(r.Enabled), r.HitsToday)
		}
	}

	// 3. MCP Connectors (8 enterprise servers)
	var cc int
	_ = s.queryRow(ctx, `SELECT COUNT(*) FROM mcp_connectors`).Scan(&cc)
	if cc == 0 {
		conns := []MCPConnector{
			{ID: "c1", Name: "只读业务数据库 MCP", Proto: "MCP Streamable HTTP", Endpoint: "internal://db-readonly", Auth: "独立只读账号 + AST 校验", Mode: "只读 + 导出审批", QPS: "412 次/日", Enabled: true, Tools: []string{"db_search_schema", "db_run_readonly_sql", "export_large_csv (HITL)"}},
			{ID: "c2", Name: "Git / CI/CD 部署 MCP", Proto: "MCP Streamable HTTP", Endpoint: "internal://cicd", Auth: "短时 Token 网关注入", Mode: "预检只读 / 发布强审批", QPS: "86 次/日", Enabled: true, Tools: []string{"ci_inspect_release", "ci_run_testsuite", "config_apply_staging (HITL)", "k8s_prod_rollout (HITL)"}},
			{ID: "c3", Name: "企业文档解析与 VLM MCP", Proto: "MCP Stdio / HTTP", Endpoint: "internal://doc-vlm", Auth: "文件隔离沙箱 + 水印", Mode: "解析只读 / 外发强审批", QPS: "194 次/日", Enabled: true, Tools: []string{"doc_parse_contract", "vlm_parse_invoice", "archive_preview_redacted", "archive_issue_download (HITL)"}},
			{ID: "c4", Name: "知识库 RAG MCP", Proto: "MCP Streamable HTTP", Endpoint: "internal://rag", Auth: "继承发起人部门权限桶", Mode: "分桶隔离只读", QPS: "928 次/日", Enabled: true, Tools: []string{"kb_hybrid_search", "kb_search_policies", "kb_search_legal_rules", "wiki_publish_diagram (HITL)"}},
			{ID: "c5", Name: "飞书 / 钉钉 / 企微 IM MCP", Proto: "Go 长连接 (WS / Stream)", Endpoint: "internal://im-gateway", Auth: "租户机器人凭证隔离", Mode: "回复只读 / 拉群与群发强审批", QPS: "530 次/日", Enabled: true, Tools: []string{"im_route_hr_contact", "ticket_create_p1 (HITL)", "im_create_alert_group (HITL)", "im_broadcast_group (HITL)"}},
			{ID: "c6", Name: "CRM / ERP 经营数据 MCP", Proto: "MCP Streamable HTTP", Endpoint: "internal://crm-erp", Auth: "OAuth 2.0 按用户透传", Mode: "查询只读 / 提审强审批", QPS: "240 次/日", Enabled: true, Tools: []string{"crm_query_pipeline", "erp_read_timesheet", "oa_submit_legal_review (HITL)"}},
			{ID: "c7", Name: "财务报销系统 MCP", Proto: "MCP Streamable HTTP", Endpoint: "internal://finance", Auth: "仅限报销草稿写入", Mode: "查重只读 / 提单强审批", QPS: "74 次/日", Enabled: true, Tools: []string{"finance_check_duplicate", "finance_submit_claim (HITL)"}},
			{ID: "c8", Name: "监控告警巡检 MCP", Proto: "MCP Streamable HTTP", Endpoint: "internal://monitor", Auth: "只读监控凭据", Mode: "全只读采集", QPS: "1,204 次/日", Enabled: true, Tools: []string{"monitor_fetch_metrics", "monitor_query_logs", "intel_fetch_feeds"}},
		}
		for _, c := range conns {
			_, _ = s.exec(ctx, `INSERT INTO mcp_connectors (id, name, proto, endpoint, auth_label, mode_label, qps_label, enabled, tools_json, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?)`,
				c.ID, c.Name, c.Proto, c.Endpoint, c.Auth, c.Mode, c.QPS, boolToInt(c.Enabled), mustJSON(c.Tools), nowStr())
		}
	}

	// 4. IM Bindings (all 3 platforms: 飞书 / 钉钉 / 企业微信)
	var imc int
	_ = s.queryRow(ctx, `SELECT COUNT(*) FROM im_bindings`).Scan(&imc)
	if imc == 0 {
		binds := []IMBinding{
			{ID: "im-feishu", Channel: "feishu", Name: "飞书长连接（larkws）", AppOrBotID: "cli_example_demo_feishu", ExternalTenantKey: "example-feishu", RouteMode: "hub", DefaultEmployeeID: "se-008", Enabled: false, Status: "ready"},
			{ID: "im-dingtalk", Channel: "dingtalk", Name: "钉钉 Stream 模式", AppOrBotID: "ding_example_demo_stream", ExternalTenantKey: "example-ding", RouteMode: "hub", DefaultEmployeeID: "se-014", Enabled: false, Status: "ready"},
			{ID: "im-wecom", Channel: "wecom", Name: "企业微信智能机器人 WS", AppOrBotID: "wecom_example_demo_aibot", ExternalTenantKey: "example-wecom", RouteMode: "hub", DefaultEmployeeID: "se-009", Enabled: false, Status: "ready"},
		}
		for _, b := range binds {
			_, _ = s.exec(ctx, `INSERT INTO im_bindings (id, channel, name, app_or_bot_id, external_tenant_key, secret_ref, route_mode, default_employee_id, enabled, status, last_event_at, messages_received, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
				b.ID, b.Channel, b.Name, b.AppOrBotID, b.ExternalTenantKey, "", b.RouteMode, b.DefaultEmployeeID, boolToInt(b.Enabled), b.Status, "", 0, nowStr())
		}
	}

	// 5. Cross-network Runners (sample registry entries)
	var rnc int
	_ = s.queryRow(ctx, `SELECT COUNT(*) FROM runners`).Scan(&rnc)
	if rnc == 0 {
		_ = s.UpsertRunner(ctx, RunnerNode{
			ID: "rn-builtin-01", Name: "UniWorker 内置 Eino 引擎", Kind: "local_daemon", NetworkZone: "default",
			Capabilities: []string{"eino-adk@v0.9.24", "sql-graph", "rag", "hitl-checkpoint"}, Status: "online", OwnerUserID: "u-admin",
		})
		_ = s.UpsertRunner(ctx, RunnerNode{
			ID: "rn-edge-prod", Name: "华东隔离机房反向 MCP（示例）", Kind: "edge_mcp", NetworkZone: "prod-hz",
			Capabilities: []string{"monitor_fetch_metrics", "monitor_query_logs", "k8s_readonly"}, Status: "offline", OwnerUserID: "u-gaoyuan",
		})
	}

	// 6. Demo SQL analytics tables for REAL SE-001 SQL queries
	var dc int
	_ = s.queryRow(ctx, `SELECT COUNT(*) FROM dwd_contract_signed`).Scan(&dc)
	if dc == 0 {
		contracts := []struct {
			id, region, cust, dt string
			amt                  float64
		}{
			{"CT-Q4-01", "华东大区", "智康医疗", "2026-10-12", 7200000},
			{"CT-Q4-02", "华东大区", "明悦健康", "2026-11-05", 5200000},
			{"CT-Q4-03", "华南大区", "广盛医检", "2026-10-20", 8900000},
			{"CT-Q4-04", "华北大区", "京城体检", "2026-11-18", 7600000},
			{"CT-Q4-05", "西南大区", "蜀康医疗", "2026-12-02", 4300000},
		}
		for _, c := range contracts {
			_, _ = s.exec(ctx, `INSERT INTO dwd_contract_signed (contract_id, region_name, customer_alias, sign_date, contract_amount) VALUES (?,?,?,?,?)`, c.id, c.region, c.cust, c.dt, c.amt)
		}
		receipts := []struct {
			rid, cid, dt, st string
			amt              float64
		}{
			{"RC-01", "CT-Q4-01", "2026-11-01", "settled", 6400000},
			{"RC-02", "CT-Q4-02", "2026-12-10", "settled", 4510000},
			{"RC-03", "CT-Q4-03", "2026-11-28", "settled", 7120000},
			{"RC-04", "CT-Q4-04", "2026-12-09", "settled", 5470000},
			{"RC-05", "CT-Q4-05", "2026-12-20", "settled", 2790000},
		}
		for _, r := range receipts {
			_, _ = s.exec(ctx, `INSERT INTO dwd_payment_receipt (receipt_id, contract_id, paid_date, paid_amount, status) VALUES (?,?,?,?,?)`, r.rid, r.cid, r.dt, r.amt, r.st)
		}
	}

	// 7. Knowledge chunks
	var kc int
	_ = s.queryRow(ctx, `SELECT COUNT(*) FROM knowledge_chunks`).Scan(&kc)
	if kc == 0 {
		chunks := []struct{ id, b, doc, ref, txt string }{
			{"kc-1", "product_prd_wiki", "《本企业企业级部署白皮书 V4.2》第 4.3 节 · 身份认证", "P.22 · 生效 2026-12-01", "本企业 V4.2 私有化多租户版内置 OIDC / SAML 2.0 / 飞书与钉钉企业 SSO 集成，支持按组织架构自动同步权限桶。"},
			{"kc-2", "presale_faq_gold", "《安全合规与审计日志规范 V2.1》第 2.1 节 · 留存周期", "P.08 · 生效 2026-11-15", "审计日志（含审批决策与脱敏调用记录）默认在线保留 180 天，并支持按年冷归档至客户对象存储（最长 3 年）。"},
			{"kc-3", "hr_leave_benefits_2026", "《2026 本企业员工考勤与休假管理制度》第 5.4 条", "2026-12-22 更新 · 有效", "司龄满 3 年享法定 + 福利年假合计 8 天/年；未休完年假可结转最多 5 天至次年 3 月 31 日前使用，逾期自动清零不折现；结转申请须在次年 1 月 10 日 18:00 前经直属主管与 HRBP 备案。"},
			{"kc-4", "legal_redlines_v3", "《2026 合同法务红线库 V3》", "Redline #7 & #9", "违约金上限严禁超过合同总额 20%，不接受间接损失赔偿；公司底层通用平台组件 IP 严禁随项目一并转让给客户。"},
		}
		for _, c := range chunks {
			_, _ = s.exec(ctx, `INSERT INTO knowledge_chunks (id, bucket_id, doc_name, ref, chunk_text, created_at) VALUES (?,?,?,?,?,?)`, c.id, c.b, c.doc, c.ref, c.txt, nowStr())
		}
	}

	// 8. All 14 Silicon Employees (4 categories: 研发提效 5 / 交付运维 2 / 商务法务 2 / 职能支持 5)
	var ec int
	_ = s.queryRow(ctx, `SELECT COUNT(*) FROM employees`).Scan(&ec)
	if ec == 0 {
		for _, e := range seedEmployees() {
			if raw, err := os.ReadFile(filepath.Join(employeesDir, e.ID+".yaml")); err == nil && len(raw) > 0 {
				e.YAMLSpec = string(raw)
			}
			revID := "rev-" + e.ID + "-init"
			e.ActiveRevisionID = revID
			if err := s.UpsertEmployee(ctx, e); err != nil {
				return fmt.Errorf("seed employee %s: %w", e.Badge, err)
			}
			_, _ = s.exec(ctx, `INSERT INTO employee_revisions (id, employee_id, ver, yaml_spec, author, note, created_at) VALUES (?,?,?,?,?,?,?)`,
				revID, e.ID, e.ActiveRevisionVer, e.YAMLSpec, e.Supervisor, "初始化蓝图声明式档案与安全白名单", nowStr())
		}
	}

	// 9. Seed 15 realistic tasks covering all 14 employees & all 5 states
	var tc int
	_ = s.queryRow(ctx, `SELECT COUNT(*) FROM tasks`).Scan(&tc)
	if tc == 0 {
		if err := s.seedTasks(ctx); err != nil {
			return err
		}
	}

	s.AppendAudit(ctx, "system", "系统启动", "seed.checked", "platform", "uniworker", "Go 1.26 + CloudWeGo Eino 底座初始化校验完成（4 大类 14 席）")
	return nil
}

func seedEmployees() []Employee {
	return []Employee{
		{
			ID: "se-001", Badge: "SE-001", Name: "SQL 工程师", Category: "研发提效", Role: "数据分析", Archetype: "分析生成",
			Template: "sql_graph", ExecutionMode: "builtin_eino", NetworkZone: "default", Icon: "database", Color: "#2196f3",
			Duty: "输入数据分析需求，输出 SQL 语句；同时作为公司各类 AI 助手做数据分析时的后台搭档",
			Status: "已上岗", Supervisor: "林工（架构组）", CoCreator: "赵敏（数据组）", Model: "deepseek-v3.2", EinoMode: einoModeOrDefault(),
			ActiveRevisionVer: "v1.2", BudgetTokens: 2000000, UsedTokens: 1380000, SpendMonth: "2026-12",
			ClosedLoopRate: 92, HumanInterventionRate: 8, AvgDurationSec: 11.4, TasksCompleted: 214,
			Guardrails:       []string{"严禁生成或执行 DELETE / UPDATE / DROP / ALTER / TRUNCATE 等写操作", "所有查询必须通过只读校验与 LIMIT 1000 上限拦截", "不得在 SQL 注释或结果中输出客户手机号、身份证原文", "必须标注引用的数据库表名与口径来源，禁止臆造字段"},
			Skills:           []SkillRef{{Name: "schema-grounding", Ver: "v1.4", Desc: "基于业务语义检索真实表结构、主键与枚举字典"}, {Name: "sql-readonly-guard", Ver: "v2.0", Desc: "AST 级只读校验、防全表扫描与分区裁剪建议"}, {Name: "assistant-copilot-api", Ver: "v1.1", Desc: "作为后台 MCP 工具供业务哨兵等数字员工调用"}},
			ToolsAllowlist:   []ToolPolicy{{Name: "db_search_schema", Connector: "只读业务数据库 MCP", HITL: false}, {Name: "db_run_readonly_sql", Connector: "只读业务数据库 MCP", HITL: false}, {Name: "chart_render_spec", Connector: "可视化图表渲染工具", HITL: false}, {Name: "export_large_csv", Connector: "只读业务数据库 MCP", HITL: true}},
			KnowledgeBuckets: []string{"dw_schema_catalog", "biz_metric_dictionary", "sql_golden_examples"},
			Routines:         []RoutineSpec{{Name: "慢查询口径巡检", Cron: "0 9 * * 1"}},
			SamplePrompt:     "统计 2026 年 Q4 各大区新签合同金额、已回款金额与回款率，按回款率降序排列，并给出 SQL 与可视化结果。",
		},
		{
			ID: "se-002", Badge: "SE-002", Name: "智能配置师", Category: "研发提效", Role: "自动化配置", Archetype: "分析生成",
			Template: "plan_execute", ExecutionMode: "builtin_eino", NetworkZone: "default", Icon: "sliders", Color: "#38bdf8",
			Duty: "根据需求文档直接生成产品配置脚本，终极目标是需求文档 100% 自动化配置",
			Status: "试运行", Supervisor: "陈涛（产品研发）", CoCreator: "周洁（实施部）", Model: "deepseek-v3.2", EinoMode: "Plan-Execute",
			ActiveRevisionVer: "v1.1", BudgetTokens: 1500000, UsedTokens: 690000, ClosedLoopRate: 81, HumanInterventionRate: 19, AvgDurationSec: 28.6, TasksCompleted: 64,
			Guardrails: []string{"生成脚本默认仅输出 Dry-Run Diff，禁止直接写入生产配置库", "提交测试/生产环境配置前强制触发 HITL 人工审核卡点", "必须检查枚举值冲突与历史配置回滚语句完整性"},
			Skills:     []SkillRef{{Name: "prd-to-config-dsl", Ver: "v1.2", Desc: "将产品需求文档条款映射为标准 JSON/SQL 配置模板"}, {Name: "config-diff-verifier", Ver: "v1.0", Desc: "对比目标环境基线，输出变更影响范围与回滚脚本"}},
			ToolsAllowlist: []ToolPolicy{{Name: "doc_parse_prd", Connector: "企业文档解析与 VLM MCP", HITL: false}, {Name: "config_schema_lookup", Connector: "Git / CI/CD 部署 MCP", HITL: false}, {Name: "config_apply_staging", Connector: "Git / CI/CD 部署 MCP", HITL: true}},
			KnowledgeBuckets: []string{"product_config_spec", "env_baseline_templates"},
			SamplePrompt:     "根据《会员续费冷却期 V2.3 需求》生成产品参数配置脚本与回滚 Diff，校验是否与现有套餐冲突。",
		},
		{
			ID: "se-003", Badge: "SE-003", Name: "自动化测试师", Category: "研发提效", Role: "软件测试", Archetype: "巡检执行",
			Template: "plan_execute", ExecutionMode: "local_daemon", NetworkZone: "office-dev", Icon: "flask", Color: "#60a5fa",
			Duty: "基于测试用例自动完成软件测试，并生成测试报告与用户手册",
			Status: "共创中", Supervisor: "吴浩（QA 组）", CoCreator: "郑琳（交付部）", Model: "qwen-2.5-max", EinoMode: "Supervisor",
			ActiveRevisionVer: "v1.0", BudgetTokens: 1800000, UsedTokens: 420000, ClosedLoopRate: 76, HumanInterventionRate: 24, AvgDurationSec: 54.2, TasksCompleted: 38,
			Guardrails: []string{"仅允许在 staging / test 沙箱域名执行自动化测试，严禁触碰生产库", "遇支付、退款、发短信类用例强制使用 Mock 桩", "测试报告必须附带失败断言详情与截图证据路径"},
			Skills:     []SkillRef{{Name: "testcase-runner", Ver: "v1.0", Desc: "读取用例表并调度接口/UI 自动化校验"}, {Name: "manual-generator", Ver: "v0.9", Desc: "从成功路径与界面截图自动提炼图文用户手册"}},
			ToolsAllowlist: []ToolPolicy{{Name: "ci_run_testsuite", Connector: "Git / CI/CD 部署 MCP", HITL: false}, {Name: "doc_export_manual", Connector: "企业文档解析与 VLM MCP", HITL: false}, {Name: "defect_create_issue", Connector: "飞书 / 钉钉 / 企微 IM MCP", HITL: true}},
			KnowledgeBuckets: []string{"qa_case_library", "product_user_manual_style"}, Routines: []RoutineSpec{{Name: "夜间回归测试", Cron: "0 2 * * *"}},
			SamplePrompt: "执行「订单激活与暂停模块」12 条核心回归用例，输出通过率报告、缺陷清单及新版用户手册草稿。",
		},
		{
			ID: "se-004", Badge: "SE-004", Name: "流程绘图师", Category: "研发提效", Role: "流程架构", Archetype: "分析生成",
			Template: "swimlane_graph", ExecutionMode: "builtin_eino", NetworkZone: "default", Icon: "workflow", Color: "#0ea5e9",
			Duty: "输入一段业务流程的文字描述，生成专业泳道图；也支持手工精修",
			Status: "已上岗", Supervisor: "孙凯（架构组）", CoCreator: "刘婷（业务分析）", Model: "deepseek-v3.2", EinoMode: "Graph Workflow",
			ActiveRevisionVer: "v1.3", BudgetTokens: 900000, UsedTokens: 510000, ClosedLoopRate: 94, HumanInterventionRate: 6, AvgDurationSec: 9.8, TasksCompleted: 142,
			Guardrails: []string{"泳道图必须显式包含“发起角色、审批节点、异常分支、结束态”四要素", "生成后保留结构化 JSON 与 SVG，确保人工精修无损回存", "不得擅自省略文字描述中明确提到的合规审批环节"},
			Skills:     []SkillRef{{Name: "swimlane-synthesizer", Ver: "v1.6", Desc: "识别角色泳道、顺序步骤与条件网关并自动布局 SVG"}, {Name: "bpmn-validator", Ver: "v1.1", Desc: "检测死循环、孤立节点与缺失异常处理分支"}},
			ToolsAllowlist: []ToolPolicy{{Name: "svg_layout_engine", Connector: "可视化图表渲染工具", HITL: false}, {Name: "wiki_publish_diagram", Connector: "知识库 RAG MCP", HITL: true}},
			KnowledgeBuckets: []string{"example_process_standards", "bpmn_notation_guide"},
			SamplePrompt:     "绘制「销售合同签约前预审与领导审批」跨部门泳道图，包含销售、SE-009 合同预审员、法务复核、总经理审批四条泳道。",
		},
		{
			ID: "se-005", Badge: "SE-005", Name: "部署机器人", Category: "研发提效", Role: "自动化部署", Archetype: "巡检执行",
			Template: "workflow_hitl", ExecutionMode: "local_daemon", NetworkZone: "office-dev", Icon: "rocket", Color: "#2563eb",
			Duty: "自动调用技能完成系统全流程自动化部署，简化人工操作，提升交付与运维效率",
			Status: "试运行", Supervisor: "马杰（DevOps）", CoCreator: "赵伟（交付部）", Model: "deepseek-v3.2", EinoMode: "Eino Graph + HITL",
			ActiveRevisionVer: "v1.2", BudgetTokens: 1200000, UsedTokens: 480000, ClosedLoopRate: 86, HumanInterventionRate: 14, AvgDurationSec: 41.5, TasksCompleted: 53,
			Guardrails: []string{"所有生产环境部署、镜像切换、数据库迁移必须 100% 挂起等待人工审批", "部署前必须执行健康检查与回滚快照确认，缺少回滚点直接阻塞", "密钥与部署凭证仅通过网关注入，严禁打印在 Trace 日志中"},
			Skills:     []SkillRef{{Name: "release-preflight-check", Ver: "v1.3", Desc: "核验镜像摘要、环境变量、回滚 Tag 与变更窗"}, {Name: "rolling-deploy-skill", Ver: "v1.5", Desc: "按灰度批次执行发布并实时拉取就绪探针"}},
			ToolsAllowlist: []ToolPolicy{{Name: "ci_inspect_release", Connector: "Git / CI/CD 部署 MCP", HITL: false}, {Name: "monitor_probe_health", Connector: "监控告警巡检 MCP", HITL: false}, {Name: "k8s_prod_rollout", Connector: "Git / CI/CD 部署 MCP", HITL: true}},
			KnowledgeBuckets: []string{"deployment_runbooks", "rollback_playbooks"},
			SamplePrompt:     "准备 v2.4.0 订单中心生产灰度发布计划，先做依赖与回滚点预检，然后提交生产发布人工审批。",
		},
		{
			ID: "se-006", Badge: "SE-006", Name: "服务巡检卫士", Category: "交付运维", Role: "服务运维", Archetype: "巡检执行",
			Template: "agent_routine", ExecutionMode: "remote_mcp", NetworkZone: "prod-hz", Icon: "shield", Color: "#14b8a6",
			Duty: "定期检测客户服务器与系统运行状态，预警系统异常，生成体检报告",
			Status: "已上岗", Supervisor: "高远（运维组）", CoCreator: "王磊（客户成功）", Model: "deepseek-v3.2", EinoMode: "Routine + ReAct",
			ActiveRevisionVer: "v1.4", BudgetTokens: 1600000, UsedTokens: 1190000, ClosedLoopRate: 91, HumanInterventionRate: 9, AvgDurationSec: 18.2, TasksCompleted: 326,
			Guardrails: []string{"严禁自动执行重启服务器、清空磁盘、杀生产进程等破坏性命令", "仅通过只读监控接口采数，发现 P1 级异常时发起应急工单审批", "体检报告中客户内网 IP 与主机凭证须做脱敏处理"},
			Skills:     []SkillRef{{Name: "host-health-audit", Ver: "v2.1", Desc: "采集 CPU/内存/磁盘/IO/证书过期并计算健康分"}, {Name: "anomaly-root-cause", Ver: "v1.4", Desc: "关联日志峰值与发布时间线，给出可验证归因"}},
			ToolsAllowlist: []ToolPolicy{{Name: "monitor_fetch_metrics", Connector: "监控告警巡检 MCP", HITL: false}, {Name: "monitor_query_logs", Connector: "监控告警巡检 MCP", HITL: false}, {Name: "ticket_create_p1", Connector: "飞书 / 钉钉 / 企微 IM MCP", HITL: true}},
			KnowledgeBuckets: []string{"sla_thresholds", "ops_troubleshooting_sop"}, Routines: []RoutineSpec{{Name: "客户节点每日晨检", Cron: "0 7 * * *"}, {Name: "SSL 证书到期周检", Cron: "0 8 * * 5"}},
			SamplePrompt: "对华东 3 个客户集群执行早间服务巡检，标出 CPU/磁盘/证书异常并生成结构化体检报告；发现 P1 异常时挂起建单审批。",
		},
		{
			ID: "se-007", Badge: "SE-007", Name: "行业情报员", Category: "交付运维", Role: "情报收集", Archetype: "知识检索",
			Template: "workflow_hitl", ExecutionMode: "builtin_eino", NetworkZone: "default", Icon: "radar", Color: "#2dd4bf",
			Duty: "定期收集不同类型的行业情报与热点分析，推送至公司各群",
			Status: "已上岗", Supervisor: "许诺（战略运营）", CoCreator: "Angela（AI 计划）", Model: "qwen-2.5-max", EinoMode: "Routine + Summarize",
			ActiveRevisionVer: "v1.1", BudgetTokens: 1000000, UsedTokens: 640000, ClosedLoopRate: 95, HumanInterventionRate: 5, AvgDurationSec: 22.7, TasksCompleted: 89,
			Guardrails: []string{"每条情报必须附原始来源与发布日期，严禁编造数据或传闻", "对外群/全员大群批量推送前需经负责人快速审批确认", "自动过滤重复稿件与软文推广，标注对本企业业务的影响等级"},
			Skills:     []SkillRef{{Name: "intel-dedup-rank", Ver: "v1.3", Desc: "多源热点去重、可信度打分与影响面标签"}, {Name: "briefing-formatter", Ver: "v1.2", Desc: "按管理层/销售/研发不同群偏好生成精简简报"}},
			ToolsAllowlist: []ToolPolicy{{Name: "kb_search_topics", Connector: "知识库 RAG MCP", HITL: false}, {Name: "intel_fetch_feeds", Connector: "监控告警巡检 MCP", HITL: false}, {Name: "im_broadcast_group", Connector: "飞书 / 钉钉 / 企微 IM MCP", HITL: true}},
			KnowledgeBuckets: []string{"competitor_watchlist", "industry_policy_archive"}, Routines: []RoutineSpec{{Name: "行业晨报生成", Cron: "30 8 * * 1-5"}},
			SamplePrompt: "汇总近 7 天行业招投标、竞品 AI 动态与监管政策热点，输出分级简报并待批推送至业务群。",
		},
		{
			ID: "se-008", Badge: "SE-008", Name: "产品知识专家", Category: "商务法务", Role: "产品问答", Archetype: "知识检索",
			Template: "rag_agent", ExecutionMode: "builtin_eino", NetworkZone: "default", Icon: "book", Color: "#f59e0b",
			Duty: "问不倒的产品知识专家，熟悉公司所有产品的设计逻辑与常见问题答案",
			Status: "已上岗", Supervisor: "唐静（产品中心）", CoCreator: "何斌（售前部）", Model: "deepseek-v3.2", EinoMode: "RAG + Citations",
			ActiveRevisionVer: "v1.5", BudgetTokens: 1400000, UsedTokens: 820000, ClosedLoopRate: 93, HumanInterventionRate: 7, AvgDurationSec: 5.9, TasksCompleted: 412,
			Guardrails: []string{"所有回答必须引用具体产品文档编号与版本，无依据时明确回复“知识库暂未收录”", "禁止对外承诺未立项的路线图功能或私自报价折扣", "严格遵循知识分桶权限，不向售前泄露内部成本与源码逻辑"},
			Skills:     []SkillRef{{Name: "hybrid-rag-cite", Ver: "v2.2", Desc: "BM25 + 语义向量混合检索并生成页码/段落级引用"}, {Name: "faq-gap-reporter", Ver: "v1.0", Desc: "自动归档未命中问题，每周回流给产品经理补齐"}},
			ToolsAllowlist:   []ToolPolicy{{Name: "kb_hybrid_search", Connector: "知识库 RAG MCP", HITL: false}, {Name: "kb_read_chunk", Connector: "知识库 RAG MCP", HITL: false}},
			KnowledgeBuckets: []string{"product_prd_wiki", "presale_faq_gold", "version_release_notes"},
			SamplePrompt:     "客户询问“多租户私有化部署是否支持单点登录与审计日志保留 180 天？”，请基于最新产品文档作答并附引用来源。",
		},
		{
			ID: "se-009", Badge: "SE-009", Name: "合同预审员", Category: "商务法务", Role: "合同审核", Archetype: "审核单据",
			Template: "workflow_hitl", ExecutionMode: "builtin_eino", NetworkZone: "default", Icon: "scale", Color: "#fbbf24",
			Duty: "帮助销售预审合同核心条款，在提交公司领导审批前提前修正常见问题",
			Status: "试运行", Supervisor: "陆明（法务合规）", CoCreator: "宋佳（销售部）", Model: "deepseek-v3.2", EinoMode: "Eino Graph + HITL",
			ActiveRevisionVer: "v1.3", BudgetTokens: 2000000, UsedTokens: 1540000, ClosedLoopRate: 84, HumanInterventionRate: 16, AvgDurationSec: 26.4, TasksCompleted: 97,
			Guardrails: []string{"AI 预审结论仅作为风险提示与修正建议，不可替代法务正式签批", "凡涉及违约金 > 合同额 20%、知识产权归属转移、无限连带责任强制标红并挂起", "合同文本进大模型前须脱敏客户统一信用代码、银行账号与法人证件号", "审批恢复时严格继承原销售发起人权限，禁止越权借用法务权限"},
			Skills:     []SkillRef{{Name: "contract-clause-audit", Ver: "v1.8", Desc: "对照公司 32 条红线检查付款周期、违约责任、验收与 IP"}, {Name: "redline-diff-writer", Ver: "v1.3", Desc: "输出“原文 vs 建议修订”对比与谈判替代口径"}},
			ToolsAllowlist: []ToolPolicy{{Name: "doc_parse_contract", Connector: "企业文档解析与 VLM MCP", HITL: false}, {Name: "kb_search_legal_rules", Connector: "知识库 RAG MCP", HITL: false}, {Name: "oa_submit_legal_review", Connector: "CRM / ERP 经营数据 MCP", HITL: true}},
			KnowledgeBuckets: []string{"legal_redlines_v3", "standard_contract_templates", "past_dispute_cases"},
			SamplePrompt:     "预审《某医疗集团数字化平台二期合同（草案）》中的付款节点、违约金上限、知识产权及数据安全条款，生成修订 Diff 并待我确认后提审。",
		},
		{
			ID: "se-010", Badge: "SE-010", Name: "业务哨兵", Category: "职能支持", Role: "经营监测", Archetype: "巡检执行",
			Template: "supervisor", ExecutionMode: "builtin_eino", NetworkZone: "default", Icon: "bell", Color: "#a78bfa",
			Duty: "跟进销售、合同、开票、收款、项目执行等全业务过程，自动监测异常事件、发起群聊并持续跟踪至闭环",
			Status: "试运行", Supervisor: "叶青（经营分析）", CoCreator: "程刚（交付总监）", Model: "deepseek-v3.2", EinoMode: "Routine + Graph",
			ActiveRevisionVer: "v1.2", BudgetTokens: 2200000, UsedTokens: 1890000, ClosedLoopRate: 79, HumanInterventionRate: 21, AvgDurationSec: 16.5, TasksCompleted: 118,
			Guardrails: []string{"自动拉起跨部门异常催办群聊前必须经过负责人审批确认", "可调用 SE-001 SQL 工程师进行只读查数，子代理权限强制锁定只读", "严禁对外直接发送催款通知给客户"},
			Skills:     []SkillRef{{Name: "biz-funnel-anomaly", Ver: "v1.5", Desc: "监测签约→开票→回款→验收四段链路卡顿与逾期"}, {Name: "escalation-tracker", Ver: "v1.2", Desc: "维护闭环跟进清单，每日复核责任人处理进展"}},
			ToolsAllowlist: []ToolPolicy{{Name: "crm_query_pipeline", Connector: "CRM / ERP 经营数据 MCP", HITL: false}, {Name: "delegate_sql_engineer", Connector: "只读业务数据库 MCP", HITL: false}, {Name: "im_create_alert_group", Connector: "飞书 / 钉钉 / 企微 IM MCP", HITL: true}},
			KnowledgeBuckets: []string{"biz_sla_rules", "collection_escalation_policy"}, Routines: []RoutineSpec{{Name: "每日经营卡点扫描", Cron: "0 8 * * 1-5"}},
			SamplePrompt: "扫描近 30 天“已开票未收款超 45 天”且“项目已上线”的异常单据，定位责任人与风险金额，挂起审批拉起闭环跟踪群。",
		},
		{
			ID: "se-011", Badge: "SE-011", Name: "工时管家", Category: "职能支持", Role: "工时管理", Archetype: "审核单据",
			Template: "agent_routine", ExecutionMode: "builtin_eino", NetworkZone: "default", Icon: "clock", Color: "#8b5cf6",
			Duty: "帮助实施顾问与技术顾问管理项目工时",
			Status: "待认领", Supervisor: "待认领", CoCreator: "实施交付组（待确认）", Model: "deepseek-v3.2", EinoMode: "ReAct + Routine",
			ActiveRevisionVer: "v0.1", BudgetTokens: 800000, UsedTokens: 0, ClosedLoopRate: 0, HumanInterventionRate: 0, AvgDurationSec: 0, TasksCompleted: 0,
			Guardrails: []string{"工时批量填报或调整必须由本人/项目经理二次确认", "禁止跨项目挪用预算工时，发现超投入 > 15% 需预警"},
			Skills:     []SkillRef{{Name: "timesheet-nudge", Ver: "v0.1 (草案)", Desc: "按周汇总未填报人员与工时异常项并生成提醒草稿"}, {Name: "project-burn-rate", Ver: "v0.1 (草案)", Desc: "比对合同人天与实际消耗，预测交付偏差"}},
			ToolsAllowlist:   []ToolPolicy{{Name: "erp_read_timesheet", Connector: "CRM / ERP 经营数据 MCP", HITL: false}, {Name: "im_remind_members", Connector: "飞书 / 钉钉 / 企微 IM MCP", HITL: true}},
			KnowledgeBuckets: []string{"project_timesheet_policy"}, Routines: []RoutineSpec{{Name: "周五工时核对提醒", Cron: "0 16 * * 5"}},
			SamplePrompt: "汇总本周实施与技术顾问未提交工时名单及超人天预警项目，生成工时确认清单草稿。",
		},
		{
			ID: "se-012", Badge: "SE-012", Name: "档案管家", Category: "职能支持", Role: "档案管理", Archetype: "知识检索",
			Template: "rag_agent", ExecutionMode: "builtin_eino", NetworkZone: "default", Icon: "archive", Color: "#c084fc",
			Duty: "合同、验收报告、上线报告等归档文件的快速检索、脱敏处理与下载",
			Status: "试运行", Supervisor: "韩雪（综合行政）", CoCreator: "法务与交付部", Model: "deepseek-v3.2", EinoMode: "RAG + Policy Guard",
			ActiveRevisionVer: "v1.1", BudgetTokens: 1100000, UsedTokens: 460000, ClosedLoopRate: 89, HumanInterventionRate: 11, AvgDurationSec: 8.1, TasksCompleted: 73,
			Guardrails: []string{"所有下载外发件默认强制执行脱敏规则（金额/身份证/银行卡/联系人）", "密级为“核心/涉密”的原件或大批量打包下载强制审批留痕", "下载链接默认有效期 2 小时并附加查看人水印信息"},
			Skills:     []SkillRef{{Name: "archive-meta-search", Ver: "v1.2", Desc: "支持按客户、年份、文档类型、项目编号精准检索归档件"}, {Name: "pii-redaction-engine", Ver: "v1.5", Desc: "正则 + 语义实体双层脱敏并输出脱敏前后对比报告"}},
			ToolsAllowlist:   []ToolPolicy{{Name: "archive_search_index", Connector: "企业文档解析与 VLM MCP", HITL: false}, {Name: "archive_preview_redacted", Connector: "企业文档解析与 VLM MCP", HITL: false}, {Name: "archive_issue_download", Connector: "企业文档解析与 VLM MCP", HITL: true}},
			KnowledgeBuckets: []string{"archive_contracts", "archive_acceptance_reports", "archive_golive_reports"},
			SamplePrompt:     "检索 2026 年“智康医疗”项目的验收报告与上线报告，完成脱敏处理并申请生成临时下载链接。",
		},
		{
			ID: "se-013", Badge: "SE-013", Name: "智能报销助理", Category: "职能支持", Role: "财务报销", Archetype: "审核单据",
			Template: "workflow_hitl", ExecutionMode: "builtin_eino", NetworkZone: "default", Icon: "receipt", Color: "#e879f9",
			Duty: "识别各类发票与辅助单据，自动完成报销单填报",
			Status: "共创中", Supervisor: "待认领（财务 IT）", CoCreator: "王芳（财务部）", Model: "qwen-vl-max", EinoMode: "VLM + Form + HITL",
			ActiveRevisionVer: "v1.0", BudgetTokens: 1300000, UsedTokens: 310000, ClosedLoopRate: 82, HumanInterventionRate: 18, AvgDurationSec: 14.3, TasksCompleted: 45,
			Guardrails: []string{"严禁跳过抬头核对、税号一致性、重复发票查重与差标校验", "仅自动生成“报销单草稿”，正式提交财务审批流前必须由申请人确认", "超标准金额或无合规附件的单据自动标黄拦截"},
			Skills:     []SkillRef{{Name: "invoice-vlm-extract", Ver: "v1.1", Desc: "通过多模态模型识别增值税票、火车票、网约车行程单"}, {Name: "expense-policy-check", Ver: "v1.0", Desc: "核验城市住宿标准、抬头税号与连号/重复报销风险"}},
			ToolsAllowlist:   []ToolPolicy{{Name: "vlm_parse_invoice", Connector: "企业文档解析与 VLM MCP", HITL: false}, {Name: "finance_check_duplicate", Connector: "财务报销系统 MCP", HITL: false}, {Name: "finance_submit_claim", Connector: "财务报销系统 MCP", HITL: true}},
			KnowledgeBuckets: []string{"finance_expense_standard_2026", "tax_title_whitelist"},
			SamplePrompt:     "识别这 4 张北京出差发票与行程单，完成抬头/重复性/差标校验并生成报销单草稿，等待确认提交。",
		},
		{
			ID: "se-014", Badge: "SE-014", Name: "制度百事通", Category: "职能支持", Role: "行政后勤", Archetype: "知识检索",
			Template: "rag_agent", ExecutionMode: "builtin_eino", NetworkZone: "default", Icon: "compass", Color: "#94a3b8",
			Duty: "行政、财务、人事等制度咨询与答疑",
			Status: "已上岗", Supervisor: "韩雪（综合行政）", CoCreator: "人事与财务部", Model: "deepseek-v3.2", EinoMode: "RAG + Citations",
			ActiveRevisionVer: "v1.4", BudgetTokens: 900000, UsedTokens: 520000, ClosedLoopRate: 96, HumanInterventionRate: 4, AvgDurationSec: 4.2, TasksCompleted: 538,
			Guardrails: []string{"所有制度回答必须标注条款章节与生效日期，过期制度自动过滤", "涉及个人薪资、绩效、处分隐私问题禁止代答，引导联系 HRBP", "遇到跨制度冲突时列出双方原文并提示提交人工核实"},
			Skills:     []SkillRef{{Name: "policy-qa-grounded", Ver: "v1.9", Desc: "覆盖行政/财务/人事三桶制度的精确章节引用问答"}, {Name: "hr-handoff-router", Ver: "v1.0", Desc: "识别敏感人事咨询并一键路由给对应窗口人"}},
			ToolsAllowlist:   []ToolPolicy{{Name: "kb_search_policies", Connector: "知识库 RAG MCP", HITL: false}, {Name: "im_route_hr_contact", Connector: "飞书 / 钉钉 / 企微 IM MCP", HITL: false}},
			KnowledgeBuckets: []string{"admin_handbook_2026", "finance_rules_2026", "hr_leave_benefits_2026"},
			SamplePrompt:     "司龄满 3 年未休完的年假如何折算或结转？请同时说明申请截止时间与审批流，并附上制度条款来源。",
		},
	}
}

func einoModeOrDefault() string { return "ReAct + Graph" }

func (s *Store) seedTasks(ctx context.Context) error {
	type seedT struct {
		task     Task
		steps    []TraceEvent
		approval *ApprovalRecord
		artifact *ArtifactRecord
	}

	items := []seedT{
		{
			task: Task{
				ID: "TW-1042", EmployeeID: "se-005", RevisionVer: "v1.2", ExecutionMode: "local_daemon", NetworkZone: "office-dev",
				Title: "v2.4.0 订单中心生产环境灰度发布与回滚预检", Status: "waiting_approval", Priority: "urgent", Trigger: "人工指派",
				RequesterID: "u-majie", Requester: "马杰", RequesterRole: "DevOps 主管", CheckpointID: "eino-chk-99402a", DurationSec: 38.4, TokensUsed: 18420,
				CreatedAt: "2026-12-29 17:42", Prompt: "准备 v2.4.0 订单中心生产灰度发布计划，先做镜像摘要、依赖与回滚点预检，然后提交生产发布人工审批。",
			},
			steps: []TraceEvent{
				{Name: "Eino Graph · load_profile", Kind: "system", LatencyMs: 42, Detail: detailOr(), IO: `{"employee":"SE-005","revision":"v1.2","requester":"majie"}`},
				{Name: "Tool · ci_inspect_release", Kind: "tool", LatencyMs: 1240, Detail: "只读核验镜像摘要、Schema 兼容性与变更窗", IO: `{"image":"harbor.example.local/order:v2.4.0","rollbackTag":"v2.3.8","window":"OK"}`},
				{Name: "Tool · monitor_probe_health", Kind: "tool", LatencyMs: 880, Detail: "采集当前生产节点基准 QPS / P99 / 错误率", IO: `{"qps":412,"p99Ms":118,"errorRate":"0.02%"}`},
				{Name: "LLM · generate_rollout_plan", Kind: "llm", LatencyMs: 3610, Tokens: 18420, Detail: "生成 3 阶段灰度发布与回滚校验清单", IO: `{"strategy":"10% -> 50% -> 100%","autoRollback":true}`},
				{Name: "HITL Gate · k8s_prod_rollout", Kind: "hitl", LatencyMs: 0, Detail: "命中高危写操作红线：生产环境发布已持久化 Eino Checkpoint，等待审批", IO: `{"action":"k8s_prod_rollout","env":"production","batch":"10%"}`},
			},
			approval: &ApprovalRecord{
				ID: "AP-8801", TaskID: "TW-1042", EmployeeID: "se-005", CheckpointID: "eino-chk-99402a", InterruptID: "seed-int-8801",
				OriginalRequesterID: "u-majie", OriginalRequester: "马杰", RequesterRole: "DevOps 主管",
				Tool: "k8s_prod_rollout", Risk: "高危",
				Summary: "即将向生产环境 order-center 命名空间发起 10% 灰度滚动发布（v2.3.8 → v2.4.0）",
				Args:    "{\n  \"cluster\": \"prod-hz-01\",\n  \"service\": \"order-center\",\n  \"targetImage\": \"harbor.example.local/order:v2.4.0\",\n  \"canaryPercent\": 10,\n  \"rollbackTag\": \"v2.3.8\"\n}",
			},
			artifact: &ArtifactRecord{
				TaskID: "TW-1042", EmployeeID: "se-005", Type: "deploy_plan", Title: "v2.4.0 生产灰度发布计划与预检报告",
				Payload: map[string]any{
					"checks": []map[string]string{
						{"item": "镜像签名与漏洞扫描", "status": "pass", "note": "Trivy Critical: 0 / High: 0"},
						{"item": "数据库变更向后兼容", "status": "pass", "note": "仅新增可空列，无锁表风险"},
						{"item": "历史稳定回滚快照", "status": "pass", "note": "v2.3.8 镜像与 Helm Values 已校验"},
						{"item": "当前变更时间窗", "status": "pass", "note": "18:00–22:00 低峰窗内"},
					},
					"stages": []map[string]string{
						{"stage": "阶段 1 · 金丝雀 10%", "pods": "1/6", "wait": "10 分钟", "gate": "错误率 < 0.1% 且 P99 < 250ms"},
						{"stage": "阶段 2 · 扩量 50%", "pods": "3/6", "wait": "15 分钟", "gate": "业务下单成功率 ≥ 99.95%"},
						{"stage": "阶段 3 · 全量 100%", "pods": "6/6", "wait": "收口观察 20 分钟", "gate": "通知值班群并归档变更单"},
					},
				},
			},
		},
		{
			task: Task{
				ID: "TW-1041", EmployeeID: "se-009", RevisionVer: "v1.3", ExecutionMode: "builtin_eino", NetworkZone: "default",
				Title: "预审《智康医疗二期数字化平台合同（草案）》风险条款", Status: "waiting_approval", Priority: "high", Trigger: "人工上传",
				RequesterID: "u-songjia", Requester: "宋佳", RequesterRole: "大客户销售", CheckpointID: "eino-chk-99387f", DurationSec: 26.4, TokensUsed: 24600,
				CreatedAt: "2026-12-29 17:15", Prompt: "预审《某医疗集团数字化平台二期合同（草案）》中的付款节点、违约金上限、知识产权及数据安全条款，生成修订 Diff 并待我确认后提审。",
			},
			steps: []TraceEvent{
				{Name: "Guard · pii_redaction", Kind: "system", LatencyMs: 95, Detail: "入模前已自动脱敏：法人身份证 1 处、开户行账号 2 处、信用代码 1 处", IO: `{"maskedCount":4,"policy":"legal_strict_v2"}`},
				{Name: "Tool · doc_parse_contract", Kind: "tool", LatencyMs: 2410, Detail: "解析 28 页合同正文与 3 份附件表格，抽取 41 条核心条款", IO: `{"pages":28,"clauses":41,"tables":6}`},
				{Name: "Tool · kb_search_legal_rules", Kind: "tool", LatencyMs: 630, Detail: "匹配公司《2026 合同法务红线库 v3》32 条校验规则", IO: `{"matchedRules":32,"highRiskHits":2,"mediumHits":2}`},
				{Name: "LLM · redline_diff_writer", Kind: "llm", LatencyMs: 4920, Tokens: 24600, Detail: "输出条款级风险评级、修订对比 Diff 与谈判话术", IO: `{"overallRisk":"HIGH","score":62}`},
				{Name: "HITL Gate · oa_submit_legal_review", Kind: "hitl", LatencyMs: 0, Detail: "提交 OA 法务正式审批前强制等待销售确认修订版本", IO: `{"oaFlow":"CONTRACT_LEGAL_PRECHECK","docId":"CT-2026-089"}`},
			},
			approval: &ApprovalRecord{
				ID: "AP-8802", TaskID: "TW-1041", EmployeeID: "se-009", CheckpointID: "eino-chk-99387f", InterruptID: "seed-int-8802",
				OriginalRequesterID: "u-songjia", OriginalRequester: "宋佳", RequesterRole: "大客户销售",
				Tool: "oa_submit_legal_review", Risk: "高危",
				Summary: "检测到 2 项法务红线冲突（违约金 35% 超标、通用组件 IP 移交），请确认按建议修订稿提审 OA",
				Args:    "{\n  \"contractNo\": \"CT-2026-089\",\n  \"customer\": \"智康医疗（已脱敏）\",\n  \"acceptSuggestedDiff\": true,\n  \"escalateTo\": \"法务总监 · 陆明\"\n}",
			},
			artifact: &ArtifactRecord{
				TaskID: "TW-1041", EmployeeID: "se-009", Type: "contract_review", Title: "合同核心条款预审报告（风险分：62 / 100 · 需修正）",
				Payload: map[string]any{
					"clauses": []map[string]string{
						{"clause": "第 7.2 条 · 违约责任", "level": "high", "issue": "约定单方违约金为合同总额 35%，超出公司红线（≤ 20%）", "before": "若乙方逾期交付超 15 日，按合同总额 35% 支付违约金，并承担全部间接损失。", "after": "若乙方逾期交付超 15 日，每逾期一日按延迟部分金额 0.1% 计收，累计上限不超过合同总额 15%，不含间接损失。"},
						{"clause": "第 9.1 条 · 知识产权", "level": "high", "issue": "将我方底层通用平台组件 IP 一并转让给甲方", "before": "本项目开发及涉及的全部源代码、平台框架知识产权均归甲方独占所有。", "after": "甲方定制化业务需求代码归甲方所有；乙方既有平台底座与通用组件 IP 仍归乙方，授予甲方永久非独占使用权。"},
						{"clause": "第 5.4 条 · 付款账期", "level": "mid", "issue": "尾款 40% 绑定“终验后 90 个工作日”，回款周期过长", "before": "终验合格并开具全额发票后 90 个工作日内支付 40% 尾款。", "after": "终验合格后 15 个工作日内支付 30% 验收款，余 10% 质保金于上线满 12 个月后 15 个工作日内付清。"},
						{"clause": "第 11.3 条 · 数据脱敏", "level": "low", "issue": "合规条款完整，符合等保三级与不出域要求", "before": "乙方仅在授权范围内处理脱敏后业务数据。", "after": "保留原条款（无需修订）。"},
					},
				},
			},
		},
		{
			task: Task{
				ID: "TW-1040", EmployeeID: "se-010", RevisionVer: "v1.2", ExecutionMode: "builtin_eino", NetworkZone: "default",
				Title: "逾期回款（>45天）异常扫描与拉群升级跟进", Status: "waiting_approval", Priority: "high", Trigger: "Cron 定时",
				RequesterID: "u-yeqing", Requester: "叶青", RequesterRole: "经营分析", CheckpointID: "eino-chk-99310b", DurationSec: 16.5, TokensUsed: 15280,
				CreatedAt: "2026-12-29 08:01", Prompt: "扫描近 30 天“已开票未收款超 45 天”且“项目已上线”的异常单据，定位责任人与风险金额，挂起审批拉起闭环跟踪群。",
			},
			steps: []TraceEvent{
				{Name: "Tool · crm_query_pipeline", Kind: "tool", LatencyMs: 740, Detail: "读取 CRM/ERP 应收账款视图，筛选开票超 45 天单据", IO: `{"overdueCount":3,"totalRiskAmt":"¥184.5万"}`},
				{Name: "Subagent · SE-001 (readonly)", Kind: "tool", LatencyMs: 1410, Tokens: 6120, Detail: "委派 SQL 工程师只读核对回款流水（子代理强降只读权限）", IO: `{"verified":true,"partialPaidAmt":"¥12.0万"}`},
				{Name: "LLM · build_escalation_plan", Kind: "llm", LatencyMs: 2210, Tokens: 9160, Detail: "汇总 3 笔高风险逾期项并拟定群聊通知正文", IO: `{"groupsToCreate":1}`},
				{Name: "HITL Gate · im_create_alert_group", Kind: "hitl", LatencyMs: 0, Detail: "跨部门自动拉群并 @负责人 需经经营分析负责人批准", IO: `{"groupName":"[哨兵预警] 2026Q4 逾期回款闭环-3笔"}`},
			},
			approval: &ApprovalRecord{
				ID: "AP-8803", TaskID: "TW-1040", EmployeeID: "se-010", CheckpointID: "eino-chk-99310b", InterruptID: "seed-int-8803",
				OriginalRequesterID: "u-yeqing", OriginalRequester: "叶青", RequesterRole: "经营分析",
				Tool: "im_create_alert_group", Risk: "中危",
				Summary: "申请自动创建飞书/钉钉/企微催办跟踪群，拉入 5 位责任人持续跟踪至闭环（¥184.5 万）",
				Args:    "{\n  \"channel\": \"feishu\",\n  \"groupName\": \"[哨兵预警] 2026Q4 逾期回款闭环-3笔\",\n  \"members\": [\"宋佳\", \"郑琳\", \"王芳\", \"叶青\", \"程刚\"]\n}",
			},
			artifact: &ArtifactRecord{
				TaskID: "TW-1040", EmployeeID: "se-010", Type: "sentinel_timeline", Title: "全业务链路异常监测看板（3 笔待闭环 · ¥184.5 万）",
				Payload: map[string]any{
					"events": []map[string]any{
						{"code": "AR-2026-114", "customer": "华瑞健康科技", "stage": "已开票→未收款", "overdueDays": 68, "amount": "¥96.0 万", "owner": "宋佳", "risk": "high", "note": "客户财务反馈等待内部预算追加"},
						{"code": "AR-2026-129", "customer": "滨海妇幼集团", "stage": "已上线→未终验", "overdueDays": 52, "amount": "¥54.5 万", "owner": "郑琳", "risk": "high", "note": "缺失 1 份压力测试签字单导致卡点"},
						{"code": "AR-2026-135", "customer": "青城体检中心", "stage": "已开票→部分回款", "overdueDays": 47, "amount": "¥34.0 万", "owner": "宋佳", "risk": "mid", "note": "首期款已收 ¥12 万，尾款待对账"},
					},
				},
			},
		},
		{
			task: Task{
				ID: "TW-1039", EmployeeID: "se-006", RevisionVer: "v1.4", ExecutionMode: "remote_mcp", NetworkZone: "prod-hz",
				Title: "华东 3 客户生产集群早间巡检体检与 P1 预警", Status: "waiting_approval", Priority: "urgent", Trigger: "Cron 定时",
				RequesterID: "u-gaoyuan", Requester: "高远", RequesterRole: "运维负责人", CheckpointID: "eino-chk-99291e", DurationSec: 18.2, TokensUsed: 11850,
				CreatedAt: "2026-12-29 07:02", Prompt: "对华东 3 个客户集群执行早间服务巡检，标出 CPU/磁盘/证书异常并生成结构化体检报告；发现 P1 异常时挂起建单审批。",
			},
			steps: []TraceEvent{
				{Name: "Tool · monitor_fetch_metrics", Kind: "tool", LatencyMs: 1150, Detail: "采集 3 个集群 24 台节点的 CPU/内存/磁盘/SSL 指标（IP 已脱敏）", IO: `{"clusters":3,"nodes":24,"abnormalNodes":2}`},
				{Name: "Tool · monitor_query_logs", Kind: "tool", LatencyMs: 1320, Detail: "关联近 6h 错误日志峰值，定位慢查询与日志未轮转", IO: `{"diskFullEtaDays":4,"certExpireDays":9}`},
				{Name: "LLM · compile_health_report", Kind: "llm", LatencyMs: 2890, Tokens: 11850, Detail: "生成 3 客户健康评分与优先处置建议", IO: `{"avgScore":83,"p1Count":1}`},
				{Name: "HITL Gate · ticket_create_p1", Kind: "hitl", LatencyMs: 0, Detail: "拟创建 P1 应急工单派发值班运维，等待人工确认", IO: `{"severity":"P1","cluster":"hz-cust-b"}`},
			},
			approval: &ApprovalRecord{
				ID: "AP-8804", TaskID: "TW-1039", EmployeeID: "se-006", CheckpointID: "eino-chk-99291e", InterruptID: "seed-int-8804",
				OriginalRequesterID: "u-gaoyuan", OriginalRequester: "高远", RequesterRole: "运维负责人",
				Tool: "ticket_create_p1", Risk: "中危",
				Summary: "客户 B 生产库磁盘使用率达 91%（预计 4 天写满），申请派发 P1 应急扩容/清理工单",
				Args:    "{\n  \"severity\": \"P1\",\n  \"clusterAlias\": \"华东客户-B（已脱敏）\",\n  \"assignee\": \"值班运维组 · 高远\",\n  \"suggestion\": \"启用日志归档策略并扩容数据盘 200GB\"\n}",
			},
			artifact: &ArtifactRecord{
				TaskID: "TW-1039", EmployeeID: "se-006", Type: "health_report", Title: "华东客户集群早间服务体检报告（2026-12-29）",
				Payload: map[string]any{
					"clusters": []map[string]any{
						{"name": "华东客户-A（主机已脱敏）", "score": 96, "cpu": "38%", "mem": "54%", "disk": "49%", "cert": "142 天", "level": "ok", "summary": "运行平稳，各项指标处于健康基线内。"},
						{"name": "华东客户-B（主机已脱敏）", "score": 61, "cpu": "72%", "mem": "81%", "disk": "91%", "cert": "68 天", "level": "danger", "summary": "【P1】/var/lib/pgdata 磁盘达 91%，WAL 未按日归档，预计 4 天打满。"},
						{"name": "华东客户-C（主机已脱敏）", "score": 82, "cpu": "45%", "mem": "60%", "disk": "63%", "cert": "9 天", "level": "warn", "summary": "【P2】入口 HTTPS 证书将于 9 天后到期，建议本周内续签。"},
					},
				},
			},
		},
		{
			task: Task{
				ID: "TW-1038", EmployeeID: "se-012", RevisionVer: "v1.1", ExecutionMode: "builtin_eino", NetworkZone: "default",
				Title: "智康医疗验收与上线报告脱敏处理并申请下载", Status: "waiting_approval", Priority: "medium", Trigger: "人工指派",
				RequesterID: "u-zhoujie", Requester: "周洁", RequesterRole: "实施顾问", CheckpointID: "eino-chk-99104d", DurationSec: 8.1, TokensUsed: 6420,
				CreatedAt: "2026-12-29 16:28", Prompt: "检索 2026 年“智康医疗”项目的验收报告与上线报告，完成脱敏处理并申请生成临时下载链接。",
			},
			steps: []TraceEvent{
				{Name: "Tool · archive_search_index", Kind: "tool", LatencyMs: 380, Detail: "命中 2 份归档文件（密级：内部敏感）", IO: `{"files":2,"classification":"sensitive"}`},
				{Name: "Tool · archive_preview_redacted", Kind: "tool", LatencyMs: 920, Detail: "完成手机号/身份证/金额/账号 14 处自动脱敏替换", IO: `{"maskedEntities":14}`},
				{Name: "HITL Gate · archive_issue_download", Kind: "hitl", LatencyMs: 0, Detail: "涉及敏感归档件外发下载，挂起等待档案管理员审批", IO: `{"expireHours":2}`},
			},
			approval: &ApprovalRecord{
				ID: "AP-8805", TaskID: "TW-1038", EmployeeID: "se-012", CheckpointID: "eino-chk-99104d", InterruptID: "seed-int-8805",
				OriginalRequesterID: "u-zhoujie", OriginalRequester: "周洁", RequesterRole: "实施顾问",
				Tool: "archive_issue_download", Risk: "中危",
				Summary: "申请为《智康医疗验收报告_脱敏版.pdf》等 2 份文件签发 2 小时带水印下载链接",
				Args:    "{\n  \"files\": [\"YS-2026-041_redacted.pdf\", \"SX-2026-042_redacted.pdf\"],\n  \"expireHours\": 2,\n  \"requester\": \"周洁\"\n}",
			},
			artifact: &ArtifactRecord{
				TaskID: "TW-1038", EmployeeID: "se-012", Type: "archive_redaction", Title: "归档文件脱敏前后对比预览（共脱敏 14 处）",
				Payload: map[string]any{
					"files": []map[string]any{
						{"name": "YS-2026-041 · 智康医疗一期验收报告.pdf", "size": "3.2 MB", "masked": 9, "level": "内部敏感"},
						{"name": "SX-2026-042 · 智康医疗上线试运行报告.pdf", "size": "2.1 MB", "masked": 5, "level": "内部敏感"},
					},
					"rawText":      "甲方代表：张伟（联系电话：13812345678，身份证号：31010119880512431X）确认本期平台验收通过。\n合同结算总额：人民币 1,280,000.00 元，指定收款账户：6222 0210 0112 8890 341（开户行：某支行）。",
					"redactedText": "甲方代表：张*（联系电话：138****5678，身份证号：310101********431X）确认本期平台验收通过。\n合同结算总额：人民币 [金额已分级脱敏-L2]，指定收款账户：6222 **** **** **** 341（开户行：[机构已脱敏]）。",
				},
			},
		},
		{
			task: Task{
				ID: "TW-1037", EmployeeID: "se-013", RevisionVer: "v1.0", ExecutionMode: "builtin_eino", NetworkZone: "default",
				Title: "北京出差 4 张发票识别、查重与报销单自动填报", Status: "waiting_approval", Priority: "medium", Trigger: "人工上传",
				RequesterID: "u-xunuo", Requester: "许诺", RequesterRole: "运营经理", CheckpointID: "eino-chk-99021c", DurationSec: 14.3, TokensUsed: 9840,
				CreatedAt: "2026-12-29 15:40", Prompt: "识别这 4 张北京出差发票与行程单，完成抬头/重复性/差标校验并生成报销单草稿，等待确认提交。",
			},
			steps: []TraceEvent{
				{Name: "Tool · vlm_parse_invoice", Kind: "tool", LatencyMs: 3120, Tokens: 6400, Detail: "多模态模型提取 4 张票据结构化字段", IO: `{"parsed":4,"totalAmount":2684.50}`},
				{Name: "Tool · finance_check_duplicate", Kind: "tool", LatencyMs: 410, Detail: "对照历史 12 个月票据库查重 + 2026 差标规则核验", IO: `{"duplicateCount":0,"policyWarnings":1}`},
				{Name: "HITL Gate · finance_submit_claim", Kind: "hitl", LatencyMs: 0, Detail: "已生成报销单草稿，提交财务审批前等待本人复核", IO: `{"draftId":"BX-2026-1229-07"}`},
			},
			approval: &ApprovalRecord{
				ID: "AP-8806", TaskID: "TW-1037", EmployeeID: "se-013", CheckpointID: "eino-chk-99021c", InterruptID: "seed-int-8806",
				OriginalRequesterID: "u-xunuo", OriginalRequester: "许诺", RequesterRole: "运营经理",
				Tool: "finance_submit_claim", Risk: "中危",
				Summary: "核验发现 1 项住宿微超差标提醒（超 ¥40/晚），请确认填写说明后提交财务审批流",
				Args:    "{\n  \"draftId\": \"BX-2026-1229-07\",\n  \"totalAmount\": 2684.50,\n  \"invoiceCount\": 4,\n  \"overStandardNote\": \"客户园区周边高峰期无低价房型\"\n}",
			},
			artifact: &ArtifactRecord{
				TaskID: "TW-1037", EmployeeID: "se-013", Type: "expense_claim", Title: "自动填报报销单草稿（BX-2026-1229-07）",
				Payload: map[string]any{
					"total": "¥2,684.50",
					"items": []map[string]string{
						{"type": "电子客票（高铁）", "no": "G104 · 虹桥→北京南", "date": "2026-12-26", "amount": "¥553.00", "tax": "¥45.66", "check": "ok", "note": "二等座合规"},
						{"type": "电子客票（高铁）", "no": "G119 · 北京南→虹桥", "date": "2026-12-28", "amount": "¥553.00", "tax": "¥45.66", "check": "ok", "note": "二等座合规"},
						{"type": "增值税电子普票（住宿）", "no": "031002300114-882104", "date": "2026-12-28", "amount": "¥1,380.00", "tax": "¥78.11", "check": "warn", "note": "两晚均价 ¥690，超一线城市标 ¥650/晚"},
						{"type": "网约车电子行程单", "no": "DD-20261228-9942", "date": "2026-12-28", "amount": "¥198.50", "tax": "¥5.78", "check": "ok", "note": "抬头税号一致、未重复"},
					},
				},
			},
		},
		{
			task: Task{
				ID: "TW-1036", EmployeeID: "se-001", RevisionVer: "v1.2", ExecutionMode: "builtin_eino", NetworkZone: "default",
				Title: "统计 2026 Q4 各大区新签合同与回款率排行", Status: "done", Priority: "medium", Trigger: "人工指派",
				RequesterID: "u-yeqing", Requester: "叶青", RequesterRole: "经营分析", CheckpointID: "eino-chk-98971a", DurationSec: 11.4, TokensUsed: 9420,
				CreatedAt: "2026-12-29 14:20", Prompt: "统计 2026 年 Q4 各大区新签合同金额、已回款金额与回款率，按回款率降序排列，并给出 SQL 与可视化结果。",
			},
			steps: []TraceEvent{
				{Name: "Tool · db_search_schema", Kind: "tool", LatencyMs: 310, Detail: "检索 dwd_contract_signed 与 dwd_payment_receipt 表结构", IO: `{"tables":["dwd_contract_signed","dwd_payment_receipt"]}`},
				{Name: "LLM · synthesize_sql", Kind: "llm", LatencyMs: 1840, Tokens: 5620, Detail: "按只读规范生成聚合 SQL（带日期分区与 LIMIT）", IO: `{"astGuard":"PASS","readonly":true}`},
				{Name: "Tool · db_run_readonly_sql", Kind: "tool", LatencyMs: 520, Detail: "执行真实只读查询，返回 4 行大区汇总结果", IO: `{"rows":4,"elapsedMs":148}`},
				{Name: "LLM · format_insight", Kind: "llm", LatencyMs: 1490, Tokens: 3800, Detail: "生成 SQL、数据表与柱状对比图", IO: `{"status":"completed"}`},
			},
			artifact: &ArtifactRecord{
				TaskID: "TW-1036", EmployeeID: "se-001", Type: "sql", Title: "Q4 各大区新签合同与回款率分析",
				Payload: map[string]any{
					"astStatus": "只读校验通过 · 真实 SQLite/PG 执行 · LIMIT 1000",
					"sql":       "SELECT\n  c.region_name AS \"大区\",\n  ROUND(SUM(c.contract_amount) / 10000, 2) AS \"新签合同(万)\",\n  ROUND(SUM(COALESCE(p.paid_amount, 0)) / 10000, 2) AS \"已回款(万)\",\n  ROUND(SUM(COALESCE(p.paid_amount, 0)) * 100.0 / NULLIF(SUM(c.contract_amount), 0), 1) AS \"回款率(%)\"\nFROM dwd_contract_signed c\nLEFT JOIN dwd_payment_receipt p\n  ON c.contract_id = p.contract_id AND p.status = 'settled'\nWHERE c.sign_date >= '2026-10-01' AND c.sign_date <= '2026-12-31'\nGROUP BY c.region_name\nORDER BY \"回款率(%)\" DESC\nLIMIT 1000;",
					"rows": []map[string]any{
						{"region": "华东大区", "signed": 1240, "paid": 1091, "rate": 88.0},
						{"region": "华南大区", "signed": 890, "paid": 712, "rate": 80.0},
						{"region": "华北大区", "signed": 760, "paid": 547, "rate": 72.0},
						{"region": "西南大区", "signed": 430, "paid": 279, "rate": 64.9},
					},
				},
			},
		},
		{
			task: Task{
				ID: "TW-1035", EmployeeID: "se-004", RevisionVer: "v1.3", ExecutionMode: "builtin_eino", NetworkZone: "default",
				Title: "绘制《合同签约前预审与领导审批》跨部门泳道图", Status: "done", Priority: "medium", Trigger: "人工指派",
				RequesterID: "u-liuting", Requester: "刘婷", RequesterRole: "业务分析师", CheckpointID: "eino-chk-98920c", DurationSec: 9.8, TokensUsed: 7120,
				CreatedAt: "2026-12-29 13:55", Prompt: "绘制「销售合同签约前预审与领导审批」跨部门泳道图，包含销售、SE-009 合同预审员、法务复核、总经理审批四条泳道。",
			},
			steps: []TraceEvent{
				{Name: "LLM · parse_process_lanes", Kind: "llm", LatencyMs: 1750, Tokens: 4320, Detail: "提取 4 条角色泳道与 6 个关键动作/网关节点", IO: `{"lanes":4,"nodes":6,"decisions":1}`},
				{Name: "Tool · svg_layout_engine", Kind: "tool", LatencyMs: 240, Detail: "校验无孤立节点并生成可交互精修 SVG 泳道图", IO: `{"bpmnCheck":"PASS","editable":true}`},
			},
			artifact: &ArtifactRecord{
				TaskID: "TW-1035", EmployeeID: "se-004", Type: "swimlane", Title: "合同签约前预审与审批泳道图（点击节点可手工精修并持久化）",
				Payload: map[string]any{
					"lanes": []map[string]string{
						{"id": "l1", "name": "销售专员", "color": "#2196f3"},
						{"id": "l2", "name": "SE-009 预审员", "color": "#2dd4bf"},
						{"id": "l3", "name": "法务复核", "color": "#f59e0b"},
						{"id": "l4", "name": "总经理审批", "color": "#a78bfa"},
					},
					"nodes": []map[string]any{
						{"id": "n1", "lane": 0, "col": 0, "label": "上传合同草案", "sub": "触发预审任务"},
						{"id": "n2", "lane": 1, "col": 1, "label": "脱敏+条款核查", "sub": "匹配32条红线"},
						{"id": "n3", "lane": 1, "col": 2, "label": "输出修订 Diff", "sub": "HITL 挂起确认"},
						{"id": "n4", "lane": 0, "col": 3, "label": "确认修订稿", "sub": "提交 OA 流程"},
						{"id": "n5", "lane": 2, "col": 4, "label": "法务终审复核", "sub": "高危项人工签批"},
						{"id": "n6", "lane": 3, "col": 5, "label": "领导批准用印", "sub": "归档 SE-012"},
					},
				},
			},
		},
		{
			task: Task{
				ID: "TW-1034", EmployeeID: "se-002", RevisionVer: "v1.1", ExecutionMode: "builtin_eino", NetworkZone: "default",
				Title: "根据《会员续费冷却期 V2.3》生成配置脚本与回滚 Diff", Status: "done", Priority: "medium", Trigger: "人工指派",
				RequesterID: "u-chentao", Requester: "陈涛", RequesterRole: "产品研发", CheckpointID: "eino-chk-98812f", DurationSec: 28.6, TokensUsed: 14100,
				CreatedAt: "2026-12-29 11:20", Prompt: "根据《会员续费冷却期 V2.3 需求》生成产品参数配置脚本与回滚 Diff，校验是否与现有套餐冲突。",
			},
			steps: []TraceEvent{
				{Name: "Tool · doc_parse_prd", Kind: "tool", LatencyMs: 1120, Detail: "提取冷却期参数规则与适用套餐清单", IO: `{"rulesExtracted":6,"conflicts":0}`},
				{Name: "LLM · generate_config_diff", Kind: "llm", LatencyMs: 3820, Tokens: 14100, Detail: "生成 Dry-Run 配置 Diff 与回滚 SQL", IO: `{"dryRun":true}`},
			},
			artifact: &ArtifactRecord{
				TaskID: "TW-1034", EmployeeID: "se-002", Type: "config_diff", Title: "产品参数配置变更 Diff（Dry-Run · 含回滚语句）",
				Payload: map[string]any{
					"diff": []map[string]string{
						{"type": "ctx", "text": "-- 目标环境：staging / 表：prod_package_rule"},
						{"type": "del", "text": "- cooling_period_days: 7    # 旧版统一冷却期"},
						{"type": "add", "text": "+ cooling_period_days: 14   # V2.3 年卡套餐新规"},
						{"type": "add", "text": "+ allow_pause_auto_activate: true"},
						{"type": "add", "text": "+ pause_max_times_per_year: 2"},
						{"type": "ctx", "text": "-- 自动配对回滚脚本已生成：rollback_v23_cooling.sql"},
					},
				},
			},
		},
		{
			task: Task{
				ID: "TW-1033", EmployeeID: "se-003", RevisionVer: "v1.0", ExecutionMode: "local_daemon", NetworkZone: "office-dev",
				Title: "订单激活与暂停模块 12 条核心回归用例执行", Status: "in_progress", Priority: "medium", Trigger: "Webhook 触发",
				RequesterID: "u-wuhao", Requester: "吴浩", RequesterRole: "QA 组", CheckpointID: "eino-chk-98790e", DurationSec: 34.0, TokensUsed: 12900,
				CreatedAt: "2026-12-29 17:48", Prompt: "执行「订单激活与暂停模块」12 条核心回归用例，输出通过率报告、缺陷清单及新版用户手册草稿。",
			},
			steps: []TraceEvent{
				{Name: "Tool · ci_run_testsuite", Kind: "tool", LatencyMs: 14200, Detail: "正在 staging 沙箱执行 12 条自动化用例（已完成 10/12）", IO: `{"passed":9,"failed":1,"running":2}`},
			},
			artifact: &ArtifactRecord{
				TaskID: "TW-1033", EmployeeID: "se-003", Type: "test_report", Title: "自动化测试实时报告（10/12 已执行 · 1 缺陷待定位）",
				Payload: map[string]any{
					"summary": map[string]int{"total": 12, "passed": 9, "failed": 1, "running": 2},
					"cases": []map[string]any{
						{"id": "TC-01", "name": "新订单即时激活成功", "res": "pass", "ms": 320},
						{"id": "TC-04", "name": "冷却期内重复暂停被拦截", "res": "pass", "ms": 410},
						{"id": "TC-07", "name": "批量服务日期变更边界跨月校验", "res": "fail", "ms": 890, "err": "返回 500：2 月 29 日润年日期校验未捕获"},
						{"id": "TC-11", "name": "手动终止后状态回滚通知", "res": "running", "ms": 0},
					},
				},
			},
		},
		{
			task: Task{
				ID: "TW-1032", EmployeeID: "se-007", RevisionVer: "v1.1", ExecutionMode: "builtin_eino", NetworkZone: "default",
				Title: "2026-12-29 行业晨报：政策与竞品动态汇编", Status: "done", Priority: "low", Trigger: "Cron 定时",
				RequesterID: "u-xunuo", Requester: "许诺", RequesterRole: "运营经理", CheckpointID: "eino-chk-98702a", DurationSec: 22.7, TokensUsed: 8640,
				CreatedAt: "2026-12-29 08:31", Prompt: "汇总近 7 天行业招投标、竞品 AI 动态与监管政策热点，输出分级简报。",
			},
			steps: []TraceEvent{
				{Name: "Tool · intel_fetch_feeds", Kind: "tool", LatencyMs: 4200, Detail: "采集 64 条原始资讯并完成语义去重", IO: `{"fetched":64,"kept":6}`},
				{Name: "LLM · briefing_formatter", Kind: "llm", LatencyMs: 2610, Tokens: 8640, Detail: "按影响等级输出带来源链接的晨报摘要", IO: `{"status":"ready"}`},
			},
			artifact: &ArtifactRecord{
				TaskID: "TW-1032", EmployeeID: "se-007", Type: "intel_brief", Title: "行业情报早报 · 2026-12-29（已去重 64→3 条核心）",
				Payload: map[string]any{
					"items": []map[string]string{
						{"level": "高影响", "tag": "政策合规", "title": "多省卫健委明确 2027 Q1 起强化 AI 辅助办公数据不出域审计", "src": "政务公告 · 2026-12-28", "impact": "利好本企业内网私有化部署与脱敏网关方案"},
						{"level": "中影响", "tag": "竞品动态", "title": "某友商发布数字员工 v3.0，主打合同审核与 OA 审批卡片打通", "src": "行业快讯 · 2026-12-27", "impact": "建议重点宣传我方 SE 体系的权限隔离与版本回放优势"},
						{"level": "观察项", "tag": "招投标", "title": "长三角 3 家区域医疗集团释放 2027 年智能运维采购意向", "src": "招标网 · 2026-12-26", "impact": "已建议同步给华东销售组跟进"},
					},
				},
			},
		},
		{
			task: Task{
				ID: "TW-1031", EmployeeID: "se-008", RevisionVer: "v1.5", ExecutionMode: "builtin_eino", NetworkZone: "default",
				Title: "解答客户：私有化部署 SSO 与 180 天审计日志保留", Status: "done", Priority: "low", Trigger: "IM @触发",
				RequesterID: "u-hebin", Requester: "何斌", RequesterRole: "售前顾问", CheckpointID: "eino-chk-98611b", DurationSec: 5.9, TokensUsed: 4120,
				CreatedAt: "2026-12-29 10:15", Prompt: "客户询问“多租户私有化部署是否支持单点登录与审计日志保留 180 天？”，请基于最新产品文档作答并附引用来源。",
			},
			steps: []TraceEvent{
				{Name: "Tool · kb_hybrid_search", Kind: "tool", LatencyMs: 410, Detail: "BM25 + 向量召回权威产品白皮书切片", IO: `{"hits":2,"topScore":0.91}`},
				{Name: "LLM · grounded_answer", Kind: "llm", LatencyMs: 1210, Tokens: 4120, Detail: "输出带页码与版本引用的答复", IO: `{"citations":2}`},
			},
			artifact: &ArtifactRecord{
				TaskID: "TW-1031", EmployeeID: "se-008", Type: "qa_citations", Title: "产品权威答复（已附 2 处文档引用）",
				Payload: map[string]any{
					"answer": "支持。本企业 V4.2 私有化多租户版内置 OIDC / SAML 2.0 / 飞书与钉钉企业 SSO 集成；审计日志（含审批决策与脱敏调用记录）默认在线保留 180 天，并支持按年冷归档至客户对象存储（最长 3 年）。",
					"citations": []map[string]string{
						{"doc": "《本企业企业级部署白皮书 V4.2》第 4.3 节 · 身份认证", "ref": "P.22 · 生效 2026-12-01"},
						{"doc": "《安全合规与审计日志规范 V2.1》第 2.1 节 · 留存周期", "ref": "P.08 · 生效 2026-11-15"},
					},
				},
			},
		},
		{
			task: Task{
				ID: "TW-1030", EmployeeID: "se-014", RevisionVer: "v1.4", ExecutionMode: "builtin_eino", NetworkZone: "default",
				Title: "咨询：司龄满 3 年年假结转规则与审批截止时间", Status: "done", Priority: "low", Trigger: "人工提问",
				RequesterID: "u-linyue", Requester: "林悦", RequesterRole: "产品设计师", CheckpointID: "eino-chk-98501c", DurationSec: 4.2, TokensUsed: 2980,
				CreatedAt: "2026-12-29 09:42", Prompt: "司龄满 3 年未休完的年假如何折算或结转？请同时说明申请截止时间与审批流，并附上制度条款来源。",
			},
			steps: []TraceEvent{
				{Name: "Tool · kb_search_policies", Kind: "tool", LatencyMs: 280, Detail: "检索《2026 员工考勤与休假管理制度》最新有效版", IO: `{"hits":1,"expiredFiltered":1}`},
				{Name: "LLM · policy_answer", Kind: "llm", LatencyMs: 920, Tokens: 2980, Detail: "输出准确条款解读与流程指引", IO: `{"citations":1}`},
			},
			artifact: &ArtifactRecord{
				TaskID: "TW-1030", EmployeeID: "se-014", Type: "policy_qa", Title: "行政/人事制度精准解答",
				Payload: map[string]any{
					"answer": "1. 司龄满 3 年享法定 + 福利年假合计 8 天/年；\n2. 未休完年假可结转最多 5 天至次年 3 月 31 日前使用，逾期自动清零不折现；\n3. 结转申请截止时间：2027 年 1 月 10 日 18:00 前，审批流：本人提交 → 直属主管 → HRBP 备案。",
					"citations": []map[string]string{
						{"doc": "《2026 本企业员工考勤与休假管理制度》第 5.4 条", "ref": "2026-12-22 更新 · 有效"},
					},
				},
			},
		},
		{
			task: Task{
				ID: "TW-1029", EmployeeID: "se-011", RevisionVer: "v0.1", ExecutionMode: "builtin_eino", NetworkZone: "default",
				Title: "本周实施顾问未填报工时汇总与项目超投入预警", Status: "todo", Priority: "low", Trigger: "蓝图示例",
				RequesterID: "u-admin", Requester: "待认领任务", RequesterRole: "岗位筹备中", CheckpointID: "pending", DurationSec: 0, TokensUsed: 0,
				CreatedAt: "2026-12-29 09:00", Prompt: "汇总本周实施与技术顾问未提交工时名单及超人天预警项目，生成工时确认清单草稿。",
			},
			steps: []TraceEvent{
				{Name: "Queue · awaiting_claim", Kind: "system", LatencyMs: 0, Detail: "该岗位当前处于「待认领」状态，认领工牌后即可接入 ERP 工时接口运行", IO: `{"status":"unclaimed"}`},
			},
			artifact: &ArtifactRecord{
				TaskID: "TW-1029", EmployeeID: "se-011", Type: "timesheet", Title: "项目工时管理模板预览（待认领后接真数据）",
				Payload: map[string]any{
					"rows": []map[string]any{
						{"name": "示例顾问-甲", "project": "智康医疗二期", "planned": 40, "actual": 46, "status": "超投入 +15%"},
						{"name": "示例顾问-乙", "project": "华瑞健康运维", "planned": 40, "actual": 32, "status": "待补录 8h"},
						{"name": "示例顾问-丙", "project": "本企业内部平台", "planned": 40, "actual": 40, "status": "正常已提交"},
					},
				},
			},
		},
		{
			task: Task{
				ID: "TW-1028", EmployeeID: "se-002", RevisionVer: "v1.1", ExecutionMode: "builtin_eino", NetworkZone: "default",
				Title: "客户定制化计费梯度脚本写入 staging 环境（已转人工）", Status: "blocked", Priority: "high", Trigger: "人工指派",
				RequesterID: "u-zhoujie", Requester: "周洁", RequesterRole: "实施顾问", CheckpointID: "eino-chk-98399d", DurationSec: 19.3, TokensUsed: 11200,
				CreatedAt: "2026-12-28 19:12", Prompt: "为客户定制阶梯计费规则生成配置并写入 staging 环境。",
			},
			steps: []TraceEvent{
				{Name: "Tool · config_schema_lookup", Kind: "tool", LatencyMs: 560, Detail: "检测到现网存在未文档化的旧字段 tier_legacy_rate", IO: `{"conflictField":"tier_legacy_rate"}`},
				{Name: "Guard · manual_handoff", Kind: "error", LatencyMs: 0, Detail: "需求文档与历史配置枚举冲突，已触发阻塞并一键转交人工确认", IO: `{"owner":"陈涛","reason":"schema_conflict"}`},
			},
			artifact: &ArtifactRecord{
				TaskID: "TW-1028", EmployeeID: "se-002", Type: "config_diff", Title: "阻塞原因与冲突片段",
				Payload: map[string]any{
					"diff": []map[string]string{
						{"type": "ctx", "text": "-- 检测到字段冲突，已安全中止自动写入"},
						{"type": "del", "text": "- tier_legacy_rate: \"fixed_085\"  # 现网历史配置（文档未提及）"},
						{"type": "add", "text": "+ tier_rate_mode: \"graduated\"    # PRD 新要求"},
					},
				},
			},
		},
	}

	for _, it := range items {
		t := it.task
		t.UpdatedAt = t.CreatedAt
		_, err := s.exec(ctx, `INSERT INTO tasks (id, employee_id, revision_id, revision_ver, execution_mode, network_zone, runner_id, title, prompt, status, priority, trigger_source, requester_id, requester_name, requester_role, checkpoint_id, duration_sec, total_tokens, created_at, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			t.ID, t.EmployeeID, "", t.RevisionVer, t.ExecutionMode, t.NetworkZone, "", t.Title, t.Prompt, t.Status, t.Priority, t.Trigger, t.RequesterID, t.Requester, t.RequesterRole, t.CheckpointID, t.DurationSec, t.TokensUsed, t.CreatedAt, t.UpdatedAt)
		if err != nil {
			return fmt.Errorf("seed task %s: %w", t.ID, err)
		}
		for i, st := range it.steps {
			st.TaskID = t.ID
			st.RunID = "run-" + t.ID
			st.Seq = i + 1
			_ = s.AppendTraceEvent(ctx, st)
		}
		if it.approval != nil {
			ap := *it.approval
			ap.RunID = "run-" + t.ID
			_, _ = s.CreateApproval(ctx, ap, 7200, 100)
		}
		if it.artifact != nil {
			_, _ = s.UpsertArtifact(ctx, *it.artifact)
		}
	}
	return nil
}

func detailOr() string { return "加载 SE-005 档案快照 v1.2（保留原发起人权限：马杰 / DevOps）" }
