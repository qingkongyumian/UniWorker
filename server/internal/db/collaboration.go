package db

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
)

type Message struct {
	Seq     int    `json:"seq"`
	Run     string `json:"run"`
	Speaker string `json:"speaker"`
	Body    string `json:"body"`
	At      string `json:"at"`
}

func (s *Store) Messages(ctx context.Context, id string, before int) ([]Message, error) {
	rows, err := s.query(ctx, "SELECT seq,run_id,speaker,body,created_at FROM task_messages WHERE task_id=? AND (seq<? OR ?=0) ORDER BY seq DESC LIMIT 20", id, before, before)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Message{}
	for rows.Next() {
		var m Message
		if err = rows.Scan(&m.Seq, &m.Run, &m.Speaker, &m.Body, &m.At); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

const insertMessage = "INSERT INTO task_messages(task_id,seq,run_id,speaker,body,created_at) SELECT ?,COALESCE(MAX(seq),0)+1,?,?,?,? FROM task_messages WHERE task_id=?"

func (s *Store) Say(ctx context.Context, id, run, speaker, body string) error {
	_, err := s.exec(ctx, insertMessage, id, run, speaker, body, shortNow(), id)
	return err
}

func (s *Store) Selection(ctx context.Context, id string) (string, error) {
	var raw string
	err := s.queryRow(ctx, "SELECT selection FROM task_resources WHERE task_id=?", id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if IdentityRefsEnabled() {
		raw = s.selectionFromUIDs(ctx, raw)
	}
	return raw, nil
}

// SaveTaskSelection replaces the stored execution selection (agent, model, host, skills, tools).
func (s *Store) SaveTaskSelection(ctx context.Context, taskID, selection string) error {
	stored := selection
	if IdentityRefsEnabled() {
		stored = s.selectionToUIDs(ctx, selection)
	}
	_, err := s.exec(ctx, "INSERT INTO task_resources(task_id,selection) VALUES(?,?) ON CONFLICT(task_id) DO UPDATE SET selection=excluded.selection", taskID, stored)
	return err
}

// ReassignTask moves a task to another employee. A running task keeps its current owner.
func (s *Store) ReassignTask(ctx context.Context, taskID, employeeID string) error {
	res, err := s.exec(ctx, "UPDATE tasks SET employee_id=?, updated_at=? WHERE id=? AND status NOT IN ('in_progress','waiting_approval','waiting_input')", employeeID, shortNow(), taskID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("任务不存在或正在执行，无法改派")
	}
	return nil
}

// Claim a specific generation. A stale browser cannot replay a previous failure.
func (s *Store) BeginTurn(ctx context.Context, t *Task, run, model, checkpoint, body, selection string, initial bool) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if !initial {
		var res sql.Result
		res, err = tx.ExecContext(ctx, s.q("UPDATE tasks SET status='in_progress',checkpoint_id=?,updated_at=?,runner_id=? WHERE id=? AND status=? AND checkpoint_id=?"), checkpoint, shortNow(), t.RunnerID, t.ID, t.Status, t.CheckpointID)
		if err == nil {
			if n, _ := res.RowsAffected(); n != 1 {
				return errors.New("任务已变化，请刷新")
			}
		}
	}
	if err != nil {
		return err
	}
	stored := selection
	if IdentityRefsEnabled() {
		stored = s.selectionToUIDs(ctx, selection)
	}
	_, err = tx.ExecContext(ctx, s.q("INSERT INTO task_resources(task_id,selection) VALUES(?,?) ON CONFLICT(task_id) DO UPDATE SET selection=excluded.selection"), t.ID, stored)
	if err != nil {
		return err
	}
	if !initial {
		var count int
		if err = tx.QueryRowContext(ctx, s.q("SELECT COUNT(*) FROM task_messages WHERE task_id=?"), t.ID).Scan(&count); err != nil {
			return err
		}
		if count == 0 {
			if _, err = tx.ExecContext(ctx, s.q(insertMessage), t.ID, "legacy", "user", t.Prompt, t.CreatedAt, t.ID); err != nil {
				return err
			}
			if t.Artifact != nil {
				if md, ok := t.Artifact.Payload["markdown"].(string); ok {
					if _, err = tx.ExecContext(ctx, s.q(insertMessage), t.ID, "legacy", "assistant", md, t.UpdatedAt, t.ID); err != nil {
						return err
					}
				}
			}
		}
	}
	_, err = tx.ExecContext(ctx, s.q("INSERT INTO task_runs(id,task_id,employee_id,revision_ver,checkpoint_id,attempt,status,model,started_at) SELECT ?,?,?,?,?,COALESCE(MAX(attempt),0)+1,'running',?,? FROM task_runs WHERE task_id=?"), run, t.ID, t.EmployeeID, t.RevisionVer, checkpoint, model, nowStr(), t.ID)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, s.q(insertMessage), t.ID, run, "user", body, shortNow(), t.ID)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) SaveMember(ctx context.Context, id, name, display, role, dept, status, hash string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if hash != "" {
		_, err = tx.ExecContext(ctx, s.q("INSERT INTO users(id,username,display_name,role,dept,status,password_hash,created_at) VALUES(?,?,?,?,?,?,?,?)"), id, name, display, role, dept, status, hash, shortNow())
	} else {
		var res sql.Result
		res, err = tx.ExecContext(ctx, s.q("UPDATE users SET role=?,status=?,dept=?,token_invalid_before=? WHERE id=?"), role, status, dept, time.Now().UnixMilli(), id)
		if err == nil {
			if n, _ := res.RowsAffected(); n != 1 {
				return errors.New("用户不存在")
			}
		}
	}
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, s.q("INSERT INTO factory_members(role,dept,user_id,factory_id,created_at) VALUES(?,?,?,'hz-01',?) ON CONFLICT(factory_id,user_id) DO UPDATE SET role=excluded.role,dept=excluded.dept"), role, dept, id, shortNow())
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) SelectionGrants(ctx context.Context) (string, error) {
	var raw string
	err := s.queryRow(ctx, "SELECT v FROM app_settings WHERE k='resource_grants'").Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return raw, err
}

