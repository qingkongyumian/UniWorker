import { createRoot } from 'react-dom/client'
import { useState, useEffect, useRef, Component } from 'react'
import {
  Inbox,
  Search,
  Plus,
  Layers,
  Activity,
  FolderKanban,
  IdCard,
  CalendarClock,
  Monitor,
  Terminal,
  Blocks,
  BookOpen,
  Settings2,
  ChevronRight,
  ChevronLeft,
  ArrowUp,
  ArrowLeft,
  Check,
  X,
  FileText,
  Download,
  AtSign,
  Reply,
  MessageSquare,
  Play,
  RotateCcw,
  Menu,
  SlidersHorizontal,
  Clock,
  Paperclip,
  LayoutList,
  Columns3,
  SquarePen,
  ArrowUpRight,
  Copy,
  ShieldAlert,
  Radio,
  Wifi,
  WifiOff,
  CheckCircle2,
  Send,
  Cpu,
  MessageCircle,
  ShieldCheck,
  Palette,
  Users,
  FileSearch,
  UserCog,
  ExternalLink,
  Fingerprint,
} from 'lucide-react'
import { BadgeHallView } from '../src/views/BadgeHallView'
import { RoleIcon } from '../src/lib/ui'
import Markdown from '../src/components/MarkdownContent'
import { seed, states, pending, now, start, addNode, appendAudit, isArchived, setArchived } from './model'
import {
  ModelsEngineView,
  ChannelsView,
  RedactionView,
  BrandingView,
  MembersView,
  AuditView,
  AccountView,
} from './governance'
import { CopilotWidget } from './copilot'
import { HostsConsole } from './hosts'
import { AgentsView, McpView, SkillsView, IdentityView } from './resources'
import { ProjectsView } from './projects'
import { finalizeIdentity } from './identity'
import { presetCron, describeCron, validateCron, nextRun, fmtDateTime } from './cron'
import '../src/styles.css'
import './theme.css'

const STORAGE_KEY = 'uniworker.preview.11'

function loadDb() {
  try {
    const saved = JSON.parse(localStorage.getItem(STORAGE_KEY) || 'null')
    if (saved && Array.isArray(saved.tasks) && Array.isArray(saved.providers) && Array.isArray(saved.channels)) return saved
  } catch {}
  const fresh = seed()
  return fresh
}

const db = loadDb()
finalizeIdentity(db)

const tabs = {
  inbox: ['收件箱', Inbox],
  tasks: ['全部任务', Layers],
  chats: ['私聊', MessageSquare],
  runs: ['执行记录', Activity],
  projects: ['项目', FolderKanban],
  plans: ['定时计划', CalendarClock],
  staff: ['数字员工', IdCard],
  hosts: ['电脑', Monitor],
  agents: ['Agent', Terminal],
  mcp: ['MCP 服务', Blocks],
  skills: ['技能', BookOpen],
  identity: ['资源标识', Fingerprint],
  models: ['模型与引擎', Cpu],
  channels: ['消息机器人', MessageCircle],
  redaction: ['脱敏规则', ShieldCheck],
  branding: ['企业定制', Palette],
  members: ['用户与角色', Users],
  audit: ['审计记录', FileSearch],
  account: ['个人设置', UserCog],
  search: ['全局搜索', Search],
  settings: ['工作区设置', Settings2],
}

const data = (k, withArchived = false) => (k === 'inbox' ? db.tasks.filter(pending) : (db[k] || []).filter((x) => withArchived || !x.archived))
const find = (k, id) => data(k)?.find((v) => v.id === id)
const nameOf = (k, id) => find(k, id)?.name || id
const staffById = (id) => db.staff.find((x) => x.id === id)
const Icon = ({ k, size = 16 }) => {
  const I = (tabs[k] || tabs.tasks)[1]
  return <I size={size} />
}
const colors = ['#5965cc', '#2572ce', '#ba6b2c', '#13856d', '#ad4f7a', '#6a533c']
const Dot = ({ p }) => <span className="pr-dot" style={{ background: colors[find('projects', p)?.color || 0] }} />
const Badge = ({ v }) => <span className={'status s' + v}>{v}</span>
const User = ({ id }) => {
  const e = staffById(id)
  if (!e) return <span className="who me">林</span>
  return (
    <span className="who" style={{ '--c': colors[db.staff.indexOf(e) % 6] }}>
      <RoleIcon name={e.icon} />
    </span>
  )
}

const matches = (v, q) =>
  q
    .trim()
    .toLowerCase()
    .split(/\s+/)
    .filter(Boolean)
    .every((w) => JSON.stringify(v).toLowerCase().includes(w))

function searchable(t) {
  return [
    t,
    nameOf('staff', t.who),
    nameOf('projects', t.project),
    nameOf('hosts', t.host),
    nameOf('agents', t.agent),
    nameOf('plans', t.plan),
  ]
}

function statusOf(k, t) {
  if (k === 'runs') return t.state
  if (k === 'staff') return t.status
  if (k === 'hosts') return t.online ? '在线' : '离线'
  if (k === 'skills') return t.version || 'v1.0'
  if (t.enabled !== undefined) return t.enabled ? '已启用' : '已暂停'
  if (t.status) return t.status
  if (t.s !== undefined) return states[t.s]
  return ''
}


function download(file, text) {
  const a = document.createElement('a')
  a.href = URL.createObjectURL(new Blob([text], { type: 'text/plain;charset=utf-8' }))
  a.download = file
  a.click()
  setTimeout(() => URL.revokeObjectURL(a.href), 500)
}

function copyText(text) {
  if (navigator.clipboard?.writeText) {
    return navigator.clipboard.writeText(text).then(
      () => true,
      () => false,
    )
  }
  return Promise.resolve(false)
}

function formatTools(tools) {
  return (tools || []).map((x) => (typeof x === 'string' ? x : x.name))
}

function SearchBox({ value, onChange, placeholder = '搜索', auto = false }) {
  return (
    <div className="query">
      <Search size={15} />
      <input
        autoFocus={auto}
        type="search"
        aria-label={placeholder}
        placeholder={placeholder}
        value={value}
        onChange={(e) => onChange(e.target.value)}
      />
    </div>
  )
}

function Select({ label, value, values, change }) {
  return (
    <select aria-label={label} value={value} onChange={(e) => change(e.target.value)}>
      <option value="">{label}</option>
      {values.map((v) => (
        <option key={v.id || v} value={v.id || v}>
          {v.name || v}
        </option>
      ))}
    </select>
  )
}

function Pager({ count, size, page, set }) {
  const max = Math.ceil(count / size) || 1
  return (
    <div className="pager">
      <span>共 {count} 条</span>
      <button aria-label="上一页" disabled={page <= 0} onClick={() => set(page - 1)}>
        <ChevronLeft />
      </button>
      <span>
        {page + 1} / {max}
      </span>
      <button aria-label="下一页" disabled={page + 1 >= max} onClick={() => set(page + 1)}>
        <ChevronRight />
      </button>
    </div>
  )
}

let nav, save, edit, notify, openHostEnroll

// A page crash must not blank the whole workbench: show the reason and offer a data reset.
class Boundary extends Component {
  state = { err: null }

  static getDerivedStateFromError(err) {
    return { err }
  }

  render() {
    if (!this.state.err) return this.props.children
    return (
      <div className="pad">
        <div className="gov-card" style={{ maxWidth: 560, margin: '40px auto' }}>
          <b>这个页面没打开</b>
          <p className="sub" style={{ margin: '8px 0 14px', overflowWrap: 'anywhere' }}>
            {String(this.state.err?.message || this.state.err)}
          </p>
          <button
            className="primary"
            onClick={() => {
              localStorage.removeItem(STORAGE_KEY)
              location.reload()
            }}
          >
            重置演示数据并刷新
          </button>
        </div>
      </div>
    )
  }
}

