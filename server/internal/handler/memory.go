package handler

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"

	"uniworker/internal/runtime"
)

// handleGetMemory returns the employee's memory.md as stored on disk.
func (s *Server) handleGetMemory(w http.ResponseWriter, r *http.Request) {
	body, err := runtime.ReadMemory(s.Cfg.EmployeesDir, chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"body": body, "bytes": len(body)})
}

// handlePutMemory replaces the employee's memory.md. Only admins may edit it, and the audit
// trail records the size only — memory stays out of the database and out of the audit log.
func (s *Server) handlePutMemory(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if _, err := s.Store.GetEmployee(r.Context(), id); err != nil {
		writeErr(w, 404, "员工不存在")
		return
	}
	var b struct {
		Body string `json:"body"`
	}
	if json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&b) != nil {
		writeErr(w, 400, "请求无效")
		return
	}
	n, err := runtime.WriteMemory(s.Cfg.EmployeesDir, id, b.Body)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	p := s.currentPrincipal(r)
	s.Store.AppendAudit(r.Context(), p.UserID, p.DisplayName, "employee.memory.updated", "employee", id, fmt.Sprintf("bytes=%d", n))
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"bytes": n})
}
