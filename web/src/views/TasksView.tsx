import { MarkdownBody } from '../components/MarkdownBody';
import { Thread } from './Collaboration';
import React, { useEffect, useState } from 'react';
import { api, openTaskSSE } from '../lib/api';
import type { Employee, Factory, Task, RunnerNode, ArtifactRecord } from '../lib/types';
import { taskStatusMeta } from '../lib/ui';
import { Drawer, Empty, Seg, Status } from '../components/ui';

export function TasksView({
  factory,
  hosts,
  userId,
  tasks,
  employees,
  mode,
  selectedTaskId,
  onSelectTask,
  onModeChange,
  onOpenApprovals,
  onNewTask,
  onReload,
  onToast,
}: {
  factory: Factory;
  hosts: RunnerNode[];
  userId: string;
  tasks: Task[];
  employees: Employee[];
  mode: 'workbench' | 'board';
  selectedTaskId: string;
  onSelectTask: (id: string) => void;
  onModeChange: (m: 'workbench' | 'board') => void;
  onOpenApprovals: () => void;
  onNewTask: () => void;
  onReload: () => void;
  onToast: (msg: string) => void;
}) {
  const key = 'uw-threads-' + userId;
  const [prefs, setPrefs] = useState<Record<string, 'pinned' | 'archived'>>(() =>
    JSON.parse(localStorage.getItem(key) || '{}'),
  );
  function markThread(id: string, k: 'pinned' | 'archived') {
    const next = { ...prefs };
    if (next[id] === k) delete next[id];
    else next[id] = k;
    localStorage.setItem(key, JSON.stringify(next));
    setPrefs(next);
  }
  const [filter, setFilter] = useState('all');
  const [query, setQuery] = useState('');
  const [liveEvents, setLiveEvents] = useState<{ t: string; src: string; msg: string }[]>([]);

  const filtered = tasks
    .filter((t) => {
      if (filter === 'archived') {
        if (prefs[t.id] !== 'archived') return false;
      } else if (prefs[t.id] === 'archived' || (filter !== 'all' && t.status !== filter)) return false;
      if (
        query.trim() &&
        !`${t.id} ${t.title} ${t.employeeId} ${t.requester}`.toLowerCase().includes(query.toLowerCase())
      )
        return false;
      return true;
    })
    .sort((a, b) => Number(prefs[b.id] === 'pinned') - Number(prefs[a.id] === 'pinned'));
  useEffect(() => {
    if (selectedTaskId && prefs[selectedTaskId] === 'archived') setFilter('archived');
  }, [selectedTaskId]);

  const selected = filtered.find((t) => t.id === selectedTaskId) || filtered[0] || tasks[0];

  const [detail, showDetail] = useState<Task>();
  const [boardTask, setBoardTask] = useState('');
  const [laneMore, setLaneMore] = useState<Record<string, number>>({});
  const cur =
    detail?.id === selected?.id &&
    detail?.checkpointId === selected?.checkpointId &&
    detail?.status === selected?.status
      ? detail!
      : selected;
  useEffect(() => {
    let active = true;
    if (selected)
      api
        .getTask(selected.id)
        .then((t) => {
          if (active) showDetail(t);
        })
        .catch((e) => onToast(e.message));
    return () => {
      active = false;
    };
  }, [selected]);
  useEffect(() => {
    if (!cur?.id || cur.status !== 'in_progress') {
      setLiveEvents([]);
      return;
    }
    setLiveEvents([]);
    const close = openTaskSSE(cur.id, (type, data) => {
      const ts = new Date().toTimeString().slice(0, 8);
      setLiveEvents((prev) => [
        ...prev.slice(-30),
        { t: ts, src: 'SSE', msg: `${type}: ${JSON.stringify(data).slice(0, 140)}` },
      ]);
      if (type === 'task.updated' || type === 'run.completed' || type === 'run.failed') {
        onReload();
      }
    });
    return close;
  }, [cur?.id, cur?.status]);

  if (!tasks.length) {
    return (
      <div className="scroll">
        <div style={{ maxWidth: 440, margin: '90px auto', textAlign: 'center' }}>
          <h3>{factory.name} 暂无任务</h3>
          <p style={{ color: 'var(--ink-2)' }}>从工牌大厅选一位数字员工派发首个任务。</p>
          <button className="btn btn-violet" onClick={onNewTask}>
            + 派发任务
          </button>
        </div>
      </div>
    );
  }

  if (mode === 'board') {
    const cols: [string, string][] = [
      ['waiting_input', '待回复'],
      ['failed', '失败'],
      ['blocked', '已阻塞'],
      ['cancelled', '已取消'],
      ['todo', '待处理'],
      ['in_progress', '执行中'],
      ['waiting_approval', '待审批'],
      ['done', '已完成'],
    ];
    return (
      <>
      <div className="scroll">
        <div className="wrap">
          <div className="tasks-board-toolbar">
          <Seg
            value={mode}
            onChange={onModeChange}
            options={[
              { value: 'workbench', label: '列表' },
              { value: 'board', label: '看板' },
            ]}
          />
          </div>
          <div
            className="board"
            style={{ gridTemplateColumns: 'repeat(8,minmax(240px,1fr))', overflowX: 'auto' }}
          >
            {cols.map(([k, l]) => {
              const items = tasks.filter((t) => t.status === k);
              const tm = taskStatusMeta(k);
              const n = laneMore[k] ?? 8;
              const shown = items.slice(0, n);
              return (
                <div key={k} className="bcol">
                  <div className="bcol-hdr">
                    <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                      <span className="dot" style={{ background: tm.c }} />
                      {l}
                    </span>
                    <span className="mono" style={{ color: 'var(--ink-3)' }}>
                      {items.length}
                    </span>
                  </div>
                  {shown.map((t) => {
                    const emp = employees.find((e) => e.id === t.employeeId);
                    return (
                      <div
                        key={t.id}
                        className="bcard"
                        style={{ ['--tc' as any]: tm.c }}
                        onClick={() => {
                          onSelectTask(t.id);
                          setBoardTask(t.id);
                        }}
                      >
                        <div
                          style={{
                            display: 'flex',
                            justifyContent: 'space-between',
                            fontSize: 11,
                            color: 'var(--ink-3)',
                          }}
                        >
                          <span className="mono">{t.id}</span>
                          <span>{t.trigger}</span>
                        </div>
                        <div style={{ fontWeight: 700, fontSize: 13, lineHeight: 1.35 }}>{t.title}</div>
                        <div
                          style={{ fontSize: 12, color: 'var(--ink-2)', lineHeight: 1.45 }}
                          className="truncate"
                        >
                          {t.prompt}
                        </div>
                        <div
                          style={{
                            fontSize: 11,
                            color: 'var(--ink-3)',
                            display: 'flex',
                            justifyContent: 'space-between',
                          }}
                        >
                          <span>{emp?.badge || t.employeeId}</span>
                          <span>{t.networkZone}</span>
                        </div>
                      </div>
                    );
                  })}
                  {items.length > n && (
                    <button
                      className="btn btn-sm"
                      style={{ width: '100%' }}
                      onClick={() => setLaneMore((v) => ({ ...v, [k]: n + 8 }))}
                    >
                      展开更多（剩余 {items.length - n}）
                    </button>
                  )}
                </div>
              );
            })}
          </div>
        </div>
      </div>
      <Drawer
        open={!!boardTask}
        title={boardTask ? `看板详情 · ${boardTask}` : ''}
        onClose={() => setBoardTask('')}
        width={620}
      >
        {boardTask &&
          (() => {
            const bt = tasks.find((x) => x.id === boardTask);
            if (!bt) return <Empty title="任务不存在或已归档" />;
            return (
              <Thread
                hosts={hosts}
                emp={employees.find((e) => e.id === bt.employeeId)}
                key={bt.id}
                t={bt}
                owner={userId === bt.requesterId}
                reload={onReload}
                toast={onToast}
              />
            );
          })()}
      </Drawer>
      </>
    );
  }

  const emp = employees.find((e) => e.id === cur.employeeId);
  const tm = taskStatusMeta(cur.status);
  const art = cur.artifact;

  const renderArtifact = () => {
    if (!art)
      return (
        <div style={{ fontSize: 13, color: 'var(--ink-2)' }}>
          {cur.status === 'failed'
            ? cur.steps?.find((s) => s.kind === 'error')?.detail || '执行失败，未生成结果'
            : '暂无输出'}
        </div>
      );
    const p = art.payload || {};
    if (art.type === 'swimlane' && Array.isArray(p.nodes)) {
      const lanes: string[] = p.lanes || [];
      const editNode = async (idx: number) => {
        const nextLabel = window.prompt('微调节点文案：', p.nodes[idx].label);
        if (!nextLabel || !nextLabel.trim()) return;
        const nodes = [...p.nodes];
        nodes[idx] = { ...nodes[idx], label: nextLabel.trim() };
        try {
          await api.updateArtifact(art.id, art.title, { ...p, nodes });
          onToast('已保存泳道节点修订');
          onReload();
        } catch (e: any) {
          onToast(e?.message || '保存失败');
        }
      };
      return (
        <div className="blueprint">
          <svg viewBox="0 0 680 228" style={{ width: '100%', display: 'block' }}>
            {lanes.map((ln, i) => (
              <g key={i}>
                <line x1="0" y1={i * 57} x2="680" y2={i * 57} stroke="var(--line)" />
                <text x="10" y={i * 57 + 32} fontSize="11" fill="var(--ink-3)" fontWeight="600">
                  {ln}
                </text>
              </g>
            ))}
            {p.nodes.map((n: any, i: number) => {
              const x = 66 + (n.col ?? i) * 100;
              const y = (n.lane ?? 0) * 57 + 10;
              const nx = p.nodes[i + 1];
              return (
                <g key={n.id || i}>
                  {nx && (
                    <path
                      d={`M ${x + 84} ${y + 18} C ${x + 94} ${y + 18}, ${66 + (nx.col ?? i + 1) * 100 - 10} ${(nx.lane ?? 0) * 57 + 28}, ${66 + (nx.col ?? i + 1) * 100} ${(nx.lane ?? 0) * 57 + 28}`}
                      fill="none"
                      stroke="var(--brand-accent)"
                      strokeWidth="1.5"
                      opacity=".75"
                    />
                  )}
                  <g style={{ cursor: 'pointer' }} onClick={() => editNode(i)}>
                    <rect
                      x={x}
                      y={y}
                      width="84"
                      height="36"
                      rx="8"
                      fill="var(--surface)"
                      stroke="var(--brand-accent)"
                      strokeWidth="1.3"
                    />
                    <text
                      x={x + 42}
                      y={y + 16}
                      textAnchor="middle"
                      fontSize="11"
                      fill="var(--ink)"
                      fontWeight="600"
                    >
                      {n.label}
                    </text>
                    <text x={x + 42} y={y + 29} textAnchor="middle" fontSize="9.5" fill="var(--ink-3)">
                      {n.sub || ''}
                    </text>
                  </g>
                </g>
              );
            })}
          </svg>
        </div>
      );
    }
    if (p.sql && Array.isArray(p.rows)) {
      const cols = p.rows.length ? Object.keys(p.rows[0]) : [];
      return (
        <>
          <div className="code-bar" style={{ marginBottom: 10 }}>
            <code>{p.sql}</code>
            <span className="tag tag-ok">AST 只读校验</span>
          </div>
          <table
            className="htable"
            style={{ border: '1px solid var(--line)', borderRadius: 8, overflow: 'hidden' }}
          >
            <thead>
              <tr>
                {cols.map((c) => (
                  <th key={c}>{c}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {p.rows.map((r: any, ri: number) => (
                <tr key={ri}>
                  {cols.map((c) => (
                    <td key={c} className="mono">
                      {String(r[c] ?? '')}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </>
      );
    }
    if (Array.isArray(p.diffs) && p.diffs.length) {
      return p.diffs.map((d: any, i: number) => (
        <div key={i} style={{ marginBottom: 8 }}>
          <div className="diff diff-del">- {d.before || d.del}</div>
          <div className="diff diff-add">+ {d.after || d.add}</div>
        </div>
      ));
    }
    if (typeof p.markdown === 'string') return <MarkdownBody text={p.markdown} />;
    return (
      <pre
        className="mono"
        style={{ margin: 0, fontSize: 12, whiteSpace: 'pre-wrap', lineHeight: 1.6, color: 'var(--ink-2)' }}
      >
        {JSON.stringify(p, null, 2)}
      </pre>
    );
  };

  const maxMs = Math.max(100, ...(cur.steps || []).map((s) => s.latencyMs || 0));

  return (
    <div className="wb">
      <aside className="wb-list" style={{ width: 336 }}>
        <div className="wb-list-hd">
          <Seg
            value={mode}
            onChange={onModeChange}
            options={[
              { value: 'workbench', label: '列表' },
              { value: 'board', label: '看板' },
            ]}
          />
          <input
            className="input input-sm"
            placeholder="搜索编号、标题或工牌…"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
          <select className="select" value={filter} onChange={(e) => setFilter(e.target.value)}>
            {[
              'all',
              'archived',
              'waiting_input',
              'failed',
              'waiting_approval',
              'in_progress',
              'done',
              'blocked',
              'cancelled',
            ].map((k) => (
              <option key={k} value={k}>
                {k === 'archived' ? '本机归档' : k === 'all' ? '全部状态' : taskStatusMeta(k).l} ·{' '}
                {
                  tasks.filter((t) =>
                    k === 'archived'
                      ? prefs[t.id] === 'archived'
                      : prefs[t.id] !== 'archived' && (k === 'all' || t.status === k),
                  ).length
                }
              </option>
            ))}
          </select>
        </div>
        <div className="wb-list-body">
          {filtered.map((t) => {
            const m = taskStatusMeta(t.status);
            const te = employees.find((e) => e.id === t.employeeId);
            const active = t.id === cur.id;
            return (
              <div
                key={t.id}
                className={`wb-item ${active ? 'active' : ''}`}
                style={{ borderLeftColor: active ? m.c : 'transparent' }}
                onClick={() => onSelectTask(t.id)}
              >
                <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                  <span className="mono" style={{ fontSize: 11, color: 'var(--ink-3)' }}>
                    {t.id}
                  </span>
                  <span className="dot" style={{ background: m.c }} />
                  <span style={{ fontSize: 11, color: m.c, fontWeight: 600 }}>{m.l}</span>
                  <span style={{ marginLeft: 'auto', fontSize: 11, color: 'var(--ink-3)' }}>
                    {(t.updatedAt || '').slice(5, 16)}
                  </span>
                </div>
                <div style={{ fontSize: 13, fontWeight: 650, lineHeight: 1.35 }}>{t.title}</div>
                <div className="truncate" style={{ fontSize: 11.5, color: 'var(--ink-2)' }}>
                  {t.prompt}
                </div>
                <div style={{ fontSize: 11, color: 'var(--ink-3)' }}>
                  {te?.badge || t.employeeId} · {t.requester}
                </div>
              </div>
            );
          })}
        </div>
      </aside>

      {!filtered.length ? (
        <p style={{ padding: 24 }}>没有符合条件的任务</p>
      ) : (
        <section className="wb-main">
          <div className="wb-scroll">
            <div className="wb-col" style={{ maxWidth: 900 }}>
              <div
                style={{
                  display: 'flex',
                  alignItems: 'flex-start',
                  justifyContent: 'space-between',
                  gap: 14,
                }}
              >
                <div>
                  <div style={{ display: 'flex', alignItems: 'center', gap: 8, marginBottom: 5 }}>
                    <span className="mono" style={{ fontSize: 12, color: 'var(--ink-3)' }}>
                      {cur.id}
                    </span>
                    <Status tone={tm.tone}>{tm.l}</Status>
                  </div>
                  <button className="btn btn-sm" onClick={() => markThread(cur.id, 'pinned')}>
                    {prefs[cur.id] === 'pinned' ? '取消固定' : '固定对话'}
                  </button>
                  <button className="btn btn-sm" onClick={() => markThread(cur.id, 'archived')}>
                    {prefs[cur.id] === 'archived' ? '恢复对话' : '本机归档'}
                  </button>
                  <h1 style={{ margin: '0 0 5px', fontSize: 20, fontWeight: 750 }}>{cur.title}</h1>
                  <div style={{ fontSize: 12.5, color: 'var(--ink-2)' }}>
                    执行工牌：<strong>{emp ? `${emp.badge} ${emp.name}` : cur.employeeId}</strong> · 发起人：
                    {cur.requester} · Token：<span className="mono">{cur.tokensUsed || '未报告'}</span>
                  </div>
                </div>
                <div style={{ display: 'flex', gap: 7 }}>
                  {['waiting_input', 'waiting_approval'].includes(cur.status) && (
                    <button
                      className="btn btn-sm"
                      onClick={async () => {
                        try {
                          await api.cancelTask(cur.id);
                          onReload();
                        } catch (e: any) {
                          onToast(e.message);
                        }
                      }}
                    >
                      取消任务
                    </button>
                  )}
                  {cur.status === 'waiting_approval' && (
                    <button className="btn btn-violet btn-sm" onClick={onOpenApprovals}>
                      前往审批中心 →
                    </button>
                  )}
                  {cur.status === 'in_progress' && (
                    <>
                      <button
                        className="btn btn-warn btn-sm"
                        onClick={async () => {
                          try {
                            await api.handoffTask(cur.id);
                          } catch (e: any) {
                            onToast(e.message);
                            return;
                          }
                          onToast('已转交人工接管');
                          onReload();
                        }}
                      >
                        转人工
                      </button>
                      <button
                        className="btn btn-danger btn-sm"
                        onClick={async () => {
                          try {
                            await api.cancelTask(cur.id);
                            onToast('已终止任务执行');
                            onReload();
                          } catch (e: any) {
                            onToast(e?.message || '终止失败');
                          }
                        }}
                      >
                        终止执行
                      </button>
                    </>
                  )}
                </div>
              </div>

              <Thread
                hosts={hosts}
                emp={emp}
                key={cur.id}
                t={{ ...cur, unread: selected.unread }}
                owner={userId === cur.requesterId}
                reload={onReload}
                toast={onToast}
              />
              <details key={'details' + cur.id} className="execution">
                <summary>执行详情 · 产物、轨迹和日志（{cur.steps?.length || 0} 条）</summary>
                <div className="panel-card">
                  <div className="panel-card-hd">
                    <span className="panel-card-t">执行结果</span>
                    {art?.type === 'swimlane' && (
                      <span style={{ fontSize: 11.5, color: 'var(--ink-3)' }}>
                        点击节点可在线精修并回存 DB
                      </span>
                    )}
                  </div>
                  <div className="panel-card-bd">
                    {renderArtifact()}
                    {art && art.version > 1 && <ArtifactVersions key={art.id} current={art} />}
                  </div>
                </div>

                <div className="panel-card">
                  <div className="panel-card-hd">
                    <span className="panel-card-t">执行轨迹瀑布图（Trace）</span>
                    <span className="mono" style={{ fontSize: 11.5, color: 'var(--ink-3)' }}>
                      工作区 {factory.code}
                    </span>
                  </div>
                  {(cur.steps || []).length ? (
                    cur.steps.map((s, i) => (
                      <div key={s.id || i} className="trace-row">
                        <div>
                          <div style={{ fontWeight: 600 }}>{s.name}</div>
                          <div style={{ fontSize: 11, color: 'var(--ink-3)' }}>{s.detail}</div>
                        </div>
                        <div className="trace-track">
                          <div
                            className="trace-bar"
                            style={{ width: `${Math.round(((s.latencyMs || 0) / maxMs) * 100)}%` }}
                          />
                        </div>
                        <div
                          className="mono"
                          style={{ textAlign: 'right', fontSize: 12, color: 'var(--ink-2)' }}
                        >
                          {s.latencyMs} ms
                        </div>
                      </div>
                    ))
                  ) : (
                    <div style={{ padding: 20, color: 'var(--ink-3)', fontSize: 12.5 }}>
                      任务尚未开始执行。
                    </div>
                  )}
                </div>

                <div className="panel-card">
                  <div className="panel-card-hd">
                    <span className="panel-card-t">
                      {cur.status === 'in_progress' && <span className="dot dot-ok pulse" />} 执行日志
                    </span>
                    {cur.status === 'in_progress' ? (
                      <span className="timer-pill">
                        <span className="dot dot-ok pulse" style={{ width: 6, height: 6 }} />
                        {cur.durationSec > 0 ? cur.durationSec.toFixed(2) + ' s' : '执行中'}
                      </span>
                    ) : (
                      <span className="mono" style={{ fontSize: 11.5, color: 'var(--ink-3)' }}>
                        {cur.executionMode || '—'}
                      </span>
                    )}
                  </div>
                  <div className="panel-card-bd" style={{ padding: '12px 14px' }}>
                    <div className="live-term">
                      {(cur.steps || []).map((s, i) => (
                        <div key={i} className="log-line">
                          <span className="log-t">{(s.createdAt || '').slice(11, 19) || '—'}</span>
                          <span
                            className={`log-src ${s.kind === 'tool' ? 'src-agent' : s.kind === 'hitl' ? 'src-ast' : s.kind === 'error' ? 'src-pii' : 'src-eino'}`}
                          >
                            [{s.kind || '—'}]
                          </span>
                          <span className="log-msg">
                            {s.name} — {s.detail} ({s.latencyMs}ms)
                          </span>
                        </div>
                      ))}
                      {liveEvents.map((ev, i) => (
                        <div key={`live-${i}`} className="log-line">
                          <span className="log-t">{ev.t}</span>
                          <span className="log-src src-cli">[{ev.src}]</span>
                          <span className="log-msg ok">{ev.msg}</span>
                        </div>
                      ))}
                      {!(cur.steps || []).length && !liveEvents.length && (
                        <div style={{ color: '#64748b' }}>暂无日志记录。</div>
                      )}
                    </div>
                  </div>
                </div>
              </details>
            </div>
          </div>
        </section>
      )}
    </div>
  );
}

function ArtifactVersions({ current }: { current: ArtifactRecord }) {
  const [old, set] = useState<ArtifactRecord>();
  const [busy, lock] = useState(false);
  const [error, fail] = useState('');
  const before = old?.version ?? current.version;
  return (
    <details>
      <summary>产物历史 · 当前 v{current.version}</summary>
      {old && (
        <>
          <p>
            v{old.version} · {old.createdAt} · {old.updatedBy}
          </p>
          {typeof old.payload.markdown === 'string' ? (
            <MarkdownBody text={old.payload.markdown} />
          ) : (
            <pre>{JSON.stringify(old.payload, null, 2)}</pre>
          )}
        </>
      )}
      {error && <p role="alert">{error}</p>}
      {before > 1 && (
        <button
          className="btn"
          disabled={busy}
          onClick={async () => {
            lock(true);
            fail('');
            try {
              set(await api.previousArtifact(current.taskId, before));
            } catch (e: any) {
              fail(e.message);
            } finally {
              lock(false);
            }
          }}
        >
          读取上一版
        </button>
      )}
      {old && (
        <button
          className="btn"
          disabled={busy}
          onClick={() => {
            set(undefined);
            fail('');
          }}
        >
          回到最新版
        </button>
      )}
    </details>
  );
}
