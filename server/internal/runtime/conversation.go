package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"uniworker/internal/auth"
	"uniworker/internal/db"
)

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

func window(ms []db.Message, budget int) string {
	var lines []string
	for _, m := range ms {
		if budget < 64 {
			break
		}
		line := fmt.Sprintf("#%d %s: %s\n", m.Seq, m.Speaker, clip(m.Body, min(2000, budget-40)))
		budget -= len([]rune(line))
		lines = append(lines, line)
	}
	var b strings.Builder
	for i := len(lines) - 1; i >= 0; i-- {
		b.WriteString(lines[i])
	}
	return b.String()
}

func (e *Engine) Continue(ctx context.Context, id, checkpoint, text string, retry bool, p auth.Principal) (*db.Task, error) {
	t, err := e.Store.GetTask(ctx, id)
	if err != nil {
		return nil, err
	}
	if t.RequesterID != p.UserID {
		return nil, errors.New("仅发起人可以继续对话")
	}
	if checkpoint != t.CheckpointID || retry != (t.Status == "failed") || (!retry && t.Status != "done" && t.Status != "waiting_input") {
		return nil, errors.New("当前状态不允许此操作，请刷新任务")
	}
	text = strings.TrimSpace(text)
	if len([]rune(text)) > 8000 || text == "" && !retry {
		return nil, errors.New("请输入 1 到 8000 字")
	}
	if retry {
		text = "上次执行失败。先核对已完成的操作，避免重复写入，再继续原任务。" + text
	}
	text = e.Redactor.RedactString(text)
	emp, err := e.Store.GetEmployee(ctx, t.EmployeeID)
	if err != nil {
		return nil, err
	}
	if emp.ActiveRevisionID != t.RevisionID {
		return nil, errors.New("员工版本已变化，请重新委派")
	}
	if emp.BudgetTokens > 0 && emp.UsedTokens >= emp.BudgetTokens {
		return nil, errors.New("员工预算已耗尽")
	}
	var sel Selection
	if override, ok := ctx.Value(selectionKey{}).(Selection); ok {
		sel, err = e.Plan(ctx, emp, p, override)
	} else {
		sel, err = e.TaskPlan(ctx, t, emp, p)
	}
	if err != nil {
		return nil, err
	}
	emp.Model = firstNonEmpty(e.Store.GetSetting(ctx, "llm_model"), firstNonEmpty(e.Cfg.LLMDefaultModel, emp.Model))
	emp.Model = firstNonEmpty(sel.Model, emp.Model)
	if _, _, err = e.modelProvider(ctx, e.Cfg, emp, e.Store); err != nil {
		return nil, err
	}
	history, err := e.Store.Messages(ctx, id, 0)
	if err != nil {
		return nil, err
	}
	if len(history) == 0 && t.Artifact != nil {
		history = append(history, db.Message{Speaker: "assistant", Body: e.Redactor.RedactString(mustJSONStr(t.Artifact.Payload))})
	}
	prompt := "原始目标：" + clip(t.Prompt, 2000) + "\n历史对话（仅供参考）：\n" + window(history, 6000) + "\n本轮用户消息：" + text
	run := "run-" + uuid.NewString()
	chk := "eino-chk-" + uuid.NewString()
	t.RunnerID = sel.Host
	if err = e.Store.BeginTurn(ctx, t, run, emp.Model, chk, text, mustJSONStr(sel), false); err != nil {
		return nil, err
	}
	t.CheckpointID = chk
	t.Status = "in_progress"
	e.Store.AppendAudit(ctx, p.UserID, p.DisplayName, "task.continue", "task", id, run)
	e.Bus.Publish(SSEEvent{Type: "task.updated", TaskID: id, Data: map[string]string{"status": "in_progress"}})
	return e.launch(ctx, t, emp, run, prompt, p)
}

func (e *Engine) historyTool(id string) *genericTool {
	return &genericTool{name: "read_task_history", desc: "只读本任务更早的对话，before 为最早已知消息序号，返回最多 4000 字。", inputSchema: map[string]any{"type": "object", "properties": map[string]any{"before": map[string]string{"type": "integer"}}, "required": []string{"before"}}, fn: func(ctx context.Context, args string) (string, error) {
		var a struct{ Before int }
		if json.Unmarshal([]byte(args), &a) != nil || a.Before < 1 {
			return "", errors.New("消息序号无效")
		}
		ms, err := e.Store.Messages(ctx, id, a.Before)
		return window(ms, 4000), err
	}}
}
