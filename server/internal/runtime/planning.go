package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"uniworker/internal/auth"
	"uniworker/internal/config"
	"uniworker/internal/db"
)

// Proposal is one task the planning assistant suggests for a project.
type Proposal struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Body     string `json:"body"`
	Priority string `json:"priority"`
	Employee string `json:"employeeId"`
}

const planningInstruction = `你是项目主管助手。把用户给出的阶段目标拆解成 2 到 4 个可执行任务。
只输出 JSON，不要任何解释，也不要代码块标记，格式严格如下：
{"proposals":[{"title":"任务标题","body":"任务说明与验收标准","priority":"高|普通|低","employeeId":"可选的员工 id"}]}`

// SetModelProvider overrides how the chat model is built. It exists so tests and embedding
// deployments can supply their own provider.
func (e *Engine) SetModelProvider(fn func(context.Context, *config.Config, *db.Employee, *db.Store) (model.ToolCallingChatModel, string, error)) {
	e.modelProvider = fn
}

func pickPlanningEmployee(emps []db.Employee, project db.Work) *db.Employee {
	for i := range emps {
		if project.Employee != "" && emps[i].ID == project.Employee {
			return &emps[i]
		}
	}
	if len(emps) > 0 {
		return &emps[0]
	}
	return nil
}

// PlanProposals asks the model to break a goal into tasks for one project. It never writes:
// the caller decides which proposals to adopt.
func (e *Engine) PlanProposals(ctx context.Context, p auth.Principal, project db.Work, text string) ([]Proposal, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, errors.New("请先描述阶段目标")
	}
	emps, err := e.Store.ListEmployees(ctx)
	if err != nil {
		return nil, err
	}
	emp := pickPlanningEmployee(emps, project)
	if emp == nil {
		return nil, errors.New("没有可用的数字员工")
	}
	m, _, err := e.modelProvider(ctx, e.Cfg, emp, e.Store)
	if err != nil {
		return nil, err
	}
	roster := make([]string, 0, len(emps))
	for _, x := range emps {
		roster = append(roster, x.ID+"（"+x.Name+"）")
	}
	prompt := fmt.Sprintf("项目：%s\n项目说明：%s\n阶段目标：%s\n可用员工：%s",
		project.Title, clip(project.Body, 800), clip(text, 2000), strings.Join(roster, "、"))
	msg, err := m.Generate(ctx, []*schema.Message{schema.SystemMessage(planningInstruction), schema.UserMessage(prompt)})
	if err != nil {
		return nil, err
	}
	if msg == nil || strings.TrimSpace(msg.Content) == "" {
		return nil, errors.New("模型无响应")
	}
	return parseProposals(e.Redactor.RedactString(msg.Content))
}

// parseProposals extracts the JSON object from a model reply, tolerating surrounding prose or
// code fences, and normalises the fields the UI relies on.
func parseProposals(raw string) ([]Proposal, error) {
	s := strings.TrimSpace(raw)
	if i := strings.Index(s, "{"); i >= 0 {
		s = s[i:]
	}
	if j := strings.LastIndex(s, "}"); j >= 0 {
		s = s[:j+1]
	}
	var doc struct {
		Proposals []Proposal `json:"proposals"`
	}
	if err := json.Unmarshal([]byte(s), &doc); err != nil {
		return nil, errors.New("模型未返回可解析的任务建议")
	}
	out := []Proposal{}
	for _, p := range doc.Proposals {
		if len(out) >= 6 {
			break
		}
		title := strings.TrimSpace(p.Title)
		if title == "" {
			continue
		}
		priority := strings.TrimSpace(p.Priority)
		if priority != "高" && priority != "普通" && priority != "低" {
			priority = "普通"
		}
		out = append(out, Proposal{
			ID:       fmt.Sprintf("prop-%d", len(out)+1),
			Title:    clip(title, 160),
			Body:     clip(strings.TrimSpace(p.Body), 4000),
			Priority: priority,
			Employee: strings.TrimSpace(p.Employee),
		})
	}
	if len(out) == 0 {
		return nil, errors.New("模型没有给出可执行的任务建议")
	}
	return out, nil
}
