package daemonws

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"

	"uniworker/internal/auth"
	"uniworker/internal/db"
)

type runnerSession struct {
	id          string
	ownerUserID string
	visibility  string
	sharedWith  []string
	maxConc     int
	conn        *websocket.Conn
	e2ee        *E2EESession
	writeMu     sync.Mutex

	activeCalls int
	callMu      sync.Mutex

	pendingMu     sync.Mutex
	pendingCalls  map[string]chan MCPCallResult
	pendingProbes map[string]chan ProbeResponse

	agentSyncMu    sync.Mutex
	lastAgentSync  time.Time
}

// allowAgentSync rate-limits agent inventory reports to once a minute per runner, so a
// misbehaving agent cannot turn the inventory into a write amplifier.
func (rs *runnerSession) allowAgentSync() bool {
	rs.agentSyncMu.Lock()
	defer rs.agentSyncMu.Unlock()
	if time.Since(rs.lastAgentSync) < time.Minute {
		return false
	}
	rs.lastAgentSync = time.Now()
	return true
}

func (rs *runnerSession) sendEncrypted(msgType string, payload any) error {
	rawPayload, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	inner, err := json.Marshal(InnerMessage{Type: msgType, Payload: rawPayload})
	if err != nil {
		return err
	}
	frame, err := rs.e2ee.Encrypt(inner)
	if err != nil {
		return err
	}
	frameBytes, err := json.Marshal(frame)
	if err != nil {
		return err
	}
	rs.writeMu.Lock()
	defer rs.writeMu.Unlock()
	return rs.conn.WriteJSON(Message{Type: "enc", Payload: frameBytes})
}

func (rs *runnerSession) acquireSlot() bool {
	rs.callMu.Lock()
	defer rs.callMu.Unlock()
	limit := rs.maxConc
	if limit <= 0 {
		limit = 2
	}
	if rs.activeCalls >= limit {
		return false
	}
	rs.activeCalls++
	return true
}

func (rs *runnerSession) releaseSlot() {
	rs.callMu.Lock()
	if rs.activeCalls > 0 {
		rs.activeCalls--
	}
	rs.callMu.Unlock()
}

func (rs *runnerSession) currentActive() int {
	rs.callMu.Lock()
	defer rs.callMu.Unlock()
	return rs.activeCalls
}

// Hub manages zero-trust outbound reverse WebSocket tunnels from developer machines and isolated edge networks.
// Center NEVER dials inward; runners dial out over WSS :443, authenticate with Ed25519 challenge-response,
// and wrap all subsequent RPC traffic in X25519 + AES-256-GCM E2EE envelopes.
type Hub struct {
	store     *db.Store
	upgrader  websocket.Upgrader
	mu        sync.RWMutex
	sessions  map[string]*runnerSession
	serverKP  IdentityKeyPair
	eventHook func(eventType string, data any)
}

func NewHub(store *db.Store) *Hub {
	return &Hub{
		store: store,
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool {
				origin := strings.TrimSpace(r.Header.Get("Origin"))
				if origin == "" {
					// Native Go uniworker-agent CLI does not send Origin header
					return true
				}
				u, err := url.Parse(origin)
				if err != nil {
					return false
				}
				return strings.EqualFold(u.Host, r.Host)
			},
		},
		sessions: make(map[string]*runnerSession),
	}
}

func (h *Hub) OnlineCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.sessions)
}

func (h *Hub) ActiveCalls(runnerID string) int {
	h.mu.RLock()
	rs, ok := h.sessions[runnerID]
	h.mu.RUnlock()
	if !ok {
		return 0
	}
	return rs.currentActive()
}

func (h *Hub) IsOnline(runnerID string) bool {
	h.mu.RLock()
	_, ok := h.sessions[runnerID]
	h.mu.RUnlock()
	return ok
}

