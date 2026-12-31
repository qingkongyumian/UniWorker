package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"uniworker/internal/auth"
	"uniworker/internal/runtime"

	"github.com/go-chi/chi/v5"
	"uniworker/internal/db"
)

func (s *Server) registerV6Routes(api chi.Router) {
	// Auth extensions (enterprise SSO/OIDC/IM QR demo federation + users directory)
	api.Post("/auth/sso-demo", s.handleSSODemo)
	api.Get("/auth/providers", s.handleAuthProviders)
	api.Get("/branding", s.handleGetBranding)
	api.With(s.requireRole("admin")).Put("/branding", s.handleSaveBranding)
	api.With(s.requireRole("admin")).Get("/users", s.handleListUsers)

	// Multi-factory workspace & blueprint migration
	api.Get("/factories", s.handleListFactories)
	api.With(s.requireRole("admin")).Post("/factories/clone", s.handleCloneFactory)
	api.With(s.requireRole("admin")).Get("/factories/{id}/export", s.handleExportFactory)
	api.With(s.requireRole("admin")).Post("/factories/import", s.handleImportFactory)

	// Redaction toggle
	api.With(s.requireRole("admin")).Patch("/guard/rules/{id}/toggle", s.handleToggleRedactionRule)

	// Approval return / delegate
	api.With(s.requireRole("admin", "approver"), s.approvalAccess).Post("/approvals/{id}/delegate", s.handleDelegateApproval)
	api.With(s.requireRole("admin", "approver"), s.approvalAccess).Get("/approvals/{id}/reviewers", s.reviewers)

	// Dedicated per-employee IM bot CRUD
	api.With(s.requireRole("admin")).Get("/channels/{id}/senders", s.listSenders)
	api.With(s.requireRole("admin")).Post("/channels/{id}/senders/{mapping}/archive", s.handleSenderArchive(true))
	api.With(s.requireRole("admin")).Post("/channels/{id}/senders/{mapping}/restore", s.handleSenderArchive(false))
	api.With(s.requireRole("admin")).Post("/channels/{id}/senders", s.mapSender)
	api.With(s.requireRole("admin")).Post("/channels/{id}/relay", s.relay)
	api.With(s.requireRole("admin")).Post("/channels", s.handleCreateChannel)
	api.With(s.requireRole("admin")).Post("/channels/{id}/archive", s.handleChannelArchive(true))
	api.With(s.requireRole("admin")).Post("/channels/{id}/restore", s.handleChannelArchive(false))
}

func (s *Server) factoryID(r *http.Request) string {
	if fid := strings.TrimSpace(r.Header.Get("X-Factory-ID")); fid != "" {
		return fid
	}
	return "hz-01"
}

func (s *Server) handleAuthProviders(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"strict": true, "allowDemoSso": false, "providers": []any{}})
}
func (s *Server) handleGetBranding(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.Store.GetBranding(r.Context()))
}
func (s *Server) handleSaveBranding(w http.ResponseWriter, r *http.Request) {
	var body db.BrandingConfig
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	saved, err := s.Store.SaveBranding(r.Context(), body)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	p := s.currentPrincipal(r)
	s.Store.AppendAudit(r.Context(), p.UserID, p.DisplayName, "branding.updated", "factory", "hz-01", fmt.Sprintf("org=%s platform=%s workspace=%s", saved.OrgName, saved.PlatformName, saved.WorkspaceName))
	writeJSON(w, http.StatusOK, saved)
}
func (s *Server) handleSSODemo(w http.ResponseWriter, r *http.Request) {
	writeErr(w, http.StatusForbidden, "仅支持账号密码登录")
}
func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.Store.ListUsers(r.Context(), s.factoryID(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, users)
}

func (s *Server) handleListFactories(w http.ResponseWriter, r *http.Request) {
	fs, err := s.Store.ListFactories(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, fs)
}

func (s *Server) handleCloneFactory(w http.ResponseWriter, r *http.Request) {
	var body struct {
		SourceID string `json:"sourceId"`
		Code     string `json:"code"`
		Name     string `json:"name"`
		Region   string `json:"region"`
		Color    string `json:"color"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if body.SourceID == "" {
		body.SourceID = s.factoryID(r)
	}
	p := s.currentPrincipal(r)
	f, err := s.Store.CloneFactory(r.Context(), body.SourceID, body.Code, body.Name, body.Region, body.Color, p.UserID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.Store.AppendAudit(r.Context(), p.UserID, p.DisplayName, "factory.cloned", "factory", f.ID, fmt.Sprintf("从 %s 克隆创建 %s (%s)，已强制剥离密钥与历史数据", body.SourceID, f.Name, f.Code))
	writeJSON(w, http.StatusCreated, f)
}

func (s *Server) handleExportFactory(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	bp, err := s.Store.ExportFactoryBlueprint(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.uwpkg.json"`, bp.SourceCode))
	writeJSON(w, http.StatusOK, bp)
}

