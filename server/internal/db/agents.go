package db

import (
	"context"
	"errors"
	"strings"
)

// RunnerAgentInstance is one agent runtime installed on one host, as reported by the edge agent.
// The same agent key can exist on many hosts, so identity is (runner, key, handle).
type RunnerAgentInstance struct {
	ID            string `json:"id"`
	RunnerID      string `json:"runnerId"`
	AgentKey      string `json:"agentKey"`
	Name          string `json:"name"`
	Handle        string `json:"handle"`
	Version       string `json:"version"`
	LatestVersion string `json:"latestVersion"`
	Cmd           string `json:"cmd"`
	Model         string `json:"model"`
	Status        string `json:"status"`
	Enabled       bool   `json:"enabled"`
	Slots         int    `json:"slots"`
	ActiveSlots   int    `json:"activeSlots"`
	LastError     string `json:"lastError"`
	ReportedAt    string `json:"reportedAt"`
	ArchivedAt    string `json:"archivedAt,omitempty"`
}

// Drift reports whether the installed version is behind the catalog's latest.
func (a RunnerAgentInstance) Drift() bool {
	return a.LatestVersion != "" && a.Version != "" && a.Version != a.LatestVersion
}

// AgentCatalogEntry is the workspace-wide knowledge about an agent runtime: which version is
// current and how to install it.
type AgentCatalogEntry struct {
	AgentKey      string `json:"agentKey"`
	Name          string `json:"name"`
	LatestVersion string `json:"latestVersion"`
	InstallHint   string `json:"installHint"`
}

// ServerAgent is an agent runtime registered on the server itself. This phase only registers and
// probes them; the execution path still only knows eino / readonly / imported profiles.
type ServerAgent struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Binary         string `json:"binary"`
	Version        string `json:"version"`
	Path           string `json:"path"`
	Kind           string `json:"kind"`
	CredentialMode string `json:"credentialMode"`
	ProviderID     string `json:"providerId"`
	SandboxDir     string `json:"sandboxDir"`
	Slots          int    `json:"slots"`
	ActiveSlots    int    `json:"activeSlots"`
	Enabled        bool   `json:"enabled"`
	CreatedAt      string `json:"createdAt"`
	ArchivedAt     string `json:"archivedAt,omitempty"`
}

// AgentMatrixRow is one host with the agent instances installed on it.
type AgentMatrixRow struct {
	RunnerID    string                `json:"runnerId"`
	RunnerName  string                `json:"runnerName"`
	NetworkZone string                `json:"networkZone"`
	Status      string                `json:"status"`
	Instances   []RunnerAgentInstance `json:"instances"`
}

const agentInstanceCols = `id,runner_id,agent_key,name,handle,version,cmd,model,status,enabled,slots,active_slots,last_error,reported_at,archived_at`

func scanAgentInstance(row interface{ Scan(...any) error }) (*RunnerAgentInstance, error) {
	var a RunnerAgentInstance
	var enabled int
	if err := row.Scan(&a.ID, &a.RunnerID, &a.AgentKey, &a.Name, &a.Handle, &a.Version, &a.Cmd, &a.Model, &a.Status, &enabled, &a.Slots, &a.ActiveSlots, &a.LastError, &a.ReportedAt, &a.ArchivedAt); err != nil {
		return nil, err
	}
	a.Enabled = enabled != 0
	return &a, nil
}