func (h *Hub) SetEventHook(fn func(eventType string, data any)) {
	h.mu.Lock()
	h.eventHook = fn
	h.mu.Unlock()
}

func (h *Hub) emit(eventType string, data any) {
	h.mu.RLock()
	fn := h.eventHook
	h.mu.RUnlock()
	if fn != nil {
		fn(eventType, data)
	}
}

// EnsureServerIdentity loads or generates the center server's persistent Ed25519 host key
// so agents can verify the server's handshake signature and pin its fingerprint even over ws://.
func (h *Hub) EnsureServerIdentity(ctx context.Context) error {
	h.mu.RLock()
	ready := h.serverKP.PublicKey != "" && h.serverKP.PrivateKey != ""
	h.mu.RUnlock()
	if ready {
		return nil
	}
	pub := h.store.GetSetting(ctx, "server_ed25519_pub")
	priv := h.store.GetSecretSetting(ctx, "server_ed25519_priv")
	if pub == "" || priv == "" {
		kp, err := GenerateIdentityKey()
		if err != nil {
			return err
		}
		if err := h.store.SetSetting(ctx, "server_ed25519_pub", kp.PublicKey); err != nil {
			return err
		}
		if h.store.SecretsEnabled() {
			if err := h.store.SetSecretSetting(ctx, "server_ed25519_priv", kp.PrivateKey); err != nil {
				return err
			}
		} else {
			if err := h.store.SetSetting(ctx, "server_ed25519_priv", kp.PrivateKey); err != nil {
				return err
			}
		}
		pub, priv = kp.PublicKey, kp.PrivateKey
	}
	h.mu.Lock()
	h.serverKP = IdentityKeyPair{PublicKey: pub, PrivateKey: priv}
	h.mu.Unlock()
	return nil
}

func (h *Hub) ServerFingerprint() string {
	h.mu.RLock()
	pub := h.serverKP.PublicKey
	h.mu.RUnlock()
	if pub == "" {
		return ""
	}
	return KeyFingerprint(pub)
}

// RevokeAndDisconnect revokes the runner's public key in DB and immediately tears down any active WS session.
func (h *Hub) RevokeAndDisconnect(ctx context.Context, runnerID string) error {
	if err := h.store.RevokeRunner(ctx, runnerID); err != nil {
		return err
	}
	h.mu.Lock()
	rs, ok := h.sessions[runnerID]
	if ok {
		delete(h.sessions, runnerID)
	}
	h.mu.Unlock()
	if ok {
		_ = rs.conn.Close()
	}
	return nil
}

// UpdateLivePolicy updates visibility/concurrency on a connected session without disconnecting.
func (h *Hub) UpdateLivePolicy(runnerID, visibility string, sharedWith []string, maxConc int) {
	h.mu.RLock()
	rs, ok := h.sessions[runnerID]
	h.mu.RUnlock()
	if !ok {
		return
	}
	rs.callMu.Lock()
	if visibility != "" {
		rs.visibility = visibility
	}
	if sharedWith != nil {
		rs.sharedWith = sharedWith
	}
	if maxConc > 0 {
		rs.maxConc = maxConc
	}
	rs.callMu.Unlock()
}

