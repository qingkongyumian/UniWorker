package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"uniworker/internal/auth"
	"uniworker/internal/db"
	"uniworker/internal/runtime"
)

type workAction struct {
	Items             []db.Work
	Mention, Proposed string
	Line              int
	Action            string            `json:"action"`
	Item              db.Work           `json:"item"`
	Ids               []string          `json:"ids"`
	CommentID         string            `json:"commentId"`
	Text              string            `json:"text"`
	Selection         runtime.Selection `json:"selection"`
}

func (s *Server) work(w http.ResponseWriter, r *http.Request) {
	p := s.currentPrincipal(r)
	ctx := r.Context()
	if r.Method == "POST" {
		s.workMu.Lock()
		defer s.workMu.Unlock()
	}
	items, err := s.Store.WorkList(ctx, p)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	items = s.scopeWork(r, items)
	items = hideDeletedComments(items, p)
	all := map[string]db.Work{}
	for _, v := range items {
		all[v.ID] = v
	}
	if id := chi.URLParam(r, "id"); id != "" {
		if _, ok := all[id]; !ok {
			writeErr(w, 404, "无权读取历史")
			return
		}
		hist, err := s.Store.WorkHistory(ctx, id)
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, hist)
		return
	}
	people, err := s.Store.Roster(ctx)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if r.Method == "GET" {
		writeJSON(w, 200, map[string]any{"items": items, "people": people})
		return
	}
	var b workAction
	if json.NewDecoder(r.Body).Decode(&b) != nil {
		writeErr(w, 400, "无效操作")
		return
	}
	save, err := s.applyWork(r, b, all, people)
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	if err = s.Store.WorkSave(ctx, save, p.UserID); err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	for _, v := range save {
		s.Store.AppendAudit(ctx, p.UserID, p.DisplayName, "work."+b.Action, v.Kind, v.ID, fmt.Sprintf("v%d", v.Version))
	}
	s.Bus.Publish(runtime.SSEEvent{Type: "work.updated", TaskID: "", Data: nil})
	writeJSON(w, 200, save)
}

// hideDeletedComments blanks the text of archived comments for everyone except their author and
// admins, so a removed comment can be restored without leaking its content.
func hideDeletedComments(items []db.Work, p auth.Principal) []db.Work {
	out := make([]db.Work, len(items))
	copy(out, items)
	for i := range out {
		for j := range out[i].Comments {
			c := &out[i].Comments[j]
			if c.Deleted && c.Author != p.UserID && p.Role != "admin" {
				c.Body = ""
			}
		}
	}
	return out
}

