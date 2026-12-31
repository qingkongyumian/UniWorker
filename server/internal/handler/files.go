package handler

import (
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"net/http"
	"slices"
	"strings"
	"uniworker/internal/db"
)

func (s *Server) workFiles(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p := s.currentPrincipal(r)
	id := chi.URLParam(r, "id")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == "POST" {
		s.workMu.Lock()
		defer s.workMu.Unlock()
	}
	items, err := s.Store.WorkList(ctx, p)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	var v, project db.Work
	for _, x := range items {
		if x.ID == id {
			v = x
			break
		}
	}
	if v.ID == "" || !slices.Contains([]string{"project", "issue", "doc"}, v.Kind) {
		writeErr(w, 404, "对象不存在")
		return
	}
	if v.Project != "" {
		for _, x := range items {
			if x.ID == v.Project {
				project = x
				break
			}
		}
	} else if v.Kind == "project" {
		project = v
	}
	files, used, err := s.Store.WorkFiles(ctx, id, p.UserID)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	manage := p.Role == "admin" || p.UserID == project.Owner || p.UserID == v.Owner
	canWrite := !v.Archived && !project.Archived && (manage || slices.Contains(project.Members, p.UserID))
	if r.Method == "GET" {
		if file := r.URL.Query().Get("file"); file != "" {
			b, err := s.Store.ReadWorkFile(ctx, id, file)
			if err != nil {
				writeErr(w, 404, "附件不存在")
				return
			}
			writeJSON(w, 200, map[string]any{"content": b})
			return
		}
		writeJSON(w, 200, map[string]any{"files": files, "used": used, "budget": db.FileBudget, "write": canWrite, "manage": manage})
		return
	}
	var input struct {
		Remove, Name string
		Content      []byte
	}
	if json.NewDecoder(r.Body).Decode(&input) != nil {
		writeErr(w, 400, "无效附件")
		return
	}
	if input.Remove != "" {
		if !slices.ContainsFunc(files, func(f db.WorkFile) bool { return f.ID == input.Remove && (manage || p.UserID == f.Owner) }) {
			writeErr(w, 403, "无权删除")
			return
		}
		if err := s.Store.RemoveWorkFile(ctx, id, input.Remove); err != nil {
			writeErr(w, 500, "删除失败")
			return
		}
		s.Store.AppendAudit(ctx, p.UserID, p.DisplayName, "file.remove", "work", id, input.Remove)
		writeJSON(w, 200, map[string]bool{"removed": true})
		return
	}
	if !canWrite {
		writeErr(w, 403, "不可上传")
		return
	}
	if len(input.Content) == 0 || len(input.Content) > 1<<20 || strings.TrimSpace(input.Name) == "" || len(input.Name) > 255 || strings.ContainsAny(input.Name, "/\\\r\n\x00") {
		writeErr(w, 400, "文件名无效或超过 1 MiB")
		return
	}
	file, err := s.Store.SaveWorkFile(ctx, id, p.UserID, s.Engine.Redactor.RedactString(input.Name), http.DetectContentType(input.Content), input.Content)
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	s.Store.AppendAudit(ctx, p.UserID, p.DisplayName, "file.add", "work", id, file)
	writeJSON(w, 201, map[string]string{"id": file})
}
