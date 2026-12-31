package scheduler

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/robfig/cron/v3"
	"uniworker/internal/auth"
	"uniworker/internal/db"
	"uniworker/internal/runtime"
)

func Next(expr string, now time.Time) (int64, error) {
	rule, err := cron.ParseStandard(expr)
	if err != nil {
		return 0, err
	}
	n := rule.Next(now)
	if n.IsZero() || rule.Next(n).Sub(n) < time.Minute {
		return 0, errors.New("请指定有效且间隔至少一分钟的计划")
	}
	return n.Unix(), nil
}
func (s *Scheduler) tick() {
	ctx := context.Background()
	now := time.Now()
	plans, err := s.store.Plans(ctx, "", now.Unix())
	if err != nil {
		slog.Error("plans query failed", "err", err)
		return
	}
	for _, v := range plans {
		if v.AfterRun {
			t, err := s.store.GetTask(ctx, v.Task)
			if err != nil || t.CheckpointID == v.Checkpoint && (t.Status == "in_progress" || t.Status == "waiting_approval") {
				continue
			}
		}
		next := int64(0)
		if v.Schedule != "" {
			next, err = Next(v.Schedule, now)
			if err != nil {
				continue
			}
		}
		if _, err := Dispatch(ctx, s.engine, v, "tick-"+strconv.FormatInt(v.Due, 10), next); err != nil {
			slog.Warn("scheduled dispatch failed", "plan", v.ID)
		}
	}
}

func Dispatch(ctx context.Context, e *runtime.Engine, v db.Plan, key string, next int64) (id string, err error) {
	if err = e.Store.ClaimDelivery(ctx, v, key, next); err != nil {
		return "", err
	}
	return deliver(ctx, e, v, key)
}
func Retry(ctx context.Context, e *runtime.Engine, v db.Plan, previous string) (string, error) {
	key := "retry-" + uuid.NewString()
	if err := e.Store.RetryDelivery(ctx, v, previous, key); err != nil {
		return "", err
	}
	return deliver(ctx, e, v, key)
}
func deliver(ctx context.Context, e *runtime.Engine, v db.Plan, key string) (id string, err error) {
	d := db.Delivery{Plan: v.ID, Key: key, Outcome: "已派发", Retryable: true}
	async := false
	finish := func(d db.Delivery, err error) {
		if err != nil {
			d.Outcome = e.Redactor.RedactString(err.Error())
		} else {
			d.Retryable = false
		}
		if saveErr := e.Store.FinishDelivery(context.Background(), d); saveErr != nil {
			slog.Error("delivery result not saved", "plan", v.ID)
		}
	}
	defer func() {
		if !async {
			d.Task = id
			finish(d, err)
		}
	}()
	u, err := e.Store.GetUserByID(ctx, v.Owner)
	if err != nil || u.Status != "active" {
		return "", errors.New("创建者不可用")
	}
	p := auth.Principal{UserID: u.ID, Username: u.Username, DisplayName: u.DisplayName, Role: u.Role, Dept: u.Dept, Status: u.Status}
	g, gerr := e.Grants(ctx)
	if gerr != nil || p.Role != "admin" && !g.Allows("api:automation", p.UserID) {
		return "", errors.New("自动化授权已撤销")
	}
	var task *db.Task
	if v.Task != "" {
		d.Retryable = false
		task, err = e.Continue(ctx, v.Task, v.Checkpoint, v.Prompt, false, p)
	} else {
		var sel runtime.Selection
		if err = json.Unmarshal(v.Selection, &sel); err != nil {
			return "", err
		}
		if v.Output == "report" {
			async = true
			go func(d db.Delivery) {
				bg, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
				defer cancel()
				d.Outcome = "报告已生成"
				err := e.GenerateReport(bg, v, p, sel, &d)
				finish(d, err)
			}(d)
			return "", nil
		}
		emp, err2 := e.Store.GetEmployee(ctx, v.Employee)
		if err2 != nil {
			return "", err2
		}
		if _, err2 = e.Plan(ctx, emp, p, sel); err2 != nil {
			return "", err2
		}
		// From here a task may already exist if the response fails. Never replay this delivery.
		d.Retryable = false
		task, err = e.StartTaskAsync(runtime.WithSelection(ctx, sel), v.Employee, v.Title, v.Prompt, "自动化", p)
	}
	if err != nil {
		return "", err
	}
	return task.ID, nil
}
