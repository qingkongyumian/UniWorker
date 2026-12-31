package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/callbacks"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
	"github.com/google/uuid"

	"uniworker/internal/auth"
	"uniworker/internal/config"
	"uniworker/internal/db"
	"uniworker/internal/guard"
)

// Engine orchestrates UniWorker tasks using CloudWeGo Eino v0.9.24 ADK & Compose.
type Engine struct {
	Cfg            *config.Config
	Store          *db.Store
	Bus            *EventBus
	Ckpt           *DBCheckPointStore
	Redactor       *guard.Redactor
	EdgeMCP        EdgeMCPCaller
	modelProvider  func(context.Context, *config.Config, *db.Employee, *db.Store) (model.ToolCallingChatModel, string, error)
	tools          func(*db.Employee, *db.Store, *guard.Redactor, bool) []tool.BaseTool
	runningMu      sync.Mutex
	runningCancels map[string]context.CancelFunc
	runningIDs     map[string]string
}

func (e *Engine) SetEdgeMCPCaller(caller EdgeMCPCaller) {
	e.EdgeMCP = caller
}

func NewEngine(cfg *config.Config, store *db.Store, bus *EventBus) *Engine {
	rules, _ := store.ListRedactionRules(context.Background())
	return &Engine{modelProvider: BuildChatModel,
		Cfg:            cfg,
		Store:          store,
		Bus:            bus,
		Ckpt:           NewDBCheckPointStore(store),
		Redactor:       guard.NewRedactor(rules),
		runningCancels: make(map[string]context.CancelFunc),
	}
}

func (e *Engine) RefreshRedactor(ctx context.Context) {
	if rules, err := e.Store.ListRedactionRules(ctx); err == nil {
		e.Redactor = guard.NewRedactor(rules)
	}
}

func (e *Engine) prepareTask(ctx context.Context, empID, title, prompt, trigger string, requester auth.Principal) (*db.Task, *db.Employee, string, string, error) {
	emp, err := e.Store.GetEmployee(ctx, empID)
	if err != nil {
		return nil, nil, "", "", fmt.Errorf("未找到数字员工 %s", empID)
	}
	sel, _ := ctx.Value(selectionKey{}).(Selection)
	sel, err = e.Plan(ctx, emp, requester, sel)
	if err != nil {
		return nil, nil, "", "", err
	}
	if configured := e.Store.GetSetting(ctx, "llm_model"); configured != "" {
		emp.Model = configured
	} else if e.Cfg.LLMDefaultModel != "" {
		emp.Model = e.Cfg.LLMDefaultModel
	}
	emp.Model = firstNonEmpty(sel.Model, emp.Model)
	if _, _, err := e.modelProvider(ctx, e.Cfg, emp, e.Store); err != nil {
		return nil, nil, "", "", err
	}
	if emp.BudgetTokens > 0 && emp.UsedTokens >= emp.BudgetTokens {
		return nil, nil, "", "", fmt.Errorf("预算熔断：%s %s 本月 Token 已耗尽 (%d/%d)", emp.Badge, emp.Name, emp.UsedTokens, emp.BudgetTokens)
	}
	if title == "" {
		title = fmt.Sprintf("%s · 业务委托任务", emp.Name)
	}
	if trigger == "" {
		trigger = "人工指派"
	}
	redPrompt := e.Redactor.Redact(prompt)
	if redPrompt.TotalHits > 0 {
		e.Store.IncRedactionHits(ctx, redPrompt.RuleCounts)
	}
	chkID := "eino-chk-" + uuid.NewString()[:8]
	task, err := e.Store.CreateTask(ctx, db.Task{
		EmployeeID:    emp.ID,
		RevisionID:    emp.ActiveRevisionID,
		RevisionVer:   emp.ActiveRevisionVer,
		ExecutionMode: emp.ExecutionMode,
		NetworkZone:   emp.NetworkZone,
		RunnerID:      sel.Host,
		Title:         e.Redactor.RedactString(title),
		Prompt:        redPrompt.Text,
		Status:        "in_progress",
		Priority:      taskPriority(emp),
		Trigger:       trigger,
		RequesterID:   requester.UserID,
		Requester:     requester.DisplayName,
		RequesterRole: requester.Dept,
		CheckpointID:  chkID,
	})
	if err != nil {
		return nil, nil, "", "", err
	}
	runID := "run-" + uuid.NewString()[:8]
	if err = e.Store.BeginTurn(ctx, task, runID, emp.Model, chkID, redPrompt.Text, mustJSONStr(sel), true); err != nil {
		_ = e.Store.UpdateTaskStatus(ctx, task.ID, "failed", chkID, 0, 0)
		return nil, nil, "", "", err
	}
	_ = e.Store.AppendTraceEvent(ctx, db.TraceEvent{
		RunID: runID, TaskID: task.ID, Name: "Eino ADK · load_profile", Kind: "system",
		Detail: fmt.Sprintf("加载 %s 声明式快照 %s（原发起人：%s）", emp.Badge, emp.ActiveRevisionVer, requester.DisplayName),
		IO:     fmt.Sprintf(`{"badge":"%s","template":"%s","zone":"%s","maskedPII":%d}`, emp.Badge, emp.Template, emp.NetworkZone, redPrompt.TotalHits),
	})
	e.Bus.Publish(SSEEvent{Type: "task.updated", TaskID: task.ID, Data: map[string]any{"status": "in_progress"}})
	return task, emp, runID, redPrompt.Text, nil
}

