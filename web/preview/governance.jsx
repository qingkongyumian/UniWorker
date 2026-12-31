import { useState, useRef } from 'react'
import {
  Search,
  Plus,
  Check,
  X,
  Play,
  RotateCcw,
  KeyRound,
  Cpu,
  Terminal,
  Zap,
  MessageSquare,
  Bot,
  ShieldCheck,
  Copy,
  Download,
  Palette,
  Users,
  FileSearch,
  Smartphone,
  ChevronRight,
  ChevronLeft,
  SquarePen,
  Radio,
  Sparkles,
  Trash2,
} from 'lucide-react'
import { appendAudit, now } from './model'

const PLAT_LABELS = {
  feishu: '飞书',
  dingtalk: '钉钉',
  wecom: '企业微信',
}

const PLAT_COLORS = {
  feishu: '#0089ff',
  dingtalk: '#1677ff',
  wecom: '#07c160',
}

function matches(v, q) {
  return q
    .trim()
    .toLowerCase()
    .split(/\s+/)
    .filter(Boolean)
    .every((w) => JSON.stringify(v).toLowerCase().includes(w))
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

function Badge({ v }) {
  return <span className={'status s' + v}>{v}</span>
}

function SearchBox({ value, onChange, placeholder = '搜索' }) {
  return (
    <div className="query">
      <Search size={15} />
      <input
        type="search"
        aria-label={placeholder}
        placeholder={placeholder}
        value={value}
        onChange={(e) => onChange(e.target.value)}
      />
    </div>
  )
}

export function ModelsEngineView({ db, save, notify }) {
  const [tab, setTab] = useState('providers')
  const [q, setQ] = useState('')
  const [editing, setEditing] = useState(null)
  const [agentEdit, setAgentEdit] = useState(null)
  const r = db.modelRouting

  const allModelOpts = db.providers
    .filter((p) => p.enabled)
    .flatMap((p) => p.models.map((m) => ({ id: `${p.id}:${m}`, label: `${p.name} / ${m}`, provider: p })))

  const updateRoute = (field, val, label) => {
    r[field] = val
    if (field === 'primary') db.copilot.engine = val
    appendAudit(db, '模型与引擎', 'model.routing.switch', '模型路由', field.toUpperCase(), `将${label}切换为 ${val}`, '关注')
    save(`已更新${label}`)
  }

  const probeProvider = (p) => {
    const jitter = Math.max(42, Math.round(p.latencyMs + (Math.random() - 0.5) * 40))
    p.latencyMs = jitter
    appendAudit(db, '模型与引擎', 'model.provider.probe', '模型厂商', p.id, `连通性探测 ${p.name}：${jitter} ms`)
    save(`${p.name} 探测成功 · ${jitter} ms`)
  }

  const submitProvider = (e) => {
    e.preventDefault()
    const v = Object.fromEntries(new FormData(e.target))
    const models = String(v.models || '')
      .split(/[,，\s]+/)
      .map((x) => x.trim())
      .filter(Boolean)
    const capabilities = String(v.capabilities || '文本推理')
      .split(/[,，]+/)
      .map((x) => x.trim())
      .filter(Boolean)
    if (editing.id) {
      Object.assign(editing, {
        name: v.name.trim(),
        vendor: v.vendor.trim(),
        baseUrl: v.baseUrl.trim(),
        models: models.length ? models : editing.models,
        capabilities,
        note: v.note.trim(),
      })
      if (v.apiKey && String(v.apiKey).trim()) {
        const raw = String(v.apiKey).trim()
        editing.keyMask = raw.slice(0, 6) + '••••' + raw.slice(-4)
      }
      appendAudit(db, '模型与引擎', 'model.provider.update', '模型厂商', editing.id, `更新厂商配置 ${editing.name}`, '关注')
      save('已保存模型厂商')
    } else {
      const id = 'PRV-' + (db.providers.length + 1)
      const raw = String(v.apiKey || '').trim()
      db.providers.unshift({
        id,
        name: v.name.trim(),
        vendor: v.vendor.trim() || 'Custom',
        baseUrl: v.baseUrl.trim(),
        keyMask: raw ? raw.slice(0, 6) + '••••' + raw.slice(-4) : '未填写密钥',
        models: models.length ? models : ['custom-model'],
        capabilities,
        enabled: true,
        latencyMs: 120,
        note: v.note.trim() || '自定义 OpenAI / Anthropic 兼容接口',
      })
      appendAudit(db, '模型与引擎', 'model.provider.create', '模型厂商', id, `接入新模型厂商 ${v.name.trim()}`, '关注')
      save('已接入新模型厂商')
    }
    setEditing(null)
  }

  const submitAgent = (e) => {
    e.preventDefault()
    const v = Object.fromEntries(new FormData(e.target))
    Object.assign(agentEdit, {
      credentialMode: v.credentialMode,
      providerId: v.providerId,
      sandboxDir: v.sandboxDir.trim(),
      slots: Number(v.slots) || 4,
    })
    appendAudit(
      db,
      '模型与引擎',
      'server.agent.config',
      '服务端 Agent',
      agentEdit.id,
      `更新 ${agentEdit.name} 凭证模式=${v.credentialMode}，绑定厂商=${v.providerId}`,
      '关注',
    )
    save('已保存服务端 Agent 配置')
    setAgentEdit(null)
  }

  const providers = db.providers.filter((p) => !q || matches(p, q))
  const sAgents = db.serverAgents.filter((a) => !q || matches(a, q))

  return (
    <div className="pad gov-pad">
      <div className="row between" style={{ flexWrap: 'wrap', gap: 10 }}>
        <div>
          <h1 style={{ margin: '0 0 4px' }}>模型与服务端执行引擎</h1>
          <p className="sub" style={{ margin: 0 }}>
            UniWorker 服务端支持同时接入多家模型厂商 API，并协同调度部署服务器本机安装的 CLI Agent（如 Claude Code、Codex），随时一键切换。
          </p>
        </div>
        <button
          className="primary"
          onClick={() =>
            setEditing({ name: '', vendor: 'OpenAI Compatible', baseUrl: 'https://', apiKey: '', models: '', capabilities: '文本推理', note: '' })
          }
        >
          <Plus size={15} />
          接入模型厂商
        </button>
      </div>

      <section className="gov-card routing-card">
        <div className="row between" style={{ marginBottom: 10, flexWrap: 'wrap', gap: 8 }}>
          <b className="row" style={{ gap: 6 }}>
            <Zap size={16} color="#5661c9" />
            当前生效的全局路由（即时同步至右下角 AI 助手与任务引擎）
          </b>
          <span className="status s已启用">热切换 · 无需重启服务</span>
        </div>
        <div className="routing-grid">
          <label>
            <span>主推理模型</span>
            <select value={r.primary} onChange={(e) => updateRoute('primary', e.target.value, '主推理模型')}>
              {allModelOpts.map((o) => (
                <option key={o.id} value={o.id}>
                  {o.label}
                </option>
              ))}
            </select>
          </label>
          <label>
            <span>备选回退模型</span>
            <select value={r.fallback} onChange={(e) => updateRoute('fallback', e.target.value, '备选回退模型')}>
              {allModelOpts.map((o) => (
                <option key={o.id} value={o.id}>
                  {o.label}
                </option>
              ))}
            </select>
          </label>
          <label>
            <span>视觉 / 图片识别模型</span>
            <select value={r.multimodal} onChange={(e) => updateRoute('multimodal', e.target.value, '视觉多模态模型')}>
              {allModelOpts.map((o) => (
                <option key={o.id} value={o.id}>
                  {o.label}
                </option>
              ))}
            </select>
          </label>
          <label>
            <span>语音转写模型</span>
            <select value={r.speech} onChange={(e) => updateRoute('speech', e.target.value, '语音转写模型')}>
              {allModelOpts.map((o) => (
                <option key={o.id} value={o.id}>
                  {o.label}
                </option>
              ))}
            </select>
          </label>
          <label>
            <span>默认协同服务端 Agent</span>
            <select
              value={r.defaultServerAgent}
              onChange={(e) => updateRoute('defaultServerAgent', e.target.value, '默认协同服务端 Agent')}
            >
              {db.serverAgents
                .filter((a) => a.enabled)
                .map((a) => (
                  <option key={a.id} value={a.id}>
                    {a.name}
                  </option>
                ))}
            </select>
          </label>
        </div>
        <div className="hint-line">{r.strategy}</div>
      </section>

      <div className="row between" style={{ flexWrap: 'wrap', gap: 10, margin: '14px 0 10px' }}>
        <div className="tab8" style={{ margin: 0, borderBottom: 0 }}>
          <button className={tab === 'providers' ? 'on' : ''} onClick={() => setTab('providers')}>
            大模型厂商 API ({db.providers.length})
          </button>
          <button className={tab === 'agents' ? 'on' : ''} onClick={() => setTab('agents')}>
            部署服务器本机 Agent ({db.serverAgents.length})
          </button>
        </div>
        <SearchBox value={q} onChange={setQ} placeholder={tab === 'providers' ? '搜索厂商、模型或地址' : '搜索服务端 Agent 或命令'} />
      </div>

      {tab === 'providers' ? (
        <div className="provider-grid">
          {providers.map((p) => {
            const isPrimary = r.primary.startsWith(p.id + ':')
            return (
              <article key={p.id} className={'gov-card provider-card ' + (isPrimary ? 'is-primary' : '')}>
                <div className="row between">
                  <div className="row" style={{ gap: 8 }}>
                    <Cpu size={17} color={isPrimary ? '#5661c9' : '#5c6578'} />
                    <b>{p.name}</b>
                    {isPrimary && <span className="hit-tag">当前主模型</span>}
                  </div>
                  <Badge v={p.enabled ? '已启用' : '已暂停'} />
                </div>
                <div className="sub" style={{ marginTop: 4 }}>
                  {p.note} · 延迟 <b>{p.latencyMs} ms</b>
                </div>
                <div className="mono-line">{p.baseUrl}</div>
                <div className="row sub" style={{ gap: 6, margin: '6px 0' }}>
                  <KeyRound size={13} />
                  <span>API Key（AES-256-GCM 加密存储）：</span>
                  <code>{p.keyMask}</code>
                </div>
                <div className="row" style={{ flexWrap: 'wrap', gap: 5, margin: '8px 0' }}>
                  {p.models.map((m) => {
                    const key = `${p.id}:${m}`
                    const active = r.primary === key
                    return (
                      <button
                        key={m}
                        className={'chip-btn ' + (active ? 'on' : '')}
                        onClick={() => updateRoute('primary', key, '主推理模型')}
                        title="点击设为主推理模型"
                      >
                        {active && <Check size={12} />}
                        {m}
                      </button>
                    )
                  })}
                </div>
                <div className="row between" style={{ marginTop: 10, paddingTop: 10, borderTop: '1px solid var(--edge)' }}>
                  <div className="row" style={{ gap: 5, flexWrap: 'wrap' }}>
                    {p.capabilities.map((c) => (
                      <span key={c} className="node-kind">
                        {c}
                      </span>
                    ))}
                  </div>
                  <div className="row" style={{ gap: 4 }}>
                    <button className="outline" onClick={() => probeProvider(p)}>
                      <Radio size={13} />
                      测速
                    </button>
                    <button
                      className="outline"
                      onClick={() => setEditing(p)}
                    >
                      <SquarePen size={13} />
                      配置
                    </button>
                    <button
                      className="outline"
                      onClick={() => {
                        p.enabled = !p.enabled
                        appendAudit(db, '模型与引擎', 'model.provider.toggle', '模型厂商', p.id, `${p.enabled ? '启用' : '停用'} ${p.name}`)
                        save(p.enabled ? `已启用 ${p.name}` : `已停用 ${p.name}`)
                      }}
                    >
                      {p.enabled ? '停用' : '启用'}
                    </button>
                  </div>
                </div>
              </article>
            )
          })}
        </div>
      ) : (
        <div className="provider-grid">
          {sAgents.map((a) => {
            const boundProv = db.providers.find((p) => p.id === a.providerId)
            const isDef = r.defaultServerAgent === a.id
            return (
              <article key={a.id} className={'gov-card provider-card ' + (isDef ? 'is-primary' : '')}>
                <div className="row between">
                  <div className="row" style={{ gap: 8 }}>
                    <Terminal size={17} color="#5661c9" />
                    <b>{a.name}</b>
                    {isDef && <span className="hit-tag">默认协同</span>}
                  </div>
                  <Badge v={a.enabled ? '已启用' : '已暂停'} />
                </div>
                <p className="sub" style={{ margin: '6px 0' }}>
                  {a.desc}
                </p>
                <div className="kv-mini">
                  <span>可执行路径</span>
                  <code>{a.path} ({a.version})</code>
                  <span>沙盒目录</span>
                  <code>{a.sandboxDir}</code>
                  <span>凭证注入模式</span>
                  <span>
                    {a.credentialMode === 'inject_server_key'
                      ? `一键复用服务端 ${boundProv?.name || ''} API Key`
                      : a.credentialMode === 'follow_primary'
                        ? '跟随服务端当前主模型 API'
                        : '使用宿主机本地独立登录态'}
                  </span>
                  <span>并发槽位</span>
                  <span>
                    {a.activeSlots} / {a.slots}
                  </span>
                </div>
                <div className="row between" style={{ marginTop: 10, paddingTop: 10, borderTop: '1px solid var(--edge)' }}>
                  <span className="node-kind">{a.kind}</span>
                  <div className="row" style={{ gap: 5 }}>
                    <button
                      className="outline"
                      onClick={() => {
                        appendAudit(db, '模型与引擎', 'server.agent.test', '服务端 Agent', a.id, `联调测试 ${a.name} 通过（响应 380 ms）`)
                        notify(`${a.name} 联调正常 · 响应 380 ms`)
                        save()
                      }}
                    >
                      <Play size={13} />
                      联调测试
                    </button>
                    {a.id !== 'SRV-AG-0' && (
                      <button className="outline" onClick={() => setAgentEdit(a)}>
                        <KeyRound size={13} />
                        注入 Key / 配置
                      </button>
                    )}
                    {!isDef && (
                      <button className="primary" onClick={() => updateRoute('defaultServerAgent', a.id, '默认协同服务端 Agent')}>
                        设为默认
                      </button>
                    )}
                  </div>
                </div>
              </article>
            )
          })}
        </div>
      )}

      {editing && (
        <div className="modal-shade" onClick={() => setEditing(null)}>
          <form className="modal-card" onSubmit={submitProvider} onClick={(e) => e.stopPropagation()}>
            <div className="row between" style={{ marginBottom: 10 }}>
              <h2>{editing.id ? `配置 ${editing.name}` : '接入新模型厂商 API'}</h2>
              <button type="button" onClick={() => setEditing(null)}>
                <X />
              </button>
            </div>
            <div className="fields">
              <label>
                展示名称
                <input name="name" required defaultValue={editing.name} placeholder="如 OpenRouter / 硅基流动" />
              </label>
              <label>
                厂商标识
                <input name="vendor" defaultValue={editing.vendor} placeholder="OpenAI Compatible" />
              </label>
            </div>
            <label>
              API 根地址（Base URL）
              <input name="baseUrl" required defaultValue={editing.baseUrl} placeholder="https://api.example.com/v1" />
            </label>
            <label>
              API Key（加密保存，留空则沿用现有密钥）
              <input
                name="apiKey"
                type="password"
                autoComplete="new-password"
                placeholder={editing.keyMask ? `当前：${editing.keyMask}` : 'sk-...'}
              />
            </label>
            <label>
              模型列表（逗号分隔）
              <input
                name="models"
                required
                defaultValue={Array.isArray(editing.models) ? editing.models.join(', ') : editing.models}
                placeholder="gpt-5.4, claude-sonnet-4-6"
              />
            </label>
            <label>
              能力标签（逗号分隔）
              <input
                name="capabilities"
                defaultValue={Array.isArray(editing.capabilities) ? editing.capabilities.join(', ') : editing.capabilities}
                placeholder="文本推理, 视觉图像, 语音转写"
              />
            </label>
            <label>
              备注说明
              <input name="note" defaultValue={editing.note} />
            </label>
            <div className="row end8">
              <button type="button" onClick={() => setEditing(null)}>
                取消
              </button>
              <button type="submit" className="primary">
                保存配置
              </button>
            </div>
          </form>
        </div>
      )}

      {agentEdit && (
        <div className="modal-shade" onClick={() => setAgentEdit(null)}>
          <form className="modal-card" onSubmit={submitAgent} onClick={(e) => e.stopPropagation()}>
            <div className="row between" style={{ marginBottom: 10 }}>
              <h2>配置 {agentEdit.name}</h2>
              <button type="button" onClick={() => setAgentEdit(null)}>
                <X />
              </button>
            </div>
            <label>
              凭证来源
              <select name="credentialMode" defaultValue={agentEdit.credentialMode}>
                <option value="inject_server_key">一键注入并复用服务端 API Key（推荐）</option>
                <option value="host_local_auth">使用部署服务器本地独立登录态 / 环境变量</option>
              </select>
            </label>
            <label>
              关联服务端模型厂商
              <select name="providerId" defaultValue={agentEdit.providerId}>
                {db.providers.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name}（{p.keyMask}）
                  </option>
                ))}
              </select>
            </label>
            <div className="fields">
              <label>
                沙盒工作目录
                <input name="sandboxDir" defaultValue={agentEdit.sandboxDir} />
              </label>
              <label>
                最大并发槽位
                <input name="slots" type="number" min="1" max="32" defaultValue={agentEdit.slots} />
              </label>
            </div>
            <div className="row end8">
              <button type="button" onClick={() => setAgentEdit(null)}>
                取消
              </button>
              <button type="submit" className="primary">
                保存配置
              </button>
            </div>
          </form>
        </div>
      )}
    </div>
  )
}

