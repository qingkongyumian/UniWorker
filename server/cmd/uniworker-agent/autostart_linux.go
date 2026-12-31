//go:build linux

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const managedMarker = "# Managed by UniWorker (uniworker-agent service); remove with 'uniworker-agent service uninstall'"

func installAutostart(mode, exePath, cfgPath string) (string, error) {
	pathEnv := os.Getenv("PATH")
	execLine := fmt.Sprintf("%s run -config %s", exePath, cfgPath)
	if mode == "system" {
		unitPath := "/etc/systemd/system/uniworker-agent.service"
		content := fmt.Sprintf("%s\n[Unit]\nDescription=UniWorker Zero-Trust Edge Agent\nAfter=network-online.target\n\n[Service]\nType=simple\nEnvironment=PATH=%s\nExecStart=%s\nRestart=always\nRestartSec=5\n\n[Install]\nWantedBy=multi-user.target\n", managedMarker, pathEnv, execLine)
		if err := os.WriteFile(unitPath, []byte(content), 0o644); err != nil {
			return "", fmt.Errorf("write %s (try sudo for --service-mode=system): %w", unitPath, err)
		}
		_ = exec.Command("systemctl", "daemon-reload").Run()
		_ = exec.Command("systemctl", "enable", "--now", "uniworker-agent.service").Run()
		return unitPath, nil
	}

	home, _ := os.UserHomeDir()
	// Prefer systemd --user; fall back to XDG ~/.config/autostart/*.desktop
	if err := exec.Command("systemctl", "--user", "show-environment").Run(); err == nil {
		dir := filepath.Join(home, ".config", "systemd", "user")
		_ = os.MkdirAll(dir, 0o755)
		unitPath := filepath.Join(dir, "uniworker-agent.service")
		if b, err := os.ReadFile(unitPath); err == nil && !strings.Contains(string(b), managedMarker) {
			return "", fmt.Errorf("refusing to overwrite unmanaged file: %s", unitPath)
		}
		content := fmt.Sprintf("%s\n[Unit]\nDescription=UniWorker Zero-Trust Edge Agent (User)\nAfter=default.target\n\n[Service]\nType=simple\nEnvironment=PATH=%s\nExecStart=%s\nRestart=always\nRestartSec=5\n\n[Install]\nWantedBy=default.target\n", managedMarker, pathEnv, execLine)
		if err := os.WriteFile(unitPath, []byte(content), 0o644); err != nil {
			return "", err
		}
		_ = exec.Command("systemctl", "--user", "daemon-reload").Run()
		_ = exec.Command("systemctl", "--user", "enable", "--now", "uniworker-agent.service").Run()
		return unitPath, nil
	}

	dir := filepath.Join(home, ".config", "autostart")
	_ = os.MkdirAll(dir, 0o755)
	desktopPath := filepath.Join(dir, "uniworker-agent.desktop")
	if b, err := os.ReadFile(desktopPath); err == nil && !strings.Contains(string(b), managedMarker) {
		return "", fmt.Errorf("refusing to overwrite unmanaged file: %s", desktopPath)
	}
	content := fmt.Sprintf("%s\n[Desktop Entry]\nType=Application\nName=UniWorker Edge Agent\nExec=%s\nX-GNOME-Autostart-enabled=true\n", managedMarker, execLine)
	if err := os.WriteFile(desktopPath, []byte(content), 0o644); err != nil {
		return "", err
	}
	return desktopPath, nil
}

func uninstallAutostart() (string, error) {
	home, _ := os.UserHomeDir()
	removed := []string{}
	for _, p := range []string{
		filepath.Join(home, ".config", "systemd", "user", "uniworker-agent.service"),
		filepath.Join(home, ".config", "autostart", "uniworker-agent.desktop"),
	} {
		if b, err := os.ReadFile(p); err == nil && strings.Contains(string(b), managedMarker) {
			if strings.Contains(p, "systemd/user") {
				_ = exec.Command("systemctl", "--user", "disable", "--now", "uniworker-agent.service").Run()
			}
			_ = os.Remove(p)
			removed = append(removed, p)
		}
	}
	if len(removed) == 0 {
		return "none", nil
	}
	return strings.Join(removed, ", "), nil
}

func autostartStatus() string {
	home, _ := os.UserHomeDir()
	for _, p := range []string{
		filepath.Join(home, ".config", "systemd", "user", "uniworker-agent.service"),
		filepath.Join(home, ".config", "autostart", "uniworker-agent.desktop"),
		"/etc/systemd/system/uniworker-agent.service",
	} {
		if _, err := os.Stat(p); err == nil {
			return "enabled (" + p + ")"
		}
	}
	return "disabled"
}