// StartTask creates a unified task record and executes it synchronously via a real Eino adk.Runner.
func (e *Engine) StartTask(ctx context.Context, empID, title, prompt, trigger string, requester auth.Principal) (*db.Task, error) {
	task, emp, runID, redText, err := e.prepareTask(ctx, empID, title, prompt, trigger, requester)
	if err != nil {
		return nil, err
	}
	if err := e.executeEinoRun(ctx, task, emp, runID, requester, redText, false, nil); err != nil {
		err = errors.New(e.Redactor.RedactString(err.Error()))
		_ = e.Store.Say(ctx, task.ID, runID, "error", err.Error())
		_ = e.Store.FinishRun(ctx, runID, "failed", err.Error(), 0, 0, 0)
		_ = e.Store.UpdateTaskStatus(ctx, task.ID, "failed", task.CheckpointID, 0, 0)
		_ = e.Store.AppendTraceEvent(ctx, db.TraceEvent{
			RunID: runID, TaskID: task.ID, Name: "Runtime · error", Kind: "error", Detail: err.Error(), IO: `{"status":"failed"}`,
		})
		e.Bus.Publish(SSEEvent{Type: "run.failed", TaskID: task.ID, Data: map[string]any{"error": err.Error()}})
		return e.Store.GetTask(ctx, task.ID)
	}
	return e.Store.GetTask(ctx, task.ID)
}

// StartTaskAsync validates inputs synchronously, creates the task record, and executes Eino in the background.
func (e *Engine) StartTaskAsync(ctx context.Context, empID, title, prompt, trigger string, requester auth.Principal) (*db.Task, error) {
	task, emp, runID, redText, err := e.prepareTask(ctx, empID, title, prompt, trigger, requester)
	if err != nil {
		return nil, err
	}
	return e.launch(ctx, task, emp, runID, redText, requester)
}
func (e *Engine) launch(ctx context.Context, task *db.Task, emp *db.Employee, runID, redText string, requester auth.Principal) (*db.Task, error) {
	bgCtx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	e.runningMu.Lock()
	if e.runningCancels == nil {
		e.runningCancels = make(map[string]context.CancelFunc)
	}
	if e.runningIDs == nil {
		e.runningIDs = map[string]string{}
	}
	e.runningCancels[task.ID] = cancel
	e.runningIDs[task.ID] = runID
	e.runningMu.Unlock()

	go func() {
		defer func() {
			cancel()
			e.runningMu.Lock()
			if e.runningIDs[task.ID] == runID {
				delete(e.runningCancels, task.ID)
				delete(e.runningIDs, task.ID)
			}
			e.runningMu.Unlock()
		}()
		if err := e.executeEinoRun(bgCtx, task, emp, runID, requester, redText, false, nil); err != nil {
			if errors.Is(err, context.Canceled) {
				if cur, gerr := e.Store.GetTask(context.Background(), task.ID); gerr == nil && (cur.Status == "cancelled" || cur.Status == "blocked") {
					_ = e.Store.FinishRun(context.Background(), runID, "cancelled", "已由用户终止", 0, 0, 0)
					return
				}
			}
			err = errors.New(e.Redactor.RedactString(err.Error()))
			_ = e.Store.Say(context.Background(), task.ID, runID, "error", err.Error())
			_ = e.Store.FinishRun(context.Background(), runID, "failed", err.Error(), 0, 0, 0)
			_ = e.Store.UpdateTaskStatus(context.Background(), task.ID, "failed", task.CheckpointID, 0, 0)
			_ = e.Store.AppendTraceEvent(context.Background(), db.TraceEvent{
				RunID: runID, TaskID: task.ID, Name: "Runtime · error", Kind: "error", Detail: err.Error(), IO: `{"status":"failed"}`,
			})
			e.Bus.Publish(SSEEvent{Type: "run.failed", TaskID: task.ID, Data: map[string]any{"error": err.Error()}})
		}
	}()
	return e.Store.GetTask(ctx, task.ID)
}

