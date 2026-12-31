package db

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"uniworker/internal/rbac"
)

// Role bundles menu permissions with a data scope. Roles can be copied and archived; the built-in
// ones are seeded from rbac.Builtins.
type Role struct {
	ID         string            `json:"id"`
	Code       string            `json:"code"`
	Name       string            `json:"name"`
	Desc       string            `json:"desc"`
	Builtin    bool              `json:"builtin"`
	DataScope  string            `json:"dataScope"`
	Menus      map[string]string `json:"menus"`
	Projects   []string          `json:"projects"`
	ArchivedAt string            `json:"archivedAt"`
	CreatedAt  string            `json:"createdAt"`
	UpdatedAt  string            `json:"updatedAt"`
}

// Scope is the effective data scope of a principal: the widest scope among the roles they hold.
type Scope struct {
	All      bool
	Dept     string
	Own      bool
	Projects []string
}

const roleCols = `id,code,name,description,builtin,data_scope,menus_json,projects_json,archived_at,created_at,updated_at`

func scanRole(row interface{ Scan(...any) error }) (*Role, error) {
	var r Role
	var builtin int
	var menus, projects string
	if err := row.Scan(&r.ID, &r.Code, &r.Name, &r.Desc, &builtin, &r.DataScope, &menus, &projects, &r.ArchivedAt, &r.CreatedAt, &r.UpdatedAt); err != nil {
		return nil, err
	}
	r.Builtin = builtin != 0
	r.Menus = map[string]string{}
	_ = json.Unmarshal([]byte(menus), &r.Menus)
	r.Projects = []string{}
	_ = json.Unmarshal([]byte(projects), &r.Projects)
	return &r, nil
}

