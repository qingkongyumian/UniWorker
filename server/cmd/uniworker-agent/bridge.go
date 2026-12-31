package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/robfig/cron/v3"

	"uniworker/internal/daemonws"
	"uniworker/internal/db"
	"uniworker/internal/guard"
)

// MCPBridge manages multiple local MCP servers (stdio & streamable_http) with:
//   - on_demand lazy spawning + idle reaping (keeps RSS < 15 MB with 20+ MCPs configured)
//   - per-MCP health probing (detects customer VPN disconnects -> vpn_unavailable)
//   - local zero-trust policy pipeline (SQL read-only AST, path jail, PII redaction, max bytes)
//   - local cron scheduling via robfig/cron/v3
type MCPBridge struct {
	mu       sync.RWMutex
	entries  map[string]*mcpEntry
	redactor *guard.Redactor
	cron     *cron.Cron
	onChange func([]db.RunnerMCPServer)

	blockedCount  atomic.Int64
	redactedCount atomic.Int64
	callCount     atomic.Int64
}

type mcpEntry struct {
	cfg         MCPServerCfg
	mu          sync.Mutex
	session     *mcp.ClientSession
	lastUsed    time.Time
	probeCancel context.CancelFunc

	tools       []db.MCPToolInfo
	health      string // online | vpn_unavailable | error | disabled
	lastProbeAt string
	lastError   string
}

func NewMCPBridge(cfgs []MCPServerCfg, onChange func([]db.RunnerMCPServer)) *MCPBridge {
	defaultRules := []guard.RedactionRule{
		{ID: "idcard", Name: "身份证号", Pattern: `\b\d{17}[\dXx]\b`, Replacement: "[IDCARD_MASKED]", Enabled: true},
		{ID: "phone", Name: "手机号", Pattern: `\b1[3-9]\d{9}\b`, Replacement: "[PHONE_MASKED]", Enabled: true},
		{ID: "bankcard", Name: "银行卡号", Pattern: `\b\d{4}[ -]?\d{4}[ -]?\d{4}[ -]?\d{4}\b`, Replacement: "[CARD_MASKED]", Enabled: true},
		{ID: "apikey", Name: "密钥Token", Pattern: `\b(sk-[A-Za-z0-9_-]{8,}|ghp_[A-Za-z0-9]{10,})\b`, Replacement: "[SECRET_MASKED]", Enabled: true},
		{ID: "ipv4", Name: "内网IP", Pattern: `\b(10\.\d{1,3}\.\d{1,3}\.\d{1,3}|192\.168\.\d{1,3}\.\d{1,3})\b`, Replacement: "[INTERNAL_IP]", Enabled: true},
	}
	b := &MCPBridge{
		entries:  make(map[string]*mcpEntry, len(cfgs)),
		redactor: guard.NewRedactor(defaultRules),
		cron:     cron.New(),
		onChange: onChange,
	}
	for _, c := range cfgs {
		state := "online"
		if !c.Enabled {
			state = "disabled"
		}
		b.entries[c.Name] = &mcpEntry{cfg: c, health: state}
	}
	return b
}

func (b *MCPBridge) Stats() map[string]int64 {
	return map[string]int64{
		"calls":    b.callCount.Load(),
		"blocked":  b.blockedCount.Load(),
		"redacted": b.redactedCount.Load(),
	}
}

// Start performs an initial probe, starts the idle reaper, health polling, and local cron schedules.
func (b *MCPBridge) Start(ctx context.Context) {
	_, _ = b.ProbeAll(ctx)

	// Idle reaper for on_demand stdio MCP processes
	go func() {
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				b.CloseAll()
				return
			case <-t.C:
				b.reapIdle()
			}
		}
	}()

	// Per-MCP health polling & local cron
	b.mu.RLock()
	entries := make([]*mcpEntry, 0, len(b.entries))
	for _, e := range b.entries {
		entries = append(entries, e)
	}
	b.mu.RUnlock()

	for _, e := range entries {
		if e.cfg.Enabled {
			b.startEntryLoop(ctx, e)
		}
	}
	b.cron.Start()
}

