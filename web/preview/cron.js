// Minimal 5-field cron (minute hour day-of-month month day-of-week), matching robfig/cron v3
// defaults used by server/internal/scheduler. Local time, no seconds field.

const FIELDS = [
  { name: '分钟', min: 0, max: 59 },
  { name: '小时', min: 0, max: 23 },
  { name: '日', min: 1, max: 31 },
  { name: '月', min: 1, max: 12 },
  { name: '周', min: 0, max: 6 },
]

function parseField(spec, { name, min, max }) {
  const out = new Set()
  for (const part of String(spec).split(',')) {
    const [range, stepRaw] = part.split('/')
    const step = stepRaw === undefined ? 1 : Number(stepRaw)
    if (!Number.isInteger(step) || step < 1) throw new Error(`${name}：步长不合法`)
    let from = min
    let to = max
    if (range !== '*') {
      const [a, b] = range.split('-')
      from = Number(a)
      to = b === undefined ? (stepRaw === undefined ? from : max) : Number(b)
      if (!Number.isInteger(from) || !Number.isInteger(to)) throw new Error(`${name}：不是数字`)
    }
    if (from < min || to > max || from > to) throw new Error(`${name}：超出范围 ${min}-${max}`)
    for (let v = from; v <= to; v += step) out.add(max === 6 && v === 7 ? 0 : v)
  }
  return out
}

export function parseCron(expr) {
  const parts = String(expr || '').trim().split(/\s+/)
  if (parts.length !== 5) throw new Error('需要 5 段：分 时 日 月 周')
  const sets = parts.map((p, i) => parseField(p, FIELDS[i]))
  return { m: sets[0], h: sets[1], dom: sets[2], mon: sets[3], dow: sets[4], domStar: parts[2] === '*', dowStar: parts[4] === '*' }
}

export function validateCron(expr) {
  try {
    parseCron(expr)
    return ''
  } catch (e) {
    return e.message
  }
}

export function nextRun(expr, from = new Date()) {
  const c = parseCron(expr)
  const d = new Date(from.getTime())
  d.setSeconds(0, 0)
  d.setMinutes(d.getMinutes() + 1)
  for (let i = 0; i < 366 * 24 * 60; i++) {
    const domOk = c.dom.has(d.getDate())
    const dowOk = c.dow.has(d.getDay())
    const dayOk = c.domStar && c.dowStar ? true : c.domStar ? dowOk : c.dowStar ? domOk : domOk || dowOk
    if (c.m.has(d.getMinutes()) && c.h.has(d.getHours()) && c.mon.has(d.getMonth() + 1) && dayOk) return d
    d.setMinutes(d.getMinutes() + 1)
  }
  return null
}

const pad = (n) => String(n).padStart(2, '0')
export const fmtDateTime = (d) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`

const WEEK = '日一二三四五六'

export function describeCron(expr) {
  const parts = String(expr || '').trim().split(/\s+/)
  if (parts.length !== 5) return expr
  const [m, h, dom, mon, dow] = parts
  const everyMin = /^\*\/(\d+)$/.exec(m)
  if (everyMin && h === '*') return `每 ${everyMin[1]} 分钟`
  const time = /^\d+$/.test(m) && /^\d+$/.test(h) ? `${pad(+h)}:${pad(+m)}` : null
  if (!time) return expr
  if (dom === '*' && mon === '*' && dow === '*') return `每天 ${time}`
  if (dom === '*' && mon === '*' && dow === '1-5') return `工作日 ${time}`
  if (dom === '*' && mon === '*' && /^\d$/.test(dow)) return `每周${WEEK[+dow]} ${time}`
  if (/^\d+$/.test(dom) && mon === '*' && dow === '*') return `每月 ${dom} 日 ${time}`
  return expr
}

export function presetCron(freq, at) {
  const [h, m] = String(at || '09:00')
    .split(':')
    .map((x) => Number(x) || 0)
  const base = `${m} ${h}`
  if (freq === '工作日') return `${base} * * 1-5`
  if (freq === '每周一') return `${base} * * 1`
  if (freq === '每周五') return `${base} * * 5`
  if (freq === '每月 1 日') return `${base} 1 * *`
  return `${base} * * *`
}
