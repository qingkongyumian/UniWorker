package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"uniworker/internal/db"
)

type DiscoveredMCP struct {
	Source    string            `json:"source"`
	Name      string            `json:"name"`
	Transport string            `json:"transport"` // stdio | streamable_http
	Command   string            `json:"command,omitempty"`
	Args      []string          `json:"args,omitempty"`
	Env       map[string]string `json:"env,omitempty"`
	Endpoint  string            `json:"endpoint,omitempty"`
}

// DiscoveredAgent represents a locally installed AI CLI or IDE runtime.
// Only bare binary names cross the local browser boundary.
type DiscoveredAgent struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Kind   string `json:"kind"`   // "cli" | "ide"
	Binary string `json:"binary"` // bare executable name only
}

func extraSearchDirs(home string) []string {
	candidates := []string{
		filepath.Join(home, ".local", "bin"),
		filepath.Join(home, ".qoder", "entry"),
		filepath.Join(home, ".qoder-cli"),
		filepath.Join(home, ".cargo", "bin"),
		filepath.Join(home, "go", "bin"),
		"/data/dev/tools/go/bin",
	}
	if nvmBins, err := filepath.Glob(filepath.Join(home, ".nvm", "versions", "node", "*", "bin")); err == nil && len(nvmBins) > 0 {
		sort.Sort(sort.Reverse(sort.StringSlice(nvmBins)))
		candidates = append(candidates, nvmBins...)
	}
	if appData := os.Getenv("APPDATA"); appData != "" {
		candidates = append(candidates, filepath.Join(appData, "npm"))
	}
	if localApp := os.Getenv("LOCALAPPDATA"); localApp != "" {
		candidates = append(candidates,
			filepath.Join(localApp, "Programs", "cursor", "resources", "app", "bin"),
			filepath.Join(localApp, "Programs", "Qoder", "bin"),
			filepath.Join(localApp, "Programs", "Trae", "bin"),
			filepath.Join(localApp, "Programs", "Windsurf", "bin"),
		)
	}
	if runtime.GOOS == "windows" {
		candidates = append(candidates, `D:\Qoder IDE\bin`)
	}
	dirs := make([]string, 0, len(candidates))
	seen := map[string]bool{}
	for _, d := range candidates {
		if d == "" || seen[d] {
			continue
		}
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			seen[d] = true
			dirs = append(dirs, d)
		}
	}
	return dirs
}

func lookToolPath(cmd string, extraDirs []string) (string, bool) {
	if p, err := exec.LookPath(cmd); err == nil {
		return p, true
	}
	names := []string{cmd}
	if runtime.GOOS == "windows" {
		names = append(names, cmd+".exe", cmd+".cmd", cmd+".bat")
	}
	for _, dir := range extraDirs {
		for _, n := range names {
			cand := filepath.Join(dir, n)
			if st, err := os.Stat(cand); err == nil && !st.IsDir() {
				return cand, true
			}
		}
	}
	return "", false
}

func detectLocalAgents() []DiscoveredAgent {
	home, _ := os.UserHomeDir()
	return detectLocalAgentsFromHome(home)
}

func detectLocalAgentsFromHome(home string) []DiscoveredAgent {
	extra := extraSearchDirs(home)
	specs := []DiscoveredAgent{
		{ID: "qodercli", Label: "Qoder CLI", Kind: "cli", Binary: "qodercli"},
		{ID: "qoderclicn", Label: "Qoder CLI (CN)", Kind: "cli", Binary: "qoderclicn"},
		{ID: "qoder", Label: "Qoder IDE", Kind: "ide", Binary: "qoder"},
		{ID: "codex", Label: "OpenAI Codex CLI", Kind: "cli", Binary: "codex"},
		{ID: "claude", Label: "Claude Code", Kind: "cli", Binary: "claude"},
		{ID: "agy", Label: "Antigravity CLI", Kind: "cli", Binary: "agy"},
		{ID: "cursor-agent", Label: "Cursor Agent CLI", Kind: "cli", Binary: "cursor-agent"},
		{ID: "cursor", Label: "Cursor IDE", Kind: "ide", Binary: "cursor"},
		{ID: "codebuddy", Label: "CodeBuddy CLI", Kind: "cli", Binary: "codebuddy"},
		{ID: "traecli", Label: "TRAE CLI", Kind: "cli", Binary: "traecli"},
		{ID: "trae", Label: "TRAE IDE", Kind: "ide", Binary: "trae"},
		{ID: "opencode", Label: "OpenCode CLI", Kind: "cli", Binary: "opencode"},
		{ID: "gemini", Label: "Gemini CLI", Kind: "cli", Binary: "gemini"},
		{ID: "qwen", Label: "Qwen Code CLI", Kind: "cli", Binary: "qwen"},
		{ID: "kimi", Label: "Kimi CLI", Kind: "cli", Binary: "kimi"},
		{ID: "copilot", Label: "GitHub Copilot CLI", Kind: "cli", Binary: "copilot"},
		{ID: "kiro-cli", Label: "Kiro CLI", Kind: "cli", Binary: "kiro-cli"},
		{ID: "aider", Label: "Aider CLI", Kind: "cli", Binary: "aider"},
	}
	out := make([]DiscoveredAgent, 0)
	for _, s := range specs {
		if _, ok := lookToolPath(s.Binary, extra); ok {
			out = append(out, s)
		}
	}
	return out
}

