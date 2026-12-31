package runtime

import (
	"context"
	"fmt"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"

	"uniworker/internal/auth"
)

// ApprovalInterruptInfo mirrors Eino's official ReviewEditInfo pattern
// (see eino-examples/adk/common/tool/review_edit_wrapper.go) with enterprise metadata.
type ApprovalInterruptInfo struct {
	ToolName            string              `json:"toolName"`
	RiskLevel           string              `json:"riskLevel"`
	Summary             string              `json:"summary"`
	ArgumentsInJSON     string              `json:"argumentsInJSON"`
	OriginalRequesterID string              `json:"originalRequesterId"`
	ReviewResult        *ApprovalEditResult `json:"reviewResult,omitempty"`
}

type ApprovalEditResult struct {
	Approved              bool    `json:"approved"`
	EditedArgumentsInJSON *string `json:"editedArgumentsInJSON,omitempty"`
	Disapproved           bool    `json:"disapproved"`
	DisapproveReason      *string `json:"disapproveReason,omitempty"`
}

func (a *ApprovalInterruptInfo) String() string {
	return fmt.Sprintf("高危工具 %s 待人工审批（原发起人 %s）: %s", a.ToolName, a.OriginalRequesterID, a.Summary)
}

func init() {
	schema.RegisterName[*ApprovalInterruptInfo]("uniworker_approval_interrupt")
	schema.RegisterName[*ApprovalEditResult]("uniworker_approval_edit_result")
}

// HITLGuardTool wraps any high-risk InvokableTool so Eino MUST pause via
// tool.StatefulInterrupt before execution and only proceed upon explicit resume.
type HITLGuardTool struct {
	Inner     tool.InvokableTool
	RiskLevel string
	SummaryFn func(argsJSON string) string
}

var _ tool.InvokableTool = (*HITLGuardTool)(nil)

func (h *HITLGuardTool) Info(ctx context.Context) (*schema.ToolInfo, error) {
	return h.Inner.Info(ctx)
}

func (h *HITLGuardTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	// Subagents are strictly forbidden from executing write/HITL tools.
	if auth.IsSubagentReadOnly(ctx) {
		return "", fmt.Errorf("安全拦截：子代理强制只读，禁止调用写操作工具")
	}

	toolInfo, err := h.Inner.Info(ctx)
	if err != nil {
		return "", err
	}

	reqID := "u-admin"
	if orig, ok := auth.OriginalRequesterFromCtx(ctx); ok {
		reqID = orig.UserID
	}

	risk := h.RiskLevel
	if risk == "" {
		risk = "高危"
	}
	summary := fmt.Sprintf("拟执行受控写操作 %s，等待人工确认", toolInfo.Name)
	if h.SummaryFn != nil {
		summary = h.SummaryFn(argumentsInJSON)
	}

	wasInterrupted, _, storedArgs := tool.GetInterruptState[string](ctx)
	if !wasInterrupted {
		return "", tool.StatefulInterrupt(ctx, &ApprovalInterruptInfo{
			ToolName:            toolInfo.Name,
			RiskLevel:           risk,
			Summary:             summary,
			ArgumentsInJSON:     argumentsInJSON,
			OriginalRequesterID: reqID,
		}, argumentsInJSON)
	}

	isResumeTarget, hasData, data := tool.GetResumeContext[*ApprovalInterruptInfo](ctx)
	if !isResumeTarget {
		return "", tool.StatefulInterrupt(ctx, &ApprovalInterruptInfo{
			ToolName:            toolInfo.Name,
			RiskLevel:           risk,
			Summary:             summary,
			ArgumentsInJSON:     storedArgs,
			OriginalRequesterID: reqID,
		}, storedArgs)
	}
	if !hasData || data == nil || data.ReviewResult == nil {
		return "", fmt.Errorf("工具 %s 恢复时缺少审批决策数据", toolInfo.Name)
	}

	res := data.ReviewResult
	if res.Disapproved {
		reason := "审批人已驳回"
		if res.DisapproveReason != nil && *res.DisapproveReason != "" {
			reason = *res.DisapproveReason
		}
		return fmt.Sprintf(`{"status":"disapproved","tool":"%s","reason":"%s"}`, toolInfo.Name, reason), nil
	}

	finalArgs := storedArgs
	if res.EditedArgumentsInJSON != nil && *res.EditedArgumentsInJSON != "" {
		finalArgs = *res.EditedArgumentsInJSON
	}
	return h.Inner.InvokableRun(ctx, finalArgs, opts...)
}
