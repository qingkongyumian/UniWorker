package db

import (
	"context"
	"strings"

	"uniworker/internal/auth"
)

// RunRecord is one execution record, joined with its task title for display.
type RunRecord struct {
	ID               string `json:"id"`
	TaskID           string `json:"taskId"`
	TaskTitle        string `json:"taskTitle"`
	EmployeeID       string `json:"employeeId"`
	Attempt          int    `json:"attempt"`
	Status           string `json:"status"`
	Model            string `json:"model"`
	PromptTokens     int64  `json:"promptTokens"`
	CompletionTokens int64  `json:"completionTokens"`
	StartedAt        string `json:"startedAt"`
	FinishedAt       string `json:"finishedAt"`
	ErrorMsg         string `json:"errorMsg,omitempty"`
}

// NodeHit is a trace node matched by a cross-task search.
type NodeHit struct {
	ID        string `json:"id"`
	RunID     string `json:"runId"`
	TaskID    string `json:"taskId"`
	TaskTitle string `json:"taskTitle"`
	Seq       int    `json:"seq"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	LatencyMs int64  `json:"latencyMs"`
	Detail    string `json:"detail"`
	CreatedAt string `json:"createdAt"`
}

// likePattern escapes LIKE wildcards so a search term is matched literally.
func likePattern(q string) string {
	r := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")
	return "%" + r.Replace(q) + "%"
}

// ListRuns returns execution records across tasks, newest first. The cursor is
// (beforeStarted, beforeID) so pagination stays stable while new runs arrive.
// trace_events.seq is per task, so ordering must use started_at, never seq.
func (s *Store) ListRuns(ctx context.Context, p auth.Principal, taskID, employeeID, beforeStarted, beforeID string, limit int) ([]RunRecord, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.query(ctx, `SELECT r.id,r.task_id,t.title,r.employee_id,r.attempt,r.status,r.model,r.prompt_tokens,r.completion_tokens,r.started_at,r.finished_at,r.error_msg
		FROM task_runs r JOIN tasks t ON t.id=r.task_id
		WHERE (t.requester_id=? OR ?='admin')
		  AND (?='' OR r.task_id=?)
		  AND (?='' OR r.employee_id=?)
		  AND (?='' OR r.started_at<? OR (r.started_at=? AND r.id<?))
		ORDER BY r.started_at DESC, r.id DESC LIMIT ?`,
		p.UserID, p.Role, taskID, taskID, employeeID, employeeID, beforeStarted, beforeStarted, beforeStarted, beforeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RunRecord{}
	for rows.Next() {
		var r RunRecord
		if err := rows.Scan(&r.ID, &r.TaskID, &r.TaskTitle, &r.EmployeeID, &r.Attempt, &r.Status, &r.Model, &r.PromptTokens, &r.CompletionTokens, &r.StartedAt, &r.FinishedAt, &r.ErrorMsg); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetRun returns one execution record the principal is allowed to see.
func (s *Store) GetRun(ctx context.Context, p auth.Principal, id string) (*RunRecord, error) {
	var r RunRecord
	err := s.queryRow(ctx, `SELECT r.id,r.task_id,t.title,r.employee_id,r.attempt,r.status,r.model,r.prompt_tokens,r.completion_tokens,r.started_at,r.finished_at,r.error_msg
		FROM task_runs r JOIN tasks t ON t.id=r.task_id
		WHERE r.id=? AND (t.requester_id=? OR ?='admin')`, id, p.UserID, p.Role).
		Scan(&r.ID, &r.TaskID, &r.TaskTitle, &r.EmployeeID, &r.Attempt, &r.Status, &r.Model, &r.PromptTokens, &r.CompletionTokens, &r.StartedAt, &r.FinishedAt, &r.ErrorMsg)
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// ListRunSteps returns the trace nodes of one run, oldest first.
func (s *Store) ListRunSteps(ctx context.Context, runID string) ([]TraceEvent, error) {
	rows, err := s.query(ctx, `SELECT id,run_id,task_id,seq,step_name,kind,latency_ms,tokens,detail,io_json,created_at FROM trace_events WHERE run_id=? ORDER BY created_at ASC, seq ASC`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TraceEvent, 0)
	for rows.Next() {
		var e TraceEvent
		if err := rows.Scan(&e.ID, &e.RunID, &e.TaskID, &e.Seq, &e.Name, &e.Kind, &e.LatencyMs, &e.Tokens, &e.Detail, &e.IO, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// SearchNodes matches trace nodes across tasks by step name, detail or IO payload.
func (s *Store) SearchNodes(ctx context.Context, p auth.Principal, q, kind, taskID string, limit int) ([]NodeHit, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	pattern := likePattern(q)
	rows, err := s.query(ctx, `SELECT e.id,e.run_id,e.task_id,t.title,e.seq,e.step_name,e.kind,e.latency_ms,e.detail,e.created_at
		FROM trace_events e JOIN tasks t ON t.id=e.task_id
		WHERE (t.requester_id=? OR ?='admin')
		  AND (?='' OR e.kind=?)
		  AND (?='' OR e.task_id=?)
		  AND (LOWER(e.step_name) LIKE LOWER(?) ESCAPE '!' OR LOWER(e.detail) LIKE LOWER(?) ESCAPE '!' OR LOWER(e.io_json) LIKE LOWER(?) ESCAPE '!')
		ORDER BY e.created_at DESC, e.id DESC LIMIT ?`,
		p.UserID, p.Role, kind, kind, taskID, taskID, pattern, pattern, pattern, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []NodeHit{}
	for rows.Next() {
		var h NodeHit
		if err := rows.Scan(&h.ID, &h.RunID, &h.TaskID, &h.TaskTitle, &h.Seq, &h.Name, &h.Kind, &h.LatencyMs, &h.Detail, &h.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