func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request) {
	conn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		slog.Warn("daemonws upgrade failed", "err", err)
		return
	}
	defer conn.Close()
	conn.SetReadLimit(4 << 20)

	// Step 1: Send random nonce + ephemeral server X25519 public key
	nonce, err := RandomNonceB64(32)
	if err != nil {
		return
	}
	serverEcdhPriv, serverEcdhPub, err := GenerateEphemeralX25519()
	if err != nil {
		return
	}
	if err := h.EnsureServerIdentity(r.Context()); err != nil {
		slog.Warn("ensure server identity failed", "err", err)
	}
	h.mu.RLock()
	srvKP := h.serverKP
	h.mu.RUnlock()
	srvTs := time.Now().Unix()
	var srvSig, srvFP string
	if srvKP.PrivateKey != "" {
		srvSig, _ = SignChallenge(srvKP.PrivateKey, ServerChallengeTranscript(nonce, serverEcdhPub, srvTs))
		srvFP = KeyFingerprint(srvKP.PublicKey)
	}
	chBytes, _ := json.Marshal(ChallengePayload{
		Nonce:             nonce,
		ServerX25519Pub:   serverEcdhPub,
		ServerTime:        srvTs,
		ServerPublicKey:   srvKP.PublicKey,
		ServerSignature:   srvSig,
		ServerFingerprint: srvFP,
	})
	_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if err := conn.WriteJSON(Message{Type: "challenge", Payload: chBytes}); err != nil {
		return
	}
	_ = conn.SetWriteDeadline(time.Time{})

	// Step 2: Wait for Ed25519-signed auth frame
	_ = conn.SetReadDeadline(time.Now().Add(15 * time.Second))
	var authEnv Message
	if err := conn.ReadJSON(&authEnv); err != nil {
		return
	}
	_ = conn.SetReadDeadline(time.Time{})
	if authEnv.Type != "auth" {
		sendAuthErr(conn, "expected auth handshake message")
		return
	}

	var ap AuthPayload
	if err := json.Unmarshal(authEnv.Payload, &ap); err != nil || strings.TrimSpace(ap.RunnerID) == "" {
		sendAuthErr(conn, "invalid auth payload")
		return
	}
	if ap.PublicKey == "" || ap.AgentX25519Pub == "" || ap.Signature == "" {
		sendAuthErr(conn, "missing zero-trust identity key, ecdh key, or signature")
		return
	}

	// Step 3: Verify Ed25519 challenge signature BEFORE touching DB state
	transcript := ChallengeTranscript(nonce, ap.RunnerID, ap.AgentX25519Pub, serverEcdhPub)
	if !VerifyChallenge(ap.PublicKey, transcript, ap.Signature) {
		sendAuthErr(conn, "ed25519 signature verification failed")
		return
	}

	// Step 4: Authorize device either by one-time enroll token OR previously trusted public key
	var ownerUserID, visibility, leaseExpiresAt, zone string
	var sharedWith []string
	maxConc := 2

	existing, exErr := h.store.GetRunner(r.Context(), ap.RunnerID)
	if strings.TrimSpace(ap.EnrollToken) != "" {
		tokHash := HashEnrollToken(strings.TrimSpace(ap.EnrollToken))
		tokRec, err := h.store.ConsumeEnrollToken(r.Context(), tokHash, ap.RunnerID)
		if err != nil {
			sendAuthErr(conn, err.Error())
			return
		}
		ownerUserID = tokRec.OwnerUserID
		visibility = tokRec.DefaultVisibility
		zone = tokRec.NetworkZone
		if tokRec.TTLSeconds > 0 {
			leaseExpiresAt = time.Now().Add(time.Duration(tokRec.TTLSeconds) * time.Second).Format("2006-01-02 15:04:05")
		}
	} else {
		if exErr != nil {
			sendAuthErr(conn, "未知设备：请先在控制台签发一次性配对码并执行 join")
			return
		}
		if existing.Status == "revoked" || existing.PublicKey == "" {
			sendAuthErr(conn, "设备已被吊销，请重新配对")
			return
		}
		if existing.PublicKey != ap.PublicKey {
			sendAuthErr(conn, "设备公钥不匹配，拒绝冒充连接")
			return
		}
		if existing.LeaseExpiresAt != "" {
			if exp, err := time.ParseInLocation("2006-01-02 15:04:05", existing.LeaseExpiresAt, time.Local); err == nil && time.Now().After(exp) {
				sendAuthErr(conn, "临时租约已到期，请重新配对")
				return
			}
		}
		ownerUserID = existing.OwnerUserID
		visibility = existing.Visibility
		sharedWith = existing.SharedWith
		maxConc = existing.MaxConcurrentTasks
		leaseExpiresAt = existing.LeaseExpiresAt
		zone = existing.NetworkZone
	}

	if ap.NetworkZone != "" && zone == "" {
		zone = ap.NetworkZone
	}
	if zone == "" {
		zone = "default"
	}
	if ap.Kind == "" {
		ap.Kind = "local_daemon"
	}
	if ap.Name == "" {
		ap.Name = ap.RunnerID
	}

	// Step 5: Derive forward-secret X25519 + HKDF-SHA256 + AES-256-GCM session
	e2ee, err := NewE2EESession(serverEcdhPriv, ap.AgentX25519Pub, nonce, true)
	if err != nil {
		sendAuthErr(conn, "e2ee key agreement failed")
		return
	}

	fp := KeyFingerprint(ap.PublicKey)
	healthState := "online"
	for _, m := range ap.MCPServers {
		if m.Enabled && (m.HealthStatus == "vpn_unavailable" || m.HealthStatus == "error") {
			healthState = "vpn_degraded"
			break
		}
	}

	if err := h.store.UpsertRunner(r.Context(), db.RunnerNode{
		ID:                 ap.RunnerID,
		Name:               ap.Name,
		Kind:               ap.Kind,
		NetworkZone:        zone,
		Capabilities:       ap.Capabilities,
		Status:             "online",
		OwnerUserID:        ownerUserID,
		PublicKey:          ap.PublicKey,
		KeyFingerprint:     fp,
		OSArch:             ap.OSArch,
		AgentVersion:       ap.AgentVersion,
		Visibility:         visibility,
		SharedWith:         sharedWith,
		MaxConcurrentTasks: maxConc,
		E2EEEnabled:        true,
		HealthState:        healthState,
		LeaseExpiresAt:     leaseExpiresAt,
		LocalUIURL:         ap.LocalUIURL,
		LastHeartbeatAt:    time.Now().Format("2006-01-02 15:04:05"),
	}); err != nil {
		sendAuthErr(conn, "persist runner failed")
		return
	}
	if len(ap.MCPServers) > 0 {
		_ = h.store.SyncRunnerMCPServers(r.Context(), ap.RunnerID, ap.MCPServers)
	}
	if len(ap.Agents) > 0 {
		_ = h.store.SyncRunnerAgents(r.Context(), ap.RunnerID, ap.Agents)
	}

	rs := &runnerSession{
		id:            ap.RunnerID,
		ownerUserID:   ownerUserID,
		visibility:    visibility,
		sharedWith:    sharedWith,
		maxConc:       maxConc,
		conn:          conn,
		e2ee:          e2ee,
		pendingCalls:  make(map[string]chan MCPCallResult),
		pendingProbes: make(map[string]chan ProbeResponse),
	}

	h.mu.Lock()
	if old, ok := h.sessions[ap.RunnerID]; ok {
		_ = old.conn.Close()
	}
	h.sessions[ap.RunnerID] = rs
	h.mu.Unlock()
	h.emit("runner.updated", map[string]any{"runnerId": ap.RunnerID, "status": "online"})

	defer func() {
		h.mu.Lock()
		isCurrent := false
		if cur, ok := h.sessions[ap.RunnerID]; ok && cur == rs {
			delete(h.sessions, ap.RunnerID)
			isCurrent = true
		}
		h.mu.Unlock()
		// Fail any in-flight RPCs cleanly
		rs.pendingMu.Lock()
		for id, ch := range rs.pendingCalls {
			select {
			case ch <- MCPCallResult{CallID: id, OK: false, Error: "runner disconnected"}:
			default:
			}
			delete(rs.pendingCalls, id)
		}
		for id, ch := range rs.pendingProbes {
			select {
			case ch <- ProbeResponse{ReqID: id, Error: "runner disconnected"}:
			default:
			}
			delete(rs.pendingProbes, id)
		}
		rs.pendingMu.Unlock()

		// A reconnect replaces the old session; the stale one must not flip the new session offline.
		if rn, err := h.store.GetRunner(context.Background(), ap.RunnerID); isCurrent && err == nil && rn.Status != "revoked" {
			_ = h.store.UpdateRunnerHealth(context.Background(), ap.RunnerID, "offline", "offline")
			h.emit("runner.updated", map[string]any{"runnerId": ap.RunnerID, "status": "offline"})
		}
		slog.Info("zero-trust runner disconnected", "runnerId", ap.RunnerID)
	}()

	ackBytes, _ := json.Marshal(AuthAckPayload{
		Status:         "authenticated",
		RunnerID:       ap.RunnerID,
		OwnerUserID:    ownerUserID,
		Visibility:     visibility,
		KeyFingerprint: fp,
		E2EE:           true,
		LeaseExpiresAt: leaseExpiresAt,
	})
	if err := conn.WriteJSON(Message{Type: "auth_ack", Payload: ackBytes}); err != nil {
		return
	}
	slog.Info("zero-trust E2EE runner connected", "runnerId", ap.RunnerID, "zone", zone, "fp", fp, "mcps", len(ap.MCPServers))

	// Step 6: Encrypted RPC & heartbeat loop
	for {
		var env Message
		if err := conn.ReadJSON(&env); err != nil {
			return
		}
		if env.Type != "enc" {
			slog.Warn("rejecting unencrypted post-auth frame", "runnerId", ap.RunnerID, "type", env.Type)
			return
		}
		var frame EncFrame
		if err := json.Unmarshal(env.Payload, &frame); err != nil {
			return
		}
		pt, err := rs.e2ee.Decrypt(frame)
		if err != nil {
			slog.Warn("e2ee decrypt/replay error", "runnerId", ap.RunnerID, "err", err)
			return
		}
		var inner InnerMessage
		if err := json.Unmarshal(pt, &inner); err != nil {
			continue
		}
		h.handleInner(r.Context(), rs, inner)
	}
}

