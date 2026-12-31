import React, { useEffect, useRef, useState } from 'react';
import type { Employee, Factory, IMBinding } from '../lib/types';
import { CAT_THEME, PLAT_META, RoleIcon } from '../lib/ui';

export function BadgeHallView({
  factory,
  employees,
  channels,
  mode,
  badgeTitle = '数字员工工牌',
  onOpenEmployee,
  onClaim,
  onDelegateTask,
}: {
  factory: Factory;
  employees: Employee[];
  channels: IMBinding[];
  mode: 'stage' | 'gallery';
  badgeTitle?: string;
  onOpenEmployee: (id: string) => void;
  onClaim: (id: string) => void;
  onDelegateTask: (empId: string) => void;
}) {
  const [cat, setCat] = useState('全部');
  const [idx, setIdx] = useState(0);
  const [flipped, setFlipped] = useState(false);
  const [railEdge, setRailEdge] = useState<'none' | 'right' | 'left' | 'both'>('none');
  const rigRef = useRef<HTMLDivElement | null>(null);
  const tiltRef = useRef<HTMLDivElement | null>(null);
  const railRef = useRef<HTMLDivElement | null>(null);

  const cats = ['全部', ...new Set(employees.map((e) => e.category))];
  const list = cat === '全部' ? employees : employees.filter((e) => e.category === cat);
  const safeIdx = list.length ? idx % list.length : 0;
  const cur = list[safeIdx];

  useEffect(() => {
    if (!cur || mode !== 'stage') return;
    const th = CAT_THEME[cur.category] || CAT_THEME['研发提效'];
    const r = document.documentElement.style;
    r.setProperty('--role-tint', th.tint);
    r.setProperty('--role-bg', th.bg);
    r.setProperty('--role-deep', th.deep);
  }, [cur, mode]);

  // Fade whichever end of the employee rail still hides content, so scrolling is discoverable.
  useEffect(() => {
    const el = railRef.current;
    if (!el) return;
    const update = () => {
      const max = el.scrollWidth - el.clientWidth;
      if (max <= 2) return setRailEdge('none');
      const atStart = el.scrollLeft <= 2;
      const atEnd = el.scrollLeft >= max - 2;
      setRailEdge(atStart ? 'right' : atEnd ? 'left' : 'both');
    };
    update();
    el.addEventListener('scroll', update, { passive: true });
    window.addEventListener('resize', update);
    return () => {
      el.removeEventListener('scroll', update);
      window.removeEventListener('resize', update);
    };
  }, [mode, cat, employees.length]);

  const step = (delta: number) => {
    if (!list.length) return;
    setIdx((prev) => (prev + delta + list.length) % list.length);
    setFlipped(false);
    const rig = rigRef.current;
    if (rig) {
      rig.classList.remove('swing');
      void rig.offsetWidth;
      rig.classList.add('swing');
    }
  };

  useEffect(() => {
    if (mode !== 'stage') return;
    const onKey = (e: KeyboardEvent) => {
      const tag = (document.activeElement?.tagName || '').toUpperCase();
      if (['INPUT', 'TEXTAREA', 'SELECT'].includes(tag)) return;
      if (e.key === 'ArrowRight') step(1);
      if (e.key === 'ArrowLeft') step(-1);
      if (e.key === ' ') {
        e.preventDefault();
        setFlipped((v) => !v);
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  });

  const onMove = (e: React.MouseEvent<HTMLDivElement>) => {
    if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) return;
    const rect = e.currentTarget.getBoundingClientRect();
    const px = (e.clientX - rect.left) / rect.width;
    const py = (e.clientY - rect.top) / rect.height;
    const tilt = tiltRef.current;
    if (tilt) {
      tilt.style.transform = `rotateY(${(px - 0.5) * 18}deg) rotateX(${(0.5 - py) * 14}deg)`;
      tilt.style.setProperty('--gx', `${px * 100}%`);
      tilt.style.setProperty('--gy', `${py * 100}%`);
    }
  };
  const onLeave = () => {
    if (tiltRef.current) tiltRef.current.style.transform = '';
  };

  if (!cur) {
    return (
      <div className="scroll">
        <div style={{ textAlign: 'center', marginTop: 90, color: 'var(--ink-3)' }}>暂无数字员工档案</div>
      </div>
    );
  }

  if (mode === 'gallery') {
    return (
      <div className="scroll">
        <div className="wrap">
          <div
            style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 18 }}
          >
            <div className="seg seg-pill">
              {cats.map((c) => (
                <button
                  key={c}
                  className={cat === c ? 'active' : ''}
                  onClick={() => {
                    setCat(c);
                    setIdx(0);
                  }}
                >
                  {c}
                </button>
              ))}
            </div>
            <span style={{ fontSize: 12, color: 'var(--ink-3)' }}>点击工牌查看员工档案</span>
          </div>
          <div className="gallery-grid">
            {list.map((e) => {
              const th = CAT_THEME[e.category] || CAT_THEME['研发提效'];
              const stTag = e.status === '已上岗' ? 'tag-ok' : e.status === '待认领' ? 'tag-warn' : 'tag-brand';
              const bot = channels.find(
                (b) => b.defaultEmployeeId === e.id && b.routeMode === 'per_employee' && b.enabled,
              );
              return (
                <div key={e.id} className="g-card" onClick={() => onOpenEmployee(e.id)}>
                  <div className="g-top" style={{ background: `linear-gradient(90deg,${th.deep},${th.tint})` }}>
                    <span>{badgeTitle}</span>
                    <span className="g-slot" />
                    <span className="mono">{e.badge}</span>
                  </div>
                  <div className="g-body">
                    <div className="g-head">
                      <div className="g-ico" style={{ background: th.bg, color: th.tint }}>
                        <RoleIcon name={e.icon || 'spark'} />
                      </div>
                      <div style={{ flex: 1, minWidth: 0 }}>
                        <div style={{ fontSize: 15.5, fontWeight: 700 }}>{e.name}</div>
                        <div style={{ fontSize: 11.5, color: 'var(--ink-3)' }}>
                          {e.category} · {e.activeRevisionVer || '—'}
                          {bot ? ` · ${PLAT_META[bot.channel]?.name || bot.channel} Bot` : ''}
                        </div>
                      </div>
                      <span className={`tag ${stTag}`}>{e.status}</span>
                    </div>
                    <div className="g-duty">{e.duty}</div>
                  </div>
                  <div className="g-foot">
                    <div style={{ fontSize: 12, color: 'var(--ink-2)' }}>
                      领用：<strong style={{ color: 'var(--ink)' }}>{e.supervisor || '待认领'}</strong>
                    </div>
                    {!e.supervisor || e.supervisor === '待认领' ? (
                      <button
                        className="btn btn-primary btn-sm"
                        onClick={(ev) => {
                          ev.stopPropagation();
                          onClaim(e.id);
                        }}
                      >
                        立即认领
                      </button>
                    ) : (
                      <div className="g-barcode" />
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        </div>
      </div>
    );
  }

  const bot = channels.find((b) => b.defaultEmployeeId === cur.id && b.routeMode === 'per_employee' && b.enabled);
  const stTag = cur.status === '已上岗' ? 'tag-ok' : cur.status === '待认领' ? 'tag-warn' : 'tag-brand';
  const budgetPct =
    cur.budgetTokens > 0 ? Math.min(100, Math.round((cur.usedTokens / cur.budgetTokens) * 100)) : 0;

  return (
    <div className="stage">
      <div className="stage-watermark">{cur.badge}</div>
      <div className="stage-top">
        <div className="seg seg-pill">
          {cats.map((c) => (
            <button
              key={c}
              className={cat === c ? 'active' : ''}
              onClick={() => {
                setCat(c);
                setIdx(0);
                setFlipped(false);
              }}
            >
              {c}
            </button>
          ))}
        </div>
        <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
          {bot && (
            <span className="tag tag-info">
              <span className="dot dot-ok" />
              已绑 {PLAT_META[bot.channel]?.name || bot.channel}机器人
            </span>
          )}
          <span className={`tag ${stTag}`}>
            {cur.status} · {cur.activeRevisionVer || '—'}
          </span>
        </div>
      </div>

      <div className="stage-grid">
        <div className="stage-copy">
          <div className="stage-eyebrow">
            {cur.category} · {cur.badge} · {factory.code}
          </div>
          <h1 className="stage-title">{cur.name}</h1>
          <p className="stage-duty">{cur.duty}</p>
          <div className="stage-owner">
            <div>
              <div className="stage-owner-k">核心负责人</div>
              <div className="stage-owner-v">{cur.supervisor || '待认领'}</div>
            </div>
            <div style={{ width: 1, height: 26, background: 'var(--line)' }} />
            <div>
              <div className="stage-owner-k">业务共创者</div>
              <div className="stage-owner-v">{cur.coCreator || '待确认'}</div>
            </div>
            <div style={{ width: 1, height: 26, background: 'var(--line)' }} />
            <div>
              <div className="stage-owner-k">月度预算</div>
              <div className="stage-owner-v mono">{budgetPct}%</div>
            </div>
          </div>
        </div>

        <div className="badge-arena">
          <div className="lanyard-rig swing" ref={rigRef}>
            <div className="lanyard-strap" />
            <div className="clasp" />
            <div
              className={`badge-3d-wrap ${flipped ? 'flipped' : ''}`}
              onClick={() => setFlipped((v) => !v)}
              onMouseMove={onMove}
              onMouseLeave={onLeave}
            >
              <div className="badge-tilt" ref={tiltRef}>
                <div className="badge-face front">
                  <div className="badge-glare" />
                  <div className="badge-slot" />
                  <div className="badge-head">
                    <span className="badge-org">{badgeTitle}</span>
                    <span className="badge-no">{cur.badge}</span>
                  </div>
                  <div className="badge-emblem-zone">
                    <RoleIcon name={cur.icon || 'spark'} />
                  </div>
                  <div className="badge-id-name">
                    <h3>{cur.name}</h3>
                    <p>
                      {cur.category} · {factory.name}
                    </p>
                  </div>
                  <div className="badge-meta-strip">
                    <span>
                      领用：<strong>{cur.supervisor || '待认领'}</strong>
                    </span>
                    <span className="mono" style={{ color: 'var(--ink-3)' }}>
                      {cur.activeRevisionVer || '—'}
                    </span>
                  </div>
                  <div className="badge-barcode" />
                </div>
                <div className="badge-face back">
                  <div className="badge-glare" />
                  <div className="badge-slot" />
                  <div className="badge-head">
                    <span className="badge-org">岗位授权背面</span>
                    <span className="badge-no">{cur.badge}</span>
                  </div>
                  <div className="back-body">
                    <div>
                      <div className="back-sec-t">授权技能包</div>
                      <div className="back-chips">
                        {(cur.skills || []).map((s) => (
                          <span key={s.name} className="back-chip mono">
                            {s.name} {s.ver}
                          </span>
                        ))}
                      </div>
                    </div>
                    <div>
                      <div className="back-sec-t">工具白名单</div>
                      <div className="back-chips">
                        {(cur.toolsAllowlist || []).map((t) => (
                          <span key={t.name} className="back-chip">
                            {t.name}
                            {t.hitl ? ' (审批)' : ''}
                          </span>
                        ))}
                      </div>
                    </div>
                    <div>
                      <div className="back-sec-t">安全红线</div>
                      <ul className="back-list">
                        {(cur.guardrails || []).map((r, i) => (
                          <li key={i}>{r}</li>
                        ))}
                      </ul>
                    </div>
                  </div>
                  <div className="back-foot">
                    <span>工厂域：{factory.code}</span>
                    <span>点击翻回正面</span>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>

      <div className="stage-dock">
        <div className="dock-bar">
          <button className="btn btn-circle" onClick={() => step(-1)} title="上一席 (←)">
            ‹
          </button>
          {!cur.supervisor || cur.supervisor === '待认领' ? (
            <button className="btn btn-primary btn-pill" onClick={() => onClaim(cur.id)}>
              认领此工牌
            </button>
          ) : (
            <button className="btn btn-primary btn-pill" onClick={() => onOpenEmployee(cur.id)}>
              查看档案
            </button>
          )}
          <button className="btn btn-pill" onClick={() => setFlipped((v) => !v)}>
            翻面查看授权
          </button>
          <button className="btn btn-pill" onClick={() => onDelegateTask(cur.id)}>
            委派任务
          </button>
          <button className="btn btn-circle" onClick={() => step(1)} title="下一席 (→)">
            ›
          </button>
        </div>
        <div className="dock-hint">移动鼠标体验 3D 倾角 · 点击工牌翻面 · ← / → 切换</div>
        <div className={`role-rail edge-${railEdge}`} ref={railRef}>
          {list.map((x, i) => (
            <button
              key={x.id}
              className={`rail-pill ${i === safeIdx ? 'active' : ''}`}
              onClick={() => {
                setIdx(i);
                setFlipped(false);
              }}
            >
              {x.badge} {x.name}
            </button>
          ))}
        </div>
      </div>
    </div>
  );
}