export function ChannelsView({ db, save, notify, nav }) {
  const [q, setQ] = useState('')
  const [plat, setPlat] = useState('')
  const [editing, setEditing] = useState(null)
  const [mapInput, setMapInput] = useState({})

  const list = db.channels.filter((c) => {
    if (plat && c.channel !== plat) return false
    if (q && !matches([c, db.staff.find((s) => s.id === c.defaultEmployeeId)?.name], q)) return false
    return true
  })

  const simulateDispatch = (ch) => {
    const emp = db.staff.find((s) => s.id === ch.defaultEmployeeId) || db.staff[0]
    const id = 'UW-' + (129 + db.tasks.length - 110)
    db.tasks.unshift({
      id,
      name: `[${PLAT_LABELS[ch.channel]}] 来自群聊 @${ch.name} 的协同请求`,
      who: emp.id,
      project: db.projects[0].id,
      body: `来源渠道：**${PLAT_LABELS[ch.channel]}**（${ch.name} / ${ch.appOrBotId}）\n触发方式：群聊 @机器人 消息自动转入任务队列\n\n用户原话：@${ch.name} 帮我整理一份今天上午的关键数据简报并回传群聊卡片。`,
      text: '',
      s: 0,
      time: now(),
      priority: '高',
      due: '2027-01-02',
      plan: '',
      events: [{ by: 'IM 网关', time: now(), body: `由 ${ch.name} 接收外部消息并自动建单，已关联数字员工 ${emp.name}` }],
      versions: [],
      rev: 0,
      approval: '',
      draft: '',
    })
    ch.messagesReceivedCnt = (ch.messagesReceivedCnt || 0) + 1
    appendAudit(db, '消息机器人', 'channel.im.dispatch', '任务', id, `通过 ${ch.name} 群聊 @消息自动创建任务 ${id}`)
    save(`已模拟派单并创建 ${id}`)
    nav('tasks', id)
  }

  const submitChannel = (e) => {
    e.preventDefault()
    const v = Object.fromEntries(new FormData(e.target))
    if (editing.id) {
      Object.assign(editing, {
        channel: v.channel,
        name: v.name.trim(),
        appOrBotId: v.appOrBotId.trim(),
        defaultEmployeeId: v.defaultEmployeeId,
        routeMode: v.routeMode,
        connMode: v.connMode,
        groupTrigger: v.groupTrigger.trim(),
        cardApproval: v.cardApproval === 'on',
      })
      if (v.secret) editing.secretConfigured = true
      appendAudit(db, '消息机器人', 'channel.im.update', 'IM 机器人', editing.id, `更新 ${editing.name} 绑定关系`)
      save('已保存机器人配置')
    } else {
      const id = 'IMB-' + (101 + db.channels.length)
      db.channels.unshift({
        id,
        channel: v.channel,
        name: v.name.trim(),
        appOrBotId: v.appOrBotId.trim(),
        secretConfigured: Boolean(v.secret),
        defaultEmployeeId: v.defaultEmployeeId,
        routeMode: v.routeMode,
        connMode: v.connMode,
        groupTrigger: v.groupTrigger.trim() || '仅 @ 机器人时响应并支持自动建单',
        cardApproval: v.cardApproval === 'on',
        enabled: true,
        status: v.connMode.includes('Stream') ? '长连接已就绪' : '回调正常',
        messagesReceivedCnt: 0,
        mappings: [],
      })
      appendAudit(db, '消息机器人', 'channel.im.create', 'IM 机器人', id, `接入 ${PLAT_LABELS[v.channel]} 机器人 ${v.name.trim()}`, '关注')
      save('已接入机器人并同步到数字员工工牌')
    }
    setEditing(null)
  }

  const addMapping = (ch) => {
    const ext = (mapInput[ch.id + ':ext'] || '').trim()
    const usr = (mapInput[ch.id + ':usr'] || '林知夏').trim()
    if (!ext) return notify('请填写外部平台用户 ID')
    ch.mappings = ch.mappings || []
    ch.mappings.push({ external: ext, user: usr, role: '成员' })
    setMapInput({ ...mapInput, [ch.id + ':ext']: '' })
    appendAudit(db, '消息机器人', 'channel.im.map_user', 'IM 机器人', ch.id, `绑定外部用户 ${ext} → ${usr}`)
    save('已添加成员映射')
  }

  return (
    <div className="pad gov-pad">
      <div className="row between" style={{ flexWrap: 'wrap', gap: 10 }}>
        <div>
          <h1 style={{ margin: '0 0 4px' }}>企业消息机器人（飞书 / 钉钉 / 企业微信）</h1>
          <p className="sub" style={{ margin: 0 }}>
            支持 Stream 长连接免公网 IP 接入。绑定的专属机器人会实时亮在对应<strong>数字员工 3D 工牌</strong>上，群聊 @机器人 可直接建单并回写审批卡片。
          </p>
        </div>
        <button
          className="primary"
          onClick={() =>
            setEditing({
              channel: 'feishu',
              name: '',
              appOrBotId: '',
              defaultEmployeeId: db.staff[0].id,
              routeMode: 'per_employee',
              connMode: '长连接 Stream（免公网）',
              groupTrigger: '仅 @ 机器人时响应并支持自动建单',
              cardApproval: true,
            })
          }
        >
          <Plus size={15} />
          接入机器人
        </button>
      </div>

      <div className="tools" style={{ paddingInline: 0, borderBottom: 0 }}>
        <SearchBox value={q} onChange={setQ} placeholder="搜索机器人名称、AppID 或关联员工" />
        <div className="seg8">
          {[
            ['', '全部平台'],
            ['feishu', '飞书'],
            ['dingtalk', '钉钉'],
            ['wecom', '企业微信'],
          ].map(([val, lbl]) => (
            <button key={val} className={plat === val ? 'chosen' : ''} onClick={() => setPlat(val)}>
              {lbl}
            </button>
          ))}
        </div>
      </div>

      <div className="provider-grid">
        {list.map((ch) => {
          const emp = db.staff.find((s) => s.id === ch.defaultEmployeeId)
          return (
            <article key={ch.id} className="gov-card provider-card">
              <div className="row between">
                <div className="row" style={{ gap: 8 }}>
                  <span className="plat-dot" style={{ background: PLAT_COLORS[ch.channel] }}>
                    {PLAT_LABELS[ch.channel][0]}
                  </span>
                  <div>
                    <b>{ch.name}</b>
                    <div className="sub">
                      {ch.appOrBotId} · {ch.connMode}
                    </div>
                  </div>
                </div>
                <Badge v={ch.enabled ? '已启用' : '已暂停'} />
              </div>

              <div className="kv-mini" style={{ marginTop: 10 }}>
                <span>关联数字员工</span>
                <button className="ref8" style={{ padding: 0, justifySelf: 'start' }} onClick={() => emp && nav('staff', emp.id)}>
                  {emp?.name || ch.defaultEmployeeId}
                </button>
                <span>路由模式</span>
                <span>{ch.routeMode === 'per_employee' ? '专属员工直连（1 ↔ 1）' : '工作区总前台智能分发'}</span>
                <span>群聊触发</span>
                <span>{ch.groupTrigger}</span>
                <span>累计接收消息</span>
                <span>
                  <b>{ch.messagesReceivedCnt}</b> 条 · {ch.status}
                </span>
              </div>

              <details className="mini-details">
                <summary>外部账号映射（{ch.mappings?.length || 0}）</summary>
                {(ch.mappings || []).map((m, i) => (
                  <div key={i} className="row between sub" style={{ padding: '4px 0' }}>
                    <code>{m.external}</code>
                    <span>
                      {m.user} · {m.role}
                    </span>
                  </div>
                ))}
                <div className="row" style={{ marginTop: 6, gap: 6 }}>
                  <input
                    className="inline-in"
                    placeholder="外部 open_id / userid"
                    value={mapInput[ch.id + ':ext'] || ''}
                    onChange={(e) => setMapInput({ ...mapInput, [ch.id + ':ext']: e.target.value })}
                  />
                  <select
                    className="inline-in"
                    style={{ maxWidth: 110 }}
                    value={mapInput[ch.id + ':usr'] || '林知夏'}
                    onChange={(e) => setMapInput({ ...mapInput, [ch.id + ':usr']: e.target.value })}
                  >
                    {db.members.map((u) => (
                      <option key={u.id}>{u.name}</option>
                    ))}
                  </select>
                  <button className="outline" onClick={() => addMapping(ch)}>
                    绑定
                  </button>
                </div>
              </details>

              <div className="row between" style={{ marginTop: 10, paddingTop: 10, borderTop: '1px solid var(--edge)' }}>
                <button className="primary" onClick={() => simulateDispatch(ch)}>
                  <MessageSquare size={14} />
                  模拟群聊 @派单
                </button>
                <div className="row" style={{ gap: 5 }}>
                  <button className="outline" onClick={() => setEditing(ch)}>
                    <SquarePen size={13} />
                    编辑
                  </button>
                  <button
                    className="outline"
                    onClick={() => {
                      ch.enabled = !ch.enabled
                      appendAudit(db, '消息机器人', 'channel.im.toggle', 'IM 机器人', ch.id, `${ch.enabled ? '启用' : '停用'} ${ch.name}`)
                      save(ch.enabled ? '已启用机器人' : '已暂停机器人')
                    }}
                  >
                    {ch.enabled ? '暂停' : '启用'}
                  </button>
                </div>
              </div>
            </article>
          )
        })}
      </div>

      {editing && (
        <div className="modal-shade" onClick={() => setEditing(null)}>
          <form className="modal-card" onSubmit={submitChannel} onClick={(e) => e.stopPropagation()}>
            <div className="row between" style={{ marginBottom: 10 }}>
              <h2>{editing.id ? '编辑机器人接入' : '接入企业消息机器人'}</h2>
              <button type="button" onClick={() => setEditing(null)}>
                <X />
              </button>
            </div>
            <div className="fields">
              <label>
                平台类型
                <select name="channel" defaultValue={editing.channel}>
                  <option value="feishu">飞书</option>
                  <option value="dingtalk">钉钉</option>
                  <option value="wecom">企业微信</option>
                </select>
              </label>
              <label>
                连接方式
                <select name="connMode" defaultValue={editing.connMode}>
                  <option value="长连接 Stream（免公网）">长连接 Stream（免公网）</option>
                  <option value="Webhook 加密回调">Webhook 加密回调</option>
                </select>
              </label>
            </div>
            <label>
              机器人名称
              <input name="name" required defaultValue={editing.name} placeholder="如：飞书 · 合同预审助手" />
            </label>
            <div className="fields">
              <label>
                App ID / Bot ID
                <input name="appOrBotId" required defaultValue={editing.appOrBotId} />
              </label>
              <label>
                App Secret（加密存储）
                <input name="secret" type="password" placeholder={editing.secretConfigured ? '留空沿用已有密钥' : '填写密钥'} />
              </label>
            </div>
            <div className="fields">
              <label>
                关联数字员工
                <select name="defaultEmployeeId" defaultValue={editing.defaultEmployeeId}>
                  {db.staff.map((s) => (
                    <option key={s.id} value={s.id}>
                      {s.id} · {s.name}
                    </option>
                  ))}
                </select>
              </label>
              <label>
                路由模式
                <select name="routeMode" defaultValue={editing.routeMode}>
                  <option value="per_employee">专属员工直连（工牌点亮徽标）</option>
                  <option value="workspace_router">工作区总前台智能分发</option>
                </select>
              </label>
            </div>
            <label>
              群聊触发规则
              <input name="groupTrigger" defaultValue={editing.groupTrigger} />
            </label>
            <label className="row" style={{ gap: 8, marginTop: 6 }}>
              <input type="checkbox" name="cardApproval" defaultChecked={editing.cardApproval !== false} />
              <span>启用互动审批卡片回写（可在群聊里直接点击放行/拒绝）</span>
            </label>
            <div className="row end8">
              <button type="button" onClick={() => setEditing(null)}>
                取消
              </button>
              <button type="submit" className="primary">
                保存并应用
              </button>
            </div>
          </form>
        </div>
      )}
    </div>
  )
}

