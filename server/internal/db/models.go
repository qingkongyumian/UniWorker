package db

import "time"

// Employee represents a Silicon Employee badge (SE-001..SE-014+).
type Employee struct {
	ID                    string           `json:"id"`
	Badge                 string           `json:"badge"`
	Name                  string           `json:"name"`
	Category              string           `json:"category"` // 研发提效 | 交付运维 | 商务法务 | 职能支持
	Role                  string           `json:"role"`
	Archetype             string           `json:"archetype"` // 知识检索 | 分析生成 | 审核单据 | 巡检执行
	Template              string           `json:"template"`  // sql_graph | plan_execute | swimlane_graph | workflow_hitl | agent_routine | rag_agent | supervisor
	ExecutionMode         string           `json:"executionMode"`
	NetworkZone           string           `json:"networkZone"`
	Icon                  string           `json:"icon"`
	Color                 string           `json:"color"`
	Duty                  string           `json:"duty"`
	Status                string           `json:"status"` // 已上岗 | 试运行 | 共创中 | 待认领
	Supervisor            string           `json:"supervisor"`
	CoCreator             string           `json:"coCreator"`
	Model                 string           `json:"model"`
	EinoMode              string           `json:"einoMode"`
	ActiveRevisionID      string           `json:"activeRevisionId"`
	ActiveRevisionVer     string           `json:"activeRevisionVer"`
	BudgetTokens          int64            `json:"budgetTokens"`
	UsedTokens            int64            `json:"usedTokens"`
	SpendMonth            string           `json:"spendMonth"`
	PauseReason           string           `json:"pauseReason"`
	ClosedLoopRate        int              `json:"closedLoopRate"`
	HumanInterventionRate int              `json:"humanInterventionRate"`
	AvgDurationSec        float64          `json:"avgDurationSec"`
	TasksCompleted        int              `json:"tasksCompleted"`
	Guardrails            []string         `json:"guardrails"`
	Skills                []SkillRef       `json:"skills"`
	ToolsAllowlist        []ToolPolicy     `json:"toolsAllowlist"`
	KnowledgeBuckets      []string         `json:"knowledgeBuckets"`
	Routines              []RoutineSpec    `json:"routines"`
	SamplePrompt          string           `json:"samplePrompt"`
	YAMLSpec              string           `json:"yamlSpec"`
	Revisions             []RevisionRecord `json:"revisions,omitempty"`
	UpdatedAt             string           `json:"updatedAt"`
}

type SkillRef struct {
	Name string `json:"name"`
	Ver  string `json:"ver"`
	Desc string `json:"desc"`
}

type ToolPolicy struct {
	Name      string `json:"name"`
	Connector string `json:"connector"`
	HITL      bool   `json:"hitl"`
}

type RoutineSpec struct {
	Name string `json:"name"`
	Cron string `json:"cron"`
}

type RevisionRecord struct {
	ID         string `json:"id"`
	EmployeeID string `json:"employeeId"`
	Ver        string `json:"ver"`
	YAMLSpec   string `json:"yamlSpec"`
	Author     string `json:"author"`
	Note       string `json:"note"`
	Date       string `json:"date"`
}

type Task struct {
	Unread        bool            `json:"unread"`
	Preview       string          `json:"preview,omitempty"`
	ID            string          `json:"id"`
	EmployeeID    string          `json:"employeeId"`
	RevisionID    string          `json:"revisionId"`
	RevisionVer   string          `json:"revisionVer"`
	ExecutionMode string          `json:"executionMode"`
	NetworkZone   string          `json:"networkZone"`
	RunnerID      string          `json:"runnerId"`
	Title         string          `json:"title"`
	Prompt        string          `json:"prompt"`
	Status        string          `json:"status"` // todo | in_progress | waiting_approval | done | blocked | failed
	Priority      string          `json:"priority"`
	Trigger       string          `json:"trigger"`
	RequesterID   string          `json:"requesterId"`
	Requester     string          `json:"requester"`
	RequesterRole string          `json:"requesterRole"`
	CheckpointID  string          `json:"checkpointId"`
	DurationSec   float64         `json:"durationSec"`
	TokensUsed    int64           `json:"tokensUsed"`
	CreatedAt     string          `json:"createdAt"`
	UpdatedAt     string          `json:"updatedAt"`
	Steps         []TraceEvent    `json:"steps"`
	Approval      *ApprovalRecord `json:"approval,omitempty"`
	Artifact      *ArtifactRecord `json:"artifact,omitempty"`
}

type TaskRun struct {
	ID               string `json:"id"`
	TaskID           string `json:"taskId"`
	EmployeeID       string `json:"employeeId"`
	RevisionVer      string `json:"revisionVer"`
	CheckpointID     string `json:"checkpointId"`
	Attempt          int    `json:"attempt"`
	Status           string `json:"status"`
	Model            string `json:"model"`
	PromptTokens     int64  `json:"promptTokens"`
	CompletionTokens int64  `json:"completionTokens"`
	CostCents        int64  `json:"costCents"`
	ErrorMsg         string `json:"errorMsg"`
	StartedAt        string `json:"startedAt"`
	FinishedAt       string `json:"finishedAt"`
}