func (e *Engine) CancelTask(ctx context.Context, taskID string, actor auth.Principal) (*db.Task, error) {
	task, err := e.Store.GetTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if task.Status != "in_progress" && task.Status != "waiting_approval" && task.Status != "waiting_input" {
		return nil, errors.New("当前任务不在运行中，无需取消")
	}
	if task.Status == "waiting_approval" && task.Approval != nil {
		ok, err := e.Store.DecideApprovalCAS(ctx, task.Approval.ID, "cancelled", actor.DisplayName, "任务已终止", "", task.Approval.DecidedBy)
		if err != nil || !ok {
			return nil, errors.New("审批已变化，请刷新")
		}
	}
	_ = e.Store.UpdateTaskStatus(ctx, taskID, "cancelled", task.CheckpointID, 0, 0)
	e.runningMu.Lock()
	cancel, ok := e.runningCancels[taskID]
	e.runningMu.Unlock()
	if ok && cancel != nil {
		cancel()
	}
	_ = e.Store.AppendTraceEvent(ctx, db.TraceEvent{
		RunID: "manual", TaskID: taskID, Name: "Manual · cancelled", Kind: "error",
		Detail: fmt.Sprintf("「%s」已终止任务执行", actor.DisplayName),
		IO:     mustJSONStr(map[string]string{"status": "cancelled", "actor": actor.DisplayName}),
	})
	e.Store.AppendAudit(ctx, actor.UserID, actor.DisplayName, "task.cancelled", "task", taskID, "主动终止任务")
	e.Bus.Publish(SSEEvent{Type: "task.updated", TaskID: taskID, Data: map[string]any{"status": "cancelled"}})
	return e.Store.GetTask(ctx, taskID)
}

// memoryCap bounds how much of an employee's memory.md reaches the model.
const memoryCap = 8000

// loadMemoryPrompt reads the employee's own memory.md: durable notes that survive across runs.
// Layout: <employeesDir>/<employee id>/memory.md
func loadMemoryPrompt(employeesDir, id string) string {
	if employeesDir == "" {
		return ""
	}
	name := strings.TrimSpace(id)
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\") {
		return ""
	}
	raw, err := os.ReadFile(filepath.Join(employeesDir, name, "memory.md"))
	if err != nil || len(raw) == 0 {
		return ""
	}
	text := strings.TrimSpace(string(raw))
	if len(text) > memoryCap {
		text = text[:memoryCap] + "\n...[truncated]"
	}
	return text
}

func loadSkillsPrompt(skillsDir string, emp *db.Employee) string {
	if skillsDir == "" || emp == nil || len(emp.Skills) == 0 {
		return ""
	}
	var b strings.Builder
	const perSkillCap = 4096
	const totalCap = 12288
	for _, sk := range emp.Skills {
		if b.Len() >= totalCap {
			break
		}
		name := filepath.Base(strings.TrimSpace(sk.Name))
		if name == "" || name == "." || name == "/" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(skillsDir, name, "SKILL.md"))
		if err != nil || len(raw) == 0 {
			continue
		}
		text := strings.TrimSpace(string(raw))
		if len(text) > perSkillCap {
			text = text[:perSkillCap] + "\n...[truncated]"
		}
		remain := totalCap - b.Len()
		if len(text) > remain {
			text = text[:remain]
		}
		if b.Len() == 0 {
			b.WriteString("\n\n## 岗位技能规程 (Skills)\n")
		}
		b.WriteString("\n### " + name + "\n" + text + "\n")
	}
	return b.String()
}

