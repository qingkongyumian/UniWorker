package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"uniworker/internal/uwrn"
)

// Identity is the four-layer identity of one resource. Display names stay on the resource rows;
// only uid / code / handle and the scope they are unique in live here.
type Identity struct {
	Type      uwrn.Type `json:"type"`
	ID        string    `json:"id"`
	UID       string    `json:"uid"`
	Code      string    `json:"code"`
	Handle    string    `json:"handle"`
	Scope     string    `json:"scope"`
	ParentUID string    `json:"parentUid"`
	Version   string    `json:"version"`
	CreatedAt string    `json:"createdAt"`
}

// Resolution is a locator resolved to an identity.
type Resolution struct {
	Identity
	Via      string `json:"via"`      // uid | id | path | code | alias
	Retired  bool   `json:"retired"`  // resolved through a retired handle
	IDForm   string `json:"idForm"`   // uw:<ws>:<type>:<uid>
	PathForm string `json:"pathForm"` // uw://<ws>/host/<h>/agent/<h>
}

type identRow struct {
	id       string
	name     string
	code     string // 现成的人读编号（员工 badge、任务 / 执行记录 / 计划 id）；为空才按前缀生成
	parentID string // legacy id of the parent resource; "" means workspace scope
	parentT  uwrn.Type
	version  string
}

const identCols = `type,id,uid,code,handle,scope,parent_uid,version,created_at`

func scanIdentity(row interface{ Scan(...any) error }) (*Identity, error) {
	var i Identity
	var typ string
	if err := row.Scan(&typ, &i.ID, &i.UID, &i.Code, &i.Handle, &i.Scope, &i.ParentUID, &i.Version, &i.CreatedAt); err != nil {
		return nil, err
	}
	i.Type = uwrn.Type(typ)
	return &i, nil
}

// DefaultWorkspace returns the workspace code used to derive uids during backfill.
func (s *Store) DefaultWorkspace(ctx context.Context) string {
	var code string
	if err := s.queryRow(ctx, `SELECT code FROM factories ORDER BY created_at LIMIT 1`).Scan(&code); err != nil || code == "" {
		return "hz-01"
	}
	return code
}

// IdentityOf returns the identity of one legacy resource id.
func (s *Store) IdentityOf(ctx context.Context, t uwrn.Type, id string) (*Identity, error) {
	return scanIdentity(s.queryRow(ctx, `SELECT `+identCols+` FROM resource_uids WHERE type=? AND id=?`, string(t), id))
}

// IdentityByUID looks an identity up by its immutable uid.
func (s *Store) IdentityByUID(ctx context.Context, uid string) (*Identity, error) {
	return scanIdentity(s.queryRow(ctx, `SELECT `+identCols+` FROM resource_uids WHERE uid=?`, uid))
}

// IdentityByCode looks an identity up by its short code (case-insensitive).
func (s *Store) IdentityByCode(ctx context.Context, code string) (*Identity, error) {
	return scanIdentity(s.queryRow(ctx, `SELECT `+identCols+` FROM resource_uids WHERE LOWER(code)=LOWER(?)`, code))
}

func (s *Store) identityByHandle(ctx context.Context, t uwrn.Type, scope, handle string) (*Identity, bool, error) {
	i, err := scanIdentity(s.queryRow(ctx, `SELECT `+identCols+` FROM resource_uids WHERE type=? AND scope=? AND handle=?`, string(t), scope, handle))
	if err == nil {
		return i, false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, false, err
	}
	var uid string
	if err := s.queryRow(ctx, `SELECT uid FROM handle_aliases WHERE type=? AND scope=? AND handle=?`, string(t), scope, handle).Scan(&uid); err != nil {
		return nil, false, err
	}
	i, err = s.IdentityByUID(ctx, uid)
	return i, true, err
}