function App() {
  const [route, move] = useState({ k: 'inbox' })
  const [menu, show] = useState(false)
  const [form, display] = useState(null)
  const [enrollOpen, setEnrollOpen] = useState(false)
  const [msg, say] = useState('')
  const [, refresh] = useState(0)
  const stack = useRef([])
  const timer = useRef()
  const { k, id, scope } = route

  notify = (m) => {
    say(m)
    clearTimeout(timer.current)
    timer.current = setTimeout(() => say(''), 2600)
  }
  nav = (nk, nid, nscope, q) => {
    stack.current.push(route)
    move({ k: nk, id: nid, scope: nscope, q })
    display(null)
    show(false)
  }
  edit = (kind, obj = {}, extra = {}) => {
    show(false)
    display({ kind, obj, extra })
  }
  openHostEnroll = () => {
    show(false)
    setEnrollOpen(true)
  }
  save = (m) => {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(db))
    refresh((n) => n + 1)
    if (m) notify(m)
  }

  const back = () => {
    move(stack.current.pop() || { k: 'inbox' })
    show(false)
    display(null)
  }

  useEffect(() => {
    function handle(e) {
      if (e.key === 'Escape') {
        if (enrollOpen) setEnrollOpen(false)
        else if (form) display(null)
        else if (menu) show(false)
        else if (id || scope || k === 'search') back()
      }
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault()
        nav('search')
      }
    }
    document.addEventListener('keydown', handle)
    return () => document.removeEventListener('keydown', handle)
  }, [route, form, menu, enrollOpen])

  const navItem = (x) => (
    <button className={k === x && !scope ? 'current' : ''} key={x} onClick={() => nav(x)}>
      <Icon k={x} />
      <span>{tabs[x][0]}</span>
      {x === 'inbox' && <b>{data('inbox').length}</b>}
    </button>
  )

  const primaryAction = () => {
    if (k === 'hosts') {
      return (
        <button className="primary" onClick={openHostEnroll}>
          <Plus />
          接入电脑
        </button>
      )
    }
    if (['models', 'channels', 'redaction', 'branding', 'members', 'audit', 'account', 'identity'].includes(k)) {
      return null
    }
    if (k === 'chats') {
      return (
        <button className="primary" onClick={() => edit('chats')}>
          <Plus />
          新建私聊
        </button>
      )
    }
    if (['projects', 'plans', 'agents', 'mcp', 'staff', 'skills'].includes(k)) {
      const labelMap = {
        projects: '新建项目',
        plans: '新建定时计划',
        agents: '添加 Agent',
        mcp: '添加 MCP',
        staff: '新建员工',
        skills: '导入 / 新建技能',
      }
      return (
        <button className="primary" onClick={() => edit(k)}>
          <Plus />
          {labelMap[k]}
        </button>
      )
    }
    return (
      <button className="primary" onClick={() => edit('tasks', {}, scope)}>
        <Plus />
        新建任务
      </button>
    )
  }

  useEffect(() => {
    if (db.branding?.accent) {
      document.documentElement.style.setProperty('--violet', db.branding.accent)
    }
    if (db.branding?.platformName) {
      document.title = `${db.branding.platformName} · ${db.branding.orgName || '协作工作台'}`
    }
  })

  return (
    <div className={'u8 ' + (menu ? 'menu-open' : '')}>
      {menu && <div className="shade" onClick={() => show(false)} />}
      <aside className="rail">
        <div className="uw-logo">
          <span className="brand-mark" style={{ background: db.branding?.accent || '#5661c9' }}>
            {(db.branding?.logoText || 'U').slice(0, 2)}
          </span>
          <span className="cut">{db.branding?.platformName || 'UniWorker'}</span>
        </div>
        <button className="quick" onClick={() => nav('search')}>
          <Search size={15} />
          <span>全局搜索</span>
          <kbd>Ctrl K</kbd>
        </button>
        {['inbox', 'tasks', 'chats', 'runs', 'projects', 'plans'].map(navItem)}
        <small>团队与资源</small>
        {['staff', 'hosts', 'agents', 'mcp', 'skills'].map(navItem)}
        <small>系统与治理</small>
        {['models', 'channels', 'redaction', 'branding', 'members', 'audit', 'identity'].map(navItem)}
        <div className="row between rail-sec">
          <small>最近项目</small>
          <button aria-label="新建项目" onClick={() => edit('projects')}>
            <Plus size={14} />
          </button>
        </div>
        {db.projects.slice(0, 3).map((p) => (
          <button
            key={p.id}
            className={k === 'projects' && id === p.id ? 'current' : ''}
            onClick={() => nav('projects', p.id)}
          >
            <Dot p={p.id} />
            <span className="cut">{p.name}</span>
          </button>
        ))}
        <div style={{ flex: 1 }} />
        <button className={'account row ' + (k === 'account' ? 'current' : '')} onClick={() => nav('account')}>
          <User />
          <div style={{ minWidth: 0, textAlign: 'left' }}>
            <div style={{ fontWeight: 600, fontSize: 13 }}>{db.account?.name || '林知夏'}</div>
            <div className="sub cut">
              {db.branding?.orgName || '星河科技'} · {db.branding?.workspaceName || '演示工作区'}
            </div>
          </div>
        </button>
      </aside>
      <main>
        <header className="bar">
          <button className="mobile" aria-label="导航" onClick={() => show(true)}>
            <Menu />
          </button>
          {(id || scope || k === 'search') && (
            <button onClick={back} aria-label="返回">
              <ArrowLeft />
            </button>
          )}
          <Icon k={k} size={18} />
          <b>{tabs[k][0]}</b>
          {scope && (
            <span className="cut sub">/ {nameOf(scope.k, scope.id)}</span>
          )}
          <div className="space" />
          {primaryAction()}
        </header>

        <Boundary key={k}>
          {k === 'settings' || k === 'account' ? (
            <AccountView db={db} save={save} notify={notify} storageKey={STORAGE_KEY} />
          ) : k === 'models' ? (
            <ModelsEngineView db={db} save={save} notify={notify} />
          ) : k === 'channels' ? (
            <ChannelsView db={db} save={save} notify={notify} nav={nav} />
          ) : k === 'redaction' ? (
            <RedactionView db={db} save={save} />
          ) : k === 'branding' ? (
            <BrandingView db={db} save={save} />
          ) : k === 'members' ? (
            <MembersView db={db} save={save} />
          ) : k === 'audit' ? (
            <AuditView db={db} notify={notify} />
          ) : k === 'hosts' ? (
            <HostsConsole key={id || 'hosts'} db={db} initialId={id} save={save} notify={notify} nav={nav} edit={edit} />
          ) : k === 'projects' ? (
            <ProjectsView key={id || 'projects'} db={db} initialId={id} save={save} notify={notify} nav={nav} edit={edit} />
          ) : k === 'agents' ? (
            <AgentsView key={id || 'agents'} db={db} initialId={id} save={save} notify={notify} nav={nav} edit={edit} />
          ) : k === 'mcp' ? (
            <McpView key={id || 'mcp'} db={db} initialId={id} save={save} notify={notify} nav={nav} edit={edit} />
          ) : k === 'skills' ? (
            <SkillsView key={id || 'skills'} db={db} initialId={id} save={save} notify={notify} nav={nav} edit={edit} />
          ) : k === 'identity' ? (
            <IdentityView db={db} nav={nav} notify={notify} />
          ) : k === 'chats' ? (
            <ChatsView key={id || 'chats'} initialId={id} />
          ) : (
            <Browse key={JSON.stringify(route)} {...route} />
          )}
        </Boundary>
      </main>
      <CopilotWidget db={db} save={save} notify={notify} nav={nav} />
      {enrollOpen && <EnrollHostModal close={() => setEnrollOpen(false)} />}
      {form && <Editor {...form} switchKind={(nextKind) => display({ kind: nextKind, obj: {}, extra: form.extra })} close={() => display(null)} />}
      {msg && (
        <div role="status" className="snack">
          {msg}
        </div>
      )}
    </div>
  )
}

function SettingsView() {
  const stats = [
    ['任务总数', db.tasks.length],
    ['执行记录', db.runs.length],
    ['项目数', db.projects.length],
    ['定时计划', db.plans.length],
    ['数字员工', db.staff.length],
    ['在线电脑', `${db.hosts.filter((h) => h.online).length} / ${db.hosts.length}`],
    ['MCP 服务', db.mcp.length],
    ['技能规程', db.skills.length],
  ]
  return (
    <div className="pad">
      <h1>工作区设置</h1>
      <p className="sub" style={{ marginBottom: 18 }}>
        当前为星河科技交互原型演示环境。任务派工、授权拦截、执行日志、私聊与定时触发均在浏览器本地模拟，刷新页面可保留状态。
      </p>
      <div className="kpi-grid">
        {stats.map(([label, val]) => (
          <div key={label} className="kpi-card">
            <span>{label}</span>
            <strong>{val}</strong>
          </div>
        ))}
      </div>
      <div className="settings-box">
        <h3>重置演示数据</h3>
        <p className="sub">清空当前浏览器的本地状态，恢复为初始 110 条任务、14 张工牌、29 项技能与 6 台电脑。</p>
        <button
          className="outline"
          onClick={() => {
            if (confirm('清空新版原型的数据并恢复示例？')) {
              localStorage.removeItem(STORAGE_KEY)
              location.reload()
            }
          }}
        >
          <RotateCcw size={15} />
          恢复初始示例
        </button>
      </div>
    </div>
  )
}

function ChatsView({ initialId }) {
  const [selectedId, setSelectedId] = useState(initialId || db.chats[0]?.id || '')
  const [q, setQ] = useState('')
  const [text, setText] = useState('')
  const endRef = useRef()

  const list = db.chats.filter((c) => !q || matches([c, nameOf('staff', c.who)], q))
  const cur = db.chats.find((c) => c.id === selectedId) || list[0]

  const send = () => {
    const val = text.trim()
    if (!val || !cur) return
    const emp = staffById(cur.who)
    const time = now().slice(0, 5)
    cur.messages.push({ role: 'user', time, text: val })
    cur.messages.push({
      role: 'assistant',
      time,
      text: `收到你的问题，已结合「${emp?.name || '数字员工'}」职责给出建议：\n\n- 可以先核对相关数据口径与影响范围\n- 如需我直接调用本机 Agent 与 MCP 执行并产出报告，请点击 **转为任务** 正式派单并保留执行记录。`,
    })
    cur.updated = time
    setText('')
    save()
    requestAnimationFrame(() => endRef.current?.scrollIntoView({ block: 'nearest' }))
  }

  const convertToTask = (msgText) => {
    if (!cur) return
    const body = msgText
      ? `来源于私聊「${cur.title}」（${cur.id}）：\n\n${msgText}`
      : `来源于私聊「${cur.title}」（${cur.id}）：\n\n${cur.messages.map((m) => `- **${m.role === 'user' ? '我' : nameOf('staff', cur.who)}**：${m.text}`).join('\n')}`
    edit('tasks', { name: cur.title, body }, { k: 'staff', id: cur.who })
  }

  return (
    <div className={'split8 ' + (cur && initialId ? 'reading' : '')}>
      <div className="queue8">
        <div className="tools">
          <SearchBox placeholder="搜索私聊会话或员工" value={q} onChange={setQ} />
        </div>
        <div className="entries">
          {list.map((c) => (
            <button
              key={c.id}
              className={'entry ' + (cur?.id === c.id ? 'selected' : '')}
              onClick={() => setSelectedId(c.id)}
            >
              <div className="row">
                <User id={c.who} />
                <span>{nameOf('staff', c.who)}</span>
                <time>{c.updated}</time>
              </div>
              <strong>{c.title}</strong>
              <div className="sub cut">{c.messages[c.messages.length - 1]?.text}</div>
            </button>
          ))}
          {!list.length && (
            <div className="blank">
              <Search size={24} />
              <h3>没有匹配的私聊</h3>
              <button className="outline" onClick={() => setQ('')}>
                清除搜索
              </button>
            </div>
          )}
        </div>
      </div>
      {cur ? (
        <section className="reading8">
          <div className="paper8" style={{ paddingBottom: 0 }}>
            <div className="row between line8">
              <div className="row">
                <User id={cur.who} />
                <b>{nameOf('staff', cur.who)}</b>
                <span className="sub">{cur.id} · 仅自己可见</span>
              </div>
              <button className="outline" onClick={() => convertToTask('')}>
                <ArrowUpRight size={15} />
                转为任务
              </button>
            </div>
            <h1>{cur.title}</h1>
            <p className="sub" style={{ marginTop: -6, marginBottom: 18 }}>
              私聊适合前期探索与提问；需要委派执行、调用本机 MCP、审批或留存验收版本时，建议一键转为任务。
            </p>
            <div className="chat-stream">
              {cur.messages.map((m, idx) => (
                <div key={idx} className={'chat-msg ' + m.role}>
                  <User id={m.role === 'user' ? null : cur.who} />
                  <div className="chat-bubble">
                    <div className="row between" style={{ marginBottom: 4 }}>
                      <b>{m.role === 'user' ? '林知夏' : nameOf('staff', cur.who)}</b>
                      <div className="row" style={{ gap: 6 }}>
                        <time>{m.time}</time>
                        {m.role === 'assistant' && (
                          <button
                            className="mini-btn"
                            onClick={() => convertToTask(m.text)}
                          >
                            <ArrowUpRight size={13} />
                            转为任务
                          </button>
                        )}
                      </div>
                    </div>
                    <Markdown text={m.text} />
                  </div>
                </div>
              ))}
              <div ref={endRef} />
            </div>
          </div>
          <div className="composer">
            <div className="write8">
              <textarea
                aria-label="发送私聊消息"
                placeholder={`向 ${nameOf('staff', cur.who)} 提问，Ctrl + Enter 发送…`}
                value={text}
                onChange={(e) => setText(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' && (e.ctrlKey || e.metaKey) && !e.nativeEvent.isComposing) send()
                }}
              />
              <div className="row">
                <small>探索对话不自动调用写入工具</small>
                <div className="space" />
                <button className="primary" disabled={!text.trim()} onClick={send}>
                  发送
                  <Send size={14} />
                </button>
              </div>
            </div>
          </div>
        </section>
      ) : (
        <div className="blank">
          <MessageSquare size={26} />
          <h3>选择或新建一条私聊</h3>
          <button className="primary" onClick={() => edit('chats')}>
            新建私聊
          </button>
        </div>
      )}
    </div>
  )
}