func (s *Server) handleImportFactory(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Code      string `json:"code"`
		Name      string `json:"name"`
		Region    string `json:"region"`
		Blueprint any    `json:"blueprint"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	p := s.currentPrincipal(r)
	f, err := s.Store.CloneFactory(r.Context(), "hz-01", body.Code, body.Name, body.Region, "#0d9488", p.UserID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.Store.AppendAudit(r.Context(), p.UserID, p.DisplayName, "factory.imported", "factory", f.ID, fmt.Sprintf("导入蓝图包创建工厂 %s (%s)", f.Name, f.Code))
	writeJSON(w, http.StatusCreated, f)
}

func (s *Server) handleToggleRedactionRule(w http.ResponseWriter, r *http.Request) {
	rule, err := s.Store.ToggleRedactionRule(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	s.Engine.RefreshRedactor(r.Context())
	p := s.currentPrincipal(r)
	s.Store.AppendAudit(r.Context(), p.UserID, p.DisplayName, "guard.rule_toggle", "redaction_rule", rule.ID, fmt.Sprintf("%s -> enabled=%v", rule.Name, rule.Enabled))
	writeJSON(w, http.StatusOK, rule)
}

func (s *Server) handleDelegateApproval(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var body struct {
		ToUser string `json:"toUser"`
		Note   string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.ToUser) == "" {
		writeErr(w, http.StatusBadRequest, "toUser required")
		return
	}
	p := s.currentPrincipal(r)
	ap, err := s.Store.GetApproval(r.Context(), id)
	target, terr := s.Store.GetUserByID(r.Context(), body.ToUser)
	g, gerr := s.Engine.Grants(r.Context())
	if err != nil || terr != nil || gerr != nil || !g.CanDecide(p, ap) || target.Status != "active" || target.ID == p.UserID || target.ID == ap.OriginalRequesterID || !g.CanApprove(auth.Principal{UserID: target.ID, Role: target.Role}, ap.EmployeeID) {
		writeErr(w, 400, "目标不可审批该任务")
		return
	}
	body.Note = s.Engine.Redactor.RedactString(body.Note)
	note := fmt.Sprintf("已由 %s 转交给 %s：%s", p.DisplayName, body.ToUser, body.Note)
	if err := s.Store.MarkApprovalReturnedOrDelegated(r.Context(), id, "pending", note, body.ToUser, ap.DecidedBy); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Bus.Publish(runtime.SSEEvent{Type: "approval.required", TaskID: ap.TaskID})
	s.Store.AppendAudit(r.Context(), p.UserID, p.DisplayName, "approval.delegated", "approval", id, note)
	writeJSON(w, http.StatusOK, map[string]any{"status": "delegated", "toUser": body.ToUser, "note": note})
}

func (s *Server) handleCreateChannel(w http.ResponseWriter, r *http.Request) {
	s.channelDraft(w, r)
}
// handleChannelArchive archives or restores a bot binding. Archiving stops the bot but keeps the
// binding, its secret and its history so it can be restored later.
func (s *Server) handleChannelArchive(archived bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		if err := s.Store.SetIMBindingArchived(r.Context(), id, archived); err != nil {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		p := s.currentPrincipal(r)
		if archived {
			s.IMRouter.StopBot(id)
		}
		action, status, note := "channel.restored", "restored", "已恢复机器人绑定"
		if archived {
			action, status, note = "channel.archived", "archived", "已归档并停止机器人"
		}
		s.Store.AppendAudit(r.Context(), p.UserID, p.DisplayName, action, "im_binding", id, note)
		writeJSON(w, http.StatusOK, map[string]string{"status": status})
	}
}

func (s *Server) reviewers(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p := s.currentPrincipal(r)
	ap, err := s.Store.GetApproval(ctx, chi.URLParam(r, "id"))
	g, gerr := s.Engine.Grants(ctx)
	users, uerr := s.Store.ListUsers(ctx, s.factoryID(r))
	if err != nil || gerr != nil || uerr != nil {
		writeErr(w, 500, "读取失败")
		return
	}
	out := map[string]string{}
	for _, u := range users {
		if u.UserID != p.UserID && u.UserID != ap.OriginalRequesterID && u.Status == "active" && g.CanApprove(auth.Principal{UserID: u.UserID, Role: u.Role}, ap.EmployeeID) {
			out[u.UserID] = u.DisplayName
		}
	}
	writeJSON(w, 200, out)
}
