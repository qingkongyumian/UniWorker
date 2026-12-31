import { useState, useEffect, useRef } from 'react'
import {
  Sparkles,
  X,
  Send,
  Mic,
  MicOff,
  Image as ImageIcon,
  Wrench,
  Check,
  ArrowUpRight,
  Cpu,
  Terminal,
  Minimize2,
  ChevronDown,
} from 'lucide-react'
import Markdown from '../src/components/MarkdownContent'
import { appendAudit, now, pending, states, start } from './model'

const SAMPLE_ERR_SVG =
  'data:image/svg+xml;charset=utf-8,' +
  encodeURIComponent(
    `<svg xmlns="http://www.w3.org/2000/svg" width="520" height="170" viewBox="0 0 520 170"><rect width="520" height="170" rx="10" fill="#182032"/><text x="20" y="34" fill="#ff8e84" font-family="monospace" font-size="14" font-weight="bold">ERROR 504 · Gateway Timeout (cart-checkout)</text><text x="20" y="64" fill="#e2e8f0" font-family="monospace" font-size="12">GET https://test-mall.internal/api/cart/checkout</text><text x="20" y="88" fill="#cbd5e1" font-family="monospace" font-size="12">ETIMEDOUT after 30000ms at Socket.onTimeout (cart.js:142)</text><rect x="20" y="108" width="480" height="40" rx="6" fill="#253047"/><text x="34" y="132" fill="#93c5fd" font-family="monospace" font-size="12">P99 latency spike: 410ms -&gt; 30,000ms (影响 12.4% 下单请求)</text></svg>`,
  )

const SAMPLE_CHART_SVG =
  'data:image/svg+xml;charset=utf-8,' +
  encodeURIComponent(
    `<svg xmlns="http://www.w3.org/2000/svg" width="520" height="170" viewBox="0 0 520 170"><rect width="520" height="170" rx="10" fill="#f8fafc" stroke="#dfe3ec"/><text x="22" y="30" fill="#1e293b" font-family="sans-serif" font-size="14" font-weight="bold">渠道周转化漏斗对比</text><rect x="22" y="54" width="380" height="22" rx="4" fill="#5661c9"/><text x="412" y="70" fill="#334155" font-size="12">付费搜索 -24.9%</text><rect x="22" y="90" width="420" height="22" rx="4" fill="#0d9488"/><text x="450" y="106" fill="#334155" font-size="12">自然流量 +4.5%</text><rect x="22" y="126" width="240" height="22" rx="4" fill="#d97706"/><text x="272" y="142" fill="#334155" font-size="12">社交媒体 -13.7%</text></svg>`,
  )

const INTERNAL_TOOLS = [
  { name: 'uw_list_pending', cli: 'uniworkerctl tasks --pending', desc: '查询全部待验收、待授权、待补充和失败任务', prompt: '查看当前有哪些待办需要我处理' },
  { name: 'uw_create_task', cli: 'uniworkerctl task create', desc: '创建新任务并可立即派发给数字员工', prompt: '给 SQL 工程师派个任务：核对今日渠道转化率' },
  { name: 'uw_decide_task', cli: 'uniworkerctl task approve', desc: '验收通过交付物或放行高危 MCP 授权', prompt: '验收通过 UW-128' },
  { name: 'uw_query_runs', cli: 'uniworkerctl runs --state failed', desc: '检索执行记录、异常堆栈和节点耗时', prompt: '查看最近失败的执行记录和报错原因' },
  { name: 'uw_cluster_status', cli: 'uniworkerctl hosts status', desc: '汇总配对电脑、Agent、IM 机器人健康状态', prompt: '汇报当前电脑、Agent 和消息机器人状态' },
  { name: 'uw_switch_engine', cli: 'uniworkerctl model set', desc: '切换服务端默认主模型或协同 Agent', prompt: '把默认主模型切换为 DeepSeek V3.2' },
]