// ResumeApproval verifies the approver decision with CAS lock, RE-CHECKS THE ORIGINAL
// REQUESTER's account status (never borrowing approver permissions), and resumes Eino.
func (e *Engine) ResumeApproval(ctx context.Context, approvalID string, approver auth.Principal, approve bool, editedArgs, note string) (*db.Task, error) {
	ap, err := e.Store.GetApproval(ctx, approvalID)
	if err != nil {
		return nil, fmt.Errorf("未找到审批单 %s", approvalID)
	}
	g, err := e.Grants(ctx)
	if err != nil || !g.CanDecide(approver, ap) {
		return nil, errors.New("未获此员工的审批权限")
	}
	if ap.Status != "pending" {
		return nil, fmt.Errorf("审批单 %s 当前状态为 %s，不可重复处置", approvalID, ap.Status)
	}

	// Security Check #1: Re-verify ORIGINAL REQUESTER is still active (never borrow approver permissions!)
	origUser, err := e.Store.GetUserByID(ctx, ap.OriginalRequesterID)
	if err != nil || origUser.Status != "active" {
		return nil, errors.New("安全拦截：原发起人账号已停用或无授权，禁止借用审批人权限恢复执行")
	}
	origPrincipal := auth.Principal{
		UserID:      origUser.ID,
		Username:    origUser.Username,
		DisplayName: origUser.DisplayName,
		Role:        origUser.Role,
		Dept:        origUser.Dept,
		Status:      origUser.Status,
	}

	task, err := e.Store.GetTask(ctx, ap.TaskID)
	if err != nil {
		return nil, err
	}
	emp, err := e.Store.GetEmployee(ctx, ap.EmployeeID)
	if err != nil {
		return nil, err
	}

	if task.Status != "waiting_approval" || task.CheckpointID != ap.CheckpointID {
		return nil, errors.New("任务已不在此审批断点")
	}
	var resumePlan Selection
	if approve {
		if exp, xerr := time.ParseInLocation("2006-01-02 15:04:05", ap.ExpiresAt, time.Local); xerr != nil || !exp.After(time.Now()) {
			return nil, errors.New("审批单已过期，请拒绝后重新委派")
		}
		if emp.ActiveRevisionID != task.RevisionID {
			return nil, errors.New("员工版本已变化，不能继续旧审批")
		}
		if resumePlan, err = e.TaskPlan(ctx, task, emp, origPrincipal); err != nil {
			return nil, err
		}

		if _, ok, err := e.Store.GetCheckpoint(ctx, ap.CheckpointID); err != nil || !ok {
			return nil, errors.New("缺少执行检查点，无法恢复审批")
		}
	}
	attempt, err := e.Store.NextAttempt(ctx, task.ID)
	if err != nil {
		return nil, err
	}
	// Security Check #2: Atomic CAS transition on approval row
	newStatus := "approved"
	if !approve {
		newStatus = "rejected"
	}
	ok, err := e.Store.DecideApprovalCAS(ctx, ap.ID, newStatus, approver.DisplayName, note, editedArgs, ap.DecidedBy)
	if err != nil || !ok {
		return nil, fmt.Errorf("审批单 %s 已被并发处置", ap.ID)
	}

	e.Store.AppendAudit(ctx, approver.UserID, approver.DisplayName, "approval."+newStatus, "approval", ap.ID,
		fmt.Sprintf("任务 %s 工具 %s；恢复执行权限上下文锁定为原发起人 %s", ap.TaskID, ap.Tool, origPrincipal.DisplayName))

	_ = e.Store.Say(ctx, task.ID, ap.RunID, "system", approver.DisplayName+" · "+newStatus+" "+e.Redactor.RedactString(note))
	if !approve {
		_ = e.Store.UpdateTaskStatus(ctx, task.ID, "blocked", ap.CheckpointID, 0, 0)
		_ = e.Store.AppendTraceEvent(ctx, db.TraceEvent{
			RunID: ap.RunID, TaskID: task.ID, Name: "HITL · rejected(" + ap.ID + ")", Kind: "error",
			Detail: fmt.Sprintf("审批人「%s」已驳回，任务安全中止并转人工", approver.DisplayName),
			IO:     fmt.Sprintf(`{"approvalId":"%s","decision":"rejected","note":%q}`, ap.ID, note),
		})
		e.Bus.Publish(SSEEvent{Type: "task.updated", TaskID: task.ID, Data: map[string]any{"status": "blocked"}})
		return e.Store.GetTask(ctx, task.ID)
	}

	// Transition back to in_progress and record permission re-check trace
	_ = e.Store.UpdateTaskStatus(ctx, task.ID, "in_progress", ap.CheckpointID, 0, 0)
	_ = e.Store.AppendTraceEvent(ctx, db.TraceEvent{
		RunID: ap.RunID, TaskID: task.ID, Name: "Checkpoint · resume(" + ap.ID + ")", Kind: "system",
		Detail: fmt.Sprintf("审批通过，已按原发起人「%s」重鉴权并从 %s 续跑", origPrincipal.DisplayName, ap.CheckpointID),
		IO:     e.Redactor.RedactString(firstNonEmpty(editedArgs, ap.Args)),
	})
	e.Bus.Publish(SSEEvent{Type: "task.updated", TaskID: task.ID, Data: map[string]any{"status": "in_progress"}})

	// Real Eino adk.Runner.ResumeWithParams from persistent DB checkpoint!
	revResult := &ApprovalEditResult{Approved: true}
	if strings.TrimSpace(editedArgs) != "" {
		ea := editedArgs
		revResult.EditedArgumentsInJSON = &ea
	}
	resumePayload := &ApprovalInterruptInfo{
		ToolName:            ap.Tool,
		RiskLevel:           ap.Risk,
		Summary:             ap.Summary,
		ArgumentsInJSON:     ap.Args,
		OriginalRequesterID: origPrincipal.UserID,
		ReviewResult:        revResult,
	}
	runID := "run-res-" + uuid.NewString()[:6]
	emp.Model = firstNonEmpty(e.Store.GetSetting(ctx, "llm_model"), firstNonEmpty(e.Cfg.LLMDefaultModel, emp.Model))
	emp.Model = firstNonEmpty(resumePlan.Model, emp.Model)
	if err = e.Store.CreateRun(ctx, db.TaskRun{
		ID: runID, TaskID: task.ID, EmployeeID: emp.ID, RevisionVer: task.RevisionVer,
		CheckpointID: ap.CheckpointID, Attempt: attempt, Status: "running", Model: emp.Model, StartedAt: time.Now().Format("2006-01-02 15:04:05"),
	}); err != nil {
		_ = e.Store.UpdateTaskStatus(context.Background(), task.ID, "failed", ap.CheckpointID, 0, 0)
		return nil, err
	}
	if err := e.executeEinoRun(ctx, task, emp, runID, origPrincipal, "", true, &resumeSpec{
		checkpointID: ap.CheckpointID,
		interruptID:  ap.InterruptID,
		data:         resumePayload,
	}); err != nil {
		msg := e.Redactor.RedactString(err.Error())
		bg := context.Background()
		_ = e.Store.Say(bg, task.ID, runID, "error", msg)
		_ = e.Store.FinishRun(bg, runID, "failed", msg, 0, 0, 0)
		_ = e.Store.UpdateTaskStatus(bg, task.ID, "failed", task.CheckpointID, 0, 0)
		e.Bus.Publish(SSEEvent{Type: "run.failed", TaskID: task.ID, Data: map[string]string{"error": msg}})
		return nil, errors.New(msg)
	}
	return e.Store.GetTask(ctx, task.ID)
}

