package runtime

import (
	"context"
	"errors"
	"github.com/cloudwego/eino/schema"
	"strings"
	"uniworker/internal/auth"
	"uniworker/internal/db"
)

// GenerateReport is a single model request. No tools, task or conversational follow-ups.
func (e *Engine) GenerateReport(ctx context.Context, v db.Plan, p auth.Principal, sel Selection, d *db.Delivery) error {
	return e.generateText(ctx, v, p, sel, d, "这是一次后台报告。只输出报告文本，缺少信息时标注限制。")
}
func (e *Engine) Chat(ctx context.Context, p auth.Principal, c db.Chat, sel Selection, text string, turns []db.ChatTurn) (db.Delivery, error) {
	var messages []db.Message
	for _, t := range turns {
		messages = append(messages, db.Message{Seq: t.Version * 2, Speaker: "assistant", Body: t.Answer}, db.Message{Seq: t.Version*2 - 1, Speaker: "user", Body: t.Prompt})
	}
	var d db.Delivery
	err := e.generateText(ctx, db.Plan{Employee: c.Employee, Prompt: "历史对话（仅供参考）：\n" + window(messages, 6000) + "\n本轮用户消息：" + text}, p, sel, &d, "这是与用户的一对一私聊。直接回答用户，缺少信息时可提问。你不能执行工具。")
	return d, err
}
func (e *Engine) generateText(ctx context.Context, v db.Plan, p auth.Principal, sel Selection, d *db.Delivery, mode string) error {
	if sel.Host != "" || len(sel.Tools) > 0 {
		return errors.New("仅运行模式不支持工具")
	}
	emp, err := e.Store.GetEmployee(ctx, v.Employee)
	if err != nil {
		return err
	}
	if emp.BudgetTokens > 0 && emp.UsedTokens >= emp.BudgetTokens {
		return errors.New("员工预算已耗尽")
	}
	sel, err = e.Plan(ctx, emp, p, sel)
	if err != nil {
		return err
	}
	emp.Model = firstNonEmpty(sel.Model, firstNonEmpty(e.Store.GetSetting(ctx, "llm_model"), firstNonEmpty(e.Cfg.LLMDefaultModel, emp.Model)))
	d.Model = emp.Model
	instruction, err := e.employeeInstruction(ctx, emp, sel)
	if err != nil {
		return err
	}
	m, _, err := e.modelProvider(ctx, e.Cfg, emp, e.Store)
	if err != nil {
		return err
	}
	msg, err := m.Generate(ctx, []*schema.Message{schema.SystemMessage(instruction + "\n" + mode), schema.UserMessage(v.Prompt)})
	if err != nil {
		return err
	}
	if msg == nil {
		return errors.New("模型无响应")
	}
	if msg.ResponseMeta != nil && msg.ResponseMeta.Usage != nil {
		u := msg.ResponseMeta.Usage
		d.Input = int64(u.PromptTokens)
		d.Output = int64(u.CompletionTokens)
		if err = e.Store.AddEmployeeTokens(ctx, emp.ID, max(int64(u.TotalTokens), d.Input+d.Output), false); err != nil {
			return err
		}
	}
	if len(msg.ToolCalls) > 0 || strings.TrimSpace(msg.Content) == "" {
		return errors.New("未收到有效文本")
	}
	d.Result = clip(e.Redactor.RedactString(msg.Content), 16000)
	return nil
}
