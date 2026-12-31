package main

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	logMaxFileBytes = 2 << 20 // rotate agent.log at 2 MiB, keep one backup (agent.log.1)
	logRingLines    = 1000
)

// logSink fans every log line out to stderr (journald / console), a rotating file, and an
// in-memory ring buffer served by the local UI. Write failures on any sink are ignored so a
// hidden Windows process (no console) or a full disk never blocks the agent.
type logSink struct {
	mu      sync.Mutex
	path    string
	file    *os.File
	size    int64
	ring    []string
	partial string
}

var agentLog = &logSink{}

func logDir(cfgDir string) string { return filepath.Join(cfgDir, "logs") }

func setupLogging(cfgDir string) {
	dir := logDir(cfgDir)
	_ = os.MkdirAll(dir, 0o700)
	agentLog.mu.Lock()
	agentLog.path = filepath.Join(dir, "agent.log")
	agentLog.openLocked()
	agentLog.mu.Unlock()
	slog.SetDefault(slog.New(slog.NewTextHandler(agentLog, &slog.HandlerOptions{Level: slog.LevelInfo})))
}

func (s *logSink) openLocked() {
	if s.path == "" {
		return
	}
	f, err := os.OpenFile(s.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	if st, err := f.Stat(); err == nil {
		s.size = st.Size()
	}
	s.file = f
}

func (s *logSink) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _ = os.Stderr.Write(p)
	if s.file != nil {
		if s.size+int64(len(p)) > logMaxFileBytes {
			_ = s.file.Close()
			_ = os.Rename(s.path, s.path+".1")
			s.file = nil
			s.size = 0
			s.openLocked()
		}
		if s.file != nil {
			n, _ := s.file.Write(p)
			s.size += int64(n)
		}
	}
	text := s.partial + string(p)
	lines := strings.Split(text, "\n")
	s.partial = lines[len(lines)-1]
	for _, l := range lines[:len(lines)-1] {
		l = strings.TrimRight(l, "\r")
		if l == "" {
			continue
		}
		s.ring = append(s.ring, l)
	}
	if over := len(s.ring) - logRingLines; over > 0 {
		s.ring = append([]string(nil), s.ring[over:]...)
	}
	return len(p), nil
}

func (s *logSink) Tail(n int) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if n <= 0 || n > len(s.ring) {
		n = len(s.ring)
	}
	return append([]string(nil), s.ring[len(s.ring)-n:]...)
}

func (s *logSink) Path() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.path
}

var _ io.Writer = (*logSink)(nil)
