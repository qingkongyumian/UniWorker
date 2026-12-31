package handler

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
)

// handleListRuns lists execution records across tasks with keyset pagination.
func (s *Server) handleListRuns(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	runs, err := s.Store.ListRuns(r.Context(), s.currentPrincipal(r), q.Get("taskId"), q.Get("employeeId"), q.Get("before"), q.Get("beforeId"), limit)
	if err != nil {
		writeErr(w, 500, "读取执行记录失败")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"runs": runs})
}

// handleGetRun returns one execution record with its trace nodes and resource snapshot.
func (s *Server) handleGetRun(w http.ResponseWriter, r *http.Request) {
	p := s.currentPrincipal(r)
	id := chi.URLParam(r, "id")
	run, err := s.Store.GetRun(r.Context(), p, id)
	if err != nil {
		writeErr(w, 404, "执行记录不存在或无权访问")
		return
	}
	steps, err := s.Store.ListRunSteps(r.Context(), id)
	if err != nil {
		writeErr(w, 500, "读取节点失败")
		return
	}
	selection, goal, output, _ := s.Store.RunContext(r.Context(), run.TaskID, id)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{
		"run":   run,
		"steps": steps,
		"snapshot": map[string]string{
			"selection": selection,
			"goal":      goal,
			"output":    output,
		},
	})
}

// handleSearchNodes searches trace nodes across the tasks the caller can see.
func (s *Server) handleSearchNodes(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	term := strings.TrimSpace(q.Get("q"))
	if term == "" {
		writeErr(w, 400, "请输入检索词")
		return
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	hits, err := s.Store.SearchNodes(r.Context(), s.currentPrincipal(r), term, q.Get("kind"), q.Get("taskId"), limit)
	if err != nil {
		writeErr(w, 500, "检索节点失败")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"nodes": hits})
}
