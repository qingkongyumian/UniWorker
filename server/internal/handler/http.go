package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"uniworker/internal/auth"
	"uniworker/internal/channel"
	"uniworker/internal/config"
	"uniworker/internal/daemonws"
	"uniworker/internal/db"
	"uniworker/internal/mcpgateway"
	"uniworker/internal/runtime"
	"uniworker/internal/uwrn"
)

type Server struct {
	staffMu  sync.Mutex
	grantMu  sync.Mutex
	workMu   sync.Mutex
	Cfg      *config.Config
	Store    *db.Store
	Engine   *runtime.Engine
	Bus      *runtime.EventBus
	IMRouter *channel.Router
	Daemon   *daemonws.Hub
	WebFS    fs.FS
	loginLim *loginRateLimiter
}

func (s *Server) Router() http.Handler {
	if s.loginLim == nil {
		s.loginLim = newLoginRateLimiter(10, 5*time.Minute)
	}
	if s.Store != nil && !s.Store.SecretsEnabled() && s.Cfg != nil {
		secretMaterial := s.Cfg.SecretKey
		if secretMaterial == "" {
			secretMaterial = s.Cfg.JWTSecret
		}
		s.Store.SetSecretKey(secretMaterial)
	}
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(trustedProxyRealIPMiddleware)
	r.Use(securityHeadersMiddleware)
	r.Use(maxBodyBytesMiddleware(2 << 20))

	allowedOrigins := []string{"*"}
	if s.Cfg.AuthStrict {
		if len(s.Cfg.CORSAllowedOrigins) > 0 {
			allowedOrigins = s.Cfg.CORSAllowedOrigins
		} else if pub := strings.TrimRight(s.Cfg.PublicURL, "/"); pub != "" {
			allowedOrigins = []string{pub}
		} else {
			allowedOrigins = []string{}
		}
	}
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   allowedOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-Factory-ID"},
		AllowCredentials: false,
		MaxAge:           300,
	}))

	// Health & Prometheus-style metrics
	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if s.Cfg.AuthStrict {
			hdr := r.Header.Get("Authorization")
			authed := false
			if strings.HasPrefix(hdr, "Bearer ") {
				if claims, err := auth.ParseToken(s.Cfg.JWTSecret, strings.TrimSpace(strings.TrimPrefix(hdr, "Bearer "))); err == nil && claims.Scope == "" {
					if s.Store == nil || s.Store.ValidateTokenState(r.Context(), claims.ID, claims.UserID, claims.IssuedAtMs) == nil {
						authed = true
					}
				}
			}
			if !authed {
				writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"status":  "ok",
			"engine":  "cloudwego/eino@v0.9.24",
			"driver":  s.Store.Driver,
			"runners": s.Daemon.OnlineCount(),
			"time":    time.Now().Format(time.RFC3339),
		})
	})
	metricsHandler := func(w http.ResponseWriter, r *http.Request) {
		emps, _ := s.Store.ListEmployees(r.Context())
		tasks, _ := s.Store.ListTasks(r.Context())
		aps, _ := s.Store.ListApprovals(r.Context())
		pending := 0
		for _, a := range aps {
			if a.Status == "pending" {
				pending++
			}
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		fmt.Fprintf(w, "uniworker_employees_total %d\nuniworker_tasks_total %d\nuniworker_approvals_pending %d\nuniworker_ws_runners_online %d\n",
			len(emps), len(tasks), pending, s.Daemon.OnlineCount())
	}
	if s.Cfg.AuthStrict {
		r.With(s.jwtMW(true)).Get("/metrics", metricsHandler)
	} else {
		r.Get("/metrics", metricsHandler)
	}

	// Reverse WebSocket Hub for cross-network local daemons & edge MCP nodes
	r.Get("/ws/daemon", s.Daemon.ServeWS)
	r.Post("/hooks/plans/{id}", s.hook)

	// Inbound MCP Streamable HTTP gateway (/mcp/agent) — protected by JWT in strict mode
	mcpMW := s.jwtMW(s.Cfg.AuthStrict)
	r.With(mcpMW).Mount("/mcp/agent", mcpgateway.NewHTTPHandler(s.Store, s.Engine))

	// International Standards Discovery (A2A Agent Card + Official MCP Registry metadata)
	r.Get("/.well-known/agent-card.json", s.handleWellKnownAgentCard)
	r.Get("/.well-known/mcp/server.json", s.handleWellKnownMCPServer)

	// One-line cross-platform uniworker-agent installer scripts & single-binary distribution
	r.Get("/install/agent.sh", s.handleInstallScriptSh)
	r.Head("/install/agent.sh", s.handleInstallScriptSh)
	r.Get("/install/agent.ps1", s.handleInstallScriptPS1)
	r.Head("/install/agent.ps1", s.handleInstallScriptPS1)
	r.Get("/downloads/agent/{file}", s.handleDownloadAgentBinary)
	r.Head("/downloads/agent/{file}", s.handleDownloadAgentBinary)

	// REST + SSE API v1
	r.Route("/api/v1", func(api chi.Router) {
		api.Use(s.jwtMW(s.Cfg.AuthStrict))
		api.Use(s.menuGate)
		s.registerV6Routes(api)
		api.Get("/chats", s.chats)
		api.With(s.capability("run")).Post("/chats", s.chats)
		api.Get("/work", s.work)
		api.Get("/notices", s.notices)
		api.Post("/notices", s.notices)
		api.Get("/plans", s.planAPI)
		api.With(s.capability("automation")).Post("/plans", s.planAPI)
		api.With(s.capability("analytics")).Get("/analytics", s.analytics)
		api.With(s.capability("search")).Get("/search", s.search)
		api.With(s.capability("work")).Post("/work", s.work)
		api.With(s.capability("work")).Post("/work/{id}/plan", s.handleProjectPlan)
		api.Get("/work/{id}/history", s.work)
		api.Get("/work/{id}/files", s.workFiles)
		api.With(s.capability("work")).Post("/work/{id}/files", s.workFiles)
		api.Get("/resources", s.resources)
		api.With(s.requireRole("admin")).Post("/resources/profiles", s.importProfile)
		api.With(s.requireRole("admin")).Get("/resources/profiles/archived", s.handleArchivedProfiles)
		api.With(s.requireRole("admin")).Post("/resources/profiles/{kind}/{name}/archive", s.handleProfileArchive(true))
		api.With(s.requireRole("admin")).Post("/resources/profiles/{kind}/{name}/restore", s.handleProfileArchive(false))
		api.With(s.requireRole("admin")).Post("/resources/models", s.addModel)
		api.With(s.requireRole("admin")).Get("/resources/profiles", s.profileText)
		api.With(s.requireRole("admin")).Post("/resources/preview", s.profilePreview)
		api.With(s.requireRole("admin")).Put("/resources", s.resources)
		api.With(s.requireRole("admin")).Post("/users", s.member)
		api.With(s.taskAccess).Get("/tasks/{id}/messages", s.thread)
		api.With(s.taskAccess).Post("/tasks/{id}/messages", s.thread)
		api.With(s.taskAccess).Post("/tasks/{id}/seen", s.seen)

		api.Post("/auth/login", s.handleLogin)
		api.Get("/auth/sessions", s.sessions)
		api.Post("/auth/sessions", s.sessions)
		api.Post("/auth/logout", s.handleLogout)
		api.Get("/auth/me", s.handleMe)
		api.Get("/events", s.handleGlobalSSE)

		// Employees & declarative YAML revisions
		api.Get("/employees", s.handleListEmployees)
		api.With(s.requireRole("admin")).Get("/employees/archived", s.staff)
		api.With(s.requireRole("admin")).Post("/employees/{id}/manage", s.staff)
		api.With(s.employeeAccess).Get("/employees/{id}", s.handleGetEmployee)
		api.With(s.requireRole("admin")).Post("/employees", s.handleCreateEmployee)
		api.With(s.requireRole("admin")).Post("/employees/{id}/claim", s.handleClaimEmployee)
		api.With(s.requireRole("admin")).Put("/employees/{id}/spec", s.handleSaveSpec)
		api.With(s.employeeAccess).Get("/employees/{id}/revisions", s.handleListRevisions)
		api.With(s.employeeAccess).Get("/employees/{id}/memory", s.handleGetMemory)
		api.With(s.requireRole("admin")).Put("/employees/{id}/memory", s.handlePutMemory)

		// Roles & menu permissions
		api.Get("/roles", s.handleListRoles)
		api.With(s.requireRole("admin")).Post("/roles", s.handleSaveRole)
		api.With(s.requireRole("admin")).Post("/roles/{id}/archive", s.handleRoleArchive(true))
		api.With(s.requireRole("admin")).Post("/roles/{id}/restore", s.handleRoleArchive(false))
		api.Get("/users/{id}/roles", s.handleUserRoles)
		api.With(s.requireRole("admin")).Put("/users/{id}/roles", s.handleUserRoles)
		api.Get("/rbac/menus", s.handleRBACMenus)

		// Agent inventory & server-side agents
		api.Get("/agents", s.handleAgentMatrix)
		api.Get("/agents/catalog", s.handleAgentCatalog)
		api.With(s.requireRole("admin")).Post("/agents/catalog", s.handleAgentCatalog)
		api.Get("/runners/{id}/agents", s.handleRunnerAgents)
		api.Get("/server-agents", s.handleServerAgents)
		api.With(s.requireRole("admin")).Post("/server-agents", s.handleServerAgents)
		api.With(s.requireRole("admin")).Post("/server-agents/{id}/archive", s.handleServerAgentArchive(true))
		api.With(s.requireRole("admin")).Post("/server-agents/{id}/restore", s.handleServerAgentArchive(false))
		api.With(s.requireRole("admin")).Post("/server-agents/{id}/probe", s.handleServerAgentProbe)

		// Resource identity
		api.Get("/identity/resolve", s.handleResolveIdentity)
		api.Get("/identity/rules", s.handleIdentityRules)
		api.Get("/identity/duplicates", s.handleIdentityDuplicates)

		// Cross-task execution records & node search
		api.Get("/runs", s.handleListRuns)
		api.Get("/runs/nodes", s.handleSearchNodes)
		api.Get("/runs/{id}", s.handleGetRun)

		// Tasks & live SSE
		api.Get("/tasks", s.handleListTasks)
		api.With(s.capability("run")).Post("/tasks", s.handleCreateTask)
		api.With(s.taskAccess).Get("/tasks/{id}", s.handleGetTask)
		api.With(s.taskAccess).Get("/tasks/{id}/events", s.handleTaskSSE)
		api.With(s.taskAccess).Post("/tasks/{id}/cancel", s.handleCancelTask)
		api.With(s.taskAccess).Post("/tasks/{id}/handoff", s.handleHandoffTask)
		api.With(s.taskAccess).Get("/tasks/{id}/execution", s.handleTaskExecution)
		api.With(s.taskAccess).Post("/tasks/{id}/execution", s.handleTaskExecution)

		// Artifacts (e.g., SE-004 swimlane node refinement persisted to DB)
		api.With(s.requireRole("admin")).Patch("/artifacts/{id}", s.handleUpdateArtifact)

		// Approvals (CAS decision + original requester permission re-check + Eino resume)
		api.Get("/approvals", s.handleListApprovals)
		api.With(s.requireRole("admin", "approver"), s.approvalAccess).Post("/approvals/{id}/decision", s.handleApprovalDecision)

		// Connectors, Redaction rules & live tester
		api.With(s.requireRole("admin")).Get("/connectors", s.handleListConnectors)
		api.With(s.requireRole("admin")).Post("/connectors", s.handleCreateConnector)
		api.With(s.requireRole("admin")).Post("/connectors/{id}/probe", s.handleProbeConnector)
		api.With(s.requireRole("admin")).Patch("/connectors/{id}/toggle", s.handleToggleConnector)
		api.With(s.requireRole("admin")).Get("/guard/rules", s.handleListRedactionRules)
		api.Post("/guard/redact-test", s.handleRedactTest)

		// IM Channels (Feishu / DingTalk / WeCom)
		api.With(s.requireRole("admin")).Get("/channels", s.handleListChannels)
		api.With(s.requireRole("admin")).Put("/channels/{id}", s.handleUpdateChannel)

		// Runners (zero-trust enrollment, policy, encrypted MCP probe/call, revoke) & Audit / Settings / Metrics
		api.Get("/runners", s.handleListRunners)
		api.With(s.requireRole("admin")).Post("/runners/enroll-token", s.handleCreateEnrollToken)
		api.With(s.requireRole("admin")).Patch("/runners/{id}/policy", s.handleUpdateRunnerPolicy)
		api.With(s.requireRole("admin")).Post("/runners/{id}/probe", s.handleProbeRunner)
		api.With(s.requireRole("admin")).Post("/runners/{id}/mcp/{mcp}/call", s.handleCallRunnerMCP)
		api.With(s.requireRole("admin")).Post("/runners/{id}/revoke", s.handleRevokeRunner)
		api.With(s.requireRole("admin")).Get("/audit", s.handleListAudit)
		api.Get("/settings", s.handleGetSettings)
		api.With(s.requireRole("admin")).Put("/settings", s.handleSaveSettings)
		api.With(s.requireRole("admin")).Get("/metrics/overview", s.handleMetricsOverview)

		// Password change for authenticated user
		api.Post("/auth/change-password", s.handleChangePassword)

		// Direct SQL graph verification endpoint (SE-001 Pregel self-correction)

	})

	// Serve embedded React 19 SPA
	if s.WebFS != nil {
		fileServer := http.FileServer(http.FS(s.WebFS))
		r.NotFound(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "endpoint not found"})
				return
			}
			clean := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
			if clean != "" {
				if f, err := s.WebFS.Open(clean); err == nil {
					_ = f.Close()
					fileServer.ServeHTTP(w, r)
					return
				}
			}
			w.Header().Set("Cache-Control", "no-cache")
			indexBytes, err := fs.ReadFile(s.WebFS, "index.html")
			if err != nil {
				http.Error(w, "frontend bundle missing", http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(indexBytes)
		})
	}
	return r
}

