package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"uniworker/internal/daemonws"
	"uniworker/internal/db"
)

const agentVersion = "v1.2.0-zt"

type AgentConfig struct {
	ServerURL         string         `yaml:"server_url" json:"serverUrl"`
	ServerPublicKey   string         `yaml:"server_public_key,omitempty" json:"serverPublicKey,omitempty"`
	ServerFingerprint string         `yaml:"server_fingerprint,omitempty" json:"serverFingerprint,omitempty"`
	RunnerID          string         `yaml:"runner_id" json:"runnerId"`
	Name          string         `yaml:"name" json:"name"`
	Kind          string         `yaml:"kind" json:"kind"`
	NetworkZone   string         `yaml:"network_zone" json:"networkZone"`
	LocalUIAddr   string         `yaml:"local_ui_addr" json:"localUiAddr"` // e.g. 127.0.0.1:19876, or "off"
	InsecureLocal bool           `yaml:"insecure_local" json:"insecureLocal"`
	TLSCAFile     string         `yaml:"tls_ca_file,omitempty" json:"tlsCaFile,omitempty"`
	TLSPinSHA256  string         `yaml:"tls_pin_sha256,omitempty" json:"tlsPinSha256,omitempty"`
	HeartbeatSec  int            `yaml:"heartbeat_sec,omitempty" json:"heartbeatSec,omitempty"`
	MCPServers    []MCPServerCfg `yaml:"mcp_servers" json:"mcpServers"`
}

type MCPServerCfg struct {
	Name             string             `yaml:"name" json:"name"`
	Enabled          bool               `yaml:"enabled" json:"enabled"`
	Transport        string             `yaml:"transport" json:"transport"` // stdio | streamable_http
	Command          string             `yaml:"command,omitempty" json:"command,omitempty"`
	Args             []string           `yaml:"args,omitempty" json:"args,omitempty"`
	Env              map[string]string  `yaml:"env,omitempty" json:"env,omitempty"`
	Endpoint         string             `yaml:"endpoint,omitempty" json:"endpoint,omitempty"`
	Lifecycle        string             `yaml:"lifecycle" json:"lifecycle"` // on_demand | persistent
	IdleTimeoutSec   int                `yaml:"idle_timeout_sec,omitempty" json:"idleTimeoutSec,omitempty"`
	ProbeIntervalSec int                `yaml:"probe_interval_sec,omitempty" json:"probeIntervalSec,omitempty"`
	Cron             string             `yaml:"cron,omitempty" json:"cron,omitempty"`
	Policy           db.MCPPolicyConfig `yaml:"policy" json:"policy"`
}

func defaultConfigDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ".uniworker"
	}
	return filepath.Join(home, ".uniworker")
}

func identityPath(dir string) string { return filepath.Join(dir, "identity.json") }
func configPath(dir string) string   { return filepath.Join(dir, "agent.yaml") }
func dropInDir(dir string) string    { return filepath.Join(dir, "mcp.d") }
func uiTokenPath(dir string) string  { return filepath.Join(dir, "local_ui.token") }

