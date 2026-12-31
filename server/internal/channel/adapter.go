package channel

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"uniworker/internal/auth"
	"uniworker/internal/db"
	"uniworker/internal/runtime"
)

type ChannelKind string

const (
	ChannelFeishu   ChannelKind = "feishu"
	ChannelDingTalk ChannelKind = "dingtalk"
	ChannelWeCom    ChannelKind = "wecom"
)

// InboundMessage normalizes events from Feishu (larkws), DingTalk (Stream), and WeCom (AI Bot WS).
type InboundMessage struct {
	BindingID      string      `json:"bindingId"`
	Channel        ChannelKind `json:"channel"`
	ExternalMsgID  string      `json:"externalMsgId"` // message_id (idempotency key, never event_id)
	AccountScope   string      `json:"accountScope"`
	ExternalUserID string      `json:"externalUserId"`
	SenderName     string      `json:"senderName"`
	ChatID         string      `json:"chatId"`
	ChatType       string      `json:"chatType"` // "p2p" | "group"
	MentionedBot   bool        `json:"mentionedBot"`
	Text           string      `json:"text"`
}

// CardActionEvent normalizes interactive approval button clicks from all 3 IM platforms.
type CardActionEvent struct {
	BindingID     string      `json:"bindingId"`
	Channel       ChannelKind `json:"channel"`
	ApprovalID    string      `json:"approvalId"`
	Action        string      `json:"action"` // "approve" | "reject"
	OperatorExtID string      `json:"operatorExtId"`
	OperatorName  string      `json:"operatorName"`
	MessageRef    string      `json:"messageRef"`
}

// ChannelAdapter isolates IM-specific long-connection SDKs from Eino & task orchestration.
type ChannelAdapter interface {
	Kind() ChannelKind
	Description() string
	SDKPackage() string
}

type feishuAdapter struct{}

func (feishuAdapter) Kind() ChannelKind { return ChannelFeishu }
func (feishuAdapter) Description() string {
	return "飞书长连接与文本回复"
}
func (feishuAdapter) SDKPackage() string { return "@larksuiteoapi/node-sdk" }

type dingtalkAdapter struct{}

func (dingtalkAdapter) Kind() ChannelKind { return ChannelDingTalk }
func (dingtalkAdapter) Description() string {
	return "钉钉 Stream 与会话文本回复"
}
func (dingtalkAdapter) SDKPackage() string { return "dingtalk-stream" }

type wecomAdapter struct{}

func (wecomAdapter) Kind() ChannelKind { return ChannelWeCom }
func (wecomAdapter) Description() string {
	return "企业微信智能机器人长连接与文本回复"
}
func (wecomAdapter) SDKPackage() string { return "@wecom/aibot-node-sdk" }

// Router enforces persistence-before-ACK idempotency, @mention gating, and hub/badge routing.
type Router struct {
	mu       sync.Mutex
	workers  map[string]context.CancelFunc
	root     context.Context
	script   string
	store    *db.Store
	engine   *runtime.Engine
	adapters map[ChannelKind]ChannelAdapter
}

func NewRouter(store *db.Store, engine *runtime.Engine) *Router {
	return &Router{
		store:  store,
		engine: engine,
		adapters: map[ChannelKind]ChannelAdapter{
			ChannelFeishu:   feishuAdapter{},
			ChannelDingTalk: dingtalkAdapter{},
			ChannelWeCom:    wecomAdapter{},
		},
	}
}

func (r *Router) Adapters() []ChannelAdapter {
	return []ChannelAdapter{
		r.adapters[ChannelFeishu],
		r.adapters[ChannelDingTalk],
		r.adapters[ChannelWeCom],
	}
}