type resumeSpec struct {
	checkpointID string
	interruptID  string
	data         *ApprovalInterruptInfo
}

func (e *Engine) executeEinoRun(ctx context.Context, task *db.Task, emp *db.Employee, runID string, requester auth.Principal, prompt string, isResume bool, rspec *resumeSpec) error {
	start := time.Now()
	runCtx := WithTaskID(ctx, task.ID)
	runCtx = auth.WithOriginalRequester(runCtx, requester)
	runCtx = auth.WithPrincipal(runCtx, requester)
	runCtx = context.WithValue(runCtx, retryTraceKey{}, func(n, status int, d time.Duration) {
		_ = e.Store.AppendTraceEvent(ctx, db.TraceEvent{RunID: runID, TaskID: task.ID, Kind: "model", Name: "模型请求退避", Detail: fmt.Sprintf("HTTP %d，等待 %v 后重试模型请求（%d/2），不重放工具", status, d, n)})
	})

	chatModel, mode, err := e.modelProvider(runCtx, e.Cfg, emp, e.Store)
	if err != nil {
		return err
	}
	var tools []tool.BaseTool
	sel, err := e.TaskPlan(ctx, task, emp, requester)
	if err != nil {
		return err
	}
	goal := prompt
	if isResume {
		goal = "从审批断点继续，沿用此前对话"
	}
	if err = e.Store.RecordRunContext(ctx, task.ID, runID, mustJSONStr(sel), e.Redactor.RedactString(goal)); err != nil {
		return err
	}
	if e.tools != nil {
		tools = e.tools(emp, e.Store, e.Redactor, sel.Agent == "readonly")
	}
	if len(sel.Tools) > 0 {
		scoped := *emp
		scoped.ToolsAllowlist = nil
		for _, name := range sel.Tools {
			scoped.ToolsAllowlist = append(scoped.ToolsAllowlist, db.ToolPolicy{Name: name})
		}
		tools = append(tools, BuildEdgeTools(runCtx, scopedEdge{e.EdgeMCP, e, emp, sel}, &scoped, requester, sel.Agent == "readonly")...)
	}
	if ms, _ := e.Store.Messages(ctx, task.ID, 0); len(ms) > 1 {
		tools = append(tools, e.historyTool(task.ID))
	}
	instruction, err := e.employeeInstruction(ctx, emp, sel)
	if err != nil {
		return err
	}
	instruction += "\n缺少必要信息时，请以 [ASK] 开头直接向发起人提问并结束本轮。不得用聊天回复代替工具审批。"
	instruction += `有明确选项时使用 [ASK] {"question":"问题","multiple":false,"options":["选项一","选项二"]}，多选设 multiple 为 true。只输出此标记和 JSON，最多 8 个短选项。`

	agent, err := adk.NewChatModelAgent(runCtx, &adk.ChatModelAgentConfig{
		Name:        emp.Badge + "_" + emp.ID,
		Description: emp.Duty,
		Instruction: instruction,
		Model:       chatModel,
		ToolsConfig: adk.ToolsConfig{
			ToolsNodeConfig: compose.ToolsNodeConfig{
				Tools: tools,
			},
		},
	})
	if err != nil {
		return fmt.Errorf("create eino agent: %w", err)
	}

	runner := adk.NewRunner(runCtx, adk.RunnerConfig{
		Agent:           agent,
		EnableStreaming: false,
		CheckPointStore: e.Ckpt,
	})

	tcb := NewTraceCallback(e.Store, e.Bus, e.Redactor, task.ID, runID)
	cbOpt := adk.WithCallbacks(tcb.Handler())
	_ = callbacks.RunInfo{} // keep package link explicit

	var iter *adk.AsyncIterator[*adk.AgentEvent]
	if isResume && rspec != nil {
		iter, err = runner.ResumeWithParams(runCtx, rspec.checkpointID, &adk.ResumeParams{
			Targets: map[string]any{
				rspec.interruptID: rspec.data,
			},
		}, cbOpt)
		if err != nil {
			return fmt.Errorf("eino resume failed: %w", err)
		}
	} else {
		iter = runner.Query(runCtx, prompt, adk.WithCheckPointID(task.CheckpointID), cbOpt)
	}

	var lastEvent *adk.AgentEvent
	var finalText string
	var totalTokens, inputTokens, outputTokens int64
	for {
		ev, ok := iter.Next()
		if !ok {
			break
		}
		if err := runCtx.Err(); err != nil {
			return err
		}
		if ev.Err != nil {
			return ev.Err
		}
		if ev.Output != nil && ev.Output.MessageOutput != nil && ev.Output.MessageOutput.Message != nil {
			msg := ev.Output.MessageOutput.Message
			if msg.Role == "tool" && msg.Content != "" && msg.ToolName != "read_task_history" {
				if err := e.Store.Say(runCtx, task.ID, runID, "tool", msg.ToolName+" · "+clip(e.Redactor.RedactString(msg.Content), 1200)); err != nil {
					return err
				}
			}
			if msg.Role == "assistant" && len(msg.ToolCalls) > 0 {
				finalText = ""
			}
			if msg.Content != "" && msg.Role == "assistant" {
				finalText = e.Redactor.RedactString(msg.Content)
				if err := e.Store.Say(runCtx, task.ID, runID, "assistant", finalText); err != nil {
					return err
				}
				if len(msg.ToolCalls) > 0 {
					finalText = ""
				}
			}
			if msg.ResponseMeta != nil && msg.ResponseMeta.Usage != nil {
				totalTokens += int64(msg.ResponseMeta.Usage.TotalTokens)
				inputTokens += int64(msg.ResponseMeta.Usage.PromptTokens)
				outputTokens += int64(msg.ResponseMeta.Usage.CompletionTokens)
			}
		}
		lastEvent = ev
	}
	if err := runCtx.Err(); err != nil {
		return err
	}
	elapsed := time.Since(start).Seconds()
	// Check if Eino paused on a HITL StatefulInterrupt
	if lastEvent != nil && lastEvent.Action != nil && lastEvent.Action.Interrupted != nil && len(lastEvent.Action.Interrupted.InterruptContexts) > 0 {
		ictx := lastEvent.Action.Interrupted.InterruptContexts[0]
		info, _ := ictx.Info.(*ApprovalInterruptInfo)
		toolName := "protected_action"
		risk := "高危"
		summary := "命中高危写操作红线，等待人工审批恢复"
		args := "{}"
		if info != nil {
			toolName = info.ToolName
			risk = info.RiskLevel
			summary = info.Summary
			args = e.Redactor.RedactString(info.ArgumentsInJSON)
		}
		ap, err := e.Store.CreateApproval(runCtx, db.ApprovalRecord{
			TaskID:              task.ID,
			RunID:               runID,
			EmployeeID:          emp.ID,
			CheckpointID:        task.CheckpointID,
			InterruptID:         ictx.ID,
			OriginalRequesterID: requester.UserID,
			OriginalRequester:   requester.DisplayName,
			RequesterRole:       requester.Dept,
			Tool:                toolName,
			Risk:                risk,
			Summary:             summary,
			Args:                args,
		}, e.Cfg.ApprovalTTLSeconds, e.Cfg.ApprovalPendingLimit)
		if err != nil {
			return err
		}
		_ = e.Store.UpdateTaskStatus(runCtx, task.ID, "waiting_approval", task.CheckpointID, totalTokens, elapsed)
		_ = e.Store.AddEmployeeTokens(runCtx, emp.ID, totalTokens, false)
		_ = e.Store.FinishRun(runCtx, runID, "waiting_approval", "", inputTokens, outputTokens, 0)
		_ = e.Store.AppendTraceEvent(runCtx, db.TraceEvent{
			RunID: runID, TaskID: task.ID, Name: "HITL Gate · " + toolName, Kind: "hitl", LatencyMs: 0,
			Detail: fmt.Sprintf("Eino StatefulInterrupt 已落库 eino_checkpoints(%s)，审批单 %s", task.CheckpointID, ap.ID),
			IO:     args,
		})
		_ = e.Store.Say(runCtx, task.ID, runID, "system", "等待审批 · "+toolName+" · "+summary)
		e.Bus.Publish(SSEEvent{Type: "approval.required", TaskID: task.ID, Data: ap})
		return nil
	}

	if strings.HasPrefix(strings.TrimSpace(finalText), "[ASK]") {
		if err = e.Store.UpdateTaskStatus(runCtx, task.ID, "waiting_input", task.CheckpointID, totalTokens, elapsed); err != nil {
			return err
		}
		_ = e.Store.AddEmployeeTokens(runCtx, emp.ID, totalTokens, false)
		_ = e.Store.FinishRun(runCtx, runID, "waiting_input", "", inputTokens, outputTokens, 0)
		e.Bus.Publish(SSEEvent{Type: "task.updated", TaskID: task.ID, Data: map[string]string{"status": "waiting_input"}})
		return nil
	}
	if strings.TrimSpace(finalText) == "" {
		return errors.New("模型未返回有效内容")
	}
	_ = e.Store.AppendTraceEvent(runCtx, db.TraceEvent{
		RunID: runID, TaskID: task.ID, Name: fmt.Sprintf("LLM · finalize (%s)", mode), Kind: "llm",
		LatencyMs: int64(elapsed * 1000), Tokens: totalTokens,
		Detail: "模型已返回结果", IO: `{"status":"completed","engine":"cloudwego/eino@v0.9.24"}`,
	})
	if err = e.saveArtifactForEmployee(runCtx, task, emp, finalText); err != nil {
		return fmt.Errorf("保存产物失败: %w", err)
	}
	if err = e.Store.UpdateTaskStatus(runCtx, task.ID, "done", task.CheckpointID, totalTokens, elapsed); err != nil {
		return err
	}
	_ = e.Store.AddEmployeeTokens(runCtx, emp.ID, totalTokens, true)
	_ = e.Store.FinishRun(runCtx, runID, "done", "", inputTokens, outputTokens, 0)
	e.Bus.Publish(SSEEvent{Type: "run.completed", TaskID: task.ID, Data: map[string]any{"status": "done", "tokens": totalTokens}})
	return nil
}

