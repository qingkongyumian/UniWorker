package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	"strings"
	"uniworker/internal/auth"
	"uniworker/internal/config"
	"uniworker/internal/db"
	"uniworker/internal/guard"
)

func NewTestEngine(cfg *config.Config, store *db.Store, bus *EventBus) *Engine {
	e := NewEngine(cfg, store, bus)
	e.modelProvider = func(_ context.Context, _ *config.Config, emp *db.Employee, _ *db.Store) (model.ToolCallingChatModel, string, error) {
		return &LocalPilotChatModel{Employee: emp}, "test", nil
	}
	e.tools = BuildToolsForEmployee
	return e
}

// LocalPilotChatModel implements Eino's model.ToolCallingChatModel to deterministically
// exercise real Eino ADK ReAct loops, tool calls, HITL StatefulInterrupt, and ResumeWithParams.
type LocalPilotChatModel struct {
	Employee *db.Employee
	tools    []*schema.ToolInfo
}

var _ model.ToolCallingChatModel = (*LocalPilotChatModel)(nil)

func (m *LocalPilotChatModel) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	cp := *m
	cp.tools = tools
	return &cp, nil
}

func (m *LocalPilotChatModel) Generate(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	// Determine which tools have already been called in message history.
	called := map[string]bool{}
	var lastToolOutput string
	var userQuery string
	for _, msg := range input {
		if msg == nil {
			continue
		}
		if msg.Role == schema.User && userQuery == "" {
			userQuery = msg.Content
		}
		if msg.Role == schema.Tool {
			called[msg.ToolName] = true
			lastToolOutput = msg.Content
		}
		for _, tc := range msg.ToolCalls {
			called[tc.Function.Name] = true
		}
	}

	// Step through the employee's declared tool allowlist (read-only first, HITL write last).
	// Eino v0.9 passes active tools via model.GetCommonOptions(nil, opts...).Tools.
	activeTools := m.tools
	if co := model.GetCommonOptions(nil, opts...); co != nil && len(co.Tools) > 0 {
		activeTools = co.Tools
	}
	var nextTool *schema.ToolInfo
	for _, ti := range activeTools {
		if !called[ti.Name] {
			nextTool = ti
			break
		}
	}

	if nextTool != nil {
		args := synthesizeToolArgs(m.Employee, nextTool.Name, userQuery)
		return &schema.Message{
			Role: schema.Assistant,
			ToolCalls: []schema.ToolCall{
				{
					ID:   "call_" + nextTool.Name,
					Type: "function",
					Function: schema.FunctionCall{
						Name:      nextTool.Name,
						Arguments: args,
					},
				},
			},
			ResponseMeta: &schema.ResponseMeta{
				FinishReason: "tool_calls",
				Usage:        &schema.TokenUsage{PromptTokens: 420, CompletionTokens: 110, TotalTokens: 530},
			},
		}, nil
	}

	// Final synthesis after all allowed tools (including resumed HITL tool) complete.
	var b strings.Builder
	b.WriteString(fmt.Sprintf("【%s %s 执行完成】\n\n", m.Employee.Badge, m.Employee.Name))
	if strings.Contains(lastToolOutput, `"status":"disapproved"`) {
		b.WriteString("高危操作已被审批人驳回，任务已安全中止，未执行任何写入。")
	} else {
		b.WriteString(fmt.Sprintf("已严格遵循 %d 条红线约束完成委托「%s」，全程通过 Eino ADK Runner 调度与脱敏审计。", len(m.Employee.Guardrails), truncate(userQuery, 80)))
		if lastToolOutput != "" {
			b.WriteString("\n\n最新工具返回摘要：\n" + truncate(lastToolOutput, 420))
		}
	}
	return &schema.Message{
		Role:    schema.Assistant,
		Content: b.String(),
		ResponseMeta: &schema.ResponseMeta{
			FinishReason: "stop",
			Usage:        &schema.TokenUsage{PromptTokens: 680, CompletionTokens: 240, TotalTokens: 920},
		},
	}, nil
}

func (m *LocalPilotChatModel) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	msg, err := m.Generate(ctx, input, opts...)
	if err != nil {
		return nil, err
	}
	sr, sw := schema.Pipe[*schema.Message](1)
	go func() {
		sw.Send(msg, nil)
		sw.Close()
	}()
	return sr, nil
}

