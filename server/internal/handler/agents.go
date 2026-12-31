package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"uniworker/internal/daemonws"
	"uniworker/internal/db"
)

// handleAgentMatrix lists every host the caller can see with the agent runtimes installed on it.
func (s *Server) handleAgentMatrix(w http.ResponseWriter, r *http.Request) {
	runners, err := s.Store.ListRunners(r.Context())
	if err != nil {
		writeErr(w, 500, "读取电脑失败")
		return
	}
	p := s.currentPrincipal(r)
	rows := []db.AgentMatrixRow{}
	for i := range runners {
		if p.Role != "admin" && !daemonws.CanAccessRunner(&runners[i], p) {
			continue
		}
		instances, err := s.Store.RunnerAgents(r.Context(), runners[i].ID)
		if err != nil {
			writeErr(w, 500, "读取 Agent 实例失败")
			return
		}
		rows = append(rows, db.AgentMatrixRow{
			RunnerID:    runners[i].ID,
			RunnerName:  runners[i].Name,
			NetworkZone: runners[i].NetworkZone,
			Status:      runners[i].Status,
			Instances:   instances,
		})
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"hosts": rows})
}

// handleRunnerAgents lists the agent instances of one host.
func (s *Server) handleRunnerAgents(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	runners, err := s.Store.ListRunners(r.Context())
	if err != nil {
		writeErr(w, 500, "读取电脑失败")
		return
	}
	p := s.currentPrincipal(r)
	for i := range runners {
		if runners[i].ID != id {
			continue
		}
		if p.Role != "admin" && !daemonws.CanAccessRunner(&runners[i], p) {
			writeErr(w, 403, "无权查看此电脑")
			return
		}
		instances, err := s.Store.RunnerAgents(r.Context(), id)
		if err != nil {
			writeErr(w, 500, "读取 Agent 实例失败")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, 200, map[string]any{"instances": instances})
		return
	}
	writeErr(w, 404, "电脑不存在")
}

// handleAgentCatalog reads or updates the workspace-wide agent catalog. The catalog is what makes
// "版本落后" (drift) meaningful, so it is admin-only on write.
func (s *Server) handleAgentCatalog(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		list, err := s.Store.AgentCatalog(r.Context())
		if err != nil {
			writeErr(w, 500, "读取 Agent 目录失败")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, 200, map[string]any{"catalog": list})
		return
	}
	var body db.AgentCatalogEntry
	if json.NewDecoder(r.Body).Decode(&body) != nil {
		writeErr(w, 400, "请求无效")
		return
	}
	if err := s.Store.SaveAgentCatalog(r.Context(), body); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	p := s.currentPrincipal(r)
	s.Store.AppendAudit(r.Context(), p.UserID, p.DisplayName, "agent.catalog.saved", "agent", body.AgentKey, body.LatestVersion)
	writeJSON(w, 200, map[string]string{"agentKey": body.AgentKey})
}

// validateSandboxDir keeps a server-side agent inside the configured allow-list. Without a
// configured root no sandbox directory may be set at all.
func (s *Server) validateSandboxDir(dir string) error {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return nil
	}
	if strings.Contains(dir, "..") {
		return errors.New("沙箱目录不能包含 ..")
	}
	roots := s.Cfg.AgentSandboxRoots
	if len(roots) == 0 {
		return errors.New("未配置 UNIWORKER_AGENT_SANDBOX_ROOTS，拒绝设置沙箱目录")
	}
	clean := filepath.Clean(dir)
	for _, root := range roots {
		base := filepath.Clean(strings.TrimSpace(root))
		if base == "" {
			continue
		}
		if clean == base || strings.HasPrefix(clean, base+string(filepath.Separator)) {
			return nil
		}
	}
	return errors.New("沙箱目录必须落在白名单根内")
}

// handleServerAgents lists or registers the agent runtimes installed on the server itself.
// The response never contains a credential — only whether one is configured.
func (s *Server) handleServerAgents(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		list, err := s.Store.ServerAgents(r.Context())
		if err != nil {
			writeErr(w, 500, "读取服务端 Agent 失败")
			return
		}
		keyConfigured := s.Store.GetSetting(r.Context(), "llm_api_key") != ""
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, 200, map[string]any{"agents": list, "keyConfigured": keyConfigured})
		return
	}
	var body db.ServerAgent
	if json.NewDecoder(r.Body).Decode(&body) != nil {
		writeErr(w, 400, "请求无效")
		return
	}
	if err := s.validateSandboxDir(body.SandboxDir); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if err := s.Store.SaveServerAgent(r.Context(), body); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	p := s.currentPrincipal(r)
	s.Store.AppendAudit(r.Context(), p.UserID, p.DisplayName, "server.agent.registered", "server_agent", body.ID, body.Binary)
	writeJSON(w, 200, map[string]string{"id": body.ID})
}

// handleServerAgentArchive archives or restores a server-side agent.
func (s *Server) handleServerAgentArchive(archived bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		if err := s.Store.SetServerAgentArchived(r.Context(), id, archived); err != nil {
			writeErr(w, 404, err.Error())
			return
		}
		p := s.currentPrincipal(r)
		action := "server.agent.restored"
		if archived {
			action = "server.agent.archived"
		}
		s.Store.AppendAudit(r.Context(), p.UserID, p.DisplayName, action, "server_agent", id, "")
		writeJSON(w, 200, map[string]string{"id": id})
	}
}

// handleServerAgentProbe resolves the binary and asks it for its version. It runs the registered
// binary with no arguments beyond --version, no credentials in the environment and a short
// timeout; nothing it prints is stored except the version string.
func (s *Server) handleServerAgentProbe(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	list, err := s.Store.ServerAgents(r.Context())
	if err != nil {
		writeErr(w, 500, "读取服务端 Agent 失败")
		return
	}
	var agent *db.ServerAgent
	for i := range list {
		if list[i].ID == id {
			agent = &list[i]
			break
		}
	}
	if agent == nil {
		writeErr(w, 404, "服务端 Agent 不存在")
		return
	}
	p := s.currentPrincipal(r)
	s.Store.AppendAudit(r.Context(), p.UserID, p.DisplayName, "server.agent.probe", "server_agent", id, agent.Binary)

	path, err := exec.LookPath(agent.Binary)
	if err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "error": "未找到可执行文件"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "--version").Output()
	version := strings.TrimSpace(string(out))
	if err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "path": path, "error": "无法读取版本"})
		return
	}
	agent.Version = version
	agent.Path = path
	if err := s.Store.SaveServerAgent(r.Context(), *agent); err != nil {
		writeErr(w, 500, "保存探活结果失败")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "path": path, "version": version})
}
