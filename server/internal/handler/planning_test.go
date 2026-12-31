package handler_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"uniworker/internal/auth"
	"uniworker/internal/config"
	"uniworker/internal/db"
)

type planStubModel struct{ reply string }

func (m planStubModel) WithTools([]*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return m, nil
}

func (m planStubModel) Generate(context.Context, []*schema.Message, ...model.Option) (*schema.Message, error) {
	return &schema.Message{Role: schema.Assistant, Content: m.reply}, nil
}

func (m planStubModel) Stream(context.Context, []*schema.Message, ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return nil, nil
}

func TestProjectPlanEndpoint(t *testing.T) {
	srv, store, secret := newStrictTestServer(t)
	router := srv.Router()
	ctx := t.Context()

	if _, err := store.DB.ExecContext(ctx, `INSERT INTO work_items(id,kind,project_id,owner_id,version,modified,payload) VALUES('p-plan','project','','u-admin',1,'2026-01-01 00:00:00',?)`,
		`{"id":"p-plan","kind":"project","title":"规划项目","body":"对账自动化","owner":"u-admin","project":"","archived":false,"deleted":false,"state":"待处理","tasks":[],"comments":[],"members":[],"fields":{}}`); err != nil {
		t.Fatal(err)
	}

	tok, err := auth.IssueToken(secret, auth.Principal{UserID: "u-admin", Role: "admin"}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	call := func(path, body string, want int) string {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/v1"+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("X-Factory-ID", "hz-01")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("POST %s expected %d got %d: %s", path, want, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}

	call("/work/missing/plan", `{"text":"目标"}`, 404)
	// 没有配置模型时必须给出明确错误，而不是假装成功
	if body := call("/work/p-plan/plan", `{"text":"把对账自动化"}`, 400); !strings.Contains(body, "模型") {
		t.Fatalf("未配置模型时必须提示: %s", body)
	}

	srv.Engine.SetModelProvider(func(context.Context, *config.Config, *db.Employee, *db.Store) (model.ToolCallingChatModel, string, error) {
		return planStubModel{reply: `{"proposals":[{"title":"梳理口径","body":"输出对账口径说明","priority":"高"},{"title":"实现对账","body":"提交可验收结果","priority":"普通"}]}`}, "test", nil
	})
	body := call("/work/p-plan/plan", `{"text":"把对账自动化"}`, 200)
	if !strings.Contains(body, "梳理口径") || !strings.Contains(body, `"priority":"高"`) {
		t.Fatalf("必须返回结构化提案: %s", body)
	}

	call("/work/p-plan/plan", `{"text":"  "}`, 400)
}