type TraceEvent struct {
	ID        string `json:"id,omitempty"`
	RunID     string `json:"runId,omitempty"`
	TaskID    string `json:"taskId,omitempty"`
	Seq       int    `json:"seq"`
	Name      string `json:"name"`
	Kind      string `json:"kind"` // system | llm | tool | hitl | error
	LatencyMs int64  `json:"latencyMs"`
	Tokens    int64  `json:"tokens"`
	Detail    string `json:"detail"`
	IO        string `json:"io"`
	CreatedAt string `json:"createdAt,omitempty"`
}

type ApprovalRecord struct {
	CanDecide           bool   `json:"canDecide"`
	ID                  string `json:"id"`
	TaskID              string `json:"taskId"`
	RunID               string `json:"runId"`
	EmployeeID          string `json:"employeeId"`
	TaskTitle           string `json:"taskTitle,omitempty"`
	CheckpointID        string `json:"checkpointId"`
	InterruptID         string `json:"interruptId"`
	OriginalRequesterID string `json:"originalRequesterId"`
	OriginalRequester   string `json:"originalRequester"`
	RequesterRole       string `json:"requesterRole,omitempty"`
	Tool                string `json:"tool"`
	Risk                string `json:"risk"`
	Summary             string `json:"summary"`
	Args                string `json:"args"`
	EditedArgs          string `json:"editedArgs,omitempty"`
	Status              string `json:"status"` // pending | approved | rejected | expired
	DecisionNote        string `json:"decisionNote,omitempty"`
	DecidedBy           string `json:"decidedBy,omitempty"`
	DecidedAt           string `json:"decidedAt,omitempty"`
	ExpiresAt           string `json:"expiresAt"`
	TTLMin              int    `json:"ttlMin"`
	CreatedAt           string `json:"createdAt"`
}

type ArtifactRecord struct {
	ID         string         `json:"id"`
	TaskID     string         `json:"taskId"`
	EmployeeID string         `json:"employeeId"`
	Type       string         `json:"type"`
	Title      string         `json:"title"`
	Payload    map[string]any `json:"payload"`
	Version    int            `json:"version"`
	UpdatedBy  string         `json:"updatedBy"`
	CreatedAt  string         `json:"createdAt"`
}

type MCPConnector struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Proto     string   `json:"proto"`
	Endpoint  string   `json:"endpoint"`
	Auth      string   `json:"auth"`
	Mode      string   `json:"mode"`
	QPS       string   `json:"qps"`
	Enabled   bool     `json:"enabled"`
	Tools     []string `json:"tools"`
	UpdatedAt string   `json:"updatedAt"`
}

type IMBinding struct {
	ID                  string `json:"id"`
	Channel             string `json:"channel"` // feishu | dingtalk | wecom
	Name                string `json:"name"`
	AppOrBotID          string `json:"appOrBotId"`
	ExternalTenantKey   string `json:"externalTenantKey"`
	SecretConfigured    bool   `json:"secretConfigured"`
	RouteMode           string `json:"routeMode"` // hub | per_employee
	DefaultEmployeeID   string `json:"defaultEmployeeId"`
	Enabled             bool   `json:"enabled"`
	Status              string `json:"status"` // ready | connected | disabled
	LastEventAt         string `json:"lastEventAt"`
	MessagesReceivedCnt int64  `json:"messagesReceivedCnt"`
	UpdatedAt           string `json:"updatedAt"`
}

type IMInboxEvent struct {
	ID            string `json:"id"`
	BindingID     string `json:"bindingId"`
	ExternalMsgID string `json:"externalMsgId"`
	ChatID        string `json:"chatId"`
	ChatType      string `json:"chatType"`
	SenderExtID   string `json:"senderExtId"`
	Text          string `json:"text"`
	TaskID        string `json:"taskId"`
	Status        string `json:"status"`
	ReceivedAt    string `json:"receivedAt"`
}

type MCPToolInfo struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema,omitempty"`
	ReadOnly    bool           `json:"readOnly"`
}

type MCPPolicyConfig struct {
	ReadOnlySQL  bool     `json:"readOnlySql" yaml:"readOnlySql"`
	RedactPII    bool     `json:"redactPii" yaml:"redactPii"`
	RequireHITL  bool     `json:"requireHitl" yaml:"requireHitl"`
	MaxBytes     int      `json:"maxBytes" yaml:"maxBytes"`
	AllowedPaths []string `json:"allowedPaths,omitempty" yaml:"allowedPaths,omitempty"`
}

