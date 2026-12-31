package handler

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"uniworker/internal/db"
)

// handleProjectPlan turns a stage goal into task proposals for one project. It never writes:
// the UI adopts the proposals it wants, which keeps the human in the loop.
func (s *Server) handleProjectPlan(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var body struct {
		Text string `json:"text"`
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil {
		writeErr(w, 400, "请求无效")
		return
	}
	p := s.currentPrincipal(r)
	items, err := s.Store.WorkList(r.Context(), p)
	if err != nil {
		writeErr(w, 500, "读取项目失败")
		return
	}
	var project *db.Work
	for i := range items {
		if items[i].ID == id && items[i].Kind == "project" {
			project = &items[i]
			break
		}
	}
	if project == nil {
		writeErr(w, 404, "项目不存在或无权访问")
		return
	}
	proposals, err := s.Engine.PlanProposals(r.Context(), p, *project, body.Text)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"proposals": proposals})
}