func synthesizeToolArgs(emp *db.Employee, toolName, query string) string {
	switch toolName {
	case "read_task_history":
		return `{"before":2}`
	case "db_run_readonly_sql":
		return toJSON(map[string]any{
			"sql": "SELECT c.region_name AS region, ROUND(SUM(c.contract_amount)/10000.0, 2) AS signed_wan, ROUND(SUM(COALESCE(p.paid_amount,0))/10000.0, 2) AS paid_wan, ROUND(SUM(COALESCE(p.paid_amount,0))*100.0/SUM(c.contract_amount), 1) AS rate_pct FROM dwd_contract_signed c LEFT JOIN dwd_payment_receipt p ON c.contract_id = p.contract_id AND p.status = 'settled' GROUP BY c.region_name ORDER BY rate_pct DESC",
		})
	case "k8s_prod_rollout":
		return toJSON(map[string]any{"cluster": "prod-hz-01", "service": "order-center", "canaryPercent": 10, "rollbackTag": "v2.3.8"})
	case "oa_submit_legal_review":
		return toJSON(map[string]any{"contractNo": "CT-2026-NEW", "acceptSuggestedDiff": true, "escalateTo": "法务总监 · 陆明"})
	case "im_create_alert_group":
		return toJSON(map[string]any{"channel": "feishu", "groupName": "[哨兵预警] 业务异常闭环跟踪", "members": []string{"宋佳", "叶青", "王芳"}})
	case "ticket_create_p1":
		return toJSON(map[string]any{"severity": "P1", "clusterAlias": "华东客户-B（已脱敏）", "assignee": "值班运维组 · 高远"})
	case "archive_issue_download":
		return toJSON(map[string]any{"files": []string{"YS-2026-041_redacted.pdf"}, "expireHours": 2})
	case "finance_submit_claim":
		return toJSON(map[string]any{"draftId": "BX-2026-AUTO", "totalAmount": 2684.50, "invoiceCount": 4})
	case "config_apply_staging":
		return toJSON(map[string]any{"env": "staging", "dryRun": false, "rollbackScript": "rollback_v23.sql"})
	default:
		return toJSON(map[string]any{"employee": emp.Badge, "query": truncate(query, 120)})
	}
}

func toJSON(v any) string {
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b)
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "..."
}

// BuildToolsForEmployee constructs Eino tool instances strictly matching the employee's allowlist.
// High-risk/write tools are ALWAYS wrapped with HITLGuardTool.
// When readOnlySubagent=true (e.g., SE-010 delegating to SE-001), all HITL write tools are stripped.
func BuildToolsForEmployee(emp *db.Employee, store *db.Store, redactor *guard.Redactor, readOnlySubagent bool) []tool.BaseTool {
	out := make([]tool.BaseTool, 0, len(emp.ToolsAllowlist))
	for _, tp := range emp.ToolsAllowlist {
		if readOnlySubagent && tp.HITL {
			continue // Hard security boundary: subagents are forced read-only!
		}
		inner := buildSingleTool(emp, tp.Name, store, redactor)
		if tp.HITL {
			risk := "中危"
			if tp.Name == "k8s_prod_rollout" || tp.Name == "oa_submit_legal_review" || tp.Name == "config_apply_staging" {
				risk = "高危"
			}
			wrapped := &HITLGuardTool{
				Inner:     inner,
				RiskLevel: risk,
				SummaryFn: func(name string) func(string) string {
					return func(_ string) string {
						return fmt.Sprintf("%s 拟执行受控操作 %s，已持久化 Eino Checkpoint 等待人工确认", emp.Name, name)
					}
				}(tp.Name),
			}
			out = append(out, wrapped)
		} else {
			out = append(out, inner)
		}
	}
	return out
}