function Browse({ k, id, scope, q: initial }) {
  const isTask = ['inbox', 'tasks'].includes(k)
  const isRun = k === 'runs'
  const isGlobal = k === 'search'
  const isStaff = k === 'staff'
  const isSplit = isTask || isRun

  const [q, setQ] = useState(initial || '')
  const [f, setF] = useState('')
  const [who, setWho] = useState('')
  const [host, setHost] = useState('')
  const [project, setProject] = useState('')
  const [kindFilter, setKindFilter] = useState('')
  const [page, setPage] = useState(0)
  const [target, pick] = useState(id || null)
  const [mode, setMode] = useState(isStaff && !id ? 'stage' : 'list')
  const [more, setMore] = useState(false)
  const [showArchived, setShowArchived] = useState(false)

  const allKinds = ['tasks', 'runs', 'chats', 'projects', 'plans', 'staff', 'hosts', 'agents', 'mcp', 'skills']
  let all = isGlobal ? allKinds.flatMap((t) => data(t, showArchived).map((x) => ({ ...x, kind: t }))) : data(k, showArchived)
  if (scope) all = all.filter((t) => t[scope.field] === scope.id)

  const statusOptions = isGlobal
    ? allKinds.map((t) => ({ id: t, name: tabs[t][0] }))
    : isStaff && mode !== 'list'
      ? [...new Set(all.map((t) => t.status).filter(Boolean))]
      : [...new Set(all.map((t) => (isStaff ? t.category : statusOf(k, t))).filter(Boolean))]

  const list = all.filter((t) => {
    if (q && !matches(searchable(t), q)) return false
    if (f) {
      if (isGlobal) {
        if (t.kind !== f) return false
      } else if (isStaff) {
        if (mode === 'list') {
          if (t.category !== f) return false
        } else {
          if (t.status !== f) return false
        }
      } else if (statusOf(k, t) !== f) {
        return false
      }
    }
    if (who && t.who !== who) return false
    if (host && t.host !== host) return false
    if (project && t.project !== project) return false
    if (kindFilter && t.kind !== kindFilter) return false
    return true
  })

  const useStage = isStaff && (mode === 'stage' || mode === 'gallery')
  const pageSize = isSplit ? 10 : 12
  const idx = target ? list.findIndex((t) => t.id === target) : -1
  const curPage = idx >= 0 ? Math.floor(idx / pageSize) : Math.min(page, Math.max(0, Math.ceil(list.length / pageSize) - 1))
  const rows = useStage ? list : list.slice(curPage * pageSize, curPage * pageSize + pageSize)
  const cur = idx >= 0 ? list[idx] : isSplit ? rows[0] : null

  const reset = () => {
    setQ('')
    setF('')
    setWho('')
    setHost('')
    setProject('')
    setKindFilter('')
    setPage(0)
    pick(null)
  }

  const wrap = (fn) => (v) => {
    fn(v)
    pick(null)
    setPage(0)
  }

  const select = (t) => {
    if (isGlobal) nav(t.kind, t.id)
    else {
      pick(t.id)
      if (isStaff) setMode('list')
    }
  }

  const placeholder = {
    inbox: '搜索待办、编号、员工或项目',
    tasks: '搜索任务、编号、要求或评论',
    runs: '搜索运行号、节点、SQL 或错误日志',
    projects: '搜索项目、负责人、目标或仓库',
    staff: '搜索姓名、工号、职责、技能或工具',
    hosts: '搜索电脑、系统、网络域或负责人',
    agents: '搜索 Agent、模型、命令或电脑',
    mcp: '搜索 MCP、工具、地址或电脑',
    skills: '搜索技能名、说明或规程正文',
    plans: '搜索定时计划、执行员工或项目',
    search: '搜索任务、日志、私聊、员工、项目和资源',
  }[k]

  const empty = (
    <div className="blank">
      <Search size={24} />
      <h3>没有匹配的{tabs[k][0]}</h3>
      {q || f || host || who || project || kindFilter ? (
        <button className="outline" onClick={reset}>
          清除筛选
        </button>
      ) : (
        <button className="primary" onClick={() => edit(isStaff ? 'staff' : 'tasks', {}, scope)}>
          新建
        </button>
      )}
    </div>
  )

  // Detail page for non-split views
  if (!isSplit && target && cur && idx >= 0) {
    return (
      <Record
        k={k}
        t={cur}
        close={() => {
          pick(null)
          setPage(curPage)
        }}
      />
    )
  }

  const quickChips =
    k === 'inbox'
      ? [
          ['', '全部', all.length],
          ['待验收', '待验收', all.filter((x) => x.s === 4).length],
          ['待授权', '待授权', all.filter((x) => x.s === 3).length],
          ['待补充', '待补充', all.filter((x) => x.s === 2).length],
          ['失败', '失败', all.filter((x) => x.s === 7).length],
        ]
      : isRun
        ? [
            ['', '全部', all.length],
            ['执行中', '执行中', all.filter((x) => x.state === '执行中').length],
            ['等待', '等待', all.filter((x) => x.state === '等待').length],
            ['成功', '成功', all.filter((x) => x.state === '成功').length],
            ['失败', '失败', all.filter((x) => x.state === '失败').length],
          ]
        : null

  const tools = (
    <div className="tools">
      <SearchBox auto={isGlobal} placeholder={placeholder} value={q} onChange={wrap(setQ)} />
      {isSplit ? (
        <button
          className={more || who || host || project ? 'tint' : 'outline'}
          aria-label="筛选"
          onClick={() => setMore(!more)}
        >
          <SlidersHorizontal size={15} />
        </button>
      ) : (
        <Select
          label={isGlobal ? '全部类型' : isStaff && mode !== 'list' ? '全部状态' : isStaff ? '全部岗位' : '全部状态'}
          values={statusOptions}
          value={f}
          change={wrap(setF)}
        />
      )}
      {['agents', 'mcp'].includes(k) && <Select label="全部电脑" values={db.hosts} value={host} change={wrap(setHost)} />}
      {k === 'mcp' && (
        <Select
          label="全部类型"
          values={['本机守护进程 MCP', '外部 HTTP MCP']}
          value={kindFilter}
          change={wrap(setKindFilter)}
        />
      )}
      {isStaff && (
        <div className="seg8" role="tablist" aria-label="员工视图切换">
          {[
            ['stage', '工牌舞台'],
            ['gallery', '工牌墙'],
            ['list', '员工目录'],
          ].map(([m, label]) => (
            <button
              key={m}
              className={mode === m ? 'chosen' : ''}
              onClick={() => {
                setMode(m)
                setF('')
              }}
            >
              {label}
            </button>
          ))}
        </div>
      )}
      {['staff', 'hosts', 'agents', 'mcp', 'skills', 'plans'].includes(k) && (
        <button className={'outline ' + (showArchived ? 'on' : '')} onClick={() => setShowArchived(!showArchived)}>
          已归档
        </button>
      )}
      {k === 'tasks' && (
        <button className="outline" onClick={() => setMode(mode === 'board' ? 'list' : 'board')}>
          {mode === 'board' ? <LayoutList size={15} /> : <Columns3 size={15} />}
          {mode === 'board' ? '列表' : '看板'}
        </button>
      )}
    </div>
  )

  const chipBar = quickChips && (
    <div className="chips8">
      {quickChips.map(([val, label, count]) => (
        <button key={label} className={f === val ? 'on' : ''} onClick={() => wrap(setF)(val)}>
          {label}
          <span>{count}</span>
        </button>
      ))}
    </div>
  )

  const filterDrawer = isSplit && (more || who || host || project) && (
    <div className="filters">
      <Select label="全部员工" values={db.staff} value={who} change={wrap(setWho)} />
      <Select label="全部项目" values={db.projects} value={project} change={wrap(setProject)} />
      {isRun && <Select label="全部电脑" values={db.hosts} value={host} change={wrap(setHost)} />}
      <button onClick={reset}>重置</button>
    </div>
  )

  const makeEntry = (t) => (
    <button key={t.id} onClick={() => select(t)} className={'entry ' + (cur?.id === t.id ? 'selected' : '')}>
      <div className="row">
        <User id={t.who} />
        <span className="cut">{nameOf('staff', t.who)}</span>
        <time>{(t.time || '').slice(0, 5)}</time>
      </div>
      <strong>{t.name}</strong>
      <div className="row sub">
        <Badge v={statusOf(k, t)} />
        <span>{t.id}</span>
        <span className="cut">
          {isRun ? `${nameOf('hosts', t.host)} · ${nameOf('agents', t.agent)}` : nameOf('projects', t.project)}
        </span>
      </div>
    </button>
  )

  const pager = !useStage && (
    <Pager count={list.length} size={pageSize} page={curPage} set={(v) => { setPage(v); pick(null) }} />
  )

  // Board mode keeps board visible when inspecting a task
  if (mode === 'board' && k === 'tasks') {
    const activeTask = target ? list.find((t) => t.id === target) : null
    return (
      <>
        {tools}
        {filterDrawer}
        <div className={'board-shell ' + (activeTask ? 'with-drawer' : '')}>
          <div className="board8">
            {[
              [0],
              [1, 2, 3, 6, 7],
              [4],
              [5],
            ].map((ss, i) => {
              const items = list.filter((t) => ss.includes(t.s))
              return (
                <Lane
                  key={i}
                  title={['待启动', '执行与跟进', '待验收', '已完成'][i]}
                  items={items}
                  make={makeEntry}
                />
              )
            })}
          </div>
          {activeTask && (
            <aside className="board-drawer">
              <div className="row between drawer-hd">
                <span className="sub">看板详情 · {activeTask.id}</span>
                <button className="outline" onClick={() => pick(null)}>
                  <X size={14} />
                  关闭详情
                </button>
              </div>
              <Task key={activeTask.id} t={activeTask} />
            </aside>
          )}
        </div>
      </>
    )
  }

  if (isSplit) {
    return (
      <div className={'split8 ' + (idx >= 0 ? 'reading' : '')}>
        <div className="queue8">
          {tools}
          {chipBar}
          {filterDrawer}
          <div className="entries">{rows.length ? rows.map(makeEntry) : empty}</div>
          {pager}
        </div>
        {cur ? (
          <section className="reading8">
            <button
              className="back8"
              onClick={() => {
                setPage(curPage)
                pick(null)
              }}
            >
              <ChevronLeft />
              返回列表
            </button>
            {isRun ? <Log key={cur.id} r={cur} term={q} /> : <Task key={cur.id} t={cur} />}
          </section>
        ) : (
          <div className="blank">暂无可展示的记录</div>
        )}
      </div>
    )
  }

  return (
    <>
      {tools}
      {k === 'plans' && (
        <div className="hint8">
          <b>定时计划与任务的关系：</b>定时计划是重复派工规则；每次按周期触发或点击「试运行」，都会生成一条独立的<strong>任务</strong>，拥有各自的执行记录、评论与验收结果。
        </div>
      )}
      {!rows.length ? (
        empty
      ) : useStage ? (
        <div className="badge-stage">
          <BadgeHallView
            key={mode + ':' + rows.map((t) => t.id).join(',')}
            mode={mode}
            employees={rows}
            badgeTitle={db.branding?.badgeTitle || '数字员工工牌'}
            factory={{ name: db.branding?.orgName || '星河科技', code: 'HZ' }}
            channels={db.channels || []}
            onOpenEmployee={(empId) => {
              pick(empId)
              setMode('list')
            }}
            onDelegateTask={(empId) => edit('tasks', {}, { k: 'staff', id: empId })}
            onClaim={(empId) => {
              Object.assign(staffById(empId), { supervisor: '林知夏', status: '已上岗' })
              appendAudit(db, '任务与验收', 'employee.claim', '数字员工', empId, `认领工牌 ${empId}`)
              save('已认领工牌')
            }}
          />
        </div>
      ) : (
        <div className="directory">
          {rows.map((t) => (
            <DirectoryRow key={t.id} k={t.kind || k} t={t} global={isGlobal} onClick={() => select(t)} />
          ))}
        </div>
      )}
      {pager}
    </>
  )
}

function Lane({ title, items, make }) {
  const [n, setN] = useState(8)
  return (
    <div className="lane">
      <h3>
        <span>{title}</span>
        <b>{items.length}</b>
      </h3>
      {items.slice(0, n).map(make)}
      {items.length > n && (
        <button className="outline lane-more" onClick={() => setN(n + 8)}>
          展开更多（剩余 {items.length - n}）
        </button>
      )}
    </div>
  )
}

