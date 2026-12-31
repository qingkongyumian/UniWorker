package channel

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
	"uniworker/internal/db"
)

func (r *Router) Start(ctx context.Context, script string) {
	r.root = ctx
	r.script = script
	r.workers = map[string]context.CancelFunc{}
	rows, _ := r.store.ListIMBindings(ctx, false)
	for _, b := range rows {
		if b.Enabled && b.RouteMode == "native" {
			r.launchBot(b)
		}
	}
}
func (r *Router) StopBot(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if stop := r.workers[id]; stop != nil {
		stop()
		delete(r.workers, id)
	}
}
func (r *Router) Configure(ctx context.Context, id, mode, tenant, secret string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if mode == "native" {
		if _, err := os.Stat(r.script); err != nil {
			return errors.New("未安装企业消息桥接服务")
		}
		if _, err := exec.LookPath("node"); err != nil {
			return errors.New("未安装 Node.js")
		}
	}
	if err := r.store.ConfigureBot(ctx, id, mode, strings.TrimSpace(tenant), secret); err != nil {
		return err
	}
	if stop := r.workers[id]; stop != nil {
		stop()
		delete(r.workers, id)
	}
	if mode == "native" {
		rows, err := r.store.ListIMBindings(ctx, false)
		if err != nil {
			return err
		}
		for _, b := range rows {
			if b.ID == id {
				r.launchBot(b)
				return nil
			}
		}
		return errors.New("绑定不存在")
	}
	return nil
}
func (r *Router) launchBot(b db.IMBinding) {
	if r.script == "" {
		r.store.BotStatus(r.root, b.ID, "missing")
		return
	}
	ctx, stop := context.WithCancel(r.root)
	r.workers[b.ID] = stop
	go func() {
		for ctx.Err() == nil && r.store.BotActive(ctx, b.ID) {
			r.store.BotStatus(ctx, b.ID, "connecting")
			r.serve(ctx, b)
			if ctx.Err() != nil {
				return
			}
			r.store.BotStatus(ctx, b.ID, "reconnecting")
			select {
			case <-ctx.Done():
				return
			case <-time.After(30 * time.Second):
			}
		}
	}()
}
func (r *Router) serve(parent context.Context, b db.IMBinding) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	key, err := r.store.BotKey(ctx, b.ID)
	if err != nil || key == "" {
		return
	}
	cmd := exec.CommandContext(ctx, "node", r.script)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "NODE_ENV=production"}
	input, err := cmd.StdinPipe()
	if err != nil {
		return
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		return
	}
	if err = cmd.Start(); err != nil {
		return
	}
	defer func() { cancel(); input.Close(); _ = cmd.Wait() }()
	var mu sync.Mutex
	write := func(data any) {
		mu.Lock()
		defer mu.Unlock()
		if json.NewEncoder(input).Encode(data) != nil {
			cancel()
		}
	}
	write(map[string]string{"app": b.AppOrBotID, "secret": key, "tenant": b.ExternalTenantKey, "channel": b.Channel, "bot": b.Name})
	scan := bufio.NewScanner(output)
	scan.Buffer(make([]byte, 4096), 128<<10)
	slots := make(chan struct{}, 8)
	for scan.Scan() {
		var frame struct {
			Key, Status string
			Msg         InboundMessage
		}
		if json.Unmarshal(scan.Bytes(), &frame) != nil {
			continue
		}
		if frame.Key == "" {
			switch frame.Status {
			case "connected", "reconnecting", "delivery_error", "invalid_event":
				r.store.BotStatus(ctx, b.ID, frame.Status)
			}
			continue
		}
		if !r.store.BotActive(ctx, b.ID) {
			return
		}
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			return
		}
		go func(k string, m InboundMessage) {
			defer func() { <-slots }()
			m.BindingID = b.ID
			m.Channel = ChannelKind(b.Channel)
			task, dup, err := r.inbound(ctx, m, func() { write(map[string]any{"key": k, "accepted": true}) })
			text := ""
			if err != nil {
				r.store.FailInbound(ctx, b.ID, m.ExternalMsgID)
				text = "无法受理，请核对发送人映射、员工权限及对话状态。"
			} else if !dup && task != nil {
				text = r.reply(ctx, task, m)
			}
			if ctx.Err() == nil && r.store.BotActive(ctx, b.ID) {
				write(map[string]string{"key": k, "text": text})
			}
		}(frame.Key, frame.Msg)
	}
}
func (r *Router) reply(ctx context.Context, t *db.Task, m InboundMessage) string {
	brief := "任务 " + t.ID + "，请在 UniWorker 查看。"
	if m.ChatType != "p2p" {
		return brief
	}
	timeout := time.NewTimer(90 * time.Second)
	defer timeout.Stop()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for t.Status == "in_progress" {
		select {
		case <-ctx.Done():
			return ""
		case <-timeout.C:
			return brief
		case <-tick.C:
		}
		next, err := r.store.GetTask(ctx, t.ID)
		if err != nil || next.CheckpointID != t.CheckpointID {
			return brief
		}
		t = next
	}
	user, _, err := r.store.Sender(ctx, m.BindingID, string(m.Channel), m.ExternalUserID)
	if err != nil || user.ID != t.RequesterID {
		return ""
	}
	if t.Status != "waiting_input" && t.Status != "done" {
		return brief
	}
	ms, err := r.store.Messages(ctx, t.ID, 0)
	if err != nil {
		return brief
	}
	for _, v := range ms {
		if v.Speaker == "assistant" {
			return truncateRunes(strings.TrimSpace(strings.TrimPrefix(v.Body, "[ASK]")), 850) + "\n继续回复请发送 /reply " + t.ID + " 你的内容"
		}
	}
	return brief
}
