import { useState, useRef } from 'react'
import {
  Search,
  Plus,
  X,
  Play,
  Radio,
  SquarePen,
  ArrowLeft,
  ArrowUpRight,
  ChevronRight,
  ChevronLeft,
  ChevronDown,
  Terminal,
  Blocks,
  BookOpen,
  Download,
  Lock,
  Fingerprint,
  TriangleAlert,
  ShieldCheck,
  ArrowUp,
  ArrowDown,
  Link2,
  Monitor,
  Activity,
} from 'lucide-react'
import Markdown from '../src/components/MarkdownContent'
import { RoleIcon } from '../src/lib/ui'
import { appendAudit, states, setArchived } from './model'
import {
  SPECS,
  NAME_LABEL,
  COLL,
  ROUTE,
  identityOf,
  toolPath,
  callName,
  resolveRef,
  duplicateGroups,
  fingerprint,
  skillParts,
} from './identity'
import { IdentityCard, CopyBtn } from './identity-ui'

const palette = ['#5965cc', '#2572ce', '#ba6b2c', '#13856d', '#ad4f7a', '#6a533c']

const matches = (v, q) =>
  q
    .trim()
    .toLowerCase()
    .split(/\s+/)
    .filter(Boolean)
    .every((w) => JSON.stringify(v).toLowerCase().includes(w))

const vnum = (v) =>
  String(v || '0')
    .replace(/^v/i, '')
    .split(/[.-]/)
    .map((n) => parseInt(n, 10) || 0)
const cmpVer = (a, b) => {
  const x = vnum(a),
    y = vnum(b)
  for (let i = 0; i < Math.max(x.length, y.length); i++) {
    const d = (x[i] || 0) - (y[i] || 0)
    if (d) return d
  }
  return 0
}

const toolsOf = (m) => (m.tools || []).map((t) => (typeof t === 'string' ? { name: t, hitl: false } : { name: t.name, hitl: !!t.hitl }))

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

const SearchBox = ({ value, onChange, placeholder, label }) => (
  <div className="query">
    <Search size={15} />
    <input type="search" aria-label={label || placeholder} placeholder={placeholder} value={value} onChange={(e) => onChange(e.target.value)} />
  </div>
)

function Empty({ title, action, onAction }) {
  return (
    <div className="blank">
      <Search size={24} />
      <h3>{title}</h3>
      {action && (
        <button className="outline" onClick={onAction}>
          {action}
        </button>
      )}
    </div>
  )
}

/* ==================================================================================
   Agent —— 「运行时 × 电脑」矩阵 + 右侧抽屉
   ================================================================================== */
