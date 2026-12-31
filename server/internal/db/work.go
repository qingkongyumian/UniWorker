package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"uniworker/internal/auth"
)

// Work is an independently versioned planning object. Runs live in tasks.
type Work struct {
	Start      string            `json:"start"`
	Folder     string            `json:"folder"`
	ID         string            `json:"id"`
	Kind       string            `json:"kind"`
	Owner      string            `json:"owner"`
	Project    string            `json:"project"`
	Version    int               `json:"version"`
	Modified   string            `json:"modified"`
	Title      string            `json:"title"`
	Body       string            `json:"body"`
	Private    bool              `json:"private"`
	Members    []string          `json:"members"`
	Archived   bool              `json:"archived"`
	Deleted    bool              `json:"deleted"`
	State      string            `json:"state"`
	Priority   string            `json:"priority"`
	Due        string            `json:"due"`
	Assignee   string            `json:"assignee"`
	Employee   string            `json:"employee"`
	Labels     string            `json:"labels"`
	Fields     map[string]string `json:"fields"`
	Parent     string            `json:"parent"`
	Blocker    string            `json:"blocker"`
	Duplicate  string            `json:"duplicate"`
	Source     string            `json:"source"`
	Steps      []string          `json:"steps"`
	Stage      int               `json:"stage"`
	StageStart int               `json:"stageStart"`
	Tasks      []string          `json:"tasks"`
	Comments   []Comment         `json:"comments"`
}
type Comment struct {
	Mention   string              `json:"mention,omitempty"`
	Proposed  string              `json:"proposed,omitempty"`
	Accepted  bool                `json:"accepted,omitempty"`
	Anchor    string              `json:"anchor,omitempty"`
	Line      int                 `json:"line,omitempty"`
	Reactions map[string][]string `json:"reactions,omitempty"`
	ID        string              `json:"id"`
	Author    string              `json:"author"`
	Name      string              `json:"name"`
	Body      string              `json:"body"`
	Reply     string              `json:"reply"`
	Pinned    bool                `json:"pinned"`
	Resolved  bool                `json:"resolved"`
	Deleted   bool                `json:"deleted"`
	Likes     []string            `json:"likes"`
	At        string              `json:"at"`
}
type WorkRevision struct {
	Version int    `json:"version"`
	Actor   string `json:"actor"`
	At      string `json:"at"`
	Title   string `json:"title"`
	Body    string `json:"body"`
}

func (s *Store) WorkList(ctx context.Context, p auth.Principal) ([]Work, error) {
	rows, err := s.query(ctx, "SELECT payload FROM work_items ORDER BY modified DESC,id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	visible := map[string]bool{}
	all := []Work{}
	for rows.Next() {
		var raw string
		var v Work
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(raw), &v); err != nil {
			return nil, err
		}
		if v.Kind == "project" && !v.Deleted && (!v.Private || p.Role == "admin" || v.Owner == p.UserID || slices.Contains(v.Members, p.UserID)) {
			visible[v.ID] = true
		}
		all = append(all, v)
	}
	out := []Work{}
	for _, v := range all {
		if v.Deleted {
			continue
		}
		if v.Kind == "project" && visible[v.ID] || v.Kind != "project" && (visible[v.Project] || v.Project == "" && v.Owner == p.UserID) {
			out = append(out, v)
		}
	}
	return out, rows.Err()
}
func (s *Store) WorkSave(ctx context.Context, items []Work, actor string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for i := range items {
		v := &items[i]
		v.Version++
		v.Modified = nowStr()
		raw, err := json.Marshal(v)
		if err != nil {
			return err
		}
		if len(raw) > 1<<20 {
			return errors.New("内容超过 1 MiB，请拆分")
		}
		if v.Version == 1 {
			_, err = tx.ExecContext(ctx, s.q("INSERT INTO work_items(id,kind,project_id,owner_id,version,modified,payload) VALUES(?,?,?,?,?,?,?)"), v.ID, v.Kind, v.Project, v.Owner, v.Version, v.Modified, string(raw))
		} else {
			var res sql.Result
			res, err = tx.ExecContext(ctx, s.q("UPDATE work_items SET payload=?,modified=?,version=? WHERE id=? AND version=?"), string(raw), v.Modified, v.Version, v.ID, v.Version-1)
			if err == nil {
				if n, _ := res.RowsAffected(); n != 1 {
					return errors.New("已有更新，请刷新后再编辑")
				}
			}
		}
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, s.q("INSERT INTO work_revisions(item_id,version,actor,modified,payload) VALUES(?,?,?,?,?)"), v.ID, v.Version, actor, v.Modified, string(raw))
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}
func (s *Store) WorkHistory(ctx context.Context, id string) ([]WorkRevision, error) {
	rows, err := s.query(ctx, "SELECT actor,payload FROM work_revisions WHERE item_id=? ORDER BY version DESC LIMIT 50", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []WorkRevision{}
	for rows.Next() {
		var a, raw string
		var v Work
		if err = rows.Scan(&a, &raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(raw), &v); err != nil {
			return nil, err
		}
		out = append(out, WorkRevision{v.Version, a, v.Modified, v.Title, v.Body})
	}
	return out, rows.Err()
}
func (s *Store) Roster(ctx context.Context) (map[string]string, error) {
	rows, err := s.query(ctx, "SELECT id,display_name FROM users WHERE status='active'")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, name string
		if err = rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = name
	}
	return out, rows.Err()
}

type WorkPreference struct {
	Follow   *bool `json:"follow"`
	Seen     int   `json:"seen"`
	Archived int   `json:"archived"`
	Until    int64 `json:"until"`
}

func (s *Store) Preferences(ctx context.Context, user string) (map[string]WorkPreference, error) {
	rows, err := s.query(ctx, "SELECT item_id,payload FROM work_preferences WHERE user_id=?", user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]WorkPreference{}
	for rows.Next() {
		var id, raw string
		var p WorkPreference
		if err = rows.Scan(&id, &raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(raw), &p); err != nil {
			return nil, err
		}
		out[id] = p
	}
	return out, rows.Err()
}
func (s *Store) SavePreferences(ctx context.Context, user string, changes map[string]WorkPreference) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for id, p := range changes {
		if _, err = tx.ExecContext(ctx, s.q("INSERT INTO work_preferences(item_id,user_id,payload) VALUES(?,?,?) ON CONFLICT(item_id,user_id) DO UPDATE SET payload=excluded.payload"), id, user, mustJSON(p)); err != nil {
			return err
		}
	}
	return tx.Commit()
}