function DirectoryRow({ k, t, onClick, global }) {
  const projTasks = k === 'projects' ? db.tasks.filter((x) => x.project === t.id) : []
  const planTasks = k === 'plans' ? db.tasks.filter((x) => x.plan === t.id) : []
  const totalMs = k === 'runs' ? (t.nodes || []).reduce((a, x) => a + (x.ms || 0), 0) : 0
  const detail = {
    projects: `${t.goal} · ${(t.repos || (t.repo ? [t.repo] : [])).join('、') || '未关联仓库'}`,
    staff: `${t.duty}`,
    skills: t.desc,
    hosts: `${t.os} (${t.arch}) · ${t.zone} · 负责人 ${t.owner}`,
    agents: `${t.model} · ${t.kind || 'CLI Agent'} · ${nameOf('hosts', t.host)}`,
    mcp: `${t.kind || 'MCP'} · ${nameOf('hosts', t.host)} · ${formatTools(t.tools).join(' / ')}`,
    plans: `${t.cron ? `${describeCron(t.cron)}（${t.cron}）` : `${t.freq} ${t.at}`} · ${nameOf('staff', t.who)} · 下次 ${t.nextRun || '待计算'}`,
    tasks: t.body,
    runs: `${t.id} · ${nameOf('hosts', t.host)} · ${nameOf('agents', t.agent)} · ${t.nodes?.length || 0} 节点 · ${totalMs} ms`,
    chats: `${nameOf('staff', t.who)} · ${t.messages?.length || 0} 条消息`,
  }[k]

  const meta = global
    ? tabs[k][0]
    : k === 'projects'
      ? `${projTasks.filter((x) => x.s === 5).length} / ${projTasks.length} 已完成`
      : k === 'plans'
        ? `已生成 ${planTasks.length} 条任务`
        : k === 'hosts'
          ? `${db.agents.filter((a) => a.host === t.id).length} Agent · ${db.mcp.filter((m) => m.host === t.id).length} MCP`
          : k === 'staff'
            ? `${t.id} · ${t.category}`
            : k === 'skills'
              ? `${db.staff.filter((e) => e.skills?.some((s) => s.name === t.id)).length} 位员工使用`
              : t.id

  return (
    <button className="drow" onClick={onClick}>
      {k === 'staff' ? <User id={t.id} /> : k === 'projects' ? <Dot p={t.id} /> : <Icon k={k} />}
      <div className="space" style={{ minWidth: 0 }}>
        <b>{t.name || t.title}</b>
        <div className="cut sub">{detail}</div>
      </div>
      <span className="wide8">{meta}</span>
      {t.archived && <span className="node-kind">已归档</span>}
      {statusOf(k, t) && <Badge v={statusOf(k, t)} />}
      <ChevronRight size={16} />
    </button>
  )
}

