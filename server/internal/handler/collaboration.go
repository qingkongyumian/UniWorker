package handler

import (
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"uniworker/internal/auth"
	"uniworker/internal/channel"
	"uniworker/internal/db"
	"uniworker/internal/runtime"
	"uniworker/internal/uwrn"
)

func (s *Server) taskAccess(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := s.currentPrincipal(r)
		id := chi.URLParam(r, "id")
		uid, err := s.Store.TaskOwner(r.Context(), id)
		if err != nil {
			writeErr(w, 404, "任务不存在或无权访问")
			return
		}
		if p.Role == "admin" || uid == p.UserID {
			next.ServeHTTP(w, r)
			return
		}
		// 列表按数据范围放宽后，详情必须跟着放宽，否则会出现「看得到点不开」
		if perm, perr := s.effectivePerm(r.Context(), p); perr == nil && !perm.Legacy {
			if perm.Scope.All {
				next.ServeHTTP(w, r)
				return
			}
			if perm.Scope.Dept != "" {
				if inDept, derr := s.Store.UsersInDept(r.Context(), perm.Scope.Dept); derr == nil && inDept[uid] {
					next.ServeHTTP(w, r)
					return
				}
			}
			if len(perm.Scope.Projects) > 0 {
				if ids, ierr := s.Store.TaskIDsInProjects(r.Context(), perm.Scope.Projects); ierr == nil && ids[id] {
					next.ServeHTTP(w, r)
					return
				}
			}
		}
		writeErr(w, 404, "任务不存在或无权访问")
	})
}

func (s *Server) thread(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	if r.Method == "GET" {
		if raw := r.URL.Query().Get("artifactBefore"); raw != "" {
			before, err := strconv.Atoi(raw)
			if err != nil || before < 2 {
				writeErr(w, 400, "无效版本")
				return
			}
			a, err := s.Store.PreviousArtifact(ctx, id, before)
			if err != nil {
				writeErr(w, 404, "没有可读取的更早版本")
				return
			}
			writeJSON(w, 200, a)
			return
		}
		if run := r.URL.Query().Get("run"); run != "" {
			sel, goal, output, err := s.Store.RunContext(ctx, id, run)
			if err != nil {
				writeErr(w, 404, "本轮没有上下文快照")
				return
			}
			writeJSON(w, 200, map[string]any{"selection": json.RawMessage(sel), "goal": goal, "output": output})
			return
		}
		before, _ := strconv.Atoi(r.URL.Query().Get("before"))
		ms, err := s.Store.Messages(ctx, id, before)
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		raw, err := s.Store.Selection(ctx, id)
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		if raw == "" {
			raw = "null"
		}
		runs, err := s.Store.Runs(ctx, id)
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]any{"runs": runs, "messages": ms, "selection": json.RawMessage(raw)})
		return
	}
	var body struct {
		Text, Checkpoint string
		Selection        *runtime.Selection
		Retry            bool
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil {
		writeErr(w, 400, "无效消息")
		return
	}
	if body.Selection != nil {
		ctx = runtime.WithSelection(ctx, *body.Selection)
	}
	t, err := s.Engine.Continue(ctx, id, body.Checkpoint, body.Text, body.Retry, s.currentPrincipal(r))
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	writeJSON(w, 202, t)
}

func (s *Server) resources(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p := s.currentPrincipal(r)
	if r.Method == "PUT" {
		var input struct {
			Key string
			IDs []string
		}
		if json.NewDecoder(r.Body).Decode(&input) != nil || input.Key == "" {
			writeErr(w, 400, "授权格式错误")
			return
		}
		kind, id, _ := strings.Cut(input.Key, ":")
		if kind == "api" && !slices.Contains([]string{"run", "work", "automation", "analytics", "search", "token"}, id) || id == "" || !slices.Contains([]string{"api", "model", "employee", "approval", "skill", "tool", "agent", "host"}, kind) {
			writeErr(w, 400, "无效资源")
			return
		}
		for _, v := range input.IDs {
			if v == "*" {
				continue
			}
			var err error
			if kind == "api" || kind == "employee" || kind == "approval" {
				_, err = s.Store.GetUserByID(ctx, v)
			} else {
				_, err = s.Store.GetEmployee(ctx, v)
			}
			if err != nil {
				writeErr(w, 400, "授权对象不存在")
				return
			}
		}
		s.grantMu.Lock()
		defer s.grantMu.Unlock()
		g, err := s.Engine.Grants(ctx)
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		g[input.Key] = append([]string{}, input.IDs...)
		b, _ := json.Marshal(g)
		if err = s.Store.SetSetting(ctx, "resource_grants", string(b)); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		s.Store.AppendAudit(ctx, p.UserID, p.DisplayName, "resource.grant", "resource", input.Key, strings.Join(input.IDs, ","))
		writeJSON(w, 200, g)
		return
	}
	g, err := s.Engine.Grants(ctx)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if p.Role != "admin" {
		for k := range g {
			if strings.HasPrefix(k, "api:") || strings.HasPrefix(k, "approval:") || strings.HasPrefix(k, "employee:") {
				delete(g, k)
			}
		}
	}
	tools := []map[string]any{}
	if s.Engine.EdgeMCP != nil {
		for _, v := range s.Engine.EdgeMCP.ListEdgeTools(ctx, p) {
			tools = append(tools, map[string]any{"host": v.RunnerID, "name": v.FullName, "label": v.MCPName + " / " + v.ToolName, "read": v.ReadOnly && !v.RequireHITL, "zone": v.NetworkZone})
		}
	}
	agents, err := s.Store.Profiles(ctx, "agent")
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	models, err := s.Store.Profiles(ctx, "model")
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"models": models, "agents": agents, "grants": g, "skills": s.Engine.Skills(ctx), "tools": tools})
}

