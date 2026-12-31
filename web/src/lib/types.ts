export interface Principal {
  userId: string;
  username: string;
  displayName: string;
  role: string;
  dept: string;
  status: string;
  // 仅在服务端开启 UNIWORKER_RBAC_ENFORCE 后返回
  menus?: Record<string, string>;
  scope?: { all: boolean; dept: string; own: boolean; projects: string[] };
}

export interface Factory {
  id: string;
  code: string;
  name: string;
  region: string;
  color: string;
  status: string;
  clonedFrom: string;
  modelUrl: string;
  modelName: string;
  modelReady: boolean;
  checklist?: { host?: boolean; model?: boolean; im?: boolean };
  employeeCount: number;
  hostCount: number;
  botCount: number;
  memberCount: number;
  createdAt: string;
}

export interface FactoryMember {
  factoryId: string;
  userId: string;
  username: string;
  displayName: string;
  role: string;
  dept: string;
  imBound: string;
  status: string;
}

export interface SkillRef {
  name: string;
  ver: string;
  desc: string;
}

export interface ToolPolicy {
  name: string;
  connector: string;
  hitl: boolean;
}

export interface RevisionRecord {
  id: string;
  employeeId: string;
  ver: string;
  yamlSpec: string;
  author: string;
  note: string;
  date: string;
}

export interface Employee {
  id: string;
  badge: string;
  name: string;
  category: string;
  role: string;
  archetype: string;
  template: string;
  executionMode: string;
  networkZone: string;
  icon: string;
  color: string;
  duty: string;
  status: string;
  supervisor: string;
  coCreator: string;
  model: string;
  einoMode: string;
  activeRevisionId: string;
  activeRevisionVer: string;
  budgetTokens: number;
  usedTokens: number;
  pauseReason: string;
  closedLoopRate: number;
  humanInterventionRate: number;
  avgDurationSec: number;
  tasksCompleted: number;
  guardrails: string[];
  skills: SkillRef[];
  toolsAllowlist: ToolPolicy[];
  knowledgeBuckets: string[];
  samplePrompt: string;
  yamlSpec: string;
  revisions?: RevisionRecord[];
  updatedAt: string;
}

export interface TraceEvent {
  id?: string;
  runId?: string;
  taskId?: string;
  seq: number;
  name: string;
  kind: string;
  latencyMs: number;
  tokens: number;
  detail: string;
  io: string;
  createdAt?: string;
}

export interface ArtifactRecord {
  id: string;
  taskId: string;
  employeeId: string;
  type: string;
  title: string;
  payload: Record<string, any>;
  version: number;
  updatedBy: string;
  createdAt: string;
}

export interface ApprovalRecord {
  canDecide: boolean;
  id: string;
  taskId: string;
  runId: string;
  employeeId: string;
  taskTitle?: string;
  checkpointId: string;
  interruptId: string;
  originalRequesterId: string;
  originalRequester: string;
  requesterRole?: string;
  tool: string;
  risk: string;
  summary: string;
  args: string;
  editedArgs?: string;
  status: string;
  decisionNote?: string;
  decidedBy?: string;
  decidedAt?: string;
  expiresAt: string;
  ttlMin: number;
  createdAt: string;
}

export interface Task {
  unread?: boolean;
  preview?: string;
  id: string;
  employeeId: string;
  revisionId: string;
  revisionVer: string;
  executionMode: string;
  networkZone: string;
  runnerId: string;
  title: string;
  prompt: string;
  status: string;
  priority: string;
  trigger: string;
  requesterId: string;
  requester: string;
  requesterRole: string;
  checkpointId: string;
  durationSec: number;
  tokensUsed: number;
  createdAt: string;
  updatedAt: string;
  steps: TraceEvent[];
  approval?: ApprovalRecord;
  artifact?: ArtifactRecord;
}

export interface MCPToolInfo {
  name: string;
  description: string;
  readOnly: boolean;
}

export interface MCPPolicyConfig {
  readOnlySql: boolean;
  redactPii: boolean;
  requireHitl: boolean;
  maxBytes: number;
  allowedPaths?: string[];
}

export interface RunnerMCPServer {
  id: string;
  runnerId: string;
  mcpName: string;
  transport: string;
  lifecycle: string;
  tools: MCPToolInfo[];
  policies: MCPPolicyConfig;
  healthStatus: string;
  lastProbeAt: string;
  lastError: string;
  enabled: boolean;
  updatedAt: string;
}

export interface RunnerNode {
  id: string;
  name: string;
  kind: string;
  networkZone: string;
  capabilities: string[];
  status: string;
  ownerUserId: string;
  keyFingerprint?: string;
  osArch?: string;
  agentVersion?: string;
  visibility: string;
  sharedWith?: string[];
  maxConcurrentTasks: number;
  activeTasks: number;
  e2eeEnabled: boolean;
  healthState?: string;
  localUiUrl?: string;
  leaseExpiresAt?: string;
  lastHeartbeatAt?: string;
  mcpServers?: RunnerMCPServer[];
}