func (h *Hub) handleInner(ctx context.Context, rs *runnerSession, inner InnerMessage) {
	switch inner.Type {
	case "heartbeat":
		var hb HeartbeatPayload
		_ = json.Unmarshal(inner.Payload, &hb)
		if len(hb.MCPServers) > 0 {
			_ = h.store.SyncRunnerMCPServers(ctx, rs.id, hb.MCPServers)
		}
		if len(hb.Agents) > 0 && rs.allowAgentSync() {
			_ = h.store.SyncRunnerAgents(ctx, rs.id, hb.Agents)
		}
		hs := hb.HealthState
		if hs == "" {
			hs = "online"
		}
		_ = h.store.UpdateRunnerHealth(ctx, rs.id, "online", hs)
		_ = rs.sendEncrypted("heartbeat_ack", map[string]any{"status": "ok", "ts": time.Now().Unix()})

	case "agent_sync":
		var payload struct {
			Agents []db.RunnerAgentInstance `json:"agents"`
		}
		if err := json.Unmarshal(inner.Payload, &payload); err != nil || !rs.allowAgentSync() {
			return
		}
		// runner_id 一律取会话里的 rs.id，不信任上报内容
		_ = h.store.SyncRunnerAgents(ctx, rs.id, payload.Agents)
		h.emit("runner.agents", map[string]any{"runnerId": rs.id})

	case "mcp_sync":
		var payload struct {
			MCPServers []db.RunnerMCPServer `json:"mcpServers"`
		}
		if err := json.Unmarshal(inner.Payload, &payload); err == nil {
			_ = h.store.SyncRunnerMCPServers(ctx, rs.id, payload.MCPServers)
			hs := "online"
			for _, m := range payload.MCPServers {
				if m.Enabled && (m.HealthStatus == "vpn_unavailable" || m.HealthStatus == "error") {
					hs = "vpn_degraded"
					break
				}
			}
			_ = h.store.UpdateRunnerHealth(ctx, rs.id, "online", hs)
			h.emit("runner.updated", map[string]any{"runnerId": rs.id, "status": "online"})
		}

	case "mcp_result":
		var res MCPCallResult
		if err := json.Unmarshal(inner.Payload, &res); err != nil {
			return
		}
		rs.pendingMu.Lock()
		ch, ok := rs.pendingCalls[res.CallID]
		if ok {
			delete(rs.pendingCalls, res.CallID)
		}
		rs.pendingMu.Unlock()
		if ok {
			select {
			case ch <- res:
			default:
			}
		}

	case "probe_res":
		var res ProbeResponse
		if err := json.Unmarshal(inner.Payload, &res); err != nil {
			return
		}
		if len(res.MCPServers) > 0 {
			_ = h.store.SyncRunnerMCPServers(ctx, rs.id, res.MCPServers)
			hs := "online"
			for _, m := range res.MCPServers {
				if m.Enabled && (m.HealthStatus == "vpn_unavailable" || m.HealthStatus == "error") {
					hs = "vpn_degraded"
					break
				}
			}
			_ = h.store.UpdateRunnerHealth(ctx, rs.id, "online", hs)
			h.emit("runner.updated", map[string]any{"runnerId": rs.id, "status": "online"})
		}
		rs.pendingMu.Lock()
		ch, ok := rs.pendingProbes[res.ReqID]
		if ok {
			delete(rs.pendingProbes, res.ReqID)
		}
		rs.pendingMu.Unlock()
		if ok {
			select {
			case ch <- res:
			default:
			}
		}
	}
}