func (e *Engine) saveArtifactForEmployee(ctx context.Context, task *db.Task, emp *db.Employee, finalText string) error {
	if existing, err := e.Store.GetLatestArtifactByTask(ctx, task.ID); err == nil && existing != nil && existing.Type != "qa_citations" && existing.Type != "text" {
		return nil
	}
	if finalText == "" {
		return nil
	}
	_, err := e.Store.UpsertArtifact(ctx, db.ArtifactRecord{TaskID: task.ID, EmployeeID: emp.ID, Type: "text", Title: emp.Name + " · 执行结果", Payload: map[string]any{"markdown": finalText}})
	return err
}

// SetExecution changes who executes a task: the employee and/or the agent profile.
// A running task cannot be switched; the new selection is validated against grants first.
func (e *Engine) SetExecution(ctx context.Context, taskID, employeeID, agent string, actor auth.Principal) (*db.Task, error) {
	task, err := e.Store.GetTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if task.Status == "in_progress" || task.Status == "waiting_approval" || task.Status == "waiting_input" {
		return nil, errors.New("任务正在执行或等待处理，无法切换执行方")
	}
	if actor.Role != "admin" && task.RequesterID != actor.UserID {
		return nil, errors.New("只有发起人或管理员可以切换执行方")
	}
	if employeeID == "" {
		employeeID = task.EmployeeID
	}
	emp, err := e.Store.GetEmployee(ctx, employeeID)
	if err != nil {
		return nil, errors.New("员工不存在")
	}
	raw, err := e.Store.Selection(ctx, taskID)
	if err != nil {
		return nil, err
	}
	var sel Selection
	if raw != "" {
		if err = json.Unmarshal([]byte(raw), &sel); err != nil {
			return nil, err
		}
	}
	if agent != "" {
		sel.Agent = agent
	}
	sel, err = e.Plan(ctx, emp, actor, sel)
	if err != nil {
		return nil, err
	}
	if employeeID != task.EmployeeID {
		if err = e.Store.ReassignTask(ctx, taskID, employeeID); err != nil {
			return nil, err
		}
	}
	body, err := json.Marshal(sel)
	if err != nil {
		return nil, err
	}
	if err = e.Store.SaveTaskSelection(ctx, taskID, string(body)); err != nil {
		return nil, err
	}
	e.Store.AppendAudit(ctx, actor.UserID, actor.DisplayName, "task.execution", "task", taskID, "执行方："+employeeID+" / "+sel.Agent)
	return e.Store.GetTask(ctx, taskID)
}

