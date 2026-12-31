package handler

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"uniworker/internal/uwrn"
)

// handleResolveIdentity resolves a locator — uid, ID form, path form or short code — to an
// identity. Identifiers are never reused, so a locator for a deleted resource resolves to
// "not found" instead of pointing at something else.
func (s *Server) handleResolveIdentity(w http.ResponseWriter, r *http.Request) {
	loc := strings.TrimSpace(r.URL.Query().Get("loc"))
	if loc == "" {
		writeErr(w, 400, "请提供定位符")
		return
	}
	res, err := s.Store.ResolveLocator(r.Context(), s.factoryID(r), loc)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		writeErr(w, 404, "未找到该资源；标识永不复用，旧链接会解析到已删除")
	case errors.Is(err, uwrn.ErrBadLocator):
		writeErr(w, 400, "定位符格式无效")
	case err != nil:
		writeErr(w, 500, "解析失败")
	default:
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, 200, res)
	}
}

// handleIdentityRules returns the naming rules; uwrn.Specs stays the single source of truth, so
// the UI never hard-codes them.
func (s *Server) handleIdentityRules(w http.ResponseWriter, r *http.Request) {
	type rule struct {
		Type       string `json:"type"`
		CodePrefix string `json:"codePrefix"`
		Parent     string `json:"parent"`
		Name       string `json:"name"` // free | warn | unique
		Versioned  bool   `json:"versioned"`
	}
	order := []uwrn.Type{
		uwrn.Host, uwrn.Employee, uwrn.Agent, uwrn.MCP, uwrn.Tool, uwrn.Skill, uwrn.Project,
		uwrn.Task, uwrn.Run, uwrn.Plan, uwrn.Channel, uwrn.Provider, uwrn.Member, uwrn.Rule,
	}
	out := make([]rule, 0, len(order))
	for _, t := range order {
		spec := uwrn.Specs[t]
		name := "free"
		switch spec.Name {
		case uwrn.NameWarn:
			name = "warn"
		case uwrn.NameUnique:
			name = "unique"
		}
		out = append(out, rule{Type: string(t), CodePrefix: spec.CodePrefix, Parent: string(spec.Parent), Name: name, Versioned: spec.Versioned})
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"rules": out})
}

// handleIdentityDuplicates reports name collisions the identity rules care about.
func (s *Server) handleIdentityDuplicates(w http.ResponseWriter, r *http.Request) {
	groups, err := s.Store.DuplicateGroups(r.Context())
	if err != nil {
		writeErr(w, 500, "重名体检失败")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"groups": groups})
}