type RunnerMCPServer struct {
	ID           string          `json:"id"`
	RunnerID     string          `json:"runnerId"`
	MCPName      string          `json:"mcpName"`
	Transport    string          `json:"transport"` // stdio | streamable_http | sse
	Lifecycle    string          `json:"lifecycle"` // on_demand | persistent
	Tools        []MCPToolInfo   `json:"tools"`
	Policies     MCPPolicyConfig `json:"policies"`
	HealthStatus string          `json:"healthStatus"` // online | vpn_unavailable | error | disabled
	LastProbeAt  string          `json:"lastProbeAt"`
	LastError    string          `json:"lastError"`
	Enabled      bool            `json:"enabled"`
	UpdatedAt    string          `json:"updatedAt"`
}

type RunnerEnrollToken struct {
	ID                string `json:"id"`
	TokenHash         string `json:"-"`
	OwnerUserID       string `json:"ownerUserId"`
	NetworkZone       string `json:"networkZone"`
	DefaultVisibility string `json:"defaultVisibility"`
	TTLSeconds        int    `json:"ttlSeconds"`
	ExpiresAt         string `json:"expiresAt"`
	ConsumedAt        string `json:"consumedAt,omitempty"`
	ConsumedRunnerID  string `json:"consumedRunnerId,omitempty"`
	CreatedAt         string `json:"createdAt"`
}

type RunnerNode struct {
	ID                 string            `json:"id"`
	Name               string            `json:"name"`
	Kind               string            `json:"kind"` // local_daemon | edge_mcp
	NetworkZone        string            `json:"networkZone"`
	Capabilities       []string          `json:"capabilities"`
	Status             string            `json:"status"` // online | offline | busy | revoked
	OwnerUserID        string            `json:"ownerUserId"`
	PublicKey          string            `json:"publicKey,omitempty"`
	KeyFingerprint     string            `json:"keyFingerprint,omitempty"`
	OSArch             string            `json:"osArch,omitempty"`
	AgentVersion       string            `json:"agentVersion,omitempty"`
	Visibility         string            `json:"visibility"` // owner_only | shared | org
	SharedWith         []string          `json:"sharedWith"`
	MaxConcurrentTasks int               `json:"maxConcurrentTasks"`
	ActiveTasks        int               `json:"activeTasks"`
	E2EEEnabled        bool              `json:"e2eeEnabled"`
	HealthState        string            `json:"healthState"` // online | recently_lost | vpn_degraded | offline | revoked
	LeaseExpiresAt     string            `json:"leaseExpiresAt,omitempty"`
	LocalUIURL         string            `json:"localUiUrl,omitempty"`
	MCPServers         []RunnerMCPServer `json:"mcpServers"`
	LastHeartbeatAt    string            `json:"lastHeartbeatAt"`
	CreatedAt          string            `json:"createdAt"`
}

type AuditLog struct {
	ID           string `json:"id"`
	ActorID      string `json:"actorId"`
	ActorName    string `json:"actorName"`
	Action       string `json:"action"`
	ResourceType string `json:"resourceType"`
	ResourceID   string `json:"resourceId"`
	Detail       string `json:"detail"`
	CreatedAt    string `json:"createdAt"`
}

type AuditQuery struct {
	Keyword      string
	Category     string
	Action       string
	Actor        string
	ResourceType string
	ResourceID   string
	From         string
	To           string
	Page         int
	PageSize     int
}

type AuditQueryResult struct {
	Items         []AuditLog `json:"items"`
	Total         int        `json:"total"`
	Page          int        `json:"page"`
	PageSize      int        `json:"pageSize"`
	Actors        []string   `json:"actors"`
	ResourceTypes []string   `json:"resourceTypes"`
}

type UserRecord struct {
	ID           string `json:"id"`
	Username     string `json:"username"`
	DisplayName  string `json:"displayName"`
	Role         string `json:"role"`
	Dept         string `json:"dept"`
	Status       string `json:"status"`
	PasswordHash string `json:"-"`
}

type Settings struct {
	LLMBaseURL     string `json:"llmBaseUrl"`
	LLMModel       string `json:"llmModel"`
	LLMKeySet      bool   `json:"llmKeySet"`
	RuntimeMode    string `json:"runtimeMode"` // "openai_live" | "eino_local_sim"
	DBDriver       string `json:"dbDriver"`
	ApprovalTTLSec int    `json:"approvalTtlSec"`
	MCPGatewayURL  string `json:"mcpGatewayUrl"`
	DaemonWSURL    string `json:"daemonWsUrl"`
}

type BrandingConfig struct {
	Notice        string `json:"notice"`
	Support       string `json:"support"`
	Accent        string `json:"accent"`
	OrgName       string `json:"orgName"`
	PlatformName  string `json:"platformName"`
	Subtitle      string `json:"subtitle"`
	BadgeTitle    string `json:"badgeTitle"`
	WorkspaceName string `json:"workspaceName"`
	LogoText      string `json:"logoText"`
}

func nowStr() string {
	return time.Now().Format("2006-01-02 15:04:05")
}

func shortNow() string {
	return time.Now().Format("2006-01-02 15:04")
}
