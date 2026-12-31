package db

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"uniworker/internal/guard"
)

// Factory represents an isolated factory tenant workspace.
type Factory struct {
	ID            string         `json:"id"`
	Code          string         `json:"code"`
	Name          string         `json:"name"`
	Region        string         `json:"region"`
	Color         string         `json:"color"`
	Status        string         `json:"status"` // active | onboarding
	ClonedFrom    string         `json:"clonedFrom"`
	ModelURL      string         `json:"modelUrl"`
	ModelName     string         `json:"modelName"`
	ModelReady    bool           `json:"modelReady"`
	Checklist     map[string]any `json:"checklist,omitempty"`
	EmployeeCount int            `json:"employeeCount"`
	HostCount     int            `json:"hostCount"`
	BotCount      int            `json:"botCount"`
	MemberCount   int            `json:"memberCount"`
	CreatedAt     string         `json:"createdAt"`
}

// FactoryMember links a user account to a factory workspace with role & IM mapping state.
type FactoryMember struct {
	FactoryID   string `json:"factoryId"`
	UserID      string `json:"userId"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Role        string `json:"role"`
	Dept        string `json:"dept"`
	IMBound     string `json:"imBound"`
	Status      string `json:"status"`
}

// BlueprintPackage represents a sanitized cross-factory .uwpkg export.
type BlueprintPackage struct {
	SchemaVersion string                `json:"schemaVersion"`
	ExportedAt    string                `json:"exportedAt"`
	SourceFactory string                `json:"sourceFactory"`
	SourceCode    string                `json:"sourceCode"`
	Employees     []Employee            `json:"employees"`
	RedactionRule []guard.RedactionRule `json:"redactionRules"`
	StrippedItems []string              `json:"strippedItems"`
}

func (s *Store) SeedFactories(ctx context.Context) error {
	var cnt int
	_ = s.queryRow(ctx, `SELECT COUNT(*) FROM factories`).Scan(&cnt)
	if cnt == 0 {
		now := nowStr()
		_, _ = s.exec(ctx, `INSERT INTO factories (id, code, name, region, color, status, cloned_from, model_url, model_name, model_ready, checklist_json, blueprint_json, created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			"hz-01", "HZ-01", "示例一厂", "华东", "#0c3b4c", "active", "", "https://api.deepseek.com", "deepseek-chat", 1, "", "", now)
		_, _ = s.exec(ctx, `INSERT INTO factories (id, code, name, region, color, status, cloned_from, model_url, model_name, model_ready, checklist_json, blueprint_json, created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			"sz-02", "SZ-02", "示例二厂", "华东", "#2563eb", "onboarding", "示例一厂 (HZ-01)", "", "", 0, `{"host":false,"model":false,"im":false}`, "", now)
	}
	var mcnt int
	_ = s.queryRow(ctx, `SELECT COUNT(*) FROM factory_members`).Scan(&mcnt)
	if mcnt == 0 {
		now := nowStr()
		members := []struct{ fid, uid, role, dept, im string }{
			{"hz-01", "u-admin", "工厂管理员", "架构组", "飞书 / 钉钉已映射"},
			{"hz-01", "u-luming", "审批人", "法务合规", "飞书已映射"},
			{"hz-01", "u-majie", "审批人", "DevOps", "飞书已映射"},
			{"hz-01", "u-gaoyuan", "审批人", "运维组", "飞书已映射"},
			{"hz-01", "u-songjia", "共创者", "销售部", "飞书已映射"},
			{"hz-01", "u-yeqing", "审批人", "经营分析", "飞书已映射"},
			{"sz-02", "u-admin", "工厂管理员", "总部", "飞书已映射"},
		}
		for _, m := range members {
			_, _ = s.exec(ctx, `INSERT INTO factory_members (factory_id, user_id, role, dept, im_bound, created_at) VALUES (?,?,?,?,?,?)`,
				m.fid, m.uid, m.role, m.dept, m.im, now)
		}
	}
	return nil
}

func (s *Store) ListFactories(ctx context.Context) ([]Factory, error) {
	rows, err := s.query(ctx, `SELECT id, code, name, region, color, status, cloned_from, model_url, model_name, model_ready, checklist_json, created_at FROM factories ORDER BY created_at ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Factory, 0, 4)
	for rows.Next() {
		var f Factory
		var mr int
		var cj string
		if err := rows.Scan(&f.ID, &f.Code, &f.Name, &f.Region, &f.Color, &f.Status, &f.ClonedFrom, &f.ModelURL, &f.ModelName, &mr, &cj, &f.CreatedAt); err != nil {
			return nil, err
		}
		f.ModelReady = mr == 1
		if strings.TrimSpace(cj) != "" {
			_ = json.Unmarshal([]byte(cj), &f.Checklist)
		}
		out = append(out, f)
	}
	for i := range out {
		if out[i].ID == "hz-01" {
			_ = s.queryRow(ctx, `SELECT COUNT(*) FROM employees`).Scan(&out[i].EmployeeCount)
			_ = s.queryRow(ctx, `SELECT COUNT(*) FROM runners WHERE status != 'revoked'`).Scan(&out[i].HostCount)
			_ = s.queryRow(ctx, `SELECT COUNT(*) FROM im_bindings`).Scan(&out[i].BotCount)
		} else {
			out[i].EmployeeCount = 0
			out[i].HostCount = 0
			out[i].BotCount = 0
		}
		_ = s.queryRow(ctx, `SELECT COUNT(*) FROM factory_members WHERE factory_id = ?`, out[i].ID).Scan(&out[i].MemberCount)
	}
	return out, rows.Err()
}

