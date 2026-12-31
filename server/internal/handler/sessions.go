package handler

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"
	"uniworker/internal/auth"
)

func (s *Server) sessions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c, ok := auth.ClaimsFromCtx(ctx)
	if !ok {
		writeErr(w, 403, "需要有效登录会话")
		return
	}
	rows, err := s.Store.Sessions(ctx, c.UserID, c.ID)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == "GET" {
		writeJSON(w, 200, rows)
		return
	}
	var b struct{ ID, Label, Scope, Password string }
	if json.NewDecoder(r.Body).Decode(&b) != nil {
		writeErr(w, 400, "无效参数")
		return
	}
	p := s.currentPrincipal(r)
	if b.ID != "" {
		for _, v := range rows {
			if v.ID == b.ID && !v.Current {
				if err = s.Store.RevokeToken(ctx, v.ID, p.UserID, v.Expires); err != nil {
					writeErr(w, 500, "注销失败")
					return
				}
				s.Store.AppendAudit(ctx, p.UserID, p.DisplayName, "session.revoke", "user", p.UserID, v.Scope)
				writeJSON(w, 200, map[string]bool{"ok": true})
				return
			}
		}
		writeErr(w, 404, "会话不可用")
		return
	}
	if (b.Scope != "tasks.read" && b.Scope != "tasks.run") || strings.TrimSpace(b.Label) == "" || len(b.Label) > 120 {
		writeErr(w, 400, "请填写名称并选择范围")
		return
	}
	g, gerr := s.Engine.Grants(ctx)
	if gerr != nil || p.Role != "admin" && !g.Allows("api:token", p.UserID) {
		writeErr(w, 403, "无令牌签发权限")
		return
	}
	u, err := s.Store.GetUserByID(ctx, c.UserID)
	if err != nil || !auth.CheckPassword(u.PasswordHash, b.Password) {
		writeErr(w, 403, "请验证当前密码")
		return
	}
	p.Role = "user"
	token, err := auth.IssueScopedToken(s.Cfg.JWTSecret, p, 7*24*time.Hour, b.Scope)
	if err != nil {
		writeErr(w, 500, "创建失败")
		return
	}
	claims, err := auth.ParseToken(s.Cfg.JWTSecret, token)
	if err != nil || s.Store.RegisterSession(ctx, claims, s.Engine.Redactor.RedactString(b.Label)) != nil {
		writeErr(w, 500, "登记失败")
		return
	}
	s.Store.AppendAudit(ctx, p.UserID, p.DisplayName, "session.issue", "user", p.UserID, b.Scope)
	writeJSON(w, 200, map[string]string{"token": token})
}
