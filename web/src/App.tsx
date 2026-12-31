import { Preferences, BrowserAlert } from './views/Preferences';
import { Chats } from './views/Chats';
import { Staff } from './views/Staff';
import { Notices } from './views/Notices';
import { Operations } from './views/Operations';
import { WorkView } from './views/WorkView';
import { Sessions, Thread, Resources, Inbox, Members, Channels } from './views/Collaboration';
import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react';
import {
  Activity, BarChart3, Blocks, BookOpen, Bot, Fingerprint, Workflow, Boxes, CalendarClock, Compass, Cpu, FolderKanban, Inbox as InboxIcon, KeyRound, ListChecks,
  MessageSquare, Monitor, Palette, Plug, RefreshCw, ScrollText, Search, Shield, ShieldCheck,
  Sparkles, UserCog, Users,
} from 'lucide-react';
import { api, getToken, setToken, setUnauthorizedHandler, setFactoryId, openWorkspaceSSE } from './lib/api';
import { ConnectHostModal, CreateEmployeeModal, NewTaskModal } from './components/Modals';
import { HostsView } from './views/HostsView';
import { BadgeHallView } from './views/BadgeHallView';
import { TasksView } from './views/TasksView';
import { ToolsView } from './views/ToolsView';
import { AuditView } from './views/AuditView';
import { McpView } from './views/McpView';
import { RunsView } from './views/RunsView';
import { IdentityView } from './views/IdentityView';
import { AgentsView } from './views/AgentsView';
import { MembersRoles } from './views/MembersRoles';
import { SkillsView } from './views/SkillsView';
import type { AppSettings, BrandingConfig, Employee } from './lib/types';
import { DataTable, ErrorBoundary, Seg, Status, useToast, type Column } from './components/ui';

const DEFAULT_BRANDING: BrandingConfig = {
  orgName: '',
  platformName: 'UniWorker',
  subtitle: '企业级通用数字员工与本地 Agent 协同底座',
  badgeTitle: '数字员工工牌',
  workspaceName: '我的工作区',
  logoText: 'U',
};

const pages = {
  search: '全局搜索',
  plans: '自动化',
  analytics: '用量分析',
  chats: '员工私聊',
  inbox: '收件箱',
  work: '项目与议题',
  tasks: '任务对话',
  approvals: '审批中心',
  employees: '数字员工',
  resources: '资源全景',
  mcp: 'MCP 服务',
  agents: 'Agent',
  runs: '执行记录',
  identity: '资源标识',
  skills: '技能',
  hosts: '电脑与本机 MCP',
  connectors: '外部资源',
  setup: '配置向导',
  model: '模型设置',
  channels: '企业消息',
  redact: '脱敏规则',
  branding: '企业定制',
  members: '用户与角色',
  audit: '审计记录',
  account: '个人安全',
};
type Page = keyof typeof pages;

// 页面 → 服务端菜单 key（与 server/internal/rbac 一致）
const PAGE_MENU: Record<Page, string> = {
  inbox: 'inbox',
  tasks: 'tasks',
  chats: 'chats',
  runs: 'runs',
  work: 'projects',
  plans: 'plans',
  approvals: 'approvals',
  search: 'search',
  analytics: 'analytics',
  employees: 'staff',
  hosts: 'hosts',
  agents: 'agents',
  mcp: 'mcp',
  skills: 'skills',
  resources: 'resources',
  connectors: 'connectors',
  model: 'models',
  channels: 'channels',
  redact: 'redaction',
  branding: 'branding',
  members: 'members',
  audit: 'audit',
  identity: 'identity',
  setup: 'setup',
  account: 'account',
};

