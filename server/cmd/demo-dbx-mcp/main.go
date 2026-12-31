package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	_ "modernc.org/sqlite"
)

// demo-dbx-mcp simulates a local developer's stdio database MCP server (like dbx MCP)
// sitting behind a customer VPN. It uses the official MCP Go SDK over stdio and serves
// a real SQLite database containing sample orders & customer PII contacts so end-to-end
// encryption, on-demand spawning, local SQL AST blocking, and local PII redaction can be verified.
func main() {
	dbPath := flag.String("db", "", "Path to SQLite customer database (defaults to temp file)")
	flag.Parse()

	path := *dbPath
	if path == "" {
		path = filepath.Join(os.TempDir(), "uniworker-demo-customer-dbx.sqlite")
	}
	db, err := openAndSeed(path)
	if err != nil {
		log.Fatalf("init demo dbx sqlite: %v", err)
	}
	defer db.Close()

	srv := mcp.NewServer(&mcp.Implementation{
		Name:    "demo-dbx-mcp",
		Version: "1.0.0",
	}, nil)

	type EmptyArgs struct{}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_tables",
		Description: "列出客户内网数据库中的业务表（经本机 VPN 访问）",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ EmptyArgs) (*mcp.CallToolResult, any, error) {
		rows, err := db.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type='table' ORDER BY name`)
		if err != nil {
			return nil, nil, err
		}
		defer rows.Close()
		var tables []string
		for rows.Next() {
			var t string
			if err := rows.Scan(&t); err == nil {
				tables = append(tables, t)
			}
		}
		b, _ := json.Marshal(map[string]any{"database": filepath.Base(path), "tables": tables})
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}, nil, nil
	})

	type DescribeArgs struct {
		Table string `json:"table"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "describe_table",
		Description: "查看指定表结构字段定义",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args DescribeArgs) (*mcp.CallToolResult, any, error) {
		if args.Table != "cust_orders" && args.Table != "cust_contacts" {
			return nil, nil, fmt.Errorf("unknown table: %s", args.Table)
		}
		rows, err := db.QueryContext(ctx, fmt.Sprintf("PRAGMA table_info(%s)", args.Table))
		if err != nil {
			return nil, nil, err
		}
		defer rows.Close()
		var cols []map[string]any
		for rows.Next() {
			var cid int
			var name, ctype string
			var notnull, pk int
			var dflt sql.NullString
			if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err == nil {
				cols = append(cols, map[string]any{"name": name, "type": ctype, "pk": pk == 1})
			}
		}
		b, _ := json.Marshal(map[string]any{"table": args.Table, "columns": cols})
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}, nil, nil
	})

	type QueryArgs struct {
		SQL string `json:"sql"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "query_sql",
		Description: "在客户数据库中执行 SQL 查询（注意：依赖 uniworker-agent 本地 SQL 只读 AST 与 PII 脱敏防护）",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args QueryArgs) (*mcp.CallToolResult, any, error) {
		rows, err := db.QueryContext(ctx, args.SQL)
		if err != nil {
			return nil, nil, err
		}
		defer rows.Close()
		cols, err := rows.Columns()
		if err != nil {
			return nil, nil, err
		}
		var out []map[string]any
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				return nil, nil, err
			}
			item := make(map[string]any, len(cols))
			for i, c := range cols {
				if raw, ok := vals[i].([]byte); ok {
					item[c] = string(raw)
				} else {
					item[c] = vals[i]
				}
			}
			out = append(out, item)
		}
		b, _ := json.Marshal(map[string]any{"columns": cols, "rowCount": len(out), "rows": out})
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}, nil, nil
	})

	if err := srv.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		log.Fatalf("demo-dbx-mcp stdio run failed: %v", err)
	}
}

func openAndSeed(path string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	ddl := `
CREATE TABLE IF NOT EXISTS cust_orders (
	order_id TEXT PRIMARY KEY,
	customer_name TEXT NOT NULL,
	region TEXT NOT NULL,
	amount_wan REAL NOT NULL,
	status TEXT NOT NULL,
	created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS cust_contacts (
	contact_id TEXT PRIMARY KEY,
	customer_name TEXT NOT NULL,
	contact_person TEXT NOT NULL,
	mobile TEXT NOT NULL,
	id_card TEXT NOT NULL,
	email TEXT NOT NULL
);`
	if _, err := db.Exec(ddl); err != nil {
		_ = db.Close()
		return nil, err
	}
	var cnt int
	_ = db.QueryRow(`SELECT COUNT(*) FROM cust_orders`).Scan(&cnt)
	if cnt == 0 {
		_, _ = db.Exec(`
INSERT INTO cust_orders VALUES
 ('ORD-2026-01', '华东医院集团', '华东', 186.5, 'paid', '2026-11-12'),
 ('ORD-2026-02', '华南制造科技', '华南', 92.0, 'pending', '2026-12-03'),
 ('ORD-2026-03', '华北能源股份', '华北', 240.0, 'paid', '2026-12-18');
INSERT INTO cust_contacts VALUES
 ('C-01', '华东医院集团', '张明', '13812345678', '31010119880512431X', 'zhangm@example.org'),
 ('C-02', '华南制造科技', '李华', '13987654321', '440301199103224522', 'lihua@example.org');`)
	}
	return db, nil
}