function Task({ t }) {
  const [mode, setMode] = useState('')
  const [reply, setReply] = useState('')
  const [text, setText] = useState(t.draft || '')
  const [mentions, setMentions] = useState(false)
  const [files, setFiles] = useState([])
  const [tab, setTab] = useState('动态')
  const input = useRef()
  const bottom = useRef()
  const fileRef = useRef()
  const logRef = useRef()
  const [showLogs, setShowLogs] = useState(false)
  const [follow, setFollow] = useState(true)
  const [stream, setStream] = useState([])

  const runs = db.runs.filter((r) => r.task === t.id)
  const latestRun = runs[0]
  const emp = staffById(t.who)
  const agent = emp ? find('agents', emp.agent) : null
  const host = agent ? find('hosts', agent.host) : null
  const hasDeliverable = t.s === 4 || t.s === 5

  // Who executes this task: the employee, and either their bound local agent or a server-side agent.
  const activeStaff = db.staff.filter((e) => !e.archived)
  const remoteAgent = db.serverAgents.find((a) => a.id === t.agentRef)
  const localAgent = find('agents', t.agentRef) || agent
  const execHost = remoteAgent ? null : localAgent ? find('hosts', localAgent.host) : null
  const execLabel = remoteAgent ? `服务端 Agent · ${remoteAgent.name}` : localAgent ? `${localAgent.name} · ${execHost?.name || '未知电脑'}` : '未绑定执行环境'

  const reassign = (nextWho) => {
    const prev = nameOf('staff', t.who)
    t.who = nextWho
    t.agentRef = ''
    t.events.push({ by: '林知夏', time: now(), body: `改派：${prev} → ${nameOf('staff', nextWho)}（执行 Agent 跟随员工）` })
    appendAudit(db, '任务与验收', 'task.reassign', '任务', t.id, `改派给 ${nameOf('staff', nextWho)}`, '关注')
    save(`已改派给 ${nameOf('staff', nextWho)}`)
  }

  const setExec = (ref) => {
    t.agentRef = ref
    const label = ref ? (db.serverAgents.find((a) => a.id === ref)?.name || find('agents', ref)?.name) : `跟随员工（${agent?.name || '未绑定'}）`
    t.events.push({ by: '林知夏', time: now(), body: `执行 Agent 切换为：${label}` })
    appendAudit(db, '任务与验收', 'task.agent_switch', '任务', t.id, `执行 Agent 切换为 ${label}`, '关注')
    save(`执行 Agent：${label}`)
  }

  const logLines = (latestRun?.nodes || []).flatMap((n) => [
    { ts: n.time, kind: 'node', text: `▶ ${n.name} · ${n.kind} · ${n.state}` },
    { ts: '', kind: 'out', text: String(n.output || '').split('\n').slice(0, 4).join('\n') },
  ])

  useEffect(() => {
    if (!showLogs || t.s !== 1) return
    const script = ['读取任务上下文与授权快照', '调用 MCP 工具 db_run_readonly_sql', '返回 42 行 · 耗时 180 ms', '生成交付物草稿', '等待人工验收']
    let i = 0
    const id = setInterval(() => {
      setStream((prev) => (prev.length > 12 ? prev : [...prev, { ts: now(), kind: 'out', text: script[i % script.length] }]))
      i += 1
    }, 1300)
    return () => clearInterval(id)
  }, [showLogs, t.s])

  useEffect(() => {
    if (follow && logRef.current) logRef.current.scrollTop = logRef.current.scrollHeight
  }, [stream, showLogs, follow])

  useEffect(() => {
    if (!showLogs) return
    const onKey = (e) => {
      if (e.key !== 'Escape') return
      e.preventDefault()
      e.stopPropagation()
      setShowLogs(false)
    }
    document.addEventListener('keydown', onKey, true)
    return () => document.removeEventListener('keydown', onKey, true)
  }, [showLogs])

  const saveDraft = (v) => {
    setText(v)
    t.draft = v
    localStorage.setItem(STORAGE_KEY, JSON.stringify(db))
  }

  const focusComposer = (nextMode = '', quoteText = '') => {
    setMode(nextMode)
    setReply(quoteText)
    setTab('动态')
    requestAnimationFrame(() => {
      input.current?.scrollIntoView({ behavior: 'smooth', block: 'center' })
      input.current?.focus()
    })
  }

  const act = (s, event, value = '') => {
    t.s = s
    if (value !== undefined) t.text = value
    t.time = now()
    t.events.push({ body: event, by: '林知夏', time: t.time })
    setMode('')
    setReply('')
    setFiles([])
    setMentions(false)
    setTab('动态')
    setText('')
    t.draft = ''
    save(event.split('：')[0])
  }

  const launch = (reason = '') => {
    if (!agent || !host || !host.online || !agent.enabled) {
      notify('执行电脑离线或 Agent 已暂停，请先在「电脑 / Agent」检查状态')
      return
    }
    if (reason) t.feedback = reason
    const needsApproval = Boolean(t.approval)
    t.s = needsApproval ? 3 : 1
    t.text = needsApproval ? t.approval : ''
    t.time = now()
    const runObj = start(db, t, t.time, { reason: Boolean(reason) })
    if (reason) {
      t.events.push({ by: '林知夏', time: t.time, body: `退回修改（基于 v${t.rev}）：${reason}` })
    }
    setMode('')
    setReply('')
    setText('')
    t.draft = ''
    save(reason ? `已退回重做 · ${runObj.id}` : `已启动执行 · ${runObj.id}`)
  }

  const archiveVersion = () => {
    if (!t.text) return
    if (t.versions.length < t.rev) t.versions.push(t.text)
  }

  const submit = () => {
    const value = text.trim()
    if (!value && !files.length) return
    if (mode && !value) {
      notify('请填写具体说明')
      return
    }
    if (mode === '退回修改') {
      archiveVersion()
      launch(value)
      return
    }
    if (mode === '拒绝授权') {
      if (latestRun) addNode(latestRun, '审批结果', '人工拒绝执行', value, 0, '已停止', '审批拦截', 0)
      act(6, '拒绝授权：' + value, value)
      return
    }
    if (mode === '补充信息') {
      if (latestRun) addNode(latestRun, '收到补充信息', t.text, value, 0, '执行中', '人工澄清', 0)
      act(1, '补充信息：' + value, value)
      return
    }
    if (mode === '模拟交付') {
      archiveVersion()
      const nextRev = (t.rev || 0) + 1
      t.rev = nextRev
      t.versions[nextRev - 1] = value
      if (latestRun) addNode(latestRun, '提交交付物', t.feedback || t.body, value, 438, '成功', '产物提交', 620)
      act(4, `已提交交付物 v${nextRev}`, value)
      return
    }
    t.events.push({ body: value, reply, by: '林知夏', time: now(), comment: true, files })
    t.time = now()
    setReply('')
    setFiles([])
    setText('')
    t.draft = ''
    setMentions(false)
    setTab('动态')
    save('已发表评论')
    requestAnimationFrame(() => bottom.current?.scrollIntoView({ block: 'nearest' }))
  }

  const actionButtons = () => {
    switch (t.s) {
      case 0:
      case 6:
      case 7:
        return (
          <>
            <button className="outline" onClick={() => edit('tasks', t)}>
              <SquarePen size={15} />
              编辑与改派
            </button>
            <button className="primary" onClick={() => launch()}>
              <Play size={15} />
              {t.s === 0 ? '启动执行' : '重新执行'}
            </button>
          </>
        )
      case 1:
        return (
          <>
            <button
              className="outline"
              onClick={() => {
                if (latestRun) addNode(latestRun, '停止执行', '用户手动中止', '已中止当前执行槽位', 0, '已停止', '控制指令', 0)
                act(6, '已停止执行')
              }}
            >
              停止
            </button>
            <button className="primary" onClick={() => focusComposer('模拟交付')}>
              <CheckCircle2 size={15} />
              模拟交付
            </button>
          </>
        )
      case 2:
        return (
          <button className="primary" onClick={() => focusComposer('补充信息')}>
            补充信息
          </button>
        )
      case 3:
        return (
          <>
            <button className="outline" onClick={() => focusComposer('拒绝授权')}>
              拒绝
            </button>
            <button
              className="primary"
              onClick={() => {
                if (latestRun) addNode(latestRun, '确认授权', t.text, '用户仅允许本次操作执行一次', 0, '执行中', '审批放行', 0)
                act(1, '已允许本次执行')
              }}
            >
              <Check size={15} />
              允许本次执行
            </button>
          </>
        )
      case 4:
        return (
          <>
            <button
              className="outline"
              onClick={() => {
                archiveVersion()
                focusComposer('退回修改')
              }}
            >
              <RotateCcw size={15} />
              退回修改
            </button>
            <button
              className="primary"
              onClick={() => {
                archiveVersion()
                act(5, `验收通过 v${t.rev}`, t.text)
              }}
            >
              <Check size={15} />
              验收通过
            </button>
          </>
        )
      case 5:
        return (
          <button
            className="outline"
            onClick={() => {
              archiveVersion()
              act(0, '重新打开任务')
            }}
          >
            重新打开
          </button>
        )
      default:
        return null
    }
  }

  const modeMeta = {
    退回修改: { cls: 'warn', hint: `提交后将基于 v${t.rev} 记录修改要求，并重新发起执行。` },
    补充信息: { cls: 'info', hint: '提交后将把补充内容写入当前运行上下文并继续执行。' },
    拒绝授权: { cls: 'err', hint: '提交后将拒绝本次高风险调用并停止当前运行。' },
    模拟交付: { cls: 'ok', hint: `提交后将生成交付物 v${(t.rev || 0) + 1} 并进入待验收状态。` },
  }[mode]

  const prevVersion = t.rev > 1 ? t.versions[t.rev - 2] : ''

  return (
    <>
      <div className="paper8">
        <div className="line8 row">
          <button onClick={() => nav('projects', t.project)}>
            <Dot p={t.project} />
            {nameOf('projects', t.project)}
          </button>
          <ChevronRight size={14} />
          <span>{t.id}</span>
          <div className="space" />
          {latestRun && (
            <button className="ref8" onClick={() => nav('runs', latestRun.id)}>
              <Activity size={15} />
              执行记录 ({runs.length})
            </button>
          )}
          <button className="ref8" onClick={() => setShowLogs(true)}>
            <Terminal size={15} />
            实时日志
            {t.s === 1 && <i className="log-dot" />}
          </button>
        </div>

        <h1>{t.name}</h1>

        <div className="row details8">
          <Badge v={states[t.s]} />
          <button onClick={() => nav('staff', t.who)}>
            <User id={t.who} />
            {nameOf('staff', t.who)}
          </button>
          {host && (
            <button onClick={() => nav('hosts', host.id)}>
              <Monitor size={14} />
              {host.name}
            </button>
          )}
          <span>{t.priority}优先级</span>
          {t.due && <span>截止 {t.due}</span>}
          {t.plan && (
            <button className="ref8" onClick={() => nav('plans', t.plan)}>
              <CalendarClock size={14} />
              来源：{nameOf('plans', t.plan)}
            </button>
          )}
        </div>

        <div className="exec-row">
          <label>
            数字员工
            <select aria-label="切换数字员工" value={t.who} onChange={(e) => reassign(e.target.value)}>
              {activeStaff.map((e) => (
                <option key={e.id} value={e.id}>
                  {e.name}
                </option>
              ))}
            </select>
          </label>
          <label>
            执行 Agent
            <select aria-label="切换执行 Agent" value={t.agentRef || ''} onChange={(e) => setExec(e.target.value)}>
              <option value="">跟随员工（{agent?.name || '未绑定'}）</option>
              <optgroup label="本机 Agent">
                {db.agents
                  .filter((a) => !a.archived)
                  .map((a) => (
                    <option key={a.id} value={a.id}>
                      {a.name} · {nameOf('hosts', a.host)}
                    </option>
                  ))}
              </optgroup>
              <optgroup label="服务端 Agent（远程）">
                {db.serverAgents
                  .filter((a) => a.enabled)
                  .map((a) => (
                    <option key={a.id} value={a.id}>
                      {a.name}
                    </option>
                  ))}
              </optgroup>
            </select>
          </label>
          <span className="sub">当前：{execLabel}</span>
        </div>

        <div className="brief">
          <Markdown text={t.body} />
        </div>

        {hasDeliverable ? (
          <div className="deliver">
            <div className="row">
              <FileText size={16} />
              <b>{t.id === 'UW-128' ? '销售归因报告' : '交付物'}</b>
              <span className="sub">v{t.rev}</span>
              <div className="space" />
              <button aria-label="下载交付物" onClick={() => download(`${t.id}-v${t.rev}.md`, t.text)}>
                <Download size={15} />
              </button>
            </div>
            <Markdown text={t.text} />
            {prevVersion && (
              <details>
                <summary>对照上一版 v{t.rev - 1}</summary>
                <Markdown text={prevVersion} />
              </details>
            )}
          </div>
        ) : (
          <div className={'call8 ' + (t.s === 3 || t.s === 7 ? 'danger' : t.s === 2 ? 'warn' : '')}>
            <div className="row" style={{ marginBottom: 6 }}>
              {(t.s === 3 || t.s === 7) && <ShieldAlert size={16} />}
              <b>
                {['等待启动', '正在执行', '需要补充信息', '请求高风险操作授权', '', '', '已停止', '运行失败'][t.s]}
              </b>
            </div>
            <Markdown text={t.text || t.feedback || '可以在下方「执行记录」标签查看节点明细。'} />
            {t.s === 3 && t.approvalMeta && (
              <div className="approval-meta">
                <span>电脑：{t.approvalMeta.host}</span>
                <span>MCP：{t.approvalMeta.mcp}</span>
                <span>工具：{t.approvalMeta.tool}</span>
                <span>{t.approvalMeta.risk}</span>
              </div>
            )}
          </div>
        )}

        <div className="row act8">{actionButtons()}</div>

        <div className="tab8">
          {[
            ['动态', `动态 (${t.events.length + 1})`],
            ['执行记录', `执行记录 (${runs.length})`],
          ].map(([val, label]) => (
            <button className={tab === val ? 'on' : ''} key={val} onClick={() => setTab(val)}>
              {label}
            </button>
          ))}
        </div>

        {tab === '动态' ? (
          <>
            <div className="event">
              <User />
              <div>
                <b>林知夏</b> 创建任务并指派给 {nameOf('staff', t.original || t.who)}
              </div>
            </div>
            {t.events.map((e, i) => (
              <div key={i} className="event">
                <User id={e.run ? t.who : null} />
                <div className="space" style={{ minWidth: 0 }}>
                  <div className="row">
                    <b>{e.by}</b>
                    <time>{e.time}</time>
                    {e.run && (
                      <button className="mini-btn" onClick={() => nav('runs', e.run)}>
                        {e.run}
                        <ArrowUpRight size={13} />
                      </button>
                    )}
                    <button
                      aria-label="回复"
                      className="reply-btn"
                      onClick={() => focusComposer('', `${e.by}：${e.body.slice(0, 80)}`)}
                    >
                      <Reply size={14} />
                    </button>
                  </div>
                  {e.reply && <blockquote>{e.reply}</blockquote>}
                  <Markdown text={e.body} />
                  {e.files?.map((x, fi) => (
                    <a key={fi} download={x.name} href={x.url} className="file-pill">
                      {x.name}
                    </a>
                  ))}
                </div>
              </div>
            ))}
          </>
        ) : (
          <Related k="runs" field="task" id={t.id} items={runs} />
        )}
        <div ref={bottom} />
      </div>

      <div className="composer">
        <div className={'write8 ' + (mode ? 'mode-active' : '')}>
          {(mode || reply) && (
            <div className={'mode-banner ' + (modeMeta?.cls || '')}>
              <span className="cut">
                <b>{mode || '引用回复'}</b>
                {modeMeta ? ` · ${modeMeta.hint}` : ` · ${reply}`}
              </span>
              <button aria-label="取消" onClick={() => focusComposer()}>
                <X size={14} />
              </button>
            </div>
          )}
          {mentions && (
            <div className="mention-pop" role="listbox" aria-label="提及成员">
              {['林知夏', '林工', '赵敏', '陈曦', ...db.staff.map((x) => x.name)].map((n) => (
                <button
                  key={n}
                  type="button"
                  onClick={() => {
                    saveDraft(text.replace(/@?$/, '@' + n + ' '))
                    setMentions(false)
                    input.current?.focus()
                  }}
                >
                  @{n}
                </button>
              ))}
            </div>
          )}
          <textarea
            ref={input}
            aria-label="添加评论"
            placeholder={mode ? `请输入「${mode}」的具体内容…` : '添加评论，输入 @ 提及成员或数字员工…'}
            value={text}
            onChange={(e) => {
              const val = e.target.value
              saveDraft(val)
              setMentions(val.endsWith('@'))
            }}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && (e.ctrlKey || e.metaKey) && !e.nativeEvent.isComposing) submit()
            }}
          />
          {files.length > 0 && (
            <div className="row" style={{ flexWrap: 'wrap', padding: '0 4px 4px' }}>
              {files.map((x, i) => (
                <button key={i} className="file-pill" onClick={() => setFiles(files.filter((y) => y !== x))}>
                  {x.name}
                  <X size={12} />
                </button>
              ))}
            </div>
          )}
          <div className="row">
            {!mode && (
              <>
                <button aria-label="提及" onClick={() => setMentions(!mentions)}>
                  <AtSign size={15} />
                </button>
                <button aria-label="添加附件" onClick={() => fileRef.current?.click()}>
                  <Paperclip size={15} />
                </button>
                <input
                  ref={fileRef}
                  type="file"
                  hidden
                  onChange={(e) => {
                    const x = e.target.files?.[0]
                    if (!x) return
                    if (x.size > 100000) return notify('演示附件上限为 100 KB')
                    const reader = new FileReader()
                    reader.onload = () => setFiles((a) => [...a, { name: x.name, url: reader.result }])
                    reader.readAsDataURL(x)
                    e.target.value = ''
                  }}
                />
              </>
            )}
            <div className="space" />
            <small>Ctrl + Enter</small>
            <button className="primary" disabled={!text.trim() && !files.length} onClick={submit}>
              {mode === '模拟交付' ? '提交验收' : mode || '发送'}
              <ArrowUp size={14} />
            </button>
          </div>
        </div>
      </div>

      {showLogs && (
        <>
          <div className="drawer-shade" onClick={() => setShowLogs(false)} />
          <aside className="drawer log-drawer" aria-label="实时日志">
            <header className="drawer-hd">
              <div className="row" style={{ gap: 8 }}>
                <b>实时日志</b>
                {latestRun && <span className="sub">{latestRun.id}</span>}
                {t.s === 1 && <span className="log-live">运行中</span>}
              </div>
              <div className="row" style={{ gap: 6 }}>
                <button className={'outline ' + (follow ? 'on' : '')} onClick={() => setFollow(!follow)}>
                  跟随
                </button>
                <button aria-label="关闭实时日志" onClick={() => setShowLogs(false)}>
                  <X size={16} />
                </button>
              </div>
            </header>
            <div className="log-body" ref={logRef}>
              {[...logLines, ...stream].map((l, i) => (
                <div key={i} className={'log-line ' + l.kind}>
                  <span className="log-ts">{l.ts}</span>
                  <span className="log-text">{l.text}</span>
                </div>
              ))}
              {!latestRun && <div className="sub">这个任务还没有执行记录。</div>}
            </div>
          </aside>
        </>
      )}
    </>
  )
}

