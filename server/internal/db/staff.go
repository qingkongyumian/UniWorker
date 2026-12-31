package db

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"gopkg.in/yaml.v3"
)

func (s *Store) ArchivedStaff(ctx context.Context) (map[string]string, error) {
	rows, err := s.query(ctx, "SELECT e.id,e.name FROM employees e JOIN employee_archives a ON a.id=e.id")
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
func (s *Store) StaffActive(ctx context.Context, id string) bool {
	var count int
	return s.queryRow(ctx, "SELECT COUNT(*) FROM employee_archives WHERE id=?", id).Scan(&count) == nil && count == 0
}
func (s *Store) ArchiveStaff(ctx context.Context, id string, archive bool) error {
	if !archive {
		_, err := s.exec(ctx, "DELETE FROM employee_archives WHERE id=?", id)
		return err
	}
	res, err := s.exec(ctx, "INSERT INTO employee_archives(id) SELECT id FROM employees WHERE id=? AND NOT EXISTS(SELECT 1 FROM tasks WHERE employee_id=? AND status IN ('in_progress','waiting_approval','waiting_input'))", id, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return errors.New("员工不存在或仍有执行、待审批、待回复的任务")
	}
	return nil
}
func (s *Store) EditStaff(ctx context.Context, e *Employee, actor string) error {
	var spec map[string]any
	if err := yaml.Unmarshal([]byte(e.YAMLSpec), &spec); err != nil {
		return err
	}
	if spec == nil {
		spec = map[string]any{}
	}
	child := func(parent map[string]any, key string) map[string]any {
		v, _ := parent[key].(map[string]any)
		if v == nil {
			v = map[string]any{}
			parent[key] = v
		}
		return v
	}
	child(spec, "metadata")["name"] = e.Name
	body := child(spec, "spec")
	body["duty"] = e.Duty
	child(body, "budget")["monthlyTokenLimit"] = e.BudgetTokens
	raw, err := yaml.Marshal(spec)
	if err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rev := "rev-" + uuid.NewString()
	ver := bumpMinor(e.ActiveRevisionVer)
	stamp := nowStr()
	res, err := tx.ExecContext(ctx, s.q("UPDATE employees SET name=?,duty=?,monthly_token_limit=?,active_revision_id=?,active_revision_ver=?,yaml_spec=?,updated_at=? WHERE id=? AND active_revision_id=? AND NOT EXISTS(SELECT 1 FROM employee_archives WHERE id=?) AND NOT EXISTS(SELECT 1 FROM tasks WHERE employee_id=? AND status IN ('in_progress','waiting_approval','waiting_input'))"), e.Name, e.Duty, e.BudgetTokens, rev, ver, string(raw), stamp, e.ID, e.ActiveRevisionID, e.ID, e.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return errors.New("员工有未结束的任务、已归档或版本发生变化")
	}
	_, err = tx.ExecContext(ctx, s.q("INSERT INTO employee_revisions(id,employee_id,ver,yaml_spec,author,note,created_at) VALUES(?,?,?,?,?,?,?)"), rev, e.ID, ver, string(raw), actor, "更新岗位与预算", stamp)
	if err != nil {
		return err
	}
	return tx.Commit()
}