func (s *Store) handleTaken(ctx context.Context, t uwrn.Type, scope, handle string) bool {
	var n int
	if err := s.queryRow(ctx, `SELECT COUNT(*) FROM resource_uids WHERE type=? AND scope=? AND handle=?`, string(t), scope, handle).Scan(&n); err == nil && n > 0 {
		return true
	}
	if err := s.queryRow(ctx, `SELECT COUNT(*) FROM handle_aliases WHERE type=? AND scope=? AND handle=?`, string(t), scope, handle).Scan(&n); err == nil && n > 0 {
		return true
	}
	return false
}

// nextCodeSeq hands out the next code number for a type. Counters only grow, so a code is never reused.
func (s *Store) nextCodeSeq(ctx context.Context, t uwrn.Type) (int, error) {
	var n int
	err := s.queryRow(ctx, `SELECT next FROM code_counters WHERE type=?`, string(t)).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		if _, err := s.exec(ctx, `INSERT INTO code_counters(type,next) VALUES(?,2)`, string(t)); err != nil {
			return 0, err
		}
		return 1, nil
	}
	if err != nil {
		return 0, err
	}
	if _, err := s.exec(ctx, `UPDATE code_counters SET next=next+1 WHERE type=?`, string(t)); err != nil {
		return 0, err
	}
	return n, nil
}

