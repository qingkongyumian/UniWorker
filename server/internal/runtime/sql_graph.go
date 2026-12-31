package runtime

import (
	"context"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/compose"

	"uniworker/internal/db"
)

// SQLGraphState holds strongly-typed local state inside Eino's Pregel cyclic graph.
type SQLGraphState struct {
	Question   string           `json:"question"`
	DraftSQL   string           `json:"draft_sql"`
	SafeSQL    string           `json:"safe_sql"`
	RetryCount int              `json:"retry_count"`
	LastError  string           `json:"last_error"`
	Rows       []map[string]any `json:"rows"`
	Columns    []string         `json:"columns"`
}

// SQLGraphResult is the structured output of SE-001's cyclic self-correcting SQL graph.
type SQLGraphResult struct {
	SQL      string           `json:"sql"`
	Columns  []string         `json:"columns"`
	Rows     []map[string]any `json:"rows"`
	Attempts int              `json:"attempts"`
	OK       bool             `json:"ok"`
	Error    string           `json:"error,omitempty"`
}

// RunSelfCorrectingSQLGraph demonstrates real Eino compose.NewGraph Pregel cyclic
// execution with typed state, conditional retry loop (max 3), and VersionedJSONSerializer.
func RunSelfCorrectingSQLGraph(ctx context.Context, store *db.Store, ckpt *DBCheckPointStore, question string, initialBadSQL string) (*SQLGraphResult, error) {
	g := compose.NewGraph[string, *SQLGraphResult](
		compose.WithGenLocalState(func(_ context.Context) *SQLGraphState {
			return &SQLGraphState{Question: question}
		}),
	)

	_ = g.AddLambdaNode("generate_sql", compose.InvokableLambda(func(ctx context.Context, _ string) (string, error) {
		var draft string
		_ = compose.ProcessState(ctx, func(_ context.Context, st *SQLGraphState) error {
			if st.RetryCount == 0 && initialBadSQL != "" {
				// First attempt intentionally tests self-correction loop (e.g., bad column/SQL)
				draft = initialBadSQL
			} else {
				draft = "SELECT c.region_name AS region, ROUND(SUM(c.contract_amount)/10000.0, 2) AS signed_wan, ROUND(SUM(COALESCE(p.paid_amount,0))/10000.0, 2) AS paid_wan, ROUND(SUM(COALESCE(p.paid_amount,0))*100.0/SUM(c.contract_amount), 1) AS rate_pct FROM dwd_contract_signed c LEFT JOIN dwd_payment_receipt p ON c.contract_id = p.contract_id AND p.status = 'settled' GROUP BY c.region_name ORDER BY rate_pct DESC"
			}
			st.DraftSQL = draft
			return nil
		})
		return draft, nil
	}))

	_ = g.AddLambdaNode("ast_and_exec", compose.InvokableLambda(func(ctx context.Context, draft string) (string, error) {
		safeSQL, cols, rows, err := store.RunReadOnlySQL(ctx, draft)
		status := "ok"
		_ = compose.ProcessState(ctx, func(_ context.Context, st *SQLGraphState) error {
			if err != nil {
				st.LastError = err.Error()
				st.RetryCount++
				status = "retry"
				return nil
			}
			st.SafeSQL = safeSQL
			st.Columns = cols
			st.Rows = rows
			st.LastError = ""
			return nil
		})
		return status, nil
	}))

	_ = g.AddLambdaNode("format_report", compose.InvokableLambda(func(ctx context.Context, _ string) (*SQLGraphResult, error) {
		res := &SQLGraphResult{}
		_ = compose.ProcessState(ctx, func(_ context.Context, st *SQLGraphState) error {
			res.SQL = st.SafeSQL
			if res.SQL == "" {
				res.SQL = st.DraftSQL
			}
			res.Columns = st.Columns
			res.Rows = st.Rows
			res.Attempts = st.RetryCount + 1
			res.OK = st.LastError == ""
			res.Error = st.LastError
			return nil
		})
		return res, nil
	}))

	_ = g.AddEdge(compose.START, "generate_sql")
	_ = g.AddEdge("generate_sql", "ast_and_exec")
	_ = g.AddBranch("ast_and_exec", compose.NewGraphBranch(func(ctx context.Context, status string) (string, error) {
		if status == "ok" {
			return "format_report", nil
		}
		var retries int
		var lastErr string
		_ = compose.ProcessState(ctx, func(_ context.Context, st *SQLGraphState) error {
			retries = st.RetryCount
			lastErr = st.LastError
			return nil
		})
		// Security violations are rejected without infinite retries unless recoverable syntax error
		if retries >= 3 || strings.Contains(lastErr, "禁止") {
			return "format_report", nil
		}
		return "generate_sql", nil // cyclic retry back-edge!
	}, map[string]bool{"format_report": true, "generate_sql": true}))
	_ = g.AddEdge("format_report", compose.END)

	compileOpts := []compose.GraphCompileOption{compose.WithMaxRunSteps(12)}
	if ckpt != nil {
		compileOpts = append(compileOpts,
			compose.WithCheckPointStore(ckpt),
			compose.WithSerializer(&VersionedJSONSerializer{Version: "v1"}),
		)
	}
	runnable, err := g.Compile(ctx, compileOpts...)
	if err != nil {
		return nil, fmt.Errorf("compile sql graph: %w", err)
	}
	return runnable.Invoke(ctx, question)
}