// SyncRunnerAgents replaces what a host reports. Instances that disappear are marked disabled
// rather than deleted, so history and grants survive a temporary absence.
func (s *Store) SyncRunnerAgents(ctx context.Context, runnerID string, agents []RunnerAgentInstance) error {
	now := nowStr()
	seen := map[string]bool{}
	for _, a := range agents {
		if strings.TrimSpace(a.AgentKey) == "" {
			continue
		}
		handle := a.Handle
		if handle == "" {
			handle = a.AgentKey
		}
		seen[a.AgentKey+"\x00"+handle] = true
		id := a.ID
		if id == "" {
			id = "ragent-" + runnerID + "-" + a.AgentKey + "-" + handle
		}
		if a.Status == "" {
			a.Status = "unknown"
		}
		if a.Slots <= 0 {
			a.Slots = 1
		}
		var existing string
		if err := s.queryRow(ctx, `SELECT id FROM runner_agent_instances WHERE runner_id=? AND agent_key=? AND handle=?`, runnerID, a.AgentKey, handle).Scan(&existing); err == nil {
			if _, err := s.exec(ctx, `UPDATE runner_agent_instances SET name=?,version=?,cmd=?,model=?,status=?,enabled=?,slots=?,active_slots=?,last_error=?,reported_at=? WHERE id=?`,
				a.Name, a.Version, a.Cmd, a.Model, a.Status, boolToInt(a.Enabled), a.Slots, a.ActiveSlots, a.LastError, now, existing); err != nil {
				return err
			}
			continue
		}
		if _, err := s.exec(ctx, `INSERT INTO runner_agent_instances(id,runner_id,agent_key,name,handle,version,cmd,model,status,enabled,slots,active_slots,last_error,reported_at,archived_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,'')`,
			id, runnerID, a.AgentKey, a.Name, handle, a.Version, a.Cmd, a.Model, a.Status, boolToInt(a.Enabled), a.Slots, a.ActiveSlots, a.LastError, now); err != nil {
			return err
		}
	}
	rows, err := s.query(ctx, `SELECT id, agent_key, handle FROM runner_agent_instances WHERE runner_id=? AND archived_at=''`, runnerID)
	if err != nil {
		return err
	}
	type stale struct{ id, key, handle string }
	list := []stale{}
	for rows.Next() {
		var it stale
		if err := rows.Scan(&it.id, &it.key, &it.handle); err != nil {
			rows.Close()
			return err
		}
		list = append(list, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, it := range list {
		if seen[it.key+"\x00"+it.handle] {
			continue
		}
		if _, err := s.exec(ctx, `UPDATE runner_agent_instances SET enabled=0, status='missing', reported_at=? WHERE id=?`, now, it.id); err != nil {
			return err
		}
	}
	return nil
}

// RunnerAgents lists the agent instances of one host, enriched with the catalog's latest version.
func (s *Store) RunnerAgents(ctx context.Context, runnerID string) ([]RunnerAgentInstance, error) {
	rows, err := s.query(ctx, `SELECT a.id,a.runner_id,a.agent_key,a.name,a.handle,a.version,a.cmd,a.model,a.status,a.enabled,a.slots,a.active_slots,a.last_error,a.reported_at,a.archived_at, COALESCE(c.latest_version,'') FROM runner_agent_instances a LEFT JOIN agent_catalog c ON c.agent_key=a.agent_key WHERE a.runner_id=? AND a.archived_at='' ORDER BY a.agent_key, a.handle`, runnerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RunnerAgentInstance{}
	for rows.Next() {
		var a RunnerAgentInstance
		var enabled int
		if err := rows.Scan(&a.ID, &a.RunnerID, &a.AgentKey, &a.Name, &a.Handle, &a.Version, &a.Cmd, &a.Model, &a.Status, &enabled, &a.Slots, &a.ActiveSlots, &a.LastError, &a.ReportedAt, &a.ArchivedAt, &a.LatestVersion); err != nil {
			return nil, err
		}
		a.Enabled = enabled != 0
		out = append(out, a)
	}
	return out, rows.Err()
}

// AgentMatrix lists every host with the agent instances installed on it.
func (s *Store) AgentMatrix(ctx context.Context) ([]AgentMatrixRow, error) {
	rows, err := s.query(ctx, `SELECT id, name, network_zone, status FROM runners ORDER BY name`)
	if err != nil {
		return nil, err
	}
	out := []AgentMatrixRow{}
	for rows.Next() {
		var r AgentMatrixRow
		if err := rows.Scan(&r.RunnerID, &r.RunnerName, &r.NetworkZone, &r.Status); err != nil {
			rows.Close()
			return nil, err
		}
		r.Instances = []RunnerAgentInstance{}
		out = append(out, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		list, err := s.RunnerAgents(ctx, out[i].RunnerID)
		if err != nil {
			return nil, err
		}
		out[i].Instances = list
	}
	return out, nil
}

// AgentCatalog lists the known agent runtimes.
func (s *Store) AgentCatalog(ctx context.Context) ([]AgentCatalogEntry, error) {
	rows, err := s.query(ctx, `SELECT agent_key, name, latest_version, install_hint FROM agent_catalog ORDER BY agent_key`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AgentCatalogEntry{}
	for rows.Next() {
		var e AgentCatalogEntry
		if err := rows.Scan(&e.AgentKey, &e.Name, &e.LatestVersion, &e.InstallHint); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// SaveAgentCatalog creates or updates one catalog entry.
func (s *Store) SaveAgentCatalog(ctx context.Context, e AgentCatalogEntry) error {
	if strings.TrimSpace(e.AgentKey) == "" {
		return errors.New("agent_key 不能为空")
	}
	_, err := s.exec(ctx, `INSERT INTO agent_catalog(agent_key,name,latest_version,install_hint) VALUES(?,?,?,?)
		ON CONFLICT(agent_key) DO UPDATE SET name=excluded.name,latest_version=excluded.latest_version,install_hint=excluded.install_hint`,
		e.AgentKey, e.Name, e.LatestVersion, e.InstallHint)
	return err
}

// ServerAgents lists the agent runtimes registered on the server itself.
func (s *Store) ServerAgents(ctx context.Context) ([]ServerAgent, error) {
	rows, err := s.query(ctx, `SELECT id,name,binary,version,path,kind,credential_mode,provider_id,sandbox_dir,slots,active_slots,enabled,created_at,archived_at FROM server_agents ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ServerAgent{}
	for rows.Next() {
		var a ServerAgent
		var enabled int
		if err := rows.Scan(&a.ID, &a.Name, &a.Binary, &a.Version, &a.Path, &a.Kind, &a.CredentialMode, &a.ProviderID, &a.SandboxDir, &a.Slots, &a.ActiveSlots, &enabled, &a.CreatedAt, &a.ArchivedAt); err != nil {
			return nil, err
		}
		a.Enabled = enabled != 0
		out = append(out, a)
	}
	return out, rows.Err()
}

// SaveServerAgent registers or updates a server-side agent. The same provider_id overwrites the
// existing entry, so re-registering never creates a second row for one credential.
func (s *Store) SaveServerAgent(ctx context.Context, a ServerAgent) error {
	if strings.TrimSpace(a.ID) == "" || strings.TrimSpace(a.Name) == "" || strings.TrimSpace(a.Binary) == "" {
		return errors.New("服务端 Agent 需要标识、名称和可执行文件")
	}
	if a.Kind == "" {
		a.Kind = "cli"
	}
	if a.CredentialMode == "" {
		a.CredentialMode = "env"
	}
	if a.Slots <= 0 {
		a.Slots = 1
	}
	if a.CreatedAt == "" {
		a.CreatedAt = nowStr()
	}
	_, err := s.exec(ctx, `INSERT INTO server_agents(id,name,binary,version,path,kind,credential_mode,provider_id,sandbox_dir,slots,active_slots,enabled,created_at,archived_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET name=excluded.name,binary=excluded.binary,version=excluded.version,path=excluded.path,
		kind=excluded.kind,credential_mode=excluded.credential_mode,provider_id=excluded.provider_id,sandbox_dir=excluded.sandbox_dir,
		slots=excluded.slots,enabled=excluded.enabled,archived_at=excluded.archived_at`,
		a.ID, a.Name, a.Binary, a.Version, a.Path, a.Kind, a.CredentialMode, a.ProviderID, a.SandboxDir, a.Slots, a.ActiveSlots, boolToInt(a.Enabled), a.CreatedAt, a.ArchivedAt)
	return err
}

// SetServerAgentArchived archives or restores a server-side agent.
func (s *Store) SetServerAgentArchived(ctx context.Context, id string, archived bool) error {
	at := ""
	if archived {
		at = nowStr()
	}
	res, err := s.exec(ctx, `UPDATE server_agents SET archived_at=? WHERE id=?`, at, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("服务端 Agent 不存在")
	}
	return nil
}

// SetTaskProject records which project a task belongs to, so the "指定项目" data scope and the
// project page can see tasks created from a planning proposal.
func (s *Store) SetTaskProject(ctx context.Context, taskID, projectID string) error {
	_, err := s.exec(ctx, `UPDATE tasks SET project_id=? WHERE id=?`, projectID, taskID)
	return err
}
