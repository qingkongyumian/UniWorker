package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/gorilla/websocket"

	"uniworker/internal/daemonws"
	"uniworker/internal/db"
)

func main() {
	if len(os.Args) < 2 {
		cmdRun(nil)
		return
	}
	switch os.Args[1] {
	case "version":
		fmt.Printf("uniworker-agent %s (%s/%s)\n", agentVersion, runtime.GOOS, runtime.GOARCH)
	case "discover":
		cmdDiscover(os.Args[2:])
	case "join":
		cmdJoin(os.Args[2:])
	case "run":
		cmdRun(os.Args[2:])
	case "service":
		cmdService(os.Args[2:])
	case "ui":
		cmdUI(os.Args[2:])
	default:
		// Backward compatible flag invocation: uniworker-agent -server ... -id ...
		if strings.HasPrefix(os.Args[1], "-") {
			cmdRun(os.Args[1:])
			return
		}
		fmt.Fprintf(os.Stderr, "usage: uniworker-agent <join|discover|run|service|ui|version> [flags]\n")
		os.Exit(1)
	}
}

func cmdDiscover(args []string) {
	fs := flag.NewFlagSet("discover", flag.ExitOnError)
	writeCfg := fs.Bool("write", false, "Write discovered MCPs into agent.yaml (default: dry-run preview)")
	cfgDir := fs.String("config-dir", defaultConfigDir(), "Config directory")
	_ = fs.Parse(args)

	clis := detectLocalCLIs()
	mcps := discoverLocalMCPs()
	out := map[string]any{
		"osArch":         runtime.GOOS + "/" + runtime.GOARCH,
		"clis":           clis,
		"discoveredMcps": summaries(mcps),
	}
	raw, _ := json.MarshalIndent(out, "", "  ")
	fmt.Println(string(raw))

	if *writeCfg && len(mcps) > 0 {
		p := configPath(*cfgDir)
		cfg, err := loadConfig(p)
		if err != nil {
			cfg = &AgentConfig{
				ServerURL:   "wss://127.0.0.1:8080/ws/daemon",
				RunnerID:    defaultRunnerID(),
				Name:        hostnameLabel(),
				NetworkZone: "office-dev",
			}
		}
		exist := map[string]bool{}
		for _, m := range cfg.MCPServers {
			exist[m.Name] = true
		}
		added := 0
		for _, d := range mcps {
			if exist[d.Name] {
				continue
			}
			cfg.MCPServers = append(cfg.MCPServers, MCPServerCfg{
				Name:             d.Name,
				Enabled:          true,
				Transport:        d.Transport,
				Command:          d.Command,
				Args:             d.Args,
				Endpoint:         d.Endpoint,
				Lifecycle:        "on_demand",
				IdleTimeoutSec:   300,
				ProbeIntervalSec: 60,
				Policy:           defaultSafePolicyForName(d.Name),
			})
			added++
		}
		if err := saveConfig(p, cfg); err != nil {
			fmt.Fprintf(os.Stderr, "save config failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("已写入 %d 个新 MCP 到 %s（请复核后启动）\n", added, p)
	}
}

func cmdJoin(args []string) {
	fs := flag.NewFlagSet("join", flag.ExitOnError)
	serverURL := fs.String("server", "", "UniWorker center WSS URL (e.g. wss://uni.example.com/ws/daemon)")
	token := fs.String("token", "", "One-time enrollment token from UniWorker console")
	id := fs.String("id", defaultRunnerID(), "Unique runner ID")
	name := fs.String("name", hostnameLabel(), "Runner display name")
	zone := fs.String("zone", "office-dev", "Network zone tag")
	cfgDir := fs.String("config-dir", defaultConfigDir(), "Config directory")
	insecureLocal := fs.Bool("insecure-local", false, "Allow ws:// for local loopback testing")
	tlsCA := fs.String("tls-ca", "", "Custom PEM CA file path")
	tlsPin := fs.String("tls-pin-sha256", "", "Expected server cert SHA-256 hex fingerprint")
	serverFP := fs.String("server-fp", "", "Expected server Ed25519 host key fingerprint (sha256:...)")
	autostart := fs.Bool("autostart", false, "Register OS native autostart")
	serviceMode := fs.String("service-mode", "user", "user | system")
	localUI := fs.String("local-ui", "127.0.0.1:19876", "Local Web UI loopback addr or 'off'")
	ttl := fs.Duration("ttl", 0, "Optional ephemeral lease duration (e.g. 2h)")
	runAfter := fs.Bool("run", true, "Connect and stay running after enrollment")
	_ = fs.Parse(args)

	if *serverURL == "" || *token == "" {
		fmt.Fprintln(os.Stderr, "error: -server and -token are required for join")
		os.Exit(1)
	}
	if err := validateServerURL(*serverURL, *insecureLocal); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}

	p := configPath(*cfgDir)
	cfg, err := loadConfig(p)
	if err != nil {
		cfg = &AgentConfig{}
	}
	cfg.ServerURL = *serverURL
	cfg.RunnerID = *id
	cfg.Name = *name
	cfg.NetworkZone = *zone
	cfg.InsecureLocal = *insecureLocal
	cfg.TLSCAFile = *tlsCA
	cfg.TLSPinSHA256 = *tlsPin
	if *serverFP != "" {
		cfg.ServerFingerprint = *serverFP
		cfg.ServerPublicKey = ""
	}
	cfg.LocalUIAddr = *localUI
	if err := saveConfig(p, cfg); err != nil {
		fmt.Fprintf(os.Stderr, "save config failed: %v\n", err)
		os.Exit(1)
	}

	kp, err := loadOrCreateIdentity(*cfgDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "identity key failed: %v\n", err)
		os.Exit(1)
	}
	slog.Info("zero-trust identity ready", "runnerId", cfg.RunnerID, "fingerprint", daemonws.KeyFingerprint(kp.PublicKey), "config", p)

	if *autostart {
		exe, _ := os.Executable()
		loc, err := installAutostart(*serviceMode, exe, p)
		if err != nil {
			slog.Warn("autostart registration failed", "err", err)
		} else {
			slog.Info("autostart registered", "location", loc, "mode", *serviceMode)
		}
	}

	if *runAfter {
		runLoop(cfg, p, *cfgDir, kp, *token, *ttl)
	} else {
		// One-shot enrollment handshake then exit
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		bridge := NewMCPBridge(cfg.MCPServers, nil)
		_, _ = bridge.ProbeAll(ctx)
		if err := connectOnce(ctx, cfg, p, kp, *token, bridge, "", nil); err != nil {
			fmt.Fprintf(os.Stderr, "join failed: %v\n", err)
			os.Exit(1)
		}
	}
}