func (s *Store) CloneFactory(ctx context.Context, srcID, code, name, region, color, ownerUserID string) (*Factory, error) {
	if strings.TrimSpace(name) == "" {
		return nil, fmt.Errorf("factory name required")
	}
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" {
		code = fmt.Sprintf("FC-%02d", time.Now().Unix()%90+10)
	}
	if region == "" {
		region = "华东"
	}
	if color == "" {
		color = "#6d4fc4"
	}
	var srcName, srcCode string
	_ = s.queryRow(ctx, `SELECT name, code FROM factories WHERE id = ?`, srcID).Scan(&srcName, &srcCode)
	if srcName == "" {
		srcName, srcCode = "示例一厂", "HZ-01"
	}
	id := strings.ToLower(strings.ReplaceAll(code, " ", "-"))
	now := nowStr()
	bp, _ := s.ExportFactoryBlueprint(ctx, srcID)
	bpJSON := mustJSON(bp)
	_, err := s.exec(ctx, `INSERT INTO factories (id, code, name, region, color, status, cloned_from, model_url, model_name, model_ready, checklist_json, blueprint_json, created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		id, code, name, region, color, "onboarding", fmt.Sprintf("%s (%s)", srcName, srcCode), "", "", 0, `{"host":false,"model":false,"im":false}`, bpJSON, now)
	if err != nil {
		return nil, err
	}
	if ownerUserID == "" {
		ownerUserID = "u-admin"
	}
	_, _ = s.exec(ctx, `INSERT INTO factory_members (factory_id, user_id, role, dept, im_bound, created_at) VALUES (?,?,?,?,?,?)`,
		id, ownerUserID, "工厂管理员", "总部", "已映射", now)
	return &Factory{
		ID: id, Code: code, Name: name, Region: region, Color: color, Status: "onboarding",
		ClonedFrom:    fmt.Sprintf("%s (%s)", srcName, srcCode),
		Checklist:     map[string]any{"host": false, "model": false, "im": false},
		EmployeeCount: len(bp.Employees), HostCount: 0, BotCount: 0, MemberCount: 1, CreatedAt: now,
	}, nil
}

func (s *Store) UpdateFactoryModel(ctx context.Context, factoryID, modelURL, modelName string) error {
	ready := 0
	if strings.TrimSpace(modelName) != "" {
		ready = 1
	}
	var cj string
	_ = s.queryRow(ctx, `SELECT checklist_json FROM factories WHERE id = ?`, factoryID).Scan(&cj)
	chk := map[string]any{}
	if cj != "" {
		_ = json.Unmarshal([]byte(cj), &chk)
		chk["model"] = ready == 1
		cj = mustJSON(chk)
	}
	_, err := s.exec(ctx, `UPDATE factories SET model_url = ?, model_name = ?, model_ready = ?, checklist_json = ? WHERE id = ?`,
		modelURL, modelName, ready, cj, factoryID)
	return err
}

func (s *Store) ExportFactoryBlueprint(ctx context.Context, factoryID string) (*BlueprintPackage, error) {
	var name, code string
	_ = s.queryRow(ctx, `SELECT name, code FROM factories WHERE id = ?`, factoryID).Scan(&name, &code)
	if name == "" {
		name, code = "示例一厂", "HZ-01"
	}
	emps, err := s.ListEmployees(ctx)
	if err != nil {
		return nil, err
	}
	for i := range emps {
		emps[i].UsedTokens = 0
		emps[i].PauseReason = ""
		emps[i].TasksCompleted = 0
	}
	rules, _ := s.ListRedactionRules(ctx)
	for i := range rules {
		rules[i].HitsToday = 0
	}
	return &BlueprintPackage{
		SchemaVersion: "uwpkg/v1",
		ExportedAt:    nowStr(),
		SourceFactory: name,
		SourceCode:    code,
		Employees:     emps,
		RedactionRule: rules,
		StrippedItems: []string{
			"LLM API Key 与数据库连接字符串",
			"宿主机 Ed25519 设备私钥与隧道身份",
			"飞书 / 钉钉 / 企微网关及专属机器人凭证",
			"历史任务记录、Checkpoint 断点与审批审计",
		},
	}, nil
}

func (s *Store) ListUsers(ctx context.Context, factoryID string) ([]FactoryMember, error) {
	rows, err := s.query(ctx, `SELECT u.id, u.username, u.display_name, u.role, COALESCE(fm.dept, u.dept), COALESCE(fm.im_bound, '待映射'), u.status
		FROM users u
		LEFT JOIN factory_members fm ON fm.user_id = u.id AND fm.factory_id = ?
		ORDER BY u.id ASC`, factoryID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]FactoryMember, 0, 16)
	for rows.Next() {
		var m FactoryMember
		m.FactoryID = factoryID
		if err := rows.Scan(&m.UserID, &m.Username, &m.DisplayName, &m.Role, &m.Dept, &m.IMBound, &m.Status); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) ToggleRedactionRule(ctx context.Context, id string) (*guard.RedactionRule, error) {
	_, err := s.exec(ctx, `UPDATE redaction_rules SET enabled = CASE WHEN enabled = 1 THEN 0 ELSE 1 END WHERE id = ?`, id)
	if err != nil {
		return nil, err
	}
	var r guard.RedactionRule
	var en int
	err = s.queryRow(ctx, `SELECT id, name, pattern, replacement, enabled, hits_today FROM redaction_rules WHERE id = ?`, id).
		Scan(&r.ID, &r.Name, &r.Pattern, &r.Replacement, &en, &r.HitsToday)
	if err != nil {
		return nil, err
	}
	r.Enabled = en == 1
	return &r, nil
}

func (s *Store) CreateIMBinding(ctx context.Context, b IMBinding, secret string) (*IMBinding, error) {
	var encErr error
	secret, encErr = s.encryptSecret(secret)
	if encErr != nil {
		return nil, encErr
	}
	if b.ID == "" {
		b.ID = "im-" + b.Channel + "-" + fmt.Sprintf("%d", time.Now().UnixNano()%100000)
	}
	if b.Status == "" {
		b.Status = "connected"
	}
	if b.RouteMode == "" {
		b.RouteMode = "per_employee"
	}
	now := nowStr()
	_, err := s.exec(ctx, `INSERT INTO im_bindings (id, channel, name, app_or_bot_id, external_tenant_key, secret_ref, route_mode, default_employee_id, enabled, status, last_event_at, messages_received, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		b.ID, b.Channel, b.Name, b.AppOrBotID, b.ExternalTenantKey, secret, b.RouteMode, b.DefaultEmployeeID, boolToInt(b.Enabled), b.Status, "", 0, now)
	if err != nil {
		return nil, err
	}
	b.SecretConfigured = secret != ""
	b.UpdatedAt = now
	return &b, nil
}