// Profiles are immutable. A new version gets a new name and requires a fresh grant.
func (s *Store) AddProfile(ctx context.Context, kind, name, body string) error {
	_, err := s.exec(ctx, "INSERT INTO resource_profiles(kind,name,body,created_at) VALUES(?,?,?,?)", kind, name, body, nowStr())
	return err
}

func (s *Store) Profiles(ctx context.Context, kind string) ([]string, error) {
	rows, err := s.query(ctx, "SELECT name FROM resource_profiles WHERE kind=? AND archived_at='' ORDER BY name", kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := []string{}
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}

// ArchivedProfiles lists profiles that were archived; they can no longer be granted until restored.
func (s *Store) ArchivedProfiles(ctx context.Context, kind string) ([]string, error) {
	rows, err := s.query(ctx, "SELECT name FROM resource_profiles WHERE kind=? AND archived_at<>'' ORDER BY name", kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := []string{}
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}

func (s *Store) SetProfileArchived(ctx context.Context, kind, name string, archived bool) error {
	at, cond := "", "archived_at<>''"
	if archived {
		at, cond = nowStr(), "archived_at=''"
	}
	res, err := s.exec(ctx, "UPDATE resource_profiles SET archived_at=? WHERE kind=? AND name=? AND "+cond, at, kind, name)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return nil
	}
	var exists int
	if err := s.queryRow(ctx, "SELECT COUNT(*) FROM resource_profiles WHERE kind=? AND name=?", kind, name).Scan(&exists); err != nil || exists == 0 {
		return errors.New("资源不存在")
	}
	return nil // already in the requested state
}

func (s *Store) Profile(ctx context.Context, kind, name string) (string, error) {
	var body string
	err := s.queryRow(ctx, "SELECT body FROM resource_profiles WHERE name=? AND kind=?", name, kind).Scan(&body)
	return body, err
}

func (s *Store) BindSender(ctx context.Context, binding, external, uid string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var provider string
	if err = tx.QueryRowContext(ctx, s.q("SELECT channel FROM im_bindings WHERE id=?"), binding).Scan(&provider); err != nil {
		return err
	}
	var status string
	if err = tx.QueryRowContext(ctx, s.q("SELECT status FROM users WHERE id=?"), uid).Scan(&status); err != nil || status != "active" {
		return errors.New("用户未启用")
	}
	_, err = tx.ExecContext(ctx, s.q("INSERT INTO im_user_identities(id,user_id,channel,external_account_scope,external_user_id,created_at) VALUES(?,?,?,?,?,?)"), uuid.NewString(), uid, provider, binding, external, nowStr())
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, s.q("UPDATE im_bindings SET status=CASE WHEN route_mode='native' THEN status ELSE 'relay' END,enabled=1 WHERE id=? AND route_mode<>'off'"), binding)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) Sender(ctx context.Context, binding, provider, external string) (*UserRecord, string, error) {
	var uid, emp string
	err := s.queryRow(ctx, "SELECT i.user_id,b.default_employee_id FROM im_user_identities i JOIN im_bindings b ON b.id=i.external_account_scope AND i.channel=b.channel WHERE b.id=? AND b.enabled=1 AND b.archived_at='' AND i.archived_at='' AND i.channel=? AND i.external_user_id=?", binding, provider, external).Scan(&uid, &emp)
	if err != nil {
		return nil, "", err
	}
	u, err := s.GetUserByID(ctx, uid)
	if err != nil || u.Status != "active" {
		return nil, "", errors.New("用户不可用")
	}
	return u, emp, nil
}