func CanAccessRunner(rn *db.RunnerNode, p auth.Principal) bool {
	if p.UserID == rn.OwnerUserID {
		return true
	}
	if rn.Visibility == "org" {
		return true
	}
	if rn.Visibility == "shared" {
		for _, uid := range rn.SharedWith {
			if uid == p.UserID || uid == p.Username {
				return true
			}
		}
	}
	return false
}

// CallMCP invokes a bridged MCP tool on a connected runner over the E2EE reverse tunnel.
func (h *Hub) CallMCP(ctx context.Context, requester auth.Principal, runnerID, mcpName, toolName string, args map[string]any) (MCPCallResult, error) {
	rn, err := h.store.GetRunner(ctx, runnerID)
	if err != nil {
		return MCPCallResult{}, fmt.Errorf("未找到宿主机节点 %s", runnerID)
	}
	if !CanAccessRunner(rn, requester) {
		return MCPCallResult{}, fmt.Errorf("零信任权限拒绝：宿主机 %s 策略为 %s，仅归属人或授权用户可调用", runnerID, rn.Visibility)
	}
	if rn.LeaseExpiresAt != "" {
		if exp, err := time.ParseInLocation("2006-01-02 15:04:05", rn.LeaseExpiresAt, time.Local); err == nil && time.Now().After(exp) {
			return MCPCallResult{}, errors.New("宿主机临时租约已到期")
		}
	}
	h.mu.RLock()
	rs, ok := h.sessions[runnerID]
	h.mu.RUnlock()
	if !ok {
		return MCPCallResult{}, fmt.Errorf("宿主机节点 %s 当前离线", runnerID)
	}
	if !rs.acquireSlot() {
		return MCPCallResult{}, fmt.Errorf("宿主机 %s 并发槽已满 (%d)，请稍后重试", runnerID, rs.maxConc)
	}
	defer rs.releaseSlot()

	callID := "mc-" + uuid.NewString()[:12]
	ch := make(chan MCPCallResult, 1)
	rs.pendingMu.Lock()
	rs.pendingCalls[callID] = ch
	rs.pendingMu.Unlock()
	defer func() {
		rs.pendingMu.Lock()
		delete(rs.pendingCalls, callID)
		rs.pendingMu.Unlock()
	}()

	if args == nil {
		args = map[string]any{}
	}
	if err := rs.sendEncrypted("mcp_call", MCPCallRequest{
		CallID:   callID,
		MCPName:  mcpName,
		ToolName: toolName,
		Args:     args,
	}); err != nil {
		return MCPCallResult{}, fmt.Errorf("encrypt/send mcp_call failed: %w", err)
	}

	timeoutCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	select {
	case res := <-ch:
		return res, nil
	case <-timeoutCtx.Done():
		return MCPCallResult{}, fmt.Errorf("宿主机 %s 的 %s/%s 未及时返回（%s），请核对本机执行结果后再重试：%w", runnerID, mcpName, toolName, callID, timeoutCtx.Err())
	}
}