// Agents lists the agent profiles a task may run with.
func (e *Engine) Agents(ctx context.Context) ([]string, error) {
	imported, err := e.Store.Profiles(ctx, "agent")
	if err != nil {
		return nil, err
	}
	return append([]string{"eino", "readonly"}, imported...), nil
}

func (e *Engine) HandoffTask(ctx context.Context, taskID string, actor auth.Principal, reason string) (*db.Task, error) {
	task, err := e.Store.GetTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if task.Status != "in_progress" {
		return nil, errors.New("当前状态不可接管")
	}
	e.runningMu.Lock()
	cancel := e.runningCancels[taskID]
	e.runningMu.Unlock()
	if cancel == nil {
		return nil, errors.New("当前执行不支持接管")
	}
	if reason == "" {
		reason = "人工主动介入接管"
	}
	_ = e.Store.UpdateTaskStatus(ctx, taskID, "blocked", task.CheckpointID, 0, 0)
	cancel()
	_ = e.Store.AppendTraceEvent(ctx, db.TraceEvent{
		RunID: "manual", TaskID: taskID, Name: "Manual · human_takeover", Kind: "error",
		Detail: fmt.Sprintf("「%s」触发一键转人工：%s", actor.DisplayName, reason),
		IO:     mustJSONStr(map[string]string{"mode": "human_takeover", "actor": actor.DisplayName}),
	})
	e.Store.AppendAudit(ctx, actor.UserID, actor.DisplayName, "task.handoff", "task", taskID, reason)
	e.Bus.Publish(SSEEvent{Type: "task.updated", TaskID: taskID, Data: map[string]any{"status": "blocked"}})
	return e.Store.GetTask(ctx, taskID)
}

