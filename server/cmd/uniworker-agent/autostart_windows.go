//go:build windows

package main

import (
	"fmt"
	"os/exec"
	"strings"
)

const winRunKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
const winRunVal = "UniWorkerAgent"

func installAutostart(mode, exePath, cfgPath string) (string, error) {
	if mode == "system" {
		cmd := fmt.Sprintf(`"%s" run -config "%s"`, exePath, cfgPath)
		out, err := exec.Command("schtasks", "/Create", "/F", "/SC", "ONSTART", "/RL", "HIGHEST", "/TN", "UniWorkerAgent", "/TR", cmd).CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("schtasks system install failed: %v (%s)", err, strings.TrimSpace(string(out)))
		}
		return `TaskScheduler\UniWorkerAgent`, nil
	}
	// Default: per-user HKCU Run key (no UAC needed, inherits user VPN & MCP configs!)
	cmd := fmt.Sprintf(`"%s" run -config "%s"`, exePath, cfgPath)
	out, err := exec.Command("reg", "add", winRunKey, "/v", winRunVal, "/t", "REG_SZ", "/d", cmd, "/f").CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("reg add failed: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	return winRunKey + `\` + winRunVal, nil
}

func uninstallAutostart() (string, error) {
	_ = exec.Command("reg", "delete", winRunKey, "/v", winRunVal, "/f").Run()
	_ = exec.Command("schtasks", "/Delete", "/F", "/TN", "UniWorkerAgent").Run()
	return winRunKey + `\` + winRunVal, nil
}

func autostartStatus() string {
	out, err := exec.Command("reg", "query", winRunKey, "/v", winRunVal).CombinedOutput()
	if err == nil && strings.Contains(string(out), winRunVal) {
		return "enabled (" + winRunKey + `\` + winRunVal + ")"
	}
	return "disabled"
}