function Log({ r, term }) {
  const [q, setQ] = useState('')
  const [raw, setRaw] = useState(false)
  const [all, setAll] = useState(false)
  const nodes = (r.nodes || []).filter((n) => !q || matches(n, q))
  const totalMs = (r.nodes || []).reduce((a, n) => a + (n.ms || 0), 0)
  const totalTokens = (r.nodes || []).reduce((a, n) => a + (n.tokens || 0), 0)
  const json = JSON.stringify(r, null, 2)

  const rerun = () => {
    const task = find('tasks', r.task)
    if (!task) return
    const nextRun = start(db, { ...task, s: 1 }, now(), { reason: false })
    task.s = 1
    task.time = now()
    save(`已重新执行 · ${nextRun.id}`)
    nav('runs', nextRun.id)
  }

  return (
    <div className="paper8">
      <div className="row line8">
        <span style={{ fontWeight: 600, color: '#282e40' }}>{r.id}</span>
        <Badge v={r.state} />
        <div className="space" />
        {r.state === '失败' && (
          <button className="outline" onClick={rerun}>
            <RotateCcw size={14} />
            重新执行
          </button>
        )}
        {r.state === '等待' && (
          <button className="primary" onClick={() => nav('tasks', r.task)}>
            前往任务处理
            <ArrowUpRight size={14} />
          </button>
        )}
        <button className="ref8" onClick={() => nav('tasks', r.task)}>
          {r.task}
          <ArrowUpRight size={14} />
        </button>
      </div>
      <h1>{r.name}</h1>
      <div className="row details8">
        <button onClick={() => nav('hosts', r.host)}>
          <Monitor size={14} />
          {nameOf('hosts', r.host)}
        </button>
        <button onClick={() => nav('agents', r.agent)}>
          <Terminal size={14} />
          {nameOf('agents', r.agent)}
        </button>
        <span>{r.model}</span>
        <span>触发：{r.trigger || '人工启动'}</span>
      </div>
      <div className="row details8">
        <Clock size={14} />
        <span>{r.time} 开始</span>
        <span>总耗时 {totalMs} ms</span>
        <span>{r.nodes.length} 个节点</span>
        {totalTokens > 0 && <span>{totalTokens.toLocaleString()} Tokens</span>}
      </div>
      <div className="tools" style={{ paddingInline: 0 }}>
        <SearchBox placeholder="在节点名称、输入和输出日志中查找" value={q} onChange={setQ} />
        <button className="outline" onClick={() => setAll(!all)}>
          {all ? '收起全部' : '展开全部'}
        </button>
        <button className="outline" onClick={() => setRaw(!raw)}>
          {raw ? '时间线' : 'JSON'}
        </button>
        <button className="outline" aria-label="导出日志" onClick={() => download(`${r.id}.json`, json)}>
          <Download size={14} />
          导出
        </button>
      </div>
      {raw ? (
        <pre className="code8">{JSON.stringify({ ...r, nodes }, null, 2)}</pre>
      ) : (
        nodes.map((n, i) => {
          const hitTerm = Boolean(term && matches(n, term))
          return (
            <details
              className={'node8 ' + (hitTerm ? 'hit' : '')}
              key={`${i}-${n.name}`}
              open={all || Boolean(q) || hitTerm || n.state === '失败' || i === nodes.length - 1}
            >
              <summary>
                <ChevronRight size={15} />
                <b>{n.name}</b>
                {n.kind && <span className="node-kind">{n.kind}</span>}
                <Badge v={n.state} />
                {hitTerm && <span className="hit-tag">命中搜索</span>}
                <span className="space" />
                <time>{n.time}</time>
                <span className="sub">{n.ms} ms</span>
                {n.tokens > 0 && <span className="sub">{n.tokens} tok</span>}
              </summary>
              <div className="code8">
                <b>输入</b>
                <pre>{n.input}</pre>
                <b>输出</b>
                <pre>{n.output}</pre>
              </div>
            </details>
          )
        })
      )}
      {!nodes.length && <p className="sub">未找到匹配的节点日志。</p>}
    </div>
  )
}

function Related({ k, field, id, items }) {
  const [q, setQ] = useState('')
  const [n, setN] = useState(0)
  const source = items || data(k).filter((t) => t[field] === id)
  const list = source.filter((t) => !q || matches(searchable(t), q))
  return (
    <div className="related">
      <div className="row">
        <h3>
          {tabs[k][0]} · {list.length}
        </h3>
        <SearchBox
          value={q}
          onChange={(v) => {
            setQ(v)
            setN(0)
          }}
          placeholder={'搜索' + tabs[k][0]}
        />
      </div>
      {list.slice(n * 5, n * 5 + 5).map((x) => (
        <DirectoryRow k={k} key={x.id} t={x} onClick={() => nav(k, x.id)} />
      ))}
      {!list.length && <p className="sub">暂无匹配记录</p>}
      {list.length > 5 && <Pager count={list.length} size={5} page={n} set={setN} />}
    </div>
  )
}

function Record({ k, t, close }) {
  const [mem, setMem] = useState(t.memory || '')
  useEffect(() => {
    setMem(t.memory || '')
  }, [t.id])
  const h = k === 'hosts' ? t : find('hosts', t.host)
  const rel = (type, field, items) => <Related k={type} field={field} id={t.id} items={items} />
  const linked = (type, rid) => {
    if (!rid) return <span className="sub">未指定</span>
    return (
      <button className="ref8" onClick={() => nav(type, rid)}>
        <Icon k={type} size={14} />
        {nameOf(type, rid)}
        <ArrowUpRight size={13} />
      </button>
    )
  }
  const pair = (key, v) => (
    <div key={key} className="pair">
      <span>{key}</span>
      <div>{v || <span className="sub">未指定</span>}</div>
    </div>
  )

  const agent = find('agents', t.agent)
  const skillUsers = db.staff.filter((e) => e.skills?.some((s) => s.name === t.id))

  return (
    <div className="pad record8">
      <div className="row">
        <button className="outline" onClick={close}>
          <ArrowLeft size={15} />
          返回{tabs[k][0]}
        </button>
        <span className="space" />
        <button className="outline" onClick={() => edit(k, t)}>
          <SquarePen size={15} />
          编辑
        </button>
        {['staff', 'hosts', 'agents', 'mcp', 'skills', 'plans'].includes(k) && (
          <button
            className="outline"
            onClick={() => {
              setArchived(db, tabs[k][0], t, !t.archived, save)
              close()
            }}
          >
            {t.archived ? '恢复' : '归档'}
          </button>
        )}
        {k === 'staff' && (
          <button className="primary" onClick={() => edit('tasks', {}, { k, id: t.id })}>
            <Plus size={15} />
            新建任务
          </button>
        )}
      </div>

      <h1 className="row">
        <Icon k={k} size={23} />
        <span>{t.name}</span>
      </h1>
      <div className="row details8">
        <span>{t.id}</span>
        {statusOf(k, t) && <Badge v={statusOf(k, t)} />}
        {k === 'hosts' && (
          <span className="sub">
            {t.os} ({t.arch}) · {t.zone} · 心跳 {t.heartbeat}
          </span>
        )}
      </div>

      {k === 'staff' && (
        <>
          <section className="gov-card" style={{ margin: '12px 0' }}>
            <div className="row between" style={{ marginBottom: 6 }}>
              <b>员工记忆（memory.md）</b>
              <span className="sub">每次执行都会载入，跨任务保留</span>
            </div>
            <textarea
              aria-label="员工记忆"
              value={mem}
              onChange={(e) => setMem(e.target.value)}
              placeholder={'# 记忆\n\n## 长期约定\n- …\n\n## 待跟进\n- …'}
              style={{ width: '100%', minHeight: 132 }}
            />
            <div className="row end8" style={{ marginTop: 8 }}>
              <button
                className="outline"
                onClick={() => {
                  t.memory = mem
                  appendAudit(db, '账号与令牌', 'employee.memory', '数字员工', t.id, `更新 ${t.name} 的记忆（${mem.length} 字）`)
                  save('记忆已保存')
                }}
              >
                保存记忆
              </button>
            </div>
          </section>
          <p style={{ marginTop: 6 }}>{t.duty}</p>
          {pair('核心负责人', t.supervisor)}
          {pair('业务共创者', t.coCreator)}
          {pair(
            '月度预算',
            `${Math.round(((t.usedTokens || 0) / (t.budgetTokens || 1)) * 100)}%（${(t.usedTokens || 0).toLocaleString()} / ${(t.budgetTokens || 0).toLocaleString()} Tokens）`,
          )}
          {agent && pair('运行电脑', linked('hosts', agent.host))}
          {agent && pair('执行 Agent', linked('agents', agent.id))}
          {pair(
            '工具白名单',
            (t.toolsAllowlist || []).map((a) => `${a.name}${a.hitl ? '（需审批）' : '（只读）'}`).join('、'),
          )}
          {pair(
            '安全红线',
            <ul style={{ margin: 0, paddingLeft: 18 }}>
              {(t.guardrails || []).map((g, i) => (
                <li key={i}>{g}</li>
              ))}
            </ul>,
          )}
          {rel(
            'skills',
            '',
            db.skills.filter((x) => t.skills?.some((y) => x.id === y.name)),
          )}
          {rel('tasks', 'who')}
          {rel('runs', 'who')}
        </>
      )}

      {h && (
        <>
          {k !== 'hosts' && pair('所属电脑', linked('hosts', h.id))}
          {pair('连接状态', <Badge v={h.online ? '在线' : '离线'} />)}
          {pair('操作系统', `${h.os} (${h.arch || 'x86_64'})`)}
          {pair('网络域 / 权限', `${h.zone || '默认网'} · ${h.visibility || '工作区共享'}`)}
          {pair('负责人', h.owner)}
          {pair('工作目录', <code>{h.path}</code>)}
        </>
      )}

      {k === 'hosts' && (
        <>
          <div className="kpi-grid">
            <div className="kpi-card">
              <span>加密隧道</span>
              <strong>{t.e2ee ? 'E2EE 已启用' : '标准连接'}</strong>
            </div>
            <div className="kpi-card">
              <span>并发槽位</span>
              <strong>
                {t.activeSlots || 0} / {t.slots || 2}
              </strong>
            </div>
            <div className="kpi-card">
              <span>守护进程</span>
              <strong>{t.agentVer || 'v1.4.2'}</strong>
            </div>
            <div className="kpi-card">
              <span>接入 Agent</span>
              <strong>{db.agents.filter((a) => a.host === t.id).length}</strong>
            </div>
          </div>
          <div className="row" style={{ flexWrap: 'wrap', marginBottom: 12 }}>
            <button
              className="outline"
              onClick={() => {
                t.online = !t.online
                t.heartbeat = t.online ? '刚刚' : '已断开'
                save(t.online ? '已模拟上线' : '已模拟离线')
              }}
            >
              {t.online ? <WifiOff size={15} /> : <Wifi size={15} />}
              {t.online ? '模拟离线' : '模拟恢复在线'}
            </button>
            <button className="outline" onClick={() => edit('agents', {}, { host: t.id })}>
              <Plus size={15} />
              添加 Agent
            </button>
            <button className="outline" onClick={() => edit('mcp', {}, { host: t.id })}>
              <Plus size={15} />
              添加 MCP
            </button>
            <a className="outline agent-link" href="./agent-preview.html" target="_blank" rel="noreferrer">
              <ExternalLink size={14} />
              打开本机 Agent 控制台
            </a>
          </div>
          {rel('agents', 'host')}
          {rel('mcp', 'host')}
          {rel('runs', 'host')}
        </>
      )}

      {k === 'agents' && (
        <>
          {pair('类型 / 版本', `${t.kind || 'CLI Agent'} · v${t.ver}`)}
          {pair('默认模型', t.model)}
          {pair('启动命令', t.cmd ? <code>{t.cmd}</code> : '')}
          {rel('staff', 'agent')}
          {rel(
            'mcp',
            '',
            db.mcp.filter((x) => x.host === h?.id),
          )}
          {rel(
            'skills',
            '',
            db.skills.filter((x) => db.staff.some((e) => e.agent === t.id && e.skills?.some((s) => s.name === x.id))),
          )}
          {rel('runs', 'agent')}
        </>
      )}

      {k === 'mcp' && (
        <>
          {pair('接入类型', t.kind || '本机守护进程 MCP')}
          {pair('传输方式', t.transport || 'stdio')}
          {pair('命令 / 地址', t.endpoint ? <code>{t.endpoint}</code> : '')}
          {pair(
            '暴露工具',
            <div className="row" style={{ flexWrap: 'wrap', gap: 6 }}>
              {(t.tools || []).map((tool) => {
                const tn = typeof tool === 'string' ? tool : tool.name
                const hitl = typeof tool === 'object' && tool.hitl
                return (
                  <span key={tn} className={'status ' + (hitl ? 's待授权' : 's成功')}>
                    {tn}
                    {hitl ? ' · 需审批' : ' · 只读'}
                  </span>
                )
              })}
            </div>,
          )}
          <div className="row" style={{ margin: '12px 0' }}>
            <button
              className="outline"
              onClick={() => {
                t.health = h?.online ? '在线' : '离线'
                save(`探活完成：${t.name} 当前${t.health}`)
              }}
            >
              <Radio size={15} />
              立即探活
            </button>
          </div>
          {rel(
            'agents',
            '',
            db.agents.filter((x) => x.host === h?.id),
          )}
        </>
      )}

      {k === 'skills' && (
        <>
          <p>{t.desc}</p>
          {pair('版本', t.version)}
          {rel('staff', '', skillUsers)}
          <div className="deliver" style={{ marginTop: 18 }}>
            <div className="row">
              <BookOpen size={16} />
              <b>SKILL.md 规程正文</b>
              <div className="space" />
              <button aria-label="下载技能" onClick={() => download(`${t.id}-SKILL.md`, t.body || '')}>
                <Download size={14} />
              </button>
            </div>
            <Markdown text={t.body || '暂无规程内容'} />
          </div>
        </>
      )}

      {['agents', 'mcp', 'plans'].includes(k) && (
        <div className="row" style={{ marginTop: 14, flexWrap: 'wrap' }}>
          <button
            className="outline"
            onClick={() => {
              t.enabled = !t.enabled
              save(t.enabled ? '已启用' : '已暂停')
            }}
          >
            {t.enabled ? '暂停' : '启用'}
          </button>
          {k === 'plans' && (
            <button
              className="primary"
              disabled={!t.enabled}
              onClick={() => createTask({ ...t, id: undefined, plan: t.id, run: 'now' })}
            >
              <Play size={15} />
              立即试运行
            </button>
          )}
        </div>
      )}

      {k === 'plans' && (
        <>
          <div className="hint8" style={{ borderRadius: 9, margin: '14px 0' }}>
            本计划按规则重复创建独立任务。每次触发结果都会保留在下方「已生成任务」列表中。
          </div>
          {pair('触发规则', t.cron ? `${describeCron(t.cron)}（cron：${t.cron}，上海时间）` : `${t.freq} ${t.at}（上海时间）`)}
          {pair('下次执行', t.nextRun || '待调度计算')}
          {pair('所属项目', linked('projects', t.project))}
          {pair('执行员工', linked('staff', t.who))}
          {pair('任务模板要求', t.body)}
          {rel('tasks', 'plan')}
        </>
      )}
    </div>
  )
}