func taskPriority(emp *db.Employee) string {
	for _, t := range emp.ToolsAllowlist {
		if t.HITL {
			return "high"
		}
	}
	return "medium"
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func mustJSONStr(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func (e *Engine) employeeInstruction(ctx context.Context, emp *db.Employee, sel Selection) (string, error) {
	profile := *emp
	profile.Skills = nil
	var extra strings.Builder
	if strings.HasPrefix(sel.Agent, "import:") {
		body, err := e.Store.Profile(ctx, "agent", sel.Agent)
		if err != nil {
			return "", err
		}
		extra.WriteString("\nAgent 执行规程：" + body)
	}
	for _, name := range sel.Skills {
		if strings.HasPrefix(name, "import:") {
			body, err := e.Store.Profile(ctx, "skill", name)
			if err != nil {
				return "", err
			}
			extra.WriteString("\n技能 " + name + "\n" + body)
			continue
		}
		profile.Skills = append(profile.Skills, db.SkillRef{Name: name})
	}
	orgPrefix := ""
	if e.Store != nil {
		if org := strings.TrimSpace(e.Store.GetSetting(ctx, "brand_org_name")); org != "" {
			orgPrefix = "所属企业/组织：" + org + "。"
		}
	}
	skillsDir := ""
	if e.Cfg != nil {
		skillsDir = e.Cfg.SkillsDir
	}
	instruction := fmt.Sprintf("%s你是数字员工 %s（%s）。职责：%s。红线：%s。%s",
		orgPrefix, emp.Badge, emp.Name, emp.Duty, strings.Join(emp.Guardrails, "；"), loadSkillsPrompt(skillsDir, &profile))
	if e.Cfg != nil {
		if mem := loadMemoryPrompt(e.Cfg.EmployeesDir, emp.ID); mem != "" {
			instruction += "\n\n## 员工记忆 (Memory)\n以下是你跨任务保留的长期记忆，请始终遵守：\n" + mem
		}
	}
	instruction += clip(extra.String(), 12000)
	return instruction, nil
}
