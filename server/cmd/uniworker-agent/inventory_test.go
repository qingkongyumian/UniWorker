package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInventoryPrivacy(t *testing.T) {
	d := DiscoveredMCP{Source: "client", Name: "query", Transport: "stdio", Command: "/opt/bin/tool.exe", Args: []string{"private"}, Env: map[string]string{"KEY": "private"}, Endpoint: "private"}
	items := []DiscoveredMCP{d}
	c := summaries(items)
	raw, _ := json.Marshal(c)
	if strings.Contains(string(raw), "private") {
		t.Fatal("private fields exposed")
	}
	if c[0].Exec != "tool.exe" {
		t.Fatalf("exec hint should be the bare file name, got %q", c[0].Exec)
	}
	if m, ok := resolveCandidate(c[0], items); !ok || m.Command != d.Command {
		t.Fatal("cannot import")
	}
	if _, ok := resolveCandidate(c[0], append(items, d)); ok {
		t.Fatal("ambiguous import")
	}
	if _, ok := resolveCandidate(c[0], nil); ok {
		t.Fatal("missing candidate")
	}
}
func TestUIAddress(t *testing.T) {
	for _, addr := range []string{"0.0.0.0:1", "localhost:80@example.org", "example.org:80", "127.0.0.1:70000"} {
		if validUIAddress(addr) {
			t.Fatal(addr)
		}
	}
	if !validUIAddress("127.0.0.1:19877") {
		t.Fatal("loopback")
	}
}

func TestDiscoverDbxMCPUnderHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("PATH", t.TempDir())
	bin := filepath.Join(home, ".dbx", "bin")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "dbx-mcp.exe"), []byte("x"), 0o700); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range discoverLocalMCPsFromHome(home) {
		if m.Name == "dbx" && strings.HasSuffix(m.Command, "dbx-mcp.exe") && len(m.Args) == 0 {
			found = true
		}
	}
	if !found {
		t.Fatal("dbx-mcp.exe under ~/.dbx/bin was not discovered")
	}
}

func TestDiscoverQoderSharedClientCacheAndAgents(t *testing.T) {
	home := t.TempDir()
	t.Setenv("PATH", t.TempDir())
	t.Setenv("APPDATA", "")
	t.Setenv("LOCALAPPDATA", "")

	qDir := filepath.Join(home, "AppData", "Roaming", "Qoder", "SharedClientCache", "extension", "local")
	if err := os.MkdirAll(qDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(qDir, "mcp.json"), []byte(`{"mcpServers":{"release-board":{"command":"npx","args":["-y","rb"]}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	localBin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(localBin, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, bin := range []string{"qodercli", "agy"} {
		if err := os.WriteFile(filepath.Join(localBin, bin), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	foundMCP := false
	for _, m := range discoverLocalMCPsFromHome(home) {
		if m.Name == "release-board" && m.Source == "qoder-ide-win" {
			foundMCP = true
		}
	}
	if !foundMCP {
		t.Fatal("expected release-board from Qoder SharedClientCache mcp.json")
	}

	agents := detectLocalAgentsFromHome(home)
	raw, _ := json.Marshal(agents)
	if strings.Contains(string(raw), home) {
		t.Fatalf("discovered agent leaked full filesystem path: %s", string(raw))
	}
	seen := map[string]bool{}
	for _, a := range agents {
		seen[a.ID] = true
	}
	if !seen["qodercli"] || !seen["agy"] {
		t.Fatalf("expected qodercli and agy in discovered agents, got %+v", agents)
	}
}