func (s *Store) insertIdentity(ctx context.Context, workspace string, t uwrn.Type, r identRow) error {
	if _, err := s.IdentityOf(ctx, t, r.id); err == nil {
		return nil // already backfilled; re-running must not change anything
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	scope, parentUID := "", ""
	if r.parentT != "" {
		p, err := s.IdentityOf(ctx, r.parentT, r.parentID)
		if err != nil {
			return fmt.Errorf("identity parent %s/%s: %w", r.parentT, r.parentID, err)
		}
		scope, parentUID = p.UID, p.UID
	}
	uid := uwrn.DeriveUID(workspace, t, r.id)
	code := r.code
	if code == "" {
		if pfx := uwrn.Specs[t].CodePrefix; pfx != "" {
			n, err := s.nextCodeSeq(ctx, t)
			if err != nil {
				return err
			}
			code = fmt.Sprintf("%s-%04d", pfx, n)
		}
	}
	base := uwrn.Slugify(r.name)
	if t == uwrn.Tool && uwrn.ValidToolName(r.name) {
		// MCP 协议要求同一服务内工具名唯一，路径段直接用工具原名（规则包对 tool 用 ValidToolName）
		base = r.name
	}
	if base == "" && code != "" {
		base = strings.ToLower(code)
	}
	taken := func(h string) bool { return s.handleTaken(ctx, t, scope, h) }
	handle := uwrn.UniqueHandle(base, taken)
	if t != uwrn.Tool && !uwrn.ValidHandle(handle) {
		handle = uwrn.UniqueHandle("item", taken)
	}
	_, err := s.exec(ctx, `INSERT INTO resource_uids(type,id,uid,code,handle,scope,parent_uid,version,created_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		string(t), r.id, uid, code, handle, scope, parentUID, r.version, nowStr())
	return err
}

// BackfillIdentities gives every existing resource an identity. It is idempotent: rows that
// already have one are left untouched, so uid, code and handle never change on a later run.
func (s *Store) BackfillIdentities(ctx context.Context, workspace string) error {
	if strings.TrimSpace(workspace) == "" {
		return errors.New("workspace 不能为空")
	}

	// 父作用域在员工 / 电脑之后才能解析，所以顺序固定。
	simple := []struct {
		t     uwrn.Type
		query string
	}{
		{uwrn.Host, `SELECT id, name, '' FROM runners`},
		{uwrn.Employee, `SELECT id, name, badge FROM employees`},
		{uwrn.Member, `SELECT id, username, '' FROM users`},
		{uwrn.Rule, `SELECT id, name, '' FROM redaction_rules`},
		{uwrn.Channel, `SELECT id, name, '' FROM im_bindings`},
		{uwrn.Task, `SELECT id, title, id FROM tasks`},
		{uwrn.Run, `SELECT id, id, id FROM task_runs`},
	}
	for _, st := range simple {
		if err := s.backfillQuery(ctx, workspace, st.t, st.query); err != nil {
			return err
		}
	}
	if err := s.backfillJSON(ctx, workspace, uwrn.Project, `SELECT id, payload FROM work_items WHERE kind='project'`, "title"); err != nil {
		return err
	}
	if err := s.backfillJSON(ctx, workspace, uwrn.Plan, `SELECT id, definition FROM plans`, "title"); err != nil {
		return err
	}
	if err := s.backfillQuery(ctx, workspace, uwrn.Agent, `SELECT name, name FROM resource_profiles WHERE kind='agent'`); err != nil {
		return err
	}
	for _, builtin := range []string{"eino", "readonly"} {
		if err := s.insertIdentity(ctx, workspace, uwrn.Agent, identRow{id: builtin, name: builtin}); err != nil {
			return err
		}
	}
	if err := s.backfillQuery(ctx, workspace, uwrn.Skill, `SELECT name, name FROM resource_profiles WHERE kind='skill'`); err != nil {
		return err
	}
	if err := s.backfillQuery(ctx, workspace, uwrn.Provider, `SELECT name, name FROM resource_profiles WHERE kind='model'`); err != nil {
		return err
	}
	return s.backfillMCP(ctx, workspace)
}

func (s *Store) backfillQuery(ctx context.Context, workspace string, t uwrn.Type, query string) error {
	rows, err := s.query(ctx, query)
	if err != nil {
		return err
	}
	list := []identRow{}
	for rows.Next() {
		var r identRow
		if err := rows.Scan(&r.id, &r.name, &r.code); err != nil {
			rows.Close()
			return err
		}
		list = append(list, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, r := range list {
		if err := s.insertIdentity(ctx, workspace, t, r); err != nil {
			return err
		}
	}
	return nil
}

// backfillJSON reads the display name out of a JSON column (work_items.payload, plans.definition).
func (s *Store) backfillJSON(ctx context.Context, workspace string, t uwrn.Type, query, field string) error {
	rows, err := s.query(ctx, query)
	if err != nil {
		return err
	}
	list := []identRow{}
	for rows.Next() {
		var id, raw string
		if err := rows.Scan(&id, &raw); err != nil {
			rows.Close()
			return err
		}
		var payload map[string]any
		name := ""
		if json.Unmarshal([]byte(raw), &payload) == nil {
			if v, ok := payload[field].(string); ok {
				name = v
			}
		}
		list = append(list, identRow{id: id, name: name})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, r := range list {
		if err := s.insertIdentity(ctx, workspace, t, r); err != nil {
			return err
		}
	}
	return nil
}

// backfillMCP gives every reported MCP server an identity scoped to its host, and every tool an
// identity scoped to its MCP server.
func (s *Store) backfillMCP(ctx context.Context, workspace string) error {
	rows, err := s.query(ctx, `SELECT id, runner_id, mcp_name, tools_schema_json FROM runner_mcp_servers`)
	if err != nil {
		return err
	}
	type mcpRow struct {
		id, runnerID, name, tools string
	}
	list := []mcpRow{}
	for rows.Next() {
		var r mcpRow
		if err := rows.Scan(&r.id, &r.runnerID, &r.name, &r.tools); err != nil {
			rows.Close()
			return err
		}
		list = append(list, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, r := range list {
		if err := s.insertIdentity(ctx, workspace, uwrn.MCP, identRow{id: r.id, name: r.name, parentID: r.runnerID, parentT: uwrn.Host}); err != nil {
			return err
		}
		var tools []struct {
			Name string `json:"name"`
		}
		if json.Unmarshal([]byte(r.tools), &tools) != nil {
			continue
		}
		for _, tool := range tools {
			if tool.Name == "" {
				continue
			}
			if err := s.insertIdentity(ctx, workspace, uwrn.Tool, identRow{
				id:       r.id + "/" + tool.Name,
				name:     tool.Name,
				parentID: r.id,
				parentT:  uwrn.MCP,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

// RenameHandle moves a handle to a new value and keeps the old one as an alias, so old locators
// still resolve.
func (s *Store) RenameHandle(ctx context.Context, t uwrn.Type, id, newHandle string) error {
	if t == uwrn.Tool {
		if !uwrn.ValidToolName(newHandle) {
			return errors.New("工具名无效")
		}
	} else if !uwrn.ValidHandle(newHandle) {
		return errors.New("handle 只能由小写字母、数字和连字符组成，且不能包含 __")
	}
	cur, err := s.IdentityOf(ctx, t, id)
	if err != nil {
		return err
	}
	if cur.Handle == newHandle {
		return nil
	}
	if s.handleTaken(ctx, t, cur.Scope, newHandle) {
		return errors.New("该作用域内已有同名 handle")
	}
	if _, err := s.exec(ctx, `INSERT INTO handle_aliases(type,scope,handle,uid,retired_at) VALUES(?,?,?,?,?)`,
		string(t), cur.Scope, cur.Handle, cur.UID, nowStr()); err != nil {
		return err
	}
	_, err = s.exec(ctx, `UPDATE resource_uids SET handle=? WHERE type=? AND id=?`, newHandle, string(t), id)
	return err
}

// ResolveLocator resolves a uid, an ID-form locator, a path-form locator or a short code.
func (s *Store) ResolveLocator(ctx context.Context, workspace, loc string) (*Resolution, error) {
	loc = strings.TrimSpace(loc)
	if loc == "" {
		return nil, uwrn.ErrBadLocator
	}
	var (
		ident   *Identity
		via     string
		retired bool
		err     error
	)
	switch {
	case uwrn.ValidUID(loc):
		ident, err = s.IdentityByUID(ctx, loc)
		via = "uid"
	case strings.HasPrefix(loc, "uw:") || strings.HasPrefix(loc, "uw://"):
		ref, perr := uwrn.Parse(loc)
		if perr != nil {
			return nil, perr
		}
		if ref.UID != "" {
			ident, err = s.IdentityByUID(ctx, ref.UID)
			via = "id"
		} else {
			ident, retired, err = s.resolvePath(ctx, ref)
			via = "path"
			if retired {
				via = "alias"
			}
		}
	default:
		ident, err = s.IdentityByCode(ctx, loc)
		via = "code"
	}
	if err != nil {
		return nil, err
	}
	if ident == nil {
		return nil, sql.ErrNoRows
	}
	res := &Resolution{Identity: *ident, Via: via, Retired: retired}
	res.IDForm = uwrn.Ref{Workspace: workspace, Type: ident.Type, UID: ident.UID}.IDForm()
	res.PathForm = s.pathForm(ctx, workspace, ident)
	return res, nil
}

func (s *Store) resolvePath(ctx context.Context, ref uwrn.Ref) (*Identity, bool, error) {
	scope := ""
	var (
		cur     *Identity
		retired bool
	)
	for i, seg := range ref.Path {
		ident, alias, err := s.identityByHandle(ctx, seg.Type, scope, seg.Handle)
		if err != nil {
			return nil, false, err
		}
		if i == len(ref.Path)-1 {
			cur, retired = ident, alias
		}
		scope = ident.UID
	}
	return cur, retired, nil
}

func (s *Store) pathForm(ctx context.Context, workspace string, ident *Identity) string {
	segs := []uwrn.Seg{{Type: ident.Type, Handle: ident.Handle}}
	cur := ident
	for cur.ParentUID != "" {
		p, err := s.IdentityByUID(ctx, cur.ParentUID)
		if err != nil {
			break
		}
		segs = append([]uwrn.Seg{{Type: p.Type, Handle: p.Handle}}, segs...)
		cur = p
	}
	ref := uwrn.Ref{Workspace: workspace, Path: segs, Type: ident.Type, Version: ident.Version}
	return ref.PathForm()
}

// MCPIdentity resolves the identity of an MCP server by the host it runs on and its name.
func (s *Store) MCPIdentity(ctx context.Context, runnerID, mcpName string) (*Identity, error) {
	var id string
	if err := s.queryRow(ctx, `SELECT id FROM runner_mcp_servers WHERE runner_id=? AND mcp_name=?`, runnerID, mcpName).Scan(&id); err != nil {
		return nil, err
	}
	return s.IdentityOf(ctx, uwrn.MCP, id)
}
