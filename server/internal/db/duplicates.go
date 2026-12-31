package db

import (
	"context"
	"encoding/json"
	"strings"

	"uniworker/internal/uwrn"
)

// DuplicateGroup is a set of resources that share a display name inside one scope.
type DuplicateGroup struct {
	Type    uwrn.Type `json:"type"`
	Scope   string    `json:"scope"`
	Name    string    `json:"name"`
	Level   string    `json:"level"` // warn | block
	Members []string  `json:"members"`
}

type dupRow struct {
	scope, name, id, handle string
}

// DuplicateGroups lists name collisions that the identity rules care about. Types whose names may
// repeat freely are skipped; "warn" types are reported so the UI can show the handle that
// disambiguates them, "unique" types are reported as violations.
func (s *Store) DuplicateGroups(ctx context.Context) ([]DuplicateGroup, error) {
	out := []DuplicateGroup{}
	sources := []struct {
		t     uwrn.Type
		query string
	}{
		{uwrn.Host, `SELECT '', r.name, r.id, COALESCE(u.handle,'') FROM runners r LEFT JOIN resource_uids u ON u.type='host' AND u.id=r.id`},
		{uwrn.Employee, `SELECT '', e.name, e.id, COALESCE(u.handle,'') FROM employees e LEFT JOIN resource_uids u ON u.type='employee' AND u.id=e.id WHERE e.id NOT IN (SELECT id FROM employee_archives)`},
		{uwrn.Agent, `SELECT '', p.name, p.name, COALESCE(u.handle,'') FROM resource_profiles p LEFT JOIN resource_uids u ON u.type='agent' AND u.id=p.name WHERE p.kind='agent' AND p.archived_at=''`},
		{uwrn.Skill, `SELECT '', p.name, p.name, COALESCE(u.handle,'') FROM resource_profiles p LEFT JOIN resource_uids u ON u.type='skill' AND u.id=p.name WHERE p.kind='skill' AND p.archived_at=''`},
		{uwrn.Provider, `SELECT '', p.name, p.name, COALESCE(u.handle,'') FROM resource_profiles p LEFT JOIN resource_uids u ON u.type='provider' AND u.id=p.name WHERE p.kind='model' AND p.archived_at=''`},
		{uwrn.Channel, `SELECT '', b.name, b.id, COALESCE(u.handle,'') FROM im_bindings b LEFT JOIN resource_uids u ON u.type='channel' AND u.id=b.id WHERE b.archived_at=''`},
		{uwrn.Member, `SELECT '', m.username, m.id, COALESCE(u.handle,'') FROM users m LEFT JOIN resource_uids u ON u.type='member' AND u.id=m.id`},
		{uwrn.Rule, `SELECT '', r.name, r.id, COALESCE(u.handle,'') FROM redaction_rules r LEFT JOIN resource_uids u ON u.type='rule' AND u.id=r.id`},
		{uwrn.MCP, `SELECT m.runner_id, m.mcp_name, m.id, COALESCE(u.handle,'') FROM runner_mcp_servers m LEFT JOIN resource_uids u ON u.type='mcp' AND u.id=m.id`},
	}
	for _, src := range sources {
		rows, err := s.query(ctx, src.query)
		if err != nil {
			return nil, err
		}
		list := []dupRow{}
		for rows.Next() {
			var r dupRow
			if err := rows.Scan(&r.scope, &r.name, &r.id, &r.handle); err != nil {
				rows.Close()
				return nil, err
			}
			list = append(list, r)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		out = append(out, groupDuplicates(src.t, list)...)
	}

	// 项目名在 work_items.payload 里，SQL 层无法跨驱动取 JSON 字段，改为在 Go 里解析
	rows, err := s.query(ctx, `SELECT w.id, w.payload, COALESCE(u.handle,'') FROM work_items w LEFT JOIN resource_uids u ON u.type='project' AND u.id=w.id WHERE w.kind='project'`)
	if err != nil {
		return nil, err
	}
	list := []dupRow{}
	for rows.Next() {
		var id, raw, handle string
		if err := rows.Scan(&id, &raw, &handle); err != nil {
			rows.Close()
			return nil, err
		}
		var payload map[string]any
		name := ""
		if json.Unmarshal([]byte(raw), &payload) == nil {
			if v, ok := payload["title"].(string); ok {
				name = v
			}
		}
		list = append(list, dupRow{name: name, id: id, handle: handle})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out = append(out, groupDuplicates(uwrn.Project, list)...)
	return out, nil
}

func groupDuplicates(t uwrn.Type, rows []dupRow) []DuplicateGroup {
	rule := uwrn.Specs[t].Name
	if rule == uwrn.NameFree {
		return nil
	}
	level := "warn"
	if rule == uwrn.NameUnique {
		level = "block"
	}
	byKey := map[string][]string{}
	order := []string{}
	names := map[string]string{}
	scopes := map[string]string{}
	for _, r := range rows {
		name := strings.TrimSpace(r.name)
		if name == "" {
			continue
		}
		key := r.scope + "\x00" + strings.ToLower(name)
		if _, ok := byKey[key]; !ok {
			order = append(order, key)
			names[key] = name
			scopes[key] = r.scope
		}
		member := r.id
		if r.handle != "" {
			member = r.handle
		}
		byKey[key] = append(byKey[key], member)
	}
	out := []DuplicateGroup{}
	for _, key := range order {
		if len(byKey[key]) < 2 {
			continue
		}
		out = append(out, DuplicateGroup{Type: t, Scope: scopes[key], Name: names[key], Level: level, Members: byKey[key]})
	}
	return out
}