func (b *MCPBridge) startEntryLoop(parentCtx context.Context, e *mcpEntry) {
	e.mu.Lock()
	if e.probeCancel != nil {
		e.probeCancel()
	}
	ectx, cancel := context.WithCancel(parentCtx)
	e.probeCancel = cancel
	name := e.cfg.Name
	interval := time.Duration(e.cfg.ProbeIntervalSec) * time.Second
	if interval < 10*time.Second {
		interval = 60 * time.Second
	}
	cronExpr := e.cfg.Cron
	e.mu.Unlock()

	if cronExpr != "" {
		_, err := b.cron.AddFunc(cronExpr, func() {
			if ectx.Err() != nil {
				return
			}
			_, _ = b.ProbeOne(ectx, name)
			if b.onChange != nil {
				b.onChange(b.Snapshot())
			}
		})
		if err != nil {
			slog.Warn("invalid local mcp cron", "mcp", name, "cron", cronExpr, "err", err)
		}
	}

	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ectx.Done():
				return
			case <-t.C:
				prev := b.entryHealth(name)
				next, _ := b.ProbeOne(ectx, name)
				if prev != next && b.onChange != nil {
					b.onChange(b.Snapshot())
				}
			}
		}
	}()
}

// Reload hot-reloads MCP server configurations WITHOUT restarting uniworker-agent
// or dropping the active E2EE reverse tunnel. Newly added/updated servers are probed
// immediately and synced to the remote UniWorker center via onChange().
func (b *MCPBridge) Reload(ctx context.Context, cfgs []MCPServerCfg) {
	desired := make(map[string]MCPServerCfg, len(cfgs))
	for _, c := range cfgs {
		if c.Name != "" {
			desired[c.Name] = c
		}
	}

	var toProbe []string
	var toStart []*mcpEntry
	var toClose []*mcpEntry

	b.mu.Lock()
	// 1. Remove deleted servers
	for name, e := range b.entries {
		if _, ok := desired[name]; !ok {
			toClose = append(toClose, e)
			delete(b.entries, name)
			slog.Info("hot-reload removed MCP", "mcp", name)
		}
	}
	// 2. Add new or update changed servers
	for name, c := range desired {
		existing, ok := b.entries[name]
		if !ok {
			state := "online"
			if !c.Enabled {
				state = "disabled"
			}
			ne := &mcpEntry{cfg: c, health: state}
			b.entries[name] = ne
			if c.Enabled {
				toProbe = append(toProbe, name)
				toStart = append(toStart, ne)
			}
			slog.Info("hot-reload added MCP", "mcp", name, "transport", c.Transport, "enabled", c.Enabled)
			continue
		}
		existing.mu.Lock()
		transportChanged := existing.cfg.Transport != c.Transport ||
			existing.cfg.Command != c.Command ||
			existing.cfg.Endpoint != c.Endpoint ||
			strings.Join(existing.cfg.Args, "\x00") != strings.Join(c.Args, "\x00") ||
			existing.cfg.Enabled != c.Enabled
		existing.cfg = c
		if !c.Enabled {
			if existing.probeCancel != nil {
				existing.probeCancel()
				existing.probeCancel = nil
			}
			if existing.session != nil {
				_ = existing.session.Close()
				existing.session = nil
			}
			existing.health = "disabled"
		} else if transportChanged {
			if existing.session != nil {
				_ = existing.session.Close()
				existing.session = nil
			}
			toProbe = append(toProbe, name)
			toStart = append(toStart, existing)
		}
		existing.mu.Unlock()
	}
	b.mu.Unlock()

	for _, e := range toClose {
		e.mu.Lock()
		if e.probeCancel != nil {
			e.probeCancel()
			e.probeCancel = nil
		}
		if e.session != nil {
			_ = e.session.Close()
			e.session = nil
		}
		e.mu.Unlock()
	}
	for _, name := range toProbe {
		_, _ = b.ProbeOne(ctx, name)
	}
	for _, e := range toStart {
		b.startEntryLoop(ctx, e)
	}
	if b.onChange != nil {
		b.onChange(b.Snapshot())
	}
}

