import { useState } from 'react'
import { Copy, Fingerprint, Check, Link2 } from 'lucide-react'
import { identityOf, SPECS, NAME_LABEL, checkName } from './identity'

function copy(text) {
  if (navigator.clipboard?.writeText) return navigator.clipboard.writeText(text).then(() => true, () => false)
  return Promise.resolve(false)
}

export function CopyBtn({ text, label, notify, className = '' }) {
  const [done, setDone] = useState(false)
  return (
    <button
      type="button"
      className={'copy-btn ' + className}
      aria-label={`复制${label}`}
      title={`复制${label}`}
      onClick={(e) => {
        e.stopPropagation()
        copy(text).then((ok) => {
          setDone(ok)
          notify?.(ok ? `已复制${label}` : '复制失败，请手动选择')
          setTimeout(() => setDone(false), 1400)
        })
      }}
    >
      {done ? <Check size={13} /> : <Copy size={13} />}
    </button>
  )
}

// short inline chip: code + first 8 of uid, click copies the stable locator
export function IdChip({ db, type, obj, notify }) {
  const id = identityOf(db, type, obj)
  return (
    <span className="id-chip" title={id.uid}>
      <Fingerprint size={12} />
      <b>{id.code}</b>
      <span>{id.uid.slice(0, 8)}…</span>
      <CopyBtn text={id.idForm} label="定位符" notify={notify} />
    </span>
  )
}

const Row = ({ k, v, copyText, label, notify, hint }) => (
  <div className="idc-row">
    <span className="idc-k">{k}</span>
    <code className="idc-v" title={v}>{v}</code>
    {copyText && <CopyBtn text={copyText} label={label || k} notify={notify} />}
    {hint && <span className="idc-hint">{hint}</span>}
  </div>
)

export function IdentityCard({ db, type, obj, notify, compact = false }) {
  const id = identityOf(db, type, obj)
  const spec = SPECS[type]
  const dup = checkName(db, type, obj.name, { host: obj.host, selfId: obj.id })
  const sameName = dup.others.length
  return (
    <section className={'idc ' + (compact ? 'compact' : '')} aria-label="资源标识">
      <header className="idc-hd">
        <span className="idc-title">
          <Fingerprint size={15} />
          资源标识
        </span>
        <span className={'rule-pill ' + spec.name}>{NAME_LABEL[spec.name]}</span>
      </header>
      <Row k="uid" v={id.uid} copyText={id.uid} label="uid" notify={notify} />
      <Row k="编号" v={id.code} copyText={id.code} label="编号" notify={notify} />
      <Row k="handle" v={id.handle} copyText={id.handle} label="handle" notify={notify} hint={spec.handleScope + '内唯一'} />
      {!compact && (
        <>
          <Row k="ID 定位符" v={id.idForm} copyText={id.idForm} label="ID 定位符" notify={notify} hint="授权 · 审计 · 外键存这个" />
          <Row k="路径定位符" v={id.pathForm} copyText={id.pathForm} label="路径定位符" notify={notify} hint="给人读，改名后会变" />
        </>
      )}
      {compact && <Row k="定位符" v={id.pathForm} copyText={id.idForm} label="ID 定位符" notify={notify} />}
      {id.parent && (
        <div className="idc-note">
          <Link2 size={12} />
          作用域：{id.parent}
        </div>
      )}
      {sameName > 0 && (
        <div className="idc-note warn">
          工作区里还有 {sameName} 个同名{spec.label}：
          {dup.others.slice(0, 4).map((o) => (
            <span key={o.obj.id} className="idc-other">
              {o.obj.id}
              {o.where ? ` · ${o.where}` : ''}
            </span>
          ))}
          。靠 handle 与 uid 区分，不影响引用。
        </div>
      )}
      {!compact && <p className="idc-foot">改名不会断开任何引用：授权、审计、执行记录存的都是 uid，名称只用来显示。</p>}
    </section>
  )
}
