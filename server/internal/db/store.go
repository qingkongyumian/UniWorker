package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"

	"uniworker/internal/auth"
	"uniworker/internal/guard"
)

// Store provides unified persistence over SQLite WAL (zero-CGO default) or PostgreSQL 17.
type Store struct {
	Driver string // "sqlite" | "postgres"
	DB     *sql.DB
	mu     sync.Mutex // serializes SQLite write transactions cleanly

	secretKey []byte // AES-256 key protecting secrets in app_settings (see secrets.go)
}

// Open initializes the database, applies schema migrations, and returns a Store.
func Open(driver, dsn string) (*Store, error) {
	driver = strings.ToLower(strings.TrimSpace(driver))
	if driver == "" {
		driver = "sqlite"
	}
	var sqlDriver string
	switch driver {
	case "sqlite":
		sqlDriver = "sqlite"
		if dsn != ":memory:" && !strings.HasPrefix(dsn, "file:") {
			if err := os.MkdirAll(filepath.Dir(dsn), 0o755); err != nil {
				return nil, fmt.Errorf("mkdir db dir: %w", err)
			}
			if !strings.Contains(dsn, "?") {
				dsn += "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(ON)"
			}
		}
	case "postgres", "postgresql":
		driver = "postgres"
		sqlDriver = "pgx"
	default:
		return nil, fmt.Errorf("unsupported db driver: %s", driver)
	}

	d, err := sql.Open(sqlDriver, dsn)
	if err != nil {
		return nil, err
	}
	if driver == "sqlite" {
		d.SetMaxOpenConns(1)
	} else {
		d.SetMaxOpenConns(16)
		d.SetMaxIdleConns(4)
	}
	if err := d.Ping(); err != nil {
		_ = d.Close()
		return nil, fmt.Errorf("ping %s: %w", driver, err)
	}

	st := &Store{Driver: driver, DB: d}
	if err := st.migrate(); err != nil {
		_ = d.Close()
		return nil, err
	}
	return st, nil
}

func (s *Store) Close() error {
	return s.DB.Close()
}

func (s *Store) q(query string) string {
	if s.Driver != "postgres" {
		return query
	}
	var b strings.Builder
	n := 1
	for i := 0; i < len(query); i++ {
		if query[i] == '?' {
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(n))
			n++
		} else {
			b.WriteByte(query[i])
		}
	}
	return b.String()
}

func (s *Store) exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	if s.Driver == "sqlite" {
		s.mu.Lock()
		defer s.mu.Unlock()
	}
	return s.DB.ExecContext(ctx, s.q(query), args...)
}

func (s *Store) queryRow(ctx context.Context, query string, args ...any) *sql.Row {
	return s.DB.QueryRowContext(ctx, s.q(query), args...)
}

func (s *Store) query(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return s.DB.QueryContext(ctx, s.q(query), args...)
}

func (s *Store) migrate() error {
	ddl := coreSchemaSQL
	if s.Driver == "postgres" {
		ddl = strings.ReplaceAll(ddl, "BLOB", "BYTEA")
	}
	for _, stmt := range strings.Split(ddl, ";") {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}
		if _, err := s.DB.Exec(stmt); err != nil {
			return fmt.Errorf("migrate stmt failed (%s): %w", firstLine(stmt), err)
		}
	}
	// Idempotent column migrations for existing deployments (e.g. pre-M4 uniworker.db)
	runnerCols := []string{
		"public_key TEXT NOT NULL DEFAULT ''",
		"key_fingerprint TEXT NOT NULL DEFAULT ''",
		"os_arch TEXT NOT NULL DEFAULT ''",
		"agent_version TEXT NOT NULL DEFAULT ''",
		"visibility TEXT NOT NULL DEFAULT 'owner_only'",
		"shared_with_json TEXT NOT NULL DEFAULT '[]'",
		"max_concurrent_tasks INTEGER NOT NULL DEFAULT 2",
		"e2ee_enabled INTEGER NOT NULL DEFAULT 0",
		"health_state TEXT NOT NULL DEFAULT 'offline'",
		"lease_expires_at TEXT NOT NULL DEFAULT ''",
		"local_ui_url TEXT NOT NULL DEFAULT ''",
	}
	for _, colDef := range runnerCols {
		colName := strings.Fields(colDef)[0]
		if s.Driver == "postgres" {
			_, _ = s.DB.Exec(fmt.Sprintf("ALTER TABLE runners ADD COLUMN IF NOT EXISTS %s", colDef))
		} else {
			if _, err := s.DB.Exec(fmt.Sprintf("ALTER TABLE runners ADD COLUMN %s", colDef)); err != nil {
				if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") && !strings.Contains(strings.ToLower(err.Error()), colName) {
					return fmt.Errorf("alter runners add %s: %w", colName, err)
				}
			}
		}
	}
	// Archived resources stay restorable: plans, IM bindings and imported profiles carry archived_at.
	for _, tbl := range []string{"plans", "im_bindings", "resource_profiles", "im_user_identities"} {
		colDef := "archived_at TEXT NOT NULL DEFAULT ''"
		if s.Driver == "postgres" {
			_, _ = s.DB.Exec(fmt.Sprintf("ALTER TABLE %s ADD COLUMN IF NOT EXISTS %s", tbl, colDef))
		} else if _, err := s.DB.Exec(fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s", tbl, colDef)); err != nil {
			if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
				return fmt.Errorf("alter %s add archived_at: %w", tbl, err)
			}
		}
	}
	// RBAC 数据范围需要任务所属项目；值由 BackfillRBAC 从 work_items.payload.tasks[] 回填。
	if s.Driver == "postgres" {
		_, _ = s.DB.Exec("ALTER TABLE tasks ADD COLUMN IF NOT EXISTS project_id TEXT NOT NULL DEFAULT ''")
	} else if _, err := s.DB.Exec("ALTER TABLE tasks ADD COLUMN project_id TEXT NOT NULL DEFAULT ''"); err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") && !strings.Contains(strings.ToLower(err.Error()), "project_id") {
			return fmt.Errorf("alter tasks add project_id: %w", err)
		}
	}
	// Identity landing: audit rows carry the immutable uid of the resource they describe.
	if s.Driver == "postgres" {
		_, _ = s.DB.Exec("ALTER TABLE audit_logs ADD COLUMN IF NOT EXISTS resource_uid TEXT NOT NULL DEFAULT ''")
	} else if _, err := s.DB.Exec("ALTER TABLE audit_logs ADD COLUMN resource_uid TEXT NOT NULL DEFAULT ''"); err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") && !strings.Contains(strings.ToLower(err.Error()), "resource_uid") {
			return fmt.Errorf("alter audit_logs add resource_uid: %w", err)
		}
	}
	// Idempotent column migration for users.token_invalid_before (session invalidation on password change)
	if s.Driver == "postgres" {
		_, _ = s.DB.Exec("ALTER TABLE users ADD COLUMN IF NOT EXISTS token_invalid_before BIGINT NOT NULL DEFAULT 0")
	} else {
		if _, err := s.DB.Exec("ALTER TABLE users ADD COLUMN token_invalid_before BIGINT NOT NULL DEFAULT 0"); err != nil {
			if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") && !strings.Contains(strings.ToLower(err.Error()), "token_invalid_before") {
				return fmt.Errorf("alter users add token_invalid_before: %w", err)
			}
		}
	}
	return nil
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i > 0 {
		return s[:i]
	}
	return s
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ================= Users & Auth =================

func (s *Store) GetUserByUsername(ctx context.Context, username string) (*UserRecord, error) {
	var u UserRecord
	err := s.queryRow(ctx, `SELECT id, username, display_name, role, dept, password_hash, status FROM users WHERE username = ?`, username).
		Scan(&u.ID, &u.Username, &u.DisplayName, &u.Role, &u.Dept, &u.PasswordHash, &u.Status)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *Store) GetUserByID(ctx context.Context, id string) (*UserRecord, error) {
	var u UserRecord
	err := s.queryRow(ctx, `SELECT id, username, display_name, role, dept, password_hash, status FROM users WHERE id = ?`, id).
		Scan(&u.ID, &u.Username, &u.DisplayName, &u.Role, &u.Dept, &u.PasswordHash, &u.Status)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *Store) SetUserStatus(ctx context.Context, id, status string) error {
	_, err := s.exec(ctx, `UPDATE users SET status = ? WHERE id = ?`, status, id)
	return err
}

func (s *Store) UpdateUserPassword(ctx context.Context, userID, newHash string) error {
	_, err := s.exec(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, newHash, userID)
	return err
}

func (s *Store) RevokeToken(ctx context.Context, jti, userID string, expiresAt int64) error {
	if strings.TrimSpace(jti) == "" {
		return nil
	}
	if s.Driver == "postgres" {
		_, err := s.exec(ctx, `INSERT INTO revoked_tokens (jti, user_id, expires_at, revoked_at) VALUES (?,?,?,?) ON CONFLICT (jti) DO NOTHING`,
			jti, userID, expiresAt, nowStr())
		if err != nil {
			return err
		}
	} else {
		_, err := s.exec(ctx, `INSERT OR IGNORE INTO revoked_tokens (jti, user_id, expires_at, revoked_at) VALUES (?,?,?,?)`,
			jti, userID, expiresAt, nowStr())
		if err != nil {
			return err
		}
	}
	_, _ = s.exec(ctx, `DELETE FROM revoked_tokens WHERE expires_at > 0 AND expires_at < ?`, time.Now().Unix())
	return nil
}

func (s *Store) IsTokenRevoked(ctx context.Context, jti string) (bool, error) {
	if strings.TrimSpace(jti) == "" {
		return false, nil
	}
	var found string
	err := s.queryRow(ctx, `SELECT jti FROM revoked_tokens WHERE jti = ?`, jti).Scan(&found)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return found != "", nil
}

func (s *Store) InvalidateUserSessions(ctx context.Context, userID string, invalidBeforeMs int64) error {
	_, err := s.exec(ctx, `UPDATE users SET token_invalid_before = ? WHERE id = ?`, invalidBeforeMs, userID)
	return err
}

