package handler

import (
	"errors"
	"github.com/google/uuid"
	"net/http"
	"uniworker/internal/db"
)

// Copy only planning fields. Ownership, membership, discussions, execution and grants never cross the boundary.
func (s *Server) importWork(r *http.Request, b workAction, all map[string]db.Work, people map[string]string) ([]db.Work, error) {
	invalid := errors.New("导入内容无效、关联缺失或超过 100 项")
	project := all[b.Item.ID]
	if project.Kind != "project" || project.Archived || project.Version != b.Item.Version || len(b.Items) == 0 || len(b.Items) > 100 {
		return nil, invalid
	}
	ids := map[string]string{}
	for _, x := range b.Items {
		if x.ID == "" || ids[x.ID] != "" || (x.Kind != "issue" && x.Kind != "doc") {
			return nil, invalid
		}
		ids[x.ID] = uuid.NewString()
	}
	incoming := []db.Work{}
	for _, x := range b.Items {
		dst := db.Work{ID: ids[x.ID], Kind: x.Kind, Title: x.Title, Body: x.Body, Folder: x.Folder, Labels: x.Labels, Fields: x.Fields, Project: project.ID, Start: x.Start, Due: x.Due, Priority: x.Priority, State: x.State}
		for ref, key := range map[*string]string{&dst.Parent: x.Parent, &dst.Blocker: x.Blocker, &dst.Source: x.Source, &dst.Duplicate: x.Duplicate} {
			if key != "" && ids[key] == "" {
				return nil, invalid
			}
			*ref = ids[key]
		}
		all[dst.ID] = dst
		incoming = append(incoming, dst)
	}
	out := []db.Work{}
	for _, x := range incoming {
		id := x.ID
		x.ID = ""
		saved, err := s.applyWork(r, workAction{Action: "save", Item: x}, all, people)
		if err != nil {
			return nil, err
		}
		v := saved[0]
		v.ID = id
		out = append(out, v)
	}
	return out, nil
}
