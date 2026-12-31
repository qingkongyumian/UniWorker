// Resource identity helpers for the prototype. Mirrors server/internal/uwrn (Go) so that what the
// UI shows is what the backend will enforce. See docs/RESOURCE_IDENTITY.md.

export const WS = 'hz-01'

// db collection for every identity type
export const COLL = {
  host: 'hosts',
  employee: 'staff',
  agent: 'agents',
  mcp: 'mcp',
  skill: 'skills',
  project: 'projects',
  plan: 'plans',
  channel: 'channels',
  provider: 'providers',
  member: 'members',
  rule: 'redactionRules',
  task: 'tasks',
  run: 'runs',
}
// route key used by nav() for every identity type
export const ROUTE = {
  host: 'hosts',
  employee: 'staff',
  agent: 'agents',
  mcp: 'mcp',
  skill: 'skills',
  project: 'projects',
  plan: 'plans',
  channel: 'channels',
  provider: 'models',
  member: 'members',
  rule: 'redaction',
  task: 'tasks',
  run: 'runs',
}
export const TYPE_OF_COLL = Object.fromEntries(Object.entries(COLL).map(([t, c]) => [c, t]))

// name: free = 可随意重名；warn = 可重名但提示并要求用 handle 区分；unique = 作用域内禁止重名
export const SPECS = {
  host: {
    label: '电脑',
    prefix: 'PC',
    handleScope: '工作区',
    nameScope: '工作区',
    name: 'warn',
    hard: '真正的“身份”是 Ed25519 公钥指纹，全局唯一。同一台机器重装只能 re-enroll 并保留 uid，不能再登记一条。',
  },
  employee: {
    label: '数字员工',
    prefix: 'SE',
    handleScope: '工作区',
    nameScope: '工作区（在岗）',
    name: 'unique',
    hard: '@提及、IM 路由、工牌展示都靠名字，所以在岗员工不能重名；归档后名称释放，handle 保留 90 天墓碑。',
  },
  agent: {
    label: 'Agent',
    prefix: 'AG',
    handleScope: '所属电脑',
    nameScope: '所属电脑',
    name: 'warn',
    hard: '不同电脑上都装 Codex 是常态，所以名称可重名。同一电脑上同类实例会自动 -2、-3，版本与凭证按实例独立。',
  },
  mcp: {
    label: 'MCP 服务',
    prefix: 'MCP',
    handleScope: '所属电脑（外部 HTTP 服务归工作区）',
    nameScope: '所属电脑',
    name: 'warn',
    hard: '数据库已有 UNIQUE(runner_id, mcp_name)。handle 禁止含 “__”，因为授权键用它拼接 host__mcp__tool。',
  },
  tool: {
    label: 'MCP 工具',
    prefix: '',
    handleScope: '所属 MCP',
    nameScope: '所属 MCP',
    name: 'unique',
    hard: 'MCP 协议要求同一服务内工具名唯一。给模型的函数名冲突时自动加电脑前缀，并限制 ≤ 64 字符。',
  },
  skill: {
    label: '技能',
    prefix: 'SK',
    handleScope: '命名空间内（builtin / import / workspace）',
    nameScope: '全工作区',
    name: 'warn',
    hard: '（命名空间, handle, 版本）唯一；已发布版本不可变，修改即新版本；内容指纹相同的重复导入自动去重。',
  },
  project: {
    label: '项目',
    prefix: 'PR',
    handleScope: '工作区',
    nameScope: '工作区（未归档）',
    name: 'unique',
    hard: '创建任务、选择资源时按名字挑项目，未归档项目不能重名；归档后释放。',
  },
  task: { label: '任务', prefix: 'UW', handleScope: '—（用编号）', nameScope: '—', name: 'free', hard: '编号 UW-xxxx 唯一不复用，标题随便重名。' },
  run: { label: '执行记录', prefix: 'RUN', handleScope: '—（用编号）', nameScope: '—', name: 'free', hard: '编号 RUN-xxxx 唯一不复用，永远不改写（审计依据）。' },
  plan: { label: '定时计划', prefix: 'PLAN', handleScope: '工作区', nameScope: '—', name: 'free', hard: '按编号引用；每次触发生成的任务回链计划 uid。' },
  channel: {
    label: 'IM 机器人',
    prefix: 'IMB',
    handleScope: '工作区',
    nameScope: '工作区',
    name: 'warn',
    hard: '（平台, AppID/BotID）全局唯一：同一个机器人应用只能绑定一次，否则消息会重复投递。',
  },
  provider: {
    label: '模型厂商',
    prefix: 'PRV',
    handleScope: '工作区',
    nameScope: '工作区',
    name: 'unique',
    hard: '（Base URL + 密钥指纹）唯一，避免同一把 Key 被重复接入后用量对不上账。',
  },
  member: {
    label: '成员',
    prefix: 'U',
    handleScope: '工作区（登录名）',
    nameScope: '工作区',
    name: 'warn',
    hard: '登录名与邮箱不区分大小写唯一；展示姓名可重名，列表里附部门以区分。',
  },
  rule: { label: '脱敏规则', prefix: 'RED', handleScope: '工作区', nameScope: '工作区', name: 'unique', hard: '规则名唯一，审计里按名字描述命中。' },
}

