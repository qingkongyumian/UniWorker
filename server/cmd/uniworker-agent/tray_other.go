//go:build !windows

package main

import (
	"context"
	"os/exec"
)

type trayCallbacks struct {
	UIURL     string
	CloudURL  string
	LogPath   string
	Connected func() bool
	OnProbe   func()
	OnQuit    func()
}

func startSystemTray(_ context.Context, _ trayCallbacks) {}

func openBrowser(u string) {
	if u == "" {
		return
	}
	_ = exec.Command("xdg-open", u).Start()
}
