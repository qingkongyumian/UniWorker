package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"uniworker/internal/daemonws"
)

var errAlreadyRunning = errors.New("agent already running")

// startLocalServer starts the loopback-only (127.0.0.1) ultra-lightweight management Web UI,
// hot MCP import/add/toggle/delete endpoints (zero-restart), A2A Agent Card (/.well-known/agent-card.json),
// MCP Registry metadata (/.well-known/mcp/server.json), and Bearer-authenticated MCP gateway (/mcp).
// Zero extra memory when no browser is open (~20 KB static HTML embedded directly in binary).
func startLocalServer(ctx context.Context, cfg *AgentConfig, cfgPath, cfgDir string, bridge *MCPBridge, reloadFn func() error, statusFn func() map[string]any) (string, string, error) {
	if strings.EqualFold(cfg.LocalUIAddr, "off") || strings.TrimSpace(cfg.LocalUIAddr) == "" {
		return "", "", nil
	}
	if !validUIAddress(cfg.LocalUIAddr) {
		return "", "", fmt.Errorf("invalid local UI loopback address")
	}
	token, err := daemonws.RandomNonceB64(24)
	if err != nil {
		return "", "", err
	}
	token = strings.NewReplacer("+", "A", "/", "B", "=", "").Replace(token)

	mux := http.NewServeMux()

	// International Standard #1: A2A Agent Card
	mux.HandleFunc("/.well-known/agent-card.json", func(w http.ResponseWriter, _ *http.Request) {
		snaps := bridge.Snapshot()
		skills := make([]map[string]any, 0)
		for _, m := range snaps {
			if !m.Enabled {
				continue
			}
			for _, t := range m.Tools {
				skills = append(skills, map[string]any{
					"id":          fmt.Sprintf("%s.%s", m.MCPName, t.Name),
					"name":        t.Name,
					"description": t.Description,
					"tags":        []string{m.MCPName, m.Transport, cfg.NetworkZone},
				})
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"protocolVersion": "0.3.0",
			"name":            cfg.Name,
			"description":     "UniWorker Zero-Trust Edge Daemon & Local MCP Gateway",
			"url":             "http://" + cfg.LocalUIAddr + "/mcp",
			"version":         agentVersion,
			"provider":        map[string]string{"organization": "UniWorker", "zone": cfg.NetworkZone},
			"capabilities":    map[string]any{"streaming": true, "pushNotifications": false, "e2eeTunnel": true},
			"securitySchemes": map[string]any{"bearerAuth": map[string]string{"type": "http", "scheme": "bearer"}},
			"skills":          skills,
		})
	})

	// International Standard #2: Official MCP Registry server.json metadata
	mux.HandleFunc("/.well-known/mcp/server.json", func(w http.ResponseWriter, _ *http.Request) {
		snaps := bridge.Snapshot()
		srvNames := make([]string, 0, len(snaps))
		for _, m := range snaps {
			if m.Enabled {
				srvNames = append(srvNames, m.MCPName)
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"$schema":     "https://static.modelcontextprotocol.io/schemas/2025-12-11/server.schema.json",
			"name":        "io.uniworker.edge/" + cfg.RunnerID,
			"description": fmt.Sprintf("UniWorker Local Zero-Trust MCP Gateway (%s) exposing: %s", cfg.NetworkZone, strings.Join(srvNames, ", ")),
			"version":     agentVersion,
			"remotes": []map[string]any{{
				"type":    "streamable-http",
				"url":     "http://" + cfg.LocalUIAddr + "/mcp",
				"headers": []map[string]any{{"name": "Authorization", "description": "Bearer <local_ui.token>", "isRequired": true, "isSecret": true}},
			}},
		})
	})

	// International Standard #3: Aggregated Bearer-authenticated MCP Streamable HTTP endpoint
	mcpSrv := mcp.NewServer(&mcp.Implementation{Name: "uniworker-agent-gateway", Version: agentVersion}, nil)
	type CallBridgedArgs struct {
		MCPName  string         `json:"mcp_name"`
		ToolName string         `json:"tool_name"`
		Args     map[string]any `json:"args"`
	}
	mcp.AddTool(mcpSrv, &mcp.Tool{
		Name:        "list_local_mcps",
		Description: "列出本机 uniworker-agent 纳管的全部 MCP 服务与健康状态",
	}, func(_ context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		b, _ := json.MarshalIndent(bridge.Snapshot(), "", "  ")
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}, nil, nil
	})
	mcp.AddTool(mcpSrv, &mcp.Tool{
		Name:        "call_local_mcp_tool",
		Description: "经本地 SQL 只读 AST 与 PII 脱敏策略链调用受控本地 MCP 工具",
	}, func(rctx context.Context, _ *mcp.CallToolRequest, args CallBridgedArgs) (*mcp.CallToolResult, any, error) {
		res := bridge.CallTool(rctx, daemonws.MCPCallRequest{
			CallID: "local", MCPName: args.MCPName, ToolName: args.ToolName, Args: args.Args,
		})
		if !res.OK {
			return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: res.Error}}}, nil, nil
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: res.Content}}}, nil, nil
	})
	mcpHandler := mcp.NewStreamableHTTPHandler(func(_ *http.Request) *mcp.Server { return mcpSrv }, nil)
	mux.Handle("/mcp", requireLocalBearer(token, mcpHandler))

	// Local UI API (protected by Bearer token or ?ticket=<token>)
	mux.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		if !checkLocalToken(r, token) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		st := statusFn()
		st["mcps"] = bridge.Snapshot()
		st["stats"] = bridge.Stats()
		st["discovered"] = summaries(discoverLocalMCPs())
		st["agents"] = detectLocalAgents()
		st["clis"] = detectLocalCLIs()
		st["system"] = runtime.GOOS + "/" + runtime.GOARCH
		writeJSON(w, http.StatusOK, st)
	})

	mux.HandleFunc("/api/logs", func(w http.ResponseWriter, r *http.Request) {
		if !checkLocalToken(r, token) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		n, _ := strconv.Atoi(r.URL.Query().Get("n"))
		if n <= 0 || n > 500 {
			n = 200
		}
		writeJSON(w, http.StatusOK, map[string]any{"path": agentLog.Path(), "lines": agentLog.Tail(n)})
	})
	mux.HandleFunc("/api/probe", func(w http.ResponseWriter, r *http.Request) {
		if !checkLocalToken(r, token) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		snaps, err := bridge.ProbeAll(r.Context())
		slog.Info("local probe", "mcps", len(snaps), "err", errString(err))
		writeJSON(w, http.StatusOK, map[string]any{"mcps": snaps, "error": errString(err)})
	})

	// Hot import a discovered MCP (Qoder / dbx / Cursor / Claude / VS Code / Antigravity / Codex)
	mux.HandleFunc("/api/mcp/import", func(w http.ResponseWriter, r *http.Request) {
		if !checkLocalToken(r, token) || r.Method != http.MethodPost {
			http.Error(w, "unauthorized or bad method", http.StatusUnauthorized)
			return
		}
		var c candidate
		if err := json.NewDecoder(r.Body).Decode(&c); err != nil || strings.TrimSpace(c.Name) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid mcp payload"})
			return
		}
		d, ok := resolveCandidate(c, discoverLocalMCPs())
		if !ok {
			http.Error(w, "candidate unavailable", 409)
			return
		}
		item := MCPServerCfg{
			Name:             strings.TrimSpace(d.Name),
			Enabled:          true,
			Transport:        d.Transport,
			Command:          d.Command,
			Args:             d.Args,
			Env:              d.Env,
			Endpoint:         d.Endpoint,
			Lifecycle:        "on_demand",
			IdleTimeoutSec:   300,
			ProbeIntervalSec: 60,
			Policy:           defaultSafePolicyForName(d.Name),
		}
		if err := upsertConfigMCP(cfgPath, item); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if err := reloadFn(); err != nil {
			http.Error(w, "reload failed", 500)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "mcps": bridge.Snapshot()})
	})

	// Hot add/update any custom self-written MCP (stdio or streamable_http)
	mux.HandleFunc("/api/mcp/upsert", func(w http.ResponseWriter, r *http.Request) {
		if !checkLocalToken(r, token) || r.Method != http.MethodPost {
			http.Error(w, "unauthorized or bad method", http.StatusUnauthorized)
			return
		}
		var item MCPServerCfg
		if err := json.NewDecoder(r.Body).Decode(&item); err != nil || strings.TrimSpace(item.Name) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name required"})
			return
		}
		item.Name = strings.TrimSpace(item.Name)
		if err := upsertConfigMCP(cfgPath, item); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if err := reloadFn(); err != nil {
			http.Error(w, "reload failed", 500)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "mcps": bridge.Snapshot()})
	})

	// Hot toggle enabled state
	mux.HandleFunc("/api/mcp/toggle", func(w http.ResponseWriter, r *http.Request) {
		if !checkLocalToken(r, token) || r.Method != http.MethodPost {
			http.Error(w, "unauthorized or bad method", http.StatusUnauthorized)
			return
		}
		var body struct {
			Name    string `json:"name"`
			Enabled bool   `json:"enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Name == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name required"})
			return
		}
		latest, err := loadConfig(cfgPath)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		for i := range latest.MCPServers {
			if latest.MCPServers[i].Name == body.Name {
				latest.MCPServers[i].Enabled = body.Enabled
			}
		}
		if err := saveConfig(cfgPath, latest); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if err := reloadFn(); err != nil {
			http.Error(w, "reload failed", 500)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "mcps": bridge.Snapshot()})
	})

	// Hot delete MCP from agent.yaml
	mux.HandleFunc("/api/mcp/", func(w http.ResponseWriter, r *http.Request) {
		if !checkLocalToken(r, token) || r.Method != http.MethodDelete {
			http.Error(w, "unauthorized or bad method", http.StatusUnauthorized)
			return
		}
		name := strings.TrimPrefix(r.URL.Path, "/api/mcp/")
		if name == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name required"})
			return
		}
		latest, err := loadConfig(cfgPath)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		kept := make([]MCPServerCfg, 0, len(latest.MCPServers))
		for _, m := range latest.MCPServers {
			if m.Name != name {
				kept = append(kept, m)
			}
		}
		latest.MCPServers = kept
		if err := saveConfig(cfgPath, latest); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if err := reloadFn(); err != nil {
			http.Error(w, "reload failed", 500)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "mcps": bridge.Snapshot()})
	})

	mux.HandleFunc("/ui", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(localUIHTML))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/ui?"+r.URL.RawQuery, http.StatusFound)
			return
		}
		http.NotFound(w, r)
	})

	addr := cfg.LocalUIAddr
	if runtime.GOOS == "windows" && addr == "127.0.0.1:19876" {
		addr = "127.0.0.1:19877"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		if tokBytes, rerr := os.ReadFile(uiTokenPath(cfgDir)); rerr == nil {
			tok := strings.TrimSpace(string(tokBytes))
			if tok != "" {
				hc := &http.Client{Timeout: 1500 * time.Millisecond}
				req, _ := http.NewRequest(http.MethodGet, "http://"+addr+"/api/status", nil)
				req.Header.Set("Authorization", "Bearer "+tok)
				if resp, gerr := hc.Do(req); gerr == nil {
					_ = resp.Body.Close()
					if resp.StatusCode == http.StatusOK {
						return "", fmt.Sprintf("http://%s/ui#ticket=%s", addr, tok), errAlreadyRunning
					}
				}
			}
		}
		return "", "", err
	}
	if err = os.WriteFile(uiTokenPath(cfgDir)+".addr", []byte(ln.Addr().String()), 0600); err == nil {
		err = os.WriteFile(uiTokenPath(cfgDir), []byte(token), 0600)
	}
	if err != nil {
		ln.Close()
		return "", "", err
	}
	srv := &http.Server{Handler: mux}
	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			slog.Warn("local ui server stopped", "err", err)
		}
	}()
	uiURL := fmt.Sprintf("http://%s/ui#ticket=%s", ln.Addr().String(), token)
	return "http://" + ln.Addr().String(), uiURL, nil
}

func validUIAddress(addr string) bool {
	host, port, err := net.SplitHostPort(addr)
	_, e := strconv.ParseUint(port, 10, 16)
	return err == nil && e == nil && (host == "127.0.0.1" || host == "localhost" || host == "::1")
}

func upsertConfigMCP(cfgPath string, item MCPServerCfg) error {
	latest, err := loadConfig(cfgPath)
	if err != nil {
		latest = &AgentConfig{}
	}
	found := false
	for i := range latest.MCPServers {
		if latest.MCPServers[i].Name == item.Name {
			latest.MCPServers[i] = item
			found = true
			break
		}
	}
	if !found {
		latest.MCPServers = append(latest.MCPServers, item)
	}
	return saveConfig(cfgPath, latest)
}

func checkLocalToken(r *http.Request, expected string) bool {
	if q := r.URL.Query().Get("ticket"); q != "" && subtle.ConstantTimeCompare([]byte(q), []byte(expected)) == 1 {
		return true
	}
	authz := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	return authz != "" && subtle.ConstantTimeCompare([]byte(authz), []byte(expected)) == 1
}

func requireLocalBearer(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !checkLocalToken(r, token) {
			http.Error(w, "unauthorized: pass Authorization: Bearer <local_ui.token>", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