func detectLocalCLIs() []string {
	home, _ := os.UserHomeDir()
	extra := extraSearchDirs(home)
	seen := map[string]bool{}
	found := make([]string, 0, 16)
	add := func(id string) {
		if id != "" && !seen[id] {
			seen[id] = true
			found = append(found, id)
		}
	}
	for _, a := range detectLocalAgentsFromHome(home) {
		add(a.ID)
	}
	if _, ok := lookToolPath("dbx", extra); ok {
		add("dbx")
	} else if _, ok := lookToolPath("dbx-mcp", extra); ok {
		add("dbx")
	} else {
		for _, n := range []string{"dbx-mcp.exe", "dbx-mcp"} {
			if st, err := os.Stat(filepath.Join(home, ".dbx", "bin", n)); err == nil && !st.IsDir() {
				add("dbx")
				break
			}
		}
	}
	for _, c := range []string{"git", "python3", "python", "go", "node", "docker"} {
		if _, ok := lookToolPath(c, extra); ok {
			add(c)
		}
	}
	return found
}

// discoverLocalMCPs scans common local AI tool configs across Linux/macOS/Windows:
// Qoder (CLI/IDE/CN), Cursor, Claude Code/Desktop, VS Code, Antigravity/Gemini,
// Windsurf, CodeBuddy, TRAE, Kiro, Cline/Roo Code, Codex TOML, and PATH dbx/dbx-mcp.
// WITHOUT silently exposing them — callers explicitly authorize entries via UI or agent.yaml/mcp.d/.
func discoverLocalMCPs() []DiscoveredMCP {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	return discoverLocalMCPsFromHome(home)
}

