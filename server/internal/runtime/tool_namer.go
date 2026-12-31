package runtime

import (
	"context"

	"uniworker/internal/uwrn"
)

// handleToolNamer names tools by identity handle: <mcp>__<tool>, falling back to
// <host>__<mcp>__<tool> when that name is already taken in the set the model can see. Handles are
// the readable locator segments, so the name a model sees matches the path form in the docs.
func (e *Engine) handleToolNamer() ToolNamer {
	return func(ctx context.Context, info EdgeMCPToolInfo, taken map[string]bool) string {
		host, mcp := info.RunnerID, info.MCPName
		if ident, err := e.Store.IdentityOf(ctx, uwrn.Host, info.RunnerID); err == nil && ident.Handle != "" {
			host = ident.Handle
		}
		if ident, err := e.Store.MCPIdentity(ctx, info.RunnerID, info.MCPName); err == nil && ident.Handle != "" {
			mcp = ident.Handle
		}
		return sanitizeLLMToolName(uwrn.ToolCallName(host, mcp, info.ToolName, taken))
	}
}