function EnrollHostModal({ close }) {
  const ref = useRef()
  const [os, setOs] = useState('linux')
  const [zone, setZone] = useState('研发网')
  const [visibility, setVisibility] = useState('工作区共享')
  const [slots, setSlots] = useState(4)
  const [code] = useState(() => 'uw-enr-' + Math.random().toString(36).slice(2, 10))
  const cmd =
    os === 'win'
      ? `irm https://hub.xinghe.internal/agent/install.ps1 | iex; uniworker-agent enroll --token ${code} --zone "${zone}" --slots ${slots}`
      : `curl -fsSL https://hub.xinghe.internal/agent/install.sh | sh && uniworker-agent enroll --token ${code} --zone "${zone}" --slots ${slots}`

  useEffect(() => {
    ref.current?.showModal()
  }, [])

  const simulateOnline = () => {
    const id = 'PC-' + String(db.hosts.length + 1).padStart(2, '0')
    const host = {
      id,
      name: os === 'win' ? `办公电脑-${db.hosts.length + 1}` : `开发机-${db.hosts.length + 1}`,
      os: os === 'win' ? 'Windows 11' : 'Ubuntu 24.04',
      arch: 'x86_64',
      zone,
      visibility,
      owner: '林知夏',
      path: os === 'win' ? 'D:/uniworker-work' : '/home/dev/uniworker',
      slots: Number(slots) || 2,
      activeSlots: 0,
      e2ee: true,
      agentVer: 'v1.4.2',
      heartbeat: '刚刚',
      online: true,
    }
    db.hosts.unshift(host)
    save(`新电脑 ${host.name} 已完成 E2EE 配对上线`)
    close()
    nav('hosts', host.id)
  }

  return (
    <dialog className="editor8" ref={ref} onCancel={close}>
      <div className="row between" style={{ marginBottom: 12 }}>
        <h2>接入电脑（出站 E2EE 守护进程）</h2>
        <button aria-label="关闭" type="button" onClick={close}>
          <X />
        </button>
      </div>
      <p className="sub">
        在目标电脑运行以下一次性配对命令。守护进程主动出站建立 Ed25519 + AES-GCM 加密隧道，无需开放公网端口。
      </p>
      <div className="seg8" style={{ margin: '12px 0' }}>
        <button className={os === 'linux' ? 'chosen' : ''} onClick={() => setOs('linux')}>
          Linux / macOS / WSL
        </button>
        <button className={os === 'win' ? 'chosen' : ''} onClick={() => setOs('win')}>
          Windows PowerShell
        </button>
      </div>
      <div className="fields">
        <label>
          网络域
          <select value={zone} onChange={(e) => setZone(e.target.value)}>
            {['研发网', '数据内网', '预发隔离区', '办公网'].map((z) => (
              <option key={z}>{z}</option>
            ))}
          </select>
        </label>
        <label>
          可见范围
          <select value={visibility} onChange={(e) => setVisibility(e.target.value)}>
            {['工作区共享', '指定成员', '仅自己'].map((v) => (
              <option key={v}>{v}</option>
            ))}
          </select>
        </label>
        <label>
          最大并发槽位
          <input type="number" min="1" max="16" value={slots} onChange={(e) => setSlots(e.target.value)} />
        </label>
      </div>
      <div className="code8 enroll-code">
        <pre>{cmd}</pre>
        <button
          type="button"
          className="outline"
          onClick={() => copyText(cmd).then((ok) => notify(ok ? '已复制配对命令' : '请手动复制上方命令'))}
        >
          <Copy size={14} />
          复制命令
        </button>
      </div>
      <div className="row end8">
        <button type="button" onClick={close}>
          取消
        </button>
        <button type="button" className="primary" onClick={simulateOnline}>
          模拟新电脑完成配对上线
        </button>
      </div>
    </dialog>
  )
}

function createTask(v) {
  const t = {
    id: 'UW-' + (129 + db.tasks.length - 110),
    name: v.name,
    body: v.body,
    project: v.project,
    who: v.who,
    priority: v.priority || '普通',
    plan: v.plan || '',
    due: v.due || '',
    s: 0,
    time: now(),
    rev: 0,
    versions: [],
    events: [],
    text: '',
    draft: '',
  }
  db.tasks.unshift(t)
  if (v.run === 'now') {
    const a = find('agents', staffById(t.who)?.agent)
    const h = a ? find('hosts', a.host) : null
    if (h?.online && a?.enabled) {
      t.s = 1
      start(db, t)
    } else {
      t.events.push({ by: '系统', time: now(), body: '执行电脑离线或 Agent 已暂停，已保留为待启动任务。' })
    }
  }
  save(t.plan ? `定时计划已生成任务 ${t.id}` : `已创建任务 ${t.id}`)
  nav('tasks', t.id)
}

function Multi({ label, options, values, set }) {
  const [q, setQ] = useState('')
  const [limit, setLimit] = useState(8)
  const list = options.filter((o) => !q || matches([o.id, o.name], q))
  return (
    <details className="picker">
      <summary>
        {label} · 已选 {values.length}
      </summary>
      <SearchBox placeholder={'搜索' + label} value={q} onChange={setQ} />
      {list.slice(0, limit).map((o) => (
        <label key={o.id}>
          <input
            type="checkbox"
            checked={values.includes(o.id)}
            onChange={() => set(values.includes(o.id) ? values.filter((x) => x !== o.id) : [...values, o.id])}
          />
          <span>{o.name}</span>
          <small className="sub">{o.id}</small>
        </label>
      ))}
      {list.length > limit && (
        <button type="button" onClick={() => setLimit(limit + 12)}>
          加载更多（剩余 {list.length - limit}）
        </button>
      )}
    </details>
  )
}

function PlanSchedule({ t }) {
  const [freq, setFreq] = useState(t.freq && t.freq !== '自定义' ? t.freq : '每天')
  const [at, setAt] = useState(t.at || '09:00')
  const [custom, setCustom] = useState(t.freq === '自定义')
  const [cron, setCron] = useState(t.cron || presetCron(t.freq, t.at))
  const expr = custom ? cron : presetCron(freq, at)
  const err = validateCron(expr)
  const next = err ? null : nextRun(expr)
  return (
    <>
      <label>
        执行频率
        <select name="freq" value={freq} disabled={custom} onChange={(e) => setFreq(e.target.value)}>
          {['每天', '工作日', '每周一', '每周五', '每月 1 日'].map((f) => (
            <option key={f}>{f}</option>
          ))}
        </select>
      </label>
      <label>
        上海时间
        <input name="at" type="time" value={at} disabled={custom} onChange={(e) => setAt(e.target.value)} />
      </label>
      <label style={{ gridColumn: '1 / -1' }}>
        cron 表达式（分 时 日 月 周）
        <div className="row" style={{ gap: 6 }}>
          <input
            name="cron"
            value={expr}
            onChange={(e) => {
              setCustom(true)
              setCron(e.target.value)
            }}
            placeholder="0 9 * * 1-5"
          />
          {custom && (
            <button type="button" className="outline" onClick={() => setCustom(false)}>
              回到频率选择
            </button>
          )}
        </div>
      </label>
      <div className="sub" style={{ gridColumn: '1 / -1' }}>
        {err ? `表达式有误：${err}` : `${describeCron(expr)} · 下次运行 ${next ? fmtDateTime(next) : '一年内没有匹配时间'}（上海时间）`}
      </div>
    </>
  )
}

function RepoField({ values, set }) {
  const [draft, setDraft] = useState('')
  const add = () => {
    const v = draft.trim()
    if (v && !values.includes(v)) set([...values, v])
    setDraft('')
  }
  return (
    <label>
      代码仓库（选填，可多个）
      <div className="row" style={{ gap: 6 }}>
        <input
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter') {
              e.preventDefault()
              add()
            }
          }}
          placeholder="git.xinghe.internal/growth/analytics-sql"
        />
        <button type="button" className="outline" onClick={add}>
          添加
        </button>
      </div>
      {!!values.length && (
        <div className="row" style={{ gap: 6, flexWrap: 'wrap', marginTop: 6 }}>
          {values.map((r) => (
            <span key={r} className="node-kind">
              {r}
              <button type="button" aria-label={`移除 ${r}`} onClick={() => set(values.filter((x) => x !== r))} style={{ marginLeft: 4, padding: '0 2px' }}>
                ×
              </button>
            </span>
          ))}
        </div>
      )}
    </label>
  )
}

