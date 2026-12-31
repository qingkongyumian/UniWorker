import { useState } from 'react'
import {
  Search,
  Plus,
  Monitor,
  Terminal,
  Blocks,
  Activity,
  Radio,
  SquarePen,
  Wifi,
  WifiOff,
  ExternalLink,
  Copy,
  ChevronRight,
  ChevronLeft,
  ArrowUpRight,
  ShieldCheck,
  LayoutGrid,
  Columns2,
} from 'lucide-react'
import { appendAudit, setArchived } from './model'

function matches(v, q) {
  return q
    .trim()
    .toLowerCase()
    .split(/\s+/)
    .filter(Boolean)
    .every((w) => JSON.stringify(v).toLowerCase().includes(w))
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

function osStyle(os = '') {
  const s = os.toLowerCase()
  if (s.includes('mac')) return { bg: '#eef2ff', color: '#4338ca', tag: 'macOS' }
  if (s.includes('win')) return { bg: '#e6f2ff', color: '#1d4ed8', tag: 'Win' }
  if (s.includes('debian')) return { bg: '#fdecef', color: '#be123c', tag: 'Debian' }
  return { bg: '#e6f6f0', color: '#0f766e', tag: 'Linux' }
}

function toolInfo(t) {
  if (typeof t === 'string') return { name: t, hitl: false }
  return { name: t.name, hitl: Boolean(t.hitl) }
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

export function HostsConsole({ db, initialId, save, notify, nav, edit }) {
  const [viewMode, setViewMode] = useState('split')
  const [q, setQ] = useState('')
  const [onlineFilter, setOnlineFilter] = useState('all')
  const [zone, setZone] = useState('')
  const [selectedId, setSelectedId] = useState(initialId || db.hosts[0]?.id || '')
  const [mobileReading, setMobileReading] = useState(Boolean(initialId))
  const [subTab, setSubTab] = useState('overview')
  const [agentQ, setAgentQ] = useState('')
  const [mcpQ, setMcpQ] = useState('')
  const [runQ, setRunQ] = useState('')
  const [runState, setRunState] = useState('')
  const [runPage, setRunPage] = useState(0)
  const [showArchived, setShowArchived] = useState(false)

  const zones = [...new Set(db.hosts.map((h) => h.zone).filter(Boolean))]
  const onlineCount = db.hosts.filter((h) => h.online).length
  const offlineCount = db.hosts.length - onlineCount

  const filteredHosts = db.hosts.filter((h) => {
    if (!showArchived && h.archived) return false
    if (onlineFilter === 'online' && !h.online) return false
    if (onlineFilter === 'offline' && h.online) return false
    if (zone && h.zone !== zone) return false
    if (q) {
      const hAgents = db.agents.filter((a) => a.host === h.id).map((a) => a.name)
      const hMcps = db.mcp.filter((m) => m.host === h.id).map((m) => m.name)
      if (!matches([h, hAgents, hMcps], q)) return false
    }
    return true
  })

  const cur =
    filteredHosts.find((h) => h.id === selectedId) ||
    db.hosts.find((h) => h.id === selectedId && !q && onlineFilter === 'all' && !zone) ||
    filteredHosts[0]

  const pickHost = (id) => {
    setSelectedId(id)
    setMobileReading(true)
    setRunPage(0)
  }

  const probeHost = (h) => {
    const hMcps = db.mcp.filter((m) => m.host === h.id)
    hMcps.forEach((m) => {
      m.health = h.online && m.enabled ? '在线' : h.online ? '已停用' : '离线'
    })
    h.heartbeat = h.online ? '刚刚' : h.heartbeat
    const okCnt = hMcps.filter((m) => m.health === '在线').length
    appendAudit(db, '电脑与 MCP', 'runner.mcp.probe', '电脑', h.id, `探活「${h.name}」：${okCnt}/${hMcps.length} 个 MCP 在线`)
    save(h.online ? `「${h.name}」探活完成：${okCnt}/${hMcps.length} 个 MCP 在线` : `「${h.name}」当前离线，请检查本机守护进程`)
  }

  const toggleOnline = (h) => {
    h.online = !h.online
    h.heartbeat = h.online ? '刚刚' : '已断开'
    appendAudit(db, '电脑与 MCP', 'runner.status.toggle', '电脑', h.id, `${h.name} 模拟${h.online ? '恢复在线' : '离线'}`)
    save(h.online ? `「${h.name}」已恢复在线` : `「${h.name}」已模拟离线`)
  }

  const renderSlotMeter = (h) => {
    const used = h.activeSlots || 0
    const total = h.slots || 2
    const pct = Math.min(100, Math.round((used / total) * 100))
    return (
      <div className="slot-meter" title={`并发槽位 ${used}/${total}`}>
        <div className="slot-track">
          <div className="slot-fill" style={{ width: pct + '%', background: h.online ? '#5661c9' : '#a0a7b8' }} />
        </div>
        <span>
          槽位 {used}/{total}
        </span>
      </div>
    )
  }

  const hostAgents = cur ? db.agents.filter((a) => a.host === cur.id) : []
  const hostMcps = cur ? db.mcp.filter((m) => m.host === cur.id) : []
  const hostRuns = cur ? db.runs.filter((r) => r.host === cur.id) : []
  const toolTotal = hostMcps.reduce((n, m) => n + (m.tools?.length || 0), 0)

  const filteredAgents = hostAgents.filter((a) => !agentQ || matches(a, agentQ))
  const filteredMcps = hostMcps.filter((m) => !mcpQ || matches(m, mcpQ))
  const filteredRuns = hostRuns.filter((r) => (!runState || r.state === runState) && (!runQ || matches(r, runQ)))
  const runRows = filteredRuns.slice(runPage * 6, runPage * 6 + 6)

  const renderAgentCards = (items) => {
    if (!items.length) return <div className="res-empty">暂无匹配的 Agent</div>
    return (
      <div className="res-grid">
        {items.map((a) => {
          const users = db.staff.filter((s) => s.agent === a.id)
          return (
            <div key={a.id} className="res-card" onClick={() => nav('agents', a.id)} role="button" tabIndex={0} onKeyDown={(e) => e.key === 'Enter' && nav('agents', a.id)}>
              <div className="row between">
                <div className="row" style={{ gap: 8 }}>
                  <span className="res-ico ag">
                    <Terminal size={15} />
                  </span>
                  <div>
                    <b>{a.name}</b>
                    <div className="sub">
                      {a.kind || 'CLI Agent'} · v{a.ver}
                    </div>
                  </div>
                </div>
                <span className={'status ' + (a.enabled ? 's已启用' : 's离线')}>{a.enabled ? '已启用' : '已暂停'}</span>
              </div>
              <div className="res-meta">
                <span>模型：<b>{a.model}</b></span>
                {a.cmd && <code>{a.cmd}</code>}
              </div>
              {users.length > 0 && (
                <div className="row" style={{ gap: 5, flexWrap: 'wrap', marginTop: 6 }}>
                  <span className="sub">服务员工：</span>
                  {users.map((u) => (
                    <button
                      key={u.id}
                      type="button"
                      className="mini-btn"
                      onClick={(e) => {
                        e.stopPropagation()
                        nav('staff', u.id)
                      }}
                    >
                      {u.name}
                    </button>
                  ))}
                </div>
              )}
              <div className="res-foot" onClick={(e) => e.stopPropagation()}>
                <button
                  type="button"
                  className="outline"
                  onClick={() => {
                    a.enabled = !a.enabled
                    appendAudit(db, '电脑与 MCP', 'agent.toggle', 'Agent', a.id, `${a.enabled ? '启用' : '暂停'} ${a.name}`)
                    save(a.enabled ? `已启用 ${a.name}` : `已暂停 ${a.name}`)
                  }}
                >
                  {a.enabled ? '暂停' : '启用'}
                </button>
                <button type="button" className="ref8" onClick={() => nav('agents', a.id)}>
                  详情
                  <ArrowUpRight size={13} />
                </button>
              </div>
            </div>
          )
        })}
      </div>
    )
  }

  const renderMcpCards = (items) => {
    if (!items.length) return <div className="res-empty">暂无匹配的 MCP 服务</div>
    return (
      <div className="res-grid">
        {items.map((m) => {
          const tools = (m.tools || []).map(toolInfo)
          return (
            <div key={m.id} className="res-card" onClick={() => nav('mcp', m.id)} role="button" tabIndex={0} onKeyDown={(e) => e.key === 'Enter' && nav('mcp', m.id)}>
              <div className="row between">
                <div className="row" style={{ gap: 8 }}>
                  <span className="res-ico mcp">
                    <Blocks size={15} />
                  </span>
                  <div>
                    <b>{m.name}</b>
                    <div className="sub">{m.transport || m.kind}</div>
                  </div>
                </div>
                <span className={'status ' + (m.enabled && cur?.online ? 's在线' : m.enabled ? 's离线' : 's已暂停')}>
                  {m.enabled ? (cur?.online ? '在线' : '离线') : '已停用'}
                </span>
              </div>
              <div className="row" style={{ flexWrap: 'wrap', gap: 5, marginTop: 8 }}>
                {tools.slice(0, 4).map((tl) => (
                  <span key={tl.name} className={'tool-tag ' + (tl.hitl ? 'hitl' : 'ro')}>
                    {tl.name}
                    {tl.hitl ? ' · 审批' : ''}
                  </span>
                ))}
                {tools.length > 4 && <span className="sub">+{tools.length - 4} 个</span>}
              </div>
              <div className="res-foot" onClick={(e) => e.stopPropagation()}>
                <button
                  type="button"
                  className="outline"
                  onClick={() => {
                    m.health = cur?.online ? '在线' : '离线'
                    save(`探活 ${m.name}：${m.health}`)
                  }}
                >
                  <Radio size={13} />
                  探活
                </button>
                <button
                  type="button"
                  className="outline"
                  onClick={() => {
                    m.enabled = !m.enabled
                    save(m.enabled ? `已启用 ${m.name}` : `已停用 ${m.name}`)
                  }}
                >
                  {m.enabled ? '停用' : '启用'}
                </button>
                <button type="button" className="ref8" onClick={() => nav('mcp', m.id)}>
                  工具清单
                  <ArrowUpRight size={13} />
                </button>
              </div>
            </div>
          )
        })}
      </div>
    )
  }

  const isWin = (cur?.os || '').toLowerCase().includes('win')
  const opsCommands = cur
    ? [
        {
          label: '打开本机 Agent 管理控制台',
          cmd: isWin ? '& "$env:LOCALAPPDATA\\UniWorker\\uniworker-agent.exe" ui' : 'uniworker-agent ui',
        },
        {
          label: '查看守护进程运行状态',
          cmd: isWin ? '& "$env:LOCALAPPDATA\\UniWorker\\uniworker-agent.exe" service status' : 'systemctl --user status uniworker-agent',
        },
        {
          label: '查看热加载 MCP 目录与日志',
          cmd: isWin ? 'explorer "$env:USERPROFILE\\.uniworker\\mcp.d"' : 'ls -la ~/.uniworker/mcp.d && tail -n 80 ~/.uniworker/logs/agent.log',
        },
      ]
    : []

  return (
    <div className="hosts-wrap">
      <div className="tools">
        <div className="query" style={{ maxWidth: 380 }}>
          <Search size={15} />
          <input
            type="search"
            aria-label="搜索电脑、系统、网络域、负责人或已装 Agent/MCP"
            placeholder="搜索电脑、系统、网络域、Agent 或 MCP…"
            value={q}
            onChange={(e) => setQ(e.target.value)}
          />
        </div>
        <div className="chips8" style={{ padding: 0, borderBottom: 0 }}>
          {[
            ['all', '全部', db.hosts.length],
            ['online', '在线', onlineCount],
            ['offline', '离线', offlineCount],
          ].map(([k, lbl, cnt]) => (
            <button key={k} className={onlineFilter === k ? 'on' : ''} onClick={() => setOnlineFilter(k)}>
              {lbl}
              <span>{cnt}</span>
            </button>
          ))}
        </div>
        <select aria-label="筛选网络域" value={zone} onChange={(e) => setZone(e.target.value)}>
          <option value="">全部网络域</option>
          {zones.map((z) => (
            <option key={z}>{z}</option>
          ))}
        </select>
        <button className={'outline ' + (showArchived ? 'on' : '')} onClick={() => setShowArchived(!showArchived)}>
          已归档
        </button>
        <div className="space" />
        <div className="seg8" role="tablist" aria-label="电脑视图切换">
          <button className={viewMode === 'split' ? 'chosen' : ''} onClick={() => setViewMode('split')}>
            <Columns2 size={14} />
            分栏控制台
          </button>
          <button className={viewMode === 'grid' ? 'chosen' : ''} onClick={() => setViewMode('grid')}>
            <LayoutGrid size={14} />
            设备卡片
          </button>
        </div>
      </div>

      {viewMode === 'grid' ? (
        <div className="hosts-grid-scroll">
          {!filteredHosts.length ? (
            <div className="blank">
              <Monitor size={26} />
              <h3>没有匹配的电脑</h3>
              <button
                className="outline"
                onClick={() => {
                  setQ('')
                  setZone('')
                  setOnlineFilter('all')
                }}
              >
                清除筛选
              </button>
            </div>
          ) : (
            <div className="host-fleet-grid">
              {filteredHosts.map((h) => {
                const sty = osStyle(h.os)
                const hAgents = db.agents.filter((a) => a.host === h.id)
                const hMcps = db.mcp.filter((m) => m.host === h.id)
                return (
                  <article key={h.id} className="fleet-card" onClick={() => { pickHost(h.id); setViewMode('split') }}>
                    <div className="row between">
                      <div className="row" style={{ gap: 10 }}>
                        <span className="os-badge" style={{ background: sty.bg, color: sty.color }}>
                          <Monitor size={17} />
                        </span>
                        <div>
                          <b style={{ fontSize: 15 }}>{h.name}</b>
                          <div className="sub">
                            {h.id} · {h.os} ({h.arch})
                          </div>
                        </div>
                      </div>
                      <span className={'status ' + (h.online ? 's在线' : 's离线')}>{h.online ? '在线' : '离线'}</span>
                    </div>
                    <div className="fleet-meta">
                      <span>{h.zone}</span>
                      <span>负责人：{h.owner}</span>
                      <span>{h.visibility || '工作区共享'}</span>
                    </div>
                    {renderSlotMeter(h)}
                    <div className="row" style={{ gap: 5, flexWrap: 'wrap', marginTop: 8 }}>
                      {hAgents.map((a) => (
                        <span key={a.id} className="node-kind">
                          {a.name}
                        </span>
                      ))}
                      {hMcps.map((m) => (
                        <span key={m.id} className="tool-tag ro">
                          {m.name}
                        </span>
                      ))}
                    </div>
                    <div className="res-foot" onClick={(e) => e.stopPropagation()}>
                      <button type="button" className="outline" onClick={() => probeHost(h)}>
                        <Radio size={13} />
                        探活
                      </button>
                      <button
                        type="button"
                        className="primary"
                        onClick={() => {
                          pickHost(h.id)
                          setViewMode('split')
                        }}
                      >
                        进入控制台
                        <ChevronRight size={14} />
                      </button>
                    </div>
                  </article>
                )
              })}
            </div>
          )}
        </div>
      ) : (
        <div className={'hosts-split ' + (mobileReading ? 'reading' : '')}>
          <aside className="hosts-list-col">
            {!filteredHosts.length ? (
              <div className="blank">
                <Search size={22} />
                <h3>没有匹配的电脑</h3>
              </div>
            ) : (
              filteredHosts.map((h) => {
                const sty = osStyle(h.os)
                const ac = db.agents.filter((a) => a.host === h.id).length
                const mc = db.mcp.filter((m) => m.host === h.id).length
                const selected = cur?.id === h.id
                return (
                  <button key={h.id} className={'host-item ' + (selected ? 'selected' : '')} onClick={() => pickHost(h.id)}>
                    <div className="row between">
                      <div className="row" style={{ gap: 9, minWidth: 0 }}>
                        <span className="os-badge sm" style={{ background: sty.bg, color: sty.color }}>
                          <Monitor size={15} />
                        </span>
                        <div style={{ minWidth: 0, textAlign: 'left' }}>
                          <b className="cut" style={{ display: 'block' }}>
                            {h.name}
                          </b>
                          <div className="sub cut">
                            {h.os} · {h.zone}
                          </div>
                        </div>
                      </div>
                      <span className={'status ' + (h.online ? 's在线' : 's离线')}>{h.online ? '在线' : '离线'}</span>
                    </div>
                    <div className="host-item-foot">
                      {renderSlotMeter(h)}
                      <span className="mini-count">
                        {ac} Agent · {mc} MCP
                      </span>
                    </div>
                  </button>
                )
              })
            )}
          </aside>

          <section className="hosts-detail-col">
            {!cur ? (
              <div className="blank">
                <Monitor size={28} />
                <h3>请选择左侧一台电脑</h3>
              </div>
            ) : (
              <>
                <button className="outline back8" style={{ marginBottom: 10 }} onClick={() => setMobileReading(false)}>
                  <ChevronLeft size={15} />
                  返回电脑列表
                </button>

                <div className="host-hero">
                  <div className="row" style={{ gap: 12, marginBottom: 10 }}>
                    <span className="os-badge lg" style={{ background: osStyle(cur.os).bg, color: osStyle(cur.os).color }}>
                      <Monitor size={22} />
                    </span>
                    <div style={{ minWidth: 0 }}>
                      <div className="row" style={{ gap: 8, flexWrap: 'wrap' }}>
                        <h1 style={{ margin: 0, fontSize: 21 }}>{cur.name}</h1>
                        <span className={'status ' + (cur.online ? 's在线' : 's离线')}>{cur.online ? '在线' : '离线'}</span>
                        {cur.e2ee && (
                          <span className="hit-tag" style={{ display: 'inline-flex', alignItems: 'center', gap: 4 }}>
                            <ShieldCheck size={12} />
                            E2EE 隧道
                          </span>
                        )}
                      </div>
                      <div className="sub" style={{ marginTop: 3 }}>
                        {cur.id} · {cur.os} ({cur.arch || 'x86_64'}) · {cur.zone} · 负责人 <b>{cur.owner}</b> · 目录 <code>{cur.path}</code>
                      </div>
                    </div>
                  </div>
                  <div className="row" style={{ flexWrap: 'wrap', gap: 7 }}>
                    <select
                      aria-label="设备可见范围"
                      value={cur.visibility || '工作区共享'}
                      onChange={(e) => {
                        cur.visibility = e.target.value
                        appendAudit(db, '电脑与 MCP', 'runner.policy', '电脑', cur.id, `更新「${cur.name}」可见范围为 ${e.target.value}`)
                        save(`已更新可见范围：${e.target.value}`)
                      }}
                    >
                      <option value="工作区共享">工作区共享</option>
                      <option value="指定成员">指定成员</option>
                      <option value="仅自己">仅自己</option>
                    </select>
                    <button className="outline" onClick={() => probeHost(cur)}>
                      <Radio size={14} />
                      立即探活
                    </button>
                    <a className="agent-link" href="./agent-preview.html" target="_blank" rel="noreferrer">
                      <ExternalLink size={14} />
                      本机控制台
                    </a>
                    <button className="outline" onClick={() => edit('hosts', cur)}>
                      <SquarePen size={14} />
                      编辑
                    </button>
                    <button className="outline" onClick={() => toggleOnline(cur)}>
                      {cur.online ? <WifiOff size={14} /> : <Wifi size={14} />}
                      {cur.online ? '模拟离线' : '恢复在线'}
                    </button>
                    <button className="outline" onClick={() => setArchived(db, '电脑', cur, !cur.archived, save)}>
                      {cur.archived ? '恢复' : '归档'}
                    </button>
                  </div>

                  <div className="kpi-grid" style={{ marginBottom: 0 }}>
                    <div className="kpi-card">
                      <span>连接与心跳</span>
                      <strong style={{ fontSize: 16 }}>{cur.online ? `正常 · ${cur.heartbeat}` : `离线 · ${cur.heartbeat}`}</strong>
                    </div>
                    <div className="kpi-card">
                      <span>并发执行槽位</span>
                      <strong style={{ fontSize: 16 }}>
                        {cur.activeSlots || 0} / {cur.slots || 2}
                      </strong>
                      <div style={{ marginTop: 6 }}>{renderSlotMeter(cur)}</div>
                    </div>
                    <div className="kpi-card">
                      <span>本机 Agent</span>
                      <strong style={{ fontSize: 16 }}>
                        {hostAgents.filter((a) => a.enabled).length} / {hostAgents.length} 启用
                      </strong>
                    </div>
                    <div className="kpi-card">
                      <span>本机 MCP / 工具</span>
                      <strong style={{ fontSize: 16 }}>
                        {hostMcps.length} 服务 · {toolTotal} 工具
                      </strong>
                    </div>
                  </div>
                </div>

                <div className="tab8">
                  {[
                    ['overview', '资源总览'],
                    ['agents', `本机 Agent (${hostAgents.length})`],
                    ['mcp', `本机 MCP (${hostMcps.length})`],
                    ['runs', `执行记录 (${hostRuns.length})`],
                    ['ops', '本机运维命令'],
                  ].map(([val, label]) => (
                    <button key={val} className={subTab === val ? 'on' : ''} onClick={() => setSubTab(val)}>
                      {label}
                    </button>
                  ))}
                </div>

                {subTab === 'overview' && (
                  <>
                    <div className="sec-head">
                      <h3>
                        <Terminal size={15} />
                        已接入 Agent ({hostAgents.length})
                      </h3>
                      <button className="outline" onClick={() => edit('agents', {}, { host: cur.id })}>
                        <Plus size={14} />
                        添加 Agent
                      </button>
                    </div>
                    {renderAgentCards(hostAgents)}

                    <div className="sec-head" style={{ marginTop: 22 }}>
                      <h3>
                        <Blocks size={15} />
                        已纳管 MCP 服务 ({hostMcps.length})
                      </h3>
                      <button className="outline" onClick={() => edit('mcp', {}, { host: cur.id })}>
                        <Plus size={14} />
                        添加 MCP
                      </button>
                    </div>
                    {renderMcpCards(hostMcps)}
                  </>
                )}

                {subTab === 'agents' && (
                  <>
                    <div className="row between" style={{ marginBottom: 12, flexWrap: 'wrap', gap: 8 }}>
                      <div className="query" style={{ maxWidth: 320 }}>
                        <Search size={14} />
                        <input type="search" placeholder="搜索本机 Agent 或模型" value={agentQ} onChange={(e) => setAgentQ(e.target.value)} />
                      </div>
                      <button className="primary" onClick={() => edit('agents', {}, { host: cur.id })}>
                        <Plus size={14} />
                        添加 Agent
                      </button>
                    </div>
                    {renderAgentCards(filteredAgents)}
                  </>
                )}

                {subTab === 'mcp' && (
                  <>
                    <div className="row between" style={{ marginBottom: 12, flexWrap: 'wrap', gap: 8 }}>
                      <div className="query" style={{ maxWidth: 320 }}>
                        <Search size={14} />
                        <input type="search" placeholder="搜索 MCP 名称或暴露工具" value={mcpQ} onChange={(e) => setMcpQ(e.target.value)} />
                      </div>
                      <button className="primary" onClick={() => edit('mcp', {}, { host: cur.id })}>
                        <Plus size={14} />
                        添加 MCP
                      </button>
                    </div>
                    {renderMcpCards(filteredMcps)}
                  </>
                )}

                {subTab === 'runs' && (
                  <>
                    <div className="row" style={{ marginBottom: 12, flexWrap: 'wrap', gap: 8 }}>
                      <div className="query" style={{ maxWidth: 320 }}>
                        <Search size={14} />
                        <input
                          type="search"
                          placeholder="搜索运行号、任务名或报错"
                          value={runQ}
                          onChange={(e) => {
                            setRunQ(e.target.value)
                            setRunPage(0)
                          }}
                        />
                      </div>
                      <select
                        value={runState}
                        onChange={(e) => {
                          setRunState(e.target.value)
                          setRunPage(0)
                        }}
                      >
                        <option value="">全部状态</option>
                        {['执行中', '等待', '成功', '失败'].map((s) => (
                          <option key={s}>{s}</option>
                        ))}
                      </select>
                    </div>
                    <div className="host-runs-list">
                      {runRows.length ? (
                        runRows.map((r) => (
                          <button key={r.id} className="res-card run-row-card" onClick={() => nav('runs', r.id)}>
                            <div className="row between" style={{ width: '100%' }}>
                              <div className="row" style={{ gap: 8, minWidth: 0 }}>
                                <Activity size={15} color="#5661c9" />
                                <b className="cut">{r.name}</b>
                              </div>
                              <span className={'status s' + r.state}>{r.state}</span>
                            </div>
                            <div className="row between sub" style={{ width: '100%', marginTop: 6 }}>
                              <span>
                                {r.id} · {r.task} · {r.time} · {(r.nodes || []).reduce((a, n) => a + (n.ms || 0), 0)} ms
                              </span>
                              <span className="ref8" style={{ fontSize: 12 }}>
                                查看日志 →
                              </span>
                            </div>
                          </button>
                        ))
                      ) : (
                        <div className="res-empty">该电脑暂无匹配的执行记录</div>
                      )}
                    </div>
                    {filteredRuns.length > 6 && <Pager count={filteredRuns.length} size={6} page={runPage} set={setRunPage} />}
                  </>
                )}

                {subTab === 'ops' && (
                  <div className="ops-list">
                    <div className="sub" style={{ marginBottom: 10 }}>
                      以下运维命令根据「{cur.name}」的操作系统（{cur.os}）自动生成。
                    </div>
                    {opsCommands.map((o) => (
                      <div key={o.label} className="gov-card" style={{ marginBottom: 10 }}>
                        <div className="row between" style={{ marginBottom: 6 }}>
                          <b>{o.label}</b>
                          <button
                            className="outline"
                            onClick={() => copyText(o.cmd).then(() => notify('已复制命令'))}
                          >
                            <Copy size={13} />
                            复制
                          </button>
                        </div>
                        <pre className="code8" style={{ margin: 0, borderRadius: 7 }}>{o.cmd}</pre>
                      </div>
                    ))}
                  </div>
                )}
              </>
            )}
          </section>
        </div>
      )}
    </div>
  )
}