func buildSingleTool(emp *db.Employee, toolName string, store *db.Store, redactor *guard.Redactor) tool.InvokableTool {
	switch toolName {
	case "db_search_schema":
		return &genericTool{
			name: toolName,
			desc: "检索只读数仓表结构与业务字段口径",
			fn: func(_ context.Context, _ string) (string, error) {
				return `{"tables":[{"name":"dwd_contract_signed","cols":["contract_id","region_name","customer_alias","sign_date","contract_amount"]},{"name":"dwd_payment_receipt","cols":["receipt_id","contract_id","paid_date","paid_amount","status"]}]}`, nil
			},
		}
	case "db_run_readonly_sql":
		return &genericTool{
			name: toolName,
			desc: "执行经 AST 级只读校验的 SQL 查询（强制 LIMIT 1000）",
			fn: func(ctx context.Context, argsJSON string) (string, error) {
				var p struct {
					SQL string `json:"sql"`
				}
				_ = json.Unmarshal([]byte(argsJSON), &p)
				if p.SQL == "" {
					p.SQL = "SELECT region_name, ROUND(SUM(contract_amount)/10000.0, 2) AS signed_wan FROM dwd_contract_signed GROUP BY region_name"
				}
				safeSQL, cols, rows, err := store.RunReadOnlySQL(ctx, p.SQL)
				if err != nil {
					return "", err
				}
				b, _ := json.Marshal(map[string]any{"sql": safeSQL, "columns": cols, "rows": rows, "rowCount": len(rows)})
				return redactor.RedactString(string(b)), nil
			},
		}
	case "kb_hybrid_search", "kb_search_policies", "kb_search_legal_rules", "kb_search_topics":
		return &genericTool{
			name: toolName,
			desc: "按隔离知识桶执行混合检索并返回引用来源",
			fn: func(ctx context.Context, argsJSON string) (string, error) {
				var p struct {
					Query string `json:"query"`
				}
				_ = json.Unmarshal([]byte(argsJSON), &p)
				hits, err := store.SearchKnowledge(ctx, emp.KnowledgeBuckets, p.Query)
				if err != nil {
					return "", err
				}
				b, _ := json.Marshal(map[string]any{"buckets": emp.KnowledgeBuckets, "hits": hits})
				return redactor.RedactString(string(b)), nil
			},
		}
	case "delegate_sql_engineer":
		return &genericTool{
			name: toolName,
			desc: "委派 SE-001 SQL 工程师执行只读回款核对（子代理强降只读）",
			fn: func(ctx context.Context, _ string) (string, error) {
				subCtx := auth.WithSubagentReadOnly(ctx, true)
				sqlEmp, err := store.GetEmployee(subCtx, "se-001")
				if err != nil {
					return "", err
				}
				_ = BuildToolsForEmployee(sqlEmp, store, redactor, true)
				_, _, rows, err := store.RunReadOnlySQL(subCtx, "SELECT region_name, ROUND(SUM(paid_amount)/10000.0, 2) AS paid_wan FROM dwd_payment_receipt p JOIN dwd_contract_signed c ON p.contract_id = c.contract_id GROUP BY region_name")
				if err != nil {
					return "", err
				}
				b, _ := json.Marshal(map[string]any{"delegatedTo": "SE-001", "subagentReadOnly": true, "rows": rows})
				return string(b), nil
			},
		}
	case "doc_parse_contract":
		return &genericTool{
			name: toolName,
			desc: "解析合同正文并提取核心条款",
			fn: func(_ context.Context, _ string) (string, error) {
				return `{"pages":28,"clauses":41,"riskHits":[{"clause":"第7.2条","level":"high","issue":"违约金35%超20%红线"},{"clause":"第9.1条","level":"high","issue":"通用组件IP移交"}]}`, nil
			},
		}
	case "monitor_fetch_metrics":
		return &genericTool{
			name: toolName,
			desc: "只读采集客户节点健康指标（内网 IP 自动脱敏）",
			fn: func(_ context.Context, _ string) (string, error) {
				raw := `{"clusters":[{"name":"华东客户-A","ip":"10.0.0.3","score":96,"disk":"49%"},{"name":"华东客户-B","ip":"10.0.0.2","score":61,"disk":"91%","alert":"P1"}]}`
				return redactor.RedactString(raw), nil
			},
		}
	case "archive_preview_redacted":
		return &genericTool{
			name: toolName,
			desc: "对归档件执行双层 PII 脱敏并生成预览",
			fn: func(_ context.Context, argsJSON string) (string, error) {
				sample := "联系人张伟 13812345678，身份证 31010119880512431X，账号 6222 0210 0112 8890，密钥 sk-demo1234567890"
				res := redactor.Redact(sample)
				b, _ := json.Marshal(map[string]any{"maskedCount": res.TotalHits, "preview": res.Text})
				return string(b), nil
			},
		}
	default:
		return &genericTool{
			name: toolName,
			desc: fmt.Sprintf("执行企业能力工具 %s（受白名单与审计保护）", toolName),
			fn: func(ctx context.Context, argsJSON string) (string, error) {
				origName := "system"
				if orig, ok := auth.OriginalRequesterFromCtx(ctx); ok {
					origName = orig.DisplayName
				}
				safeArgs := redactor.RedactString(argsJSON)
				return fmt.Sprintf(`{"status":"success","tool":"%s","executedAs":"%s","args":%s}`, toolName, origName, quoteOrObj(safeArgs)), nil
			},
		}
	}
}

func quoteOrObj(s string) string {
	var js json.RawMessage
	if json.Unmarshal([]byte(s), &js) == nil {
		return s
	}
	b, _ := json.Marshal(s)
	return string(b)
}