func cmdRun(args []string) {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	cfgPath := fs.String("config", "", "Path to agent.yaml")
	cfgDir := fs.String("config-dir", defaultConfigDir(), "Config directory")
	serverURL := fs.String("server", "", "Override server URL")
	serverFP := fs.String("server-fp", "", "Override expected server Ed25519 fingerprint")
	id := fs.String("id", "", "Override runner ID")
	name := fs.String("name", "", "Override runner name")
	zone := fs.String("zone", "", "Override network zone")
	kind := fs.String("kind", "", "Override runner kind")
	token := fs.String("token", "", "Optional one-time enroll token")
	insecureLocal := fs.Bool("insecure-local", false, "Allow ws:// for local loopback testing")
	localUI := fs.String("local-ui", "", "Local Web UI loopback addr or 'off'")
	ttl := fs.Duration("ttl", 0, "Optional ephemeral session TTL (e.g. 2h)")
	_ = fs.Parse(args)
	setupLogging(*cfgDir)

	p := *cfgPath
	if p == "" {
		p = configPath(*cfgDir)
	}
	cfg, err := loadConfig(p)
	if err != nil {
		cfg = &AgentConfig{
			ServerURL:   "ws://127.0.0.1:8080/ws/daemon",
			RunnerID:    defaultRunnerID(),
			Name:        hostnameLabel(),
			NetworkZone: "office-dev",
		}
	}
	if *serverURL != "" {
		cfg.ServerURL = *serverURL
	}
	if *serverFP != "" {
		cfg.ServerFingerprint = *serverFP
	}
	if *id != "" {
		cfg.RunnerID = *id
	}
	if *name != "" {
		cfg.Name = *name
	}
	if *zone != "" {
		cfg.NetworkZone = *zone
	}
	if *kind != "" {
		cfg.Kind = *kind
	}
	if *insecureLocal {
		cfg.InsecureLocal = true
	}
	if *localUI != "" {
		cfg.LocalUIAddr = *localUI
	}
	applyConfigDefaults(cfg)

	if err := validateServerURL(cfg.ServerURL, cfg.InsecureLocal); err != nil {
		slog.Error("server URL refused", "err", err)
		os.Exit(1)
	}
	kp, err := loadOrCreateIdentity(*cfgDir)
	if err != nil {
		slog.Error("load identity failed", "err", err)
		os.Exit(1)
	}
	runLoop(cfg, p, *cfgDir, kp, *token, *ttl)
}