// ValidateTokenState checks the server-side revocation blacklist and per-user session invalidation timestamp.
func (s *Store) ValidateTokenState(ctx context.Context, jti, userID string, issuedAtMs int64) error {
	if jti != "" {
		revoked, err := s.IsTokenRevoked(ctx, jti)
		if err != nil {
			return err
		}
		if revoked {
			return errors.New("登录令牌已注销")
		}
	}
	var status string
	var invalidBefore int64
	err := s.queryRow(ctx, `SELECT status, token_invalid_before FROM users WHERE id = ?`, userID).Scan(&status, &invalidBefore)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	if status != "active" {
		return errors.New("账号已停用")
	}
	if invalidBefore > 0 && issuedAtMs < invalidBefore {
		return errors.New("密码或权限已变更，请重新登录")
	}
	return nil
}

// BackupSQLite creates an online consistent SQLite snapshot using VACUUM INTO and prunes old snapshots.
func (s *Store) BackupSQLite(ctx context.Context, destDir string, retainCount int) (string, error) {
	if s.Driver != "sqlite" {
		return "", errors.New("online VACUUM INTO backup applies to sqlite driver; use pg_dump for postgres")
	}
	if strings.TrimSpace(destDir) == "" {
		destDir = "./data/backups"
	}
	if retainCount <= 0 {
		retainCount = 14
	}
	if err := os.MkdirAll(destDir, 0o700); err != nil {
		return "", err
	}
	name := fmt.Sprintf("uniworker-%s.db", time.Now().Format("20060102-150405.000"))
	fullPath := filepath.Join(destDir, name)
	escaped := strings.ReplaceAll(fullPath, "'", "''")

	s.mu.Lock()
	_, err := s.DB.ExecContext(ctx, fmt.Sprintf("VACUUM INTO '%s'", escaped))
	s.mu.Unlock()
	if err != nil {
		return "", fmt.Errorf("sqlite VACUUM INTO failed: %w", err)
	}
	_ = os.Chmod(fullPath, 0o600)

	// Retain latest N snapshots
	entries, err := os.ReadDir(destDir)
	if err == nil {
		var snaps []string
		for _, e := range entries {
			if !e.IsDir() && strings.HasPrefix(e.Name(), "uniworker-") && strings.HasSuffix(e.Name(), ".db") {
				snaps = append(snaps, e.Name())
			}
		}
		sort.Strings(snaps)
		for len(snaps) > retainCount {
			_ = os.Remove(filepath.Join(destDir, snaps[0]))
			snaps = snaps[1:]
		}
	}
	return fullPath, nil
}