func (s *Store) LinkIMTask(ctx context.Context, task, binding, msg string) error {
	_, err := s.exec(ctx, "UPDATE im_inbox_events SET task_id=?,status='linked' WHERE binding_id=? AND external_msg_id=?", task, binding, msg)
	return err
}

func (s *Store) HasChannelApproval(ctx context.Context, binding, id string, n *int) error {
	return s.queryRow(ctx, "SELECT COUNT(*) FROM approvals a JOIN im_inbox_events i ON a.task_id=i.task_id WHERE a.id=? AND i.binding_id=?", id, binding).Scan(n)
}

func (s *Store) Runs(ctx context.Context, id string) ([]TaskRun, error) {
	rows, err := s.query(ctx, "SELECT id,attempt,model,status,started_at,finished_at,prompt_tokens,completion_tokens FROM task_runs WHERE task_id=? ORDER BY attempt DESC,started_at DESC LIMIT 100", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TaskRun{}
	for rows.Next() {
		var r TaskRun
		if err = rows.Scan(&r.ID, &r.Attempt, &r.Model, &r.Status, &r.StartedAt, &r.FinishedAt, &r.PromptTokens, &r.CompletionTokens); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) NextAttempt(ctx context.Context, id string) (int, error) {
	var n int
	err := s.queryRow(ctx, "SELECT COALESCE(MAX(attempt),0)+1 FROM task_runs WHERE task_id=?", id).Scan(&n)
	return n, err
}

func (s *Store) MarkSeen(ctx context.Context, id, uid string, seq int) error {
	if seq < 1 {
		return errors.New("消息序号无效")
	}
	_, err := s.exec(ctx, `INSERT INTO inbox_reads(task_id,user_id,seq) SELECT task_id,?,seq FROM task_messages WHERE task_id=? AND seq=? ON CONFLICT(task_id,user_id) DO UPDATE SET seq=excluded.seq WHERE inbox_reads.seq<excluded.seq`, uid, id, seq)
	return err
}

func (s *Store) TaskOwner(ctx context.Context, id string) (string, error) {
	var uid string
	err := s.queryRow(ctx, "SELECT requester_id FROM tasks WHERE id=?", id).Scan(&uid)
	return uid, err
}

func (s *Store) RecordRunContext(ctx context.Context, task, run, selection, goal string) error {
	stored := selection
	if IdentityRefsEnabled() {
		stored = s.selectionToUIDs(ctx, selection)
	}
	_, err := s.exec(ctx, "INSERT INTO run_contexts(run_id,task_id,selection,goal) VALUES(?,?,?,?)", run, task, stored, goal)
	return err
}
func (s *Store) RunContext(ctx context.Context, task, run string) (selection, goal, output string, err error) {
	err = s.queryRow(ctx, `SELECT c.selection,c.goal,COALESCE((SELECT body FROM task_messages WHERE task_id=c.task_id AND run_id=c.run_id AND speaker='assistant' ORDER BY seq DESC LIMIT 1),'') FROM run_contexts c WHERE c.task_id=? AND c.run_id=?`, task, run).Scan(&selection, &goal, &output)
	if err == nil && IdentityRefsEnabled() {
		selection = s.selectionFromUIDs(ctx, selection)
	}
	return
}
