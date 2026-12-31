//go:build !linux && !windows

package main

import "errors"

func installAutostart(_, _, _ string) (string, error) {
	return "", errors.New("autostart not implemented for this OS")
}

func uninstallAutostart() (string, error) {
	return "", errors.New("autostart not implemented for this OS")
}

func autostartStatus() string {
	return "unsupported"
}