func (b *MCPBridge) entryHealth(name string) string {
	b.mu.RLock()
	e, ok := b.entries[name]
	b.mu.RUnlock()
	if !ok {
		return "error"
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.health
}

func (b *MCPBridge) reapIdle() {
	b.mu.RLock()
	defer b.mu.RUnlock()
	now := time.Now()
	for _, e := range b.entries {
		e.mu.Lock()
		if e.session != nil && e.cfg.Lifecycle == "on_demand" {
			idle := time.Duration(e.cfg.IdleTimeoutSec) * time.Second
			if idle <= 0 {
				idle = 5 * time.Minute
			}
			if now.Sub(e.lastUsed) > idle {
				_ = e.session.Close()
				e.session = nil
				slog.Info("reaped idle on_demand MCP process", "mcp", e.cfg.Name)
			}
		}
		e.mu.Unlock()
	}
}

func (b *MCPBridge) CloseAll() {
	b.cron.Stop()
	b.mu.RLock()
	defer b.mu.RUnlock()
	for _, e := range b.entries {
		e.mu.Lock()
		if e.probeCancel != nil {
			e.probeCancel()
			e.probeCancel = nil
		}
		if e.session != nil {
			_ = e.session.Close()
			e.session = nil
		}
		e.mu.Unlock()
	}
}

func (b *MCPBridge) Snapshot() []db.RunnerMCPServer {
	b.mu.RLock()
	defer b.mu.RUnlock()
	out := make([]db.RunnerMCPServer, 0, len(b.entries))
	for _, e := range b.entries {
		e.mu.Lock()
		toolsCopy := make([]db.MCPToolInfo, len(e.tools))
		copy(toolsCopy, e.tools)
		out = append(out, db.RunnerMCPServer{
			MCPName:      e.cfg.Name,
			Transport:    e.cfg.Transport,
			Lifecycle:    e.cfg.Lifecycle,
			Tools:        toolsCopy,
			Policies:     e.cfg.Policy,
			HealthStatus: e.health,
			LastProbeAt:  e.lastProbeAt,
			LastError:    e.lastError,
			Enabled:      e.cfg.Enabled,
		})
		e.mu.Unlock()
	}
	return out
}

func (b *MCPBridge) ProbeAll(ctx context.Context) ([]db.RunnerMCPServer, error) {
	b.mu.RLock()
	names := make([]string, 0, len(b.entries))
	for n := range b.entries {
		names = append(names, n)
	}
	b.mu.RUnlock()
	for _, n := range names {
		_, _ = b.ProbeOne(ctx, n)
	}
	return b.Snapshot(), nil
}

func (b *MCPBridge) ProbeOne(ctx context.Context, name string) (string, error) {
	b.mu.RLock()
	e, ok := b.entries[name]
	b.mu.RUnlock()
	if !ok {
		return "error", fmt.Errorf("unknown mcp: %s", name)
	}
	e.mu.Lock()
	defer e.mu.Unlock()

	if !e.cfg.Enabled {
		e.health = "disabled"
		return e.health, nil
	}
	pctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()

	cs, temp, err := b.getOrConnectLocked(pctx, e)
	now := time.Now().Format("2006-01-02 15:04:05")
	e.lastProbeAt = now
	if err != nil {
		e.lastError = err.Error()
		if isNetworkOrVPNError(err) {
			e.health = "vpn_unavailable"
		} else {
			e.health = "error"
		}
		return e.health, err
	}
	defer func() {
		if temp {
			_ = cs.Close()
		}
	}()

	res, err := cs.ListTools(pctx, nil)
	if err != nil {
		e.lastError = err.Error()
		if isNetworkOrVPNError(err) {
			e.health = "vpn_unavailable"
		} else {
			e.health = "error"
		}
		return e.health, err
	}
	tools := make([]db.MCPToolInfo, 0, len(res.Tools))
	for _, t := range res.Tools {
		ro := e.cfg.Policy.ReadOnlySQL || isLikelyReadOnlyTool(t.Name)
		var schemaMap map[string]any
		if t.InputSchema != nil {
			if m, ok := t.InputSchema.(map[string]any); ok {
				schemaMap = m
			} else if raw, err := json.Marshal(t.InputSchema); err == nil {
				_ = json.Unmarshal(raw, &schemaMap)
			}
		}
		tools = append(tools, db.MCPToolInfo{
			Name:        t.Name,
			Description: t.Description,
			InputSchema: schemaMap,
			ReadOnly:    ro,
		})
	}
	e.tools = tools
	e.health = "online"
	e.lastError = ""
	return e.health, nil
}

// CallTool executes an MCP tool through the local zero-trust policy pipeline.
func (b *MCPBridge) CallTool(ctx context.Context, req daemonws.MCPCallRequest) daemonws.MCPCallResult {
	start := time.Now()
	b.callCount.Add(1)

	b.mu.RLock()
	e, ok := b.entries[req.MCPName]
	b.mu.RUnlock()
	if !ok {
		return daemonws.MCPCallResult{CallID: req.CallID, OK: false, Error: "未找到本地 MCP 服务: " + req.MCPName}
	}

	cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	for !e.mu.TryLock() {
		select {
		case <-cctx.Done():
			return daemonws.MCPCallResult{CallID: req.CallID, Error: "本机排队超时，未发送工具请求", LatencyMs: time.Since(start).Milliseconds()}
		case <-time.After(20 * time.Millisecond):
		}
	}
	defer e.mu.Unlock()

	if !e.cfg.Enabled {
		return daemonws.MCPCallResult{CallID: req.CallID, OK: false, Error: "该本地 MCP 服务已停用"}
	}

	// Local Policy Gate #1: SQL read-only AST validation (even if remote LLM is prompt-injected!)
	args := cloneMap(req.Args)
	if e.cfg.Policy.ReadOnlySQL {
		for k, v := range args {
			lk := strings.ToLower(k)
			if lk == "sql" || lk == "query" || lk == "statement" {
				if s, ok := v.(string); ok {
					safeSQL, err := guard.ValidateReadOnlySQL(s, 200)
					if err != nil {
						b.blockedCount.Add(1)
						return daemonws.MCPCallResult{
							CallID:    req.CallID,
							OK:        false,
							BlockedBy: "sql_readonly_ast",
							Error:     "本机安全闸门拦截非只读 SQL: " + err.Error(),
							LatencyMs: time.Since(start).Milliseconds(),
						}
					}
					args[k] = safeSQL
				}
			}
		}
	}

	// Local Policy Gate #2: Path jail enforcement
	if len(e.cfg.Policy.AllowedPaths) > 0 {
		for k, v := range args {
			lk := strings.ToLower(k)
			if strings.Contains(lk, "path") || strings.Contains(lk, "file") || strings.Contains(lk, "dir") {
				if p, ok := v.(string); ok && !isPathAllowed(p, e.cfg.Policy.AllowedPaths) {
					b.blockedCount.Add(1)
					return daemonws.MCPCallResult{
						CallID:    req.CallID,
						OK:        false,
						BlockedBy: "path_jail",
						Error:     "本机安全闸门拦截越界路径访问: " + p,
						LatencyMs: time.Since(start).Milliseconds(),
					}
				}
			}
		}
	}

	// Connect (lazy spawn on_demand or reuse persistent session)
	slog.Info("MCP queue released", "callId", req.CallID, "queueMs", time.Since(start).Milliseconds())
	cs, temporary, err := b.getOrConnectLocked(cctx, e)
	if err != nil {
		if isNetworkOrVPNError(err) {
			e.health = "vpn_unavailable"
		} else {
			e.health = "error"
		}
		e.lastError = err.Error()
		return daemonws.MCPCallResult{CallID: req.CallID, OK: false, Error: "连接本地 MCP 失败: " + err.Error(), LatencyMs: time.Since(start).Milliseconds()}
	}
	if temporary {
		e.session = cs
	}
	e.lastUsed = time.Now()
	slog.Info("MCP dispatch", "callId", req.CallID, "elapsedMs", time.Since(start).Milliseconds())
	res, err := cs.CallTool(cctx, &mcp.CallToolParams{
		Name:      req.ToolName,
		Arguments: args,
	})
	if err != nil {
		// Never replay a tool with unknown side effects. Closing stdio may wait for process exit.
		e.session = nil
		go func() { _ = cs.Close() }()
		return daemonws.MCPCallResult{CallID: req.CallID, Error: fmt.Sprintf("工具调用失败（%s，执行结果未确认）：%v", req.CallID, err), LatencyMs: time.Since(start).Milliseconds()}
	}
	var parts []string
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			parts = append(parts, tc.Text)
		} else {
			raw, _ := json.Marshal(c)
			parts = append(parts, string(raw))
		}
	}
	text := strings.Join(parts, "\n")

	// Local Policy Gate #3: Edge PII Redaction before leaving host PC!
	var redCount int64
	if e.cfg.Policy.RedactPII {
		rr := b.redactor.Redact(text)
		text = rr.Text
		redCount = rr.TotalHits
		if redCount > 0 {
			b.redactedCount.Add(redCount)
		}
	}

	// Local Policy Gate #4: Max output bytes cap
	maxB := e.cfg.Policy.MaxBytes
	if maxB <= 0 {
		maxB = 65536
	}
	if len(text) > maxB {
		text = text[:maxB] + "\n...[truncated by uniworker-agent local max_bytes policy]"
	}

	return daemonws.MCPCallResult{
		CallID:        req.CallID,
		OK:            !res.IsError,
		Content:       text,
		RedactedCount: redCount,
		LatencyMs:     time.Since(start).Milliseconds(),
	}
}