export const NAME_LABEL = { free: '可重名', warn: '可重名·需区分', unique: '不可重名' }

// ---------- uid ----------
function xmur3(str) {
  let h = 1779033703 ^ str.length
  for (let i = 0; i < str.length; i++) {
    h = Math.imul(h ^ str.charCodeAt(i), 3432918353)
    h = (h << 13) | (h >>> 19)
  }
  return () => {
    h = Math.imul(h ^ (h >>> 16), 2246822507)
    h = Math.imul(h ^ (h >>> 13), 3266489909)
    return (h ^= h >>> 16) >>> 0
  }
}
const hex = (n, w) => (n >>> 0).toString(16).padStart(w, '0').slice(-w)

function uuidFrom(ms, rnd) {
  const t = ms.toString(16).padStart(12, '0')
  const a = rnd(), b = rnd(), c = rnd()
  const v = '7' + hex(a, 8).slice(0, 3)
  const variant = ((b >>> 28) & 0x3 | 0x8).toString(16) + hex(b, 8).slice(1, 4)
  return `${t.slice(0, 8)}-${t.slice(8, 12)}-${v}-${variant}-${hex(c, 8)}${hex(a ^ b, 4)}`
}

// deterministic uid for seed data (demo only; production backfill uses UUIDv5 over the legacy id)
export function stableUid(type, code) {
  return uuidFrom(Date.UTC(2026, 11, 31, 2, 0, 0), xmur3(`${WS}\0${type}\0${code}`))
}
// real random UUIDv7 for resources created in the prototype
export function newUid() {
  const buf = new Uint32Array(3)
  crypto.getRandomValues(buf)
  let i = 0
  return uuidFrom(Date.now(), () => buf[i++])
}
export const isUid = (s) => /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test((s || '').trim())

// short content fingerprint for skill versions (prototype uses FNV-style; production uses SHA-256)
export function fingerprint(text) {
  const r = xmur3(String(text || ''))
  return hex(r(), 8) + hex(r(), 8) + hex(r(), 8)
}

// ---------- handles ----------
export function slugify(name) {
  const s = String(name || '')
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 63)
    .replace(/__/g, '-')
  return s
}
export const validHandle = (s) => /^[a-z0-9][a-z0-9-]{0,62}$/.test(s) && !s.includes('__')

function uniqueHandle(base, taken) {
  let h = base || 'item'
  for (let i = 2; taken(h); i++) h = `${base || 'item'}-${i}`
  return h
}

const HOST_HANDLES = {
  'PC-01': 'data-station',
  'PC-02': 'dev-mac-mini',
  'PC-03': 'staging-srv',
  'PC-04': 'ops-laptop',
  'PC-05': 'qa-station',
  'PC-06': 'archive-srv',
}

export function skillParts(sk) {
  if (sk.ns) return { ns: sk.ns, handle: sk.handle || sk.id }
  if (String(sk.id).startsWith('import:')) return { ns: 'import', handle: sk.id.slice(7) }
  return { ns: 'builtin', handle: sk.id }
}