func cmdService(args []string) {
	if len(args) == 0 {
		fmt.Println("autostart status:", autostartStatus())
		return
	}
	fs := flag.NewFlagSet("service", flag.ExitOnError)
	mode := fs.String("service-mode", "user", "user | system")
	cfgDir := fs.String("config-dir", defaultConfigDir(), "Config directory")
	_ = fs.Parse(args[1:])

	switch args[0] {
	case "status":
		fmt.Println("autostart status:", autostartStatus())
	case "install":
		exe, _ := os.Executable()
		loc, err := installAutostart(*mode, exe, configPath(*cfgDir))
		if err != nil {
			fmt.Fprintln(os.Stderr, "install failed:", err)
			os.Exit(1)
		}
		fmt.Println("autostart installed:", loc)
	case "uninstall":
		loc, err := uninstallAutostart()
		if err != nil {
			fmt.Fprintln(os.Stderr, "uninstall failed:", err)
			os.Exit(1)
		}
		fmt.Println("autostart removed:", loc)
	default:
		fmt.Fprintln(os.Stderr, "usage: uniworker-agent service <install|uninstall|status> [--service-mode=user|system]")
		os.Exit(1)
	}
}

func cmdUI(args []string) {
	fs := flag.NewFlagSet("ui", flag.ExitOnError)
	cfgDir := fs.String("config-dir", defaultConfigDir(), "Config directory")
	_ = fs.Parse(args)
	cfg, err := loadConfig(configPath(*cfgDir))
	if err != nil || cfg.LocalUIAddr == "off" {
		fmt.Fprintln(os.Stderr, "local UI not configured")
		os.Exit(1)
	}
	tokBytes, err := os.ReadFile(uiTokenPath(*cfgDir))
	if err != nil {
		fmt.Fprintln(os.Stderr, "daemon not running or token missing:", err)
		os.Exit(1)
	}
	addr, err := os.ReadFile(uiTokenPath(*cfgDir) + ".addr")
	if err != nil || !validUIAddress(string(addr)) {
		fmt.Fprintln(os.Stderr, "restart agent to refresh UI address")
		os.Exit(1)
	}
	fmt.Printf("http://%s/ui#ticket=%s\n", addr, strings.TrimSpace(string(tokBytes)))
}

