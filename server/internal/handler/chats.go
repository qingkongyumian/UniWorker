package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"uniworker/internal/db"
	"uniworker/internal/runtime"
)

func (s *Server) chats(w http.ResponseWriter, r *http.Request) {
	p := s.currentPrincipal(r)
	ctx := r.Context()
	w.Header().Set("Cache-Control", "no-store")
	if p.UserID == "" {
		writeErr(w, 403, "请先登录")
		return
	}
	if r.Method == "GET" {
		if id := r.URL.Query().Get("id"); id != "" {
			before, _ := strconv.Atoi(r.URL.Query().Get("before"))
			turns, err := s.Store.ChatTurns(ctx, p.UserID, id, before)
			if err != nil {
				writeErr(w, 500, "读取失败")
				return
			}
			writeJSON(w, 200, turns)
			return
		}
		rows, err := s.Store.Chats(ctx, p.UserID)
		if err != nil {
			writeErr(w, 500, "读取失败")
			return
		}
		writeJSON(w, 200, rows)
		return
	}
	var b struct {
		Action, Text string
		Chat         db.Chat
		Selection    runtime.Selection
	}
	if json.NewDecoder(r.Body).Decode(&b) != nil {
		writeErr(w, 400, "请求无效")
		return
	}
	if b.Action != "send" {
		if err := s.Store.ToggleChat(ctx, p.UserID, b.Chat.ID, b.Action); err != nil {
			writeErr(w, 409, err.Error())
			return
		}
		writeJSON(w, 200, map[string]string{"id": b.Chat.ID})
		return
	}
	if len([]rune(b.Text)) > 8000 || strings.TrimSpace(b.Text) == "" {
		writeErr(w, 400, "请输入 1 至 8000 字")
		return
	}
	text := s.Engine.Redactor.RedactString(b.Text)
	c := b.Chat
	c.Title = excerpt(text, 40)
	lease, err := s.Store.ClaimChat(ctx, p.UserID, &c)
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	defer s.Store.ReleaseChat(context.Background(), p.UserID, c, lease)
	turns, err := s.Store.ChatTurns(ctx, p.UserID, c.ID, 0)
	if err != nil {
		writeErr(w, 500, "无法读取历史")
		return
	}
	req, cancel := context.WithTimeout(ctx, 150*time.Second)
	defer cancel()
	d, err := s.Engine.Chat(req, p, c, b.Selection, text, turns)
	if err != nil {
		writeErr(w, 409, s.Engine.Redactor.RedactString(err.Error()))
		return
	}
	if err = s.Store.FinishChat(ctx, p.UserID, c, lease, text, d); err != nil {
		writeErr(w, 409, "会话未保存，请检查连接")
		return
	}
	writeJSON(w, 200, map[string]string{"id": c.ID})
}
