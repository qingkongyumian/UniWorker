package daemonws_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"uniworker/internal/auth"
	"uniworker/internal/daemonws"
	"uniworker/internal/db"
)

func TestZeroTrustEnrollEd25519E2EEAndOwnerIsolation(t *testing.T) {
	ctx := context.Background()
	store, err := db.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer store.Close()

	hub := daemonws.NewHub(store)
	ts := httptest.NewServer(http.HandlerFunc(hub.ServeWS))
	defer ts.Close()
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http")

	// 1. Create a single-use enrollment token owned by u-alice
	plainTok := "uw_enr_test_once_123"
	_, err = store.CreateEnrollToken(ctx, db.RunnerEnrollToken{
		TokenHash:         daemonws.HashEnrollToken(plainTok),
		OwnerUserID:       "u-alice",
		NetworkZone:       "cust-vpn-test",
		DefaultVisibility: "owner_only",
		TTLSeconds:        3600,
	})
	if err != nil {
		t.Fatalf("create enroll token: %v", err)
	}

	// 2. Reject forged Ed25519 signature
	badKP, _ := daemonws.GenerateIdentityKey()
	if err := dialHandshakeOnly(wsURL, "rn-bad", badKP.PublicKey, badKP.PrivateKey, plainTok, true); err == nil {
		t.Fatalf("expected forged Ed25519 signature to be rejected")
	}

	// 3. Connect legitimate agent with enroll token & establish E2EE tunnel
	kp, err := daemonws.GenerateIdentityKey()
	if err != nil {
		t.Fatalf("gen identity: %v", err)
	}
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial ws: %v", err)
	}
	defer conn.Close()

	var chEnv daemonws.Message
	if err := conn.ReadJSON(&chEnv); err != nil || chEnv.Type != "challenge" {
		t.Fatalf("expected challenge, got %+v err=%v", chEnv, err)
	}
	var ch daemonws.ChallengePayload
	_ = json.Unmarshal(chEnv.Payload, &ch)

	agentPriv, agentPub, _ := daemonws.GenerateEphemeralX25519()
	transcript := daemonws.ChallengeTranscript(ch.Nonce, "rn-alice-pc", agentPub, ch.ServerX25519Pub)
	sig, _ := daemonws.SignChallenge(kp.PrivateKey, transcript)
	authBytes, _ := json.Marshal(daemonws.AuthPayload{
		RunnerID:       "rn-alice-pc",
		Name:           "Alice VPN Laptop",
		NetworkZone:    "cust-vpn-test",
		OSArch:         "linux/amd64",
		AgentVersion:   "test",
		PublicKey:      kp.PublicKey,
		AgentX25519Pub: agentPub,
		Signature:      sig,
		EnrollToken:    plainTok,
		MCPServers: []db.RunnerMCPServer{{
			MCPName:      "dbx",
			Transport:    "stdio",
			Lifecycle:    "on_demand",
			HealthStatus: "online",
			Enabled:      true,
			Policies:     db.MCPPolicyConfig{ReadOnlySQL: true, RedactPII: true, MaxBytes: 65536},
			Tools:        []db.MCPToolInfo{{Name: "query_sql", Description: "readonly sql", ReadOnly: true}},
		}},
	})
	_ = conn.WriteJSON(daemonws.Message{Type: "auth", Payload: authBytes})

	var ackEnv daemonws.Message
	if err := conn.ReadJSON(&ackEnv); err != nil || ackEnv.Type != "auth_ack" {
		t.Fatalf("expected auth_ack, got %+v err=%v", ackEnv, err)
	}
	e2ee, err := daemonws.NewE2EESession(agentPriv, ch.ServerX25519Pub, ch.Nonce, false)
	if err != nil {
		t.Fatalf("e2ee session: %v", err)
	}

	// 4. Verify single-use token cannot be reused
	kp2, _ := daemonws.GenerateIdentityKey()
	if err := dialHandshakeOnly(wsURL, "rn-attacker", kp2.PublicKey, kp2.PrivateKey, plainTok, false); err == nil {
		t.Fatalf("expected consumed enroll token to be rejected")
	}

	// 5. Verify owner_only isolation: Bob cannot invoke Alice's runner
	bob := auth.Principal{UserID: "u-bob", Username: "bob", DisplayName: "Bob", Role: "user", Status: "active"}
	if _, err := hub.CallMCP(ctx, bob, "rn-alice-pc", "dbx", "query_sql", map[string]any{"sql": "SELECT 1"}); err == nil {
		t.Fatalf("expected owner_only runner to reject Bob")
	}

	// 6. Verify encrypted RPC wire payload does NOT contain plaintext SQL & decrypts cleanly
	secretSQL := "SELECT secret_col_9911 FROM cust_orders"
	capturedRaw := make(chan string, 1)
	doneCh := make(chan struct{})
	go func() {
		defer close(doneCh)
		var env daemonws.Message
		if err := conn.ReadJSON(&env); err != nil {
			return
		}
		capturedRaw <- string(env.Payload)
		var frame daemonws.EncFrame
		_ = json.Unmarshal(env.Payload, &frame)
		pt, err := e2ee.Decrypt(frame)
		if err != nil {
			t.Errorf("agent decrypt failed: %v", err)
			return
		}
		// Replay check: decrypting same frame again must fail!
		if _, err := e2ee.Decrypt(frame); err == nil {
			t.Errorf("expected E2EE replay rejection")
		}
		var inner daemonws.InnerMessage
		_ = json.Unmarshal(pt, &inner)
		var req daemonws.MCPCallRequest
		_ = json.Unmarshal(inner.Payload, &req)
		resBytes, _ := json.Marshal(daemonws.MCPCallResult{CallID: req.CallID, OK: true, Content: `{"rows":1}`, RedactedCount: 1})
		respInner, _ := json.Marshal(daemonws.InnerMessage{Type: "mcp_result", Payload: resBytes})
		respFrame, _ := e2ee.Encrypt(respInner)
		rfb, _ := json.Marshal(respFrame)
		_ = conn.WriteJSON(daemonws.Message{Type: "enc", Payload: rfb})
	}()

	alice := auth.Principal{UserID: "u-alice", Username: "alice", DisplayName: "Alice", Role: "user", Status: "active"}
	res, err := hub.CallMCP(ctx, alice, "rn-alice-pc", "dbx", "query_sql", map[string]any{"sql": secretSQL})
	if err != nil || !res.OK {
		t.Fatalf("alice CallMCP failed: res=%+v err=%v", res, err)
	}
	<-doneCh
	rawWire := <-capturedRaw
	if strings.Contains(rawWire, "secret_col_9911") || strings.Contains(rawWire, "cust_orders") {
		t.Fatalf("SECURITY FAILURE: plaintext SQL leaked on wire: %s", rawWire)
	}

	// 7. Revoke runner public key -> session disconnects & reconnect refused
	if err := hub.RevokeAndDisconnect(ctx, "rn-alice-pc"); err != nil {
		t.Fatalf("revoke failed: %v", err)
	}
	time.Sleep(50 * time.Millisecond)
	if hub.IsOnline("rn-alice-pc") {
		t.Fatalf("expected revoked runner to be disconnected")
	}
	if err := dialHandshakeOnly(wsURL, "rn-alice-pc", kp.PublicKey, kp.PrivateKey, "", false); err == nil {
		t.Fatalf("expected revoked runner reconnect to be rejected")
	}
}