func runLoop(cfg *AgentConfig, cfgPath, cfgDir string, kp daemonws.IdentityKeyPair, enrollToken string, ttl time.Duration) {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if ttl > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, ttl)
		defer cancel()
		slog.Info("ephemeral lease timer started", "ttl", ttl)
	}

	_ = os.MkdirAll(dropInDir(cfgDir), 0o700)
	initialMCPs := mergeEffectiveMCPs(cfg, cfgDir)

	var connected atomic.Bool
	var pushSync func([]db.RunnerMCPServer)
	var syncMu sync.RWMutex
	var cfgMu sync.Mutex

	bridge := NewMCPBridge(initialMCPs, func(snaps []db.RunnerMCPServer) {
		syncMu.RLock()
		fn := pushSync
		syncMu.RUnlock()
		if fn != nil {
			fn(snaps)
		}
	})

	reloadNow := func() error {
		cfgMu.Lock()
		latest, err := loadConfig(cfgPath)
		if err != nil {
			latest = cfg
		}
		effective := mergeEffectiveMCPs(latest, cfgDir)
		cfgMu.Unlock()
		bridge.Reload(ctx, effective)
		return nil
	}

	localBase, localUIURL, err := startLocalServer(ctx, cfg, cfgPath, cfgDir, bridge, reloadNow, func() map[string]any {
		return map[string]any{
			"runnerId":    cfg.RunnerID,
			"name":        cfg.Name,
			"zone":        cfg.NetworkZone,
			"version":     agentVersion,
			"fingerprint": daemonws.KeyFingerprint(kp.PublicKey),
			"connected":   connected.Load(),
			"configPath":  cfgPath,
			"dropInDir":   dropInDir(cfgDir),
		}
	})
	if err != nil {
		if errors.Is(err, errAlreadyRunning) {
			slog.Info("agent already running; opening existing local UI", "url", localUIURL)
			openBrowser(localUIURL)
			fmt.Println(localUIURL)
			return
		}
		slog.Warn("local UI server unavailable", "err", err)
	} else if localUIURL != "" {
		slog.Info("local zero-trust UI & standards ready", "ui", localBase, "a2a", localBase+"/.well-known/agent-card.json", "mcp", localBase+"/mcp", "dropIn", dropInDir(cfgDir))
	}

	cloudURL := strings.Replace(strings.Replace(cfg.ServerURL, "wss://", "https://", 1), "ws://", "http://", 1)
	cloudURL = strings.TrimSuffix(cloudURL, "/ws/daemon")
	startSystemTray(ctx, trayCallbacks{
		UIURL:     localUIURL,
		CloudURL:  cloudURL,
		LogPath:   agentLog.Path(),
		Connected: connected.Load,
		OnProbe: func() {
			snaps, perr := bridge.ProbeAll(ctx)
			slog.Info("tray probe", "mcps", len(snaps), "err", errString(perr))
		},
		OnQuit: stop,
	})

	bridge.Start(ctx)

	// Lightweight cross-platform hot-reload watcher (zero CGO, checks agent.yaml + mcp.d/* every 2s)
	go func() {
		lastFP := configFingerprint(cfgPath, cfgDir)
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				curFP := configFingerprint(cfgPath, cfgDir)
				if curFP != lastFP {
					lastFP = curFP
					slog.Info("detected config/mcp.d change, hot-reloading MCP bridge...")
					_ = reloadNow()
				}
			}
		}
	}()

	backoff := time.Second
	activeToken := enrollToken
	for {
		if ctx.Err() != nil {
			return
		}
		err := connectOnce(ctx, cfg, cfgPath, kp, activeToken, bridge, localBase, func(fn func([]db.RunnerMCPServer)) {
			syncMu.Lock()
			pushSync = fn
			syncMu.Unlock()
			connected.Store(fn != nil)
		})
		connected.Store(false)
		syncMu.Lock()
		pushSync = nil
		syncMu.Unlock()
		if err != nil {
			slog.Warn("zero-trust tunnel disconnected", "err", err, "backoff", backoff)
			// Only consume enrollToken once after successful auth
			if strings.Contains(err.Error(), "配对码") {
				return
			}
		}
		if ctx.Err() != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
			if backoff < 30*time.Second {
				backoff *= 2
			}
		}
	}
}

