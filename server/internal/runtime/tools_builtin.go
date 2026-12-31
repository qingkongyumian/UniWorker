package runtime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	"github.com/eino-contrib/jsonschema"

	"uniworker/internal/auth"
	"uniworker/internal/db"
)

// EdgeMCPToolInfo describes an online bridged MCP tool hosted on a remote zero-trust uniworker-agent.
type EdgeMCPToolInfo struct {
	RunnerID    string
	RunnerName  string
	NetworkZone string
	MCPName     string
	ToolName    string
	FullName    string
	Description string
	InputSchema map[string]any
	ReadOnly    bool
	RequireHITL bool
}

// EdgeMCPCaller invokes a remote bridged MCP tool over the encrypted reverse WSS tunnel.
type EdgeMCPCaller interface {
	ListEdgeTools(ctx context.Context, requester auth.Principal) []EdgeMCPToolInfo
	CallEdgeTool(ctx context.Context, requester auth.Principal, runnerID, mcpName, toolName string, args map[string]any) (string, error)
}

type genericTool struct {
	name        string
	desc        string
	inputSchema map[string]any
	fn          func(ctx context.Context, argsJSON string) (string, error)
}

func sanitizeLLMToolName(full string) string {
	var b strings.Builder
	b.Grow(len(full))
	for _, r := range full {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	s := b.String()
	if s == "" {
		s = "edge_tool"
	}
	if len(s) > 64 {
		sum := sha256.Sum256([]byte(full))
		s = s[:55] + "_" + hex.EncodeToString(sum[:4])
	}
	return s
}

func (g *genericTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	var params *schema.ParamsOneOf
	if len(g.inputSchema) > 0 {
		cp := make(map[string]any, len(g.inputSchema)+1)
		for k, v := range g.inputSchema {
			cp[k] = v
		}
		if _, ok := cp["type"]; !ok {
			cp["type"] = "object"
		}
		if raw, err := json.Marshal(cp); err == nil {
			var js jsonschema.Schema
			if err := json.Unmarshal(raw, &js); err == nil {
				params = schema.NewParamsOneOfByJSONSchema(&js)
			}
		}
	}
	if params == nil {
		params = schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
			"query": {Type: schema.String, Desc: "操作参数或查询内容"},
		})
	}
	return &schema.ToolInfo{
		Name:        g.name,
		Desc:        g.desc,
		ParamsOneOf: params,
	}, nil
}

func (g *genericTool) InvokableRun(ctx context.Context, argumentsInJSON string, _ ...tool.Option) (string, error) {
	return g.fn(ctx, argumentsInJSON)
}

func matchesAllowlist(emp *db.Employee, info EdgeMCPToolInfo) bool {
	if emp == nil {
		return true
	}
	if emp.NetworkZone != "" && emp.NetworkZone != "default" && info.NetworkZone != emp.NetworkZone {
		return false
	}
	if len(emp.ToolsAllowlist) == 0 {
		return false
	}
	for _, tp := range emp.ToolsAllowlist {
		n := strings.TrimSpace(tp.Name)
		if n == "*" ||
			strings.EqualFold(n, info.ToolName) ||
			strings.EqualFold(n, info.MCPName) ||
			strings.EqualFold(n, info.FullName) ||
			(strings.TrimSpace(tp.Connector) != "" && strings.EqualFold(strings.TrimSpace(tp.Connector), info.MCPName)) {
			return true
		}
		if strings.HasSuffix(n, "*") && strings.HasPrefix(strings.ToLower(info.ToolName), strings.ToLower(strings.TrimSuffix(n, "*"))) {
			return true
		}
	}
	return false
}

// ToolNamer produces the function name a model sees for one edge tool.
type ToolNamer func(ctx context.Context, info EdgeMCPToolInfo, taken map[string]bool) string

// legacyToolNamer names tools after their full grant key (host__mcp__tool) and disambiguates a
// collision with a stable hash suffix.
func legacyToolNamer(_ context.Context, info EdgeMCPToolInfo, taken map[string]bool) string {
	llmName := sanitizeLLMToolName(info.FullName)
	if taken[llmName] {
		sum := sha256.Sum256([]byte(info.FullName))
		prefix := llmName
		if len(prefix) > 55 {
			prefix = prefix[:55]
		}
		llmName = prefix + "_" + hex.EncodeToString(sum[:4])
	}
	return llmName
}

// BuildEdgeTools wraps online bridged MCP tools (e.g., customer-VPN dbx MCP on developer PC)
// as native Eino tools so ADK agents can invoke them securely over the E2EE tunnel.
func BuildEdgeTools(ctx context.Context, caller EdgeMCPCaller, emp *db.Employee, requester auth.Principal, readOnlySubagent bool) []tool.BaseTool {
	return BuildEdgeToolsNamed(ctx, caller, emp, requester, readOnlySubagent, legacyToolNamer)
}

// BuildEdgeToolsNamed is BuildEdgeTools with an explicit naming policy.
func BuildEdgeToolsNamed(ctx context.Context, caller EdgeMCPCaller, emp *db.Employee, requester auth.Principal, readOnlySubagent bool, namer ToolNamer) []tool.BaseTool {
	if caller == nil {
		return nil
	}
	list := caller.ListEdgeTools(ctx, requester)
	if len(list) == 0 {
		return nil
	}
	out := make([]tool.BaseTool, 0, len(list))
	seen := map[string]bool{}
	for _, info := range list {
		if !matchesAllowlist(emp, info) {
			continue
		}
		if readOnlySubagent && (info.RequireHITL || !info.ReadOnly) {
			continue
		}
		ti := info
		llmName := namer(ctx, ti, seen)
		seen[llmName] = true
		inner := &genericTool{
			name:        llmName,
			desc:        ti.Description,
			inputSchema: ti.InputSchema,
			fn: func(c context.Context, argsJSON string) (string, error) {
				var args map[string]any
				_ = json.Unmarshal([]byte(argsJSON), &args)
				if args == nil {
					args = map[string]any{}
				}
				return caller.CallEdgeTool(c, requester, ti.RunnerID, ti.MCPName, ti.ToolName, args)
			},
		}
		if ti.RequireHITL || !ti.ReadOnly {
			out = append(out, &HITLGuardTool{
				Inner:     inner,
				RiskLevel: "高危",
				SummaryFn: func(_ string) string {
					return fmt.Sprintf("拟经加密反向隧道调用宿主机 %s/%s 的受控工具 %s", ti.RunnerID, ti.MCPName, ti.ToolName)
				},
			})
		} else {
			out = append(out, inner)
		}
	}
	return out
}
