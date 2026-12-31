package handler

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"uniworker/internal/db"
	"uniworker/internal/runtime"
	"uniworker/internal/scheduler"
)

func (s *Server) planAPI(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p := s.currentPrincipal(r)
	archivedOnly := r.URL.Query().Get("archived") == "1"
	plans, err := s.Store.Plans(ctx, p.UserID, 0)
	if archivedOnly {
		plans, err = s.Store.ArchivedPlans(ctx, p.UserID)
	}
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if r.Method == "GET" {
		history, err := s.Store.Deliveries(ctx, p.UserID)
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]any{"plans": plans, "history": history})
		return
	}
	var b struct {
		Key    string
		Action string
		Plan   db.Plan
	}
	if json.NewDecoder(r.Body).Decode(&b) != nil {
		writeErr(w, 400, "计划格式错误")
		return
	}
	v := b.Plan
	out := map[string]string{}
	switch b.Action {
	case "create":
		if strings.TrimSpace(v.Title) == "" || strings.TrimSpace(v.Prompt) == "" || len([]rune(v.Prompt)) > 8000 {
			writeErr(w, 400, "请填写标题与 8000 字以内的提示")
			return
		}
		if !slices.Contains([]string{"", "task", "report"}, v.Output) || v.Output == "report" && v.Task != "" {
			writeErr(w, 400, "输出方式无效")
			return
		}
		v.ID = uuid.NewString()
		v.Owner = p.UserID
		v.Title = s.Engine.Redactor.RedactString(v.Title)
		v.Prompt = s.Engine.Redactor.RedactString(v.Prompt)
		if v.AfterRun && v.Task == "" {
			writeErr(w, 400, "缺少对话")
			return
		}
		if v.Task != "" {
			t, err := s.Store.GetTask(ctx, v.Task)
			allowed := []string{"done", "waiting_input"}
			if v.AfterRun {
				allowed = []string{"in_progress"}
				v.Due = time.Now().Unix() + 5
				if slices.ContainsFunc(plans, func(plan db.Plan) bool {
					return plan.Task == v.Task && plan.Checkpoint == v.Checkpoint && plan.AfterRun && plan.Due > 0
				}) {
					writeErr(w, 409, "已有跟进，需先在自动化中删除旧计划")
					return
				}
			}
			if err != nil || t.RequesterID != p.UserID || !slices.Contains(allowed, t.Status) || v.Schedule != "" || v.Hook || v.AfterRun && v.Checkpoint != t.CheckpointID {
				writeErr(w, 400, "仅可为本人可回复的任务安排一次跟进")
				return
			}
			v.Checkpoint = t.CheckpointID
			v.Employee = t.EmployeeID
			v.Selection = nil
		} else {
			emp, err := s.Store.GetEmployee(ctx, v.Employee)
			if err != nil {
				writeErr(w, 400, "未找到员工")
				return
			}
			var sel runtime.Selection
			if len(v.Selection) > 0 && json.Unmarshal(v.Selection, &sel) != nil {
				writeErr(w, 400, "资源选择无效")
				return
			}
			sel, err = s.Engine.Plan(ctx, emp, p, sel)
			if err != nil {
				writeErr(w, 400, err.Error())
				return
			}
			if v.Output == "report" && (sel.Host != "" || len(sel.Tools) > 0) {
				writeErr(w, 400, "后台报告不支持工具，请选择创建任务")
				return
			}
			v.Selection, _ = json.Marshal(sel)
		}
		hash := ""
		if v.Hook {
			v.Schedule = ""
			v.Due = 0
			out["secret"] = uuid.NewString() + uuid.NewString()
			hash = fmt.Sprintf("%x", sha256.Sum256([]byte(out["secret"])))
		} else if v.Schedule != "" {
			v.Due, err = scheduler.Next(v.Schedule, time.Now())
		} else if v.Due <= time.Now().Unix() {
			err = errors.New("请选择未来时间")
		}
		if err == nil {
			err = s.Store.CreatePlan(ctx, v, hash)
		}
	case "pause", "resume", "archive", "restore", "run", "retry":
		i := slices.IndexFunc(plans, func(x db.Plan) bool { return x.ID == v.ID })
		if i < 0 {
			writeErr(w, 404, "计划不存在")
			return
		}
		v = plans[i]
		if b.Action == "retry" {
			out["task"], err = scheduler.Retry(ctx, s.Engine, v, b.Key)
			break
		}
		next := int64(-1)
		if !v.Hook && v.Schedule == "" {
			if v.Due == 0 && b.Action != "archive" && b.Action != "restore" {
				writeErr(w, 409, "计划已结束")
				return
			}
			next = 0
		}
		if b.Action == "run" {
			out["task"], err = scheduler.Dispatch(ctx, s.Engine, v, "manual-"+uuid.NewString(), next)
		} else if b.Action == "archive" || b.Action == "restore" {
			err = s.Store.SetPlanArchived(ctx, v.ID, p.UserID, b.Action == "archive")
		} else {
			err = s.Store.ModifyPlan(ctx, v.ID, p.UserID, b.Action == "resume")
		}
	default:
		writeErr(w, 400, "无效操作")
		return
	}
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	s.Store.AppendAudit(ctx, p.UserID, p.DisplayName, "plan."+b.Action, "plan", v.ID, "")
	out["id"] = v.ID
	writeJSON(w, 200, out)
}
func (s *Server) hook(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || len(token) != 72 {
		writeErr(w, 401, "需要触发凭证")
		return
	}
	v, err := s.Store.FindHook(ctx, chi.URLParam(r, "id"), fmt.Sprintf("%x", sha256.Sum256([]byte(token))))
	if err != nil {
		writeErr(w, 403, "凭证无效")
		return
	}
	var b struct{ Event, ID string }
	if json.NewDecoder(r.Body).Decode(&b) != nil {
		writeErr(w, 400, "需要有效 JSON")
		return
	}
	if key := r.Header.Get("Idempotency-Key"); key != "" {
		b.ID = key
	}
	if strings.TrimSpace(b.ID) == "" || len(b.ID) > 128 {
		writeErr(w, 400, "需要有效的事件 ID")
		return
	}
	if v.Filter != "" && v.Filter != b.Event {
		writeJSON(w, 200, map[string]bool{"ignored": true})
		return
	}
	_, err = scheduler.Dispatch(ctx, s.Engine, v, "hook-"+b.ID, -1)
	if err != nil {
		writeErr(w, 409, "事件重复或执行受阻")
		return
	}
	writeJSON(w, 202, map[string]bool{"accepted": true})
}
func (s *Server) analytics(w http.ResponseWriter, r *http.Request) {
	rows, err := s.Store.Metrics(r.Context(), s.currentPrincipal(r), r.URL.Query().Get("after"))
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, rows)
}
func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" || len(q) > 400 {
		writeErr(w, 400, "请输入搜索词")
		return
	}
	q = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(q)
	rows, err := s.Store.SearchMessages(r.Context(), s.currentPrincipal(r), q)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, rows)
}
