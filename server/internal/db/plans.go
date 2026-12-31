package db

import (
	"context"
	"encoding/json"
	"errors"
	"uniworker/internal/auth"
)

type Plan struct {
	Output     string          `json:"output"`
	AfterRun   bool            `json:"afterRun"`
	ID         string          `json:"id"`
	Owner      string          `json:"owner"`
	Title      string          `json:"title"`
	Employee   string          `json:"employee"`
	Prompt     string          `json:"prompt"`
	Schedule   string          `json:"schedule"`
	Due        int64           `json:"due"`
	Enabled    bool            `json:"enabled"`
	Hook       bool            `json:"hook"`
	Filter     string          `json:"filter"`
	Task       string          `json:"task"`
	Checkpoint string          `json:"checkpoint"`
	Selection  json.RawMessage `json:"selection"`
}
type Delivery struct {
	Key       string `json:"key"`
	Retryable bool   `json:"retryable"`
	Result    string `json:"result"`
	Model     string `json:"model"`
	Input     int64  `json:"input"`
	Output    int64  `json:"output"`
	Plan      string `json:"plan"`
	At        string `json:"at"`
	Task      string `json:"task"`
	Outcome   string `json:"outcome"`
}

func (s *Store) Plans(ctx context.Context, owner string, due int64) ([]Plan, error) {
	rows, err := s.query(ctx, "SELECT definition,enabled,due FROM plans WHERE archived_at='' AND (owner_id=? OR (?<>0 AND enabled=1 AND due>0 AND due<=?)) ORDER BY due", owner, due, due)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Plan{}
	for rows.Next() {
		var raw string
		var enabled int
		var n int64
		var v Plan
		if err = rows.Scan(&raw, &enabled, &n); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(raw), &v); err != nil {
			return nil, err
		}
		v.Enabled = enabled == 1
		v.Due = n
		out = append(out, v)
	}
	return out, rows.Err()
}
func (s *Store) Deliveries(ctx context.Context, owner string) ([]Delivery, error) {
	rows, err := s.query(ctx, "SELECT r.plan_id,r.started,r.task_id,r.outcome,r.event_key,COALESCE(x.retryable,0),COALESCE(x.output,''),COALESCE(x.model,''),COALESCE(x.input_tokens,0),COALESCE(x.output_tokens,0) FROM plan_runs r JOIN plans p ON p.id=r.plan_id LEFT JOIN plan_results x ON x.plan_id=r.plan_id AND x.event_key=r.event_key WHERE p.owner_id=? ORDER BY started DESC LIMIT 100", owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Delivery{}
	for rows.Next() {
		var v Delivery
		if err = rows.Scan(&v.Plan, &v.At, &v.Task, &v.Outcome, &v.Key, &v.Retryable, &v.Result, &v.Model, &v.Input, &v.Output); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (s *Store) CreatePlan(ctx context.Context, v Plan, hash string) error {
	_, err := s.exec(ctx, "INSERT INTO plans(id,owner_id,definition,enabled,due,hook_hash) VALUES(?,?,?,1,?,?)", v.ID, v.Owner, mustJSON(v), v.Due, hash)
	return err
}
func (s *Store) ModifyPlan(ctx context.Context, id, owner string, enabled bool) error {
	res, err := s.exec(ctx, "UPDATE plans SET enabled=? WHERE id=? AND owner_id=?", boolToInt(enabled), id, owner)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("计划不存在")
	}
	return nil
}

// SetPlanArchived archives or restores a plan. Archived plans stop firing but keep their history.
func (s *Store) SetPlanArchived(ctx context.Context, id, owner string, archived bool) error {
	at, cond := "", "archived_at<>''"
	if archived {
		at, cond = nowStr(), "archived_at=''"
	}
	res, err := s.exec(ctx, "UPDATE plans SET archived_at=? WHERE id=? AND owner_id=? AND "+cond, at, id, owner)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return nil
	}
	var exists int
	if err := s.queryRow(ctx, "SELECT COUNT(*) FROM plans WHERE id=? AND owner_id=?", id, owner).Scan(&exists); err != nil || exists == 0 {
		return errors.New("计划不存在")
	}
	return nil // already in the requested state
}

// ArchivedPlans lists the owner's archived plans so they can be restored.
func (s *Store) ArchivedPlans(ctx context.Context, owner string) ([]Plan, error) {
	rows, err := s.query(ctx, "SELECT definition,enabled,due FROM plans WHERE archived_at<>'' AND owner_id=? ORDER BY due", owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Plan{}
	for rows.Next() {
		var raw string
		var enabled int
		var n int64
		var v Plan
		if err = rows.Scan(&raw, &enabled, &n); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(raw), &v); err != nil {
			return nil, err
		}
		v.Enabled = enabled == 1
		v.Due = n
		out = append(out, v)
	}
	return out, rows.Err()
}
func (s *Store) FindHook(ctx context.Context, id, hash string) (Plan, error) {
	var raw string
	var v Plan
	if hash == "" || s.queryRow(ctx, "SELECT definition FROM plans WHERE id=? AND enabled=1 AND archived_at='' AND hook_hash=?", id, hash).Scan(&raw) != nil {
		return v, errors.New("无效触发凭证")
	}
	err := json.Unmarshal([]byte(raw), &v)
	return v, err
}
func (s *Store) ClaimDelivery(ctx context.Context, v Plan, key string, next int64) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if next >= 0 {
		res, err := tx.ExecContext(ctx, s.q("UPDATE plans SET due=?,enabled=? WHERE id=? AND enabled=1 AND due=?"), next, boolToInt(next != 0), v.ID, v.Due)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return errors.New("本次触发已失效")
		}
	} else {
		var n int
		if err = tx.QueryRowContext(ctx, s.q("SELECT enabled FROM plans WHERE id=?"), v.ID).Scan(&n); err != nil || n != 1 {
			return errors.New("计划已暂停")
		}
	}
	_, err = tx.ExecContext(ctx, s.q("INSERT INTO plan_runs(plan_id,event_key,started,outcome) VALUES(?,?,?,?)"), v.ID, key, nowStr(), "派发中")
	if err != nil {
		return errors.New("投递编号重复或写入失败")
	}
	return tx.Commit()
}
func (s *Store) RetryDelivery(ctx context.Context, v Plan, previous, key string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	once := !v.Hook && v.Schedule == ""
	res, err := tx.ExecContext(ctx, s.q("UPDATE plan_results SET retryable=0 WHERE plan_id=? AND event_key=? AND retryable=1 AND EXISTS(SELECT 1 FROM plans WHERE id=? AND owner_id=? AND (enabled=1 OR (due=0 AND ?=1)))"), v.ID, previous, v.ID, v.Owner, boolToInt(once))
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return errors.New("投递已处理、不可重试或计划已暂停")
	}
	if _, err = tx.ExecContext(ctx, s.q("INSERT INTO plan_runs(plan_id,event_key,started,outcome) VALUES(?,?,?,?)"), v.ID, key, nowStr(), "派发中"); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) FinishDelivery(ctx context.Context, d Delivery) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, s.q("UPDATE plan_runs SET task_id=?,outcome=? WHERE plan_id=? AND event_key=?"), d.Task, d.Outcome, d.Plan, d.Key); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, s.q("INSERT INTO plan_results(plan_id,event_key,retryable,output,model,input_tokens,output_tokens) VALUES(?,?,?,?,?,?,?)"), d.Plan, d.Key, boolToInt(d.Retryable), d.Result, d.Model, d.Input, d.Output); err != nil {
		return err
	}
	return tx.Commit()
}

