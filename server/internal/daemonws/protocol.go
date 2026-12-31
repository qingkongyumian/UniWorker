package daemonws

import (
	"encoding/json"

	"uniworker/internal/db"
)

// Message is the outer WebSocket envelope. After zero-trust handshake completes,
// all control & RPC traffic is carried inside Type="enc" (EncFrame AES-256-GCM ciphertext).
type Message struct {
	Type    string          `json:"type"` // challenge | auth | auth_ack | auth_err | enc
	Payload json.RawMessage `json:"payload"`
}

// InnerMessage is the decrypted envelope inside EncFrame.
type InnerMessage struct {
	Type    string          `json:"type"` // heartbeat | heartbeat_ack | mcp_sync | mcp_call | mcp_result | probe_req | probe_res | pending_work | error
	Payload json.RawMessage `json:"payload"`
}

type ChallengePayload struct {
	Nonce             string `json:"nonce"`
	ServerX25519Pub   string `json:"serverX25519Pub"`
	ServerTime        int64  `json:"serverTime"`
	ServerPublicKey   string `json:"serverPublicKey,omitempty"`
	ServerSignature   string `json:"serverSignature,omitempty"`
	ServerFingerprint string `json:"serverFingerprint,omitempty"`
}

type AuthPayload struct {
	RunnerID       string               `json:"runnerId"`
	Name           string               `json:"name"`
	Kind           string               `json:"kind"`
	NetworkZone    string               `json:"networkZone"`
	OSArch         string               `json:"osArch"`
	AgentVersion   string               `json:"agentVersion"`
	Capabilities   []string             `json:"capabilities"`
	LocalUIURL     string               `json:"localUiUrl,omitempty"`
	PublicKey      string               `json:"publicKey"`
	AgentX25519Pub string               `json:"agentX25519Pub"`
	Signature      string               `json:"signature"`
	EnrollToken    string               `json:"enrollToken,omitempty"`
	MCPServers     []db.RunnerMCPServer     `json:"mcpServers,omitempty"`
	Agents         []db.RunnerAgentInstance `json:"agents,omitempty"`
}

type AuthAckPayload struct {
	Status         string `json:"status"`
	RunnerID       string `json:"runnerId"`
	OwnerUserID    string `json:"ownerUserId"`
	Visibility     string `json:"visibility"`
	KeyFingerprint string `json:"keyFingerprint"`
	E2EE           bool   `json:"e2ee"`
	LeaseExpiresAt string `json:"leaseExpiresAt,omitempty"`
}

type HeartbeatPayload struct {
	RunnerID    string               `json:"runnerId"`
	Ts          int64                `json:"ts"`
	HealthState string               `json:"healthState,omitempty"`
	MCPServers  []db.RunnerMCPServer     `json:"mcpServers,omitempty"`
	Agents      []db.RunnerAgentInstance `json:"agents,omitempty"`
}

type MCPCallRequest struct {
	CallID   string         `json:"callId"`
	MCPName  string         `json:"mcpName"`
	ToolName string         `json:"toolName"`
	Args     map[string]any `json:"args"`
}

type MCPCallResult struct {
	CallID        string `json:"callId"`
	OK            bool   `json:"ok"`
	Content       string `json:"content"`
	Error         string `json:"error,omitempty"`
	BlockedBy     string `json:"blockedBy,omitempty"` // sql_readonly_ast | path_jail | max_bytes | hitl_required
	RedactedCount int64  `json:"redactedCount,omitempty"`
	LatencyMs     int64  `json:"latencyMs,omitempty"`
}

type ProbeRequest struct {
	ReqID string `json:"reqId"`
}

type ProbeResponse struct {
	ReqID      string               `json:"reqId"`
	MCPServers []db.RunnerMCPServer `json:"mcpServers"`
	Error      string               `json:"error,omitempty"`
}

type BridgedToolDescriptor struct {
	RunnerID    string             `json:"runnerId"`
	RunnerName  string             `json:"runnerName"`
	NetworkZone string             `json:"networkZone"`
	MCPName     string             `json:"mcpName"`
	ToolName    string             `json:"toolName"`
	FullName    string             `json:"fullName"` // <runnerId>__<mcpName>__<toolName>
	Description string             `json:"description"`
	InputSchema map[string]any     `json:"inputSchema,omitempty"`
	ReadOnly    bool               `json:"readOnly"`
	Policies    db.MCPPolicyConfig `json:"policies"`
}