// ListBackups returns metadata for local SQLite backup files sorted newest first.
func (s *Store) ListBackups(destDir string) ([]map[string]any, error) {
	entries, err := os.ReadDir(destDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []map[string]any{}, nil
		}
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "uniworker-") && strings.HasSuffix(e.Name(), ".db") {
			names = append(names, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	out := make([]map[string]any, 0, len(names))
	for _, n := range names {
		fi, err := os.Stat(filepath.Join(destDir, n))
		if err != nil {
			continue
		}
		out = append(out, map[string]any{
			"name":      n,
			"sizeBytes": fi.Size(),
			"createdAt": fi.ModTime().Format("2006-01-02 15:04:05"),
		})
	}
	return out, nil
}

// EnsureUserByExternalIdentity finds an active user by username or auto-provisions a least-privilege user.
func (s *Store) EnsureUserByExternalIdentity(ctx context.Context, username, displayName, dept, provider, extID string) (*UserRecord, error) {
	if u, err := s.GetUserByUsername(ctx, username); err == nil {
		return u, nil
	}
	uid := "u-ext-" + uuid.NewString()[:8]
	_, err := s.exec(ctx, `INSERT INTO users (id, username, display_name, role, dept, password_hash, status, token_invalid_before, created_at) VALUES (?,?,?,?,?,?,?,?,?)`,
		uid, username, displayName, "user", dept, "!locked-sso-only", "active", 0, nowStr())
	if err != nil {
		return nil, err
	}
	if s.Driver == "postgres" {
		_, _ = s.exec(ctx, `INSERT INTO im_user_identities (id, user_id, channel, external_account_scope, external_user_id, display_name_cache, created_at) VALUES (?,?,?,?,?,?,?) ON CONFLICT DO NOTHING`,
			"iuid-"+uuid.NewString()[:8], uid, provider, "oidc", extID, displayName, nowStr())
	} else {
		_, _ = s.exec(ctx, `INSERT OR IGNORE INTO im_user_identities (id, user_id, channel, external_account_scope, external_user_id, display_name_cache, created_at) VALUES (?,?,?,?,?,?,?)`,
			"iuid-"+uuid.NewString()[:8], uid, provider, "oidc", extID, displayName, nowStr())
	}
	_, _ = s.exec(ctx, `INSERT INTO factory_members (factory_id, user_id, role, dept, im_bound, created_at) VALUES (?,?,?,?,?,?)`,
		"hz-01", uid, "业务成员", dept, provider+":已绑定", nowStr())
	return s.GetUserByID(ctx, uid)
}

// SyncStrictAuthPasswords rotates u-admin to adminPassword (if provided) and locks out
// the default demo password ("uniworker123") on all other accounts in strict/public mode.
func (s *Store) SyncStrictAuthPasswords(ctx context.Context, authStrict, seedDemoPasswords bool, adminPassword string) error {
	if pw := strings.TrimSpace(adminPassword); pw != "" {
		hash, err := auth.HashPassword(pw)
		if err != nil {
			return err
		}
		if err := s.UpdateUserPassword(ctx, "u-admin", hash); err != nil {
			return err
		}
	}
	if authStrict && !seedDemoPasswords {
		rows, err := s.query(ctx, `SELECT id, password_hash FROM users WHERE id != 'u-admin'`)
		if err != nil {
			return err
		}
		type pair struct{ id, hash string }
		var targets []pair
		for rows.Next() {
			var p pair
			if err := rows.Scan(&p.id, &p.hash); err == nil {
				targets = append(targets, p)
			}
		}
		_ = rows.Close()
		for _, p := range targets {
			if p.hash != "!locked-sso-only" && auth.CheckPassword(p.hash, "uniworker123") {
				if err := s.UpdateUserPassword(ctx, p.id, "!locked-sso-only"); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (s *Store) EnsureDemoUser(ctx context.Context, id, username, display, role, dept, rawPW string) error {
	hash, err := auth.HashPassword(rawPW)
	if err != nil {
		return err
	}
	var existing string
	if err := s.queryRow(ctx, `SELECT id FROM users WHERE id = ?`, id).Scan(&existing); err == nil {
		return nil
	}
	_, err = s.exec(ctx, `INSERT INTO users (id, username, display_name, role, dept, password_hash, status, created_at) VALUES (?,?,?,?,?,?,?,?)`,
		id, username, display, role, dept, hash, "active", nowStr())
	return err
}

// ================= Employees & Revisions =================

func (s *Store) ListEmployees(ctx context.Context) ([]Employee, error) {
	rows, err := s.query(ctx, `SELECT id, badge, name, category, role, archetype, template, execution_mode, network_zone, icon, color, duty, status, supervisor, co_creator, model, eino_mode, active_revision_id, active_revision_ver, monthly_token_limit, used_tokens, spend_month, pause_reason, closed_loop_rate, human_intervention_rate, avg_duration_sec, tasks_completed, guardrails_json, skills_json, tools_allowlist_json, knowledge_buckets_json, routines_json, sample_prompt, yaml_spec, updated_at FROM employees WHERE id NOT IN (SELECT id FROM employee_archives) ORDER BY badge ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Employee, 0, 16)
	for rows.Next() {
		e, err := scanEmployee(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	for i := range out {
		revs, _ := s.ListRevisions(ctx, out[i].ID)
		out[i].Revisions = revs
	}
	return out, rows.Err()
}

func (s *Store) GetEmployee(ctx context.Context, id string) (*Employee, error) {
	row := s.queryRow(ctx, `SELECT id, badge, name, category, role, archetype, template, execution_mode, network_zone, icon, color, duty, status, supervisor, co_creator, model, eino_mode, active_revision_id, active_revision_ver, monthly_token_limit, used_tokens, spend_month, pause_reason, closed_loop_rate, human_intervention_rate, avg_duration_sec, tasks_completed, guardrails_json, skills_json, tools_allowlist_json, knowledge_buckets_json, routines_json, sample_prompt, yaml_spec, updated_at FROM employees WHERE id = ? OR badge = ?`, id, id)
	e, err := scanEmployee(row)
	if err != nil {
		return nil, err
	}
	e.Revisions, _ = s.ListRevisions(ctx, e.ID)
	return &e, nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanEmployee(r scanner) (Employee, error) {
	var e Employee
	var gJSON, sJSON, tJSON, kJSON, rJSON string
	err := r.Scan(
		&e.ID, &e.Badge, &e.Name, &e.Category, &e.Role, &e.Archetype, &e.Template,
		&e.ExecutionMode, &e.NetworkZone, &e.Icon, &e.Color, &e.Duty, &e.Status,
		&e.Supervisor, &e.CoCreator, &e.Model, &e.EinoMode, &e.ActiveRevisionID,
		&e.ActiveRevisionVer, &e.BudgetTokens, &e.UsedTokens, &e.SpendMonth,
		&e.PauseReason, &e.ClosedLoopRate, &e.HumanInterventionRate, &e.AvgDurationSec,
		&e.TasksCompleted, &gJSON, &sJSON, &tJSON, &kJSON, &rJSON, &e.SamplePrompt,
		&e.YAMLSpec, &e.UpdatedAt,
	)
	if err != nil {
		return e, err
	}
	_ = json.Unmarshal([]byte(gJSON), &e.Guardrails)
	_ = json.Unmarshal([]byte(sJSON), &e.Skills)
	_ = json.Unmarshal([]byte(tJSON), &e.ToolsAllowlist)
	_ = json.Unmarshal([]byte(kJSON), &e.KnowledgeBuckets)
	_ = json.Unmarshal([]byte(rJSON), &e.Routines)
	if e.Guardrails == nil {
		e.Guardrails = []string{}
	}
	if e.Skills == nil {
		e.Skills = []SkillRef{}
	}
	if e.ToolsAllowlist == nil {
		e.ToolsAllowlist = []ToolPolicy{}
	}
	if e.KnowledgeBuckets == nil {
		e.KnowledgeBuckets = []string{}
	}
	if e.Routines == nil {
		e.Routines = []RoutineSpec{}
	}
	return e, nil
}

func (s *Store) UpsertEmployee(ctx context.Context, e Employee) error {
	if e.SpendMonth == "" {
		e.SpendMonth = time.Now().Format("2006-01")
	}
	if e.UpdatedAt == "" {
		e.UpdatedAt = nowStr()
	}
	var exists string
	err := s.queryRow(ctx, `SELECT id FROM employees WHERE id = ?`, e.ID).Scan(&exists)
	if err == nil {
		_, err = s.exec(ctx, `UPDATE employees SET name=?, category=?, role=?, archetype=?, template=?, execution_mode=?, network_zone=?, icon=?, color=?, duty=?, status=?, supervisor=?, co_creator=?, model=?, eino_mode=?, active_revision_id=?, active_revision_ver=?, monthly_token_limit=?, pause_reason=?, guardrails_json=?, skills_json=?, tools_allowlist_json=?, knowledge_buckets_json=?, routines_json=?, sample_prompt=?, yaml_spec=?, updated_at=? WHERE id=?`,
			e.Name, e.Category, e.Role, e.Archetype, e.Template, e.ExecutionMode, e.NetworkZone,
			e.Icon, e.Color, e.Duty, e.Status, e.Supervisor, e.CoCreator, e.Model, e.EinoMode,
			e.ActiveRevisionID, e.ActiveRevisionVer, e.BudgetTokens, e.PauseReason,
			mustJSON(e.Guardrails), mustJSON(e.Skills), mustJSON(e.ToolsAllowlist),
			mustJSON(e.KnowledgeBuckets), mustJSON(e.Routines), e.SamplePrompt, e.YAMLSpec, e.UpdatedAt, e.ID)
		return err
	}
	_, err = s.exec(ctx, `INSERT INTO employees (id, badge, name, category, role, archetype, template, execution_mode, network_zone, icon, color, duty, status, supervisor, co_creator, model, eino_mode, active_revision_id, active_revision_ver, monthly_token_limit, used_tokens, spend_month, pause_reason, closed_loop_rate, human_intervention_rate, avg_duration_sec, tasks_completed, guardrails_json, skills_json, tools_allowlist_json, knowledge_buckets_json, routines_json, sample_prompt, yaml_spec, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		e.ID, e.Badge, e.Name, e.Category, e.Role, e.Archetype, e.Template, e.ExecutionMode,
		e.NetworkZone, e.Icon, e.Color, e.Duty, e.Status, e.Supervisor, e.CoCreator, e.Model,
		e.EinoMode, e.ActiveRevisionID, e.ActiveRevisionVer, e.BudgetTokens, e.UsedTokens,
		e.SpendMonth, e.PauseReason, e.ClosedLoopRate, e.HumanInterventionRate, e.AvgDurationSec,
		e.TasksCompleted, mustJSON(e.Guardrails), mustJSON(e.Skills), mustJSON(e.ToolsAllowlist),
		mustJSON(e.KnowledgeBuckets), mustJSON(e.Routines), e.SamplePrompt, e.YAMLSpec, e.UpdatedAt)
	return err
}

func (s *Store) ListRevisions(ctx context.Context, empID string) ([]RevisionRecord, error) {
	rows, err := s.query(ctx, `SELECT id, employee_id, ver, yaml_spec, author, note, created_at FROM employee_revisions WHERE employee_id = ? ORDER BY created_at DESC, id DESC`, empID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]RevisionRecord, 0)
	for rows.Next() {
		var r RevisionRecord
		if err := rows.Scan(&r.ID, &r.EmployeeID, &r.Ver, &r.YAMLSpec, &r.Author, &r.Note, &r.Date); err != nil {
			return nil, err
		}
		if len(r.Date) > 10 {
			r.Date = r.Date[:10]
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) CreateRevision(ctx context.Context, empID, yamlSpec, author, note, ver string) (*RevisionRecord, error) {
	revs, _ := s.ListRevisions(ctx, empID)
	if ver == "" {
		if len(revs) == 0 {
			ver = "v1.0"
		} else {
			ver = bumpMinor(revs[0].Ver)
		}
	}
	rec := RevisionRecord{
		ID:         "rev-" + uuid.NewString()[:8],
		EmployeeID: empID,
		Ver:        ver,
		YAMLSpec:   yamlSpec,
		Author:     author,
		Note:       note,
		Date:       nowStr(),
	}
	_, err := s.exec(ctx, `INSERT INTO employee_revisions (id, employee_id, ver, yaml_spec, author, note, created_at) VALUES (?,?,?,?,?,?,?)`,
		rec.ID, rec.EmployeeID, rec.Ver, rec.YAMLSpec, rec.Author, rec.Note, rec.Date)
	if err != nil {
		return nil, err
	}
	_, err = s.exec(ctx, `UPDATE employees SET active_revision_id=?, active_revision_ver=?, yaml_spec=?, updated_at=? WHERE id=?`,
		rec.ID, rec.Ver, rec.YAMLSpec, rec.Date, empID)
	rec.Date = rec.Date[:10]
	return &rec, err
}

func bumpMinor(ver string) string {
	ver = strings.TrimPrefix(strings.TrimSpace(ver), "v")
	parts := strings.Split(ver, ".")
	if len(parts) == 2 {
		maj, err1 := strconv.Atoi(parts[0])
		min, err2 := strconv.Atoi(parts[1])
		if err1 == nil && err2 == nil {
			return fmt.Sprintf("v%d.%d", maj, min+1)
		}
	}
	return "v1." + strconv.FormatInt(time.Now().Unix()%100, 10)
}

func (s *Store) AddEmployeeTokens(ctx context.Context, empID string, tokens int64, completed bool) error {
	if completed {
		_, err := s.exec(ctx, `UPDATE employees SET used_tokens = used_tokens + ?, tasks_completed = tasks_completed + 1, updated_at = ? WHERE id = ?`, tokens, nowStr(), empID)
		if err != nil {
			return err
		}
	} else {
		_, err := s.exec(ctx, `UPDATE employees SET used_tokens = used_tokens + ?, updated_at = ? WHERE id = ?`, tokens, nowStr(), empID)
		if err != nil {
			return err
		}
	}
	// Monthly budget 100% circuit breaker
	_, err := s.exec(ctx, `UPDATE employees SET pause_reason = 'budget_exceeded' WHERE id = ? AND monthly_token_limit > 0 AND used_tokens >= monthly_token_limit`, empID)
	return err
}

func (s *Store) NextEmployeeBadge(ctx context.Context) (string, string, error) {
	var cnt int
	_ = s.queryRow(ctx, `SELECT COUNT(*) FROM employees`).Scan(&cnt)
	n := cnt + 1
	return fmt.Sprintf("se-%03d", n), fmt.Sprintf("SE-%03d", n), nil
}

// ================= Tasks, Runs, Traces, Artifacts =================

func (s *Store) CreateTask(ctx context.Context, t Task) (*Task, error) {
	if t.ID == "" {
		t.ID = s.nextTaskID(ctx)
	}
	now := shortNow()
	if t.CreatedAt == "" {
		t.CreatedAt = now
	}
	t.UpdatedAt = now
	_, err := s.exec(ctx, `INSERT INTO tasks (id, employee_id, revision_id, revision_ver, execution_mode, network_zone, runner_id, title, prompt, status, priority, trigger_source, requester_id, requester_name, requester_role, checkpoint_id, duration_sec, total_tokens, created_at, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		t.ID, t.EmployeeID, t.RevisionID, t.RevisionVer, t.ExecutionMode, t.NetworkZone, t.RunnerID,
		t.Title, t.Prompt, t.Status, t.Priority, t.Trigger, t.RequesterID, t.Requester, t.RequesterRole,
		t.CheckpointID, t.DurationSec, t.TokensUsed, t.CreatedAt, t.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (s *Store) nextTaskID(ctx context.Context) string {
	return "TW-" + uuid.NewString()[:12]
}

func (s *Store) UpdateTaskStatus(ctx context.Context, taskID, status, checkpointID string, tokensDelta int64, durationSec float64) error {
	_, err := s.exec(ctx, `UPDATE tasks SET status=?, checkpoint_id=CASE WHEN ?<>'' THEN ? ELSE checkpoint_id END, total_tokens=total_tokens+?, duration_sec=CASE WHEN ?>0 THEN ? ELSE duration_sec END, updated_at=? WHERE id=?`,
		status, checkpointID, checkpointID, tokensDelta, durationSec, durationSec, shortNow(), taskID)
	return err
}

const taskSummarySelect = `SELECT id, employee_id, revision_id, revision_ver, execution_mode, network_zone, runner_id, title, prompt, status, priority, trigger_source, requester_id, requester_name, requester_role, checkpoint_id, duration_sec, total_tokens, created_at, updated_at, COALESCE((SELECT substr(body,1,300) FROM task_messages WHERE task_id=tasks.id ORDER BY seq DESC LIMIT 1),''), EXISTS(SELECT 1 FROM task_messages m WHERE m.task_id=tasks.id AND m.speaker<>'user' AND m.seq>COALESCE((SELECT seq FROM inbox_reads WHERE task_id=tasks.id AND user_id=?),0)) FROM tasks`

func (s *Store) taskSummariesWhere(ctx context.Context, actor auth.Principal, where string, args []any) ([]Task, error) {
	q := taskSummarySelect
	if where != "" {
		q += " WHERE " + where
	}
	q += " ORDER BY updated_at DESC,created_at DESC,id DESC"
	rows, err := s.query(ctx, q, append([]any{actor.UserID}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Task, 0, 20)
	for rows.Next() {
		var t Task
		if err := rows.Scan(&t.ID, &t.EmployeeID, &t.RevisionID, &t.RevisionVer, &t.ExecutionMode, &t.NetworkZone, &t.RunnerID, &t.Title, &t.Prompt, &t.Status, &t.Priority, &t.Trigger, &t.RequesterID, &t.Requester, &t.RequesterRole, &t.CheckpointID, &t.DurationSec, &t.TokensUsed, &t.CreatedAt, &t.UpdatedAt, &t.Preview, &t.Unread); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return out, nil
}

// TaskSummaries keeps the pre-role behaviour: admins see everything, everyone else sees their own.
func (s *Store) TaskSummaries(ctx context.Context, actor auth.Principal) ([]Task, error) {
	return s.taskSummariesWhere(ctx, actor, "(?='admin' OR requester_id=?)", []any{actor.Role, actor.UserID})
}

// TaskSummariesScoped applies a data scope. Unlike TaskSummaries it can widen access (department,
// named projects) as well as narrow it, which is what a role with a broader scope is for.
func (s *Store) TaskSummariesScoped(ctx context.Context, actor auth.Principal, sc Scope) ([]Task, error) {
	if sc.All {
		return s.taskSummariesWhere(ctx, actor, "", nil)
	}
	parts := []string{}
	args := []any{}
	if sc.Own {
		parts = append(parts, "requester_id=?")
		args = append(args, actor.UserID)
	}
	if sc.Dept != "" {
		parts = append(parts, "requester_id IN (SELECT id FROM users WHERE dept=?)")
		args = append(args, sc.Dept)
	}
	if len(sc.Projects) > 0 {
		parts = append(parts, "project_id IN ("+strings.TrimSuffix(strings.Repeat("?,", len(sc.Projects)), ",")+")")
		for _, p := range sc.Projects {
			args = append(args, p)
		}
	}
	if len(parts) == 0 {
		return []Task{}, nil
	}
	return s.taskSummariesWhere(ctx, actor, strings.Join(parts, " OR "), args)
}

func (s *Store) ListTasks(ctx context.Context) ([]Task, error) {
	out, err := s.TaskSummaries(ctx, auth.Principal{Role: "admin"})
	if err != nil {
		return nil, err
	}
	for i := range out {
		s.hydrateTask(ctx, &out[i])
	}
	return out, nil
}
func (s *Store) GetTask(ctx context.Context, id string) (*Task, error) {
	var t Task
	err := s.queryRow(ctx, `SELECT id, employee_id, revision_id, revision_ver, execution_mode, network_zone, runner_id, title, prompt, status, priority, trigger_source, requester_id, requester_name, requester_role, checkpoint_id, duration_sec, total_tokens, created_at, updated_at FROM tasks WHERE id = ?`, id).
		Scan(&t.ID, &t.EmployeeID, &t.RevisionID, &t.RevisionVer, &t.ExecutionMode, &t.NetworkZone, &t.RunnerID, &t.Title, &t.Prompt, &t.Status, &t.Priority, &t.Trigger, &t.RequesterID, &t.Requester, &t.RequesterRole, &t.CheckpointID, &t.DurationSec, &t.TokensUsed, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return nil, err
	}
	s.hydrateTask(ctx, &t)
	return &t, nil
}

func (s *Store) hydrateTask(ctx context.Context, t *Task) {
	steps, _ := s.ListTraceEvents(ctx, t.ID)
	t.Steps = steps
	if ap, err := s.GetLatestApprovalByTask(ctx, t.ID); err == nil && ap != nil {
		t.Approval = ap
	}
	if art, err := s.GetLatestArtifactByTask(ctx, t.ID); err == nil && art != nil {
		t.Artifact = art
	}
}

func (s *Store) CreateRun(ctx context.Context, r TaskRun) error {
	_, err := s.exec(ctx, `INSERT INTO task_runs (id, task_id, employee_id, revision_ver, checkpoint_id, attempt, status, model, prompt_tokens, completion_tokens, cost_cents, error_msg, started_at, finished_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		r.ID, r.TaskID, r.EmployeeID, r.RevisionVer, r.CheckpointID, r.Attempt, r.Status, r.Model, r.PromptTokens, r.CompletionTokens, r.CostCents, r.ErrorMsg, r.StartedAt, r.FinishedAt)
	return err
}

func (s *Store) FinishRun(ctx context.Context, runID, status, errMsg string, pTok, cTok, costCents int64) error {
	_, err := s.exec(ctx, `UPDATE task_runs SET status=?, error_msg=?, prompt_tokens=prompt_tokens+?, completion_tokens=completion_tokens+?, cost_cents=cost_cents+?, finished_at=? WHERE id=?`,
		status, errMsg, pTok, cTok, costCents, nowStr(), runID)
	return err
}

func (s *Store) AppendTraceEvent(ctx context.Context, ev TraceEvent) error {
	if ev.ID == "" {
		ev.ID = "ev-" + uuid.NewString()[:10]
	}
	if ev.CreatedAt == "" {
		ev.CreatedAt = nowStr()
	}
	if ev.Seq == 0 {
		var maxSeq int
		_ = s.queryRow(ctx, `SELECT COALESCE(MAX(seq), 0) FROM trace_events WHERE task_id = ?`, ev.TaskID).Scan(&maxSeq)
		ev.Seq = maxSeq + 1
	}
	_, err := s.exec(ctx, `INSERT INTO trace_events (id, run_id, task_id, seq, step_name, kind, latency_ms, tokens, detail, io_json, created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
		ev.ID, ev.RunID, ev.TaskID, ev.Seq, ev.Name, ev.Kind, ev.LatencyMs, ev.Tokens, ev.Detail, ev.IO, ev.CreatedAt)
	return err
}

func (s *Store) ListTraceEvents(ctx context.Context, taskID string) ([]TraceEvent, error) {
	rows, err := s.query(ctx, `SELECT id, run_id, task_id, seq, step_name, kind, latency_ms, tokens, detail, io_json, created_at FROM trace_events WHERE task_id = ? ORDER BY seq ASC`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TraceEvent, 0)
	for rows.Next() {
		var e TraceEvent
		if err := rows.Scan(&e.ID, &e.RunID, &e.TaskID, &e.Seq, &e.Name, &e.Kind, &e.LatencyMs, &e.Tokens, &e.Detail, &e.IO, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) UpsertArtifact(ctx context.Context, a ArtifactRecord) (*ArtifactRecord, error) {
	return s.appendArtifact(ctx, a, "")
}

func (s *Store) appendArtifact(ctx context.Context, a ArtifactRecord, base string) (*ArtifactRecord, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	// Serialize publishers per task, including the first version.
	result, err := tx.ExecContext(ctx, s.q("UPDATE tasks SET status=status WHERE id=?"), a.TaskID)
	if err != nil {
		return nil, err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return nil, sql.ErrNoRows
	}
	var latest string
	var ver int
	err = tx.QueryRowContext(ctx, s.q("SELECT id,version FROM artifacts WHERE task_id=? ORDER BY version DESC LIMIT 1"), a.TaskID).Scan(&latest, &ver)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if base != "" && latest != base {
		return nil, errors.New("产物已更新，请刷新后重新编辑")
	}
	if a.ID == "" {
		a.ID = "art-" + uuid.NewString()
	}
	a.Version = ver + 1
	if a.CreatedAt == "" {
		a.CreatedAt = nowStr()
	}
	if a.UpdatedBy == "" {
		a.UpdatedBy = "system"
	}
	_, err = tx.ExecContext(ctx, s.q(`INSERT INTO artifacts (id, task_id, employee_id, type, title, payload_json, version, updated_by, created_at) VALUES (?,?,?,?,?,?,?,?,?)`),
		a.ID, a.TaskID, a.EmployeeID, a.Type, a.Title, mustJSON(a.Payload), a.Version, a.UpdatedBy, a.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &a, tx.Commit()
}

func (s *Store) UpdateArtifactPayload(ctx context.Context, id string, title string, payload map[string]any, updatedBy string) (*ArtifactRecord, error) {
	var a ArtifactRecord
	err := s.queryRow(ctx, `SELECT id, task_id, employee_id, type, title, version FROM artifacts WHERE id = ?`, id).
		Scan(&a.ID, &a.TaskID, &a.EmployeeID, &a.Type, &a.Title, &a.Version)
	if err != nil {
		return nil, err
	}
	if title != "" {
		a.Title = title
	}
	a.Payload = payload
	a.ID = ""
	a.UpdatedBy = updatedBy
	return s.appendArtifact(ctx, a, id)
}

func (s *Store) PreviousArtifact(ctx context.Context, task string, before int) (*ArtifactRecord, error) {
	var a ArtifactRecord
	var payload string
	err := s.queryRow(ctx, "SELECT id,task_id,employee_id,type,title,payload_json,version,updated_by,created_at FROM artifacts WHERE task_id=? AND version<? ORDER BY version DESC LIMIT 1", task, before).Scan(&a.ID, &a.TaskID, &a.EmployeeID, &a.Type, &a.Title, &payload, &a.Version, &a.UpdatedBy, &a.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &a, json.Unmarshal([]byte(payload), &a.Payload)
}

func (s *Store) GetLatestArtifactByTask(ctx context.Context, taskID string) (*ArtifactRecord, error) {
	var a ArtifactRecord
	var pJSON string
	err := s.queryRow(ctx, `SELECT id, task_id, employee_id, type, title, payload_json, version, updated_by, created_at FROM artifacts WHERE task_id = ? ORDER BY version DESC LIMIT 1`, taskID).
		Scan(&a.ID, &a.TaskID, &a.EmployeeID, &a.Type, &a.Title, &pJSON, &a.Version, &a.UpdatedBy, &a.CreatedAt)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(pJSON), &a.Payload)
	return &a, nil
}

// ================= Approvals (CAS atomic decision + TTL) =================

func (s *Store) CreateApproval(ctx context.Context, a ApprovalRecord, ttlSec int, pendingLimit int) (*ApprovalRecord, error) {
	if pendingLimit <= 0 {
		pendingLimit = 100
	}
	var pendingCnt int
	_ = s.queryRow(ctx, `SELECT COUNT(*) FROM approvals WHERE status = 'pending'`).Scan(&pendingCnt)
	if pendingCnt >= pendingLimit {
		return nil, errors.New("审批队列已达上限，请先处理已有待审单")
	}
	if a.ID == "" {
		var total int
		_ = s.queryRow(ctx, `SELECT COUNT(*) FROM approvals`).Scan(&total)
		a.ID = fmt.Sprintf("AP-%d", 8801+total)
	}
	if a.Status == "" {
		a.Status = "pending"
	}
	now := time.Now()
	a.CreatedAt = now.Format("2006-01-02 15:04:05")
	if ttlSec <= 0 {
		ttlSec = 86400
	}
	a.ExpiresAt = now.Add(time.Duration(ttlSec) * time.Second).Format("2006-01-02 15:04:05")
	a.TTLMin = ttlSec / 60
	_, err := s.exec(ctx, `INSERT INTO approvals (id, task_id, run_id, employee_id, checkpoint_id, interrupt_id, original_requester_id, original_requester_name, requester_role, tool_name, risk_level, summary, redacted_args_json, edited_args_json, status, decision_note, decided_by, decided_at, expires_at, created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		a.ID, a.TaskID, a.RunID, a.EmployeeID, a.CheckpointID, a.InterruptID, a.OriginalRequesterID, a.OriginalRequester, a.RequesterRole, a.Tool, a.Risk, a.Summary, a.Args, a.EditedArgs, a.Status, a.DecisionNote, a.DecidedBy, a.DecidedAt, a.ExpiresAt, a.CreatedAt)
	return &a, err
}

func (s *Store) GetApproval(ctx context.Context, id string) (*ApprovalRecord, error) {
	row := s.queryRow(ctx, `SELECT a.id, a.task_id, a.run_id, a.employee_id, COALESCE(t.title,''), a.checkpoint_id, a.interrupt_id, a.original_requester_id, a.original_requester_name, a.requester_role, a.tool_name, a.risk_level, a.summary, a.redacted_args_json, a.edited_args_json, a.status, a.decision_note, a.decided_by, a.decided_at, a.expires_at, a.created_at FROM approvals a LEFT JOIN tasks t ON a.task_id = t.id WHERE a.id = ?`, id)
	return scanApproval(row)
}

func (s *Store) GetLatestApprovalByTask(ctx context.Context, taskID string) (*ApprovalRecord, error) {
	row := s.queryRow(ctx, `SELECT a.id, a.task_id, a.run_id, a.employee_id, '', a.checkpoint_id, a.interrupt_id, a.original_requester_id, a.original_requester_name, a.requester_role, a.tool_name, a.risk_level, a.summary, a.redacted_args_json, a.edited_args_json, a.status, a.decision_note, a.decided_by, a.decided_at, a.expires_at, a.created_at FROM approvals a WHERE a.task_id = ? ORDER BY a.created_at DESC LIMIT 1`, taskID)
	return scanApproval(row)
}

func (s *Store) ListApprovals(ctx context.Context) ([]ApprovalRecord, error) {
	rows, err := s.query(ctx, `SELECT a.id, a.task_id, a.run_id, a.employee_id, COALESCE(t.title,''), a.checkpoint_id, a.interrupt_id, a.original_requester_id, a.original_requester_name, a.requester_role, a.tool_name, a.risk_level, a.summary, a.redacted_args_json, a.edited_args_json, a.status, a.decision_note, a.decided_by, a.decided_at, a.expires_at, a.created_at FROM approvals a LEFT JOIN tasks t ON a.task_id = t.id ORDER BY CASE WHEN a.status='pending' THEN 0 ELSE 1 END, a.created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ApprovalRecord, 0)
	for rows.Next() {
		ap, err := scanApproval(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *ap)
	}
	return out, rows.Err()
}

func scanApproval(r scanner) (*ApprovalRecord, error) {
	var a ApprovalRecord
	err := r.Scan(&a.ID, &a.TaskID, &a.RunID, &a.EmployeeID, &a.TaskTitle, &a.CheckpointID, &a.InterruptID, &a.OriginalRequesterID, &a.OriginalRequester, &a.RequesterRole, &a.Tool, &a.Risk, &a.Summary, &a.Args, &a.EditedArgs, &a.Status, &a.DecisionNote, &a.DecidedBy, &a.DecidedAt, &a.ExpiresAt, &a.CreatedAt)
	if err != nil {
		return nil, err
	}
	if exp, err := time.ParseInLocation("2006-01-02 15:04:05", a.ExpiresAt, time.Local); err == nil {
		min := int(time.Until(exp).Minutes())
		if min < 0 {
			min = 0
		}
		a.TTLMin = min
	}
	return &a, nil
}

// DecideApprovalCAS atomically transitions a pending approval to approved/rejected.
func (s *Store) DecideApprovalCAS(ctx context.Context, id, newStatus, decidedBy, note, editedArgs, expected string) (bool, error) {
	res, err := s.exec(ctx, `UPDATE approvals SET status=?, decided_by=?, decision_note=?, edited_args_json=?, decided_at=? WHERE id=? AND status='pending' AND decided_by=?`,
		newStatus, decidedBy, note, editedArgs, nowStr(), id, expected)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// ================= Checkpoints (Eino CheckPointStore) =================

func (s *Store) GetCheckpoint(ctx context.Context, id string) ([]byte, bool, error) {
	var b []byte
	err := s.queryRow(ctx, `SELECT payload_bytes FROM eino_checkpoints WHERE checkpoint_id = ?`, id).Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return b, true, nil
}

func (s *Store) SetCheckpoint(ctx context.Context, id, taskID, schemaVer string, data []byte) error {
	now := nowStr()
	exp := time.Now().Add(14 * 24 * time.Hour).Format("2006-01-02 15:04:05")
	if s.Driver == "postgres" {
		_, err := s.exec(ctx, `INSERT INTO eino_checkpoints (checkpoint_id, task_id, schema_version, payload_bytes, expires_at, updated_at) VALUES (?,?,?,?,?,?) ON CONFLICT (checkpoint_id) DO UPDATE SET payload_bytes=EXCLUDED.payload_bytes, schema_version=EXCLUDED.schema_version, updated_at=EXCLUDED.updated_at`,
			id, taskID, schemaVer, data, exp, now)
		return err
	}
	_, err := s.exec(ctx, `INSERT OR REPLACE INTO eino_checkpoints (checkpoint_id, task_id, schema_version, payload_bytes, expires_at, updated_at) VALUES (?,?,?,?,?,?)`,
		id, taskID, schemaVer, data, exp, now)
	return err
}

func (s *Store) DeleteCheckpoint(ctx context.Context, id string) error {
	_, err := s.exec(ctx, `DELETE FROM eino_checkpoints WHERE checkpoint_id = ?`, id)
	return err
}

// ================= Connectors, Redaction Rules, Knowledge, IM, Runners =================

func (s *Store) ListConnectors(ctx context.Context) ([]MCPConnector, error) {
	rows, err := s.query(ctx, `SELECT id, name, proto, endpoint, auth_label, mode_label, qps_label, enabled, tools_json, updated_at FROM mcp_connectors ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]MCPConnector, 0)
	for rows.Next() {
		var c MCPConnector
		var en int
		var tJSON string
		if err := rows.Scan(&c.ID, &c.Name, &c.Proto, &c.Endpoint, &c.Auth, &c.Mode, &c.QPS, &en, &tJSON, &c.UpdatedAt); err != nil {
			return nil, err
		}
		c.Enabled = en == 1
		_ = json.Unmarshal([]byte(tJSON), &c.Tools)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) ToggleConnector(ctx context.Context, id string) (*MCPConnector, error) {
	_, err := s.exec(ctx, `UPDATE mcp_connectors SET enabled = CASE WHEN enabled=1 THEN 0 ELSE 1 END, updated_at = ? WHERE id = ?`, nowStr(), id)
	if err != nil {
		return nil, err
	}
	cs, err := s.ListConnectors(ctx)
	if err != nil {
		return nil, err
	}
	for i := range cs {
		if cs[i].ID == id {
			return &cs[i], nil
		}
	}
	return nil, sql.ErrNoRows
}

func (s *Store) GetConnector(ctx context.Context, id string) (*MCPConnector, error) {
	cs, err := s.ListConnectors(ctx)
	if err != nil {
		return nil, err
	}
	for i := range cs {
		if cs[i].ID == id {
			return &cs[i], nil
		}
	}
	return nil, sql.ErrNoRows
}

func (s *Store) CreateConnector(ctx context.Context, c MCPConnector) (*MCPConnector, error) {
	if c.ID == "" {
		c.ID = "mcp-" + uuid.NewString()[:8]
	}
	if c.Proto == "" {
		c.Proto = "MCP Streamable HTTP"
	}
	if c.Auth == "" {
		c.Auth = "Token / 匿名只读"
	}
	if c.Mode == "" {
		c.Mode = "只读探测"
	}
	if c.QPS == "" {
		c.QPS = "待探测"
	}
	if c.Tools == nil {
		c.Tools = []string{}
	}
	c.UpdatedAt = nowStr()
	_, err := s.exec(ctx, `INSERT INTO mcp_connectors (id, name, proto, endpoint, auth_label, mode_label, qps_label, enabled, tools_json, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?)`,
		c.ID, c.Name, c.Proto, c.Endpoint, c.Auth, c.Mode, c.QPS, boolToInt(c.Enabled), mustJSON(c.Tools), c.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (s *Store) UpdateConnectorTools(ctx context.Context, id string, tools []string, qpsLabel string) (*MCPConnector, error) {
	if tools == nil {
		tools = []string{}
	}
	_, err := s.exec(ctx, `UPDATE mcp_connectors SET tools_json=?, qps_label=?, updated_at=? WHERE id=?`,
		mustJSON(tools), qpsLabel, nowStr(), id)
	if err != nil {
		return nil, err
	}
	return s.GetConnector(ctx, id)
}

func (s *Store) ListRedactionRules(ctx context.Context) ([]guard.RedactionRule, error) {
	rows, err := s.query(ctx, `SELECT id, name, pattern, replacement, enabled, hits_today FROM redaction_rules ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]guard.RedactionRule, 0)
	for rows.Next() {
		var r guard.RedactionRule
		var en int
		if err := rows.Scan(&r.ID, &r.Name, &r.Pattern, &r.Replacement, &en, &r.HitsToday); err != nil {
			return nil, err
		}
		r.Enabled = en == 1
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) IncRedactionHits(ctx context.Context, counts map[string]int64) {
	for id, n := range counts {
		if n > 0 {
			_, _ = s.exec(ctx, `UPDATE redaction_rules SET hits_today = hits_today + ? WHERE id = ?`, n, id)
		}
	}
}

func (s *Store) SearchKnowledge(ctx context.Context, buckets []string, queryText string) ([]map[string]string, error) {
	rows, err := s.query(ctx, `SELECT bucket_id, doc_name, ref, chunk_text FROM knowledge_chunks ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	bucketSet := map[string]bool{}
	for _, b := range buckets {
		bucketSet[b] = true
	}
	hits := make([]map[string]string, 0)
	qLower := strings.ToLower(queryText)
	for rows.Next() {
		var bid, doc, ref, txt string
		if err := rows.Scan(&bid, &doc, &ref, &txt); err != nil {
			continue
		}
		if len(bucketSet) > 0 && !bucketSet[bid] {
			continue
		}
		if qLower == "" || strings.Contains(strings.ToLower(txt), qLower) || strings.Contains(strings.ToLower(doc), qLower) || len(hits) < 2 {
			hits = append(hits, map[string]string{"bucket": bid, "doc": doc, "ref": ref, "text": txt})
		}
	}
	return hits, nil
}

func (s *Store) ListIMBindings(ctx context.Context, archived bool) ([]IMBinding, error) {
	rows, err := s.query(ctx, `SELECT id, channel, name, app_or_bot_id, external_tenant_key, secret_ref, route_mode, default_employee_id, enabled, status, last_event_at, messages_received, updated_at FROM im_bindings WHERE archived_at`+map[bool]string{true: "<>''", false: "=''"}[archived]+` ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]IMBinding, 0)
	for rows.Next() {
		var b IMBinding
		var secRef string
		var en int
		if err := rows.Scan(&b.ID, &b.Channel, &b.Name, &b.AppOrBotID, &b.ExternalTenantKey, &secRef, &b.RouteMode, &b.DefaultEmployeeID, &en, &b.Status, &b.LastEventAt, &b.MessagesReceivedCnt, &b.UpdatedAt); err != nil {
			return nil, err
		}
		b.SecretConfigured = secRef != ""
		b.Enabled = en == 1
		out = append(out, b)
	}
	return out, rows.Err()
}

// RecordIMInboxEvent inserts an inbound IM message idempotently (UNIQUE binding_id + external_msg_id).
// Returns (inserted=true) when new, or (inserted=false) when duplicate delivery.
func (s *Store) RecordIMInboxEvent(ctx context.Context, ev IMInboxEvent) (bool, error) {
	if ev.ID == "" {
		ev.ID = "imi-" + uuid.NewString()[:8]
	}
	if ev.ReceivedAt == "" {
		ev.ReceivedAt = nowStr()
	}
	res, err := s.exec(ctx, `INSERT INTO im_inbox_events (id, binding_id, external_msg_id, chat_id, chat_type, sender_ext_id, text_body, task_id, status, received_at) VALUES (?,?,?,?,?,?,?,?,?,?) ON CONFLICT(binding_id,external_msg_id) DO NOTHING`,
		ev.ID, ev.BindingID, ev.ExternalMsgID, ev.ChatID, ev.ChatType, ev.SenderExtID, ev.Text, ev.TaskID, ev.Status, ev.ReceivedAt)
	if err != nil {
		return false, err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return false, err
	}
	_, _ = s.exec(ctx, `UPDATE im_bindings SET messages_received = messages_received + 1, last_event_at = ? WHERE id = ?`, ev.ReceivedAt, ev.BindingID)
	return true, nil
}

func (s *Store) ListIMInbox(ctx context.Context, limit int) ([]IMInboxEvent, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.query(ctx, `SELECT id, binding_id, external_msg_id, chat_id, chat_type, sender_ext_id, text_body, task_id, status, received_at FROM im_inbox_events ORDER BY received_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]IMInboxEvent, 0)
	for rows.Next() {
		var e IMInboxEvent
		if err := rows.Scan(&e.ID, &e.BindingID, &e.ExternalMsgID, &e.ChatID, &e.ChatType, &e.SenderExtID, &e.Text, &e.TaskID, &e.Status, &e.ReceivedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) CreateEnrollToken(ctx context.Context, t RunnerEnrollToken) (*RunnerEnrollToken, error) {
	if t.ID == "" {
		t.ID = "enr-" + uuid.NewString()[:8]
	}
	if t.NetworkZone == "" {
		t.NetworkZone = "default"
	}
	if t.DefaultVisibility == "" {
		t.DefaultVisibility = "owner_only"
	}
	if t.CreatedAt == "" {
		t.CreatedAt = nowStr()
	}
	if t.ExpiresAt == "" {
		t.ExpiresAt = time.Now().Add(5 * time.Minute).Format("2006-01-02 15:04:05")
	}
	_, err := s.exec(ctx, `INSERT INTO runner_enroll_tokens (id, token_hash, owner_user_id, network_zone, default_visibility, ttl_seconds, expires_at, consumed_at, consumed_runner_id, created_at) VALUES (?,?,?,?,?,?,?,?,?,?)`,
		t.ID, t.TokenHash, t.OwnerUserID, t.NetworkZone, t.DefaultVisibility, t.TTLSeconds, t.ExpiresAt, "", "", t.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// ConsumeEnrollToken atomically validates & consumes a single-use enrollment token.
func (s *Store) ConsumeEnrollToken(ctx context.Context, tokenHash, runnerID string) (*RunnerEnrollToken, error) {
	row := s.queryRow(ctx, `SELECT id, token_hash, owner_user_id, network_zone, default_visibility, ttl_seconds, expires_at, consumed_at, consumed_runner_id, created_at FROM runner_enroll_tokens WHERE token_hash = ?`, tokenHash)
	var t RunnerEnrollToken
	if err := row.Scan(&t.ID, &t.TokenHash, &t.OwnerUserID, &t.NetworkZone, &t.DefaultVisibility, &t.TTLSeconds, &t.ExpiresAt, &t.ConsumedAt, &t.ConsumedRunnerID, &t.CreatedAt); err != nil {
		return nil, errors.New("配对码无效或不存在")
	}
	if t.ConsumedAt != "" {
		return nil, errors.New("配对码已被消费，请重新签发")
	}
	if exp, err := time.ParseInLocation("2006-01-02 15:04:05", t.ExpiresAt, time.Local); err == nil && time.Now().After(exp) {
		return nil, errors.New("配对码已过期，请重新签发")
	}
	now := nowStr()
	res, err := s.exec(ctx, `UPDATE runner_enroll_tokens SET consumed_at=?, consumed_runner_id=? WHERE id=? AND consumed_at=''`, now, runnerID, t.ID)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return nil, errors.New("配对码已被并发消费")
	}
	t.ConsumedAt = now
	t.ConsumedRunnerID = runnerID
	return &t, nil
}

func (s *Store) UpsertRunner(ctx context.Context, r RunnerNode) error {
	now := nowStr()
	if r.CreatedAt == "" {
		r.CreatedAt = now
	}
	if r.LastHeartbeatAt == "" {
		r.LastHeartbeatAt = now
	}
	if r.Visibility == "" {
		r.Visibility = "owner_only"
	}
	if r.SharedWith == nil {
		r.SharedWith = []string{}
	}
	if r.Capabilities == nil {
		r.Capabilities = []string{}
	}
	if r.MaxConcurrentTasks <= 0 {
		r.MaxConcurrentTasks = 2
	}
	if r.HealthState == "" {
		if r.Status == "online" {
			r.HealthState = "online"
		} else {
			r.HealthState = "offline"
		}
	}
	var ex string
	if err := s.queryRow(ctx, `SELECT id FROM runners WHERE id = ?`, r.ID).Scan(&ex); err == nil {
		_, err = s.exec(ctx, `UPDATE runners SET name=?, kind=?, network_zone=?, capabilities_json=?, status=?, owner_user_id=?, public_key=?, key_fingerprint=?, os_arch=?, agent_version=?, visibility=?, shared_with_json=?, max_concurrent_tasks=?, e2ee_enabled=?, health_state=?, lease_expires_at=?, local_ui_url=?, last_heartbeat_at=? WHERE id=?`,
			r.Name, r.Kind, r.NetworkZone, mustJSON(r.Capabilities), r.Status, r.OwnerUserID, r.PublicKey, r.KeyFingerprint, r.OSArch, r.AgentVersion, r.Visibility, mustJSON(r.SharedWith), r.MaxConcurrentTasks, boolToInt(r.E2EEEnabled), r.HealthState, r.LeaseExpiresAt, r.LocalUIURL, r.LastHeartbeatAt, r.ID)
		return err
	}
	_, err := s.exec(ctx, `INSERT INTO runners (id, name, kind, network_zone, capabilities_json, status, owner_user_id, token_hash, public_key, key_fingerprint, os_arch, agent_version, visibility, shared_with_json, max_concurrent_tasks, e2ee_enabled, health_state, lease_expires_at, local_ui_url, last_heartbeat_at, created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		r.ID, r.Name, r.Kind, r.NetworkZone, mustJSON(r.Capabilities), r.Status, r.OwnerUserID, "", r.PublicKey, r.KeyFingerprint, r.OSArch, r.AgentVersion, r.Visibility, mustJSON(r.SharedWith), r.MaxConcurrentTasks, boolToInt(r.E2EEEnabled), r.HealthState, r.LeaseExpiresAt, r.LocalUIURL, r.LastHeartbeatAt, r.CreatedAt)
	return err
}

func (s *Store) GetRunner(ctx context.Context, id string) (*RunnerNode, error) {
	row := s.queryRow(ctx, `SELECT id, name, kind, network_zone, capabilities_json, status, owner_user_id, public_key, key_fingerprint, os_arch, agent_version, visibility, shared_with_json, max_concurrent_tasks, e2ee_enabled, health_state, lease_expires_at, local_ui_url, last_heartbeat_at, created_at FROM runners WHERE id = ?`, id)
	r, err := scanRunner(row)
	if err != nil {
		return nil, err
	}
	mcps, _ := s.ListRunnerMCPServers(ctx, r.ID)
	r.MCPServers = mcps
	return r, nil
}

func (s *Store) ListRunners(ctx context.Context) ([]RunnerNode, error) {
	rows, err := s.query(ctx, `SELECT id, name, kind, network_zone, capabilities_json, status, owner_user_id, public_key, key_fingerprint, os_arch, agent_version, visibility, shared_with_json, max_concurrent_tasks, e2ee_enabled, health_state, lease_expires_at, local_ui_url, last_heartbeat_at, created_at FROM runners ORDER BY status DESC, last_heartbeat_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]RunnerNode, 0)
	for rows.Next() {
		r, err := scanRunner(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		mcps, _ := s.ListRunnerMCPServers(ctx, out[i].ID)
		out[i].MCPServers = mcps
		out[i].HealthState = deriveRunnerHealth(out[i])
	}
	return out, nil
}

func scanRunner(r scanner) (*RunnerNode, error) {
	var rn RunnerNode
	var cJSON, swJSON string
	var e2ee int
	if err := r.Scan(&rn.ID, &rn.Name, &rn.Kind, &rn.NetworkZone, &cJSON, &rn.Status, &rn.OwnerUserID, &rn.PublicKey, &rn.KeyFingerprint, &rn.OSArch, &rn.AgentVersion, &rn.Visibility, &swJSON, &rn.MaxConcurrentTasks, &e2ee, &rn.HealthState, &rn.LeaseExpiresAt, &rn.LocalUIURL, &rn.LastHeartbeatAt, &rn.CreatedAt); err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(cJSON), &rn.Capabilities)
	_ = json.Unmarshal([]byte(swJSON), &rn.SharedWith)
	if rn.Capabilities == nil {
		rn.Capabilities = []string{}
	}
	if rn.SharedWith == nil {
		rn.SharedWith = []string{}
	}
	if rn.Visibility == "" {
		rn.Visibility = "owner_only"
	}
	if rn.MaxConcurrentTasks <= 0 {
		rn.MaxConcurrentTasks = 2
	}
	rn.E2EEEnabled = e2ee == 1
	rn.MCPServers = []RunnerMCPServer{}
	return &rn, nil
}

func deriveRunnerHealth(rn RunnerNode) string {
	if rn.Status == "revoked" {
		return "revoked"
	}
	if rn.Status != "online" {
		if t, err := time.ParseInLocation("2006-01-02 15:04:05", rn.LastHeartbeatAt, time.Local); err == nil {
			if time.Since(t) < 2*time.Minute {
				return "recently_lost"
			}
		}
		return "offline"
	}
	for _, m := range rn.MCPServers {
		if m.Enabled && (m.HealthStatus == "vpn_unavailable" || m.HealthStatus == "error") {
			return "vpn_degraded"
		}
	}
	return "online"
}

func (s *Store) UpdateRunnerPolicy(ctx context.Context, id, name, zone, visibility string, sharedWith []string, maxConcurrent int) (*RunnerNode, error) {
	rn, err := s.GetRunner(ctx, id)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(name) != "" {
		rn.Name = name
	}
	if strings.TrimSpace(zone) != "" {
		rn.NetworkZone = zone
	}
	if visibility == "owner_only" || visibility == "shared" || visibility == "org" {
		rn.Visibility = visibility
	}
	if sharedWith != nil {
		rn.SharedWith = sharedWith
	}
	if maxConcurrent > 0 && maxConcurrent <= 32 {
		rn.MaxConcurrentTasks = maxConcurrent
	}
	_, err = s.exec(ctx, `UPDATE runners SET name=?, network_zone=?, visibility=?, shared_with_json=?, max_concurrent_tasks=? WHERE id=?`,
		rn.Name, rn.NetworkZone, rn.Visibility, mustJSON(rn.SharedWith), rn.MaxConcurrentTasks, id)
	if err != nil {
		return nil, err
	}
	return s.GetRunner(ctx, id)
}

func (s *Store) RevokeRunner(ctx context.Context, id string) error {
	_, err := s.exec(ctx, `UPDATE runners SET status='revoked', health_state='revoked', public_key='', key_fingerprint='', e2ee_enabled=0 WHERE id=?`, id)
	return err
}

func (s *Store) UpdateRunnerHealth(ctx context.Context, id, status, healthState string) error {
	_, err := s.exec(ctx, `UPDATE runners SET status=?, health_state=?, last_heartbeat_at=? WHERE id=?`,
		status, healthState, nowStr(), id)
	return err
}

func (s *Store) SyncRunnerMCPServers(ctx context.Context, runnerID string, servers []RunnerMCPServer) error {
	now := nowStr()
	seen := map[string]bool{}
	for _, m := range servers {
		seen[m.MCPName] = true
		id := m.ID
		if id == "" {
			id = fmt.Sprintf("rmcp-%s-%s", runnerID, m.MCPName)
		}
		if m.Transport == "" {
			m.Transport = "stdio"
		}
		if m.Lifecycle == "" {
			m.Lifecycle = "on_demand"
		}
		if m.HealthStatus == "" {
			m.HealthStatus = "online"
		}
		if m.Tools == nil {
			m.Tools = []MCPToolInfo{}
		}
		if m.Policies.MaxBytes <= 0 {
			m.Policies.MaxBytes = 65536
		}
		var ex string
		if err := s.queryRow(ctx, `SELECT id FROM runner_mcp_servers WHERE runner_id=? AND mcp_name=?`, runnerID, m.MCPName).Scan(&ex); err == nil {
			_, err = s.exec(ctx, `UPDATE runner_mcp_servers SET transport=?, lifecycle=?, tools_schema_json=?, policies_json=?, health_status=?, last_probe_at=?, last_error=?, enabled=?, updated_at=? WHERE runner_id=? AND mcp_name=?`,
				m.Transport, m.Lifecycle, mustJSON(m.Tools), mustJSON(m.Policies), m.HealthStatus, m.LastProbeAt, m.LastError, boolToInt(m.Enabled), now, runnerID, m.MCPName)
			if err != nil {
				return err
			}
		} else {
			_, err = s.exec(ctx, `INSERT INTO runner_mcp_servers (id, runner_id, mcp_name, transport, lifecycle, tools_schema_json, policies_json, health_status, last_probe_at, last_error, enabled, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
				id, runnerID, m.MCPName, m.Transport, m.Lifecycle, mustJSON(m.Tools), mustJSON(m.Policies), m.HealthStatus, m.LastProbeAt, m.LastError, boolToInt(m.Enabled), now)
			if err != nil {
				return err
			}
		}
	}
	// Mark removed servers disabled instead of deleting history
	existing, _ := s.ListRunnerMCPServers(ctx, runnerID)
	for _, e := range existing {
		if !seen[e.MCPName] {
			_, _ = s.exec(ctx, `UPDATE runner_mcp_servers SET enabled=0, health_status='disabled', updated_at=? WHERE id=?`, now, e.ID)
		}
	}
	return nil
}

func (s *Store) ListRunnerMCPServers(ctx context.Context, runnerID string) ([]RunnerMCPServer, error) {
	rows, err := s.query(ctx, `SELECT id, runner_id, mcp_name, transport, lifecycle, tools_schema_json, policies_json, health_status, last_probe_at, last_error, enabled, updated_at FROM runner_mcp_servers WHERE runner_id=? ORDER BY mcp_name ASC`, runnerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]RunnerMCPServer, 0)
	for rows.Next() {
		var m RunnerMCPServer
		var tJSON, pJSON string
		var en int
		if err := rows.Scan(&m.ID, &m.RunnerID, &m.MCPName, &m.Transport, &m.Lifecycle, &tJSON, &pJSON, &m.HealthStatus, &m.LastProbeAt, &m.LastError, &en, &m.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(tJSON), &m.Tools)
		_ = json.Unmarshal([]byte(pJSON), &m.Policies)
		if m.Tools == nil {
			m.Tools = []MCPToolInfo{}
		}
		m.Enabled = en == 1
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) UpdateRunnerMCPServer(ctx context.Context, runnerID, mcpName string, enabled bool, policies *MCPPolicyConfig) error {
	if policies != nil {
		_, err := s.exec(ctx, `UPDATE runner_mcp_servers SET enabled=?, policies_json=?, updated_at=? WHERE runner_id=? AND mcp_name=?`,
			boolToInt(enabled), mustJSON(*policies), nowStr(), runnerID, mcpName)
		return err
	}
	_, err := s.exec(ctx, `UPDATE runner_mcp_servers SET enabled=?, updated_at=? WHERE runner_id=? AND mcp_name=?`,
		boolToInt(enabled), nowStr(), runnerID, mcpName)
	return err
}

func (s *Store) AppendAudit(ctx context.Context, actorID, actorName, action, resType, resID, detail string) {
	_, _ = s.exec(ctx, `INSERT INTO audit_logs (id, actor_id, actor_name, action, resource_type, resource_id, detail, created_at) VALUES (?,?,?,?,?,?,?,?)`,
		"aud-"+uuid.NewString()[:8], actorID, actorName, action, resType, resID, detail, nowStr())
}

func (s *Store) ListAuditLogs(ctx context.Context, limit int) ([]AuditLog, error) {
	if limit <= 0 {
		limit = 40
	}
	rows, err := s.query(ctx, `SELECT id, actor_id, actor_name, action, resource_type, resource_id, detail, created_at FROM audit_logs ORDER BY created_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]AuditLog, 0)
	for rows.Next() {
		var a AuditLog
		if err := rows.Scan(&a.ID, &a.ActorID, &a.ActorName, &a.Action, &a.ResourceType, &a.ResourceID, &a.Detail, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) QueryAuditLogs(ctx context.Context, q AuditQuery) (*AuditQueryResult, error) {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.PageSize <= 0 {
		q.PageSize = 20
	} else if q.PageSize > 200 {
		q.PageSize = 200
	}

	kw := strings.TrimSpace(q.Keyword)
	cat := strings.TrimSpace(q.Category)
	act := strings.TrimSpace(q.Action)
	actor := strings.TrimSpace(q.Actor)
	resType := strings.TrimSpace(q.ResourceType)
	resID := strings.TrimSpace(q.ResourceID)
	from := strings.TrimSpace(q.From)
	to := strings.TrimSpace(q.To)
	if len(from) == 10 {
		from += " 00:00:00"
	}
	if len(to) == 10 {
		to += " 23:59:59"
	}

	where := []string{"1=1"}
	args := make([]any, 0, 12)

	if kw != "" {
		like := "%" + strings.ToLower(kw) + "%"
		where = append(where, "(LOWER(action) LIKE ? OR LOWER(detail) LIKE ? OR LOWER(resource_id) LIKE ? OR LOWER(actor_name) LIKE ?)")
		args = append(args, like, like, like, like)
	}
	if cat != "" {
		parts := strings.Split(cat, ",")
		orClauses := make([]string, 0, len(parts))
		for _, p := range parts {
			p = strings.ToLower(strings.TrimSpace(p))
			if p == "" {
				continue
			}
			orClauses = append(orClauses, "(LOWER(action) = ? OR LOWER(action) LIKE ?)")
			args = append(args, p, p+".%")
		}
		if len(orClauses) > 0 {
			where = append(where, "("+strings.Join(orClauses, " OR ")+")")
		}
	}
	if act != "" {
		where = append(where, "LOWER(action) = ?")
		args = append(args, strings.ToLower(act))
	}
	if actor != "" {
		where = append(where, "(actor_name = ? OR actor_id = ?)")
		args = append(args, actor, actor)
	}
	if resType != "" {
		where = append(where, "resource_type = ?")
		args = append(args, resType)
	}
	if resID != "" {
		where = append(where, "LOWER(resource_id) LIKE ?")
		args = append(args, "%"+strings.ToLower(resID)+"%")
	}
	if from != "" {
		where = append(where, "created_at >= ?")
		args = append(args, from)
	}
	if to != "" {
		where = append(where, "created_at <= ?")
		args = append(args, to)
	}

	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.queryRow(ctx, "SELECT COUNT(*) FROM audit_logs WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return nil, err
	}

	pageArgs := append(append([]any{}, args...), q.PageSize, (q.Page-1)*q.PageSize)
	rows, err := s.query(ctx, "SELECT id, actor_id, actor_name, action, resource_type, resource_id, detail, created_at FROM audit_logs WHERE "+whereSQL+" ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?", pageArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]AuditLog, 0)
	for rows.Next() {
		var a AuditLog
		if err := rows.Scan(&a.ID, &a.ActorID, &a.ActorName, &a.Action, &a.ResourceType, &a.ResourceID, &a.Detail, &a.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	actors := make([]string, 0)
	if ar, err := s.query(ctx, "SELECT DISTINCT actor_name FROM audit_logs WHERE actor_name <> '' ORDER BY actor_name"); err == nil {
		for ar.Next() {
			var v string
			if ar.Scan(&v) == nil {
				actors = append(actors, v)
			}
		}
		_ = ar.Close()
	}

	resTypes := make([]string, 0)
	if rr, err := s.query(ctx, "SELECT DISTINCT resource_type FROM audit_logs WHERE resource_type <> '' ORDER BY resource_type"); err == nil {
		for rr.Next() {
			var v string
			if rr.Scan(&v) == nil {
				resTypes = append(resTypes, v)
			}
		}
		_ = rr.Close()
	}

	return &AuditQueryResult{
		Items:         items,
		Total:         total,
		Page:          q.Page,
		PageSize:      q.PageSize,
		Actors:        actors,
		ResourceTypes: resTypes,
	}, nil
}

func (s *Store) GetSetting(ctx context.Context, key string) string {
	var v string
	_ = s.queryRow(ctx, `SELECT v FROM app_settings WHERE k = ?`, key).Scan(&v)
	return v
}

func (s *Store) SetSetting(ctx context.Context, key, val string) error {
	if s.Driver == "postgres" {
		_, err := s.exec(ctx, `INSERT INTO app_settings (k, v) VALUES (?, ?) ON CONFLICT (k) DO UPDATE SET v = EXCLUDED.v`, key, val)
		return err
	}
	_, err := s.exec(ctx, `INSERT OR REPLACE INTO app_settings (k, v) VALUES (?, ?)`, key, val)
	return err
}

func (s *Store) GetBranding(ctx context.Context) BrandingConfig {
	ws := s.GetSetting(ctx, "brand_workspace_name")
	if ws == "" {
		var name string
		if err := s.queryRow(ctx, `SELECT name FROM factories WHERE id = 'hz-01'`).Scan(&name); err == nil && strings.TrimSpace(name) != "" {
			ws = name
		} else {
			ws = "我的工作区"
		}
	}
	platform := s.GetSetting(ctx, "brand_platform_name")
	if platform == "" {
		platform = "UniWorker"
	}
	subtitle := s.GetSetting(ctx, "brand_subtitle")
	if subtitle == "" {
		subtitle = "企业级通用数字员工与本地 Agent 协同底座"
	}
	badgeTitle := s.GetSetting(ctx, "brand_badge_title")
	if badgeTitle == "" {
		badgeTitle = "数字员工工牌"
	}
	logoText := s.GetSetting(ctx, "brand_logo_text")
	if logoText == "" {
		logoText = "U"
	}
	return BrandingConfig{
		Notice: s.GetSetting(ctx, "brand_notice"), Support: s.GetSetting(ctx, "brand_support"), Accent: s.GetSetting(ctx, "brand_accent"),
		OrgName:       s.GetSetting(ctx, "brand_org_name"),
		PlatformName:  platform,
		Subtitle:      subtitle,
		BadgeTitle:    badgeTitle,
		WorkspaceName: ws,
		LogoText:      logoText,
	}
}

func (s *Store) SaveBranding(ctx context.Context, b BrandingConfig) (BrandingConfig, error) {
	b.OrgName = strings.TrimSpace(b.OrgName)
	b.PlatformName = strings.TrimSpace(b.PlatformName)
	b.Subtitle = strings.TrimSpace(b.Subtitle)
	b.BadgeTitle = strings.TrimSpace(b.BadgeTitle)
	b.WorkspaceName = strings.TrimSpace(b.WorkspaceName)
	b.LogoText = strings.TrimSpace(b.LogoText)
	if b.PlatformName == "" {
		b.PlatformName = "UniWorker"
	}
	if b.Subtitle == "" {
		b.Subtitle = "企业级通用数字员工与本地 Agent 协同底座"
	}
	if b.BadgeTitle == "" {
		b.BadgeTitle = "数字员工工牌"
	}
	if b.LogoText == "" {
		b.LogoText = "U"
	}
	if runes := []rune(b.LogoText); len(runes) > 2 {
		b.LogoText = string(runes[:2])
	}
	pairs := map[string]string{
		"brand_notice": b.Notice, "brand_support": b.Support, "brand_accent": b.Accent,
		"brand_org_name":       b.OrgName,
		"brand_platform_name":  b.PlatformName,
		"brand_subtitle":       b.Subtitle,
		"brand_badge_title":    b.BadgeTitle,
		"brand_workspace_name": b.WorkspaceName,
		"brand_logo_text":      b.LogoText,
	}
	for k, v := range pairs {
		if err := s.SetSetting(ctx, k, v); err != nil {
			return BrandingConfig{}, err
		}
	}
	if b.WorkspaceName != "" {
		_, _ = s.exec(ctx, `UPDATE factories SET name = ? WHERE id = 'hz-01'`, b.WorkspaceName)
	}
	return s.GetBranding(ctx), nil
}

// RunReadOnlySQL executes a validated read-only SELECT query and returns columns + rows.
var (
	reSQLBlockComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	reSQLLineComment  = regexp.MustCompile(`--[^\n]*`)
	reSQLStringLit    = regexp.MustCompile(`'(?:''|[^'])*'`)
	reSQLCTEDef       = regexp.MustCompile(`(?i)(?:\bwith\b|,)\s*([a-z_][a-z0-9_]*)\s+as\s*\(`)
	reSQLTableRef     = regexp.MustCompile(`(?i)\b(?:from|join)\s+([` + "`" + `"\[\]a-z0-9_.]+)`)
	allowedAnalytics  = map[string]bool{
		"dwd_contract_signed": true,
		"dwd_payment_receipt": true,
	}
	forbiddenSQLCatalog = []string{
		"sqlite_master", "sqlite_schema", "sqlite_temp_master", "sqlite_temp_schema",
		"pragma_", "users", "settings", "im_bindings", "runners", "runner_enroll_tokens",
		"eino_checkpoints", "approvals", "audit_logs", "factories", "factory_members",
		"mcp_connectors", "redaction_rules",
	}
)

func enforceAnalyticsTableAllowlist(safeSQL string) error {
	clean := reSQLBlockComment.ReplaceAllString(safeSQL, " ")
	clean = reSQLLineComment.ReplaceAllString(clean, " ")
	clean = reSQLStringLit.ReplaceAllString(clean, "''")
	lower := strings.ToLower(clean)

	for _, bad := range forbiddenSQLCatalog {
		re := regexp.MustCompile(`\b` + regexp.QuoteMeta(bad))
		if re.MatchString(lower) {
			return errors.New("安全拦截：内置分析库仅允许查询白名单业务宽表 (dwd_contract_signed, dwd_payment_receipt)")
		}
	}

	cteAliases := map[string]bool{}
	for _, m := range reSQLCTEDef.FindAllStringSubmatch(lower, -1) {
		if len(m) > 1 {
			cteAliases[m[1]] = true
		}
	}
	refs := reSQLTableRef.FindAllStringSubmatch(lower, -1)
	if len(refs) == 0 {
		return nil
	}
	for _, m := range refs {
		tbl := strings.TrimSpace(m[1])
		// Subquery: FROM (SELECT ...)
		if tbl == "" || strings.HasPrefix(tbl, "(") {
			continue
		}
		// Strip schema prefix and quoting chars
		if idx := strings.LastIndex(tbl, "."); idx >= 0 {
			tbl = tbl[idx+1:]
		}
		tbl = strings.Trim(tbl, "`\"[]")
		if allowedAnalytics[tbl] || cteAliases[tbl] {
			continue
		}
		return errors.New("安全拦截：内置分析库仅允许查询白名单业务宽表 (dwd_contract_signed, dwd_payment_receipt)")
	}
	return nil
}

func (s *Store) RunReadOnlySQL(ctx context.Context, rawSQL string) (string, []string, []map[string]any, error) {
	safeSQL, err := guard.ValidateReadOnlySQL(rawSQL, 1000)
	if err != nil {
		return "", nil, nil, err
	}
	if err := enforceAnalyticsTableAllowlist(safeSQL); err != nil {
		return "", nil, nil, err
	}
	qctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	rows, err := s.query(qctx, safeSQL)
	if err != nil {
		return safeSQL, nil, nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return safeSQL, nil, nil, err
	}
	results := make([]map[string]any, 0)
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return safeSQL, cols, nil, err
		}
		row := make(map[string]any, len(cols))
		for i, c := range cols {
			if b, ok := vals[i].([]byte); ok {
				row[c] = string(b)
			} else {
				row[c] = vals[i]
			}
		}
		results = append(results, row)
	}
	return safeSQL, cols, results, rows.Err()
}
