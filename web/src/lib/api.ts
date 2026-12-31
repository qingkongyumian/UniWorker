import type {
  AnalyticsRow,
  AuthProviders,
  AuthSession,
  ChannelsResult,
  ChatSummary,
  ChatTurn,
  EnrollToken,
  LoginResult,
  NodeHit,
  Notice,
  PlansResult,
  ProbeResult,
  RedactTestResult,
  RunContext,
  RunnerAgentInstance,
  RunRecord,
  RunnerMCPCallResult,
  SearchHit,
  ServerAgent,
  SenderMapping,
  TaskExecution,
  ThreadResult,
  WorkFiles,
  WorkRevision,
  Work,
  Plan,
  Catalog,
  Message,
  AppSettings,
  ApprovalRecord,
  ArtifactRecord,
  AuditLog,
  AuditQueryParams,
  AuditQueryResult,
  BrandingConfig,
  Employee,
  Factory,
  FactoryMember,
  AgentCatalogEntry,
  AgentMatrixRow,
  IMBinding,
  RbacMenus,
  Role,
  IdentityResolution,
  IdentityRule,
  DuplicateGroup,
  IMInboxEvent,
  MCPConnector,
  Principal,
  Proposal,
  RedactionRule,
  RunnerNode,
  Task,
  TraceEvent,
} from './types';

const TOKEN_KEY = 'uniworker_token';
const FACTORY_KEY = 'uniworker_factory';

let onUnauthorized: (() => void) | null = null;
export function setUnauthorizedHandler(fn: (() => void) | null) {
  onUnauthorized = fn;
}

export function getToken(): string {
  return localStorage.getItem(TOKEN_KEY) || '';
}
export function setToken(tok: string) {
  if (tok) localStorage.setItem(TOKEN_KEY, tok);
  else localStorage.removeItem(TOKEN_KEY);
}
export function getFactoryId(): string {
  return localStorage.getItem(FACTORY_KEY) || 'hz-01';
}
export function setFactoryId(fid: string) {
  localStorage.setItem(FACTORY_KEY, fid || 'hz-01');
}

async function req<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    'X-Factory-ID': getFactoryId(),
    ...((init.headers as Record<string, string>) || {}),
  };
  const tok = getToken();
  if (tok) headers['Authorization'] = `Bearer ${tok}`;
  const res = await fetch(path, { ...init, headers });
  if (res.status === 401) {
    if (!path.includes('/auth/login')) {
      setToken('');
      if (onUnauthorized) onUnauthorized();
    }
    const err = await res.json().catch(() => ({ error: '未授权，请先登录' }));
    throw new Error(err.error || '未授权');
  }
  if (!res.ok) {
    const err = await res.json().catch(() => ({ error: `HTTP ${res.status}` }));
    throw new Error(err.error || `HTTP ${res.status}`);
  }
  return res.json() as Promise<T>;
}