export interface IMBinding {
  id: string;
  channel: string;
  name: string;
  appOrBotId: string;
  externalTenantKey: string;
  secretConfigured: boolean;
  routeMode: string;
  defaultEmployeeId: string;
  enabled: boolean;
  status: string;
  lastEventAt: string;
  messagesReceivedCnt: number;
  updatedAt: string;
}

export interface IMInboxEvent {
  id: string;
  bindingId: string;
  externalMsgId: string;
  chatId: string;
  chatType: string;
  senderExtId: string;
  text: string;
  taskId: string;
  status: string;
  receivedAt: string;
}

export interface MCPConnector {
  id: string;
  name: string;
  proto: string;
  endpoint: string;
  auth: string;
  mode: string;
  qps: string;
  enabled: boolean;
  tools: string[];
  updatedAt: string;
}

export interface RedactionRule {
  id: string;
  name: string;
  pattern: string;
  replacement: string;
  enabled: boolean;
  hitsToday: number;
}

export interface AuditLog {
  id: string;
  actorId: string;
  actorName: string;
  action: string;
  resourceType: string;
  resourceId: string;
  detail: string;
  createdAt: string;
}

export interface AuditQueryParams {
  q?: string;
  category?: string;
  action?: string;
  actor?: string;
  resourceType?: string;
  resourceId?: string;
  from?: string;
  to?: string;
  page?: number;
  pageSize?: number;
}

export interface AuditQueryResult {
  items: AuditLog[];
  total: number;
  page: number;
  pageSize: number;
  actors: string[];
  resourceTypes: string[];
}

export interface AppSettings {
  llmBaseUrl?: string;
  llmKeySet?: boolean;
  llmModel?: string;
  runtimeMode?: string;
  llmDefaultModel?: string;
  approvalTtlSeconds?: number;
  publicUrl?: string;
  [key: string]: any;
}

export interface BrandingConfig {
  notice?: string;
  support?: string;
  accent?: string;
  orgName: string;
  platformName: string;
  subtitle: string;
  badgeTitle: string;
  workspaceName: string;
  logoText: string;
}

export type ViewKey =
  | 'badges'
  | 'tasks'
  | 'approvals'
  | 'hosts'
  | 'channels'
  | 'tools'
  | 'settings'
  | 'guide';

export type Plan = { model?: string; agent: string; host: string; skills: string[]; tools: string[] };
export type Catalog = {
  models: string[];
  agents: string[];
  grants: Record<string, string[]>;
  skills: string[];
  tools: { host: string; label: string; name: string; read: boolean; zone: string }[];
};
export type Message = { seq: number; run: string; speaker: string; body: string; at: string };
export type WorkKind = 'project' | 'issue' | 'doc' | 'squad' | 'template';
export type Work = {
  id: string;
  kind: WorkKind;
  title: string;
  body: string;
  version: number;
  owner: string;
  project: string;
  modified: string;
  private: boolean;
  archived: boolean;
  members: string[];
  steps: string[];
  stage: number;
  state: string;
  employee: string;
  assignee: string;
  start: string;
  folder: string;
  due: string;
  priority: string;
  labels: string;
  parent: string;
  source: string;
  blocker: string;
  duplicate: string;
  tasks: string[];
  fields: Record<string, string>;
  comments: {
    mention?: string;
    proposed?: string;
    accepted?: boolean;
    line?: number;
    anchor?: string;
    reactions?: Record<string, string[]>;
    id: string;
    body: string;
    name: string;
    author: string;
    reply: string;
    at: string;
    likes: string[];
    pinned: boolean;
    resolved: boolean;
    deleted: boolean;
  }[];
};

/* ---------- API 响应类型（原先散落在 api.ts 的内联匿名类型） ---------- */

export interface ChatSummary {
  id: string;
  title: string;
  employee: string;
  version: number;
  pinned: boolean;
  archived: boolean;
}

export interface ChatTurn {
  version: number;
  model: string;
  prompt: string;
  answer: string;
  at: string;
}

export interface WorkFileEntry {
  name: string;
  id: string;
  size: number;
  mime: string;
  owner: string;
}

export interface WorkFiles {
  write: boolean;
  manage: boolean;
  budget: number;
  used: number;
  files: WorkFileEntry[];
}

export interface AuthSession {
  id: string;
  label: string;
  current: boolean;
  issued: number;
  expires: number;
  scope: string;
}

export interface Notice {
  id: string;
  title: string;
  version: number;
  at: string;
  until: number;
  read: boolean;
  archived: boolean;
}

export interface PlanItem {
  id: string;
  title: string;
  enabled: boolean;
  due: number;
  hook: boolean;
  output: string;
  filter: string;
  schedule: string;
  employee: string;
  prompt: string;
}