func connectOnce(ctx context.Context, cfg *AgentConfig, cfgPath string, kp daemonws.IdentityKeyPair, enrollToken string, bridge *MCPBridge, localBase string, setSync func(func([]db.RunnerMCPServer))) error {
	dialer, err := buildDialer(cfg)
	if err != nil {
		return err
	}
	conn, _, err := dialer.DialContext(ctx, cfg.ServerURL, nil)
	if err != nil {
		return err
	}
	defer conn.Close()

	// Step 1: Receive server challenge
	var chEnv daemonws.Message
	if err := conn.ReadJSON(&chEnv); err != nil {
		return err
	}
	if chEnv.Type != "challenge" {
		return fmt.Errorf("expected challenge, got %s", chEnv.Type)
	}
	var ch daemonws.ChallengePayload
	if err := json.Unmarshal(chEnv.Payload, &ch); err != nil {
		return err
	}

	// Verify server Ed25519 host signature & pin host key (prevents MITM even over ws://)
	if ch.ServerPublicKey != "" || cfg.ServerPublicKey != "" || cfg.ServerFingerprint != "" {
		if ch.ServerPublicKey == "" || !daemonws.VerifyChallenge(ch.ServerPublicKey, daemonws.ServerChallengeTranscript(ch.Nonce, ch.ServerX25519Pub, ch.ServerTime), ch.ServerSignature) {
			return errors.New("安全拦截：服务端主机签名校验失败")
		}
		gotFP := daemonws.KeyFingerprint(ch.ServerPublicKey)
		if cfg.ServerPublicKey != "" && ch.ServerPublicKey != cfg.ServerPublicKey {
			return errors.New("安全拦截：服务端主机公钥发生变更，拒绝连接（防中间人劫持）")
		}
		if cfg.ServerFingerprint != "" && gotFP != cfg.ServerFingerprint {
			return fmt.Errorf("安全拦截：服务端指纹不匹配 (%s != %s)", gotFP, cfg.ServerFingerprint)
		}
		if cfg.ServerPublicKey == "" {
			cfg.ServerPublicKey = ch.ServerPublicKey
			cfg.ServerFingerprint = gotFP
			if cfgPath != "" {
				_ = saveConfig(cfgPath, cfg)
			}
			slog.Info("pinned server host key", "serverFp", gotFP)
		}
	}

	// Step 2: Generate ephemeral X25519 key & sign challenge with Ed25519 identity key
	agentEcdhPriv, agentEcdhPub, err := daemonws.GenerateEphemeralX25519()
	if err != nil {
		return err
	}
	transcript := daemonws.ChallengeTranscript(ch.Nonce, cfg.RunnerID, agentEcdhPub, ch.ServerX25519Pub)
	sig, err := daemonws.SignChallenge(kp.PrivateKey, transcript)
	if err != nil {
		return err
	}

	authBytes, _ := json.Marshal(daemonws.AuthPayload{
		RunnerID:       cfg.RunnerID,
		Name:           cfg.Name,
		Kind:           cfg.Kind,
		NetworkZone:    cfg.NetworkZone,
		OSArch:         runtime.GOOS + "/" + runtime.GOARCH,
		AgentVersion:   agentVersion,
		Capabilities:   detectLocalCLIs(),
		LocalUIURL:     localBase,
		PublicKey:      kp.PublicKey,
		AgentX25519Pub: agentEcdhPub,
		Signature:      sig,
		EnrollToken:    enrollToken,
		MCPServers:     bridge.Snapshot(),
	})
	if err := conn.WriteJSON(daemonws.Message{Type: "auth", Payload: authBytes}); err != nil {
		return err
	}

	// Step 3: Receive auth_ack or auth_err
	var ackEnv daemonws.Message
	if err := conn.ReadJSON(&ackEnv); err != nil {
		return err
	}
	if ackEnv.Type == "auth_err" {
		var er map[string]string
		_ = json.Unmarshal(ackEnv.Payload, &er)
		return fmt.Errorf("auth rejected: %s", er["error"])
	}
	if ackEnv.Type != "auth_ack" {
		return fmt.Errorf("unexpected handshake msg: %s", ackEnv.Type)
	}

	// Step 4: Establish forward-secret AES-256-GCM E2EE session
	e2ee, err := daemonws.NewE2EESession(agentEcdhPriv, ch.ServerX25519Pub, ch.Nonce, false)
	if err != nil {
		return err
	}
	slog.Info("zero-trust E2EE tunnel established", "server", cfg.ServerURL, "runnerId", cfg.RunnerID, "fp", daemonws.KeyFingerprint(kp.PublicKey))

	var writeMu sync.Mutex
	sendEnc := func(msgType string, payload any) error {
		pb, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		inner, err := json.Marshal(daemonws.InnerMessage{Type: msgType, Payload: pb})
		if err != nil {
			return err
		}
		frame, err := e2ee.Encrypt(inner)
		if err != nil {
			return err
		}
		fb, _ := json.Marshal(frame)
		writeMu.Lock()
		defer writeMu.Unlock()
		return conn.WriteJSON(daemonws.Message{Type: "enc", Payload: fb})
	}

	if setSync != nil {
		setSync(func(snaps []db.RunnerMCPServer) {
			_ = sendEnc("mcp_sync", map[string]any{"mcpServers": snaps})
		})
		defer setSync(nil)
	}

	hbTicker := time.NewTicker(time.Duration(cfg.HeartbeatSec) * time.Second)
	defer hbTicker.Stop()

	readErr := make(chan error, 1)
	go func() {
		for {
			var env daemonws.Message
			if err := conn.ReadJSON(&env); err != nil {
				readErr <- err
				return
			}
			if env.Type != "enc" {
				readErr <- errors.New("rejected unencrypted server frame")
				return
			}
			var frame daemonws.EncFrame
			if err := json.Unmarshal(env.Payload, &frame); err != nil {
				readErr <- err
				return
			}
			pt, err := e2ee.Decrypt(frame)
			if err != nil {
				readErr <- err
				return
			}
			var inner daemonws.InnerMessage
			if err := json.Unmarshal(pt, &inner); err != nil {
				continue
			}
			switch inner.Type {
			case "mcp_call":
				var req daemonws.MCPCallRequest
				if err := json.Unmarshal(inner.Payload, &req); err != nil {
					continue
				}
				go func() {
					slog.Info("platform call received", "mcp", req.MCPName, "tool", req.ToolName, "callId", req.CallID)
					t0 := time.Now()
					res := bridge.CallTool(ctx, req)
					if res.OK {
						slog.Info("platform call done", "callId", req.CallID, "mcp", req.MCPName, "tool", req.ToolName, "ok", true, "ms", time.Since(t0).Milliseconds())
					} else {
						slog.Warn("platform call failed", "callId", req.CallID, "mcp", req.MCPName, "tool", req.ToolName, "blockedBy", res.BlockedBy, "err", res.Error, "ms", time.Since(t0).Milliseconds())
					}
					if err := sendEnc("mcp_result", res); err != nil {
						slog.Warn("MCP result delivery failed", "callId", req.CallID, "err", err)
					}
				}()
			case "probe_req":
				var req daemonws.ProbeRequest
				if err := json.Unmarshal(inner.Payload, &req); err != nil {
					continue
				}
				go func() {
					slog.Info("platform probe request received", "reqId", req.ReqID)
					snaps, err := bridge.ProbeAll(ctx)
					slog.Info("platform probe answered", "reqId", req.ReqID, "mcps", len(snaps), "err", errString(err))
					_ = sendEnc("probe_res", daemonws.ProbeResponse{ReqID: req.ReqID, MCPServers: snaps, Error: errString(err)})
				}()
			}
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-readErr:
			return err
		case <-hbTicker.C:
			snaps := bridge.Snapshot()
			hs := "online"
			for _, m := range snaps {
				if m.Enabled && (m.HealthStatus == "vpn_unavailable" || m.HealthStatus == "error") {
					hs = "vpn_degraded"
					break
				}
			}
			if err := sendEnc("heartbeat", daemonws.HeartbeatPayload{
				RunnerID:    cfg.RunnerID,
				Ts:          time.Now().Unix(),
				HealthState: hs,
				MCPServers:  snaps,
			}); err != nil {
				return err
			}
		}
	}
}