func TestE2EEReplayAndKeyMismatch(t *testing.T) {
	sPriv, sPub, _ := daemonws.GenerateEphemeralX25519()
	aPriv, aPub, _ := daemonws.GenerateEphemeralX25519()
	salt, _ := daemonws.RandomNonceB64(32)

	serverSess, err := daemonws.NewE2EESession(sPriv, aPub, salt, true)
	if err != nil {
		t.Fatal(err)
	}
	agentSess, err := daemonws.NewE2EESession(aPriv, sPub, salt, false)
	if err != nil {
		t.Fatal(err)
	}
	f, err := agentSess.Encrypt([]byte(`{"sql":"SELECT 1"}`))
	if err != nil {
		t.Fatal(err)
	}
	pt, err := serverSess.Decrypt(f)
	if err != nil || string(pt) != `{"sql":"SELECT 1"}` {
		t.Fatalf("unexpected decrypt: %s %v", string(pt), err)
	}
	if _, err := serverSess.Decrypt(f); err == nil {
		t.Fatalf("expected replay rejection on duplicate seq")
	}
}

func TestServerHostChallengeSignaturePreventsMITM(t *testing.T) {
	srvKP, err := daemonws.GenerateIdentityKey()
	if err != nil {
		t.Fatal(err)
	}
	_, srvXPub, err := daemonws.GenerateEphemeralX25519()
	if err != nil {
		t.Fatal(err)
	}
	nonce, _ := daemonws.RandomNonceB64(32)
	ts := time.Now().Unix()
	sig, err := daemonws.SignChallenge(srvKP.PrivateKey, daemonws.ServerChallengeTranscript(nonce, srvXPub, ts))
	if err != nil {
		t.Fatal(err)
	}
	if !daemonws.VerifyChallenge(srvKP.PublicKey, daemonws.ServerChallengeTranscript(nonce, srvXPub, ts), sig) {
		t.Fatal("genuine server challenge signature failed verification")
	}
	_, attackerXPub, _ := daemonws.GenerateEphemeralX25519()
	if daemonws.VerifyChallenge(srvKP.PublicKey, daemonws.ServerChallengeTranscript(nonce, attackerXPub, ts), sig) {
		t.Fatal("tampered ServerX25519Pub must fail signature verification")
	}
}

