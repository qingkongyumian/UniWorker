package handler

import (
	"encoding/json"
	"net/http"
	"slices"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"uniworker/internal/db"
	"uniworker/internal/rbac"
)

var (
	roleLevels = []string{"none", "read", "edit"}
	roleScopes = []string{"all", "dept", "own", "projects"}
)

func (s *Server) handleListRoles(w http.ResponseWriter, r *http.Request) {
	roles, err := s.Store.Roles(r.Context())
	if err != nil {
		writeErr(w, 500, "读取角色失败")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"roles": roles})
}

func (s *Server) handleSaveRole(w http.ResponseWriter, r *http.Request) {
	var body db.Role
	if json.NewDecoder(r.Body).Decode(&body) != nil {
		writeErr(w, 400, "请求无效")
		return
	}
	if body.ID == "" {
		body.ID = "role-" + uuid.NewString()[:8]
	}
	if !slices.Contains(roleScopes, body.DataScope) {
		writeErr(w, 400, "数据范围无效")
		return
	}
	for k, v := range body.Menus {
		if !slices.Contains(roleLevels, v) {
			writeErr(w, 400, "菜单权限只能是 none / read / edit")
			return
		}
		if !slices.Contains(rbac.Keys, k) {
			writeErr(w, 400, "未知菜单 "+k)
			return
		}
	}
	if body.DataScope == "projects" && len(body.Projects) == 0 {
		writeErr(w, 400, "指定项目范围需要至少一个项目")
		return
	}
	if err := s.Store.SaveRole(r.Context(), body); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	p := s.currentPrincipal(r)
	s.Store.AppendAudit(r.Context(), p.UserID, p.DisplayName, "role.saved", "role", body.ID, body.Name)
	writeJSON(w, 200, map[string]string{"id": body.ID})
}

func (s *Server) handleRoleArchive(archived bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		if err := s.Store.SetRoleArchived(r.Context(), id, archived); err != nil {
			writeErr(w, 404, err.Error())
			return
		}
		p := s.currentPrincipal(r)
		action := "role.restored"
		if archived {
			action = "role.archived"
		}
		s.Store.AppendAudit(r.Context(), p.UserID, p.DisplayName, action, "role", id, "")
		writeJSON(w, 200, map[string]string{"id": id})
	}
}

func (s *Server) handleUserRoles(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if r.Method == http.MethodGet {
		roles, err := s.Store.UserRoles(r.Context(), id)
		if err != nil {
			writeErr(w, 500, "读取成员角色失败")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, 200, map[string]any{"roles": roles})
		return
	}
	var body struct {
		RoleIDs []string `json:"roleIds"`
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil {
		writeErr(w, 400, "请求无效")
		return
	}
	p := s.currentPrincipal(r)
	if err := s.Store.SetUserRoles(r.Context(), id, body.RoleIDs, p.UserID); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	s.Store.AppendAudit(r.Context(), p.UserID, p.DisplayName, "user.roles.saved", "user", id, "")
	writeJSON(w, 200, map[string]string{"userId": id})
}

// handleRBACMenus exposes the menu groups, levels and scopes so the UI renders the permission
// matrix from the same source of truth the server enforces.
func (s *Server) handleRBACMenus(w http.ResponseWriter, r *http.Request) {
	type item struct {
		Key   string `json:"key"`
		Label string `json:"label"`
	}
	type group struct {
		Title string `json:"title"`
		Items []item `json:"items"`
	}
	groups := make([]group, 0, len(rbac.MenuGroups))
	for _, g := range rbac.MenuGroups {
		items := make([]item, 0, len(g.Items))
		for _, it := range g.Items {
			items = append(items, item{Key: it.Key, Label: it.Label})
		}
		groups = append(groups, group{Title: g.Title, Items: items})
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{
		"groups": groups,
		"levels": [][]string{{"none", "不可见"}, {"read", "只读"}, {"edit", "可编辑"}},
		"scopes": [][]string{{"all", "全部数据"}, {"dept", "本部门"}, {"own", "仅本人"}, {"projects", "指定项目"}},
	})
}