// give every identity-bearing seed object a stored uid + handle (idempotent)
export function finalizeIdentity(db) {
  const put = (type, list, handleFn) =>
    (list || []).forEach((o) => {
      o.uid ||= stableUid(type, o.id)
      if (!o.handle) o.handle = handleFn(o)
    })
  put('host', db.hosts, (h) => HOST_HANDLES[h.id] || slugify(h.name) || h.id.toLowerCase())
  put('employee', db.staff, (e) => String(e.badge || e.id).toLowerCase())
  const scoped = (type, list, base) =>
    put(type, list, (o) =>
      uniqueHandle(slugify(base(o)) || o.id.toLowerCase(), (h) => list.some((x) => x !== o && x.host === o.host && x.handle === h)),
    )
  scoped('agent', db.agents, (a) => a.name)
  scoped('mcp', db.mcp, (m) => m.name)
  ;(db.skills || []).forEach((s) => {
    const p = skillParts(s)
    s.ns = p.ns
    s.handle = p.handle
    s.uid ||= stableUid('skill', `${p.ns}/${p.handle}`)
  })
  for (const [t, c] of [['project', 'projects'], ['plan', 'plans'], ['channel', 'channels'], ['provider', 'providers'], ['member', 'members'], ['rule', 'redactionRules']])
    put(t, db[c], (o) => o.id.toLowerCase())
}

// ---------- locators ----------
const byId = (db, coll, id) => (db[coll] || []).find((x) => x.id === id)

export function identityOf(db, type, obj) {
  const uid = obj.uid || stableUid(type, obj.id)
  const handle = obj.handle || String(obj.id || '').toLowerCase()
  const host = obj.host ? byId(db, 'hosts', obj.host) : null
  let path = `uw://${WS}`
  let parent = ''
  if (type === 'agent' || type === 'mcp') {
    path += `/host/${host?.handle || obj.host?.toLowerCase()}/${type}/${handle}`
    parent = host ? `${host.name}（${host.id}）` : ''
  } else if (type === 'skill') {
    const p = skillParts(obj)
    path += `/skill/${p.ns}/${p.handle}@${obj.version || 'v1.0'}`
    parent = `命名空间 ${p.ns}`
  } else {
    path += `/${type}/${handle}`
  }
  return { type, uid, code: obj.id, handle, parent, idForm: `uw:${WS}:${type}:${uid}`, pathForm: path }
}

export function toolPath(db, mcp, toolName) {
  return `${identityOf(db, 'mcp', mcp).pathForm}/tool/${toolName}`
}
// the function name a model would see for this tool
export function callName(db, mcp, toolName, taken = new Set()) {
  const host = byId(db, 'hosts', mcp.host)
  let n = `${mcp.handle}__${toolName}`
  if (taken.has(n)) n = `${host?.handle}__${n}`
  return n.length > 64 ? n.slice(0, 55) + '_' + fingerprint(n).slice(0, 8) : n
}

// resolve uid / ID form / path form / short code to a resource
export function resolveRef(db, input) {
  const q = String(input || '').trim()
  if (!q) return null
  const everything = (type) => (db[COLL[type]] || []).map((obj) => ({ type, obj }))
  const all = Object.keys(COLL).flatMap(everything)
  const m = q.match(/^uw:([a-z0-9-]+):([a-z]+):([0-9a-f-]{36})$/i)
  if (m) {
    const hit = all.find((r) => r.type === m[2] && identityOf(db, r.type, r.obj).uid === m[3].toLowerCase())
    return hit ? { ...hit, via: 'ID 形态' } : { gone: true, via: 'ID 形态', uid: m[3] }
  }
  if (isUid(q)) {
    const hit = all.find((r) => identityOf(db, r.type, r.obj).uid === q.toLowerCase())
    return hit ? { ...hit, via: 'uid' } : { gone: true, via: 'uid', uid: q }
  }
  if (q.startsWith('uw://')) {
    const base = q.replace(/@[^/@]+$/, '')
    const hit = all.find((r) => identityOf(db, r.type, r.obj).pathForm.replace(/@[^/@]+$/, '') === base)
    if (hit) return { ...hit, via: '路径形态' }
    const tm = base.match(/^(.*\/mcp\/[^/]+)\/tool\/(.+)$/)
    if (tm) {
      const mh = all.find((r) => r.type === 'mcp' && identityOf(db, 'mcp', r.obj).pathForm === tm[1])
      if (mh && (mh.obj.tools || []).some((t) => (t.name || t) === tm[2])) return { type: 'tool', obj: mh.obj, tool: tm[2], via: '路径形态' }
    }
    return { gone: true, via: '路径形态', uid: q }
  }
  const code = all.filter((r) => String(r.obj.id).toLowerCase() === q.toLowerCase())
  if (code.length === 1) return { ...code[0], via: '短码' }
  return null
}

