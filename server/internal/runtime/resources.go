package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"uniworker/internal/auth"
	"uniworker/internal/db"
)

type Selection struct {
	Model  string   `json:"model,omitempty"`
	Agent  string   `json:"agent"`
	Host   string   `json:"host"`
	Skills []string `json:"skills"`
	Tools  []string `json:"tools"`
}
type selectionKey struct{}

func WithSelection(ctx context.Context, p Selection) context.Context {
	return context.WithValue(ctx, selectionKey{}, p)
}

type Grants map[string][]string

func (e *Engine) Grants(ctx context.Context) (Grants, error) {
	g := Grants{}
	raw, err := e.Store.SelectionGrants(ctx)
	if err != nil {
		return nil, err
	}
	if raw != "" {
		if err = json.Unmarshal([]byte(raw), &g); err != nil {
			return nil, err
		}
	}
	if db.IdentityRefsEnabled() {
		// 双读：授权键无论存 legacy id 还是 uid 都能命中
		g = Grants(e.Store.ExpandGrantKeys(ctx, g))
	}
	return g, nil
}

func (g Grants) Allows(key, id string) bool {
	ids, ok := g[key]
	if !ok {
		return strings.HasPrefix(key, "api:") || strings.HasPrefix(key, "approval:") || strings.HasPrefix(key, "employee:") || key == "agent:eino"
	}
	return slices.Contains(ids, "*") || slices.Contains(ids, id)
}

func (e *Engine) Skills(ctx context.Context) []string {
	out := []string{}
	entries, _ := os.ReadDir(e.Cfg.SkillsDir)
	for _, d := range entries {
		if d.IsDir() {
			if f, err := os.Lstat(filepath.Join(e.Cfg.SkillsDir, d.Name(), "SKILL.md")); err == nil && f.Mode().IsRegular() {
				out = append(out, d.Name())
			}
		}
	}
	extra, _ := e.Store.Profiles(ctx, "skill")
	return append(out, extra...)
}

func (e *Engine) Plan(ctx context.Context, emp *db.Employee, p auth.Principal, sel Selection) (Selection, error) {
	if !e.Store.StaffActive(ctx, emp.ID) {
		return sel, errors.New("员工已归档或不可用")
	}
	g, err := e.Grants(ctx)
	if err != nil {
		return sel, err
	}
	if p.Role != "admin" && (!g.Allows("api:run", p.UserID) || !g.Allows("employee:"+emp.ID, p.UserID)) {
		return sel, errors.New("当前账号未获该员工的委派权限")
	}
	if sel.Model != "" {
		if _, err := e.Store.Profile(ctx, "model", sel.Model); err != nil || !g.Allows("model:"+sel.Model, emp.ID) {
			return sel, errors.New("模型未登记或未授权给该员工")
		}
	}
	if sel.Agent == "" {
		sel.Agent = "eino"
	}
	agents, err := e.Store.Profiles(ctx, "agent")
	if err != nil {
		return sel, err
	}
	if (sel.Agent != "eino" && sel.Agent != "readonly" && !slices.Contains(agents, sel.Agent)) || !g.Allows("agent:"+sel.Agent, emp.ID) {
		return sel, errors.New("Agent 不可用或未授权")
	}
	available := e.Skills(ctx)
	if sel.Skills == nil {
		for _, s := range available {
			if g.Allows("skill:"+s, emp.ID) {
				sel.Skills = append(sel.Skills, s)
			}
		}
		for _, sk := range emp.Skills {
			if _, managed := g["skill:"+sk.Name]; !managed && slices.Contains(available, sk.Name) && !slices.Contains(sel.Skills, sk.Name) {
				sel.Skills = append(sel.Skills, sk.Name)
			}
		}
	}
	if len(sel.Skills) > 12 {
		return sel, errors.New("每轮最多选择 12 项技能，避免上下文超限")
	}
	for _, s := range sel.Skills {
		_, managed := g["skill:"+s]
		legacy := !managed && slices.ContainsFunc(emp.Skills, func(v db.SkillRef) bool { return v.Name == s })
		if !slices.Contains(available, s) || (!legacy && !g.Allows("skill:"+s, emp.ID)) {
			return sel, errors.New("技能不可用或未授权：" + s)
		}
	}
	sel.Skills = append([]string{}, sel.Skills...)
	if sel.Host == "" && len(sel.Tools) == 0 {
		return sel, nil
	}
	if e.EdgeMCP == nil || !g.Allows("host:"+sel.Host, emp.ID) {
		return sel, errors.New("宿主机未授权")
	}
	list := e.EdgeMCP.ListEdgeTools(ctx, p)
	if len(sel.Tools) == 0 {
		return sel, errors.New("请指定宿主机上的 MCP 工具")
	}
	for _, name := range sel.Tools {
		if !g.Allows("tool:"+name, emp.ID) || !slices.ContainsFunc(list, func(t EdgeMCPToolInfo) bool {
			return t.RunnerID == sel.Host && t.FullName == name && (emp.NetworkZone == "" || emp.NetworkZone == "default" || emp.NetworkZone == t.NetworkZone) && (sel.Agent != "readonly" || t.ReadOnly && !t.RequireHITL)
		}) {
			return sel, errors.New("工具离线、跨区、只读限制或授权不足：" + name)
		}
	}
	return sel, nil
}

func (e *Engine) TaskPlan(ctx context.Context, t *db.Task, emp *db.Employee, p auth.Principal) (Selection, error) {
	raw, err := e.Store.Selection(ctx, t.ID)
	var sel Selection
	if err != nil {
		return sel, err
	}
	if raw != "" {
		if err = json.Unmarshal([]byte(raw), &sel); err != nil {
			return sel, err
		}
	}
	return e.Plan(ctx, emp, p, sel)
}

type scopedEdge struct {
	EdgeMCPCaller
	engine *Engine
	emp    *db.Employee
	plan   Selection
}

func (c scopedEdge) ListEdgeTools(ctx context.Context, p auth.Principal) []EdgeMCPToolInfo {
	var out []EdgeMCPToolInfo
	for _, t := range c.EdgeMCPCaller.ListEdgeTools(ctx, p) {
		if t.RunnerID == c.plan.Host && slices.Contains(c.plan.Tools, t.FullName) {
			out = append(out, t)
		}
	}
	return out
}

func (c scopedEdge) CallEdgeTool(ctx context.Context, p auth.Principal, h, m, t string, args map[string]any) (string, error) {
	u, err := c.engine.Store.GetUserByID(ctx, p.UserID)
	if err != nil || u.Status != "active" || u.Role != p.Role {
		return "", errors.New("账号权限已变化")
	}
	if _, err = c.engine.Plan(ctx, c.emp, p, c.plan); err != nil {
		return "", err
	}
	if !slices.ContainsFunc(c.ListEdgeTools(ctx, p), func(v EdgeMCPToolInfo) bool { return v.RunnerID == h && v.MCPName == m && v.ToolName == t }) {
		return "", errors.New("工具授权已失效")
	}
	return c.EdgeMCPCaller.CallEdgeTool(ctx, p, h, m, t, args)
}

func (g Grants) CanApprove(p auth.Principal, empID string) bool {
	return p.Role == "admin" || p.Role == "approver" && g.Allows("approval:"+empID, p.UserID)
}

func (g Grants) CanDecide(p auth.Principal, ap *db.ApprovalRecord) bool {
	return p.UserID != ap.OriginalRequesterID && g.CanApprove(p, ap.EmployeeID) && (ap.Status != "pending" || ap.DecidedBy == "" || ap.DecidedBy == p.UserID || p.Role == "admin")
}