func discoverLocalMCPsFromHome(home string) []DiscoveredMCP {
	out := make([]DiscoveredMCP, 0)
	seen := map[string]bool{}
	add := func(m DiscoveredMCP) {
		key := m.Name + ":" + m.Command + ":" + m.Endpoint
		if m.Name == "" || seen[key] {
			return
		}
		seen[key] = true
		out = append(out, m)
	}

	jsonCandidates := []struct {
		source string
		path   string
	}{
		{"qoder", filepath.Join(home, ".qoder", "mcp.json")},
		{"qoder-cn", filepath.Join(home, ".qoder-cn", "mcp.json")},
		{"qoder-linux", filepath.Join(home, ".config", "Qoder", "User", "mcp.json")},
		{"qoder-win", filepath.Join(home, "AppData", "Roaming", "Qoder", "User", "mcp.json")},
		{"qoder-ide-win", filepath.Join(home, "AppData", "Roaming", "Qoder", "SharedClientCache", "extension", "local", "mcp.json")},
		{"qoder-ide-linux", filepath.Join(home, ".config", "Qoder", "SharedClientCache", "extension", "local", "mcp.json")},
		{"qoder-ide-mac", filepath.Join(home, "Library", "Application Support", "Qoder", "SharedClientCache", "extension", "local", "mcp.json")},
		{"codebuddy", filepath.Join(home, ".codebuddy", "mcp.json")},
		{"trae", filepath.Join(home, ".trae", "mcp.json")},
		{"trae-win", filepath.Join(home, "AppData", "Roaming", "Trae", "User", "mcp.json")},
		{"kiro", filepath.Join(home, ".kiro", "settings", "mcp.json")},
		{"cursor", filepath.Join(home, ".cursor", "mcp.json")},
		{"claude-code", filepath.Join(home, ".claude.json")},
		{"claude-settings", filepath.Join(home, ".claude", "settings.json")},
		{"claude-desktop-linux", filepath.Join(home, ".config", "claude", "claude_desktop_config.json")},
		{"claude-desktop-win", filepath.Join(home, "AppData", "Roaming", "Claude", "claude_desktop_config.json")},
		{"claude-desktop-mac", filepath.Join(home, "Library", "Application Support", "Claude", "claude_desktop_config.json")},
		{"vscode-linux", filepath.Join(home, ".config", "Code", "User", "mcp.json")},
		{"vscode-win", filepath.Join(home, "AppData", "Roaming", "Code", "User", "mcp.json")},
		{"vscode-insiders-linux", filepath.Join(home, ".config", "Code - Insiders", "User", "mcp.json")},
		{"vscode-insiders-win", filepath.Join(home, "AppData", "Roaming", "Code - Insiders", "User", "mcp.json")},
		{"antigravity", filepath.Join(home, ".gemini", "antigravity", "mcp_config.json")},
		{"gemini", filepath.Join(home, ".gemini", "settings.json")},
		{"windsurf", filepath.Join(home, ".codeium", "windsurf", "mcp_config.json")},
	}
	for _, editor := range []string{"Code", "Cursor", "Qoder"} {
		for _, base := range []struct {
			tag string
			dir string
		}{
			{"win", filepath.Join(home, "AppData", "Roaming", editor, "User", "globalStorage")},
			{"linux", filepath.Join(home, ".config", editor, "User", "globalStorage")},
		} {
			jsonCandidates = append(jsonCandidates,
				struct {
					source string
					path   string
				}{"cline-" + strings.ToLower(editor) + "-" + base.tag, filepath.Join(base.dir, "saoudrizwan.claude-dev", "settings", "cline_mcp_settings.json")},
				struct {
					source string
					path   string
				}{"roo-" + strings.ToLower(editor) + "-" + base.tag, filepath.Join(base.dir, "rooveterinaryinc.roo-cline", "settings", "mcp_settings.json")},
			)
		}
	}
	for _, c := range jsonCandidates {
		raw, err := os.ReadFile(c.path)
		if err != nil {
			continue
		}
		for _, m := range parseMCPJSONConfig(c.source, raw) {
			add(m)
		}
	}

	// Codex CLI TOML config (~/.codex/config.toml)
	if raw, err := os.ReadFile(filepath.Join(home, ".codex", "config.toml")); err == nil {
		for _, m := range parseCodexTOML("codex", string(raw)) {
			add(m)
		}
	}

	extra := extraSearchDirs(home)
	if p, ok := lookToolPath("dbx", extra); ok {
		add(DiscoveredMCP{
			Source: "PATH", Name: "dbx", Transport: "stdio", Command: p, Args: []string{"mcp"},
		})
	}
	// Windows ships the MCP server as a standalone dbx-mcp(.exe) (no `dbx mcp` subcommand).
	dbxMCP := ""
	if p, ok := lookToolPath("dbx-mcp", extra); ok {
		dbxMCP = p
	} else {
		for _, n := range []string{"dbx-mcp.exe", "dbx-mcp"} {
			cand := filepath.Join(home, ".dbx", "bin", n)
			if st, err := os.Stat(cand); err == nil && !st.IsDir() {
				dbxMCP = cand
				break
			}
		}
	}
	if dbxMCP != "" {
		add(DiscoveredMCP{Source: "dbx-mcp", Name: "dbx", Transport: "stdio", Command: dbxMCP})
	}
	return out
}