const NAV_ICON: Record<Page, ReactNode> = {
  inbox: <InboxIcon size={15} />,
  runs: <Activity size={15} />,
  identity: <Fingerprint size={15} />,
  tasks: <ListChecks size={15} />,
  chats: <MessageSquare size={15} />,
  work: <FolderKanban size={15} />,
  plans: <CalendarClock size={15} />,
  approvals: <ShieldCheck size={15} />,
  search: <Search size={15} />,
  analytics: <BarChart3 size={15} />,
  employees: <Users size={15} />,
  hosts: <Monitor size={15} />,
  mcp: <Blocks size={15} />,
  agents: <Workflow size={15} />,
  skills: <BookOpen size={15} />,
  resources: <Boxes size={15} />,
  connectors: <Plug size={15} />,
  model: <Cpu size={15} />,
  channels: <Bot size={15} />,
  redact: <Shield size={15} />,
  branding: <Palette size={15} />,
  members: <UserCog size={15} />,
  audit: <ScrollText size={15} />,
  setup: <Compass size={15} />,
  account: <KeyRound size={15} />,
};
type Dialog = 'staff' | 'new' | 'task' | 'host' | 'profile' | null;
const local = window.isSecureContext;
async function fetchWorkspace() {
  setFactoryId('hz-01');
  const user = await api.me();
  const admin = user.role === 'admin';
  const [fs, settings, branding, employees, tasks, runners, approvals, rules, connectors] = await Promise.all(
    [
      api.listFactories(),
      api.getSettings(),
      api.getBranding().catch(() => DEFAULT_BRANDING),
      api.listEmployees(),
      api.listTasks(),
      api.listRunners(),
      api.listApprovals(),
      admin ? api.listRedactionRules() : [],
      admin ? api.listConnectors() : [],
    ],
  );
  const factory = fs?.find((f) => f.id === 'hz-01');
  if (!factory) throw Error('工作区未初始化，请检查服务端');
  return {
    user,
    factory,
    settings,
    branding: branding ?? DEFAULT_BRANDING,
    employees: employees ?? [],
    tasks: tasks ?? [],
    runners: runners ?? [],
    approvals: approvals ?? [],
    rules: rules ?? [],
    connectors: connectors ?? [],
  };
}
function ModelForm({ settings, done }: { settings: AppSettings; done: () => void }) {
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);
  const [ack, setAck] = useState(false);
  return (
    <form
      className="uw-card uw-form"
      onSubmit={async (e) => {
        e.preventDefault();
        const data = new FormData(e.currentTarget);
        setBusy(true);
        setErr('');
        try {
          await api.saveSettings(Object.fromEntries(data));
          done();
        } catch (e: any) {
          setErr(e.message);
        } finally {
          setBusy(false);
        }
      }}
    >
      <h2>配置模型服务</h2>
      <p>使用兼容 OpenAI 的对话接口。保存后，在任务记录中确认第一次真实调用的结果。</p>
      <label>
        服务地址
        <input
          className="input"
          name="llmBaseUrl"
          type="url"
          placeholder="填写服务商提供的 HTTPS API 根地址"
          defaultValue={settings.llmBaseUrl}
          required
        />
      </label>
      <label>
        模型名称
        <input className="input" name="llmModel" defaultValue={settings.llmModel} required />
      </label>
      <label>
        API Key
        <input
          className="input"
          name="llmApiKey"
          type="password"
          autoComplete="new-password"
          required={!settings.llmKeySet}
          placeholder={settings.llmKeySet ? '已保存（加密存储），不修改请留空' : '请输入密钥'}
        />
      </label>
      <p className="uw-hint">
        密钥保存到服务器数据库前会使用 AES-256-GCM 加密，页面只显示“已保存”，不会再次回显。
      </p>
      {!local && (
        <label className="uw-warning" style={{ display: 'block' }}>
          <input type="checkbox" checked={ack} onChange={(e) => setAck(e.target.checked)} /> 当前是 HTTP
          连接，密钥在传输途中没有加密。我了解风险，仍要提交。
          <br />
          更安全的做法：SSH 转发 127.0.0.1:18880 到服务器 127.0.0.1:80 后访问 http://127.0.0.1:18880，或配置
          HTTPS。
        </label>
      )}
      {err && <p role="alert">{err}</p>}
      <button className="btn btn-violet" disabled={busy || (!local && !ack)}>
        保存并返回向导
      </button>
    </form>
  );
}
function BrandingForm({
  branding,
  onSaved,
}: {
  branding: BrandingConfig;
  onSaved: (next: BrandingConfig) => void;
}) {
  const [form, setForm] = useState<BrandingConfig>(branding);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  useEffect(() => {
    setForm(branding);
  }, [branding]);
  return (
    <form
      className="uw-card uw-form"
      style={{ maxWidth: 680 }}
      onSubmit={async (e) => {
        e.preventDefault();
        setBusy(true);
        setErr('');
        try {
          const saved = await api.saveBranding(form);
          onSaved(saved);
        } catch (ex: any) {
          setErr(ex?.message || '保存失败');
        } finally {
          setBusy(false);
        }
      }}
    >
      <h2>企业与品牌定制</h2>
      <p>自定义平台对外展示的名称、企业抬头、登录标语与工牌样式，打造通用白标数字员工底座。</p>
      <div className="topo-bar" style={{ marginTop: 4 }}>
        <div className="ws-mark">{(form.logoText || 'U').slice(0, 2)}</div>
        <div>
          <strong style={{ color: 'var(--ink)' }}>{form.platformName || 'UniWorker'}</strong>
          <div style={{ fontSize: 11.5, color: 'var(--ink-3)' }}>
            {form.orgName ? `${form.orgName} · ` : ''}
            {form.workspaceName || '我的工作区'} · {form.badgeTitle || '数字员工工牌'}
          </div>
        </div>
      </div>
      <label>
        登录页公告
        <input
          className="input"
          maxLength={180}
          value={form.notice || ''}
          onChange={(e) => setForm({ ...form, notice: e.target.value })}
        />
      </label>
      <label>
        支持联系方式
        <input
          className="input"
          value={form.support || ''}
          onChange={(e) => setForm({ ...form, support: e.target.value })}
        />
      </label>
      <label>
        品牌色
        <input
          type="color"
          value={form.accent || '#0d9488'}
          onChange={(e) => setForm({ ...form, accent: e.target.value })}
        />
      </label>
      <div className="edit-grid">
        <label>
          企业 / 组织名称
          <input
            className="input"
            value={form.orgName}
            placeholder="例如：XX 科技有限公司"
            onChange={(e) => setForm((p) => ({ ...p, orgName: e.target.value }))}
          />
        </label>
        <label>
          平台名称
          <input
            className="input"
            value={form.platformName}
            placeholder="UniWorker"
            onChange={(e) => setForm((p) => ({ ...p, platformName: e.target.value }))}
          />
        </label>
        <label>
          工作区名称
          <input
            className="input"
            value={form.workspaceName}
            placeholder="我的工作区"
            onChange={(e) => setForm((p) => ({ ...p, workspaceName: e.target.value }))}
          />
        </label>
        <label>
          工牌抬头
          <input
            className="input"
            value={form.badgeTitle}
            placeholder="数字员工工牌"
            onChange={(e) => setForm((p) => ({ ...p, badgeTitle: e.target.value }))}
          />
        </label>
      </div>
      <label>
        Logo 缩写（1–2 字）
        <input
          className="input"
          style={{ width: 120 }}
          maxLength={2}
          value={form.logoText}
          placeholder="U"
          onChange={(e) => setForm((p) => ({ ...p, logoText: e.target.value }))}
        />
      </label>
      <label>
        副标题 / 登录标语
        <input
          className="input"
          value={form.subtitle}
          placeholder="企业级通用数字员工与本地 Agent 协同底座"
          onChange={(e) => setForm((p) => ({ ...p, subtitle: e.target.value }))}
        />
      </label>
      {err && <p role="alert">{err}</p>}
      <button className="btn btn-violet" disabled={busy}>
        {busy ? '保存中…' : '保存企业定制'}
      </button>
    </form>
  );
}
export default function App() {
  const [data, setData] = useState<Awaited<ReturnType<typeof fetchWorkspace>>>();
  const [auth, setAuth] = useState(Boolean(getToken()));
  const [page, go] = useState<Page>('inbox');
  const [target, locate] = useState('');
  useEffect(() => {
    const shortcut = (e: KeyboardEvent) => {
      const key = localStorage.getItem('uw-user-' + data?.user.userId + 'key') || 'k';
      if (auth && data && (e.ctrlKey || e.metaKey) && e.key.toLowerCase() === key) {
        e.preventDefault();
        go('search');
      }
    };
    window.addEventListener('keydown', shortcut);
    return () => window.removeEventListener('keydown', shortcut);
  }, [auth, data?.user.userId]);
  useEffect(() => {
    if (page !== 'work') locate('');
  }, [page]);
  const [notices, updateNotices] = useState<Awaited<ReturnType<typeof api.notices>>>([]);
  const [now, clock] = useState(Date.now());
  useEffect(() => {
    if (!auth) {
      updateNotices([]);
      return;
    }
    const timer = window.setInterval(() => clock(Date.now()), 30000);
    return () => clearInterval(timer);
  }, [auth]);
  useEffect(() => {
    if (!data) return;
    let active = true;
    api
      .notices()
      .then((rows) => {
        if (active) updateNotices(rows);
      })
      .catch((e) => toast(e.message));
    return () => {
      active = false;
    };
  }, [data, page]);
  function changeNotice(action: string, rows: { id: string; version: number }[]) {
    api
      .notices(action, Object.fromEntries(rows.map((v) => [v.id, v.version])))
      .then(updateNotices)
      .catch((e) => toast(e.message));
  }
  const [modal, open] = useState<Dialog>(null);
  const [emp, setEmp] = useState('');
  const [task, setTask] = useState('');
  const [floating, float] = useState(false),
    [quick, pick] = useState('');
  useEffect(() => {
    if (!data) return;
    function link() {
      const m = /^#(task|work)\/([a-zA-Z0-9_-]+)$/.exec(location.hash);
      if (!m) return;
      float(false);
      history.replaceState(null, '', location.pathname + location.search);
      if (m[1] === 'work') {
        locate(m[2]);
        go('work');
      } else if (data?.tasks.some((t) => t.id === m[2])) {
        setTask(m[2]);
        go('tasks');
      } else toast('任务不存在或无访问权限');
    }
    link();
    window.addEventListener('hashchange', link);
    return () => window.removeEventListener('hashchange', link);
  }, [data]);
  const [auditTarget, setAuditTarget] = useState('');
  const [brand, setBrand] = useState<BrandingConfig>(DEFAULT_BRANDING);
  const [ackPw, setAckPw] = useState(false);
  const [mode, setMode] = useState<'workbench' | 'board'>('workbench');
  const [staffView, setStaffView] = useState<'stage' | 'gallery' | 'directory'>('stage');
  const [memBody, setMemBody] = useState('');
  const [memBytes, setMemBytes] = useState(0);
  const [memBusy, setMemBusy] = useState(false);
  useEffect(() => {
    if (modal !== 'profile' || !emp) return;
    let active = true;
    api
      .memory(emp)
      .then((v) => {
        if (active) {
          setMemBody(v.body);
          setMemBytes(v.bytes);
        }
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, [modal, emp]);
  const [err, error] = useState('');
  const [busy, setBusy] = useState(false);
  const generation = useRef(0);
  const { push } = useToast();
  const toast = useCallback((text: string) => push(text), [push]);
  function logout() {
    generation.current++;
    if (getToken()) {
      void api.logout().catch(() => {});
    }
    setToken('');
    setAuth(false);
    setData(undefined);
    open(null);
    go('inbox');
    error('');
    setEmp('');
    setTask('');
    float(false);
    pick('');
  }
  async function reload() {
    const seq = ++generation.current;
    try {
      const next = await fetchWorkspace();
      if (seq === generation.current) {
        setData(next);
        if (next.branding) setBrand(next.branding);
        error('');
      }
    } catch (e: any) {
      if (seq === generation.current) error(e.message || '加载失败');
    }
  }
  useEffect(() => {
    void api
      .getBranding()
      .then((b) => setBrand(b))
      .catch(() => {});
  }, []);
  useEffect(() => {
    if (brand.accent && /^#[0-9a-f]{6}$/i.test(brand.accent))
      document.documentElement.style.setProperty('--brand-accent', brand.accent);
    else document.documentElement.style.removeProperty('--brand-accent');
    document.title = brand.orgName ? `${brand.platformName} · ${brand.orgName}` : brand.platformName;
  }, [brand.platformName, brand.orgName, brand.accent]);
  useEffect(() => {
    if (!auth) return;
    let debounce = 0;
    const closeSSE = openWorkspaceSSE(() => {
      window.clearTimeout(debounce);
      debounce = window.setTimeout(() => {
        void reload();
      }, 400);
    });
    return () => {
      window.clearTimeout(debounce);
      closeSSE();
    };
  }, [auth]);
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        go('search');
      } else if (e.altKey && e.key.toLowerCase() === 'j') {
        e.preventDefault();
        float((v) => !v);
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);
  useEffect(() => {
    setUnauthorizedHandler(logout);
    if (getToken()) void reload();
    return () => {
      setUnauthorizedHandler(null);
      generation.current++;
    };
  }, []);
  if (!auth)
    return (
      <div className="uw-login">
        <form
          className="uw-card uw-form"
          onSubmit={async (e) => {
            e.preventDefault();
            const f = new FormData(e.currentTarget);
            setBusy(true);
            error('');
            try {
              const r = await api.login(String(f.get('user')).trim(), String(f.get('password')));
              setToken(r.token);
              setAuth(true);
              await reload();
            } catch (e: any) {
              error(e.message);
            } finally {
              setBusy(false);
            }
          }}
        >
          <strong className="uw-brand">{brand.platformName}</strong>
          <h2>{brand.orgName ? `登录 ${brand.orgName}` : '登录工作区'}</h2>
          <p className="uw-hint" style={{ marginTop: -8 }}>
            {brand.subtitle}
          </p>
          {brand.notice && <p>{brand.notice}</p>}
          {brand.support && <small>联系支持　{brand.support}</small>}
          <label>
            用户名
            <input className="input" name="user" autoComplete="username" required />
          </label>
          <label>
            密码
            <input
              className="input"
              name="password"
              type="password"
              autoComplete="current-password"
              required
            />
          </label>
          {!local && (
            <p className="uw-warning">
              当前连接未启用 HTTPS。请将本机端口 18880 通过 SSH 转发到服务器 127.0.0.1:80，然后访问
              http://127.0.0.1:18880。
            </p>
          )}
          {err && <p role="alert">{err}</p>}
          <button className="btn btn-violet" disabled={busy}>
            {busy ? '登录中…' : '登录'}
          </button>
        </form>
      </div>
    );
  if (!data)
    return (
      <div className="uw-login">
        <div className="uw-card">
          {err || '正在加载工作区…'}
          {err && (
            <>
              <button className="btn" onClick={reload}>
                重试
              </button>
              <button className="btn" onClick={logout}>
                退出
              </button>
            </>
          )}
        </div>
      </div>
    );
  const { factory, employees, runners, settings, tasks, approvals, user } = data;
  const own = tasks.filter((t) => t.requesterId === user.userId),
    quickTask = own.find((t) => t.id === quick) || own[0];
  const ready = settings.runtimeMode === 'openai_live';
  const online = runners.filter((r) => r.status === 'online');
  const services = online
    .flatMap((r) => r.mcpServers || [])
    .filter((m) => m.enabled && m.healthStatus === 'online');
  const employee = employees.find((e) => e.id === emp);
  const done = tasks.some((t) => t.status === 'done');
  const pending = tasks.filter(
    (t) =>
      t.requesterId === user.userId &&
      (['waiting_input', 'failed', 'blocked', 'waiting_approval'].includes(t.status) ||
        (t.unread && t.status === 'done')),
  );
  const reviews = approvals.filter(
    (a) => a.canDecide && a.status === 'pending' && a.originalRequesterId !== user.userId,
  );
  const admin = user.role === 'admin';
  const count = {
    inbox:
      pending.length +
      reviews.length +
      notices.filter((v) => !v.archived && !v.read && v.until <= now / 1000).length,
    employees: employees.length,
    hosts: runners.length,
    tasks: tasks.length,
    approvals: approvals.filter((a) => a.status === 'pending').length,
  };
  function newTask(id = '') {
    if (!ready && !admin) {
      toast('请联系管理员配置模型');
      return;
    }
    if (!ready) {
      go('model');
      toast('请先配置模型服务');
      return;
    }
    if (!employees.length) {
      if (!admin) {
        toast('暂无授权员工，请联系管理员');
        return;
      }
      open('new');
      return;
    }
    setEmp(id);
    open('task');
  }
  const steps = [
    {
      title: '配置模型',
      detail: ready
        ? '已保存 ' + settings.llmModel + ' 的配置。是否可用以实际任务为准。'
        : '填写模型地址、名称和 API Key，让数字员工能够回答问题。',
      ok: ready,
      action: '去配置',
      run: () => go('model'),
    },
    {
      title: '创建数字员工',
      detail: employees.length
        ? '已创建 ' + employees.length + ' 位数字员工。'
        : '给第一位员工起个名字，写下它的职责。',
      ok: !!employees.length,
      action: '创建员工',
      run: () => (employees.length ? go('employees') : open('new')),
    },
    {
      title: '执行第一条任务',
      detail: done
        ? '已有任务执行成功，可查看模型返回的原文。'
        : '输入你自己的任务。失败时可以查看错误记录。',
      ok: done,
      action: '委派任务',
      run: () => (done ? go('tasks') : newTask()),
    },
  ];
  const progress = steps.filter((s) => s.ok).length;
  const menuLevel = (x: Page) => user.menus?.[PAGE_MENU[x]];
  const canEditPage = (x: Page) => !user.menus || menuLevel(x) === 'edit';

  function nav(x: Page) {
    if (
      !admin &&
      ['setup', 'model', 'members', 'channels', 'audit', 'branding', 'redact', 'connectors'].includes(x)
    )
      return null;
    if (menuLevel(x) === 'none') return null;
    return (
      <button key={x} className={'nav-item ' + (page === x ? 'active' : '')} onClick={() => go(x)}>
        {NAV_ICON[x]}
        <span className="nav-label">{pages[x]}</span>
        {x in count && <span className="nav-cnt">{count[x as keyof typeof count]}</span>}
      </button>
    );
  }
  const groups: { title: string; items: Page[] }[] = [
    { title: '协作', items: ['inbox', 'tasks', 'chats', 'runs', 'work', 'plans', 'approvals', 'search', 'analytics'] },
    { title: '团队与资源', items: ['employees', 'hosts', 'agents', 'mcp', 'skills', 'resources', 'connectors'] },
    {
      title: '系统与治理',
      items: ['model', 'channels', 'redact', 'branding', 'members', 'audit', 'identity', 'setup', 'account'],
    },
  ];
  const buttons = (
    <>
      {groups.map((g) => (
        <div key={g.title}>
          <div className="uw-group">{g.title}</div>
          {g.items.map(nav)}
        </div>
      ))}
    </>
  );
  const pageAction = !canEditPage(page)
    ? null
    : page === 'hosts' && admin ? (
      <button className="btn btn-violet" onClick={() => open('host')}>
        + 接入宿主机
      </button>
    ) : page === 'employees' && admin ? (
      <>
        <button
          className="btn"
          onClick={() => {
            setEmp('');
            open('staff');
          }}
        >
          管理员工
        </button>
        <button className="btn btn-violet" onClick={() => open('new')}>
          + 创建员工
        </button>
      </>
    ) : page === 'tasks' || page === 'inbox' ? (
      <button className="btn btn-violet" onClick={() => newTask()}>
        + 委派任务
      </button>
    ) : null;
  const close = () => open(null);
  const profile = (id: string) => {
    setEmp(id);
    open('profile');
  };
  const memSize = new TextEncoder().encode(memBody).length;
  const memOver = memSize > 8000;

  async function saveMemory() {
    if (!emp) return;
    setMemBusy(true);
    try {
      const r = await api.saveMemory(emp, memBody);
      setMemBytes(r.bytes);
      toast(`已保存记忆（${r.bytes} 字节）`);
    } catch (e: any) {
      toast(e.message);
    } finally {
      setMemBusy(false);
    }
  }

  const staffColumns: Column<Employee>[] = [
    { key: 'badge', header: '工牌号', render: (e) => <code className="mono">{e.badge}</code> },
    { key: 'name', header: '姓名', render: (e) => e.name },
    { key: 'role', header: '岗位', render: (e) => e.role },
    { key: 'category', header: '分类', render: (e) => e.category },
    {
      key: 'status',
      header: '状态',
      render: (e) => (
        <Status tone={e.status === '已上岗' ? 'ok' : e.status === '待认领' ? 'wait' : 'muted'}>{e.status}</Status>
      ),
    },
    { key: 'supervisor', header: '负责人', render: (e) => e.supervisor || '待认领' },
    { key: 'model', header: '模型', render: (e) => e.model || '默认' },
    {
      key: 'tasks',
      header: '完成任务',
      align: 'right',
      sort: (a, b) => (a.tasksCompleted || 0) - (b.tasksCompleted || 0),
      render: (e) => e.tasksCompleted || 0,
    },
    {
      key: 'act',
      header: '',
      align: 'right',
      render: (e) => (
        <span style={{ display: 'inline-flex', gap: 6 }}>
          <button className="btn btn-sm" onClick={() => profile(e.id)}>
            档案
          </button>
          <button className="btn btn-sm" onClick={() => newTask(e.id)}>
            委派
          </button>
        </span>
      ),
    },
  ];

  return (
    <ErrorBoundary resetKey={page} onReset={reload}>
    <div className="app">
      <BrowserAlert
        key={user.userId}
        uid={user.userId}
        onOpen={() => go('inbox')}
        events={[
          ...pending.map((t) => t.id + t.status + t.checkpointId),
          ...reviews.map((a) => a.id),
          ...notices
            .filter((n) => !n.read && !n.archived && n.until <= now / 1000)
            .map((n) => n.id + n.version),
        ]}
      />
      <aside className="sidebar">
        <div className="sb-top">
          <div className="ws-id">
            <div className="ws-mark">{(brand.logoText || 'U').slice(0, 2)}</div>
            <div>
              <div className="ws-name">{brand.platformName}</div>
              <div className="ws-sub">{brand.orgName || factory.name}</div>
            </div>
          </div>
          <button className="sb-search" onClick={() => go('search')}>
            <Search size={14} />
            <span>全局搜索</span>
            <kbd>Ctrl K</kbd>
          </button>
        </div>
        <nav className="sb-body">{buttons}</nav>
        <div className="sb-foot">
          <span className="truncate" style={{ flex: 1 }}>
            {user.username}
          </span>
          <button className="btn btn-sm" onClick={logout}>
            退出
          </button>
        </div>
      </aside>
      <button
        className="ai-orb"
        onClick={() => float(!floating)}
        aria-label="快速对话"
        title="快速对话（Alt+J）"
      >
        <Sparkles size={18} />
      </button>
      {floating && (
        <aside className="quick-chat uw-card">
          <div className="work-tabs">
            <button
              className="btn"
              onClick={() => {
                float(false);
                newTask();
              }}
            >
              新对话
            </button>
            <button className="btn" onClick={() => float(false)}>
              收起对话
            </button>
          </div>
          {quickTask && (
            <>
              <select
                aria-label="对话"
                className="input"
                value={quickTask.id}
                onChange={(e) => pick(e.target.value)}
              >
                {own.map((t) => (
                  <option key={t.id} value={t.id}>
                    {t.title}
                  </option>
                ))}
              </select>
              <Thread
                key={quickTask.id}
                t={quickTask}
                emp={employees.find((e) => e.id === quickTask.employeeId)}
                owner
                hosts={runners}
                reload={reload}
                toast={toast}
              />
            </>
          )}
        </aside>
      )}
      <main className="main">
        <header className="topbar">
          <div className="crumbs">
            <strong>{pages[page]}</strong>
            <span className="crumb-meta">/　{factory.name}</span>
          </div>
          <div className="tb-actions">
            {pageAction}
            <button className="btn" onClick={reload}>
              <RefreshCw size={13} />
              刷新
            </button>
          </div>
        </header>
        {err && (
          <div role="alert" className="strip">
            更新失败，当前内容可能已过期。{err}
          </div>
        )}
        {page === 'chats' ? (
          <div className="scroll">
            <Chats employees={employees} toast={toast} />
          </div>
        ) : page === 'plans' || page === 'analytics' || page === 'search' ? (
          <div className="scroll">
            <Operations
              key={page}
              page={page}
              user={user.userId}
              tasks={tasks}
              employees={employees}
              hosts={runners}
              toast={toast}
              work={(id) => {
                locate(id);
                go('work');
              }}
              open={(id) => {
                setTask(id);
                go('tasks');
                void reload();
              }}
            />
          </div>
        ) : page === 'work' ? (
          <div className="scroll">
            <WorkView
              user={user}
              employees={employees}
              tasks={tasks}
              hosts={runners}
              toast={toast}
              initial={target}
              notices={notices}
              changeNotice={changeNotice}
              open={(id) => {
                setTask(id);
                go('tasks');
                void reload();
              }}
            />
          </div>
        ) : page === 'hosts' ? (
          <HostsView
            factory={factory}
            runners={runners}
            employees={employees}
            onReload={reload}
            onOpenConnect={() => open('host')}
            onOpenEmployee={profile}
            onOpenAudit={(rid) => {
              setAuditTarget(rid);
              go('audit');
            }}
            onToast={toast}
          />
        ) : page === 'tasks' && tasks.length ? (
          <TasksView
            hosts={runners}
            userId={user.userId}
            factory={factory}
            tasks={tasks}
            employees={employees}
            mode={mode}
            selectedTaskId={task}
            onSelectTask={setTask}
            onModeChange={setMode}
            onOpenApprovals={() => go('approvals')}
            onNewTask={() => newTask()}
            onReload={reload}
            onToast={toast}
          />
        ) : page === 'employees' && employees.length ? (
          <>
            <div className="staff-toolbar-bar">
              <Seg
                value={staffView}
                onChange={setStaffView}
                options={[
                  { value: 'stage', label: '工牌舞台' },
                  { value: 'gallery', label: '工牌墙' },
                  { value: 'directory', label: '员工目录' },
                ]}
              />
              <span className="staff-count">{employees.length} 名数字员工</span>
            </div>
            {staffView === 'directory' ? (
              <div className="scroll">
                <div className="wrap">
                  <DataTable rows={employees} columns={staffColumns} rowKey={(e) => e.id} />
                </div>
              </div>
            ) : (
              <BadgeHallView
                factory={factory}
                employees={employees}
                channels={[]}
                mode={staffView === 'gallery' ? 'gallery' : 'stage'}
                badgeTitle={brand.badgeTitle}
                onOpenEmployee={profile}
                onClaim={profile}
                onDelegateTask={newTask}
              />
            )}
          </>
        ) : page === 'connectors' || page === 'redact' ? (
          <ToolsView
            connectors={data.connectors}
            rules={data.rules}
            tab={page}
            onReload={reload}
            onToast={toast}
          />
        ) : page === 'agents' ? (
          <AgentsView admin={admin} toast={toast} onOpenHost={() => go('hosts')} />
        ) : page === 'identity' ? (
          <IdentityView toast={toast} />
        ) : page === 'runs' ? (
          <RunsView
            toast={toast}
            onOpenTask={(id) => {
              setTask(id);
              setMode('workbench');
              go('tasks');
            }}
          />
        ) : page === 'mcp' ? (
          <McpView runners={runners} reload={reload} toast={toast} />
        ) : page === 'skills' ? (
          <SkillsView admin={admin} toast={toast} />
        ) : page === 'audit' ? (
          <AuditView
            initialResourceId={auditTarget}
            onConsumeInitial={() => setAuditTarget('')}
            onToast={toast}
          />
        ) : (
          <div className="scroll">
            <div className="uw-wrap">
              {page === 'inbox' && (
                <>
                  <Notices
                    rows={notices}
                    open={(id) => {
                      locate(id);
                      go('work');
                    }}
                    change={changeNotice}
                  />
                  {reviews.length > 0 && (
                    <section className="uw-card">
                      <h3>待我审批 · {reviews.length}</h3>
                      {reviews.map((a) => (
                        <div className="uw-row" key={a.id}>
                          <span>{a.tool}</span>
                          <span>
                            {a.originalRequester} · {a.summary}
                          </span>
                          <button className="btn" onClick={() => go('approvals')}>
                            前往审批
                          </button>
                        </div>
                      ))}
                    </section>
                  )}
                  <Inbox
                    tasks={pending}
                    employees={employees}
                    runners={runners}
                    open={(id) => {
                      setTask(id);
                      setMode('workbench');
                      go('tasks');
                    }}
                  />
                  {admin && !employees.length && (
                    <button className="btn" onClick={() => go('setup')}>
                      开始配置工作区
                    </button>
                  )}
                </>
              )}
              {page === 'resources' && (
                <Resources employees={employees} hosts={runners} admin={admin} toast={toast} />
              )}
              {page === 'members' && admin && <MembersRoles self={user.userId} admin={admin} toast={toast} />}
              {page === 'channels' && admin && <Channels employees={employees} toast={toast} />}
              {page === 'approvals' && (
                <div className="uw-card">
                  <h2>工具调用审批</h2>
                  <p>
                    任务中的「待审批」表示执行暂停。这里审核每一次受保护的调用，批准后从检查点继续，拒绝后阻止执行。
                  </p>
                </div>
              )}
              {page === 'setup' && (
                <>
                  <div className="uw-heading">
                    <div>
                      <div className="uw-brand">UniWorker　/　开始使用</div>
                      <h1>{progress === 3 ? '工作区已就绪' : '配置你的工作区'}</h1>
                    </div>
                    <span>{progress} / 3 步已完成</span>
                  </div>
                  <div className="uw-card">
                    {steps.map((s, i) => (
                      <div key={i} className="uw-row">
                        <span className={'uw-index ' + (s.ok ? 'complete' : '')}>{s.ok ? '✓' : i + 1}</span>
                        <div>
                          <h3>{s.title}</h3>
                          <p>{s.detail}</p>
                        </div>
                        <button
                          className={'btn ' + (!s.ok ? 'btn-primary' : '')}
                          onClick={s.run}
                          disabled={i === 2 && !s.ok && (!ready || !employees.length)}
                        >
                          {s.ok ? '查看' : s.action}
                        </button>
                      </div>
                    ))}
                  </div>
                  <div className="uw-card uw-row">
                    <div>
                      <h3>
                        使用电脑上的工具　<span className="tag">可选</span>
                      </h3>
                      <p>
                        {online.length} 台电脑在线 · {services.length} 个 MCP 服务在线
                      </p>
                      <p>
                        {online.length
                          ? '已有电脑接入。要添加工具，请在对应电脑运行 uniworker-agent ui。'
                          : '需要调用本地工具时，再接入运行这些工具的电脑。'}
                      </p>
                    </div>
                    <button className="btn" onClick={() => go('hosts')}>
                      管理电脑
                    </button>
                  </div>
                  <p>可在系统设置中登记企业消息应用。当前仅支持账号密码登录。</p>
                </>
              )}
              {page === 'employees' && (
                <div className="uw-card">
                  <h2>还没有数字员工</h2>
                  <p>创建后，这里只展示你配置的工牌。</p>
                  {admin ? (
                    <button className="btn btn-violet" onClick={() => open('new')}>
                      创建第一位员工
                    </button>
                  ) : (
                    <p>请联系管理员授权。</p>
                  )}
                </div>
              )}
              {page === 'tasks' && (
                <div className="uw-card">
                  <h2>暂无任务记录</h2>
                  <p>完成模型和员工配置后，就可以提交任务。</p>
                  {admin && (
                    <button className="btn" onClick={() => go('setup')}>
                      打开配置向导
                    </button>
                  )}
                </div>
              )}
              {page === 'model' && (
                <ModelForm
                  settings={settings}
                  done={() => {
                    void reload();
                    go('setup');
                    toast('已保存配置，尚未测试模型调用');
                  }}
                />
              )}
              {page === 'approvals' &&
                (!approvals.length ? (
                  <div className="uw-card">暂无审批记录。需要人工确认的工具调用会出现在这里。</div>
                ) : (
                  approvals.map((a) => (
                    <section className="uw-card" key={a.id}>
                      <h3>
                        {a.tool} · {a.risk} · {a.status === 'pending' ? '待审批' : a.status}
                      </h3>
                      <p>
                        {a.originalRequester} · {a.summary}
                      </p>
                      <small>
                        {a.taskId} · {a.id}
                      </small>
                      <pre>{a.args}</pre>
                      {a.status === 'pending' && a.originalRequesterId === user.userId && (
                        <p>本人不能审批自己的请求，请由其他获授权审批员处理。</p>
                      )}
                      {a.status === 'pending' && a.canDecide && (
                        <Delegate id={a.id} toast={toast} reload={reload} />
                      )}
                      {a.decisionNote && (
                        <p>
                          {a.decidedBy} · {a.decisionNote}
                        </p>
                      )}
                      {a.status === 'pending' && a.canDecide && (
                        <button
                          className="btn"
                          onClick={async () => {
                            const note = prompt('请填写需要发起人补充的资料');
                            if (!note?.trim()) return;
                            try {
                              await api.decideApproval(a.id, { approve: false, decision: 'returned', note });
                              await reload();
                            } catch (e: any) {
                              toast(e.message);
                            }
                          }}
                        >
                          退回补充
                        </button>
                      )}
                      {tasks.some((t) => t.id === a.taskId) && (
                        <button
                          className="btn"
                          onClick={() => {
                            setTask(a.taskId);
                            go('tasks');
                          }}
                        >
                          任务对话
                        </button>
                      )}
                      {a.canDecide &&
                        a.status === 'pending' &&
                        [true, false].map((v) => (
                          <button
                            className="btn"
                            key={String(v)}
                            onClick={async () => {
                              try {
                                await api.decideApproval(a.id, { approve: v });
                                await reload();
                              } catch (e: any) {
                                toast(e.message);
                                await reload();
                              }
                            }}
                          >
                            {v ? '批准执行' : '拒绝'}
                          </button>
                        ))}
                    </section>
                  ))
                ))}
              {page === 'branding' && (
                <BrandingForm
                  branding={brand}
                  onSaved={(next) => {
                    setBrand(next);
                    toast('已保存企业定制设置');
                    void reload();
                  }}
                />
              )}
              {page === 'account' && <Preferences uid={user.userId} toast={toast} />}
              {page === 'account' && <Sessions toast={toast} />}
              {page === 'account' && (
                <form
                  className="uw-card uw-form"
                  onSubmit={async (e) => {
                    e.preventDefault();
                    const f = new FormData(e.currentTarget);
                    try {
                      await api.changePassword(String(f.get('current')), String(f.get('next')));
                      logout();
                      error('密码已修改，旧登录态已吊销，请重新登录');
                    } catch (e: any) {
                      toast(e.message);
                    }
                  }}
                >
                  <h2>修改密码 · {user.username}</h2>
                  <label>
                    当前密码
                    <input
                      className="input"
                      name="current"
                      type="password"
                      autoComplete="current-password"
                      required
                    />
                  </label>
                  <label>
                    新密码（至少 10 位）
                    <input
                      className="input"
                      name="next"
                      type="password"
                      autoComplete="new-password"
                      minLength={10}
                      required
                    />
                  </label>
                  {!local && (
                    <label className="uw-warning" style={{ display: 'block' }}>
                      <input type="checkbox" checked={ackPw} onChange={(e) => setAckPw(e.target.checked)} />{' '}
                      当前是 HTTP 连接，密码在传输途中未加密。我了解风险，仍要提交。
                    </label>
                  )}
                  <button className="btn btn-violet" disabled={!local && !ackPw}>
                    更新密码
                  </button>
                </form>
              )}
            </div>
          </div>
        )}
      </main>
      {modal === 'host' && <ConnectHostModal factory={factory} onClose={close} onToast={toast} />}
      {modal === 'new' && (
        <CreateEmployeeModal
          onClose={close}
          onToast={toast}
          onCreated={() => {
            close();
            void reload();
            go('setup');
          }}
        />
      )}
      {modal === 'task' && (
        <NewTaskModal
          hosts={runners}
          employees={employees}
          defaultEmpId={emp}
          onClose={close}
          onToast={toast}
          onCreated={(id) => {
            close();
            setTask(id);
            go('tasks');
            void reload();
          }}
        />
      )}
      {modal === 'staff' && admin && (
        <Staff initial={emp} employees={employees} close={close} reload={reload} toast={toast} />
      )}
      {modal === 'profile' && employee && (
        <div className="scrim" onClick={close}>
          <section className="dialog" onClick={(e) => e.stopPropagation()}>
            <div className="dlg-hdr">
              <h3>
                {employee.badge} · {employee.name}
              </h3>
              <button className="btn" onClick={close}>
                关闭
              </button>
            </div>
            <div className="dlg-body">
              <p>{employee.duty}</p>
              {admin && (
                <button className="btn" onClick={() => open('staff')}>
                  编辑指令和预算
                </button>
              )}
              <p>负责人　{employee.supervisor}</p>
              <p>实际完成　{employee.tasksCompleted} 项</p>
              <p>模型　{settings.llmModel || '未配置'}</p>
              <details className="rev-history">
                <summary>修订历史 · {employee.revisions?.length || 0} 个版本</summary>
                {employee.revisions?.length ? (
                  employee.revisions.map((r) => (
                    <div key={r.id} className="rev-item">
                      <div className="rev-hd">
                        <b>{r.ver}</b>
                        <span>
                          {r.author} · {r.note}
                          {r.date ? ` · ${r.date}` : ''}
                        </span>
                        {r.id === employee.activeRevisionId && <Status tone="ok">当前版本</Status>}
                      </div>
                      <pre className="mono rev-yaml">{r.yamlSpec}</pre>
                    </div>
                  ))
                ) : (
                  <p>暂无修订记录</p>
                )}
              </details>
              <div className="mem-editor">
                <div className="mem-hd">
                  <b>员工记忆</b>
                  <span className={memOver ? 'mem-over' : undefined}>
                    {memSize} / 8000 字节{memBytes ? `（已存 ${memBytes}）` : ''}
                  </span>
                </div>
                <textarea
                  className="textarea"
                  rows={8}
                  value={memBody}
                  readOnly={!admin}
                  onChange={(e) => setMemBody(e.target.value)}
                  placeholder="执行时注入的长期记忆：口径约定、常用表名、注意事项…"
                />
                <div className="mem-ft">
                  <small>记忆在每次执行时读盘注入，不入库、不进配置快照。</small>
                  {admin && (
                    <button className="btn btn-sm" disabled={memBusy || memOver} onClick={saveMemory}>
                      {memBusy ? '保存中…' : '保存记忆'}
                    </button>
                  )}
                </div>
              </div>
              <button
                className="btn btn-violet"
                onClick={() => {
                  close();
                  newTask(emp);
                }}
              >
                委派任务
              </button>
            </div>
          </section>
        </div>
      )}
    </div>
    </ErrorBoundary>
  );
}

function Delegate({ id, toast, reload }: { id: string; toast: (v: string) => void; reload: () => void }) {
  const [users, set] = useState<Record<string, string>>({});
  return (
    <details
      onToggle={(e) => {
        if (e.currentTarget.open)
          api
            .reviewers(id)
            .then(set)
            .catch((e) => toast(e.message));
      }}
    >
      <summary>转交审批</summary>
      {Object.keys(users).length ? (
        <form
          className="work-tabs"
          onSubmit={async (e) => {
            e.preventDefault();
            const data = new FormData(e.currentTarget);
            try {
              await api.delegateApproval(id, String(data.get('to')), String(data.get('note')));
              reload();
            } catch (e: any) {
              toast(e.message);
            }
          }}
        >
          <select className="input" name="to">
            {Object.entries(users).map(([key, name]) => (
              <option value={key} key={key}>
                {name}
              </option>
            ))}
          </select>
          <input required className="input" name="note" placeholder="转交原因" />
          <button className="btn">确认转交</button>
        </form>
      ) : (
        '没有其他可选审批人'
      )}
    </details>
  );
}
