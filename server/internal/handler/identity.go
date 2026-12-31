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
