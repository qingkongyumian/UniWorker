package runtime

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"uniworker/internal/auth"
	"uniworker/internal/config"
	"uniworker/internal/db"
)

type staticChatModel struct{ reply string }

func (m staticChatModel) WithTools([]*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return m, nil
}

func (m staticChatModel) Generate(context.Context, []*schema.Message, ...model.Option) (*schema.Message, error) {
	return &schema.Message{Role: schema.Assistant, Content: m.reply}, nil
}

func (m staticChatModel) Stream(context.Context, []*schema.Message, ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return nil, nil
}

func TestPlanProposals(t *testing.T) {
	st, err := db.Open("sqlite", filepath.Join(t.TempDir(), "plan.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	if err := st.Seed(ctx, "../../../employees"); err != nil {
		t.Fatal(err)
	}
	eng := NewEngine(&config.Config{}, st, NewEventBus())
	principal := auth.Principal{UserID: "u-admin", Role: "admin"}
	project := db.Work{ID: "p-1", Kind: "project", Title: "订单对账"}

	setReply := func(reply string) {
		eng.SetModelProvider(func(context.Context, *config.Config, *db.Employee, *db.Store) (model.ToolCallingChatModel, string, error) {
			return staticChatModel{reply: reply}, "test", nil
		})
	}

	setReply("```json\n{\"proposals\":[{\"title\":\"分析与方案\",\"body\":\"输出实施方案\",\"priority\":\"高\"},{\"title\":\"验证与交付\",\"body\":\"提交验收报告\",\"priority\":\"随便\"}]}\n```")
	proposals, err := eng.PlanProposals(ctx, principal, project, "把对账自动化")
	if err != nil {
		t.Fatal(err)
	}
	if len(proposals) != 2 {
		t.Fatalf("应解析出 2 条提案: %+v", proposals)
	}
	if proposals[0].ID != "prop-1" || proposals[0].Title != "分析与方案" || proposals[0].Priority != "高" {
		t.Fatalf("第一条提案不对: %+v", proposals[0])
	}
	if proposals[1].Priority != "普通" {
		t.Fatalf("非法优先级必须归一为普通: %+v", proposals[1])
	}

	if _, err := eng.PlanProposals(ctx, principal, project, "   "); err == nil {
		t.Fatal("空目标必须报错")
	}

	setReply("我建议先做 A，再做 B")
	if _, err := eng.PlanProposals(ctx, principal, project, "目标"); err == nil {
		t.Fatal("非 JSON 回复必须报错")
	}

	setReply(`{"proposals":[]}`)
	if _, err := eng.PlanProposals(ctx, principal, project, "目标"); err == nil {
		t.Fatal("空提案必须报错")
	}

	setReply(`{"proposals":[{"title":"只有标题"}]}`)
	one, err := eng.PlanProposals(ctx, principal, project, "目标")
	if err != nil || len(one) != 1 || one[0].Priority != "普通" || one[0].Body != "" {
		t.Fatalf("缺字段的提案应被补齐: %+v %v", one, err)
	}
}