func TestStdioMCPClientRoundtrip(t *testing.T) {
	// Sanity verify official mcp/go-sdk InMemoryTransports roundtrip with v1.9.1
	t1, t2 := mcp.NewInMemoryTransports()
	srv := mcp.NewServer(&mcp.Implementation{Name: "test-dbx", Version: "1.0"}, nil)
	type QArgs struct {
		SQL string `json:"sql"`
	}
	mcp.AddTool(srv, &mcp.Tool{Name: "query_sql", Description: "test"}, func(_ context.Context, _ *mcp.CallToolRequest, a QArgs) (*mcp.CallToolResult, any, error) {
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "OK:" + a.SQL}}}, nil, nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = srv.Run(ctx, t1) }()

	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0"}, nil)
	cs, err := client.Connect(ctx, t2, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer cs.Close()
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "query_sql", Arguments: map[string]any{"sql": "SELECT 1"}})
	if err != nil || res.IsError {
		t.Fatalf("call tool: %+v err=%v", res, err)
	}
}

func dialHandshakeOnly(wsURL, id, pub, priv, enrollTok string, forgeSig bool) error {
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		return err
	}
	defer conn.Close()
	var chEnv daemonws.Message
	if err := conn.ReadJSON(&chEnv); err != nil {
		return err
	}
	var ch daemonws.ChallengePayload
	_ = json.Unmarshal(chEnv.Payload, &ch)
	_, aPub, _ := daemonws.GenerateEphemeralX25519()
	transcript := daemonws.ChallengeTranscript(ch.Nonce, id, aPub, ch.ServerX25519Pub)
	sig, _ := daemonws.SignChallenge(priv, transcript)
	if forgeSig {
		sig = "AAAA" + sig[4:]
	}
	ab, _ := json.Marshal(daemonws.AuthPayload{
		RunnerID:       id,
		PublicKey:      pub,
		AgentX25519Pub: aPub,
		Signature:      sig,
		EnrollToken:    enrollTok,
	})
	_ = conn.WriteJSON(daemonws.Message{Type: "auth", Payload: ab})
	var ack daemonws.Message
	if err := conn.ReadJSON(&ack); err != nil {
		return err
	}
	if ack.Type != "auth_ack" {
		return &jsonErr{msg: string(ack.Payload)}
	}
	return nil
}

type jsonErr struct{ msg string }

func (e *jsonErr) Error() string { return e.msg }