func validateServerURL(u string, insecureLocal bool) error {
	if strings.HasPrefix(u, "wss://") {
		return nil
	}
	if strings.HasPrefix(u, "ws://") {
		if insecureLocal {
			return nil
		}
		return errors.New("production requires wss:// (TLS 1.3); pass -insecure-local only for local loopback dev")
	}
	return fmt.Errorf("invalid server URL scheme: %s", u)
}

func buildDialer(cfg *AgentConfig) (*websocket.Dialer, error) {
	d := &websocket.Dialer{
		Proxy:            http.ProxyFromEnvironment,
		HandshakeTimeout: 15 * time.Second,
	}
	if strings.HasPrefix(cfg.ServerURL, "wss://") {
		tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}
		if cfg.TLSCAFile != "" {
			pem, err := os.ReadFile(cfg.TLSCAFile)
			if err != nil {
				return nil, err
			}
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM(pem) {
				return nil, errors.New("failed to parse custom CA PEM")
			}
			tlsCfg.RootCAs = pool
		}
		if cfg.TLSPinSHA256 != "" {
			pin := strings.ToLower(strings.ReplaceAll(cfg.TLSPinSHA256, ":", ""))
			tlsCfg.VerifyPeerCertificate = func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
				if len(rawCerts) == 0 {
					return errors.New("no server certificate")
				}
				sum := sha256.Sum256(rawCerts[0])
				if hex.EncodeToString(sum[:]) != pin {
					return errors.New("tls certificate pin mismatch")
				}
				return nil
			}
		}
		d.TLSClientConfig = tlsCfg
	}
	return d, nil
}

func hostnameLabel() string {
	h, err := os.Hostname()
	if err != nil || h == "" {
		return "uniworker-host"
	}
	return h
}

func defaultRunnerID() string {
	h := strings.ToLower(hostnameLabel())
	h = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			return r
		}
		return '-'
	}, h)
	if len(h) > 20 {
		h = h[:20]
	}
	return "rn-" + h
}