export interface PlanHistoryEntry {
  plan: string;
  at: string;
  task: string;
  outcome: string;
  key: string;
  result: string;
  retryable: boolean;
  model: string;
  input: number;
  output: number;
}

export interface PlansResult {
  plans: PlanItem[];
  history: PlanHistoryEntry[];
}

export interface SearchHit {
  id: string;
  title: string;
  body: string;
}

export interface AnalyticsRow {
  task: string;
  employee: string;
  status: string;
  model: string;
  started: string;
  input: number;
  output: number;
}

export interface WorkRevision {
  version: number;
  actor: string;
  at: string;
  title: string;
  body: string;
}

export interface TaskExecution {
  employeeId: string;
  status: string;
  selection: Plan;
  agents: string[];
}

export interface RunContext {
  selection: Plan;
  goal: string;
  output: string;
}

export interface TaskRun {
  id: string;
  attempt: number;
  startedAt: string;
  status: string;
  model: string;
}

export interface ThreadResult {
  runs: TaskRun[];
  messages: Message[];
  selection: Plan | null;
}

export interface AuthProviders {
  strict: boolean;
  allowDemoSso?: boolean;
  providers: { id: string; label: string; enabled: boolean }[];
}

export interface LoginResult {
  token: string;
  user: Principal;
}

export interface EnrollToken {
  id: string;
  token: string;
  expiresAt: string;
  networkZone: string;
  linuxCommand: string;
  winCommand: string;
  wsUrl: string;
}

export interface ProbeResult {
  runnerId: string;
  mcpServers: RunnerMCPServer[];
}

export interface RunnerMCPCallResult {
  ok: boolean;
  content?: string;
  error?: string;
  blockedBy?: string;
  redactedCount?: number;
  latencyMs?: number;
}

export interface SenderMapping {
  id: string;
  external: string;
  user: string;
}

export interface ChannelsResult {
  bindings: IMBinding[];
  inbox: IMInboxEvent[];
}

export interface RedactTestResult {
  text: string;
  totalHits: number;
  ruleCounts: Record<string, number>;
}

/* ---------- 全局执行记录与节点检索 ---------- */

export interface RunRecord {
  id: string;
  taskId: string;
  taskTitle: string;
  employeeId: string;
  attempt: number;
  status: string;
  model: string;
  promptTokens: number;
  completionTokens: number;
  startedAt: string;
  finishedAt: string;
  errorMsg?: string;
}

export interface NodeHit {
  id: string;
  runId: string;
  taskId: string;
  taskTitle: string;
  seq: number;
  name: string;
  kind: string;
  latencyMs: number;
  detail: string;
  createdAt: string;
}

/* ---------- 资源标识 ---------- */

export interface IdentityResolution {
  type: string;
  id: string;
  uid: string;
  code: string;
  handle: string;
  scope: string;
  parentUid: string;
  version: string;
  createdAt: string;
  via: string;
  retired: boolean;
  idForm: string;
  pathForm: string;
}

export interface IdentityRule {
  type: string;
  codePrefix: string;
  parent: string;
  name: string;
  versioned: boolean;
}

export interface DuplicateGroup {
  type: string;
  scope: string;
  name: string;
  level: string;
  members: string[];
}

/* ---------- Agent 矩阵与服务端本机 Agent ---------- */

export interface RunnerAgentInstance {
  id: string;
  runnerId: string;
  agentKey: string;
  name: string;
  handle: string;
  version: string;
  latestVersion: string;
  cmd: string;
  model: string;
  status: string;
  enabled: boolean;
  slots: number;
  activeSlots: number;
  lastError: string;
  reportedAt: string;
  archivedAt?: string;
}

export interface AgentMatrixRow {
  runnerId: string;
  runnerName: string;
  networkZone: string;
  status: string;
  instances: RunnerAgentInstance[];
}

export interface AgentCatalogEntry {
  agentKey: string;
  name: string;
  latestVersion: string;
  installHint: string;
}

export interface ServerAgent {
  id: string;
  name: string;
  binary: string;
  version: string;
  path: string;
  kind: string;
  credentialMode: string;
  providerId: string;
  sandboxDir: string;
  slots: number;
  activeSlots: number;
  enabled: boolean;
  createdAt: string;
  archivedAt?: string;
}

/* ---------- 角色与菜单权限 ---------- */

export interface Role {
  id: string;
  code: string;
  name: string;
  desc: string;
  builtin: boolean;
  dataScope: string;
  menus: Record<string, string>;
  projects: string[];
  archivedAt: string;
  createdAt: string;
  updatedAt: string;
}

export interface RbacMenuItem {
  key: string;
  label: string;
}

export interface RbacMenuGroup {
  title: string;
  items: RbacMenuItem[];
}

export interface RbacMenus {
  groups: RbacMenuGroup[];
  levels: string[][];
  scopes: string[][];
}

/* ---------- 主管规划 ---------- */

export interface Proposal {
  id: string;
  title: string;
  body: string;
  priority: string;
  employeeId: string;
}