// HandleInbound persists the message idempotently (UNIQUE binding_id + external_msg_id)
// BEFORE creating a Task or returning ACK.
func (r *Router) HandleInbound(ctx context.Context, msg InboundMessage) (*db.Task, bool, error) {
	return r.inbound(ctx, msg, nil)
}
func (r *Router) inbound(ctx context.Context, msg InboundMessage, ack func()) (*db.Task, bool, error) {
	if msg.ChatType == "group" && !msg.MentionedBot {
		return nil, false, nil // Least-privilege: ignore unmentioned group messages
	}
	if strings.TrimSpace(msg.ExternalMsgID) == "" {
		return nil, false, fmt.Errorf("missing externalMsgId")
	}

	u, empID, err := r.store.Sender(ctx, msg.BindingID, string(msg.Channel), msg.ExternalUserID)
	if err != nil || empID == "" {
		return nil, false, fmt.Errorf("渠道未启用或发送人未绑定")
	}
	if len([]rune(msg.Text)) > 8000 || strings.TrimSpace(msg.Text) == "" || msg.ChatType != "group" && msg.ChatType != "p2p" {
		return nil, false, fmt.Errorf("消息为空或会话类型无效")
	}
	// Step 1: Persistence-before-ACK idempotency check
	inserted, err := r.store.RecordIMInboxEvent(ctx, db.IMInboxEvent{
		BindingID:     msg.BindingID,
		ExternalMsgID: msg.ExternalMsgID,
		ChatID:        msg.ChatID,
		ChatType:      msg.ChatType,
		SenderExtID:   msg.ExternalUserID,
		Text:          r.engine.Redactor.RedactString(msg.Text),
		Status:        "accepted",
	})
	if err != nil {
		return nil, false, err
	}
	if ack != nil {
		ack()
	}
	if !inserted {
		return nil, true, nil // Duplicate delivery safely ACKed without duplicate task
	}

	linked := false
	defer func() {
		if !linked {
			r.store.FailInbound(context.Background(), msg.BindingID, msg.ExternalMsgID)
		}
	}()
	title := fmt.Sprintf("[%s] %s", strings.ToUpper(string(msg.Channel)), truncateRunes(r.engine.Redactor.RedactString(strings.TrimSpace(msg.Text)), 32))
	requester := auth.Principal{UserID: u.ID, Username: u.Username, DisplayName: u.DisplayName, Role: u.Role, Dept: u.Dept, Status: u.Status}
	var task *db.Task
	if strings.HasPrefix(msg.Text, "/reply ") {
		id, text, ok := strings.Cut(strings.TrimPrefix(msg.Text, "/reply "), " ")
		if !ok || msg.ChatID == "" || !r.store.LinkedConversation(ctx, msg.BindingID, msg.ChatID, msg.ExternalUserID, id) {
			return nil, false, fmt.Errorf("对话不属于此发送人和会话")
		}
		prev, e := r.store.GetTask(ctx, id)
		if e != nil || prev.RequesterID != u.ID || prev.EmployeeID != empID {
			return nil, false, fmt.Errorf("会话不可用")
		}
		task, err = r.engine.Continue(ctx, id, prev.CheckpointID, text, false, requester)
	} else {
		start := r.engine.StartTaskAsync
		if ack == nil {
			start = r.engine.StartTask
		}
		task, err = start(ctx, empID, title, msg.Text, fmt.Sprintf("%s @触发", msg.Channel), requester)
	}
	if err != nil {
		return nil, false, err
	}
	if err = r.store.LinkIMTask(ctx, task.ID, msg.BindingID, msg.ExternalMsgID); err != nil {
		return nil, false, err
	}
	linked = true
	return task, false, nil
}

func (r *Router) HandleCardAction(ctx context.Context, ev CardActionEvent) (*db.Task, error) {
	u, _, err := r.store.Sender(ctx, ev.BindingID, string(ev.Channel), ev.OperatorExtID)
	if err != nil || u.Role != "admin" && u.Role != "approver" || ev.Action != "approve" && ev.Action != "reject" {
		return nil, fmt.Errorf("无权执行渠道审批")
	}
	var linked int
	if err = r.store.HasChannelApproval(ctx, ev.BindingID, ev.ApprovalID, &linked); err != nil || linked == 0 {
		return nil, fmt.Errorf("审批不属于此渠道")
	}
	approver := auth.Principal{UserID: u.ID, Username: u.Username, DisplayName: u.DisplayName, Role: u.Role, Dept: u.Dept, Status: u.Status}
	return r.engine.ResumeApproval(ctx, ev.ApprovalID, approver, ev.Action == "approve", "", "via "+string(ev.Channel))
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "..."
}
