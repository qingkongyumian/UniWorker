package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
)

func (s *Server) staff(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if r.Method == "GET" {
		items, err := s.Store.ArchivedStaff(ctx)
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, items)
		return
	}
	var b struct {
		Action, Name, Duty, Revision string
		Budget                       int64
	}
	if json.NewDecoder(r.Body).Decode(&b) != nil {
		writeErr(w, 400, "参数无效")
		return
	}
	p := s.currentPrincipal(r)
	emp, err := s.Store.GetEmployee(ctx, chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, 404, "员工不存在")
		return
	}
	switch b.Action {
	case "archive", "restore":
		err = s.Store.ArchiveStaff(ctx, emp.ID, b.Action == "archive")
	case "edit":
		if strings.TrimSpace(b.Name) == "" || len([]rune(b.Name)) > 80 || strings.TrimSpace(b.Duty) == "" || len([]rune(b.Duty)) > 8000 || b.Budget <= 0 || b.Budget > 10000000000 {
			writeErr(w, 400, "请检查姓名、职责和预算")
			return
		}
		emp.Name = s.Engine.Redactor.RedactString(b.Name)
		emp.Duty = s.Engine.Redactor.RedactString(b.Duty)
		emp.BudgetTokens = b.Budget
		emp.ActiveRevisionID = b.Revision
		err = s.Store.EditStaff(ctx, emp, p.DisplayName)
	default:
		writeErr(w, 400, "操作无效")
		return
	}
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	s.Store.AppendAudit(ctx, p.UserID, p.DisplayName, "staff."+b.Action, "employee", emp.ID, "")
	writeJSON(w, 200, map[string]bool{"ok": true})
}