// ProbeRunner triggers an encrypted on-demand tools/list + health probe on the remote runner.
func (h *Hub) ProbeRunner(ctx context.Context, requester auth.Principal, runnerID string) ([]db.RunnerMCPServer, error) {
	rn, err := h.store.GetRunner(ctx, runnerID)
	if err != nil {
		return nil, err
	}
	if !CanAccessRunner(rn, requester) && requester.Role != "admin" {
		return nil, errors.New("无权探测该宿主机")
	}
	h.mu.RLock()
	rs, ok := h.sessions[runnerID]
	h.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("宿主机节点 %s 当前离线", runnerID)
	}

	reqID := "pr-" + uuid.NewString()[:8]
	ch := make(chan ProbeResponse, 1)
	rs.pendingMu.Lock()
	rs.pendingProbes[reqID] = ch
	rs.pendingMu.Unlock()
	defer func() {
		rs.pendingMu.Lock()
		delete(rs.pendingProbes, reqID)
		rs.pendingMu.Unlock()
	}()

	if err := rs.sendEncrypted("probe_req", ProbeRequest{ReqID: reqID}); err != nil {
		return nil, err
	}
	timeoutCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	select {
	case res := <-ch:
		if res.Error != "" {
			return nil, errors.New(res.Error)
		}
		return res.MCPServers, nil
	case <-timeoutCtx.Done():
		return nil, errors.New("探活响应超时")
	}
}