function Editor({ kind: k, obj: t, extra = {}, switchKind, close }) {
  const ref = useRef()
  const [members, setMembers] = useState(t.members || [])
  const [resources, setResources] = useState(t.resources || t.skills?.map((s) => s.name) || [])
  const [repos, setRepos] = useState(t.repos || (t.repo ? [t.repo] : []))
  const plan = k === 'plans'
  const task = k === 'tasks'
  const project = k === 'projects'
  const staff = k === 'staff'
  const host = k === 'hosts'
  const agent = k === 'agents'
  const mcp = k === 'mcp'
  const skill = k === 'skills'
  const chat = k === 'chats'

  const active = (list) => (list || []).filter((x) => !x.archived)

  const label = {
    tasks: '任务',
    plans: '定时计划',
    projects: '项目',
    staff: '数字员工',
    hosts: '电脑',
    agents: 'Agent',
    mcp: 'MCP 服务',
    skills: '技能',
    chats: '私聊',
  }[k]

  const field = (n, l, def = '', type = 'text', required = true) => (
    <label>
      {l}
      {Array.isArray(type) ? (
        <select name={n} defaultValue={t[n] ?? def}>
          {type.map((x) => (
            <option key={x.id || x} value={x.id || x}>
              {x.name || x}
              {x.host ? ' · ' + nameOf('hosts', x.host) : ''}
            </option>
          ))}
        </select>
      ) : type === 'area' ? (
        <textarea name={n} required={required} defaultValue={t[n] ?? def} />
      ) : (
        <input
          name={n}
          required={required}
          type={type}
          pattern={type === 'text' && required ? '.*\\S.*' : undefined}
          defaultValue={t[n] ?? def}
        />
      )}
    </label>
  )

  const submit = (e) => {
    e.preventDefault()
    const v = Object.fromEntries(new FormData(e.target))
    for (const n in v) v[n] = String(v[n]).trim()
    if ((task || plan) && !v.body) return notify('请填写工作要求与验收标准')
    if (project && !v.goal) return notify('请填写项目目标')
    if (staff && !v.duty) return notify('请填写岗位职责')
    if (plan) {
      if (!v.freq) {
        v.freq = '自定义'
        v.at = ''
      }
      v.cron = v.cron || presetCron(v.freq, v.at)
      const err = validateCron(v.cron)
      if (err) return notify(`cron 表达式有误：${err}`)
      const next = nextRun(v.cron)
      v.nextRun = next ? fmtDateTime(next) : '待调度计算'
    }

    if (task && !t.id) {
      createTask(v)
      return
    }
    if (chat) {
      const id = 'CH-' + (101 + db.chats.length)
      const c = {
        id,
        who: v.who,
        title: v.name,
        updated: now().slice(0, 5),
        messages: [
          {
            role: 'assistant',
            time: now().slice(0, 5),
            text: `你好，我是 ${nameOf('staff', v.who)}。可以直接告诉我你的问题，探索确认后再转为任务派工。`,
          },
        ],
      }
      db.chats.unshift(c)
      save('已新建私聊')
      nav('chats', c.id)
      return
    }
    if (project) Object.assign(v, { repos, resources, members, color: t.color ?? db.projects.length % 6, planChat: t.planChat || [] })
    if (staff) {
      Object.assign(v, {
        skills: resources.map((x) => ({ name: x, ver: find('skills', x)?.version || 'v1.0' })),
        toolsAllowlist: t.toolsAllowlist || [],
        guardrails: t.guardrails || [],
        icon: t.icon || 'spark',
        status: t.status || '试运行',
        activeRevisionVer: t.activeRevisionVer || 'v1.0',
        budgetTokens: t.budgetTokens || 2000000,
        usedTokens: t.usedTokens || 0,
      })
    }
    if (mcp) {
      v.tools = v.tools
        .split(/[,，]/)
        .map((x) => x.trim())
        .filter(Boolean)
        .map((tn) => ({ name: tn, hitl: /restart|delete|update|send|write|export/i.test(tn) }))
      v.health = find('hosts', v.host)?.online ? '在线' : '离线'
    }
    if (host) {
      v.online = v.online === '在线'
      v.slots = Number(v.slots) || 2
    }
    if (skill) {
      const slug = v.name.toLowerCase().replace(/[^a-z0-9\u4e00-\u9fa5_-]+/g, '-')
      if (t.id) {
        Object.assign(t, { name: v.name, desc: v.desc, version: v.version, body: v.body })
        save('已保存技能')
        close()
      } else {
        const sObj = { id: slug || 'skill-' + db.skills.length, name: v.name, desc: v.desc, version: v.version || 'v1.0', body: v.body }
        db.skills.unshift(sObj)
        save('已创建技能')
        nav('skills', sObj.id)
      }
      return
    }

    if (t.id) {
      if (task) {
        t.original ??= t.who
        t.events.push({ by: '林知夏', body: `更新要求并指派给 ${staffById(v.who)?.name || v.who}`, time: now() })
      }
      Object.assign(t, v)
      save('已保存')
      close()
    } else {
      const prefix = { plans: 'PLAN-', projects: 'PR-', agents: 'AG-', hosts: 'PC-', mcp: 'MCP-', staff: 'SE-' }[k]
      v.id = prefix + (db[k].length + (plan ? 1 : 201))
      if (staff) v.badge = v.id
      if (plan || agent || mcp) v.enabled = true
      db[k].unshift(v)
      save(`已创建${label}`)
      nav(k, v.id)
    }
  }

  useEffect(() => {
    ref.current?.showModal()
  }, [])

  return (
    <dialog className="editor8" ref={ref} onCancel={close}>
      <form onSubmit={submit}>
        <div className="row between" style={{ marginBottom: 8 }}>
          <h2>
            {t.id ? '编辑' : agent || mcp ? '添加' : '新建'}
            {label}
          </h2>
          <button aria-label="关闭" type="button" onClick={close}>
            <X />
          </button>
        </div>

        {(task || plan) && !t.id && (
          <div className="relation-tip">
            {task ? (
              <>
                <b>单次具体工作建任务</b>；如果是每天/每周重复执行的规则，请{' '}
                <button type="button" className="link-inline" onClick={() => switchKind('plans')}>
                  改为新建定时计划
                </button>
              </>
            ) : (
              <>
                <b>定时计划</b>每次触发都会新建一条独立任务；如果只是安排一次工作，请{' '}
                <button type="button" className="link-inline" onClick={() => switchKind('tasks')}>
                  改为新建任务
                </button>
              </>
            )}
          </div>
        )}

        {field('name', task ? '任务标题' : chat ? '对话主题' : skill ? '技能名称' : `${label}名称`)}

        {chat && field('who', '选择数字员工', extra.k === 'staff' ? extra.id : active(db.staff)[0].id, active(db.staff))}

        {project && (
          <>
            {field('goal', '项目目标与验收标准', '', 'area')}
            <div className="fields">
              {field('owner', '项目负责人', '林知夏', ['林知夏', '赵敏', '林工', '陈曦', '张明'])}
              {field('lead', '主管 Agent', 'SE-001', active(db.staff))}
              {field('privacy', '可见范围', '仅成员可见', ['仅成员可见', '工作区可见'])}
              {field('status', '项目状态', '进行中', ['计划中', '进行中', '暂停', '已完成'])}
              {field('due', '截止日期（选填，留空为长期项目）', '', 'date', false)}
              <RepoField values={repos} set={setRepos} />
            </div>
            <Multi
              label="成员"
              values={members}
              set={setMembers}
              options={['林知夏', '赵敏', '林工', '陈曦', '张明'].map((id) => ({ id, name: id }))}
            />
            <Multi
              label="绑定资源（电脑 / Agent / MCP / 技能）"
              values={resources}
              set={setResources}
              options={[
                ...active(db.hosts).map((x) => ({ id: x.id, name: `电脑 · ${x.name}` })),
                ...active(db.agents).map((a) => ({ id: a.id, name: `Agent · ${a.name} (${nameOf('hosts', a.host)})` })),
                ...active(db.mcp).map((m) => ({ id: m.id, name: `MCP · ${m.name}` })),
                ...active(db.skills).map((s) => ({ id: s.id, name: `技能 · ${s.name}` })),
              ]}
            />
          </>
        )}

        {(task || plan) && (
          <>
            {field('body', '工作要求与验收标准', '', 'area')}
            <div className="fields">
              {field('project', '所属项目', extra.k === 'projects' ? extra.id : active(db.projects)[0].id, active(db.projects))}
              {field(
                'who',
                '数字员工',
                extra.k === 'staff' ? extra.id : extra.k === 'projects' ? find('projects', extra.id)?.lead : active(db.staff)[0].id,
                db.staff,
              )}
              {plan ? (
                <PlanSchedule t={t} />
              ) : (
                <>
                  {field('priority', '优先级', '普通', ['低', '普通', '高', '紧急'])}
                  {field('due', '截止日期', '', 'date', false)}
                </>
              )}
            </div>
            {task &&
              !t.id &&
              field('run', '执行方式', 'later', [
                { id: 'later', name: '仅分配，稍后启动' },
                { id: 'now', name: '创建并立即执行' },
              ])}
          </>
        )}

        {host && (
          <div className="fields">
            {field('owner', '负责人', '林知夏')}
            {field('zone', '网络域', '研发网', ['研发网', '数据内网', '预发隔离区', '办公网'])}
            {field('os', '操作系统', 'Ubuntu 24.04', ['Ubuntu 24.04', 'macOS 15', 'Debian 12', 'Windows 11', ...(t.os ? [t.os] : [])])}
            {field('slots', '并发槽位', 4, 'number')}
            {field('path', '工作目录')}
            {field('online', '连接状态', t.online ? '在线' : '离线', ['在线', '离线'])}
          </div>
        )}

        {(agent || mcp) && field('host', '所属电脑', extra.host || active(db.hosts)[0].id, active(db.hosts))}
        {agent && (
          <div className="fields">
            {field('kind', 'Agent 类型', 'CLI Agent', ['CLI Agent', '内置工作流'])}
            {field('model', '默认模型')}
            {field('ver', '版本')}
            {field('cmd', '启动命令', '', 'text', false)}
          </div>
        )}
        {mcp && (
          <>
            <div className="fields">
              {field('kind', '接入类型', '本机守护进程 MCP', ['本机守护进程 MCP', '外部 HTTP MCP'])}
              {field('transport', '传输方式', 'stdio · ~/.uniworker/mcp.d/', ['stdio · ~/.uniworker/mcp.d/', 'Streamable HTTP'])}
            </div>
            {field('endpoint', '启动命令 / 服务地址', '', 'text', false)}
            <label>
              工具清单（逗号分隔）
              <input name="tools" required defaultValue={formatTools(t.tools).join(', ')} />
            </label>
          </>
        )}

        {skill && (
          <>
            {field('version', '版本号', 'v1.0')}
            {field('desc', '适用场景简述')}
            {field('body', 'SKILL.md 规程正文（支持 Markdown）', '## 核心规程\n\n## 安全红线\n', 'area')}
          </>
        )}

        {staff && (
          <>
            {field('duty', '岗位职责', '', 'area')}
            <div className="fields">
              {field('supervisor', '核心负责人', '林知夏')}
              {field('category', '岗位分类', '研发提效', ['研发提效', '交付运维', '商务法务', '职能支持'])}
            </div>
            {field('agent', '执行 Agent', active(db.agents)[0].id, active(db.agents))}
            <Multi label="装备技能" options={active(db.skills)} values={resources} set={setResources} />
          </>
        )}

        <div className="row end8">
          <button type="button" onClick={close}>
            取消
          </button>
          <button type="submit" className="primary">
            {t.id ? '保存更改' : `创建${label}`}
          </button>
        </div>
      </form>
    </dialog>
  )
}

createRoot(document.querySelector('#root')).render(<App />)