// SetIMBindingArchived archives or restores a binding. Archived bindings keep their id, secret and
// history, so a restore brings the bot back exactly as it was.
func (s *Store) SetIMBindingArchived(ctx context.Context, id string, archived bool) error {
	at, cond := "", "archived_at<>''"
	if archived {
		at, cond = nowStr(), "archived_at=''"
	}
	res, err := s.exec(ctx, `UPDATE im_bindings SET archived_at = ?, updated_at = ? WHERE id = ? AND `+cond, at, nowStr(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return nil
	}
	var exists int
	if err := s.queryRow(ctx, "SELECT COUNT(*) FROM im_bindings WHERE id=?", id).Scan(&exists); err != nil || exists == 0 {
		return fmt.Errorf("绑定不存在")
	}
	return nil // already in the requested state
}

func (s *Store) MarkApprovalReturnedOrDelegated(ctx context.Context, id, newStatus, note, actor, expected string) error {
	now := nowStr()
	res, err := s.exec(ctx, `UPDATE approvals SET status = ?, decision_note = ?, decided_by = ?, decided_at = ? WHERE id = ? AND status='pending' AND decided_by=?`,
		newStatus, note, actor, now, id, expected)
	if err == nil {
		if n, _ := res.RowsAffected(); n != 1 {
			return fmt.Errorf("审批已处理")
		}
	}
	return err
}
