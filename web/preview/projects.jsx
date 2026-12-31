import { useState } from 'react'
import { ArrowUpRight, SquarePen, Sparkles, Plus, Search, CalendarClock, Monitor, Terminal, Blocks, BookOpen } from 'lucide-react'
import Markdown from '../src/components/MarkdownContent'
import { RoleIcon } from '../src/lib/ui'
import { pending, now, appendAudit, setArchived } from './model'

const COLORS = ['#5965cc', '#2572ce', '#ba6b2c', '#13856d', '#ad4f7a', '#6a533c']
const KIND = (id) => (id.startsWith('PC-') ? 'hosts' : id.startsWith('AG-') ? 'agents' : id.startsWith('MCP-') ? 'mcp' : 'skills')
const KIND_ICON = { hosts: Monitor, agents: Terminal, mcp: Blocks, skills: BookOpen }
const LANES = [
  ['待启动', [0]],
  ['执行与跟进', [1, 2, 3, 6, 7]],
  ['待验收', [4]],
  ['已完成', [5]],
]
const hit = (text, q) => !q || String(text).toLowerCase().includes(q.trim().toLowerCase())
const reposOf = (p) => p.repos || (p.repo ? [p.repo] : [])

export function ProjectsView({ db, initialId, save, nav, edit }) {
  const [open, setOpen] = useState(initialId || db.projects[0]?.id || '')
  const [planInput, setPlanInput] = useState('')
  const [q, setQ] = useState('')
  const [tq, setTq] = useState('')
  const [showArchived, setShowArchived] = useState(false)
  const cur = db.projects.find((p) => p.id === open) || db.projects[0]

  if (!cur) {
    return (
      <div className="pad">
        <div className="blank">
          <h3>还没有项目</h3>
          <button className="outline" onClick={() => edit('projects')}>
            新建项目
          </button>
        </div>
      </div>
    )
  }

  const staffById = (id) => db.staff.find((e) => e.id === id)
  const projects = db.projects.filter((p) => (showArchived || !p.archived) && hit([p.name, p.owner, p.goal, reposOf(p).join(' '), p.id].join(' '), q))
  const tasks = db.tasks.filter((t) => t.project === cur.id)
  const shown = tasks.filter((t) => hit([t.name, t.id, staffById(t.who)?.name].join(' '), tq))
  const done = tasks.filter((t) => t.s === 5).length
  const waiting = tasks.filter(pending).length
  const running = tasks.filter((t) => t.s === 1).length
  const pct = tasks.length ? Math.round((done / tasks.length) * 100) : 0
  const runs = db.runs.filter((r) => r.project === cur.id)
  const lead = staffById(cur.lead)

  const lanes = LANES.map(([title, ss]) => [title, shown.filter((t) => ss.includes(t.s))]).filter(([, items]) => items.length)

  const sendPlanPrompt = () => {
    const val = planInput.trim()
    if (!val) return
    cur.planChat = cur.planChat || []
    cur.planChat.push({ by: '林知夏', time: now().slice(0, 5), body: val })
    cur.planChat.push({
      by: lead?.name || '主管 Agent',
      emp: cur.lead,
      time: now().slice(0, 5),
      body: `已根据你的阶段目标拆解建议任务，确认后可直接写入当前项目「${cur.name}」：`,
      proposals: [
        {
          id: `PROP-${Date.now()}-1`,
          name: `${cur.name} · ${val.slice(0, 18)}（分析与方案）`,
          who: cur.lead,
          priority: '高',
          body: `目标说明：${val}\n\n请先输出实施方案与依赖清单，再进入执行。`,
          createdTaskId: '',
        },
        {
          id: `PROP-${Date.now()}-2`,
          name: `${cur.name} · ${val.slice(0, 18)}（验证与交付）`,
          who: db.staff[(db.staff.findIndex((e) => e.id === cur.lead) + 2) % db.staff.length].id,
          priority: '普通',
          body: `围绕「${val}」执行核对并提交可供验收的结果报告。`,
          createdTaskId: '',
        },
      ],
    })
    setPlanInput('')
    save('主管 Agent 已生成任务建议')
  }

  const adoptProposal = (prop) => {
    const task = {
      id: 'UW-' + (129 + db.tasks.length - 110),
      name: prop.name,
      body: prop.body,
      project: cur.id,
      who: prop.who,
      priority: prop.priority || '普通',
      plan: '',
      due: cur.due || '',
      s: 0,
      time: now(),
      rev: 0,
      versions: [],
      events: [{ by: '林知夏', time: now(), body: `由项目「${cur.name}」主管规划一键采纳创建` }],
      text: '',
      draft: '',
    }
    db.tasks.unshift(task)
    prop.createdTaskId = task.id
    save(`已创建任务 ${task.id}`)
  }

  const setStatus = (next) => {
    cur.status = next
    appendAudit(db, '任务与验收', 'project.status', '项目', cur.id, `项目「${cur.name}」${next === '暂停' ? '暂停' : '恢复'}`, '关注')
    save(`「${cur.name}」已${next === '暂停' ? '暂停' : '恢复'}`)
  }

  const upcoming = tasks
    .filter((t) => t.due)
    .sort((a, b) => String(a.due).localeCompare(String(b.due)))
    .slice(0, 5)

  return (
    <div className="pj-wrap">
      <aside className="pj-list" aria-label="项目列表">
        <div className="query pj-search">
          <Search size={15} />
          <input type="search" aria-label="搜索项目" placeholder="搜索项目、负责人或仓库" value={q} onChange={(e) => setQ(e.target.value)} />
        </div>
        <button className={'outline ' + (showArchived ? 'on' : '')} onClick={() => setShowArchived(!showArchived)}>
          {showArchived ? '隐藏已归档' : '显示已归档'}
        </button>
        {projects.map((p) => {
          const ts = db.tasks.filter((t) => t.project === p.id)
          const pDone = ts.filter((t) => t.s === 5).length
          return (
            <button key={p.id} className={'pj-card' + (p.id === cur.id ? ' cur' : '')} onClick={() => setOpen(p.id)}>
              <span className="pj-bar" style={{ background: COLORS[p.color ?? 0] }} />
              <b>{p.name}</b>
              <div className="pj-progress">
                <i style={{ width: (ts.length ? Math.round((pDone / ts.length) * 100) : 0) + '%' }} />
              </div>
              <span className="sub">
                {p.owner} · {p.due || '长期项目'}
              </span>
            </button>
          )
        })}
        {!projects.length && <span className="sub">没有匹配的项目</span>}
      </aside>

      <div className="pj-main">
        <section className="pj-hero">
          <div className="row between" style={{ alignItems: 'flex-start' }}>
            <div style={{ minWidth: 0 }}>
              <div className="row" style={{ gap: 8 }}>
                <span className="pr-dot" style={{ background: COLORS[cur.color ?? 0] }} />
                <h2 style={{ margin: 0, fontSize: 18 }}>{cur.name}</h2>
                <span className={'status s' + cur.status}>{cur.status}</span>
              </div>
              <div className="sub" style={{ marginTop: 4 }}>
                {cur.id} · {cur.privacy} · {cur.due ? `截止 ${cur.due}` : '长期项目（不设截止）'}
              </div>
            </div>
            {cur.status === '暂停' ? (
              <button className="outline" onClick={() => setStatus('进行中')}>
                恢复项目
              </button>
            ) : cur.status === '进行中' ? (
              <button className="outline" onClick={() => setStatus('暂停')}>
                暂停项目
              </button>
            ) : null}
            <button className="outline" onClick={() => setArchived(db, '项目', cur, !cur.archived, save)}>
              {cur.archived ? '恢复项目' : '归档项目'}
            </button>
            <button className="outline" onClick={() => edit('projects', cur)}>
              <SquarePen size={13} />
              编辑项目
            </button>
          </div>

          <div className="pj-goal">
            <Markdown text={cur.goal} />
          </div>

          <div className="pj-progress lg">
            <i style={{ width: pct + '%' }} />
          </div>
          <div className="pj-kpis">
            <div>
              <b>{tasks.length}</b>
              <span>任务</span>
            </div>
            <div>
              <b>{done}</b>
              <span>已完成</span>
            </div>
            <div>
              <b>{waiting}</b>
              <span>待处理决策</span>
            </div>
            <div>
              <b>{running}</b>
              <span>执行中</span>
            </div>
            <div>
              <b>{pct}%</b>
              <span>完成度</span>
            </div>
          </div>
          <div className="sub row" style={{ marginTop: 10, flexWrap: 'wrap', gap: 6 }}>
            <span>负责人 {cur.owner}</span>
            <span>· 主管 Agent {lead?.name || '未指定'}</span>
            <span>· 仓库</span>
            {reposOf(cur).length ? (
              reposOf(cur).map((r) => <code key={r}>{r}</code>)
            ) : (
              <span>未关联</span>
            )}
          </div>

          <div className="pj-meta">
            <div>
              <span className="pj-meta-k">绑定资源</span>
              <div className="row" style={{ gap: 6, flexWrap: 'wrap' }}>
                {(cur.resources || []).map((rid) => {
                  const Icon = KIND_ICON[KIND(rid)]
                  const name = db[KIND(rid)].find((x) => x.id === rid)?.name || rid
                  return (
                    <button key={rid} className="mini-btn" onClick={() => nav(KIND(rid), rid)}>
                      <Icon size={12} />
                      {name}
                    </button>
                  )
                })}
                {!(cur.resources || []).length && <span className="sub">还没有绑定资源</span>}
              </div>
            </div>
            <div>
              <span className="pj-meta-k">成员</span>
              <div className="row" style={{ gap: 6, flexWrap: 'wrap' }}>
                {(cur.members || []).map((n) => (
                  <span key={n} className="node-kind">
                    {n}
                  </span>
                ))}
              </div>
            </div>
            <div>
              <span className="pj-meta-k">近期节点</span>
              <div className="row" style={{ gap: 6, flexWrap: 'wrap' }}>
                {upcoming.map((t) => (
                  <button key={t.id} className="mini-btn" onClick={() => nav('tasks', t.id)}>
                    <CalendarClock size={12} />
                    {t.due} · {t.name.slice(0, 10)}
                  </button>
                ))}
                {!upcoming.length && <span className="sub">没有设置截止日期的任务</span>}
              </div>
            </div>
          </div>
        </section>

        <div className="row between" style={{ margin: '22px 0 10px' }}>
          <h3 className="pj-h" style={{ margin: 0 }}>
            任务进展
          </h3>
          <div className="query" style={{ maxWidth: 260 }}>
            <Search size={15} />
            <input type="search" aria-label="在项目内搜索任务" placeholder="在项目内搜索任务…" value={tq} onChange={(e) => setTq(e.target.value)} />
          </div>
        </div>
        {lanes.length ? (
          <div className="pj-lanes">
            {lanes.map(([title, items]) => (
              <div className="pj-lane" key={title}>
                <div className="pj-lane-hd">
                  <span>{title}</span>
                  <span className="sub">{items.length}</span>
                </div>
                {items.slice(0, 12).map((t) => {
                  const e = staffById(t.who)
                  return (
                    <button key={t.id} className="pj-task" onClick={() => nav('tasks', t.id)}>
                      <b>{t.name}</b>
                      <div className="row" style={{ gap: 6, marginTop: 6 }}>
                        {e && (
                          <span className="who" style={{ '--c': COLORS[db.staff.indexOf(e) % 6] }} title={e.name}>
                            <RoleIcon name={e.icon} />
                          </span>
                        )}
                        <span className="sub cut">{e?.name || '未指派'}</span>
                        <span className="sub" style={{ marginLeft: 'auto' }}>
                          {t.id}
                        </span>
                      </div>
                    </button>
                  )
                })}
                {items.length > 12 && <span className="sub">还有 {items.length - 12} 条</span>}
              </div>
            ))}
          </div>
        ) : tasks.length ? (
          <div className="blank">
            <h3>没有匹配的任务</h3>
            <button className="outline" onClick={() => setTq('')}>
              清除搜索
            </button>
          </div>
        ) : (
          <div className="blank">
            <h3>这个项目还没有任务</h3>
            <button className="outline" onClick={() => edit('tasks', {}, { k: 'projects', id: cur.id })}>
              <Plus size={14} />
              新建任务
            </button>
          </div>
        )}

        <h3 className="pj-h">主管规划</h3>
        <section className="gov-card">
          <div className="hint8" style={{ borderRadius: 9, marginBottom: 14 }}>
            <Sparkles size={15} style={{ verticalAlign: -3, marginRight: 6 }} />
            与项目主管 <b>{lead?.name || '主管 Agent'}</b> 对话拆解阶段目标，确认后可一键创建为本项目任务并派工。
          </div>
          <div className="chat-stream">
            {(cur.planChat || []).map((m, idx) => (
              <div key={idx} className={'chat-msg ' + (m.emp ? 'assistant' : 'user')}>
                <span className="who" style={{ '--c': m.emp ? COLORS[db.staff.findIndex((e) => e.id === m.emp) % 6] : '#5661c9' }}>
                  {m.emp ? <RoleIcon name={staffById(m.emp)?.icon} /> : '林'}
                </span>
                <div className="chat-bubble">
                  <div className="row between" style={{ marginBottom: 4 }}>
                    <b>{m.by}</b>
                    <time>{m.time}</time>
                  </div>
                  <Markdown text={m.body} />
                  {m.proposals && (
                    <div className="proposal-list">
                      {m.proposals.map((prop) => (
                        <div key={prop.id} className="proposal-card">
                          <div className="row between">
                            <b>{prop.name}</b>
                            {prop.createdTaskId ? (
                              <button className="ref8" onClick={() => nav('tasks', prop.createdTaskId)}>
                                已创建 {prop.createdTaskId}
                                <ArrowUpRight size={13} />
                              </button>
                            ) : (
                              <button className="primary" onClick={() => adoptProposal(prop)}>
                                一键创建任务
                              </button>
                            )}
                          </div>
                          <div className="sub" style={{ marginTop: 4 }}>
                            指派：{staffById(prop.who)?.name || prop.who} · {prop.priority}优先级
                          </div>
                          <p className="sub" style={{ margin: '6px 0 0', color: '#444b5c' }}>
                            {prop.body}
                          </p>
                        </div>
                      ))}
                    </div>
                  )}
                </div>
              </div>
            ))}
            {!(cur.planChat || []).length && <p className="sub">还没有规划对话。写下下一阶段目标，主管 Agent 会给出可采纳的任务拆分。</p>}
          </div>
          <div className="write8" style={{ marginTop: 14 }}>
            <textarea
              aria-label="向主管 Agent 提出规划需求"
              placeholder="描述下一阶段目标，例如：准备下周灰度和监控验收方案…"
              value={planInput}
              onChange={(e) => setPlanInput(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) sendPlanPrompt()
              }}
            />
            <div className="row">
              <small>主管 Agent 将基于项目仓库和绑定资源生成任务清单</small>
              <div className="space" />
              <button className="primary" disabled={!planInput.trim()} onClick={sendPlanPrompt}>
                生成任务拆分
                <Sparkles size={14} />
              </button>
            </div>
          </div>
        </section>

        <h3 className="pj-h">执行记录（{runs.length}）</h3>
        <div className="pj-runs">
          {runs.slice(0, 8).map((r) => (
            <button key={r.id} className="peer-row" onClick={() => nav('runs', r.id)}>
              <span className="cut">{r.name}</span>
              <span className="sub">{r.id}</span>
              <span className={'status s' + r.state}>{r.state}</span>
            </button>
          ))}
          {!runs.length && <span className="sub">这个项目还没有执行记录。</span>}
        </div>
      </div>

    </div>
  )
}