// ListAccessibleMCPTools returns all online bridged MCP tools that the given principal is authorized to invoke.
func (h *Hub) ListAccessibleMCPTools(ctx context.Context, requester auth.Principal) []BridgedToolDescriptor {
	runners, err := h.store.ListRunners(ctx)
	if err != nil {
		return nil
	}
	out := make([]BridgedToolDescriptor, 0)
	for i := range runners {
		rn := &runners[i]
		if rn.Status != "online" || !h.IsOnline(rn.ID) {
			continue
		}
		if !CanAccessRunner(rn, requester) {
			continue
		}
		for _, m := range rn.MCPServers {
			if !m.Enabled || m.HealthStatus != "online" {
				continue
			}
			for _, t := range m.Tools {
				out = append(out, BridgedToolDescriptor{
					RunnerID:    rn.ID,
					RunnerName:  rn.Name,
					NetworkZone: rn.NetworkZone,
					MCPName:     m.MCPName,
					ToolName:    t.Name,
					FullName:    fmt.Sprintf("%s__%s__%s", rn.ID, m.MCPName, t.Name),
					Description: fmt.Sprintf("[%s/%s/%s] %s", rn.NetworkZone, rn.ID, m.MCPName, t.Description),
					InputSchema: t.InputSchema,
					ReadOnly:    t.ReadOnly || m.Policies.ReadOnlySQL,
					Policies:    m.Policies,
				})
			}
		}
	}
	return out
}

func sendAuthErr(conn *websocket.Conn, msg string) {
	b, _ := json.Marshal(map[string]string{"error": msg})
	_ = conn.WriteJSON(Message{Type: "auth_err", Payload: b})
}