type MetricRow struct {
	Task     string `json:"task"`
	Employee string `json:"employee"`
	Status   string `json:"status"`
	Model    string `json:"model"`
	Started  string `json:"started"`
	In       int64  `json:"input"`
	Out      int64  `json:"output"`
}

func (s *Store) Metrics(ctx context.Context, p auth.Principal, after string) ([]MetricRow, error) {
	rows, err := s.query(ctx, "SELECT r.task_id,r.employee_id,r.status,r.model,r.started_at,r.prompt_tokens,r.completion_tokens FROM task_runs r JOIN tasks t ON t.id=r.task_id WHERE (t.requester_id=? OR ?='admin') AND r.started_at>=? ORDER BY r.started_at DESC LIMIT 5000", p.UserID, p.Role, after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MetricRow{}
	for rows.Next() {
		var v MetricRow
		if err = rows.Scan(&v.Task, &v.Employee, &v.Status, &v.Model, &v.Started, &v.In, &v.Out); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (s *Store) SearchMessages(ctx context.Context, p auth.Principal, q string) ([]map[string]string, error) {
	rows, err := s.query(ctx, "SELECT m.task_id,t.title,m.body FROM task_messages m JOIN tasks t ON t.id=m.task_id WHERE (t.requester_id=? OR ?='admin') AND LOWER(m.body) LIKE LOWER(?) ESCAPE '!' ORDER BY m.created_at DESC,m.seq DESC LIMIT 40", p.UserID, p.Role, "%"+q+"%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]string{}
	for rows.Next() {
		var id, title, body string
		if err = rows.Scan(&id, &title, &body); err != nil {
			return nil, err
		}
		r := []rune(body)
		out = append(out, map[string]string{"id": id, "title": title, "body": string(r[:min(200, len(r))])})
	}
	return out, rows.Err()
}