export const api = {
  chats: () =>
    req<ChatSummary[]>('/api/v1/chats'),
  turns: (id: string, before = 0) =>
    req<ChatTurn[]>('/api/v1/chats?id=' + encodeURIComponent(id) + '&before=' + before),
  chat: (body: object) =>
    req<{ id: string }>('/api/v1/chats', { method: 'POST', body: JSON.stringify(body) }),
  files: (id: string) =>
    req<WorkFiles>('/api/v1/work/' + encodeURIComponent(id) + '/files'),
  file: (id: string, f: string) =>
    req<{ content: string }>(
      '/api/v1/work/' + encodeURIComponent(id) + '/files?file=' + encodeURIComponent(f),
    ),
  changeFile: (id: string, body: object) =>
    req('/api/v1/work/' + encodeURIComponent(id) + '/files', { method: 'POST', body: JSON.stringify(body) }),
  addModel: (name: string) =>
    req('/api/v1/resources/models', { method: 'POST', body: JSON.stringify({ name }) }),
  sessions: () =>
    req<AuthSession[]>('/api/v1/auth/sessions'),
  session: (body: object) =>
    req<{ token?: string }>('/api/v1/auth/sessions', { method: 'POST', body: JSON.stringify(body) }),
  notices: (action?: string, versions?: Record<string, number>) =>
    req<Notice[]>('/api/v1/notices', action ? { method: 'POST', body: JSON.stringify({ action, versions }) } : {}),
  plans: (archived = false) =>
    req<PlansResult>('/api/v1/plans' + (archived ? '?archived=1' : '')),
  plan: (action: string, plan: object, key?: string) =>
    req<{ id: string; secret?: string; task?: string }>('/api/v1/plans', {
      method: 'POST',
      body: JSON.stringify({ action, plan, key }),
    }),
  search: (q: string) =>
    req<SearchHit[]>('/api/v1/search?q=' + encodeURIComponent(q)),
  metrics: (after: string) =>
    req<AnalyticsRow[]>('/api/v1/analytics?after=' + encodeURIComponent(after)),
  work: () => req<{ items: Work[]; people: Record<string, string> }>('/api/v1/work'),
  changeWork: (body: object) => req<Work[]>('/api/v1/work', { method: 'POST', body: JSON.stringify(body) }),
  history: (id: string) =>
    req<WorkRevision[]>('/api/v1/work/' + encodeURIComponent(id) + '/history'),
  seen: (id: string, seq: number) =>
    req('/api/v1/tasks/' + encodeURIComponent(id) + '/seen', {
      method: 'POST',
      body: JSON.stringify({ seq }),
    }),
  profile: (kind: string, name: string) =>
    req<{ body: string }>('/api/v1/resources/profiles?' + new URLSearchParams({ kind, name })),
  preview: (f: File) =>
    req<{ body: string }>(
      '/api/v1/resources/preview?zip=' + (f.name.toLowerCase().endsWith('.zip') ? '1' : '0'),
      { method: 'POST', body: f, headers: { 'Content-Type': 'application/octet-stream' } },
    ),
  importProfile: (data: object) =>
    req<{ name: string }>('/api/v1/resources/profiles', { method: 'POST', body: JSON.stringify(data) }),
  archivedProfiles: (kind: string) =>
    req<{ names: string[] }>('/api/v1/resources/profiles/archived?kind=' + encodeURIComponent(kind)),
  // 名称里的冒号（import:xxx）是合法路径段，不做百分号编码：chi 会按 RawPath 路由，编码后参数会带 %3A
  archiveProfile: (kind: string, name: string) =>
    req<{ status: string }>(`/api/v1/resources/profiles/${kind}/${name}/archive`, { method: 'POST' }),
  restoreProfile: (kind: string, name: string) =>
    req<{ status: string }>(`/api/v1/resources/profiles/${kind}/${name}/restore`, { method: 'POST' }),
  resources: () => req<Catalog>('/api/v1/resources'),
  grant: (key: string, ids: string[]) =>
    req<Catalog['grants']>('/api/v1/resources', { method: 'PUT', body: JSON.stringify({ key, ids }) }),
  member: (body: object) => req('/api/v1/users', { method: 'POST', body: JSON.stringify(body) }),
  execution: (id: string) =>
    req<TaskExecution>(`/api/v1/tasks/${encodeURIComponent(id)}/execution`),
  setExecution: (id: string, body: { employeeId?: string; agent?: string }) =>
    req<Task>(`/api/v1/tasks/${encodeURIComponent(id)}/execution`, {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  runContext: (id: string, run: string) =>
    req<RunContext>('/api/v1/tasks/' + encodeURIComponent(id) + '/messages?run=' + encodeURIComponent(run)),
  thread: (id: string, before = 0) =>
    req<ThreadResult>(`/api/v1/tasks/${encodeURIComponent(id)}/messages?before=${before}`),
  previousArtifact: (id: string, before: number) =>
    req<ArtifactRecord>(`/api/v1/tasks/${encodeURIComponent(id)}/messages?artifactBefore=${before}`),
  reply: (t: Task, text: string, selection?: Plan) =>
    req<Task>(`/api/v1/tasks/${encodeURIComponent(t.id)}/messages`, {
      method: 'POST',
      body: JSON.stringify({ text, selection, checkpoint: t.checkpointId, retry: t.status === 'failed' }),
    }),
  // Auth
  authProviders: () =>
    req<AuthProviders>('/api/v1/auth/providers'),
  changePassword: (currentPassword: string, newPassword: string) =>
    req<{ status: string }>('/api/v1/auth/change-password', {
      method: 'POST',
      body: JSON.stringify({ currentPassword, newPassword }),
    }),
  login: (username: string, password: string) =>
    req<LoginResult>('/api/v1/auth/login', {
      method: 'POST',
      body: JSON.stringify({ username, password }),
    }),
  logout: () => req<{ status: string }>('/api/v1/auth/logout', { method: 'POST' }),
  me: () => req<Principal>('/api/v1/auth/me'),
  listUsers: () => req<FactoryMember[]>('/api/v1/users'),

  // Factories & Blueprints
  listFactories: () => req<Factory[]>('/api/v1/factories'),
  cloneFactory: (payload: { sourceId: string; code: string; name: string; region: string; color?: string }) =>
    req<Factory>('/api/v1/factories/clone', { method: 'POST', body: JSON.stringify(payload) }),
  exportFactory: (id: string) => req<any>(`/api/v1/factories/${encodeURIComponent(id)}/export`),
  importFactory: (payload: { code: string; name: string; region: string; blueprint: any }) =>
    req<Factory>('/api/v1/factories/import', { method: 'POST', body: JSON.stringify(payload) }),

  // Employees
  archived: () => req<Record<string, string>>('/api/v1/employees/archived'),
  staff: (id: string, body: object) =>
    req('/api/v1/employees/' + encodeURIComponent(id) + '/manage', {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  listEmployees: () => req<Employee[]>('/api/v1/employees'),
  getEmployee: (id: string) => req<Employee>(`/api/v1/employees/${encodeURIComponent(id)}`),
  memory: (id: string) =>
    req<{ body: string; bytes: number }>('/api/v1/employees/' + encodeURIComponent(id) + '/memory'),
  saveMemory: (id: string, body: string) =>
    req<{ bytes: number }>('/api/v1/employees/' + encodeURIComponent(id) + '/memory', {
      method: 'PUT',
      body: JSON.stringify({ body }),
    }),
  createEmployee: (payload: {
    name: string;
    category: string;
    role?: string;
    duty: string;
    supervisor?: string;
    coCreator?: string;
  }) => req<Employee>('/api/v1/employees', { method: 'POST', body: JSON.stringify(payload) }),
  claimEmployee: (id: string, supervisor: string, coCreator?: string) =>
    req<Employee>(`/api/v1/employees/${encodeURIComponent(id)}/claim`, {
      method: 'POST',
      body: JSON.stringify({ supervisor, coCreator }),
    }),
  saveSpec: (id: string, yamlSpec: string, note: string) =>
    req<Employee>(`/api/v1/employees/${encodeURIComponent(id)}/spec`, {
      method: 'PUT',
      body: JSON.stringify({ yamlSpec, note }),
    }),

  // Tasks & Artifacts
  listTasks: () => req<Task[]>('/api/v1/tasks'),
  getTask: (id: string) => req<Task>(`/api/v1/tasks/${encodeURIComponent(id)}`),
  createTask: (employeeId: string, title: string, prompt: string, selection?: Plan, projectId?: string) =>
    req<Task>('/api/v1/tasks', {
      method: 'POST',
      body: JSON.stringify({ employeeId, title, prompt, selection, projectId }),
    }),
  planProject: (id: string, text: string) =>
    req<{ proposals: Proposal[] }>('/api/v1/work/' + encodeURIComponent(id) + '/plan', {
      method: 'POST',
      body: JSON.stringify({ text }),
    }),
  handoffTask: (id: string, note = '人工接管处理') =>
    req<Task>(`/api/v1/tasks/${encodeURIComponent(id)}/handoff`, {
      method: 'POST',
      body: JSON.stringify({ note }),
    }),
  cancelTask: (id: string) => req<Task>(`/api/v1/tasks/${encodeURIComponent(id)}/cancel`, { method: 'POST' }),
  updateArtifact: (id: string, title: string, payload: Record<string, any>) =>
    req<ArtifactRecord>(`/api/v1/artifacts/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: JSON.stringify({ title, payload }),
    }),

  // Approvals
  listApprovals: () => req<ApprovalRecord[]>('/api/v1/approvals'),
  decideApproval: (
    id: string,
    payload: { approve: boolean; decision?: string; editedArgs?: string; note?: string },
  ) =>
    req<any>(`/api/v1/approvals/${encodeURIComponent(id)}/decision`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  reviewers: (id: string) =>
    req<Record<string, string>>('/api/v1/approvals/' + encodeURIComponent(id) + '/reviewers'),
  delegateApproval: (id: string, toUser: string, note: string) =>
    req<any>(`/api/v1/approvals/${encodeURIComponent(id)}/delegate`, {
      method: 'POST',
      body: JSON.stringify({ toUser, note }),
    }),

  // Roles & menu permissions
  roles: () => req<{ roles: Role[] }>('/api/v1/roles'),
  saveRole: (r: Role) => req<{ id: string }>('/api/v1/roles', { method: 'POST', body: JSON.stringify(r) }),
  archiveRole: (id: string) =>
    req<{ id: string }>(`/api/v1/roles/${encodeURIComponent(id)}/archive`, { method: 'POST' }),
  restoreRole: (id: string) =>
    req<{ id: string }>(`/api/v1/roles/${encodeURIComponent(id)}/restore`, { method: 'POST' }),
  userRoles: (id: string) => req<{ roles: Role[] }>('/api/v1/users/' + encodeURIComponent(id) + '/roles'),
  setUserRoles: (id: string, roleIds: string[]) =>
    req<{ userId: string }>('/api/v1/users/' + encodeURIComponent(id) + '/roles', {
      method: 'PUT',
      body: JSON.stringify({ roleIds }),
    }),
  rbacMenus: () => req<RbacMenus>('/api/v1/rbac/menus'),

  // Agent inventory & server-side agents
  agents: () => req<{ hosts: AgentMatrixRow[] }>('/api/v1/agents'),
  runnerAgents: (id: string) =>
    req<{ instances: RunnerAgentInstance[] }>('/api/v1/runners/' + encodeURIComponent(id) + '/agents'),
  agentCatalog: () => req<{ catalog: AgentCatalogEntry[] }>('/api/v1/agents/catalog'),
  saveAgentCatalog: (e: AgentCatalogEntry) =>
    req<{ agentKey: string }>('/api/v1/agents/catalog', { method: 'POST', body: JSON.stringify(e) }),
  serverAgents: () => req<{ agents: ServerAgent[]; keyConfigured: boolean }>('/api/v1/server-agents'),
  saveServerAgent: (a: ServerAgent) =>
    req<{ id: string }>('/api/v1/server-agents', { method: 'POST', body: JSON.stringify(a) }),
  archiveServerAgent: (id: string) =>
    req<{ id: string }>(`/api/v1/server-agents/${encodeURIComponent(id)}/archive`, { method: 'POST' }),
  restoreServerAgent: (id: string) =>
    req<{ id: string }>(`/api/v1/server-agents/${encodeURIComponent(id)}/restore`, { method: 'POST' }),
  probeServerAgent: (id: string) =>
    req<{ ok: boolean; path?: string; version?: string; error?: string }>(
      `/api/v1/server-agents/${encodeURIComponent(id)}/probe`,
      { method: 'POST' },
    ),

  // Resource identity
  resolveIdentity: (loc: string) =>
    req<IdentityResolution>('/api/v1/identity/resolve?loc=' + encodeURIComponent(loc)),
  identityRules: () => req<{ rules: IdentityRule[] }>('/api/v1/identity/rules'),
  identityDuplicates: () => req<{ groups: DuplicateGroup[] }>('/api/v1/identity/duplicates'),

  // Cross-task execution records & node search
  listRuns: (params: Record<string, string> = {}) =>
    req<{ runs: RunRecord[] }>('/api/v1/runs?' + new URLSearchParams(params).toString()),
  getRun: (id: string) =>
    req<{ run: RunRecord; steps: TraceEvent[]; snapshot: { selection: string; goal: string; output: string } }>(
      '/api/v1/runs/' + encodeURIComponent(id),
    ),
  searchNodes: (params: { q: string; kind?: string; taskId?: string; limit?: number }) => {
    const sp = new URLSearchParams({ q: params.q });
    if (params.kind) sp.set('kind', params.kind);
    if (params.taskId) sp.set('taskId', params.taskId);
    if (params.limit) sp.set('limit', String(params.limit));
    return req<{ nodes: NodeHit[] }>('/api/v1/runs/nodes?' + sp.toString());
  },

  // Hosts / Runners
  listRunners: () => req<RunnerNode[]>('/api/v1/runners'),
  createEnrollToken: (payload: { networkZone: string; defaultVisibility: string; ttlSeconds: number }) =>
    req<EnrollToken>('/api/v1/runners/enroll-token', { method: 'POST', body: JSON.stringify(payload) }),
  updateRunnerPolicy: (
    id: string,
    payload: { name?: string; visibility?: string; networkZone?: string; maxConcurrentTasks?: number },
  ) =>
    req<RunnerNode>(`/api/v1/runners/${encodeURIComponent(id)}/policy`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }),
  probeRunner: (id: string) =>
    req<ProbeResult>(`/api/v1/runners/${encodeURIComponent(id)}/probe`, { method: 'POST' }),
  callRunnerMCP: (runnerId: string, mcpName: string, tool: string, args: Record<string, any>) =>
    req<RunnerMCPCallResult>(`/api/v1/runners/${encodeURIComponent(runnerId)}/mcp/${encodeURIComponent(mcpName)}/call`, {
      method: 'POST',
      body: JSON.stringify({ tool, args }),
    }),
  revokeRunner: (id: string) =>
    req<{ status: string }>(`/api/v1/runners/${encodeURIComponent(id)}/revoke`, { method: 'POST' }),

  // IM Channels
  senders: (id: string, archived = false) =>
    req<SenderMapping[]>('/api/v1/channels/' + encodeURIComponent(id) + '/senders' + (archived ? '?archived=1' : '')),
  archiveSender: (id: string, mapping: string) =>
    req('/api/v1/channels/' + encodeURIComponent(id) + '/senders/' + encodeURIComponent(mapping) + '/archive', {
      method: 'POST',
    }),
  restoreSender: (id: string, mapping: string) =>
    req('/api/v1/channels/' + encodeURIComponent(id) + '/senders/' + encodeURIComponent(mapping) + '/restore', {
      method: 'POST',
    }),
  mapSender: (id: string, data: object) =>
    req('/api/v1/channels/' + encodeURIComponent(id) + '/senders', {
      method: 'POST',
      body: JSON.stringify(data),
    }),
  listChannels: (archived = false) =>
    req<ChannelsResult>('/api/v1/channels' + (archived ? '?archived=1' : '')),
  updateChannel: (id: string, mode: string, tenant = '', secret = '') =>
    req('/api/v1/channels/' + encodeURIComponent(id), {
      method: 'PUT',
      body: JSON.stringify({ mode, tenant, secret }),
    }),
  createChannel: (payload: {
    channel: string;
    name: string;
    appOrBotId?: string;
    secret?: string;
    routeMode: string;
    defaultEmployeeId: string;
  }) => req<IMBinding>('/api/v1/channels', { method: 'POST', body: JSON.stringify(payload) }),
  archiveChannel: (id: string) =>
    req<{ status: string }>(`/api/v1/channels/${encodeURIComponent(id)}/archive`, { method: 'POST' }),
  restoreChannel: (id: string) =>
    req<{ status: string }>(`/api/v1/channels/${encodeURIComponent(id)}/restore`, { method: 'POST' }),
  // Connectors & Redaction
  listConnectors: () => req<MCPConnector[]>('/api/v1/connectors'),
  createConnector: (payload: {
    name: string;
    endpoint: string;
    proto?: string;
    auth?: string;
    mode?: string;
  }) => req<MCPConnector>('/api/v1/connectors', { method: 'POST', body: JSON.stringify(payload) }),
  probeConnector: (id: string) =>
    req<MCPConnector>(`/api/v1/connectors/${encodeURIComponent(id)}/probe`, { method: 'POST' }),
  toggleConnector: (id: string) =>
    req<MCPConnector>(`/api/v1/connectors/${encodeURIComponent(id)}/toggle`, { method: 'PATCH' }),
  listRedactionRules: () => req<RedactionRule[]>('/api/v1/guard/rules'),
  toggleRedactionRule: (id: string) =>
    req<RedactionRule>(`/api/v1/guard/rules/${encodeURIComponent(id)}/toggle`, { method: 'PATCH' }),
  testRedact: (text: string) =>
    req<RedactTestResult>('/api/v1/guard/redact-test', { method: 'POST', body: JSON.stringify({ text }) }),

  // Settings & Audit
  getSettings: () => req<AppSettings>('/api/v1/settings'),
  saveSettings: (payload: Record<string, any>) =>
    req<AppSettings>('/api/v1/settings', { method: 'PUT', body: JSON.stringify(payload) }),
  getBranding: () => req<BrandingConfig>('/api/v1/branding'),
  saveBranding: (payload: BrandingConfig) =>
    req<BrandingConfig>('/api/v1/branding', { method: 'PUT', body: JSON.stringify(payload) }),
  listAudit: () => req<AuditLog[]>('/api/v1/audit'),
  queryAudit: (params: AuditQueryParams = {}) => {
    const sp = new URLSearchParams({ paged: '1' });
    Object.entries(params).forEach(([k, v]) => {
      if (v !== undefined && v !== null && String(v).trim() !== '') sp.set(k, String(v).trim());
    });
    return req<AuditQueryResult>(`/api/v1/audit?${sp.toString()}`);
  },
};

function subscribe(path: string, onEvent: (type: string, data: any) => void) {
  const controller = new AbortController();
  let timer = 0;
  async function connect() {
    try {
      const res = await fetch(path, {
        headers: { Authorization: 'Bearer ' + getToken() },
        signal: controller.signal,
      });
      if (res.status === 401) {
        onUnauthorized?.();
        return;
      }
      if (!res.ok || !res.body) return;
      const reader = res.body.pipeThrough(new TextDecoderStream()).getReader();
      let pending = '';
      for (;;) {
        const { done, value } = await reader.read();
        if (done) break;
        pending += value;
        const frames = pending.split('\n\n');
        pending = frames.pop() || '';
        for (const frame of frames) {
          const line = frame.split('\n').find((l) => l.startsWith('data:'));
          if (!line) continue;
          const event = JSON.parse(line.slice(5));
          if (event.type) onEvent(event.type, event.data);
        }
      }
    } catch {
      if (controller.signal.aborted) return;
    }
    if (!controller.signal.aborted)
      timer = window.setTimeout(() => {
        onEvent('reconnect', {});
        void connect();
      }, 2500);
  }
  void connect();
  return () => {
    window.clearTimeout(timer);
    controller.abort();
  };
}
export function openTaskSSE(taskId: string, onEvent: (type: string, data: any) => void) {
  return subscribe(`/api/v1/tasks/${encodeURIComponent(taskId)}/events`, onEvent);
}
export function openWorkspaceSSE(onEvent: (type: string, data: any) => void) {
  return subscribe('/api/v1/events', onEvent);
}