func (s *Server) applyWork(r *http.Request, b workAction, all map[string]db.Work, people map[string]string) ([]db.Work, error) {
	ctx := r.Context()
	p := s.currentPrincipal(r)
	deny := errors.New("对象或关联不可用，或没有操作权限")
	input := b.Item
	manage := func(v db.Work) bool {
		return p.Role == "admin" || v.Owner == p.UserID || all[v.Project].Owner == p.UserID
	}
	edit := func(v db.Work) bool {
		return manage(v) || v.Kind == "issue" && v.Assignee == p.UserID || v.Kind == "doc" && slices.Contains(all[v.Project].Members, p.UserID)
	}
	if b.Action == "import" {
		return s.importWork(r, b, all, people)
	}
	if b.Action == "batch" {
		if len(b.Ids) == 0 || len(b.Ids) > 100 || !slices.Contains([]string{"待处理", "进行中", "待验收", "已完成"}, input.State) {
			return nil, deny
		}
		var out []db.Work
		for _, id := range b.Ids {
			v, ok := all[id]
			if !ok || !edit(v) || v.Kind != "issue" || v.Archived || all[v.Project].Archived || v.Blocker != "" && all[v.Blocker].State != "已完成" {
				return nil, deny
			}
			v.State = input.State
			out = append(out, v)
		}
		return out, nil
	}
	v, exists := all[input.ID]
	if input.ID != "" && (!exists || v.Version != input.Version) {
		return nil, errors.New("对象已变化或不可访问，请刷新")
	}
	if !exists {
		if b.Action != "save" || !slices.Contains([]string{"issue", "project", "doc", "squad", "template"}, input.Kind) {
			return nil, deny
		}
		v = db.Work{ID: uuid.NewString(), Kind: input.Kind, Owner: p.UserID, Project: input.Project}
		if v.Kind == "project" || v.Kind == "template" || v.Kind == "squad" {
			v.Project = ""
		}
	}
	project := all[v.Project]
	if v.Project != "" && (project.Kind != "project" || project.Archived || project.Private && p.Role != "admin" && p.UserID != project.Owner && !slices.Contains(project.Members, p.UserID)) {
		return nil, deny
	}
	if v.Project != "" && !project.Private && p.Role != "admin" && p.UserID != project.Owner && !slices.Contains(project.Members, p.UserID) {
		return nil, errors.New("公开项目仅成员可写")
	}
	if v.Archived && b.Action != "archive" {
		return nil, deny
	}
	mask := s.Engine.Redactor.RedactString
	switch b.Action {
	case "save":
		if !edit(v) || strings.TrimSpace(input.Title) == "" || len([]rune(input.Title)) > 160 || len(input.Body) > 200000 {
			return nil, errors.New("请检查权限、标题和正文长度")
		}
		v.Title = mask(input.Title)
		if v.Kind == "doc" || v.Kind == "project" {
			v.Folder = mask(strings.TrimSpace(input.Folder))
		}
		v.Body = mask(input.Body)
		v.Labels = mask(input.Labels)
		v.Fields = input.Fields
		for k, val := range v.Fields {
			v.Fields[k] = mask(val)
		}
		if v.Kind == "project" {
			for _, id := range input.Members {
				if people[id] == "" {
					return nil, deny
				}
			}
			v.Private = input.Private
			v.Members = input.Members
		}
		if v.Kind == "project" || v.Kind == "squad" {
			if len(input.Steps) > 30 {
				return nil, deny
			}
			for _, id := range input.Steps {
				emp, err := s.Store.GetEmployee(ctx, id)
				g, gerr := s.Engine.Grants(ctx)
				if err != nil || gerr != nil || emp.ID != id || !s.Store.StaffActive(ctx, id) || p.Role != "admin" && !g.Allows("employee:"+id, p.UserID) {
					return nil, deny
				}
			}
			v.Steps = input.Steps
		}
		if v.Kind == "issue" {
			if input.Assignee != "" && (people[input.Assignee] == "" || v.Project == "" && input.Assignee != p.UserID || v.Project != "" && input.Assignee != project.Owner && !slices.Contains(project.Members, input.Assignee)) {
				return nil, errors.New("负责人须属于当前项目")
			}
			if input.Start != "" {
				if _, err := time.Parse("2006-01-02", input.Start); err != nil || input.Due != "" && input.Start > input.Due {
					return nil, errors.New("请检查开始和截止日期")
				}
			}
			v.Start = input.Start
			if input.Due != "" {
				if _, err := time.Parse("2006-01-02", input.Due); err != nil {
					return nil, err
				}
			}
			if input.Employee != "" {
				if _, err := s.Store.GetEmployee(ctx, input.Employee); err != nil {
					return nil, deny
				}
				g, err := s.Engine.Grants(ctx)
				if err != nil || p.Role != "admin" && !g.Allows("employee:"+input.Employee, p.UserID) {
					return nil, deny
				}
			}
			v.Assignee = input.Assignee
			v.Employee = input.Employee
			v.Due = input.Due
			v.Priority = input.Priority
			v.State = mask(input.State)
			if v.State == "" {
				v.State = "待处理"
			}
			v.Blocker = input.Blocker
			v.Duplicate = input.Duplicate
			v.Source = input.Source
			if !exists {
				v.Steps = project.Steps
				if input.Source != "" && all[input.Source].Kind == "squad" {
					v.Steps = all[input.Source].Steps
					v.Source = ""
				}
				if len(v.Steps) > 0 && v.Employee == "" {
					v.Employee = v.Steps[0]
				}
			}
			if v.Source != "" && (all[v.Source].Kind != "doc" || all[v.Source].Project != v.Project) {
				return nil, deny
			}
			if v.Blocker != "" && v.State == "已完成" && all[v.Blocker].State != "已完成" {
				return nil, errors.New("阻塞项未完成")
			}
		}
		if v.Kind == "issue" || v.Kind == "doc" {
			v.Parent = input.Parent
			for i, ref := range []string{v.Parent, v.Blocker, v.Duplicate} {
				seen := map[string]bool{v.ID: true}
				for ref != "" {
					item, ok := all[ref]
					if !ok || seen[ref] || item.Project != v.Project || item.Kind != v.Kind {
						return nil, errors.New("关联不能跨项目或形成循环")
					}
					seen[ref] = true
					ref = []string{item.Parent, item.Blocker, item.Duplicate}[i]
				}
			}
		}
	case "archive", "delete":
		if !manage(v) {
			return nil, deny
		}
		if b.Action == "archive" {
			v.Archived = !v.Archived
		} else {
			for _, other := range all {
				if slices.Contains([]string{other.Project, other.Source, other.Parent, other.Blocker, other.Duplicate}, v.ID) {
					return nil, errors.New("请先移除关联")
				}
			}
			files, _, err := s.Store.WorkFiles(ctx, v.ID, p.UserID)
			if err != nil || len(files) > 0 {
				return nil, errors.New("请先清理附件")
			}
			v.Deleted = true
		}
	case "comment", "pin", "resolve", "like", "edit", "remove", "unremove", "react", "adopt":
		if v.Kind != "issue" && v.Kind != "doc" {
			return nil, deny
		}
		i := slices.IndexFunc(v.Comments, func(c db.Comment) bool { return c.ID == b.CommentID })
		if b.CommentID != "" && (i < 0 || v.Comments[i].Deleted && b.Action != "unremove") {
			return nil, deny
		}
		if (b.Action == "comment" || b.Action == "edit") && (strings.TrimSpace(b.Text) == "" || len([]rune(b.Text)) > 8000) {
			return nil, errors.New("请输入 1 至 8000 字")
		}
		if b.Action == "comment" {
			if b.Mention != "" && (people[b.Mention] == "" || b.Mention != v.Owner && b.Mention != project.Owner && !slices.Contains(project.Members, b.Mention)) {
				return nil, deny
			}
			if b.Proposed != "" {
				g, err := s.Engine.Grants(ctx)
				if err != nil || v.Kind != "issue" || !s.Store.StaffActive(ctx, b.Proposed) {
					return nil, deny
				}
				emp, err := s.Store.GetEmployee(ctx, b.Proposed)
				if err != nil || emp.ID != b.Proposed || p.Role != "admin" && !g.Allows("employee:"+emp.ID, p.UserID) {
					return nil, deny
				}
			}
			anchor := ""
			if b.Line != 0 {
				lines := strings.Split(v.Body, "\n")
				if v.Kind != "doc" || b.Line < 1 || b.Line > len(lines) {
					return nil, deny
				}
				anchor = excerpt(lines[b.Line-1], 300)
			}
			v.Comments = append(v.Comments, db.Comment{Mention: b.Mention, Proposed: b.Proposed, Line: b.Line, Anchor: anchor, ID: uuid.NewString(), Reply: b.CommentID, Body: mask(b.Text), Author: p.UserID, Name: p.DisplayName, At: time.Now().Format(time.DateTime)})
		} else {
			if i < 0 {
				return nil, deny
			}
			c := &v.Comments[i]
			switch b.Action {
			case "adopt":
				if !edit(v) || c.Accepted || c.Proposed == "" || v.Kind != "issue" || !s.Store.StaffActive(ctx, c.Proposed) {
					return nil, deny
				}
				g, err := s.Engine.Grants(ctx)
				if err != nil || p.Role != "admin" && !g.Allows("employee:"+c.Proposed, p.UserID) {
					return nil, deny
				}
				if len(v.Tasks) > 0 {
					last, e := s.Store.GetTask(ctx, v.Tasks[len(v.Tasks)-1])
					if e != nil || slices.Contains([]string{"in_progress", "waiting_approval", "waiting_input"}, last.Status) {
						return nil, deny
					}
				}
				v.Employee = c.Proposed
				c.Accepted = true
			case "react":
				if !slices.Contains([]string{"👍", "🎉", "👀", "🤔"}, b.Text) {
					return nil, deny
				}
				if c.Reactions == nil {
					c.Reactions = map[string][]string{}
				}
				ids := c.Reactions[b.Text]
				if j := slices.Index(ids, p.UserID); j >= 0 {
					ids = slices.Delete(ids, j, j+1)
				} else {
					ids = append(ids, p.UserID)
				}
				c.Reactions[b.Text] = ids
			case "like":
				if j := slices.Index(c.Likes, p.UserID); j >= 0 {
					c.Likes = slices.Delete(c.Likes, j, j+1)
				} else {
					c.Likes = append(c.Likes, p.UserID)
				}
			case "pin":
				if !edit(v) {
					return nil, deny
				}
				c.Pinned = !c.Pinned
			case "resolve":
				if !edit(v) && c.Author != p.UserID {
					return nil, deny
				}
				c.Resolved = !c.Resolved
			case "edit":
				if c.Author != p.UserID {
					return nil, deny
				}
				c.Body = mask(b.Text)
			case "remove":
				if c.Author != p.UserID && !manage(v) {
					return nil, deny
				}
				// Keep the body so the comment can be restored; the API hides it from everyone else.
				c.Deleted = true
			case "unremove":
				if c.Author != p.UserID && !manage(v) {
					return nil, deny
				}
				c.Deleted = false
			}
		}
	case "next", "start":
		if v.Kind != "issue" || !edit(v) || v.Duplicate != "" {
			return nil, deny
		}
		if v.Blocker != "" && all[v.Blocker].State != "已完成" {
			return nil, errors.New("请先完成阻塞议题")
		}
		var last *db.Task
		if len(v.Tasks) > 0 {
			last, _ = s.Store.GetTask(ctx, v.Tasks[len(v.Tasks)-1])
			if last == nil || slices.Contains([]string{"waiting_input", "in_progress", "waiting_approval"}, last.Status) {
				return nil, errors.New("请先处理上一轮执行")
			}
		}
		if b.Action == "next" {
			if len(v.Tasks) <= v.StageStart || last == nil || last.Status != "done" || v.Stage+1 >= len(v.Steps) {
				return nil, errors.New("上一步尚未完成或没有下一步")
			}
			v.Stage++
			v.StageStart = len(v.Tasks)
			v.Employee = v.Steps[v.Stage]
			v.State = "待处理"
			break
		}
		if v.Employee == "" {
			return nil, errors.New("请先分配数字员工")
		}
		goal := v.Title + "\n" + v.Body
		if project.Body != "" {
			goal += "\n项目说明：" + excerpt(project.Body, 1600)
		}
		if v.Source != "" {
			goal += "\n参考文档：" + excerpt(all[v.Source].Body, 2400)
		}
		for _, c := range v.Comments[max(0, len(v.Comments)-4):] {
			if !c.Deleted && !c.Resolved {
				goal += "\n讨论参考：" + excerpt(c.Body, 400)
			}
		}
		if last != nil && last.RequesterID == p.UserID && last.Artifact != nil {
			goal += "\n上一轮结果：" + excerpt(fmt.Sprint(last.Artifact.Payload["markdown"]), 1600)
		}
		if len([]rune(goal)) > 12000 {
			return nil, errors.New("执行上下文超过 12000 字，请精简议题正文")
		}
		task, err := s.Engine.StartTaskAsync(runtime.WithSelection(ctx, b.Selection), v.Employee, v.Title, goal, "议题执行", p)
		if err != nil {
			return nil, err
		}
		v.Tasks = append(v.Tasks, task.ID)
		v.State = "进行中"
	default:
		return nil, deny
	}
	return []db.Work{v}, nil
}
func excerpt(s string, n int) string { return string([]rune(s)[:min(n, len([]rune(s)))]) }

