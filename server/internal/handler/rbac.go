package handler

import (
	"context"
	"net/http"
	"os"
	"strings"

	"uniworker/internal/auth"
	"uniworker/internal/db"
	"uniworker/internal/rbac"
)

// Perm is the effective permission of a principal: menu levels plus the data scope.
// Legacy means "no role model applies" — enforcement off, admin, or no roles granted — and every
// gate then behaves exactly as it did before roles existed.
type Perm struct {
	Menus  map[string]rbac.Level
	Scope  db.Scope
	Legacy bool
}

func envFlag(key string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// rbacEnforce is the master switch. It stays off by default so the role model ships without
// changing anyone's access; turning it on is an explicit deployment decision.
func rbacEnforce() bool { return envFlag("UNIWORKER_RBAC_ENFORCE") }

// rbacHideRead is stage B: with it on, a menu the caller cannot see also 404s on reads.
// Stage A (default) only blocks writes, so switching the model on cannot hide data by accident.
func rbacHideRead() bool { return envFlag("UNIWORKER_RBAC_HIDE_READ") }

func legacyPerm() Perm {
	p := Perm{Legacy: true, Menus: map[string]rbac.Level{}, Scope: db.Scope{All: true}}
	for _, k := range rbac.Keys {
		p.Menus[k] = rbac.Edit
	}
	return p
}

// effectivePerm resolves the roles of a principal. Roles are read from the database on every
// request — never from the JWT — so a role change takes effect immediately.
func (s *Server) effectivePerm(ctx context.Context, p auth.Principal) (Perm, error) {
	if !rbacEnforce() || p.Role == "admin" {
		return legacyPerm(), nil
	}
	roles, err := s.Store.UserRoles(ctx, p.UserID)
	if err != nil {
		return Perm{}, err
	}
	if len(roles) == 0 {
		return legacyPerm(), nil
	}
	perm := Perm{Menus: map[string]rbac.Level{}}
	rank := -1
	for _, role := range roles {
		for k, v := range role.Menus {
			perm.Menus[k] = rbac.Max(perm.Menus[k], rbac.ParseLevel(v))
		}
		sc := rbac.Scope(role.DataScope)
		if sc == rbac.ScopeProjects {
			perm.Scope.Projects = append(perm.Scope.Projects, role.Projects...)
		}
		if sc.Rank() > rank {
			rank = sc.Rank()
			switch sc {
			case rbac.ScopeAll:
				perm.Scope.All = true
			case rbac.ScopeDept:
				perm.Scope.Dept = p.Dept
			case rbac.ScopeOwn:
				perm.Scope.Own = true
			}
		}
	}
	return perm, nil
}

// menuKeyForPath maps an API path to the menu that governs it. An empty result means the path is
// not governed by a menu (session bootstrap, SSE, MCP gateway).
func menuKeyForPath(path string) string {
	p := strings.TrimPrefix(path, "/api/v1")
	switch {
	case strings.HasPrefix(p, "/resources/models"), strings.HasPrefix(p, "/settings"):
		return "models"
	case strings.HasPrefix(p, "/tasks"), strings.HasPrefix(p, "/artifacts"):
		return "tasks"
	case strings.HasPrefix(p, "/chats"):
		return "chats"
	case strings.HasPrefix(p, "/runs"):
		return "runs"
	case strings.HasPrefix(p, "/work"):
		return "projects"
	case strings.HasPrefix(p, "/plans"), strings.HasPrefix(p, "/hooks"):
		return "plans"
	case strings.HasPrefix(p, "/approvals"), strings.HasPrefix(p, "/delegate"), strings.HasPrefix(p, "/reviewers"):
		return "approvals"
	case strings.HasPrefix(p, "/search"):
		return "search"
	case strings.HasPrefix(p, "/analytics"), strings.HasPrefix(p, "/metrics"):
		return "analytics"
	case strings.HasPrefix(p, "/notices"):
		return "inbox"
	case strings.HasPrefix(p, "/employees"):
		return "staff"
	case strings.HasPrefix(p, "/runners"):
		return "hosts"
	case strings.HasPrefix(p, "/agents"):
		return "agents"
	case strings.HasPrefix(p, "/mcp"):
		return "mcp"
	case strings.HasPrefix(p, "/skills"):
		return "skills"
	case strings.HasPrefix(p, "/resources"):
		return "resources"
	case strings.HasPrefix(p, "/connectors"):
		return "connectors"
	case strings.HasPrefix(p, "/channels"):
		return "channels"
	case strings.HasPrefix(p, "/guard"):
		return "redaction"
	case strings.HasPrefix(p, "/branding"):
		return "branding"
	case strings.HasPrefix(p, "/users"):
		return "members"
	case strings.HasPrefix(p, "/audit"):
		return "audit"
	case strings.HasPrefix(p, "/identity"):
		return "identity"
	case strings.HasPrefix(p, "/factories"):
		return "setup"
	case strings.HasPrefix(p, "/auth"):
		return "account"
	}
	return ""
}

// sessionPaths must stay reachable for every role, otherwise the app cannot sign in or load.
var sessionPaths = []string{"/auth/login", "/auth/logout", "/auth/me", "/auth/sessions", "/auth/change-password", "/auth/providers"}

// menuGate enforces the menu levels. It is additive: the existing requireRole / capability /
// taskAccess checks keep running, so a role can only ever narrow access.
func (s *Server) menuGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !rbacEnforce() {
			next.ServeHTTP(w, r)
			return
		}
		key := menuKeyForPath(r.URL.Path)
		if key == "" {
			next.ServeHTTP(w, r)
			return
		}
		for _, sp := range sessionPaths {
			if strings.HasSuffix(r.URL.Path, sp) {
				next.ServeHTTP(w, r)
				return
			}
		}
		p := s.currentPrincipal(r)
		if p.UserID == "" {
			next.ServeHTTP(w, r) // 未登录由 jwtMW 处理
			return
		}
		perm, err := s.effectivePerm(r.Context(), p)
		if err != nil || perm.Legacy {
			next.ServeHTTP(w, r)
			return
		}
		level := perm.Menus[key]
		write := r.Method != http.MethodGet && r.Method != http.MethodHead
		if write && level < rbac.Edit {
			writeErr(w, http.StatusForbidden, "权限不足：当前角色对「"+rbac.Label(key)+"」只有只读权限")
			return
		}
		if !write && level < rbac.Read && rbacHideRead() {
			writeErr(w, http.StatusNotFound, "无权访问")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// scopeWork narrows a work-item list to the caller's data scope.
func (s *Server) scopeWork(r *http.Request, items []db.Work) []db.Work {
	p := s.currentPrincipal(r)
	perm, err := s.effectivePerm(r.Context(), p)
	if err != nil || perm.Legacy || perm.Scope.All {
		return items
	}
	inDept, _ := s.Store.UsersInDept(r.Context(), perm.Scope.Dept)
	inProjects := map[string]bool{}
	for _, id := range perm.Scope.Projects {
		inProjects[id] = true
	}
	out := items[:0]
	for _, v := range items {
		switch {
		case perm.Scope.Own && v.Owner == p.UserID:
		case perm.Scope.Dept != "" && inDept[v.Owner]:
		case len(inProjects) > 0 && (inProjects[v.ID] || inProjects[v.Project]):
		default:
			continue
		}
		out = append(out, v)
	}
	return out
}