func (s *Server) member(w http.ResponseWriter, r *http.Request) {
	var b struct{ UserID, Username, DisplayName, Password, Role, Dept, Status string }
	p := s.currentPrincipal(r)
	if json.NewDecoder(r.Body).Decode(&b) != nil || !slices.Contains([]string{"admin", "approver", "user"}, b.Role) || !slices.Contains([]string{"active", "disabled"}, b.Status) || b.UserID == p.UserID {
		writeErr(w, 400, "角色、状态无效或试图修改自身权限")
		return
	}
	hash := ""
	if b.UserID == "" {
		if len([]rune(b.Password)) < 12 || len(b.Password) > 72 || strings.TrimSpace(b.Username) == "" || strings.TrimSpace(b.DisplayName) == "" {
			writeErr(w, 400, "需要用户名、显示名和至少 12 位密码（最多 72 字节）")
			return
		}
		var err error
		hash, err = auth.HashPassword(b.Password)
		if err != nil {
			writeErr(w, 400, "密码处理失败")
			return
		}
		b.UserID = "u-" + uuid.NewString()
	}
	if err := s.Store.SaveMember(r.Context(), b.UserID, b.Username, b.DisplayName, b.Role, b.Dept, b.Status, hash); err != nil {
		writeErr(w, 400, "无法保存用户，请检查账号是否重复")
		return
	}
	s.Store.AppendAudit(r.Context(), p.UserID, p.DisplayName, "user.saved", "user", b.UserID, b.Role+" "+b.Status)
	writeJSON(w, 200, map[string]string{"id": b.UserID})
}

func (s *Server) employeeAccess(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := s.currentPrincipal(r)
		g, err := s.Engine.Grants(r.Context())
		emp, eerr := s.Store.GetEmployee(r.Context(), chi.URLParam(r, "id"))
		if err != nil || eerr != nil || p.Role != "admin" && (!s.Store.StaffActive(r.Context(), emp.ID) || !g.Allows("employee:"+emp.ID, p.UserID)) {
			writeErr(w, 403, "无权查看此员工")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) channelDraft(w http.ResponseWriter, r *http.Request) {
	var b struct{ Channel, Name, AppOrBotID, Secret, DefaultEmployeeID string }
	if json.NewDecoder(r.Body).Decode(&b) != nil || !slices.Contains([]string{"feishu", "dingtalk", "wecom"}, b.Channel) || b.Name == "" || b.AppOrBotID == "" {
		writeErr(w, 400, "请填写渠道、名称和应用 ID")
		return
	}
	if id, err := s.resolveID(r, uwrn.Employee, b.DefaultEmployeeID); err != nil {
		writeErr(w, 400, err.Error())
		return
	} else {
		b.DefaultEmployeeID = id
	}
	if _, err := s.Store.GetEmployee(r.Context(), b.DefaultEmployeeID); err != nil {
		writeErr(w, 400, "请指定有效员工")
		return
	}
	rec, err := s.Store.CreateIMBinding(r.Context(), db.IMBinding{ID: "im-" + uuid.NewString(), Channel: b.Channel, Name: b.Name, AppOrBotID: b.AppOrBotID, DefaultEmployeeID: b.DefaultEmployeeID, Status: "disabled"}, b.Secret)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	p := s.currentPrincipal(r)
	s.Store.AppendAudit(r.Context(), p.UserID, p.DisplayName, "channel.draft", "im_binding", rec.ID, b.Channel)
	writeJSON(w, 201, rec)
}

func (s *Server) importProfile(w http.ResponseWriter, r *http.Request) {
	var b struct{ Kind, Name, Body string }
	if json.NewDecoder(r.Body).Decode(&b) != nil || !slices.Contains([]string{"agent", "skill"}, b.Kind) || !regexp.MustCompile("^[a-z0-9][a-z0-9_-]{0,47}$").MatchString(b.Name) || strings.TrimSpace(b.Body) == "" || len([]rune(b.Body)) > 4000 {
		writeErr(w, 400, "请填写 1–48 位小写英文、数字、横线或下划线标识，正文 1–4000 字")
		return
	}
	name := "import:" + b.Name
	if err := s.Store.AddProfile(r.Context(), b.Kind, name, s.Engine.Redactor.RedactString(b.Body)); err != nil {
		writeErr(w, 409, "无法导入，请使用独立的版本名称")
		return
	}
	p := s.currentPrincipal(r)
	s.Store.AppendAudit(r.Context(), p.UserID, p.DisplayName, "resource.import", b.Kind, name, "纯文本 · 默认未授权")
	writeJSON(w, 201, map[string]string{"name": name})
}

// handleProfileArchive archives or restores an imported agent/skill profile. Archived profiles stay
// in the database but can no longer be granted until they are restored.
func (s *Server) handleProfileArchive(archived bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		kind, name := chi.URLParam(r, "kind"), chi.URLParam(r, "name")
		if !slices.Contains([]string{"agent", "skill"}, kind) {
			writeErr(w, 400, "无效资源类型")
			return
		}
		if err := s.Store.SetProfileArchived(r.Context(), kind, name, archived); err != nil {
			writeErr(w, 404, err.Error())
			return
		}
		p := s.currentPrincipal(r)
		action, status, note := "resource.restored", "restored", "已恢复，可重新授权"
		if archived {
			action, status, note = "resource.archived", "archived", "已归档，不再可授权"
		}
		s.Store.AppendAudit(r.Context(), p.UserID, p.DisplayName, action, kind, name, note)
		writeJSON(w, http.StatusOK, map[string]string{"status": status})
	}
}