// loadDropInMCPs reads <cfgDir>/mcp.d/*.{json,yaml,yml} so users can drop custom MCP files
// in and have them hot-loaded automatically within 2 seconds (no restart needed).
func loadDropInMCPs(cfgDir string) []MCPServerCfg {
	dir := dropInDir(cfgDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	out := make([]MCPServerCfg, 0)
	for _, name := range names {
		ext := strings.ToLower(filepath.Ext(name))
		if ext != ".json" && ext != ".yaml" && ext != ".yml" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		if ext == ".json" {
			// Supports standard {"mcpServers": {...}} / {"servers": {...}} JSON OR a single MCPServerCfg object
			if found := parseMCPJSONConfig("mcp.d/"+name, raw); len(found) > 0 {
				for _, d := range found {
					out = append(out, MCPServerCfg{
						Name:             d.Name,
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
					})
				}
				continue
			}
			var single MCPServerCfg
			if err := json.Unmarshal(raw, &single); err == nil && single.Name != "" {
				out = append(out, single)
			}
			continue
		}
		// YAML: supports either a list of MCPServerCfg or a single MCPServerCfg object
		var list []MCPServerCfg
		if err := yaml.Unmarshal(raw, &list); err == nil && len(list) > 0 && list[0].Name != "" {
			out = append(out, list...)
			continue
		}
		var single MCPServerCfg
		if err := yaml.Unmarshal(raw, &single); err == nil && single.Name != "" {
			out = append(out, single)
		}
	}
	return out
}

func mergeEffectiveMCPs(cfg *AgentConfig, cfgDir string) []MCPServerCfg {
	out := make([]MCPServerCfg, 0, len(cfg.MCPServers))
	idx := map[string]int{}
	for _, m := range cfg.MCPServers {
		idx[m.Name] = len(out)
		out = append(out, m)
	}
	for _, d := range loadDropInMCPs(cfgDir) {
		if i, ok := idx[d.Name]; ok {
			out[i] = d // drop-in overrides same name cleanly
		} else {
			idx[d.Name] = len(out)
			out = append(out, d)
		}
	}
	tmp := AgentConfig{MCPServers: out}
	applyConfigDefaults(&tmp)
	return tmp.MCPServers
}

// configFingerprint computes a fast lightweight fingerprint of agent.yaml + mcp.d/* for zero-CGO hot reload.
func configFingerprint(cfgPath, cfgDir string) string {
	var b strings.Builder
	if fi, err := os.Stat(cfgPath); err == nil {
		fmt.Fprintf(&b, "main:%d:%d;", fi.ModTime().UnixNano(), fi.Size())
	}
	dir := dropInDir(cfgDir)
	if entries, err := os.ReadDir(dir); err == nil {
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			if fi, err := e.Info(); err == nil {
				fmt.Fprintf(&b, "%s:%d:%d;", e.Name(), fi.ModTime().UnixNano(), fi.Size())
			}
		}
	}
	return b.String()
}

func loadOrCreateIdentity(dir string) (daemonws.IdentityKeyPair, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return daemonws.IdentityKeyPair{}, err
	}
	p := identityPath(dir)
	if data, err := os.ReadFile(p); err == nil {
		var kp daemonws.IdentityKeyPair
		if err := json.Unmarshal(data, &kp); err == nil && kp.PublicKey != "" && kp.PrivateKey != "" {
			return kp, nil
		}
	}
	kp, err := daemonws.GenerateIdentityKey()
	if err != nil {
		return daemonws.IdentityKeyPair{}, err
	}
	raw, _ := json.MarshalIndent(kp, "", "  ")
	if err := os.WriteFile(p, raw, 0o600); err != nil {
		return daemonws.IdentityKeyPair{}, err
	}
	return kp, nil
}

func loadConfig(path string) (*AgentConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg AgentConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	applyConfigDefaults(&cfg)
	return &cfg, nil
}

func saveConfig(path string, cfg *AgentConfig) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	applyConfigDefaults(cfg)
	raw, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}

func applyConfigDefaults(cfg *AgentConfig) {
	if cfg.Kind == "" {
		cfg.Kind = "local_daemon"
	}
	if cfg.NetworkZone == "" {
		cfg.NetworkZone = "office-dev"
	}
	if cfg.LocalUIAddr == "" {
		cfg.LocalUIAddr = "127.0.0.1:19876"
	}
	if cfg.HeartbeatSec <= 0 {
		cfg.HeartbeatSec = 15
	}
	for i := range cfg.MCPServers {
		if cfg.MCPServers[i].Transport == "" {
			if cfg.MCPServers[i].Endpoint != "" {
				cfg.MCPServers[i].Transport = "streamable_http"
			} else {
				cfg.MCPServers[i].Transport = "stdio"
			}
		}
		if cfg.MCPServers[i].Lifecycle == "" {
			cfg.MCPServers[i].Lifecycle = "on_demand"
		}
		if cfg.MCPServers[i].IdleTimeoutSec <= 0 {
			cfg.MCPServers[i].IdleTimeoutSec = 300
		}
		if cfg.MCPServers[i].ProbeIntervalSec <= 0 {
			cfg.MCPServers[i].ProbeIntervalSec = 60
		}
		if cfg.MCPServers[i].Policy.MaxBytes <= 0 {
			cfg.MCPServers[i].Policy.MaxBytes = 65536
		}
	}
}