func (b *MCPBridge) getOrConnectLocked(ctx context.Context, e *mcpEntry) (*mcp.ClientSession, bool, error) {
	if e.session != nil {
		return e.session, false, nil
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "uniworker-agent", Version: agentVersion}, nil)
	var transport mcp.Transport
	switch e.cfg.Transport {
	case "stdio":
		if e.cfg.Command == "" {
			return nil, false, errors.New("stdio mcp missing command")
		}
		cmd := exec.Command(e.cfg.Command, e.cfg.Args...)
		if len(e.cfg.Env) > 0 {
			cmd.Env = os.Environ()
			for k, v := range e.cfg.Env {
				cmd.Env = append(cmd.Env, k+"="+v)
			}
		}
		transport = &mcp.CommandTransport{Command: cmd}
	case "streamable_http", "http":
		if e.cfg.Endpoint == "" {
			return nil, false, errors.New("http mcp missing endpoint")
		}
		transport = &mcp.StreamableClientTransport{Endpoint: e.cfg.Endpoint, MaxRetries: 1, DisableStandaloneSSE: true}
	default:
		return nil, false, fmt.Errorf("unsupported mcp transport: %s", e.cfg.Transport)
	}
	cs, err := client.Connect(ctx, transport, nil)
	if err != nil {
		return nil, false, err
	}
	// If on_demand during initial probe, caller passes temp handling or we keep warm until idle reaper
	if e.cfg.Lifecycle == "on_demand" && e.lastUsed.IsZero() {
		return cs, true, nil
	}
	e.session = cs
	e.lastUsed = time.Now()
	return cs, false, nil
}

func isPathAllowed(p string, roots []string) bool {
	absP, err := filepath.Abs(p)
	if err != nil {
		return false
	}
	for _, r := range roots {
		absR, err := filepath.Abs(r)
		if err != nil {
			continue
		}
		if absP == absR || strings.HasPrefix(absP, absR+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func isLikelyReadOnlyTool(name string) bool {
	l := strings.ToLower(name)
	for _, p := range []string{"list_", "get_", "read_", "describe_", "search_", "query_", "fetch_"} {
		if strings.HasPrefix(l, p) {
			return true
		}
	}
	return false
}

func isNetworkOrVPNError(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "timeout") || strings.Contains(s, "connection refused") ||
		strings.Contains(s, "network is unreachable") || strings.Contains(s, "no route to host") ||
		strings.Contains(s, "eof") || strings.Contains(s, "vpn")
}

func cloneMap(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