export function RedactionView({ db, save }) {
  const [q, setQ] = useState('')
  const [cat, setCat] = useState('')
  const [sample, setSample] = useState(
    '客户王五手机 13812345678，身份证 330106199001012345，测试密钥 sk-ant-api03-DemoSecretKey1234567890，连接串 postgres://app:SuperPass99@10.0.1.9:5432/sales',
  )
  const [editing, setEditing] = useState(null)

  const cats = [...new Set(db.redactionRules.map((r) => r.category))]
  const list = db.redactionRules.filter((r) => (!cat || r.category === cat) && (!q || matches(r, q)))

  let masked = sample
  let hitCount = 0
  db.redactionRules.forEach((rule) => {
    if (!rule.enabled) return
    try {
      const re = new RegExp(rule.pattern, 'g')
      masked = masked.replace(re, (...args) => {
        hitCount++
        return rule.replacement.replace('$1', args[1] || '')
      })
    } catch {}
  })

  const submitRule = (e) => {
    e.preventDefault()
    const v = Object.fromEntries(new FormData(e.target))
    if (editing.id) {
      Object.assign(editing, {
        name: v.name.trim(),
        category: v.category.trim(),
        pattern: v.pattern,
        replacement: v.replacement,
        scope: v.scope,
      })
      appendAudit(db, '安全脱敏', 'guard.rule.update', '脱敏规则', editing.id, `更新脱敏规则 ${editing.name}`, '关注')
      save('已保存脱敏规则')
    } else {
      const id = 'RED-' + (db.redactionRules.length + 1)
      db.redactionRules.unshift({
        id,
        name: v.name.trim(),
        category: v.category.trim() || '自定义',
        pattern: v.pattern,
        replacement: v.replacement,
        scope: v.scope,
        hitsToday: 0,
        enabled: true,
      })
      appendAudit(db, '安全脱敏', 'guard.rule.create', '脱敏规则', id, `新增脱敏规则 ${v.name.trim()}`, '关注')
      save('已新增脱敏规则')
    }
    setEditing(null)
  }

  return (
    <div className="pad gov-pad">
      <div className="row between" style={{ flexWrap: 'wrap', gap: 10 }}>
        <div>
          <h1 style={{ margin: '0 0 4px' }}>脱敏规则与安全护栏</h1>
          <p className="sub" style={{ margin: 0 }}>
            数据在进入大模型、回传 IM 机器人或写入执行日志前均经过以下正则脱敏管道拦截。
          </p>
        </div>
        <button
          className="primary"
          onClick={() => setEditing({ name: '', category: '自定义', pattern: '', replacement: '[已脱敏]', scope: '入模 / 出站' })}
        >
          <Plus size={15} />
          新增脱敏规则
        </button>
      </div>

      <section className="gov-card" style={{ marginTop: 14 }}>
        <div className="row between" style={{ marginBottom: 8 }}>
          <b className="row" style={{ gap: 6 }}>
            <ShieldCheck size={16} color="#0e785e" />
            实时脱敏测试沙盒
          </b>
          <span className="status s成功">当前命中 {hitCount} 处敏感信息</span>
        </div>
        <div className="sandbox-grid">
          <div>
            <div className="sub" style={{ marginBottom: 4 }}>
              测试输入文本（请勿填写真实隐私）
            </div>
            <textarea className="sandbox-area" value={sample} onChange={(e) => setSample(e.target.value)} />
          </div>
          <div>
            <div className="sub" style={{ marginBottom: 4 }}>
              入模 / 出站脱敏后输出
            </div>
            <div className="sandbox-out">{masked}</div>
          </div>
        </div>
      </section>

      <div className="tools" style={{ paddingInline: 0, borderBottom: 0 }}>
        <SearchBox value={q} onChange={setQ} placeholder="搜索规则名、正则或替换标签" />
        <select value={cat} onChange={(e) => setCat(e.target.value)}>
          <option value="">全部分类</option>
          {cats.map((c) => (
            <option key={c}>{c}</option>
          ))}
        </select>
      </div>

      <div className="table-wrap">
        <table className="gtable">
          <thead>
            <tr>
              <th>规则名称</th>
              <th>分类</th>
              <th>匹配正则</th>
              <th>替换标签</th>
              <th>生效范围</th>
              <th>今日命中</th>
              <th>状态 / 操作</th>
            </tr>
          </thead>
          <tbody>
            {list.map((rule) => (
              <tr key={rule.id}>
                <td>
                  <b>{rule.name}</b>
                </td>
                <td>
                  <span className="node-kind">{rule.category}</span>
                </td>
                <td>
                  <code className="pat-code">{rule.pattern}</code>
                </td>
                <td>
                  <code>{rule.replacement}</code>
                </td>
                <td className="sub">{rule.scope}</td>
                <td>{rule.hitsToday}</td>
                <td className="row" style={{ gap: 5 }}>
                  <button
                    className={rule.enabled ? 'outline' : 'tint'}
                    onClick={() => {
                      rule.enabled = !rule.enabled
                      appendAudit(db, '安全脱敏', 'guard.rule.toggle', '脱敏规则', rule.id, `${rule.enabled ? '启用' : '暂停'} ${rule.name}`, '关注')
                      save(rule.enabled ? `已启用 ${rule.name}` : `已暂停 ${rule.name}`)
                    }}
                  >
                    {rule.enabled ? '停用' : '启用'}
                  </button>
                  <button className="outline" onClick={() => setEditing(rule)}>
                    编辑
                  </button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      {editing && (
        <div className="modal-shade" onClick={() => setEditing(null)}>
          <form className="modal-card" onSubmit={submitRule} onClick={(e) => e.stopPropagation()}>
            <div className="row between" style={{ marginBottom: 10 }}>
              <h2>{editing.id ? '编辑脱敏规则' : '新增脱敏规则'}</h2>
              <button type="button" onClick={() => setEditing(null)}>
                <X />
              </button>
            </div>
            <div className="fields">
              <label>
                规则名称
                <input name="name" required defaultValue={editing.name} />
              </label>
              <label>
                分类
                <input name="category" required defaultValue={editing.category} />
              </label>
            </div>
            <label>
              正则表达式
              <input name="pattern" required defaultValue={editing.pattern} />
            </label>
            <div className="fields">
              <label>
                替换标签
                <input name="replacement" required defaultValue={editing.replacement} />
              </label>
              <label>
                生效范围
                <input name="scope" defaultValue={editing.scope} />
              </label>
            </div>
            <div className="row end8">
              <button type="button" onClick={() => setEditing(null)}>
                取消
              </button>
              <button type="submit" className="primary">
                保存规则
              </button>
            </div>
          </form>
        </div>
      )}
    </div>
  )
}

export function BrandingView({ db, save }) {
  const [form, setForm] = useState({ ...db.branding })
  const presets = ['#5661c9', '#0d9488', '#2563eb', '#b45309', '#be185d']

  const apply = (e) => {
    e.preventDefault()
    Object.assign(db.branding, form)
    appendAudit(db, '账号与令牌', 'branding.updated', '企业定制', 'BRANDING', `更新品牌定制：${form.platformName} · ${form.orgName}（主色 ${form.accent}）`)
    save('企业定制已实时生效')
  }

  return (
    <div className="pad gov-pad">
      <h1 style={{ margin: '0 0 4px' }}>企业与品牌定制</h1>
      <p className="sub" style={{ margin: '0 0 14px' }}>
        修改平台名、企业抬头、主题强调色和数字员工工牌抬头，保存后立即同步到侧栏、工牌舞台与登录页。
      </p>
      <div className="brand-layout">
        <form className="gov-card brand-form" onSubmit={apply}>
          <div className="fields">
            <label>
              平台名称
              <input value={form.platformName} onChange={(e) => setForm({ ...form, platformName: e.target.value })} required />
            </label>
            <label>
              企业 / 组织名称
              <input value={form.orgName} onChange={(e) => setForm({ ...form, orgName: e.target.value })} required />
            </label>
            <label>
              工作区名称
              <input value={form.workspaceName} onChange={(e) => setForm({ ...form, workspaceName: e.target.value })} />
            </label>
            <label>
              工牌抬头
              <input value={form.badgeTitle} onChange={(e) => setForm({ ...form, badgeTitle: e.target.value })} />
            </label>
            <label>
              Logo 缩写（1-2 字）
              <input maxLength={2} value={form.logoText} onChange={(e) => setForm({ ...form, logoText: e.target.value })} />
            </label>
            <label>
              支持邮箱 / 联系方式
              <input value={form.support} onChange={(e) => setForm({ ...form, support: e.target.value })} />
            </label>
          </div>
          <label>
            品牌强调色
            <div className="row" style={{ gap: 8, flexWrap: 'wrap' }}>
              {presets.map((c) => (
                <button
                  type="button"
                  key={c}
                  className={'swatch ' + (form.accent === c ? 'on' : '')}
                  style={{ background: c }}
                  onClick={() => setForm({ ...form, accent: c })}
                  aria-label={c}
                />
              ))}
              <input type="color" value={form.accent} onChange={(e) => setForm({ ...form, accent: e.target.value })} />
              <code>{form.accent}</code>
            </div>
          </label>
          <label>
            副标题 / 登录标语
            <input value={form.subtitle} onChange={(e) => setForm({ ...form, subtitle: e.target.value })} />
          </label>
          <label>
            登录页公告
            <textarea value={form.notice} onChange={(e) => setForm({ ...form, notice: e.target.value })} />
          </label>
          <div className="row end8">
            <button type="submit" className="primary">
              <Palette size={15} />
              保存并实时生效
            </button>
          </div>
        </form>

        <aside className="brand-preview">
          <div className="gov-card preview-login">
            <div className="row" style={{ gap: 10, marginBottom: 12 }}>
              <div className="pv-logo" style={{ background: form.accent }}>
                {(form.logoText || 'U').slice(0, 2)}
              </div>
              <div>
                <b style={{ fontSize: 16 }}>{form.platformName || 'UniWorker'}</b>
                <div className="sub">
                  {form.orgName} · {form.workspaceName}
                </div>
              </div>
            </div>
            <p className="sub" style={{ margin: '0 0 10px' }}>
              {form.subtitle}
            </p>
            {form.notice && <div className="pv-notice">{form.notice}</div>}
            <div className="pv-btn" style={{ background: form.accent }}>
              登录工作区
            </div>
            <div className="sub" style={{ marginTop: 10, textAlign: 'center' }}>
              联系支持：{form.support}
            </div>
          </div>

          <div className="gov-card" style={{ marginTop: 12 }}>
            <div className="sub" style={{ marginBottom: 8 }}>
              数字员工工牌抬头预览
            </div>
            <div className="pv-badge-top" style={{ background: form.accent }}>
              <span>{form.badgeTitle || '数字员工工牌'}</span>
              <span>SE-001</span>
            </div>
          </div>
        </aside>
      </div>
    </div>
  )
}

const MENU_GROUPS = [
  ['工作流', [['inbox', '收件箱'], ['tasks', '全部任务'], ['chats', '私聊'], ['runs', '执行记录'], ['projects', '项目'], ['plans', '定时计划']]],
  ['团队与资源', [['staff', '数字员工'], ['hosts', '电脑'], ['agents', 'Agent'], ['mcp', 'MCP 服务'], ['skills', '技能']]],
  [
    '系统与治理',
    [['models', '模型与引擎'], ['channels', '消息机器人'], ['redaction', '脱敏规则'], ['branding', '企业定制'], ['members', '用户与角色'], ['audit', '审计记录'], ['identity', '资源标识']],
  ],
]
const LEVELS = [
  ['none', '不可见'],
  ['read', '只读'],
  ['edit', '可编辑'],
]
const SCOPES = [
  ['all', '全部数据'],
  ['dept', '本部门'],
  ['own', '仅本人'],
  ['projects', '指定项目'],
]
const SCOPE_RANK = { all: 3, dept: 2, own: 1, projects: 0 }
const scopeLabel = (s) => SCOPES.find(([k]) => k === s)?.[1] || s
const levelLabel = (l) => LEVELS.find(([k]) => k === l)?.[1] || l
const menuLabel = (key) => MENU_GROUPS.flatMap(([, items]) => items).find(([k]) => k === key)?.[1] || key

export function MembersView({ db, save }) {
  const [tab, setTab] = useState('roles')
  const [roleId, setRoleId] = useState('')
  const [q, setQ] = useState('')
  const [page, setPage] = useState(0)
  const [open, setOpen] = useState(false)

  const roles = db.roles || []
  const liveRoles = roles.filter((r) => !r.archived)
  const role = roles.find((r) => r.id === roleId) || roles[0]
  const membersOf = (r) => db.members.filter((m) => (m.roles || []).includes(r.id))
  const effective = (m) => {
    const mine = liveRoles.filter((r) => (m.roles || []).includes(r.id))
    if (!mine.length) return '无角色'
    const best = mine.reduce((a, b) => (SCOPE_RANK[b.dataScope] > SCOPE_RANK[a.dataScope] ? b : a))
    if (best.dataScope !== 'projects') return scopeLabel(best.dataScope)
    const ps = [...new Set(mine.flatMap((r) => (r.dataScope === 'projects' ? r.projects || [] : [])))]
    return ps.length ? `指定项目（${ps.length} 个）` : '指定项目（未选）'
  }

  const setLevel = (key, level) => {
    if (!role || role.menus[key] === level) return
    role.menus[key] = level
    appendAudit(db, '账号与令牌', 'role.menu', '角色', role.id, `「${role.name}」菜单「${menuLabel(key)}」设为 ${levelLabel(level)}`, '关注')
    save(`「${role.name}」${menuLabel(key)}：${levelLabel(level)}`)
  }
  const setScope = (scope) => {
    if (!role || role.dataScope === scope) return
    role.dataScope = scope
    appendAudit(db, '账号与令牌', 'role.scope', '角色', role.id, `「${role.name}」数据范围改为 ${scopeLabel(scope)}`, '关注')
    save(`「${role.name}」数据范围：${scopeLabel(scope)}`)
  }
  const toggleProject = (pid) => {
    const list = role.projects || []
    role.projects = list.includes(pid) ? list.filter((x) => x !== pid) : [...list, pid]
    save(`「${role.name}」指定项目 ${role.projects.length} 个`)
  }
  const toggleMember = (m, rid) => {
    const list = m.roles || []
    const granted = !list.includes(rid)
    m.roles = granted ? [...list, rid] : list.filter((x) => x !== rid)
    const r = roles.find((x) => x.id === rid)
    appendAudit(db, '账号与令牌', 'member.role', '成员', m.id, `${granted ? '授予' : '收回'} ${m.name} 的角色「${r?.name}」`, '关注')
    save(`${m.name}：${granted ? '已授予' : '已收回'}「${r?.name}」`)
  }
  const cloneRole = () => {
    const id = 'R-' + String(roles.length + 1).padStart(2, '0')
    const copy = { ...role, id, name: `${role.name} 副本`, builtin: false, menus: { ...role.menus }, projects: [...(role.projects || [])] }
    db.roles.push(copy)
    setRoleId(id)
    appendAudit(db, '账号与令牌', 'role.create', '角色', id, `基于「${role.name}」创建角色「${copy.name}」`)
    save(`已创建角色「${copy.name}」`)
  }
  const toggleRoleArchive = () => {
    if (role.builtin) return
    role.archived = !role.archived
    appendAudit(db, '账号与令牌', `role.${role.archived ? 'archive' : 'restore'}`, '角色', role.id, `${role.archived ? '归档' : '恢复'}角色「${role.name}」（归档期间不再授予任何权限）`, '关注')
    save(`角色「${role.name}」已${role.archived ? '归档' : '恢复'}`)
  }

  const list = db.members.filter((m) => !q || matches(m, q))
  const size = 8
  const rows = list.slice(page * size, page * size + size)

  const invite = (e) => {
    e.preventDefault()
    const v = Object.fromEntries(new FormData(e.target))
    const id = 'U-' + String(db.members.length + 1).padStart(2, '0')
    const rid = v.role
    db.members.unshift({
      id,
      name: v.name.trim(),
      email: v.email.trim(),
      dept: v.dept.trim() || '业务团队',
      role: roles.find((r) => r.id === rid)?.name || '普通成员',
      roles: [rid],
      status: '已启用',
      scope: v.scope.trim() || '按角色授权',
      lastLogin: '待首次登录',
    })
    appendAudit(db, '账号与令牌', 'member.invite', '成员', id, `添加成员 ${v.name.trim()}（${roles.find((r) => r.id === rid)?.name}）`)
    save(`已添加成员 ${v.name.trim()}`)
    setOpen(false)
  }

  return (
    <div className="pad gov-pad">
      <div className="row between" style={{ flexWrap: 'wrap', gap: 10 }}>
        <div>
          <h1 style={{ margin: '0 0 4px' }}>用户与角色</h1>
          <p className="sub" style={{ margin: 0 }}>
            角色决定能看到哪些菜单、能改哪些东西，以及能查到谁的数据。成员可以叠加多个角色，权限取并集。
          </p>
        </div>
        <button className="primary" onClick={() => setOpen(true)}>
          <Plus size={15} />
          添加成员
        </button>
      </div>

      <div className="tab8" style={{ marginTop: 14 }}>
        {[
          ['roles', '角色与授权'],
          ['members', `成员（${db.members.length}）`],
        ].map(([k, l]) => (
          <button key={k} className={tab === k ? 'on' : ''} onClick={() => setTab(k)}>
            {l}
          </button>
        ))}
      </div>

      {tab === 'roles' ? (
        roles.length && role ? (
          <>
            <div className="seg8 rm-switch" role="tablist" aria-label="角色">
              {roles.map((r) => (
                <button key={r.id} role="tab" aria-selected={r.id === role.id} className={(r.id === role.id ? 'chosen ' : '') + (r.archived ? 'off' : '')} onClick={() => setRoleId(r.id)}>
                  {r.name}
                  <span className="rm-count">{membersOf(r).length}</span>
                </button>
              ))}
            </div>

            <div className="rm-main">
              <section className="gov-card">
                <div className="row between" style={{ alignItems: 'flex-start' }}>
                  <div style={{ minWidth: 0 }}>
                    <b style={{ fontSize: 15 }}>{role.name}</b>
                    {role.builtin && <span className="node-kind" style={{ marginLeft: 8 }}>内置</span>}
                    {role.archived && <span className="node-kind" style={{ marginLeft: 8 }}>已归档</span>}
                    <div className="sub" style={{ marginTop: 4 }}>
                      {role.desc}
                    </div>
                  </div>
                  <div className="row" style={{ gap: 6, flex: 'none' }}>
                    <button className="outline" onClick={cloneRole}>
                      <Copy size={13} />
                      复制为新角色
                    </button>
                    {!role.builtin && (
                      <button className="outline" onClick={toggleRoleArchive}>
                        {role.archived ? '恢复角色' : '归档角色'}
                      </button>
                    )}
                  </div>
                </div>
              </section>

              <section className="gov-card">
                <b style={{ display: 'block', marginBottom: 4 }}>菜单权限</b>
                <p className="rm-note" style={{ margin: '0 0 6px' }}>
                  不可见 = 侧栏不出现；只读 = 能看不能改；可编辑 = 可以创建、修改、删除。
                </p>
                <div className="rm-menus">
                  {MENU_GROUPS.map(([group, items]) => (
                    <div key={group}>
                      <div className="rm-menu-group">{group}</div>
                      {items.map(([key, label]) => (
                        <div key={key} className="rm-menu-row">
                          <span>{label}</span>
                          <div className="seg8" role="group" aria-label={`${label} 权限`}>
                            {LEVELS.map(([lv, text]) => (
                              <button key={lv} disabled={role.archived} className={role.menus[key] === lv ? 'chosen' : ''} onClick={() => setLevel(key, lv)}>
                                {text}
                              </button>
                            ))}
                          </div>
                        </div>
                      ))}
                    </div>
                  ))}
                </div>
              </section>

              <section className="gov-card">
                <b style={{ display: 'block', marginBottom: 4 }}>数据范围</b>
                <p className="rm-note" style={{ margin: '0 0 10px' }}>
                  决定这个角色能查到哪些任务、执行记录与交付物。
                </p>
                <div className="seg8" role="group" aria-label="数据范围">
                  {SCOPES.map(([k, l]) => (
                    <button key={k} disabled={role.archived} className={role.dataScope === k ? 'chosen' : ''} onClick={() => setScope(k)}>
                      {l}
                    </button>
                  ))}
                </div>
                {role.dataScope === 'projects' && (
                  <div className="row" style={{ gap: 6, flexWrap: 'wrap', marginTop: 12 }}>
                    {db.projects.map((p) => (
                      <button key={p.id} disabled={role.archived} className={'rm-chip' + ((role.projects || []).includes(p.id) ? ' on' : '')} onClick={() => toggleProject(p.id)}>
                        {p.name}
                      </button>
                    ))}
                  </div>
                )}
              </section>

              <section className="gov-card">
                <b style={{ display: 'block', marginBottom: 8 }}>这个角色的成员（{membersOf(role).length}）</b>
                <div className="row" style={{ gap: 6, flexWrap: 'wrap' }}>
                  {db.members.map((m) => {
                    const has = (m.roles || []).includes(role.id)
                    return (
                      <button key={m.id} disabled={role.archived} className={'rm-chip' + (has ? ' on' : '')} onClick={() => toggleMember(m, role.id)} title={has ? '点击收回' : '点击授予'}>
                        {m.name}
                      </button>
                    )
                  })}
                </div>
                <p className="rm-note" style={{ margin: '10px 0 0' }}>
                  高亮 = 已授予。点一下即授予或收回，变更会写进审计记录。
                </p>
              </section>
            </div>
          </>
        ) : (
          <div className="blank">
            <h3>没有角色数据</h3>
            <p className="sub">这份数据来自旧版本，重置演示数据后即可看到角色与授权。</p>
          </div>
        )
      ) : (
        <>
          <div className="tools" style={{ paddingInline: 0, borderBottom: 0 }}>
            <SearchBox
              value={q}
              onChange={(v) => {
                setQ(v)
                setPage(0)
              }}
              placeholder="搜索姓名、邮箱或部门"
            />
          </div>
          <div className="table-wrap">
            <table className="gtable">
              <thead>
                <tr>
                  <th>成员</th>
                  <th>部门</th>
                  <th>角色（点选即授予 / 收回）</th>
                  <th>有效数据范围</th>
                  <th>最近登录</th>
                  <th>状态 / 操作</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((m) => (
                  <tr key={m.id}>
                    <td>
                      <b>{m.name}</b>
                      <div className="sub">{m.email}</div>
                    </td>
                    <td>{m.dept}</td>
                    <td>
                      <div className="row" style={{ gap: 5, flexWrap: 'wrap' }}>
                        {roles.map((r) => (
                          <button key={r.id} disabled={r.archived} className={'rm-chip' + ((m.roles || []).includes(r.id) ? ' on' : '')} onClick={() => toggleMember(m, r.id)}>
                            {r.name}
                          </button>
                        ))}
                      </div>
                    </td>
                    <td className="sub">{effective(m)}</td>
                    <td className="sub">{m.lastLogin}</td>
                    <td className="row" style={{ gap: 6 }}>
                      <Badge v={m.status} />
                      <button
                        className="outline"
                        onClick={() => {
                          m.status = m.status === '已启用' ? '已停用' : '已启用'
                          appendAudit(db, '账号与令牌', 'member.status', '成员', m.id, `${m.status === '已启用' ? '启用' : '停用'}账号 ${m.name}`, '关注')
                          save(`已${m.status === '已启用' ? '启用' : '停用'} ${m.name}`)
                        }}
                      >
                        {m.status === '已启用' ? '停用' : '启用'}
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <Pager count={list.length} size={size} page={page} set={setPage} />
        </>
      )}

      {open && (
        <div className="modal-shade" onClick={() => setOpen(false)}>
          <form className="modal-card" onSubmit={invite} onClick={(e) => e.stopPropagation()}>
            <div className="row between" style={{ marginBottom: 10 }}>
              <h2>添加工作区成员</h2>
              <button type="button" onClick={() => setOpen(false)}>
                <X />
              </button>
            </div>
            <div className="fields">
              <label>
                姓名
                <input name="name" required />
              </label>
              <label>
                部门
                <input name="dept" placeholder="如 增长数据组" />
              </label>
            </div>
            <label>
              邮箱 / 登录账号
              <input name="email" type="email" required />
            </label>
            <div className="fields">
              <label>
                角色
                <select name="role" defaultValue={roles.find((r) => r.name === '普通成员')?.id || roles[0]?.id}>
                  {roles.map((r) => (
                    <option key={r.id} value={r.id}>
                      {r.name}
                    </option>
                  ))}
                </select>
              </label>
              <label>
                备注
                <input name="scope" placeholder="如 外部审计，只读年度归档" />
              </label>
            </div>
            <div className="row end8">
              <button type="button" onClick={() => setOpen(false)}>
                取消
              </button>
              <button type="submit" className="primary">
                <Users size={14} />
                创建成员
              </button>
            </div>
          </form>
        </div>
      )}
    </div>
  )
}

export function AuditView({ db, notify }) {
  const [q, setQ] = useState('')
  const [cat, setCat] = useState('')
  const [risk, setRisk] = useState('')
  const [page, setPage] = useState(0)
  const [openId, setOpenId] = useState('')

  const cats = [...new Set(db.audits.map((a) => a.category))]
  const list = db.audits.filter((a) => (!cat || a.category === cat) && (!risk || a.risk === risk) && (!q || matches(a, q)))
  const size = 10
  const rows = list.slice(page * size, page * size + size)

  const exportCsv = () => {
    const header = ['编号', '时间', '分类', '动作', '对象类型', '对象ID', '操作人', '风险', '详情', 'IP']
    const csv = [header, ...list.map((a) => [a.id, a.time, a.category, a.action, a.targetType, a.targetId, a.actor, a.risk, a.detail, a.ip])]
      .map((r) => r.map((c) => `"${String(c).replace(/"/g, '""')}"`).join(','))
      .join('\n')
    download('uniworker-audit.csv', '\uFEFF' + csv)
    notify(`已导出 ${list.length} 条审计记录`)
  }

  return (
    <div className="pad gov-pad">
      <div className="row between" style={{ flexWrap: 'wrap', gap: 10 }}>
        <div>
          <h1 style={{ margin: '0 0 4px' }}>审计记录</h1>
          <p className="sub" style={{ margin: 0 }}>
            自动留痕模型切换、API Key 注入、IM 派单、高危授权、脱敏拦截与 AI 小助手工具调用，点击任意行可展开 JSON 上下文。
          </p>
        </div>
        <button className="outline" onClick={exportCsv}>
          <Download size={15} />
          导出 CSV
        </button>
      </div>

      <div className="tools" style={{ paddingInline: 0, borderBottom: 0 }}>
        <SearchBox
          value={q}
          onChange={(v) => {
            setQ(v)
            setPage(0)
          }}
          placeholder="搜索操作人、对象 ID、动作、详情或 IP"
        />
        <select
          value={cat}
          onChange={(e) => {
            setCat(e.target.value)
            setPage(0)
          }}
        >
          <option value="">全部分类</option>
          {cats.map((c) => (
            <option key={c}>{c}</option>
          ))}
        </select>
        <div className="seg8">
          {['', '普通', '关注', '高危'].map((r) => (
            <button
              key={r}
              className={risk === r ? 'chosen' : ''}
              onClick={() => {
                setRisk(r)
                setPage(0)
              }}
            >
              {r || '全部风险'}
            </button>
          ))}
        </div>
      </div>

      <div className="audit-list">
        {rows.map((a) => {
          const isOpen = openId === a.id
          return (
            <div key={a.id} className="audit-item">
              <button className="audit-row" onClick={() => setOpenId(isOpen ? '' : a.id)}>
                <ChevronRight size={14} style={{ transform: isOpen ? 'rotate(90deg)' : 'none', transition: 'transform .15s' }} />
                <span className={'risk-tag r' + a.risk}>{a.risk}</span>
                <span className="node-kind">{a.category}</span>
                <div className="space" style={{ minWidth: 0, textAlign: 'left' }}>
                  <b className="cut" style={{ display: 'block' }}>
                    {a.detail}
                  </b>
                  <div className="sub">
                    {a.actor} · <code>{a.action}</code> · {a.targetType} {a.targetId} · {a.ip}
                  </div>
                </div>
                <time>{a.time}</time>
              </button>
              {isOpen && <pre className="code8" style={{ margin: 0 }}>{JSON.stringify(a.payload, null, 2)}</pre>}
            </div>
          )
        })}
        {!rows.length && (
          <div className="blank">
            <FileSearch size={24} />
            <h3>没有匹配的审计记录</h3>
          </div>
        )}
      </div>
      <Pager count={list.length} size={size} page={page} set={setPage} />
    </div>
  )
}

export function AccountView({ db, save, notify, storageKey }) {
  const acc = db.account
  const [tokName, setTokName] = useState('')
  const [tokScope, setTokScope] = useState('tasks.run')
  const [revealed, setRevealed] = useState('')

  const createToken = (e) => {
    e.preventDefault()
    if (!tokName.trim()) return
    const raw = 'uw_pat_' + Math.random().toString(36).slice(2, 10) + Math.random().toString(36).slice(2, 10)
    const item = {
      id: 'PAT-' + (acc.tokens.length + 1),
      name: tokName.trim(),
      prefix: raw.slice(0, 11) + '••••',
      scope: tokScope,
      expires: '2027-02-01',
      created: '2026-12-31',
    }
    acc.tokens.unshift(item)
    setRevealed(raw)
    setTokName('')
    appendAudit(db, '账号与令牌', 'auth.pat.create', '个人令牌', item.id, `签发个人访问令牌「${item.name}」（${tokScope}）`, '关注')
    save('已签发个人访问令牌')
  }

  return (
    <div className="pad gov-pad">
      <h1 style={{ margin: '0 0 4px' }}>个人设置与安全</h1>
      <p className="sub" style={{ margin: '0 0 14px' }}>
        {acc.name} · {acc.email} · {acc.dept} · {acc.role}
      </p>

      <section className="gov-card">
        <b className="row" style={{ gap: 6, marginBottom: 8 }}>
          <Sparkles size={15} color="#5661c9" />
          交互偏好
        </b>
        <div className="fields">
          <label className="row" style={{ gap: 8 }}>
            <input
              type="checkbox"
              checked={acc.browserAlert}
              onChange={(e) => {
                acc.browserAlert = e.target.checked
                save('已更新通知偏好')
              }}
            />
            <span>后台标签页收到待验收/待授权时推送提醒</span>
          </label>
          <label className="row" style={{ gap: 8 }}>
            <input
              type="checkbox"
              checked={acc.soundAlert}
              onChange={(e) => {
                acc.soundAlert = e.target.checked
                save('已更新声音提醒偏好')
              }}
            />
            <span>AI 助手完成工具调用时播放轻量提示音</span>
          </label>
        </div>
        <div className="sub" style={{ marginTop: 8 }}>
          快捷键：<code>Ctrl + K</code> 全局搜索 · <code>Alt + J</code> 唤起右下角 AI 闭环助手
        </div>
      </section>

      <section className="gov-card" style={{ marginTop: 12 }}>
        <b className="row" style={{ gap: 6, marginBottom: 8 }}>
          <Smartphone size={15} color="#5661c9" />
          活跃登录设备（{acc.sessions.length}）
        </b>
        {acc.sessions.map((s) => (
          <div key={s.id} className="row between" style={{ padding: '8px 0', borderBottom: '1px solid var(--edge)' }}>
            <div>
              <b>{s.device}</b>
              <div className="sub">
                {s.ip} · {s.lastActive}
              </div>
            </div>
            {s.current ? (
              <span className="status s在线">当前设备</span>
            ) : (
              <button
                className="outline"
                onClick={() => {
                  acc.sessions = acc.sessions.filter((x) => x.id !== s.id)
                  appendAudit(db, '账号与令牌', 'auth.session.revoke', '登录会话', s.id, `撤销设备会话 ${s.device}`, '关注')
                  save('已撤销该设备登录态')
                }}
              >
                撤销
              </button>
            )}
          </div>
        ))}
      </section>

      <section className="gov-card" style={{ marginTop: 12 }}>
        <b className="row" style={{ gap: 6, marginBottom: 8 }}>
          <KeyRound size={15} color="#5661c9" />
          个人访问令牌（供 uniworkerctl / 外部 MCP 调用）
        </b>
        <form className="row" style={{ gap: 8, flexWrap: 'wrap', marginBottom: 10 }} onSubmit={createToken}>
          <input
            className="inline-in"
            placeholder="令牌用途名称，如：本机 Claude 联动"
            value={tokName}
            onChange={(e) => setTokName(e.target.value)}
            required
          />
          <select className="inline-in" style={{ maxWidth: 160 }} value={tokScope} onChange={(e) => setTokScope(e.target.value)}>
            <option value="tasks.run">读写与执行（tasks.run）</option>
            <option value="tasks.read">仅只读（tasks.read）</option>
          </select>
          <button type="submit" className="primary">
            <Plus size={14} />
            生成令牌
          </button>
        </form>
        {revealed && (
          <div className="pat-reveal row between">
            <div>
              <div className="sub">令牌仅显示一次，请妥善保存：</div>
              <code>{revealed}</code>
            </div>
            <button
              className="outline"
              onClick={() => copyText(revealed).then(() => notify('已复制个人令牌'))}
            >
              <Copy size={14} />
              复制
            </button>
          </div>
        )}
        {acc.tokens.map((tok) => (
          <div key={tok.id} className="row between" style={{ padding: '8px 0', borderBottom: '1px solid var(--edge)' }}>
            <div>
              <b>{tok.name}</b>
              <div className="sub">
                <code>{tok.prefix}</code> · {tok.scope} · 到期 {tok.expires}
              </div>
            </div>
            <button
              className="outline"
              onClick={() => {
                acc.tokens = acc.tokens.filter((x) => x.id !== tok.id)
                appendAudit(db, '账号与令牌', 'auth.pat.revoke', '个人令牌', tok.id, `吊销令牌 ${tok.name}`, '关注')
                save('已吊销令牌')
              }}
            >
              <Trash2 size={13} />
              吊销
            </button>
          </div>
        ))}
      </section>

      <div className="settings-box">
        <h3>重置演示数据</h3>
        <p className="sub">清空当前浏览器本地状态，恢复为初始演示数据。</p>
        <button
          className="outline"
          onClick={() => {
            if (confirm('确认清空当前浏览器的全部演示修改并恢复初始数据？')) {
              localStorage.removeItem(storageKey)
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