func (s *Server) currentPrincipal(r *http.Request) auth.Principal {
	if p, ok := auth.PrincipalFromCtx(r.Context()); ok {
		return p
	}
	return auth.Principal{}
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := s.loginLim.clientKey(r)
	if !s.loginLim.allow(ip) {
		w.Header().Set("Retry-After", "300")
		writeErr(w, http.StatusTooManyRequests, "登录失败次数过多，请 5 分钟后再试")
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	username := strings.TrimSpace(body.Username)
	u, err := s.Store.GetUserByUsername(r.Context(), username)

	if err != nil || !auth.CheckPassword(u.PasswordHash, body.Password) {
		s.loginLim.recordFail(ip)
		writeErr(w, http.StatusUnauthorized, "用户名或密码错误")
		return
	}
	if u.Status != "active" {
		writeErr(w, http.StatusForbidden, "账号已停用")
		return
	}
	s.loginLim.reset(ip)
	p := auth.Principal{UserID: u.ID, Username: u.Username, DisplayName: u.DisplayName, Role: u.Role, Dept: u.Dept, Status: u.Status}
	tok, err := auth.IssueToken(s.Cfg.JWTSecret, p, 24*time.Hour)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	c, err := auth.ParseToken(s.Cfg.JWTSecret, tok)
	if err != nil || s.Store.RegisterSession(r.Context(), c, string([]rune(r.UserAgent())[:min(200, len([]rune(r.UserAgent())))])) != nil {
		writeErr(w, 500, "无法登记会话")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	s.Store.AppendAudit(r.Context(), p.UserID, p.DisplayName, "auth.login", "user", p.UserID, "ip="+ip)
	writeJSON(w, http.StatusOK, map[string]any{"token": tok, "user": p})
}

func (s *Server) jwtMW(strict bool) func(http.Handler) http.Handler {
	return auth.JWTMiddlewareWithValidator(s.Cfg.JWTSecret, strict, func(ctx context.Context, c *auth.Claims) error {
		if s.Store == nil {
			return nil
		}
		return s.Store.ValidateTokenState(ctx, c.ID, c.UserID, c.IssuedAtMs)
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	p := s.currentPrincipal(r)
	if c, ok := auth.ClaimsFromCtx(r.Context()); ok && c.ID != "" {
		exp := time.Now().Add(24 * time.Hour).Unix()
		if c.ExpiresAt != nil {
			exp = c.ExpiresAt.Unix()
		}
		_ = s.Store.RevokeToken(r.Context(), c.ID, p.UserID, exp)
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if len(body.NewPassword) < 10 {
		writeErr(w, http.StatusBadRequest, "新密码长度不能少于 10 位")
		return
	}
	p := s.currentPrincipal(r)
	u, err := s.Store.GetUserByUsername(r.Context(), p.Username)
	if err != nil || !auth.CheckPassword(u.PasswordHash, body.CurrentPassword) {
		writeErr(w, http.StatusUnauthorized, "当前密码不正确")
		return
	}
	hash, err := auth.HashPassword(body.NewPassword)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.Store.UpdateUserPassword(r.Context(), u.ID, hash); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.Store.InvalidateUserSessions(r.Context(), u.ID, time.Now().UnixMilli())
	if c, ok := auth.ClaimsFromCtx(r.Context()); ok && c.ID != "" {
		exp := time.Now().Add(24 * time.Hour).Unix()
		if c.ExpiresAt != nil {
			exp = c.ExpiresAt.Unix()
		}
		_ = s.Store.RevokeToken(r.Context(), c.ID, u.ID, exp)
	}
	s.Store.AppendAudit(r.Context(), p.UserID, p.DisplayName, "auth.password_changed", "user", u.ID, "用户已主动修改密码并吊销旧会话")
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	p := s.currentPrincipal(r)
	perm, err := s.effectivePerm(r.Context(), p)
	if err != nil || perm.Legacy {
		writeJSON(w, http.StatusOK, p)
		return
	}
	menus := map[string]string{}
	for k, v := range perm.Menus {
		menus[k] = v.String()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"userId":      p.UserID,
		"username":    p.Username,
		"displayName": p.DisplayName,
		"role":        p.Role,
		"dept":        p.Dept,
		"status":      p.Status,
		"menus":       menus,
		"scope": map[string]any{
			"all":      perm.Scope.All,
			"dept":     perm.Scope.Dept,
			"own":      perm.Scope.Own,
			"projects": perm.Scope.Projects,
		},
	})
}

func (s *Server) handleListEmployees(w http.ResponseWriter, r *http.Request) {
	emps, err := s.Store.ListEmployees(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	p := s.currentPrincipal(r)
	if p.Role != "admin" {
		g, err := s.Engine.Grants(r.Context())
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		visible := emps[:0]
		for _, v := range emps {
			if g.Allows("employee:"+v.ID, p.UserID) {
				visible = append(visible, v)
			}
		}
		emps = visible
	}
	writeJSON(w, http.StatusOK, emps)
}

func (s *Server) handleGetEmployee(w http.ResponseWriter, r *http.Request) {
	emp, err := s.Store.GetEmployee(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "employee not found")
		return
	}
	writeJSON(w, http.StatusOK, emp)
}

func (s *Server) handleCreateEmployee(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name       string `json:"name"`
		Category   string `json:"category"`
		Role       string `json:"role"`
		Duty       string `json:"duty"`
		Supervisor string `json:"supervisor"`
		CoCreator  string `json:"coCreator"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if strings.TrimSpace(body.Name) == "" || strings.TrimSpace(body.Duty) == "" {
		writeErr(w, http.StatusBadRequest, "岗位名称与职责设想必填")
		return
	}
	if body.Category == "" {
		body.Category = "职能支持"
	}
	if body.Role == "" {
		body.Role = "自由命题"
	}
	if body.Supervisor == "" {
		body.Supervisor = s.currentPrincipal(r).DisplayName
	}
	s.staffMu.Lock()
	defer s.staffMu.Unlock()
	body.Name = s.Engine.Redactor.RedactString(body.Name)
	body.Duty = s.Engine.Redactor.RedactString(body.Duty)
	id, badge, _ := s.Store.NextEmployeeBadge(r.Context())
	revID := "rev-" + uuid.NewString()[:8]
	yamlSpec := fmt.Sprintf("apiVersion: uniworker.example.org/v1\nkind: SiliconEmployee\nmetadata:\n  badge: %s\n  name: %q\n  category: %q\n  role: %q\n  supervisor: %q\n  coCreator: %q\nspec:\n  duty: %q\n  runtime:\n    engine: cloudwego/eino-adk@v0.9.24\n    permissionPolicy: preserve_original_requester\n    subagentMode: readonly_forced\n  budget:\n    monthlyTokenLimit: 1000000\n",
		badge, body.Name, body.Category, body.Role, body.Supervisor, body.CoCreator, body.Duty)
	emp := db.Employee{
		ID: id, Badge: badge, Name: body.Name, Category: body.Category, Role: body.Role,
		Archetype: "分析生成", Template: "chat", ExecutionMode: "builtin_eino", NetworkZone: "default",
		Icon: "spark", Color: "#2dd4bf", Duty: body.Duty, Status: "已创建",
		Supervisor: body.Supervisor, CoCreator: body.CoCreator, Model: s.Store.GetSetting(r.Context(), "llm_model"), EinoMode: "ReAct + Graph",
		ActiveRevisionID: revID, ActiveRevisionVer: "v0.1", BudgetTokens: 1000000,
		Guardrails:       []string{"严禁未授权写操作，默认只读执行", "所有关键输出保留溯源与人工确认"},
		Skills:           []db.SkillRef{},
		ToolsAllowlist:   []db.ToolPolicy{},
		KnowledgeBuckets: []string{},
		Routines:         []db.RoutineSpec{},

		YAMLSpec: yamlSpec,
	}
	if err := s.Store.UpsertEmployee(r.Context(), emp); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, _ = s.Store.CreateRevision(r.Context(), emp.ID, yamlSpec, body.Supervisor, "自由命题颁发新硅基员工工牌", "v0.1")
	s.Store.AppendAudit(r.Context(), s.currentPrincipal(r).UserID, s.currentPrincipal(r).DisplayName, "employee.created", "employee", emp.Badge, emp.Name)
	created, _ := s.Store.GetEmployee(r.Context(), emp.ID)
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleClaimEmployee(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	emp, err := s.Store.GetEmployee(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "employee not found")
		return
	}
	var body struct {
		Supervisor string `json:"supervisor"`
		CoCreator  string `json:"coCreator"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if body.Supervisor != "" {
		emp.Supervisor = body.Supervisor
	}
	if body.CoCreator != "" {
		emp.CoCreator = body.CoCreator
	}
	emp.Status = "共创中"
	if err := s.Store.UpsertEmployee(r.Context(), *emp); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, _ = s.Store.CreateRevision(r.Context(), emp.ID, emp.YAMLSpec, emp.Supervisor, "工牌已认领，联合共创者："+emp.CoCreator, "")
	s.Store.AppendAudit(r.Context(), s.currentPrincipal(r).UserID, s.currentPrincipal(r).DisplayName, "employee.claimed", "employee", emp.Badge, emp.Supervisor)
	updated, _ := s.Store.GetEmployee(r.Context(), emp.ID)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleSaveSpec(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var body struct {
		YAMLSpec string `json:"yamlSpec"`
		Note     string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.YAMLSpec) == "" {
		writeErr(w, http.StatusBadRequest, "yamlSpec required")
		return
	}
	if body.Note == "" {
		body.Note = "通过声明式 YAML 编辑器保存并生成不可变快照"
	}
	p := s.currentPrincipal(r)
	rev, err := s.Store.CreateRevision(r.Context(), id, body.YAMLSpec, p.DisplayName, body.Note, "")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Store.AppendAudit(r.Context(), p.UserID, p.DisplayName, "employee.revision", "employee", id, "生成新快照 "+rev.Ver)
	emp, _ := s.Store.GetEmployee(r.Context(), id)
	writeJSON(w, http.StatusOK, map[string]any{"revision": rev, "employee": emp})
}

func (s *Server) handleListRevisions(w http.ResponseWriter, r *http.Request) {
	revs, err := s.Store.ListRevisions(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, revs)
}

func (s *Server) handleListTasks(w http.ResponseWriter, r *http.Request) {
	p := s.currentPrincipal(r)
	var tasks []db.Task
	var err error
	if perm, perr := s.effectivePerm(r.Context(), p); perr == nil && !perm.Legacy {
		tasks, err = s.Store.TaskSummariesScoped(r.Context(), p, perm.Scope)
	} else {
		tasks, err = s.Store.TaskSummaries(r.Context(), p)
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, tasks)
}

func (s *Server) handleGetTask(w http.ResponseWriter, r *http.Request) {
	t, err := s.Store.GetTask(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "task not found")
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) handleCreateTask(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Selection  runtime.Selection `json:"selection"`
		EmployeeID string            `json:"employeeId"`
		Title      string            `json:"title"`
		Prompt     string            `json:"prompt"`
		ProjectID  string            `json:"projectId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if id, err := s.resolveID(r, uwrn.Employee, body.EmployeeID); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	} else {
		body.EmployeeID = id
	}
	if err := s.resolveSelection(r, &body.Selection); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if body.EmployeeID == "" || strings.TrimSpace(body.Prompt) == "" || len([]rune(body.Prompt)) > 8000 {
		writeErr(w, http.StatusBadRequest, "请选择员工并填写 1 到 8000 字的任务描述")
		return
	}
	r = r.WithContext(runtime.WithSelection(r.Context(), body.Selection))
	var task *db.Task
	var err error
	if r.URL.Query().Get("sync") == "1" {
		task, err = s.Engine.StartTask(r.Context(), body.EmployeeID, body.Title, body.Prompt, "人工指派", s.currentPrincipal(r))
	} else {
		task, err = s.Engine.StartTaskAsync(r.Context(), body.EmployeeID, body.Title, body.Prompt, "人工指派", s.currentPrincipal(r))
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if body.ProjectID != "" && task != nil {
		_ = s.Store.SetTaskProject(r.Context(), task.ID, body.ProjectID)
	}
	writeJSON(w, http.StatusCreated, task)
}

func (s *Server) handleGlobalSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	ch, unsub := s.Bus.Subscribe("*")
	defer unsub()

	fmt.Fprintf(w, "event: connected\ndata: {\"scope\":\"workspace\"}\n\n")
	flusher.Flush()
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case ev := <-ch:
			if c, ok := auth.ClaimsFromCtx(r.Context()); ok && (s.Store.ValidateTokenState(r.Context(), c.ID, c.UserID, c.IssuedAtMs) != nil || c.ExpiresAt != nil && time.Now().After(c.ExpiresAt.Time)) {
				return
			}
			p := s.currentPrincipal(r)
			if p.Role != "admin" && ev.Type != "work.updated" {
				t, err := s.Store.GetTask(r.Context(), ev.TaskID)
				if err != nil || t.RequesterID != p.UserID {
					if p.Role != "approver" || ev.Type != "approval.required" {
						continue
					}
					g, err := s.Engine.Grants(r.Context())
					if err != nil || t == nil || !g.CanApprove(p, t.EmployeeID) {
						continue
					}
					ev.Data = nil
				}
			}
			b, _ := json.Marshal(ev)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Type, string(b))
			flusher.Flush()
		case <-ticker.C:
			fmt.Fprintf(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

func (s *Server) handleCancelTask(w http.ResponseWriter, r *http.Request) {
	task, err := s.Engine.CancelTask(r.Context(), chi.URLParam(r, "id"), s.currentPrincipal(r))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (s *Server) handleTaskSSE(w http.ResponseWriter, r *http.Request) {
	taskID := chi.URLParam(r, "id")
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	ch, unsub := s.Bus.Subscribe(taskID)
	defer unsub()

	fmt.Fprintf(w, "event: connected\ndata: {\"taskId\":%q}\n\n", taskID)
	flusher.Flush()
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case ev := <-ch:
			if c, ok := auth.ClaimsFromCtx(r.Context()); ok && (s.Store.ValidateTokenState(r.Context(), c.ID, c.UserID, c.IssuedAtMs) != nil || c.ExpiresAt != nil && time.Now().After(c.ExpiresAt.Time)) {
				return
			}
			b, _ := json.Marshal(ev)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Type, string(b))
			flusher.Flush()
		case <-ticker.C:
			fmt.Fprintf(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

// handleTaskExecution reads or switches who executes a task: the employee and the agent profile.
func (s *Server) handleTaskExecution(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	if r.Method == "GET" {
		t, err := s.Store.GetTask(ctx, id)
		if err != nil {
			writeErr(w, http.StatusNotFound, "task not found")
			return
		}
		raw, _ := s.Store.Selection(ctx, id)
		agents, err := s.Engine.Agents(ctx)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"employeeId": t.EmployeeID, "status": t.Status, "selection": json.RawMessage(orEmptyJSON(raw)), "agents": agents})
		return
	}
	var body struct {
		EmployeeID string `json:"employeeId"`
		Agent      string `json:"agent"`
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	task, err := s.Engine.SetExecution(ctx, id, body.EmployeeID, body.Agent, s.currentPrincipal(r))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func orEmptyJSON(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return "{}"
	}
	return raw
}

func (s *Server) handleHandoffTask(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	task, err := s.Engine.HandoffTask(r.Context(), chi.URLParam(r, "id"), s.currentPrincipal(r), body.Reason)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (s *Server) handleUpdateArtifact(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Title   string         `json:"title"`
		Payload map[string]any `json:"payload"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	art, err := s.Store.UpdateArtifactPayload(r.Context(), chi.URLParam(r, "id"), body.Title, body.Payload, s.currentPrincipal(r).DisplayName)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	s.Store.AppendAudit(r.Context(), s.currentPrincipal(r).UserID, s.currentPrincipal(r).DisplayName, "artifact.edited", "artifact", art.ID, "手工精修回存 v"+fmt.Sprint(art.Version))
	writeJSON(w, http.StatusOK, art)
}

func (s *Server) handleListApprovals(w http.ResponseWriter, r *http.Request) {
	aps, err := s.Store.ListApprovals(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	p := s.currentPrincipal(r)
	g, err := s.Engine.Grants(r.Context())
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	visible := aps[:0]
	for _, v := range aps {
		v.CanDecide = g.CanDecide(p, &v)
		if p.Role == "admin" || v.CanDecide || v.OriginalRequesterID == p.UserID {
			visible = append(visible, v)
		}
	}
	aps = visible
	writeJSON(w, http.StatusOK, aps)
}

func (s *Server) handleApprovalDecision(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Approve    bool   `json:"approve"`
		Decision   string `json:"decision"` // optional: approved | rejected | returned
		EditedArgs string `json:"editedArgs"`
		Note       string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	id := chi.URLParam(r, "id")
	body.Note = s.Engine.Redactor.RedactString(body.Note)
	if strings.EqualFold(body.Decision, "returned") {
		if strings.TrimSpace(body.Note) == "" {
			writeErr(w, http.StatusBadRequest, "退回补充必须填写审批意见")
			return
		}
		p := s.currentPrincipal(r)
		ap, err := s.Store.GetApproval(r.Context(), id)
		g, gerr := s.Engine.Grants(r.Context())
		if err != nil || gerr != nil || !g.CanDecide(p, ap) {
			writeErr(w, 403, "已转交")
			return
		}
		if err := s.Store.MarkApprovalReturnedOrDelegated(r.Context(), id, "returned", body.Note, p.DisplayName, ap.DecidedBy); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		if ap, err := s.Store.GetApproval(r.Context(), id); err == nil {
			_ = s.Store.Say(r.Context(), ap.TaskID, ap.RunID, "system", "审批退回，请补充："+s.Engine.Redactor.RedactString(body.Note))
			_ = s.Store.UpdateTaskStatus(r.Context(), ap.TaskID, "waiting_input", ap.CheckpointID, 0, 0)
			s.Bus.Publish(runtime.SSEEvent{Type: "task.updated", TaskID: ap.TaskID, Data: map[string]string{"status": "waiting_input"}})
		}
		s.Store.AppendAudit(r.Context(), p.UserID, p.DisplayName, "approval.returned", "approval", id, body.Note)
		writeJSON(w, http.StatusOK, map[string]any{"status": "returned", "note": body.Note})
		return
	}
	approve := body.Approve || strings.EqualFold(body.Decision, "approved")
	task, err := s.Engine.ResumeApproval(r.Context(), id, s.currentPrincipal(r), approve, body.EditedArgs, body.Note)
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	if p := s.currentPrincipal(r); p.Role != "admin" && p.UserID != task.RequesterID {
		writeJSON(w, 200, map[string]string{"status": task.Status})
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (s *Server) handleListConnectors(w http.ResponseWriter, r *http.Request) {
	cs, err := s.Store.ListConnectors(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, cs)
}

func (s *Server) handleToggleConnector(w http.ResponseWriter, r *http.Request) {
	c, err := s.Store.ToggleConnector(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleListRedactionRules(w http.ResponseWriter, r *http.Request) {
	rules, err := s.Store.ListRedactionRules(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rules)
}

func (s *Server) handleRedactTest(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	res := s.Engine.Redactor.Redact(body.Text)
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleListChannels(w http.ResponseWriter, r *http.Request) {
	binds, err := s.Store.ListIMBindings(r.Context(), r.URL.Query().Get("archived") == "1")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	inbox, _ := s.Store.ListIMInbox(r.Context(), 15)
	writeJSON(w, http.StatusOK, map[string]any{"bindings": binds, "inbox": inbox})
}

func (s *Server) handleUpdateChannel(w http.ResponseWriter, r *http.Request) {
	var body struct{ Mode, Tenant, Secret string }
	if json.NewDecoder(r.Body).Decode(&body) != nil || len(body.Tenant) > 180 || len(body.Secret) > 512 {
		writeErr(w, 400, "配置无效")
		return
	}
	id := chi.URLParam(r, "id")
	if err := s.IMRouter.Configure(r.Context(), id, body.Mode, body.Tenant, body.Secret); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	p := s.currentPrincipal(r)
	s.Store.AppendAudit(r.Context(), p.UserID, p.DisplayName, "channel.configure", "im_binding", id, body.Mode)
	writeJSON(w, 200, map[string]string{"mode": body.Mode})
}
func (s *Server) handleListRunners(w http.ResponseWriter, r *http.Request) {
	runners, err := s.Store.ListRunners(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	for i := range runners {
		runners[i].ActiveTasks = s.Daemon.ActiveCalls(runners[i].ID)
		if runners[i].Status == "online" && !s.Daemon.IsOnline(runners[i].ID) {
			runners[i].Status = "offline"
			runners[i].HealthState = "offline"
		}
	}
	p := s.currentPrincipal(r)
	visible := runners[:0]
	for i := range runners {
		if p.Role == "admin" || daemonws.CanAccessRunner(&runners[i], p) {
			visible = append(visible, runners[i])
		}
	}
	writeJSON(w, http.StatusOK, visible)
}

func (s *Server) handleCreateEnrollToken(w http.ResponseWriter, r *http.Request) {
	var body struct {
		NetworkZone       string `json:"networkZone"`
		DefaultVisibility string `json:"defaultVisibility"`
		TTLSeconds        int    `json:"ttlSeconds"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	zone, err := sanitizeNetworkZone(body.NetworkZone)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	body.NetworkZone = zone
	if body.DefaultVisibility != "shared" && body.DefaultVisibility != "org" {
		body.DefaultVisibility = "owner_only"
	}
	if body.TTLSeconds < 0 {
		body.TTLSeconds = 0
	}
	nonce, _ := daemonws.RandomNonceB64(18)
	plainToken := "uw_enr_" + strings.NewReplacer("+", "A", "/", "B", "=", "").Replace(nonce)
	p := s.currentPrincipal(r)
	rec, err := s.Store.CreateEnrollToken(r.Context(), db.RunnerEnrollToken{
		TokenHash:         daemonws.HashEnrollToken(plainToken),
		OwnerUserID:       p.UserID,
		NetworkZone:       body.NetworkZone,
		DefaultVisibility: body.DefaultVisibility,
		TTLSeconds:        body.TTLSeconds,
		ExpiresAt:         time.Now().Add(5 * time.Minute).Format("2006-01-02 15:04:05"),
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Store.AppendAudit(r.Context(), p.UserID, p.DisplayName, "runner.enroll_token", "runner_enroll_token", rec.ID, "签发一次性配对码 zone="+body.NetworkZone)
	pubURL := s.baseURL(r)
	w.Header().Set("Cache-Control", "no-store")
	wsURL := strings.Replace(pubURL, "https://", "wss://", 1)
	wsURL = strings.Replace(wsURL, "http://", "ws://", 1) + "/ws/daemon"
	insecureFlag := ""
	if strings.HasPrefix(wsURL, "ws://") {
		insecureFlag = " -insecure-local"
	}
	ttlArg := ""
	if body.TTLSeconds > 0 {
		ttlArg = fmt.Sprintf(" -ttl %ds", body.TTLSeconds)
	}
	srvFP := s.Daemon.ServerFingerprint()
	fpArg := ""
	if srvFP != "" {
		fpArg = " -server-fp " + srvFP
	}
	linuxCmd := fmt.Sprintf("curl -fsSL %s/install/agent.sh | sh -s -- join -server %s -token %s -zone %s%s%s%s -autostart", pubURL, wsURL, plainToken, shellQuote(body.NetworkZone), insecureFlag, fpArg, ttlArg)
	winCmd := fmt.Sprintf("irm %s/install/agent.ps1 | iex; & (Join-Path $env:LOCALAPPDATA 'UniWorker/uniworker-agent.exe') join -server %s -token %s -zone %s%s%s%s -autostart", pubURL, wsURL, plainToken, shellQuote(body.NetworkZone), insecureFlag, fpArg, ttlArg)
	writeJSON(w, http.StatusCreated, map[string]any{
		"commands":          map[string]string{"linux": linuxCmd, "windows": winCmd},
		"id":                rec.ID,
		"token":             plainToken,
		"expiresAt":         rec.ExpiresAt,
		"networkZone":       rec.NetworkZone,
		"visibility":        rec.DefaultVisibility,
		"wsUrl":             wsURL,
		"serverFingerprint": srvFP,
		"linuxCommand":      linuxCmd,
		"winCommand":        winCmd,
	})
}

func (s *Server) handleUpdateRunnerPolicy(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	p := s.currentPrincipal(r)
	existing, err := s.Store.GetRunner(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "runner not found")
		return
	}
	if p.Role != "admin" && existing.OwnerUserID != p.UserID {
		writeErr(w, http.StatusForbidden, "权限不足：仅管理员或设备所有者可修改策略")
		return
	}
	var body struct {
		Name               string   `json:"name"`
		NetworkZone        string   `json:"networkZone"`
		Visibility         string   `json:"visibility"`
		SharedWith         []string `json:"sharedWith"`
		MaxConcurrentTasks int      `json:"maxConcurrentTasks"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	rn, err := s.Store.UpdateRunnerPolicy(r.Context(), id, body.Name, body.NetworkZone, body.Visibility, body.SharedWith, body.MaxConcurrentTasks)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	s.Daemon.UpdateLivePolicy(id, rn.Visibility, rn.SharedWith, rn.MaxConcurrentTasks)
	s.Store.AppendAudit(r.Context(), p.UserID, p.DisplayName, "runner.policy", "runner", id, fmt.Sprintf("visibility=%s zone=%s maxConc=%d", rn.Visibility, rn.NetworkZone, rn.MaxConcurrentTasks))
	writeJSON(w, http.StatusOK, rn)
}

func (s *Server) handleProbeRunner(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	mcps, err := s.Daemon.ProbeRunner(r.Context(), s.currentPrincipal(r), id)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"runnerId": id, "mcpServers": mcps})
}

func (s *Server) handleCallRunnerMCP(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	mcpName := chi.URLParam(r, "mcp")
	var body struct {
		Tool string         `json:"tool"`
		Args map[string]any `json:"args"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Tool) == "" {
		writeErr(w, http.StatusBadRequest, "tool required")
		return
	}
	res, err := s.Daemon.CallMCP(r.Context(), s.currentPrincipal(r), id, mcpName, body.Tool, body.Args)
	if err != nil {
		writeErr(w, http.StatusForbidden, err.Error())
		return
	}
	p := s.currentPrincipal(r)
	s.Store.AppendAudit(r.Context(), p.UserID, p.DisplayName, "runner.mcp_call", "runner", id, fmt.Sprintf("%s.%s ok=%v blocked=%s redacted=%d", mcpName, body.Tool, res.OK, res.BlockedBy, res.RedactedCount))
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleRevokeRunner(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	p := s.currentPrincipal(r)
	existing, err := s.Store.GetRunner(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "runner not found")
		return
	}
	if p.Role != "admin" && existing.OwnerUserID != p.UserID {
		writeErr(w, http.StatusForbidden, "权限不足：仅管理员或设备所有者可吊销设备")
		return
	}
	if err := s.Daemon.RevokeAndDisconnect(r.Context(), id); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Store.AppendAudit(r.Context(), p.UserID, p.DisplayName, "runner.revoked", "runner", id, "已吊销 Ed25519 公钥并强制断开隧道")
	writeJSON(w, http.StatusOK, map[string]string{"status": "revoked", "runnerId": id})
}

func (s *Server) handleCreateConnector(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name     string `json:"name"`
		Endpoint string `json:"endpoint"`
		Proto    string `json:"proto"`
		Auth     string `json:"auth"`
		Mode     string `json:"mode"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Name) == "" {
		writeErr(w, http.StatusBadRequest, "name required")
		return
	}
	c, err := s.Store.CreateConnector(r.Context(), db.MCPConnector{
		Name: body.Name, Endpoint: strings.TrimSpace(body.Endpoint),
		Proto: body.Proto, Auth: body.Auth, Mode: body.Mode, Enabled: true,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (s *Server) handleProbeConnector(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	c, err := s.Store.GetConnector(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "connector not found")
		return
	}
	if strings.TrimSpace(c.Endpoint) == "" {
		writeErr(w, http.StatusBadRequest, "该连接器未配置真实 HTTP Endpoint（内置连接器由 Eino 引擎托管）")
		return
	}
	if err := validateExternalURL(c.Endpoint, s.Cfg.AllowPrivateProbe); err != nil {
		writeErr(w, http.StatusForbidden, err.Error())
		return
	}
	pctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: "uniworker-center", Version: "1.1.0"}, nil)
	cs, err := client.Connect(pctx, &mcp.StreamableClientTransport{Endpoint: c.Endpoint, MaxRetries: 0, DisableStandaloneSSE: true}, nil)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "真实 MCP 探测失败: "+err.Error())
		return
	}
	defer cs.Close()
	res, err := cs.ListTools(pctx, nil)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "MCP ListTools 失败: "+err.Error())
		return
	}
	names := make([]string, 0, len(res.Tools))
	for _, t := range res.Tools {
		names = append(names, t.Name)
	}
	updated, err := s.Store.UpdateConnectorTools(r.Context(), id, names, fmt.Sprintf("探测成功 · %d Tools", len(names)))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleWellKnownAgentCard(w http.ResponseWriter, r *http.Request) {
	base := s.baseURL(r)
	skills := make([]map[string]any, 0)
	if !s.Cfg.AuthStrict {
		emps, _ := s.Store.ListEmployees(r.Context())
		for _, e := range emps {
			skills = append(skills, map[string]any{
				"id":          e.ID,
				"name":        e.Badge + " " + e.Name,
				"description": e.Duty,
				"tags":        []string{e.Category, e.Archetype, e.Status},
			})
		}
	}
	br := s.Store.GetBranding(r.Context())
	org := br.OrgName
	if org == "" {
		org = br.PlatformName
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"protocolVersion": "0.3.0",
		"name":            br.PlatformName,
		"description":     br.Subtitle,
		"url":             base + "/mcp/agent",
		"version":         "1.1.0",
		"authRequired":    s.Cfg.AuthStrict,
		"provider":        map[string]string{"organization": org},
		"capabilities": map[string]any{
			"streaming":         true,
			"pushNotifications": false,
			"zeroTrustEdge":     true,
		},
		"securitySchemes": map[string]any{
			"bearerAuth": map[string]string{"type": "http", "scheme": "bearer"},
		},
		"skills": skills,
	})
}

func (s *Server) handleWellKnownMCPServer(w http.ResponseWriter, r *http.Request) {
	base := s.baseURL(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"$schema":     "https://static.modelcontextprotocol.io/schemas/2025-12-11/server.schema.json",
		"name":        "io.uniworker/center",
		"description": "UniWorker Enterprise MCP Gateway exposing 14 Silicon Employees and authorized zero-trust edge MCP bridges",
		"version":     "1.1.0",
		"remotes": []map[string]any{
			{"type": "streamable-http", "url": base + "/mcp/agent"},
		},
	})
}

func (s *Server) handleInstallScriptSh(w http.ResponseWriter, r *http.Request) {
	base := s.baseURL(r)
	w.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
	script := fmt.Sprintf(`#!/bin/sh
set -e
ARCH="$(uname -m)"
case "$ARCH" in
  x86_64|amd64) GOARCH="amd64" ;;
  aarch64|arm64) GOARCH="arm64" ;;
  *) echo "Unsupported arch: $ARCH" >&2; exit 1 ;;
esac
OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
BIN_DIR="${HOME}/.local/bin"
mkdir -p "$BIN_DIR"
URL="%s/downloads/agent/uniworker-agent-${OS}-${GOARCH}"
echo "Downloading $URL ..."
curl -fsSL "$URL" -o "${BIN_DIR}/uniworker-agent"
chmod +x "${BIN_DIR}/uniworker-agent"
echo "Installed to ${BIN_DIR}/uniworker-agent"
if [ "$#" -gt 0 ]; then
  exec "${BIN_DIR}/uniworker-agent" "$@"
fi
`, base)
	_, _ = w.Write([]byte(script))
}

func (s *Server) handleInstallScriptPS1(w http.ResponseWriter, r *http.Request) {
	base := s.baseURL(r)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	script := fmt.Sprintf(`$ErrorActionPreference = "Stop"
$dir = Join-Path $env:LOCALAPPDATA "UniWorker"
New-Item -ItemType Directory -Path $dir -Force | Out-Null
$exe = Join-Path $dir "uniworker-agent.exe"
$url = "%s/downloads/agent/uniworker-agent-windows-amd64.exe"
Write-Host "Downloading $url ..."
Invoke-WebRequest -Uri $url -OutFile $exe
$userPath = [Environment]::GetEnvironmentVariable("Path", "User")
if ($userPath -notlike "*$dir*") {
  [Environment]::SetEnvironmentVariable("Path", "$userPath;$dir", "User")
  $env:Path += ";$dir"
}
Write-Host "Installed to $exe"
`, base)
	_, _ = w.Write([]byte(script))
}

func (s *Server) handleDownloadAgentBinary(w http.ResponseWriter, r *http.Request) {
	name := filepath.Base(chi.URLParam(r, "file"))
	allowed := map[string]bool{
		"uniworker-agent-linux-amd64":       true,
		"uniworker-agent-linux-arm64":       true,
		"uniworker-agent-windows-amd64.exe": true,
	}
	if !allowed[name] {
		writeErr(w, http.StatusNotFound, "binary not available")
		return
	}
	candidates := []string{
		filepath.Join("./server/bin/dist", name),
		filepath.Join("./bin/dist", name),
		filepath.Join("/app/dist", name),
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
			w.Header().Set("Content-Type", "application/octet-stream")
			http.ServeFile(w, r, p)
			return
		}
	}
	writeErr(w, http.StatusNotFound, "agent binary "+name+" not built on server yet")
}

func (s *Server) baseURL(r *http.Request) string {
	if s.Cfg.PublicURL != "" && !strings.Contains(s.Cfg.PublicURL, "127.0.0.1") {
		return strings.TrimRight(s.Cfg.PublicURL, "/")
	}
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	if r.Host != "" {
		return scheme + "://" + r.Host
	}
	return strings.TrimRight(s.Cfg.PublicURL, "/")
}

func (s *Server) handleListAudit(w http.ResponseWriter, r *http.Request) {
	qv := r.URL.Query()
	if qv.Get("paged") == "1" {
		page, _ := strconv.Atoi(qv.Get("page"))
		pageSize, _ := strconv.Atoi(qv.Get("pageSize"))
		res, err := s.Store.QueryAuditLogs(r.Context(), db.AuditQuery{
			Keyword:      qv.Get("q"),
			Category:     qv.Get("category"),
			Action:       qv.Get("action"),
			Actor:        qv.Get("actor"),
			ResourceType: qv.Get("resourceType"),
			ResourceID:   qv.Get("resourceId"),
			From:         qv.Get("from"),
			To:           qv.Get("to"),
			Page:         page,
			PageSize:     pageSize,
		})
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, res)
		return
	}
	limit, _ := strconv.Atoi(qv.Get("limit"))
	if limit <= 0 {
		limit = 50
	}
	logs, err := s.Store.ListAuditLogs(r.Context(), limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, logs)
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	apiKey := s.Cfg.LLMAPIKey
	if k := s.Store.GetSecretSetting(r.Context(), "llm_api_key"); k != "" {
		apiKey = k
	}
	baseURL := s.Cfg.LLMBaseURL
	if u := s.Store.GetSetting(r.Context(), "llm_base_url"); u != "" {
		baseURL = u
	}
	model := s.Cfg.LLMDefaultModel
	if m := s.Store.GetSetting(r.Context(), "llm_model"); m != "" {
		model = m
	}
	mode := "unconfigured"
	if apiKey != "" && baseURL != "" && model != "" {
		mode = "openai_live"
	}
	writeJSON(w, http.StatusOK, db.Settings{
		LLMBaseURL:     baseURL,
		LLMModel:       model,
		LLMKeySet:      apiKey != "",
		RuntimeMode:    mode,
		DBDriver:       s.Store.Driver,
		ApprovalTTLSec: s.Cfg.ApprovalTTLSeconds,
		MCPGatewayURL:  s.Cfg.PublicURL + "/mcp/agent",
		DaemonWSURL:    strings.Replace(s.Cfg.PublicURL, "http", "ws", 1) + "/ws/daemon",
	})
}

func (s *Server) handleSaveSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		LLMBaseURL string `json:"llmBaseUrl"`
		LLMAPIKey  string `json:"llmApiKey"`
		LLMModel   string `json:"llmModel"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	endpoint := strings.TrimRight(strings.TrimSpace(body.LLMBaseURL), "/")
	model := strings.TrimSpace(body.LLMModel)
	key := strings.TrimSpace(body.LLMAPIKey)
	if !strings.HasPrefix(endpoint, "https://") || model == "" {
		writeErr(w, 400, "请填写 HTTPS 模型服务地址和模型名")
		return
	}
	if err := validateExternalURL(endpoint, s.Cfg.AllowPrivateProbe); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	oldURL := s.Store.GetSetting(r.Context(), "llm_base_url")
	if oldURL == "" {
		oldURL = s.Cfg.LLMBaseURL
	}
	if key == "" && (endpoint != strings.TrimRight(oldURL, "/") || (s.Cfg.LLMAPIKey == "" && s.Store.GetSecretSetting(r.Context(), "llm_api_key") == "")) {
		writeErr(w, 400, "首次配置或更换服务地址时请填写 API Key")
		return
	}
	if err := s.Store.SaveModelSettings(r.Context(), endpoint, model, key); err != nil {
		writeErr(w, 500, "模型配置保存失败")
		return
	}
	s.handleGetSettings(w, r)
}

func (s *Server) handleMetricsOverview(w http.ResponseWriter, r *http.Request) {
	emps, _ := s.Store.ListEmployees(r.Context())
	tasks, _ := s.Store.ListTasks(r.Context())
	aps, _ := s.Store.ListApprovals(r.Context())
	pending := 0
	for _, a := range aps {
		if a.Status == "pending" {
			pending++
		}
	}
	var totalUsed, totalBudget int64
	for _, e := range emps {
		totalUsed += e.UsedTokens
		totalBudget += e.BudgetTokens
	}
	var duration float64
	var measured, completed int
	for _, t := range tasks {
		if t.Status == "done" {
			completed++
			if t.DurationSec > 0 {
				duration += t.DurationSec
				measured++
			}
		}
	}
	var avg *float64
	if measured > 0 {
		mean := duration / float64(measured)
		avg = &mean
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"totalEmployees": len(emps), "totalTasks": len(tasks), "pendingApprovals": pending,
		"avgDurationSec": avg, "deliveredTasks": completed,
		"totalUsedTokens": totalUsed,
		"totalBudget":     totalBudget,
	})
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