// parseMCPJSONConfig supports both standard {"mcpServers": {...}} and VS Code {"servers": {...}},
// and handles url / httpUrl / command / args / env fields.
func parseMCPJSONConfig(source string, raw []byte) []DiscoveredMCP {
	type entry struct {
		Command string            `json:"command"`
		Args    []string          `json:"args"`
		Env     map[string]string `json:"env"`
		URL     string            `json:"url"`
		HTTPURL string            `json:"httpUrl"`
		Type    string            `json:"type"`
	}
	var doc struct {
		MCPServers map[string]entry `json:"mcpServers"`
		Servers    map[string]entry `json:"servers"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil
	}
	merged := make(map[string]entry, len(doc.MCPServers)+len(doc.Servers))
	for k, v := range doc.Servers {
		merged[k] = v
	}
	for k, v := range doc.MCPServers {
		merged[k] = v
	}
	out := make([]DiscoveredMCP, 0, len(merged))
	for name, e := range merged {
		ep := e.URL
		if ep == "" {
			ep = e.HTTPURL
		}
		if ep != "" {
			out = append(out, DiscoveredMCP{
				Source: source, Name: name, Transport: "streamable_http", Endpoint: ep, Env: e.Env,
			})
		} else if e.Command != "" {
			out = append(out, DiscoveredMCP{
				Source: source, Name: name, Transport: "stdio", Command: e.Command, Args: e.Args, Env: e.Env,
			})
		}
	}
	return out
}

// parseCodexTOML parses [mcp_servers.<name>] sections from ~/.codex/config.toml without extra deps.
func parseCodexTOML(source, content string) []DiscoveredMCP {
	var cur *DiscoveredMCP
	var out []DiscoveredMCP
	flush := func() {
		if cur != nil && cur.Name != "" && (cur.Command != "" || cur.Endpoint != "") {
			if cur.Transport == "" {
				if cur.Endpoint != "" {
					cur.Transport = "streamable_http"
				} else {
					cur.Transport = "stdio"
				}
			}
			out = append(out, *cur)
		}
		cur = nil
	}
	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			sec := strings.TrimSpace(line[1 : len(line)-1])
			if strings.HasPrefix(sec, "mcp_servers.") {
				name := strings.Trim(strings.TrimPrefix(sec, "mcp_servers."), `" '`)
				if !strings.Contains(name, ".") {
					flush()
					cur = &DiscoveredMCP{Source: source, Name: name}
					continue
				}
			}
			flush()
			continue
		}
		if cur == nil {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			continue
		}
		k := strings.TrimSpace(line[:eq])
		v := strings.TrimSpace(line[eq+1:])
		switch k {
		case "command":
			cur.Command = unquoteTOML(v)
		case "url":
			cur.Endpoint = unquoteTOML(v)
		case "args":
			if strings.HasPrefix(v, "[") && strings.HasSuffix(v, "]") {
				inner := strings.TrimSpace(v[1 : len(v)-1])
				if inner != "" {
					for _, part := range strings.Split(inner, ",") {
						s := unquoteTOML(strings.TrimSpace(part))
						if s != "" {
							cur.Args = append(cur.Args, s)
						}
					}
				}
			}
		}
	}
	flush()
	return out
}

func unquoteTOML(s string) string {
	return strings.Trim(s, `" '`)
}

func defaultSafePolicyForName(name string) db.MCPPolicyConfig {
	low := strings.ToLower(name)
	isDB := strings.Contains(low, "db") || strings.Contains(low, "sql") || strings.Contains(low, "pg") || strings.Contains(low, "mysql")
	return db.MCPPolicyConfig{
		ReadOnlySQL: isDB,
		RedactPII:   true,
		RequireHITL: !isDB,
		MaxBytes:    65536,
	}
}

// Only metadata crosses the local browser boundary. Resolve commands and
// environment from disk again when the user confirms an import.
type candidate struct {
	Source    string `json:"source"`
	Name      string `json:"name"`
	Transport string `json:"transport"`
	// Display-only hints for the import dialog; never used to resolve what gets imported.
	Exec   string             `json:"exec,omitempty"` // executable file name only (no path, args or env)
	Policy db.MCPPolicyConfig `json:"policy"`
}

func (c candidate) key() [3]string { return [3]string{c.Source, c.Name, c.Transport} }

func execHint(d DiscoveredMCP) string {
	if d.Transport == "stdio" {
		base := d.Command
		if i := strings.LastIndexAny(base, `/\`); i >= 0 {
			base = base[i+1:]
		}
		return base
	}
	return "远程 HTTP 服务"
}

func summaries(items []DiscoveredMCP) []candidate {
	out := make([]candidate, 0, len(items))
	for _, d := range items {
		out = append(out, candidate{Source: d.Source, Name: d.Name, Transport: d.Transport, Exec: execHint(d), Policy: defaultSafePolicyForName(d.Name)})
	}
	return out
}
func resolveCandidate(c candidate, items []DiscoveredMCP) (DiscoveredMCP, bool) {
	var found DiscoveredMCP
	n := 0
	for _, d := range items {
		if c.key() == (candidate{Source: d.Source, Name: d.Name, Transport: d.Transport}).key() {
			found = d
			n++
		}
	}
	return found, n == 1 && c.Name != ""
}