// Roles lists every role, built-ins first.
func (s *Store) Roles(ctx context.Context) ([]Role, error) {
	rows, err := s.query(ctx, `SELECT `+roleCols+` FROM roles ORDER BY builtin DESC, code ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Role{}
	for rows.Next() {
		r, err := scanRole(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

// RoleByID returns one role.
func (s *Store) RoleByID(ctx context.Context, id string) (*Role, error) {
	return scanRole(s.queryRow(ctx, `SELECT `+roleCols+` FROM roles WHERE id=?`, id))
}

// SaveRole creates or updates a role. Built-in roles cannot be edited in place.
func (s *Store) SaveRole(ctx context.Context, r Role) error {
	if r.ID == "" || r.Code == "" || strings.TrimSpace(r.Name) == "" {
		return errors.New("角色需要标识、编号和名称")
	}
	if cur, err := s.RoleByID(ctx, r.ID); err == nil && cur.Builtin {
		return errors.New("内置角色不可修改，请复制为新角色")
	}
	menus, err := json.Marshal(r.Menus)
	if err != nil {
		return err
	}
	projects, err := json.Marshal(r.Projects)
	if err != nil {
		return err
	}
	now := nowStr()
	if r.CreatedAt == "" {
		r.CreatedAt = now
	}
	_, err = s.exec(ctx, `INSERT INTO roles(id,code,name,description,builtin,data_scope,menus_json,projects_json,archived_at,created_at,updated_at)
		VALUES(?,?,?,?,0,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET code=excluded.code,name=excluded.name,description=excluded.description,
		data_scope=excluded.data_scope,menus_json=excluded.menus_json,projects_json=excluded.projects_json,
		archived_at=excluded.archived_at,updated_at=excluded.updated_at`,
		r.ID, r.Code, r.Name, r.Desc, r.DataScope, string(menus), string(projects), r.ArchivedAt, r.CreatedAt, now)
	return err
}

// SetRoleArchived archives or restores a role. Archiving keeps the grants so a restore is lossless.
func (s *Store) SetRoleArchived(ctx context.Context, id string, archived bool) error {
	at := ""
	if archived {
		at = nowStr()
	}
	res, err := s.exec(ctx, `UPDATE roles SET archived_at=?, updated_at=? WHERE id=?`, at, nowStr(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("角色不存在")
	}
	return nil
}

// UserRoles lists the roles granted to a user, archived ones excluded.
func (s *Store) UserRoles(ctx context.Context, userID string) ([]Role, error) {
	rows, err := s.query(ctx, `SELECT `+strings.ReplaceAll(roleCols, "id,", "r.id,")+` FROM roles r JOIN user_roles ur ON ur.role_id=r.id WHERE ur.user_id=? AND r.archived_at=''`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Role{}
	for rows.Next() {
		r, err := scanRole(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

// SetUserRoles replaces a user's role grants.
func (s *Store) SetUserRoles(ctx context.Context, userID string, roleIDs []string, grantedBy string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, s.q(`DELETE FROM user_roles WHERE user_id=?`), userID); err != nil {
		return err
	}
	now := nowStr()
	for _, id := range roleIDs {
		if _, err = tx.ExecContext(ctx, s.q(`INSERT INTO user_roles(user_id,role_id,granted_at,granted_by) VALUES(?,?,?,?)`), userID, id, now, grantedBy); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// BackfillRBAC seeds the built-in roles, maps every existing user onto one of them and fills
// tasks.project_id from the work items that own those tasks. It is idempotent.
func (s *Store) BackfillRBAC(ctx context.Context) error {
	now := nowStr()
	for _, p := range rbac.Builtins {
		menus, err := json.Marshal(rbac.MenuSet(p))
		if err != nil {
			return err
		}
		if _, err := s.exec(ctx, `INSERT INTO roles(id,code,name,description,builtin,data_scope,menus_json,projects_json,archived_at,created_at,updated_at)
			VALUES(?,?,?,?,1,?,?,'[]','',?,?) ON CONFLICT(code) DO NOTHING`,
			p.Code, p.Code, p.Name, p.Desc, string(p.Scope), string(menus), now, now); err != nil {
			return err
		}
	}

	rows, err := s.query(ctx, `SELECT id, role FROM users`)
	if err != nil {
		return err
	}
	type grant struct{ user, role string }
	grants := []grant{}
	for rows.Next() {
		var g grant
		if err := rows.Scan(&g.user, &g.role); err != nil {
			rows.Close()
			return err
		}
		grants = append(grants, g)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, g := range grants {
		if _, err := s.exec(ctx, `INSERT INTO user_roles(user_id,role_id,granted_at,granted_by) VALUES(?,?,?,'') ON CONFLICT DO NOTHING`,
			g.user, rbac.PresetFor(g.role), now); err != nil {
			return err
		}
	}

	// 「指定项目」范围需要任务所属项目；回填自 work_items.payload.tasks[]
	items, err := s.query(ctx, `SELECT id, payload FROM work_items WHERE kind='project'`)
	if err != nil {
		return err
	}
	type projTasks struct {
		project string
		tasks   []string
	}
	list := []projTasks{}
	for items.Next() {
		var id, raw string
		if err := items.Scan(&id, &raw); err != nil {
			items.Close()
			return err
		}
		var payload struct {
			Tasks []string `json:"tasks"`
		}
		if json.Unmarshal([]byte(raw), &payload) != nil || len(payload.Tasks) == 0 {
			continue
		}
		list = append(list, projTasks{project: id, tasks: payload.Tasks})
	}
	items.Close()
	if err := items.Err(); err != nil {
		return err
	}
	for _, pt := range list {
		for _, taskID := range pt.tasks {
			if _, err := s.exec(ctx, `UPDATE tasks SET project_id=? WHERE id=? AND project_id=''`, pt.project, taskID); err != nil {
				return err
			}
		}
	}
	return nil
}

// TaskIDsInProjects returns the ids of the tasks that belong to any of the given projects.
func (s *Store) TaskIDsInProjects(ctx context.Context, projects []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(projects) == 0 {
		return out, nil
	}
	args := make([]any, 0, len(projects))
	for _, p := range projects {
		args = append(args, p)
	}
	q := `SELECT id FROM tasks WHERE project_id IN (` + strings.TrimSuffix(strings.Repeat("?,", len(projects)), ",") + `)`
	rows, err := s.query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// UsersInDept returns the ids of the users in one department.
func (s *Store) UsersInDept(ctx context.Context, dept string) (map[string]bool, error) {
	out := map[string]bool{}
	if strings.TrimSpace(dept) == "" {
		return out, nil
	}
	rows, err := s.query(ctx, `SELECT id FROM users WHERE dept=?`, dept)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}