// ---------- name checks ----------
// returns { level: 'ok'|'info'|'warn'|'block', others: [{type,obj,where}], text, handle }
export function checkName(db, type, name, ctx = {}) {
  const spec = SPECS[type]
  const n = String(name || '').trim().toLowerCase()
  if (!n) return { level: 'ok', others: [], text: '' }
  const list = (db[COLL[type]] || []).filter((o) => o.id !== ctx.selfId && String(o.name ?? o.title ?? '').trim().toLowerCase() === n)
  const inScope = (o) => {
    if (type === 'agent' || type === 'mcp') return o.host === ctx.host
    if (type === 'project') return o.status !== '已归档'
    if (type === 'employee') return o.status !== '已归档'
    return true
  }
  const same = list.filter(inScope)
  const elsewhere = list.filter((o) => !inScope(o))
  const hostName = (o) => byId(db, 'hosts', o.host)?.name || o.host
  const others = [...same, ...elsewhere].map((o) => ({ type, obj: o, where: o.host ? hostName(o) : spec.nameScope }))
  if (spec.name === 'unique' && same.length)
    return { level: 'block', others, text: `${spec.label}名称在${spec.nameScope}内不能重复：已有 ${same.map((o) => o.id).join('、')} 使用「${name}」` }
  if (spec.name === 'warn' && same.length)
    return { level: 'warn', others, text: `${spec.nameScope}内已有同名${spec.label}（${same.map((o) => o.id).join('、')}）。可以创建，但 handle 会自动加后缀，建议改成更易区分的名字。` }
  if (elsewhere.length)
    return { level: 'info', others, text: `其它${type === 'agent' || type === 'mcp' ? '电脑' : '范围'}上还有 ${elsewhere.length} 个同名${spec.label}，不冲突：它们由「电脑 / 名称」或 uid 区分。` }
  return { level: 'ok', others: [], text: '' }
}

// handle a new resource would get
export function proposeHandle(db, type, name, ctx = {}) {
  const base = slugify(name) || (ctx.fallback || type).toLowerCase()
  const list = db[COLL[type]] || []
  return uniqueHandle(base, (h) => list.some((x) => x.handle === h && (type === 'agent' || type === 'mcp' ? x.host === ctx.host : true)))
}

// groups of identical display names in the live data, for the health check panel
export function duplicateGroups(db) {
  const groups = []
  for (const type of ['host', 'employee', 'agent', 'mcp', 'skill', 'project', 'channel', 'provider', 'member', 'rule']) {
    const map = new Map()
    for (const o of db[COLL[type]] || []) {
      const key = String(o.name).trim().toLowerCase()
      if (!map.has(key)) map.set(key, [])
      map.get(key).push(o)
    }
    for (const [, items] of map) {
      if (items.length < 2) continue
      const spec = SPECS[type]
      const hosts = new Set(items.map((o) => o.host))
      const scopedByHost = type === 'agent' || type === 'mcp'
      const clash = scopedByHost ? hosts.size < items.length : true
      const verdict = spec.name === 'unique' ? (clash ? 'violation' : 'ok') : clash ? 'needs-handle' : 'ok'
      groups.push({ type, name: items[0].name, items, verdict, scoped: scopedByHost })
    }
  }
  return groups
}