export function CopilotWidget({ db, save, notify, nav }) {
  const [open, setOpen] = useState(false)
  const [tab, setTab] = useState('chat')
  const [text, setText] = useState('')
  const [recording, setRecording] = useState(false)
  const [recSec, setRecSec] = useState(0)
  const [attachment, setAttachment] = useState(null)
  const [showImgMenu, setShowImgMenu] = useState(false)
  const [showCmds, setShowCmds] = useState(false)
  const endRef = useRef()
  const fileRef = useRef()
  const recTimer = useRef()
  const recogRef = useRef()

  const pendingTasks = db.tasks.filter(pending)

  useEffect(() => {
    const onKey = (e) => {
      if (e.altKey && e.key.toLowerCase() === 'j') {
        e.preventDefault()
        setOpen((v) => !v)
        return
      }
      if (e.key === 'Escape' && open) {
        // capture phase + stopPropagation so the workbench does not also navigate back
        e.preventDefault()
        e.stopPropagation()
        setOpen(false)
      }
    }
    document.addEventListener('keydown', onKey, true)
    return () => document.removeEventListener('keydown', onKey, true)
  }, [open])

  useEffect(() => {
    if (!recording) {
      clearInterval(recTimer.current)
      return
    }
    setRecSec(0)
    recTimer.current = setInterval(() => setRecSec((n) => n + 1), 1000)
    return () => clearInterval(recTimer.current)
  }, [recording])

  const engineOptions = [
    ...db.providers
      .filter((p) => p.enabled)
      .flatMap((p) =>
        p.models.map((m) => ({
          id: `${p.id}:${m}`,
          label: `服务端 API · ${p.name} / ${m}`,
          group: 'api',
        })),
      ),
    ...db.serverAgents
      .filter((a) => a.enabled)
      .map((a) => ({
        id: a.id,
        label: `服务端 Agent · ${a.name}`,
        group: 'agent',
      })),
  ]

  const currentEngine = engineOptions.find((e) => e.id === db.copilot.engine) || engineOptions[0]

  const createTaskFromCopilot = (title, body, empId = 'SE-001', runNow = false) => {
    const emp = db.staff.find((s) => s.id === empId) || db.staff[0]
    const id = 'UW-' + (129 + db.tasks.length - 110)
    const t = {
      id,
      name: title,
      who: emp.id,
      project: db.projects[0].id,
      body,
      text: '',
      s: 0,
      time: now(),
      priority: '高',
      due: '2027-01-03',
      plan: '',
      events: [{ by: 'AI 助手 (MCP)', time: now(), body: `由右下角 AI 助手通过 \`uw_create_task\` 创建并指派给 ${emp.name}` }],
      versions: [],
      rev: 0,
      approval: '',
      draft: '',
    }
    db.tasks.unshift(t)
    if (runNow) {
      t.s = 1
      start(db, t)
    }
    appendAudit(db, '任务与验收', 'copilot.mcp.create_task', '任务', id, `AI 助手调用 uw_create_task 创建「${title}」`, '普通')
    return t
  }

  const pushMsg = (msg) => {
    db.copilot.messages.push(msg)
    save()
    setTimeout(() => endRef.current?.scrollIntoView({ block: 'end' }), 30)
  }

  const runPrompt = (rawText, meta = {}) => {
    const val = rawText.trim()
    if (!val && !meta.image) return
    const engineLabel = currentEngine?.label || '服务端默认模型'

    pushMsg({
      role: 'user',
      time: now().slice(0, 5),
      text: val || '请帮我识别这张图片内容，并给出下一步处理建议。',
      voiceSec: meta.voiceSec,
      image: meta.image,
      imageName: meta.imageName,
    })

    // Multi-modal image handling
    if (meta.image) {
      const isErr = (meta.imageName || '').includes('报错') || (meta.imageName || '').toLowerCase().includes('err')
      const summary = isErr
        ? `已调用视觉模型 \`${db.modelRouting.multimodal}\` 完成识别：\n\n- **异常类型**：\`504 Gateway Timeout / ETIMEDOUT\`\n- **接口**：\`/api/cart/checkout\`（30,000 ms 超时，影响约 12.4% 请求）\n- **建议处理**：立即派单给 **自动化测试师 / 服务巡检卫士** 排查测试网关与数据库连接池。`
        : `已调用视觉模型 \`${db.modelRouting.multimodal}\` 完成图表数据提取：\n\n- **付费搜索**：环比 **−24.9%**（主要拖累项）\n- **自然流量**：环比 **+4.5%**\n- **社交媒体**：环比 **−13.7%**\n\n建议派发给 **SQL 工程师** 进一步核对有效订单与落地页转化口径。`
      pushMsg({
        role: 'assistant',
        time: now().slice(0, 5),
        engineLabel,
        tool: 'uw_vision_analyze',
        text: summary,
        createSuggestion: isErr
          ? { title: '排查购物车结算 504 超时异常', who: 'SE-003', body: `基于上传截图 \`${meta.imageName}\` 自动识别：\n接口 /api/cart/checkout 报 ETIMEDOUT 30000ms，请复现并定位根因。` }
          : { title: '核查截图中的付费搜索下滑归因', who: 'SE-001', body: `基于上传数据图 \`${meta.imageName}\` 自动识别：\n付费搜索环比 -24.9%，请核对有效订单口径并给出恢复建议。` },
      })
      return
    }

    // Real internal MCP / CLI execution routing
    const low = val.toLowerCase()
    if (/切换.*(deepseek|gpt|claude|gemini|qwen|模型)/.test(low)) {
      const target =
        low.includes('deepseek')
          ? 'PRV-3:deepseek-v3.2'
          : low.includes('gpt')
            ? 'PRV-2:gpt-5.4'
            : low.includes('gemini')
              ? 'PRV-4:gemini-3-pro'
              : low.includes('qwen')
                ? 'PRV-5:qwen3-max'
                : 'PRV-1:claude-sonnet-4-6'
      db.modelRouting.primary = target
      db.copilot.engine = target
      appendAudit(db, '模型与引擎', 'copilot.mcp.switch_model', '模型路由', 'PRIMARY', `AI 助手通过 uw_switch_engine 将默认主模型切换为 ${target}`, '关注')
      save(`主模型已切换为 ${target}`)
      pushMsg({
        role: 'assistant',
        time: now().slice(0, 5),
        engineLabel,
        tool: 'uw_switch_engine',
        text: `已执行 \`uniworkerctl model set ${target}\`：\n\n服务端默认主模型与 AI 助手引擎已同步切换为 **${target}**，已写入审计记录。`,
      })
      return
    }

    const decideMatch = val.match(/(通过|验收|批准|允许).*?(UW-\d+)/i)
    if (decideMatch) {
      const tid = decideMatch[2].toUpperCase()
      const t = db.tasks.find((x) => x.id === tid)
      if (!t) {
        pushMsg({ role: 'assistant', time: now().slice(0, 5), engineLabel, tool: 'uw_decide_task', text: `未找到任务 **${tid}**。` })
        return
      }
      if (t.s === 4) {
        t.s = 5
        t.events.push({ by: '林知夏（AI 助手）', time: now(), body: `通过 uw_decide_task 验收通过 v${t.rev}` })
        appendAudit(db, '任务与验收', 'copilot.mcp.approve', '任务', tid, `AI 助手验收通过 ${tid}`)
        save(`已验收通过 ${tid}`)
        pushMsg({ role: 'assistant', time: now().slice(0, 5), engineLabel, tool: 'uw_decide_task', text: `已完成 **${tid}**（${t.name}）的验收通过，已从收件箱移出。`, taskId: tid })
      } else if (t.s === 3) {
        t.s = 1
        t.events.push({ by: '林知夏（AI 助手）', time: now(), body: '通过 uw_decide_task 允许本次高风险操作执行' })
        appendAudit(db, '高危审批', 'copilot.mcp.allow_exec', '任务', tid, `AI 助手放行高危操作 ${tid}`, '高危')
        save(`已允许 ${tid} 执行`)
        pushMsg({ role: 'assistant', time: now().slice(0, 5), engineLabel, tool: 'uw_decide_task', text: `已放行 **${tid}**（${t.name}）本次执行，当前状态变为「执行中」。`, taskId: tid })
      } else {
        pushMsg({ role: 'assistant', time: now().slice(0, 5), engineLabel, tool: 'uw_decide_task', text: `任务 **${tid}** 当前状态为「${states[t.s]}」，无需审批或验收。`, taskId: tid })
      }
      return
    }

    if (/派|创建任务|新建任务|建个任务|帮我查|帮我核/.test(val)) {
      const matchedEmp = db.staff.find((s) => val.includes(s.name)) || db.staff[0]
      const cleanedTitle = val.replace(/^.*?(派个任务|创建任务|新建任务|建个任务|派单)[：:\s]*/, '').trim() || val
      const t = createTaskFromCopilot(cleanedTitle.slice(0, 32), `由 AI 助手通过语音/文字指令创建：\n\n${val}`, matchedEmp.id, false)
      save(`AI 助手已创建任务 ${t.id}`)
      pushMsg({
        role: 'assistant',
        time: now().slice(0, 5),
        engineLabel,
        tool: 'uw_create_task',
        text: `已调用 \`uw_create_task\` 为你创建任务 **${t.id}**：\n\n- **标题**：${t.name}\n- **指派**：${matchedEmp.name}\n- **状态**：待启动`,
        taskId: t.id,
      })
      return
    }

    if (/失败|报错|异常|日志|run/i.test(val)) {
      const failed = db.runs.filter((r) => r.state === '失败').slice(0, 3)
      pushMsg({
        role: 'assistant',
        time: now().slice(0, 5),
        engineLabel,
        tool: 'uw_query_runs',
        text: failed.length
          ? `共找到 **${failed.length}** 条失败执行记录：\n\n${failed.map((r) => `- **${r.id}**（${r.task}）· ${r.name}`).join('\n')}`
          : '当前没有失败的执行记录。',
        runId: failed[0]?.id,
      })
      return
    }

    if (/电脑|主机|agent|机器人|状态|集群|im/i.test(val)) {
      const online = db.hosts.filter((h) => h.online).length
      const bots = db.channels.filter((c) => c.enabled).length
      pushMsg({
        role: 'assistant',
        time: now().slice(0, 5),
        engineLabel,
        tool: 'uw_cluster_status',
        text: `当前工作区运行概览：\n\n- **在线电脑**：${online} / ${db.hosts.length} 台\n- **服务端本机 Agent**：${db.serverAgents.filter((a) => a.enabled).length} 个已启用（默认 ${db.modelRouting.defaultServerAgent}）\n- **企业消息机器人**：${bots} 个在线（飞书 / 钉钉 / 企业微信）\n- **当前主模型**：\`${db.modelRouting.primary}\``,
      })
      return
    }

    // Default: pending summary
    const top = pendingTasks.slice(0, 4)
    pushMsg({
      role: 'assistant',
      time: now().slice(0, 5),
      engineLabel,
      tool: 'uw_list_pending',
      text: `当前收件箱共有 **${pendingTasks.length}** 条待处理事项，优先级最高的 4 条：\n\n${top.map((t) => `- **${t.id}** [${states[t.s]}] ${t.name}`).join('\n')}\n\n你可以直接说「验收通过 UW-128」「给 SQL 工程师派个任务：…」或点击顶部「待办快批」。`,
      taskId: top[0]?.id,
    })
  }

  const handleSend = () => {
    if (!text.trim() && !attachment) return
    const payload = attachment ? { image: attachment.url, imageName: attachment.name } : {}
    runPrompt(text, payload)
    setText('')
    setAttachment(null)
    setShowImgMenu(false)
  }

  const toggleVoice = () => {
    if (recording) {
      setRecording(false)
      try {
        recogRef.current?.stop()
      } catch {}
      const dur = Math.max(2, recSec)
      const transcript = text.trim() || '查看当前有哪些待办需要我处理，并汇报电脑和机器人状态'
      setText('')
      runPrompt(transcript, { voiceSec: dur })
      return
    }
    setRecording(true)
    const SR = window.SpeechRecognition || window.webkitSpeechRecognition
    if (SR) {
      try {
        const rec = new SR()
        rec.lang = 'zh-CN'
        rec.interimResults = true
        rec.onresult = (ev) => {
          const s = Array.from(ev.results)
            .map((r) => r[0].transcript)
            .join('')
          setText(s)
        }
        rec.onerror = () => {}
        recogRef.current = rec
        rec.start()
      } catch {}
    }
  }

  return (
    <>
      {open && (
        <section className="ai-panel" aria-label="UniWorker AI 闭环助手">
          <header className="ai-hd">
            <div className="row" style={{ gap: 8 }}>
              <span className="ai-avatar">
                <Sparkles size={15} />
              </span>
              <div>
                <b>UniWorker AI 助手</b>
                <div className="sub" style={{ fontSize: 11 }}>
                  内置 uniworker-mcp / CLI 闭环
                </div>
              </div>
            </div>
            <div className="row" style={{ gap: 2 }}>
              <button aria-label="收起" onClick={() => setOpen(false)}>
                <Minimize2 size={15} />
              </button>
              <button aria-label="关闭" onClick={() => setOpen(false)}>
                <X size={15} />
              </button>
            </div>
          </header>

          <div className="ai-engine-bar">
            {currentEngine?.group === 'agent' ? <Terminal size={13} /> : <Cpu size={13} />}
            <select
              aria-label="选择 AI 助手引擎"
              value={db.copilot.engine}
              onChange={(e) => {
                db.copilot.engine = e.target.value
                appendAudit(db, '模型与引擎', 'copilot.engine.switch', 'AI 助手', 'COPILOT', `小助手引擎切换为 ${e.target.value}`)
                save(`AI 助手已切换引擎`)
              }}
            >
              {engineOptions.map((o) => (
                <option key={o.id} value={o.id}>
                  {o.label}
                </option>
              ))}
            </select>
          </div>

          <div className="ai-tabs">
            {[
              ['chat', '对话闭环'],
              ['todo', `待办快批 (${pendingTasks.length})`],
              ['tools', '内部 MCP/CLI'],
            ].map(([k, l]) => (
              <button key={k} className={tab === k ? 'on' : ''} onClick={() => setTab(k)}>
                {l}
              </button>
            ))}
          </div>

          {tab === 'chat' && (
            <>
              <div className="ai-body">
                {db.copilot.messages.map((m, i) => (
                  <div key={i} className={'ai-msg ' + m.role}>
                    {m.role === 'assistant' && (
                      <div className="ai-msg-meta">
                        <span>{m.engineLabel}</span>
                        {m.tool && (
                          <span className="ai-tool-chip">
                            <Wrench size={10} />
                            {m.tool}
                          </span>
                        )}
                      </div>
                    )}
                    {m.voiceSec && <div className="ai-voice-chip">语音 {String(m.voiceSec).padStart(2, '0')}s · 已转写</div>}
                    {m.image && (
                      <div className="ai-img-preview">
                        <img src={m.image} alt={m.imageName || '上传图片'} />
                        <span className="sub">{m.imageName}</span>
                      </div>
                    )}
                    <Markdown text={m.text} />
                    {m.taskId && (
                      <button className="mini-btn" style={{ marginTop: 6 }} onClick={() => nav('tasks', m.taskId)}>
                        打开 {m.taskId}
                        <ArrowUpRight size={12} />
                      </button>
                    )}
                    {m.runId && (
                      <button className="mini-btn" style={{ marginTop: 6 }} onClick={() => nav('runs', m.runId)}>
                        查看错误日志 {m.runId}
                        <ArrowUpRight size={12} />
                      </button>
                    )}
                    {m.createSuggestion && (
                      <button
                        className="primary"
                        style={{ marginTop: 8, width: '100%' }}
                        onClick={() => {
                          const t = createTaskFromCopilot(
                            m.createSuggestion.title,
                            m.createSuggestion.body,
                            m.createSuggestion.who,
                            false,
                          )
                          save(`已按识别结果创建 ${t.id}`)
                          nav('tasks', t.id)
                        }}
                      >
                        一键按识别结果创建任务
                      </button>
                    )}
                  </div>
                ))}
                <div ref={endRef} />
              </div>

              <div className="ai-quick">
                {['查看待办', '验收通过 UW-128', '查失败日志', '集群与机器人状态'].map((q) => (
                  <button key={q} onClick={() => runPrompt(q)}>
                    {q}
                  </button>
                ))}
              </div>

              <div className="ai-cmds">
                <button className="ai-cmds-toggle" aria-expanded={showCmds} onClick={() => setShowCmds(!showCmds)}>
                  <span className="row" style={{ gap: 6 }}>
                    <Wrench size={13} />
                    支持的命令（{INTERNAL_TOOLS.length}）
                  </span>
                  <ChevronDown size={13} className={showCmds ? 'up' : ''} />
                </button>
                {showCmds && (
                  <div className="ai-cmds-list">
                    {INTERNAL_TOOLS.map((tl) => (
                      <button
                        key={tl.name}
                        className="ai-cmd-row"
                        onClick={() => {
                          setText(tl.prompt)
                          setShowCmds(false)
                        }}
                      >
                        <b>{tl.desc}</b>
                        <code>{tl.cli}</code>
                      </button>
                    ))}
                    <div className="sub" style={{ padding: '2px 2px 0' }}>
                      点一条会把示例指令填进输入框，改完再发。也可以直接用语音或上传截图。
                    </div>
                  </div>
                )}
              </div>

              {showImgMenu && (
                <div className="ai-img-menu">
                  <button onClick={() => fileRef.current?.click()}>上传本地图片</button>
                  <button
                    onClick={() => {
                      setAttachment({ url: SAMPLE_ERR_SVG, name: '购物车超时报错截图.png' })
                      setShowImgMenu(false)
                    }}
                  >
                    示例：报错截图
                  </button>
                  <button
                    onClick={() => {
                      setAttachment({ url: SAMPLE_CHART_SVG, name: '渠道转化漏斗数据图.png' })
                      setShowImgMenu(false)
                    }}
                  >
                    示例：数据图表
                  </button>
                </div>
              )}

              <div className="ai-input">
                {attachment && (
                  <div className="ai-att-chip">
                    <ImageIcon size={13} />
                    <span className="cut">{attachment.name}</span>
                    <button onClick={() => setAttachment(null)}>
                      <X size={12} />
                    </button>
                  </div>
                )}
                {recording && (
                  <div className="ai-rec-bar">
                    <span className="ai-wave">
                      <i />
                      <i />
                      <i />
                      <i />
                    </span>
                    <span>正在聆听语音… 00:{String(recSec).padStart(2, '0')}</span>
                    <small>点击右侧按钮完成转写并发送</small>
                  </div>
                )}
                <textarea
                  aria-label="向 AI 助手发送指令"
                  placeholder="输入指令（查待办 / 派任务 / 切模型）…"
                  value={text}
                  onChange={(e) => setText(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
                      e.preventDefault()
                      handleSend()
                    }
                  }}
                />
                <div className="row">
                  <button
                    aria-label="语音输入"
                    className={recording ? 'tint' : ''}
                    onClick={toggleVoice}
                    title={recording ? '完成并发送语音' : '语音输入'}
                  >
                    {recording ? <MicOff size={15} /> : <Mic size={15} />}
                  </button>
                  <button aria-label="上传图片" onClick={() => setShowImgMenu(!showImgMenu)} title="图片与数据识别">
                    <ImageIcon size={15} />
                  </button>
                  <input
                    ref={fileRef}
                    type="file"
                    accept="image/*"
                    hidden
                    onChange={(e) => {
                      const f = e.target.files?.[0]
                      if (!f) return
                      const reader = new FileReader()
                      reader.onload = () => setAttachment({ url: reader.result, name: f.name })
                      reader.readAsDataURL(f)
                      setShowImgMenu(false)
                      e.target.value = ''
                    }}
                  />
                  <div className="space" />
                  <button className="primary" disabled={!text.trim() && !attachment} onClick={handleSend}>
                    <Send size={13} />
                    发送
                  </button>
                </div>
              </div>
            </>
          )}

          {tab === 'todo' && (
            <div className="ai-body">
              {pendingTasks.length === 0 ? (
                <div className="blank">
                  <Check size={22} />
                  <h3>待办已全部清零</h3>
                </div>
              ) : (
                pendingTasks.slice(0, 12).map((t) => (
                  <div key={t.id} className="ai-todo-item">
                    <div className="row between">
                      <span className={'status s' + states[t.s]}>{states[t.s]}</span>
                      <span className="sub">{t.id}</span>
                    </div>
                    <b style={{ display: 'block', margin: '5px 0' }}>{t.name}</b>
                    <div className="row" style={{ gap: 6 }}>
                      <button className="outline" onClick={() => nav('tasks', t.id)}>
                        查看详情
                      </button>
                      {t.s === 4 && (
                        <button
                          className="primary"
                          onClick={() => {
                            t.s = 5
                            t.events.push({ by: '林知夏（小窗快批）', time: now(), body: `验收通过 v${t.rev}` })
                            appendAudit(db, '任务与验收', 'copilot.quick_approve', '任务', t.id, `AI 小窗快捷验收通过 ${t.id}`)
                            save(`已验收 ${t.id}`)
                          }}
                        >
                          验收通过
                        </button>
                      )}
                      {t.s === 3 && (
                        <button
                          className="primary"
                          onClick={() => {
                            t.s = 1
                            t.events.push({ by: '林知夏（小窗快批）', time: now(), body: '允许本次高风险执行' })
                            appendAudit(db, '高危审批', 'copilot.quick_allow', '任务', t.id, `AI 小窗快捷放行 ${t.id}`, '高危')
                            save(`已允许执行 ${t.id}`)
                          }}
                        >
                          允许执行
                        </button>
                      )}
                    </div>
                  </div>
                ))
              )}
            </div>
          )}

          {tab === 'tools' && (
            <div className="ai-body">
              <div className="sub" style={{ marginBottom: 8 }}>
                点击任意内部 MCP 工具可一键填入示例指令运行。
              </div>
              {INTERNAL_TOOLS.map((tl) => (
                <button
                  key={tl.name}
                  className="ai-tool-row"
                  onClick={() => {
                    setTab('chat')
                    runPrompt(tl.prompt)
                  }}
                >
                  <div className="row between">
                    <b>{tl.name}</b>
                    <ArrowUpRight size={13} />
                  </div>
                  <div className="sub">{tl.desc}</div>
                  <code>{tl.cli}</code>
                </button>
              ))}
            </div>
          )}
        </section>
      )}

      <button
        className={'ai-orb ' + (open ? 'is-open' : '')}
        aria-label={open ? '收起 AI 助手' : '打开 AI 助手'}
        title="UniWorker AI 助手（Alt + J）"
        onClick={() => setOpen(!open)}
      >
        {open ? <X size={21} /> : <Sparkles size={21} />}
        {!open && pendingTasks.length > 0 && <span className="ai-orb-badge">{pendingTasks.length}</span>}
      </button>
    </>
  )
}