export function AgentsView({ db, initialId, save, notify, nav, edit }) {
  const [q, setQ] = useState('')
  const [view, setView] = useState('matrix')
  const [stat, setStat] = useState('all')
  const [open, setOpen] = useState(initialId || '')
  const [page, setPage] = useState(0)
  const [sort, setSort] = useState({ k: 'name', dir: 1 })
  const [dense, setDense] = useState(true)
  const [showArchived, setShowArchived] = useState(false)

  const hostOf = (a) => db.hosts.find((h) => h.id === a.host)
  const latestBy = {}
  db.agents.forEach((a) => {
    if (!latestBy[a.name] || cmpVer(a.ver, latestBy[a.name]) > 0) latestBy[a.name] = a.ver
  })
  const drift = (a) => cmpVer(a.ver, latestBy[a.name]) < 0
  const running = (a) => a.enabled && !!hostOf(a)?.online
  const employeesOf = (a) => db.staff.filter((e) => e.agent === a.id)

  const base = db.agents.filter((a) => (showArchived || !a.archived) && (!q || matches([a, hostOf(a)?.name, employeesOf(a).map((e) => e.name)], q)))
  const counts = {
    all: base.length,
    run: base.filter(running).length,
    off: base.filter((a) => !running(a)).length,
    drift: base.filter(drift).length,
  }
  const list = base.filter((a) => (stat === 'all' ? true : stat === 'run' ? running(a) : stat === 'off' ? !running(a) : drift(a)))
  const withInstance = db.hosts.filter((h) => list.some((a) => a.host === h.id))
  const hostCols = dense ? withInstance : db.hosts
  const hiddenHosts = db.hosts.length - hostCols.length

  const types = [...new Set(db.agents.map((a) => a.name))].filter((t) => list.some((a) => a.name === t))
  const cur = db.agents.find((a) => a.id === open)

  const sorted = [...list].sort((a, b) => {
    const get = (x) => (sort.k === 'host' ? hostOf(x)?.name || '' : sort.k === 'ver' ? vnum(x.ver).join('.').padStart(12, '0') : x.name + x.handle)
    return get(a) < get(b) ? -sort.dir : get(a) > get(b) ? sort.dir : 0
  })
  const rows = sorted.slice(page * 10, page * 10 + 10)
  const sortBtn = (k, label) => (
    <button className="th-sort" onClick={() => setSort({ k, dir: sort.k === k ? -sort.dir : 1 })}>
      {label}
      {sort.k === k && (sort.dir > 0 ? <ArrowUp size={12} /> : <ArrowDown size={12} />)}
    </button>
  )

  const dotCls = (a) => (!a.enabled ? 'paused' : !hostOf(a)?.online ? 'off' : drift(a) ? 'drift' : 'on')
  const testCall = (a) => {
    appendAudit(db, '电脑与 MCP', 'agent.test', 'Agent', a.id, `联调测试 ${a.name}（${hostOf(a)?.name}）通过，响应 420 ms`)
    save(running(a) ? `${a.name} 联调正常 · 响应 420 ms` : `${a.name} 当前不可用：${!a.enabled ? '已暂停' : '电脑离线'}`)
  }

  return (
    <div className="res-page">
      <div className="tools">
        <SearchBox value={q} onChange={(v) => { setQ(v); setPage(0) }} placeholder="搜索 Agent、电脑、模型或服务的员工…" />
        <div className="chips8" style={{ padding: 0, border: 0 }}>
          {[
            ['all', '全部'],
            ['run', '可用'],
            ['off', '暂停/离线'],
            ['drift', '版本落后'],
          ].map(([k, l]) => (
            <button key={k} className={stat === k ? 'on' : ''} onClick={() => { setStat(k); setPage(0) }}>
              {l}
              <span>{counts[k]}</span>
            </button>
          ))}
        </div>
        <div className="space" />
        <button className={'outline ' + (showArchived ? 'on' : '')} onClick={() => setShowArchived(!showArchived)}>
          已归档
        </button>
        {view === 'matrix' && (
          <button className={'outline ' + (dense ? 'on' : '')} onClick={() => setDense(!dense)} title="隐藏一台实例都没有的电脑列">
            只看有实例的电脑
            <span className="sub">
              {hostCols.length}/{db.hosts.length}
            </span>
          </button>
        )}
        <div className="seg8" role="tablist" aria-label="Agent 视图">
          <button className={view === 'matrix' ? 'chosen' : ''} onClick={() => setView('matrix')}>
            运行时矩阵
          </button>
          <button className={view === 'table' ? 'chosen' : ''} onClick={() => setView('table')}>
            表格
          </button>
        </div>
      </div>

      <div className="res-scroll">
        {!list.length ? (
          <Empty title="没有匹配的 Agent" action="清除筛选" onAction={() => { setQ(''); setStat('all') }} />
        ) : view === 'matrix' ? (
          <>
            <p className="matrix-tip">
              一行是一种运行时，一列是一台电脑。格子里的每个色块是一个<b>实例</b>——同类 Agent 装在不同电脑上名字一样，靠「电脑 + handle」定位。点色块看详情。
              {hiddenHosts > 0 && `已隐藏 ${hiddenHosts} 台没有实例的电脑。`}
            </p>
            <div className={'matrix-wrap' + (hostCols.length > 8 ? ' many' : '')}>
              <table className="agent-matrix">
                <thead>
                  <tr>
                    <th className="corner">运行时</th>
                    {hostCols.map((h) => (
                      <th key={h.id}>
                        <button className="host-col" onClick={() => nav('hosts', h.id)} title={`${h.name} · ${h.id}`}>
                          <span className={'dot ' + (h.online ? 'ok' : 'bad')} />
                          <b>{h.name}</b>
                          <small>{String(h.os || '').split(' ')[0]}</small>
                        </button>
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {types.map((t) => {
                    const all = db.agents.filter((a) => a.name === t)
                    return (
                      <tr key={t}>
                        <th className="row-head" scope="row">
                          <span className="rt-ico">
                            <Terminal size={15} />
                          </span>
                          <div>
                            <b>{t}</b>
                            <small>
                              {all.length} 个实例 · 最新 v{latestBy[t]}
                            </small>
                          </div>
                        </th>
                        {hostCols.map((h) => {
                          const cell = list.filter((a) => a.name === t && a.host === h.id)
                          return (
                            <td key={h.id}>
                              {cell.length ? (
                                <div className="cell-stack">
                                  {cell.map((a) => (
                                    <button
                                      key={a.id}
                                      className={'inst ' + dotCls(a) + (open === a.id ? ' sel' : '')}
                                      onClick={() => setOpen(a.id)}
                                      title={`${a.id} · ${a.handle}`}
                                    >
                                      <i />
                                      <span>v{a.ver}</span>
                                      {cell.length > 1 && <em>{a.handle}</em>}
                                    </button>
                                  ))}
                                </div>
                              ) : (
                                <span className="cell-empty">—</span>
                              )}
                            </td>
                          )
                        })}
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            </div>
            <div className="legend8">
              <span><i className="on" />可用</span>
              <span><i className="drift" />版本落后</span>
              <span><i className="paused" />已暂停</span>
              <span><i className="off" />电脑离线</span>
            </div>
          </>
        ) : (
          <>
            <div className="table-wrap">
              <table className="gtable">
                <thead>
                  <tr>
                    <th>{sortBtn('name', 'Agent')}</th>
                    <th>{sortBtn('host', '所在电脑')}</th>
                    <th>{sortBtn('ver', '版本')}</th>
                    <th>默认模型</th>
                    <th>服务的员工</th>
                    <th>状态</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((a) => (
                    <tr key={a.id} className="click-row" onClick={() => setOpen(a.id)}>
                      <td>
                        <b>{a.name}</b>
                        <div className="sub mono-sm">
                          {a.id} · {a.handle}
                        </div>
                      </td>
                      <td>{hostOf(a)?.name}</td>
                      <td>
                        v{a.ver}
                        {drift(a) && <span className="drift-tag">落后</span>}
                      </td>
                      <td className="sub">{a.model}</td>
                      <td className="sub">{employeesOf(a).map((e) => e.name).join('、') || '—'}</td>
                      <td>
                        <span className={'status ' + (running(a) ? 's已启用' : !a.enabled ? 's已暂停' : 's离线')}>
                          {running(a) ? '可用' : !a.enabled ? '已暂停' : '电脑离线'}
                        </span>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <Pager count={sorted.length} size={10} page={page} set={setPage} />
          </>
        )}
      </div>

      {cur && (
        <>
          <div className="drawer-shade" onClick={() => setOpen('')} />
          <aside className="drawer" aria-label="Agent 详情">
            <header className="drawer-hd">
              <div className="row" style={{ gap: 10, minWidth: 0 }}>
                <span className="rt-ico lg">
                  <Terminal size={18} />
                </span>
                <div style={{ minWidth: 0 }}>
                  <b className="cut" style={{ display: 'block', fontSize: 16 }}>
                    {cur.name}
                  </b>
                  <span className="sub">
                    {cur.handle} · {hostOf(cur)?.name}
                  </span>
                </div>
              </div>
              <button aria-label="关闭详情" onClick={() => setOpen('')}>
                <X size={16} />
              </button>
            </header>
            <div className="drawer-body">
              <div className="row" style={{ gap: 6, flexWrap: 'wrap' }}>
                <span className={'status ' + (running(cur) ? 's已启用' : !cur.enabled ? 's已暂停' : 's离线')}>
                  {running(cur) ? '可用' : !cur.enabled ? '已暂停' : '电脑离线'}
                </span>
                <span className="node-kind">{cur.kind || 'CLI Agent'}</span>
                {drift(cur) && (
                  <span className="drift-tag big">
                    <TriangleAlert size={12} />
                    落后最新 v{latestBy[cur.name]}
                  </span>
                )}
              </div>

              <div className="row" style={{ gap: 6, flexWrap: 'wrap', margin: '12px 0' }}>
                <button className="outline" onClick={() => testCall(cur)}>
                  <Play size={13} />
                  测试调用
                </button>
                <button
                  className="outline"
                  onClick={() => {
                    cur.enabled = !cur.enabled
                    appendAudit(db, '电脑与 MCP', 'agent.toggle', 'Agent', cur.id, `${cur.enabled ? '启用' : '暂停'} ${cur.name}（${hostOf(cur)?.name}）`)
                    save(cur.enabled ? '已启用' : '已暂停')
                  }}
                >
                  {cur.enabled ? '暂停' : '启用'}
                </button>
                <button className="outline" onClick={() => edit('agents', cur)}>
                  <SquarePen size={13} />
                  编辑
                </button>
                <button className="outline" onClick={() => nav('hosts', cur.host)}>
                  <Monitor size={13} />
                  在电脑中查看
                </button>
                <button
                  className="outline"
                  onClick={() => {
                    setArchived(db, 'Agent', cur, !cur.archived, save)
                    setOpen('')
                  }}
                >
                  {cur.archived ? '恢复' : '归档'}
                </button>
              </div>

              <IdentityCard db={db} type="agent" obj={cur} notify={notify} />

              <h4 className="d-h">运行配置</h4>
              <div className="kv-mini wide">
                <span>版本</span>
                <span>v{cur.ver}</span>
                <span>默认模型</span>
                <span>{cur.model}</span>
                <span>启动命令</span>
                <code>{cur.cmd || '—'}</code>
                {cur.note && (
                  <>
                    <span>备注</span>
                    <span>{cur.note}</span>
                  </>
                )}
              </div>

              <h4 className="d-h">服务的数字员工（{employeesOf(cur).length}）</h4>
              <div className="row" style={{ gap: 6, flexWrap: 'wrap' }}>
                {employeesOf(cur).map((e) => (
                  <button key={e.id} className="mini-btn" onClick={() => nav('staff', e.id)}>
                    {e.name}
                    <ArrowUpRight size={12} />
                  </button>
                ))}
                {!employeesOf(cur).length && <span className="sub">暂无员工使用这个实例</span>}
              </div>

              <h4 className="d-h">同类实例（{db.agents.filter((a) => a.name === cur.name).length}）</h4>
              {db.agents
                .filter((a) => a.name === cur.name)
                .map((a) => (
                  <button key={a.id} className={'peer-row ' + (a.id === cur.id ? 'cur' : '')} onClick={() => setOpen(a.id)}>
                    <i className={'dot ' + (dotCls(a) === 'on' ? 'ok' : dotCls(a) === 'drift' ? 'warn' : 'bad')} />
                    <span className="cut">
                      {hostOf(a)?.name} · {a.handle}
                    </span>
                    <span className="sub">v{a.ver}</span>
                  </button>
                ))}

              <h4 className="d-h">最近执行</h4>
              {db.runs
                .filter((r) => r.agent === cur.id)
                .slice(0, 5)
                .map((r) => (
                  <button key={r.id} className="peer-row" onClick={() => nav('runs', r.id)}>
                    <Activity size={13} color="#5661c9" />
                    <span className="cut">{r.name}</span>
                    <span className={'status s' + r.state}>{r.state}</span>
                  </button>
                ))}
              {!db.runs.some((r) => r.agent === cur.id) && <span className="sub">暂无执行记录</span>}
            </div>
          </aside>
        </>
      )}
    </div>
  )
}

/* ==================================================================================
   MCP —— 左侧筛选面板 + 可展开的服务行 + 全局工具表
   ================================================================================== */
export function McpView({ db, initialId, save, notify, nav, edit }) {
  const [q, setQ] = useState('')
  const [tab, setTab] = useState('services')
  const [fType, setFType] = useState('')
  const [fHealth, setFHealth] = useState('')
  const [fRisk, setFRisk] = useState('')
  const [fHost, setFHost] = useState('')
  const [open, setOpen] = useState(initialId || '')
  const [toolQ, setToolQ] = useState('')
  const [page, setPage] = useState(0)
  const [showArchived, setShowArchived] = useState(false)

  const hostOf = (m) => db.hosts.find((h) => h.id === m.host)
  const hostColor = (h) => palette[Math.max(0, db.hosts.indexOf(h)) % 6]
  const health = (m) => (!m.enabled ? '已停用' : !hostOf(m)?.online ? '离线' : m.health === '离线' ? '离线' : '在线')
  const risky = (m) => toolsOf(m).some((t) => t.hitl)
  const nameDup = (m) => db.mcp.filter((x) => x.name.toLowerCase() === m.name.toLowerCase()).length
  const reach = (m) => db.staff.filter((e) => db.agents.find((a) => a.id === e.agent)?.host === m.host)

  const base = db.mcp.filter((m) => {
    if (!showArchived && m.archived) return false
    if (fType && m.kind !== fType) return false
    if (fHealth && health(m) !== fHealth) return false
    if (fRisk === 'hitl' && !risky(m)) return false
    if (fRisk === 'ro' && risky(m)) return false
    if (fHost && m.host !== fHost) return false
    return true
  })
  const services = base.filter((m) => !q || matches([m, hostOf(m)?.name, toolsOf(m).map((t) => t.name)], q))
  const allTools = base
    .flatMap((m) => toolsOf(m).map((t) => ({ ...t, mcp: m })))
    .filter((t) => !q || matches([t.name, t.mcp.name, hostOf(t.mcp)?.name], q))
    .sort((a, b) => Number(b.hitl) - Number(a.hitl) || a.name.localeCompare(b.name))

  const clearAll = () => {
    setFType('')
    setFHealth('')
    setFRisk('')
    setFHost('')
    setQ('')
  }
  const hasFilter = fType || fHealth || fRisk || fHost || q

  const setTool = (m, name, hitl) => {
    m.tools = toolsOf(m).map((t) => (t.name === name ? { ...t, hitl } : t))
    appendAudit(db, '电脑与 MCP', 'mcp.tool.policy', 'MCP 工具', m.id, `${hostOf(m)?.name} / ${m.handle} / ${name} 设为${hitl ? '需人工审批' : '只读直通'}`, hitl ? '普通' : '关注')
    save(`${name}：${hitl ? '调用前需人工审批' : '改为直接调用（只读）'}`)
  }
  const policyOf = (m) => (m.policy ||= { readOnlySql: /sql|postgres|mysql/i.test(m.name), redactPii: true, requireHitl: false })

  const takenCall = new Set()

  const openRow = (m) => {
    const o = open === m.id
    const tools = toolsOf(m).filter((t) => !toolQ || t.name.toLowerCase().includes(toolQ.toLowerCase()))
    const pol = policyOf(m)
    const hit = toolsOf(m).filter((t) => t.hitl).length
    const total = toolsOf(m).length
    const dup = nameDup(m)
    const h = hostOf(m)
    return (
      <div key={m.id} className={'mcp-row ' + (o ? 'open' : '')} id={'mcp-' + m.id}>
        <button className="mcp-head" aria-expanded={o} onClick={() => { setOpen(o ? '' : m.id); setToolQ('') }}>
          <ChevronDown size={16} className="chev" />
          <span className="rt-ico mcp">
            <Blocks size={15} />
          </span>
          <div className="mcp-title">
            <b>{m.name}</b>
            <code>{m.handle}</code>
          </div>
          {dup > 1 && <span className="dup-badge" title="工作区里还有同名 MCP，靠所在电脑区分">同名 ×{dup}</span>}
          <span className="host-chip" style={{ '--hc': hostColor(h) }}>
            <i />
            {h?.name || m.host}
          </span>
          <span className="node-kind hide-sm">{m.kind === '外部 HTTP MCP' ? 'HTTP' : 'stdio'}</span>
          <span className="risk-bar" title={`${total - hit} 只读 · ${hit} 需审批`}>
            <i className="ro" style={{ flex: total - hit || 0.0001 }} />
            <i className="hitl" style={{ flex: hit || 0.0001 }} />
          </span>
          <span className="sub nowrap">
            {total} 工具{hit ? ` · ${hit} 需审批` : ''}
          </span>
          <span className={'status s' + (health(m) === '在线' ? '在线' : health(m) === '已停用' ? '已暂停' : '离线')}>{health(m)}</span>
        </button>
        {o && (
          <div className="mcp-body">
            <div className="mcp-cols">
              <div>
                <IdentityCard db={db} type="mcp" obj={m} notify={notify} compact />
                <div className="kv-mini wide" style={{ marginTop: 10 }}>
                  <span>接入方式</span>
                  <span>{m.kind}</span>
                  <span>传输</span>
                  <span>{m.transport}</span>
                  <span>命令 / 地址</span>
                  <code>{m.endpoint}</code>
                  <span>可触达员工</span>
                  <span>{reach(m).length} 位（其执行 Agent 与本 MCP 在同一台电脑）</span>
                </div>
              </div>
              <div>
                <h4 className="d-h" style={{ marginTop: 0 }}>
                  本地安全策略
                </h4>
                {[
                  ['readOnlySql', 'SQL 只读 AST 拦截', '禁止 DROP / DELETE / UPDATE'],
                  ['redactPii', 'PII 敏感信息脱敏', '手机号、身份证、密钥、连接串'],
                  ['requireHitl', '整体调用前需审批', '对该服务所有工具生效'],
                ].map(([key, t, d]) => (
                  <div className="switch-row" key={key}>
                    <div>
                      <b>{t}</b>
                      <div className="sub">{d}</div>
                    </div>
                    <button
                      role="switch"
                      aria-checked={!!pol[key]}
                      className={'sw8 ' + (pol[key] ? 'on' : '')}
                      onClick={() => {
                        pol[key] = !pol[key]
                        appendAudit(db, '电脑与 MCP', 'mcp.policy', 'MCP 服务', m.id, `${m.name}（${h?.name}）${t}${pol[key] ? '开启' : '关闭'}`, '关注')
                        save(`${t}：${pol[key] ? '已开启' : '已关闭'}`)
                      }}
                    >
                      <i />
                    </button>
                  </div>
                ))}
                <div className="row" style={{ gap: 6, marginTop: 12, flexWrap: 'wrap' }}>
                  <button
                    className="outline"
                    onClick={() => {
                      m.health = h?.online && m.enabled ? '在线' : '离线'
                      save(`探活 ${m.name}（${h?.name}）：${health(m)}`)
                    }}
                  >
                    <Radio size={13} />
                    探活
                  </button>
                  <button
                    className="outline"
                    onClick={() => {
                      m.enabled = !m.enabled
                      appendAudit(db, '电脑与 MCP', 'mcp.toggle', 'MCP 服务', m.id, `${m.enabled ? '启用' : '停用'} ${m.name}（${h?.name}）`)
                      save(m.enabled ? '已启用' : '已停用')
                    }}
                  >
                    {m.enabled ? '停用' : '启用'}
                  </button>
                  <button className="outline" onClick={() => edit('mcp', m)}>
                    <SquarePen size={13} />
                    编辑
                  </button>
                  <button className="outline" onClick={() => nav('hosts', m.host)}>
                    <Monitor size={13} />
                    所在电脑
                  </button>
                  <button className="outline" onClick={() => setArchived(db, 'MCP 服务', m, !m.archived, save)}>
                    {m.archived ? '恢复' : '归档'}
                  </button>
                </div>
              </div>
            </div>

            <div className="row between" style={{ margin: '16px 0 8px' }}>
              <h4 className="d-h" style={{ margin: 0 }}>
                暴露的工具（{total}）
              </h4>
              <SearchBox value={toolQ} onChange={setToolQ} placeholder="搜索工具名" label={`在 ${m.name} 中搜索工具`} />
            </div>
            <div className="table-wrap">
              <table className="gtable tight">
                <thead>
                  <tr>
                    <th>工具</th>
                    <th>调用前需审批</th>
                    <th>模型看到的函数名</th>
                    <th />
                  </tr>
                </thead>
                <tbody>
                  {tools.map((t) => {
                    const fn = callName(db, m, t.name, takenCall)
                    return (
                      <tr key={t.name}>
                        <td>
                          <code>{t.name}</code>
                        </td>
                        <td>
                          <button
                            role="switch"
                            aria-checked={t.hitl}
                            aria-label={`${t.name} 需审批`}
                            className={'sw8 ' + (t.hitl ? 'on warn' : '')}
                            onClick={() => setTool(m, t.name, !t.hitl)}
                          >
                            <i />
                          </button>
                          <span className={'risk-tag ' + (t.hitl ? 'r关注' : 'r普通')} style={{ marginLeft: 8 }}>
                            {t.hitl ? '需审批' : '只读'}
                          </span>
                        </td>
                        <td>
                          <code className="sub">{fn}</code>
                        </td>
                        <td style={{ textAlign: 'right' }}>
                          <CopyBtn text={toolPath(db, m, t.name)} label="工具定位符" notify={notify} />
                        </td>
                      </tr>
                    )
                  })}
                  {!tools.length && (
                    <tr>
                      <td colSpan={4} className="sub" style={{ textAlign: 'center', padding: 18 }}>
                        没有匹配的工具
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
          </div>
        )}
      </div>
    )
  }

  const hostFacets = db.hosts.map((h) => ({ h, n: db.mcp.filter((m) => m.host === h.id).length })).filter((x) => x.n)
  const toolRows = allTools.slice(page * 12, page * 12 + 12)

  return (
    <div className="res-page">
      <section className="mcp-main">
        <div className="tools">
          <SearchBox value={q} onChange={(v) => { setQ(v); setPage(0) }} placeholder={tab === 'services' ? '搜索 MCP、电脑或工具名…' : '在所有 MCP 的工具里搜索…'} />
          <div className="seg8" role="tablist" aria-label="MCP 视图">
            <button className={tab === 'services' ? 'chosen' : ''} onClick={() => setTab('services')}>
              服务 {services.length}
            </button>
            <button className={tab === 'tools' ? 'chosen' : ''} onClick={() => setTab('tools')}>
              全部工具 {allTools.length}
            </button>
          </div>
          <div className="space" />
          <button className={'outline ' + (showArchived ? 'on' : '')} onClick={() => setShowArchived(!showArchived)}>
            已归档
          </button>
          <select aria-label="接入类型" value={fType} onChange={(e) => { setFType(e.target.value); setPage(0) }}>
            <option value="">全部类型</option>
            {['本机守护进程 MCP', '外部 HTTP MCP'].map((v) => (
              <option key={v} value={v}>
                {v.replace(' MCP', '')}
              </option>
            ))}
          </select>
          <select aria-label="状态" value={fHealth} onChange={(e) => { setFHealth(e.target.value); setPage(0) }}>
            <option value="">全部状态</option>
            {['在线', '离线', '已停用'].map((v) => (
              <option key={v} value={v}>
                {v}
              </option>
            ))}
          </select>
          <select aria-label="风险" value={fRisk} onChange={(e) => { setFRisk(e.target.value); setPage(0) }}>
            <option value="">全部风险</option>
            <option value="hitl">含需审批工具</option>
            <option value="ro">全部只读</option>
          </select>
          <select aria-label="所在电脑" value={fHost} onChange={(e) => { setFHost(e.target.value); setPage(0) }}>
            <option value="">全部电脑</option>
            {hostFacets.map(({ h, n }) => (
              <option key={h.id} value={h.id}>
                {h.name}（{n}）
              </option>
            ))}
          </select>
          {hasFilter && (
            <button className="outline" onClick={clearAll}>
              清除筛选
            </button>
          )}
        </div>
        <div className="res-scroll">
          {tab === 'services' ? (
            services.length ? (
              <div className="mcp-list">{services.map(openRow)}</div>
            ) : (
              <Empty title="没有匹配的 MCP 服务" action="清除筛选" onAction={clearAll} />
            )
          ) : allTools.length ? (
            <>
              <div className="table-wrap">
                <table className="gtable">
                  <thead>
                    <tr>
                      <th>工具</th>
                      <th>所属 MCP · 电脑</th>
                      <th>风险</th>
                      <th>模型看到的函数名</th>
                      <th>可触达员工</th>
                    </tr>
                  </thead>
                  <tbody>
                    {toolRows.map((t) => (
                      <tr
                        key={t.mcp.id + t.name}
                        className="click-row"
                        onClick={() => {
                          setTab('services')
                          setOpen(t.mcp.id)
                          setToolQ(t.name)
                          setTimeout(() => document.getElementById('mcp-' + t.mcp.id)?.scrollIntoView({ block: 'start' }), 30)
                        }}
                      >
                        <td>
                          <code>{t.name}</code>
                        </td>
                        <td>
                          <b>{t.mcp.name}</b>
                          <span className="host-chip sm" style={{ '--hc': hostColor(hostOf(t.mcp)) }}>
                            <i />
                            {hostOf(t.mcp)?.name}
                          </span>
                        </td>
                        <td>
                          <span className={'risk-tag ' + (t.hitl ? 'r关注' : 'r普通')}>{t.hitl ? '需审批' : '只读'}</span>
                        </td>
                        <td>
                          <code className="sub">{callName(db, t.mcp, t.name, new Set())}</code>
                        </td>
                        <td className="sub">{reach(t.mcp).length} 位</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
              <Pager count={allTools.length} size={12} page={page} set={setPage} />
            </>
          ) : (
            <Empty title="没有匹配的工具" action="清除筛选" onAction={clearAll} />
          )}
        </div>
      </section>
    </div>
  )
}

/* ==================================================================================
   技能 —— 技能库卡片 + 带目录与标识栏的文档阅读页
   ================================================================================== */
const NS_LABEL = { builtin: '内置', import: '导入', workspace: '工作区' }

function versionsOf(sk) {
  if (sk.versions?.length) return sk.versions
  const m = String(sk.version).match(/^v?(\d+)\.(\d+)/)
  const out = [{ v: sk.version, fp: fingerprint(sk.body), when: '当前', cur: true }]
  if (m)
    for (let i = 1; i <= 2; i++) {
      const mn = +m[2] - i
      if (mn >= 0) out.push({ v: `v${m[1]}.${mn}`, fp: fingerprint(sk.body + '#' + mn), when: `${i * 3} 周前` })
    }
  return out
}

export function SkillsView({ db, initialId, save, notify, nav, edit }) {
  const [q, setQ] = useState('')
  const [ns, setNs] = useState('all')
  const [cat, setCat] = useState('')
  const [sort, setSort] = useState('users')
  const [page, setPage] = useState(0)
  const [open, setOpen] = useState(initialId || '')
  const [info, setInfo] = useState(false)
  const [showArchived, setShowArchived] = useState(false)
  const docRef = useRef()

  const usersOf = (s) => db.staff.filter((e) => e.skills?.some((x) => x.name === s.id))
  const catOf = (s) => usersOf(s)[0]?.category || '未分配'
  const nsOf = (s) => skillParts(s).ns
  const dupCount = (s) => db.skills.filter((x) => x.name === s.name).length

  const base = db.skills.filter((s) => (showArchived || !s.archived) && (!cat || catOf(s) === cat) && (!q || matches([s.name, s.desc, s.body, s.id, usersOf(s).map((e) => e.name)], q)))
  const counts = { all: base.length, builtin: base.filter((s) => nsOf(s) === 'builtin').length, import: base.filter((s) => nsOf(s) === 'import').length, workspace: base.filter((s) => nsOf(s) === 'workspace').length }
  const list = base
    .filter((s) => ns === 'all' || nsOf(s) === ns)
    .sort((a, b) => (sort === 'users' ? usersOf(b).length - usersOf(a).length || a.name.localeCompare(b.name) : sort === 'ver' ? cmpVer(b.version, a.version) : a.name.localeCompare(b.name)))
  const rows = list.slice(page * 12, page * 12 + 12)
  const cats = [...new Set(db.skills.map(catOf))]
  const cur = db.skills.find((s) => s.id === open)

  if (cur) {
    const p = skillParts(cur)
    const id = identityOf(db, 'skill', cur)
    const heads = (cur.body || '')
      .split('\n')
      .map((l) => l.match(/^(#{1,3})\s+(.*)/))
      .filter(Boolean)
      .map((m) => ({ lvl: m[1].length, text: m[2] }))
    const jump = (i) =>
      docRef.current?.querySelectorAll('h1,h2,h3')[i]?.scrollIntoView({
        behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth',
        block: 'start',
      })
    const same = db.skills.filter((s) => s.name === cur.name && s.id !== cur.id)
    const vers = versionsOf(cur)
    return (
      <div className="skill-reader-wrap">
        <div className="reader-bar">
          <button
            className="outline"
            onClick={() => {
              setOpen('')
              setInfo(false)
            }}
          >
            <ArrowLeft size={15} />
            返回技能库
          </button>
          <div className="space" />
          <button className="outline" onClick={() => setInfo(true)}>
            <Fingerprint size={14} />
            标识与版本
          </button>
          <button className="outline" onClick={() => setArchived(db, '技能', cur, !cur.archived, save)}>
            {cur.archived ? '恢复' : '归档'}
          </button>
          <button className="outline" onClick={() => edit('skills', cur)}>
            <SquarePen size={14} />
            编辑（保存为新版本）
          </button>
          <button
            className="outline"
            onClick={() => {
              const a = document.createElement('a')
              a.href = URL.createObjectURL(new Blob([cur.body || ''], { type: 'text/markdown;charset=utf-8' }))
              a.download = `${p.handle}-${cur.version}.SKILL.md`
              a.click()
            }}
          >
            <Download size={14} />
            下载
          </button>
        </div>
        <div className="skill-reader">
          <nav className="toc" aria-label="文档目录">
            <h5>目录</h5>
            {heads.map((h, i) => (
              <button key={i} className={'lvl' + h.lvl} onClick={() => jump(i)}>
                {h.text}
              </button>
            ))}
            {!heads.length && <span className="sub">无标题</span>}
          </nav>
          <article className="skill-doc" ref={docRef}>
            <div className="row" style={{ gap: 8, flexWrap: 'wrap', marginBottom: 4 }}>
              <span className={'ns-tag ' + p.ns}>{NS_LABEL[p.ns]}</span>
              <span className="ver-chip">{cur.version}</span>
              <span className="sub">SKILL.md</span>
            </div>
            <p className="doc-desc">{cur.desc}</p>
            <Markdown text={cur.body || '暂无规程内容'} />
          </article>
          {info && (
            <>
              <div className="drawer-shade" onClick={() => setInfo(false)} />
              <aside className="drawer" aria-label="标识与版本">
                <header className="drawer-hd">
                  <b>标识与版本</b>
                  <button aria-label="关闭标识与版本" onClick={() => setInfo(false)}>
                    <X size={16} />
                  </button>
                </header>
                <div className="drawer-body">
                  <IdentityCard db={db} type="skill" obj={cur} notify={notify} />
                  <section className="rail-card">
                    <h5>
                      <Lock size={13} />
                      版本（已发布不可变）
                    </h5>
                    {vers.map((v) => (
                      <div key={v.v} className={'ver-row ' + (v.cur ? 'cur' : '')}>
                        <b>{v.v}</b>
                        <code>{v.fp.slice(0, 10)}</code>
                        <span className="sub">{v.when}</span>
                      </div>
                    ))}
                    <p className="sub" style={{ margin: '6px 0 0' }}>
                      指纹相同的内容重复导入会自动去重；改内容必然产生新版本。
                    </p>
                  </section>
                  <section className="rail-card">
                    <h5>使用的数字员工（{usersOf(cur).length}）</h5>
                    {usersOf(cur).map((e) => (
                      <button key={e.id} className="peer-row" onClick={() => nav('staff', e.id)}>
                        <span className="who" style={{ '--c': palette[db.staff.indexOf(e) % 6] }}>
                          <RoleIcon name={e.icon} />
                        </span>
                        <span className="cut">{e.name}</span>
                        <span className="sub">{e.id}</span>
                      </button>
                    ))}
                    {!usersOf(cur).length && <span className="sub">暂无员工装备此技能</span>}
                  </section>
                  {same.length > 0 && (
                    <section className="rail-card warn">
                      <h5>
                        <TriangleAlert size={13} />
                        还有同名技能
                      </h5>
                      {same.map((s) => (
                        <button
                          key={s.id}
                          className="peer-row"
                          onClick={() => {
                            setOpen(s.id)
                            setInfo(false)
                          }}
                        >
                          <span className={'ns-tag ' + nsOf(s)}>{NS_LABEL[nsOf(s)]}</span>
                          <span className="cut">{s.name}</span>
                          <span className="sub">{s.version}</span>
                        </button>
                      ))}
                      <p className="sub" style={{ margin: '6px 0 0' }}>
                        展示名相同但命名空间不同，引用时必须写成 <code>{id.pathForm.replace(/^uw:\/\/hz-01\//, '')}</code>。
                      </p>
                    </section>
                  )}
                </div>
              </aside>
            </>
          )}
        </div>
      </div>
    )
  }

  return (
    <div className="res-page">
      <div className="tools">
        <SearchBox value={q} onChange={(v) => { setQ(v); setPage(0) }} placeholder="搜索技能名、说明、正文或使用的员工…" />
        <div className="chips8" style={{ padding: 0, border: 0 }}>
          {[
            ['all', '全部'],
            ['builtin', '内置'],
            ['import', '导入'],
            ['workspace', '工作区'],
          ].map(([k, l]) => (
            <button key={k} className={ns === k ? 'on' : ''} onClick={() => { setNs(k); setPage(0) }}>
              {l}
              <span>{counts[k]}</span>
            </button>
          ))}
        </div>
        <select aria-label="岗位分类" value={cat} onChange={(e) => { setCat(e.target.value); setPage(0) }}>
          <option value="">全部岗位分类</option>
          {cats.map((c) => (
            <option key={c}>{c}</option>
          ))}
        </select>
        <select aria-label="排序" value={sort} onChange={(e) => setSort(e.target.value)}>
          <option value="users">按使用员工数</option>
          <option value="name">按名称</option>
          <option value="ver">按版本</option>
        </select>
        <div className="space" />
        <button className={'outline ' + (showArchived ? 'on' : '')} onClick={() => setShowArchived(!showArchived)}>
          已归档
        </button>
      </div>
      <div className="res-scroll">
        {rows.length ? (
          <>
            <div className="skill-grid">
              {rows.map((s) => {
                const us = usersOf(s)
                const p = skillParts(s)
                return (
                  <button key={s.id} className="skill-card" onClick={() => setOpen(s.id)}>
                    <div className="row between" style={{ width: '100%' }}>
                      <span className={'ns-tag ' + p.ns}>{NS_LABEL[p.ns]}</span>
                      <span className="ver-chip">{s.version}</span>
                    </div>
                    <b className="sk-name">{p.handle}</b>
                    <p className="sk-desc">{s.desc}</p>
                    <div className="sk-foot">
                      <span className="avatars">
                        {us.slice(0, 4).map((e) => (
                          <span key={e.id} className="who" style={{ '--c': palette[db.staff.indexOf(e) % 6] }} title={e.name}>
                            <RoleIcon name={e.icon} />
                          </span>
                        ))}
                        {us.length > 4 && <em>+{us.length - 4}</em>}
                      </span>
                      <span className="sub">{us.length ? `${us.length} 位员工` : '未被使用'}</span>
                      {dupCount(s) > 1 && <span className="dup-badge">同名 ×{dupCount(s)}</span>}
                    </div>
                  </button>
                )
              })}
            </div>
            <Pager count={list.length} size={12} page={page} set={setPage} />
          </>
        ) : (
          <Empty title="没有匹配的技能" action="清除筛选" onAction={() => { setQ(''); setNs('all'); setCat('') }} />
        )}
      </div>
    </div>
  )
}

/* ==================================================================================
   资源标识 —— 定位符解析器 · 命名规则矩阵 · 重名体检
   ================================================================================== */
export function IdentityView({ db, nav, notify }) {
  const [input, setInput] = useState('')

  const hit = input.trim() ? resolveRef(db, input) : null
  const host = db.hosts[0]
  const agent = db.agents[0]
  const secondAgent = db.agents.find((a) => a !== agent && a.host !== agent?.host) || db.agents[1]
  const mcp = db.mcp[0]
  const tool = mcp && toolsOf(mcp)[0]
  const samples = [
    host && ['uid', identityOf(db, 'host', host).uid],
    agent && ['ID 定位符', identityOf(db, 'agent', agent).idForm],
    secondAgent && ['路径定位符', identityOf(db, 'agent', secondAgent).pathForm],
    mcp && ['短码', mcp.id],
    mcp && tool && ['工具定位符', toolPath(db, mcp, tool.name)],
    ['不存在的 uid', '0193f6a2-7c1e-7b3a-9d41-5e8f0a2b6c17'],
  ].filter(Boolean)
  const groups = duplicateGroups(db)
  const ok = groups.filter((g) => g.verdict === 'ok').length
  const needs = groups.filter((g) => g.verdict === 'needs-handle')
  const bad = groups.filter((g) => g.verdict === 'violation')

  const openHit = () => {
    if (!hit || hit.gone) return
    nav(ROUTE[hit.type === 'tool' ? 'mcp' : hit.type], hit.obj.id)
  }

  return (
    <div className="pad gov-pad idv">
      <h1 style={{ margin: '0 0 4px' }}>资源标识与命名规则</h1>
      <p className="sub" style={{ margin: '0 0 14px' }}>
        电脑、数字员工、Agent、MCP、技能都可能重名。系统不靠名字找人：每个资源有不可变的 <b>uid</b>、人能读的 <b>编号</b> 和作用域内唯一的 <b>handle</b>，名字只负责显示。
      </p>

      <div className="laws">
        {[
          ['1', '引用只存 uid', '授权、审计、执行记录、外键都存 uid（和当时的名称快照）。改名、迁移电脑都不会断。'],
          ['2', '名字只用来显示', '能不能重名按资源类型定；重名时靠 handle 和“电脑 / 名称”区分，不靠运气。'],
          ['3', '标识永不复用', '删除或归档后 uid 与编号不回收，handle 留墓碑 90 天，旧链接仍能解析到“已删除”。'],
        ].map(([n, t, d]) => (
          <div key={n} className="law">
            <span>{n}</span>
            <div>
              <b>{t}</b>
              <p>{d}</p>
            </div>
          </div>
        ))}
      </div>

      <section className="gov-card" style={{ marginTop: 14 }}>
        <b className="row" style={{ gap: 6, marginBottom: 8 }}>
          <Fingerprint size={16} color="#5661c9" />
          定位符解析器
        </b>
        <div className="row" style={{ gap: 8, flexWrap: 'wrap' }}>
          <div className="query" style={{ maxWidth: 'none', flex: 1, minWidth: 260 }}>
            <Search size={15} />
            <input
              type="search"
              aria-label="粘贴 uid、定位符或编号"
              placeholder="粘贴 uid、uw:… 定位符、uw://… 路径或 PC-01 / AG-113 这样的编号"
              value={input}
              onChange={(e) => setInput(e.target.value)}
            />
          </div>
        </div>
        <div className="row" style={{ gap: 6, flexWrap: 'wrap', margin: '8px 0' }}>
          <span className="sub">试一试：</span>
          {samples.map(([l, v]) => (
            <button key={l} className="mini-btn" onClick={() => setInput(v)}>
              {l}
            </button>
          ))}
        </div>
        {hit && (
          <div className={'resolve-card ' + (hit.gone ? 'gone' : 'ok')}>
            {hit.gone ? (
              <>
                <b>未找到该资源</b>
                <p className="sub" style={{ margin: '4px 0 0' }}>
                  可能已被删除（uid 不会被复用，所以不会误指向别的资源），或不属于当前工作区。
                </p>
              </>
            ) : (
              <>
                <div className="row between">
                  <div>
                    <b>
                      {SPECS[hit.type]?.label} · {hit.tool || hit.obj.name}
                    </b>
                    <span className="sub" style={{ marginLeft: 8 }}>
                      通过「{hit.via}」解析
                    </span>
                  </div>
                  <button className="primary" onClick={openHit}>
                    打开
                    <ArrowUpRight size={13} />
                  </button>
                </div>
                <div className="idc-row" style={{ marginTop: 8 }}>
                  <span className="idc-k">uid</span>
                  <code className="idc-v">{identityOf(db, hit.type === 'tool' ? 'mcp' : hit.type, hit.obj).uid}</code>
                </div>
                <div className="idc-row">
                  <span className="idc-k">路径</span>
                  <code className="idc-v">{hit.tool ? toolPath(db, hit.obj, hit.tool) : identityOf(db, hit.type, hit.obj).pathForm}</code>
                </div>
              </>
            )}
          </div>
        )}
      </section>

      <section className="gov-card" style={{ marginTop: 14 }}>
        <b style={{ display: 'block', marginBottom: 8 }}>命名与标识规则（哪些能重名，哪些不能）</b>
        <div className="table-wrap">
          <table className="gtable">
            <thead>
              <tr>
                <th>资源</th>
                <th>展示名</th>
                <th>名称范围</th>
                <th>handle 唯一范围</th>
                <th>编号</th>
                <th>额外硬约束</th>
              </tr>
            </thead>
            <tbody>
              {Object.entries(SPECS).map(([t, s]) => (
                <tr key={t}>
                  <td>
                    <b>{s.label}</b>
                  </td>
                  <td>
                    <span className={'rule-pill ' + s.name}>{NAME_LABEL[s.name]}</span>
                  </td>
                  <td className="sub nowrap">{s.nameScope}</td>
                  <td className="sub">{s.handleScope}</td>
                  <td>{s.prefix ? <code>{s.prefix}-</code> : <span className="sub">—</span>}</td>
                  <td className="sub" style={{ minWidth: 260 }}>
                    {s.hard}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>

      <section className="gov-card" style={{ marginTop: 14 }}>
          <div className="row between" style={{ marginBottom: 8 }}>
            <b>当前数据重名体检</b>
            <span className="sub">
              {groups.length} 组同名 · 合规 {ok} · 需用 handle 区分 {needs.length} · 违规 {bad.length}
            </span>
          </div>
          {groups.map((g) => (
            <div key={g.type + g.name} className={'dup-group ' + g.verdict}>
              <div className="row between">
                <b>
                  {SPECS[g.type].label} · {g.name} <em>×{g.items.length}</em>
                </b>
                <span className={'rule-pill ' + (g.verdict === 'ok' ? 'free' : g.verdict === 'violation' ? 'unique' : 'warn')}>
                  {g.verdict === 'ok' ? '作用域不同，无冲突' : g.verdict === 'violation' ? '违反唯一规则' : '同作用域重名，需靠 handle 区分'}
                </span>
              </div>
              <div className="row" style={{ gap: 6, flexWrap: 'wrap', marginTop: 6 }}>
                {g.items.map((o) => (
                  <button key={o.id} className="mini-btn" onClick={() => nav(ROUTE[g.type], o.id)}>
                    {o.id}
                    {o.host ? ` · ${db.hosts.find((h) => h.id === o.host)?.name}` : ''}
                    {g.scoped && o.handle ? ` · ${o.handle}` : ''}
                  </button>
                ))}
              </div>
            </div>
          ))}
          {!groups.length && <span className="sub">没有同名资源。</span>}
      </section>
    </div>
  )
}