func (s *Server) notices(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p := s.currentPrincipal(r)
	if r.Method == "POST" {
		s.workMu.Lock()
		defer s.workMu.Unlock()
	}
	items, err := s.Store.WorkList(ctx, p)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	prefs, err := s.Store.Preferences(ctx, p.UserID)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	var b struct {
		Action   string
		Versions map[string]int
	}
	if r.Method == "POST" && (json.NewDecoder(r.Body).Decode(&b) != nil || len(b.Versions) == 0) {
		writeErr(w, 400, "需要指定对象和版本")
		return
	}
	updates := map[string]db.WorkPreference{}
	out := []map[string]any{}
	for _, v := range items {
		pref := prefs[v.ID]
		if version, ok := b.Versions[v.ID]; ok {
			if version != v.Version {
				writeErr(w, 409, "内容已变更，请刷新后重试")
				return
			}
			switch b.Action {
			case "follow", "mute":
				f := b.Action == "follow"
				pref.Follow = &f
			case "read":
				pref.Seen = v.Version
			case "unread":
				pref.Seen = 0
			case "archive":
				pref.Archived = v.Version
				pref.Until = 0
			case "restore":
				pref.Archived = 0
				pref.Until = 0
			case "later":
				pref.Until = time.Now().Add(time.Hour).Unix()
			default:
				writeErr(w, 400, "无效操作")
				return
			}
			updates[v.ID] = pref
		}
		follow := v.Owner == p.UserID || v.Assignee == p.UserID || slices.Contains(v.Members, p.UserID) || slices.ContainsFunc(v.Comments, func(c db.Comment) bool { return !c.Deleted && (c.Author == p.UserID || c.Mention == p.UserID) })
		if pref.Follow != nil {
			follow = *pref.Follow
		}
		if follow {
			out = append(out, map[string]any{"id": v.ID, "version": v.Version, "title": v.Title, "at": v.Modified, "read": pref.Seen >= v.Version, "archived": pref.Archived >= v.Version, "until": pref.Until})
		}
	}
	if len(updates) != len(b.Versions) {
		writeErr(w, 404, "订阅对象已不可用")
		return
	}
	if len(updates) > 0 {
		if err = s.Store.SavePreferences(ctx, p.UserID, updates); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
	}
	writeJSON(w, 200, out)
}
