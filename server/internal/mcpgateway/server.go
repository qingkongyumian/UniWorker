package mcpgateway

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"uniworker/internal/auth"
	"uniworker/internal/db"
	"uniworker/internal/runtime"
)

// NewHTTPHandler exposes the platform's 14 Silicon Employees over official MCP Streamable HTTP
// at /mcp/agent (inspired by UniEmployee/docs/guide/mcp-gateway.md), fulfilling SE-001's role
// as a backend companion for Cursor / Claude Code / internal AI assistants.
func NewHTTPHandler(store *db.Store, engine *runtime.Engine) http.Handler {
	server := mcp.NewServer(&mcp.Implementation{
		Name:    "uniworker-mcp-gateway",
		Version: "1.0.0",
	}, nil)

	type EmptyArgs struct{}
	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_employees",
		Description: "列出数字员工平台当前可用的全部数字员工",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ EmptyArgs) (*mcp.CallToolResult, any, error) {
		emps, err := store.ListEmployees(ctx)
		if err != nil {
			return nil, nil, err
		}
		summary := make([]map[string]any, 0, len(emps))
		p, ok := auth.PrincipalFromCtx(ctx)
		g, err := engine.Grants(ctx)
		if !ok || err != nil {
			return nil, nil, fmt.Errorf("unauthorized")
		}
		for _, e := range emps {
			if p.Role != "admin" && !g.Allows("employee:"+e.ID, p.UserID) {
				continue
			}
			summary = append(summary, map[string]any{
				"id": e.ID, "badge": e.Badge, "name": e.Name,
				"category": e.Category, "role": e.Role, "status": e.Status,
			})
		}
		b, _ := json.MarshalIndent(summary, "", "  ")
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}, nil, nil
	})

	type GetEmpArgs struct {
		EmployeeID string `json:"employee_id"`
	}
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_employee",
		Description: "查询指定数字员工的岗位职责、红线约束、Skills 与工具白名单",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args GetEmpArgs) (*mcp.CallToolResult, any, error) {
		p, ok := auth.PrincipalFromCtx(ctx)
		g, err := engine.Grants(ctx)
		if !ok || err != nil || p.Role != "admin" && !g.Allows("employee:"+args.EmployeeID, p.UserID) {
			return nil, nil, fmt.Errorf("unauthorized")
		}
		emp, err := store.GetEmployee(ctx, args.EmployeeID)
		if err != nil {
			return nil, nil, err
		}
		if !store.StaffActive(ctx, emp.ID) || p.Role != "admin" && !g.Allows("employee:"+emp.ID, p.UserID) {
			return nil, nil, fmt.Errorf("unauthorized")
		}
		b, _ := json.MarshalIndent(emp, "", "  ")
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}, nil, nil
	})

	type InvokeArgs struct {
		EmployeeID string `json:"employee_id"`
		Message    string `json:"message"`
	}
	mcp.AddTool(server, &mcp.Tool{
		Name:        "invoke_employee",
		Description: "向指定硅基员工委派任务单并返回状态、执行结果或审批单 ID",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args InvokeArgs) (*mcp.CallToolResult, any, error) {
		p, ok := auth.PrincipalFromCtx(ctx)
		if !ok {
			return nil, nil, fmt.Errorf("unauthorized: missing authenticated principal")
		}
		task, err := engine.StartTask(ctx, args.EmployeeID, fmt.Sprintf("[MCP] %s", args.EmployeeID), args.Message, "MCP 网关调用", p)
		if err != nil {
			return nil, nil, err
		}
		out := map[string]any{
			"taskId":       task.ID,
			"status":       task.Status,
			"checkpointId": task.CheckpointID,
			"approval":     task.Approval,
			"artifact":     task.Artifact,
		}
		b, _ := json.MarshalIndent(out, "", "  ")
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}, nil, nil
	})

	return mcp.NewStreamableHTTPHandler(func(_ *http.Request) *mcp.Server {
		return server
	}, nil)
}