func (s *Server) handleArchivedProfiles(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	if !slices.Contains([]string{"agent", "skill"}, kind) {
		writeErr(w, 400, "无效资源类型")
		return
	}
	names, err := s.Store.ArchivedProfiles(r.Context(), kind)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"names": names})
}

func (s *Server) mapSender(w http.ResponseWriter, r *http.Request) {
	var b struct{ External, UserID string }
	id := chi.URLParam(r, "id")
	if json.NewDecoder(r.Body).Decode(&b) != nil || strings.TrimSpace(b.External) == "" || s.Store.BindSender(r.Context(), id, b.External, b.UserID) != nil {
		writeErr(w, 400, "无法绑定，请检查渠道、成员及重复映射")
		return
	}
	p := s.currentPrincipal(r)
	s.Store.AppendAudit(r.Context(), p.UserID, p.DisplayName, "channel.map", "im_binding", id, b.UserID)
	writeJSON(w, 200, map[string]string{"status": "mapped"})
}

// Trusted internal relay only. Native vendor payloads must be verified upstream.
func (s *Server) relay(w http.ResponseWriter, r *http.Request) {
	var msg channel.InboundMessage
	if json.NewDecoder(r.Body).Decode(&msg) != nil {
		writeErr(w, 400, "消息无效")
		return
	}
	msg.BindingID = chi.URLParam(r, "id")
	t, dup, err := s.IMRouter.HandleInbound(r.Context(), msg)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	out := map[string]any{"duplicate": dup}
	if t != nil {
		out["taskId"] = t.ID
		out["status"] = t.Status
	}
	writeJSON(w, 200, out)
}

func (s *Server) approvalAccess(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ap, err := s.Store.GetApproval(r.Context(), chi.URLParam(r, "id"))
		if err != nil {
			writeErr(w, 404, "审批单不存在")
			return
		}
		g, err := s.Engine.Grants(r.Context())
		if err != nil || !g.CanDecide(s.currentPrincipal(r), ap) {
			writeErr(w, 403, "无审批权限")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) seen(w http.ResponseWriter, r *http.Request) {
	var b struct{ Seq int }
	if json.NewDecoder(r.Body).Decode(&b) != nil || s.Store.MarkSeen(r.Context(), chi.URLParam(r, "id"), s.currentPrincipal(r).UserID, b.Seq) != nil {
		writeErr(w, 400, "无法更新已读位置")
		return
	}
	writeJSON(w, 200, map[string]int{"seq": b.Seq})
}

func (s *Server) capability(key string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p := s.currentPrincipal(r)
			g, err := s.Engine.Grants(r.Context())
			if err != nil || p.Role != "admin" && !g.Allows("api:"+key, p.UserID) {
				writeErr(w, 403, "当前账号未获此接口权限")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (s *Server) listSenders(w http.ResponseWriter, r *http.Request) {
	senders, err := s.Store.Senders(r.Context(), chi.URLParam(r, "id"), r.URL.Query().Get("archived") == "1")
	if err != nil {
		writeErr(w, 500, "无法读取映射")
		return
	}
	writeJSON(w, 200, senders)
}
// handleSenderArchive archives or restores a sender mapping instead of deleting it, so the external
// account id survives and a restore needs no re-typing.
func (s *Server) handleSenderArchive(archived bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, mapping := chi.URLParam(r, "id"), chi.URLParam(r, "mapping")
		if !s.Store.SetSenderArchived(r.Context(), id, mapping, archived) {
			writeErr(w, 404, "映射不存在")
			return
		}
		p := s.currentPrincipal(r)
		action, note := "channel.sender.restored", "已恢复发送人映射"
		if archived {
			action, note = "channel.sender.archived", "已归档发送人映射，新消息不再触发任务"
		}
		s.Store.AppendAudit(r.Context(), p.UserID, p.DisplayName, action, "im_binding", id, mapping+" · "+note)
		writeJSON(w, 200, map[string]bool{"ok": true})
	}
}
