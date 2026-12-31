import React, { useCallback, useEffect, useState } from 'react';
import { api } from '../lib/api';
import type { AuditLog, AuditQueryParams, AuditQueryResult } from '../lib/types';

export function describeAuditAction(action: string): { label: string; tagClass: string } {
  const a = (action || '').toLowerCase();
  const exact: Record<string, { label: string; tagClass: string }> = {
    'auth.login': { label: '账号登录', tagClass: 'tag-info' },
    'auth.password_changed': { label: '修改密码', tagClass: 'tag-warn' },
    'runner.enroll_token': { label: '签发配对码', tagClass: 'tag-accent' },
    'runner.policy': { label: '设备策略变更', tagClass: 'tag-info' },
    'runner.mcp_call': { label: '调用本机 MCP', tagClass: 'tag-accent' },
    'runner.revoked': { label: '吊销设备', tagClass: 'tag-err' },
    'employee.created': { label: '创建数字员工', tagClass: 'tag-ok' },
    'employee.claimed': { label: '认领工牌', tagClass: 'tag-ok' },
    'employee.revision': { label: '发布配置快照', tagClass: 'tag-info' },
    'task.handoff': { label: '任务转人工', tagClass: 'tag-warn' },
    'artifact.edited': { label: '修订产物', tagClass: 'tag-info' },
    'approval.approved': { label: '审批通过', tagClass: 'tag-ok' },
    'approval.rejected': { label: '审批驳回', tagClass: 'tag-err' },
    'approval.returned': { label: '审批退回', tagClass: 'tag-warn' },
    'approval.delegated': { label: '审批转交', tagClass: 'tag-warn' },
    'guard.rule_toggle': { label: '脱敏规则开关', tagClass: 'tag-warn' },
    'factory.cloned': { label: '克隆工作区', tagClass: 'tag-info' },
    'factory.imported': { label: '导入工作区', tagClass: 'tag-info' },
    'branding.updated': { label: '企业定制变更', tagClass: 'tag-info' },
    'task.cancelled': { label: '终止任务', tagClass: 'tag-warn' },
    'channel.deleted': { label: '解绑消息渠道', tagClass: 'tag-warn' },
  };
  if (exact[a]) return exact[a];
  if (a.startsWith('auth.')) return { label: '账号与认证', tagClass: 'tag-info' };
  if (a.startsWith('runner.')) return { label: '宿主机操作', tagClass: 'tag-accent' };
  if (a.startsWith('employee.')) return { label: '数字员工变更', tagClass: 'tag-ok' };
  if (a.startsWith('approval.')) return { label: '高危审批', tagClass: 'tag-warn' };
  if (a.startsWith('guard.')) return { label: '安全护栏', tagClass: 'tag-warn' };
  if (a.startsWith('task.') || a.startsWith('artifact.')) return { label: '任务与产物', tagClass: 'tag-info' };
  return { label: action || '未知事件', tagClass: 'tag-lock' };
}

export function describeResourceType(rt: string): string {
  const m: Record<string, string> = {
    runner: '宿主机',
    runner_enroll_token: '配对码',
    employee: '数字员工',
    user: '用户账号',
    task: '任务单',
    artifact: '执行产物',
    approval: '审批单',
    redaction_rule: '脱敏规则',
    factory: '工作区',
    im_binding: '消息渠道',
  };
  return m[rt] || rt || '—';
}

function localDateStr(offsetDays = 0): string {
  const d = new Date();
  d.setDate(d.getDate() + offsetDays);
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, '0');
  const day = String(d.getDate()).padStart(2, '0');
  return `${y}-${m}-${day}`;
}

function csvCell(v: string): string {
  const s = String(v ?? '');
  return `"${s.replace(/"/g, '""')}"`;
}

type RangeKey = 'all' | 'today' | '7d' | '30d' | 'custom';

export function AuditView({
  initialResourceId = '',
  onConsumeInitial,
  onToast,
}: {
  initialResourceId?: string;
  onConsumeInitial?: () => void;
  onToast: (msg: string) => void;
}) {
  const [draft, setDraft] = useState<AuditQueryParams>({
    q: '',
    category: '',
    actor: '',
    resourceType: '',
    resourceId: initialResourceId || '',
    from: '',
    to: '',
  });
  const [applied, setApplied] = useState<AuditQueryParams>({
    resourceId: initialResourceId || '',
    page: 1,
    pageSize: 20,
  });
  const [range, setRange] = useState<RangeKey>('all');
  const [result, setResult] = useState<AuditQueryResult>({
    items: [],
    total: 0,
    page: 1,
    pageSize: 20,
    actors: [],
    resourceTypes: [],
  });
  const [loading, setLoading] = useState(false);
  const [err, setErr] = useState('');

  useEffect(() => {
    if (initialResourceId) {
      setDraft((prev) => ({ ...prev, resourceId: initialResourceId }));
      setApplied((prev) => ({ ...prev, resourceId: initialResourceId, page: 1 }));
      onConsumeInitial?.();
    }
  }, [initialResourceId, onConsumeInitial]);

  const fetchList = useCallback(async (params: AuditQueryParams) => {
    setLoading(true);
    setErr('');
    try {
      const res = await api.queryAudit(params);
      setResult(res);
    } catch (e: any) {
      setErr(e?.message || '查询审计记录失败');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void fetchList(applied);
  }, [applied, fetchList]);

  const runSearch = () => {
    setApplied({
      ...draft,
      page: 1,
      pageSize: applied.pageSize || 20,
    });
  };

  const resetAll = () => {
    const empty: AuditQueryParams = {
      q: '',
      category: '',
      actor: '',
      resourceType: '',
      resourceId: '',
      from: '',
      to: '',
    };
    setRange('all');
    setDraft(empty);
    setApplied({ page: 1, pageSize: applied.pageSize || 20 });
  };

  const pickRange = (key: RangeKey) => {
    setRange(key);
    if (key === 'all') {
      setDraft((p) => ({ ...p, from: '', to: '' }));
      setApplied((p) => ({ ...p, from: '', to: '', page: 1 }));
    } else if (key === 'today') {
      const d = localDateStr(0);
      setDraft((p) => ({ ...p, from: d, to: d }));
      setApplied((p) => ({ ...p, from: d, to: d, page: 1 }));
    } else if (key === '7d') {
      const from = localDateStr(-6);
      const to = localDateStr(0);
      setDraft((p) => ({ ...p, from, to }));
      setApplied((p) => ({ ...p, from, to, page: 1 }));
    } else if (key === '30d') {
      const from = localDateStr(-29);
      const to = localDateStr(0);
      setDraft((p) => ({ ...p, from, to }));
      setApplied((p) => ({ ...p, from, to, page: 1 }));
    }
  };

  const exportCSV = async () => {
    try {
      const res = await api.queryAudit({ ...applied, page: 1, pageSize: 200 });
      const header = ['时间', '事件分类', '原始动作', '操作人', '操作人ID', '对象类型', '对象ID', '详情'];
      const rows = (res.items || []).map((a: AuditLog) => [
        a.createdAt,
        describeAuditAction(a.action).label,
        a.action,
        a.actorName || '系统',
        a.actorId,
        describeResourceType(a.resourceType),
        a.resourceId,
        a.detail,
      ]);
      const csv = '\uFEFF' + [header, ...rows].map((r) => r.map(csvCell).join(',')).join('\r\n');
      const blob = new Blob([csv], { type: 'text/csv;charset=utf-8;' });
      const url = URL.createObjectURL(blob);
      const link = document.createElement('a');
      link.href = url;
      link.download = `uniworker-audit-${localDateStr(0).replace(/-/g, '')}.csv`;
      document.body.appendChild(link);
      link.click();
      document.body.removeChild(link);
      URL.revokeObjectURL(url);
      onToast(`已导出 ${rows.length} 条审计记录${res.total > rows.length ? '（最多 200 条）' : ''}`);
    } catch (e: any) {
      onToast(e?.message || '导出失败');
    }
  };

  const page = result.page || 1;
  const pageSize = result.pageSize || 20;
  const total = result.total || 0;
  const totalPages = Math.max(1, Math.ceil(total / pageSize));
  const startIdx = total === 0 ? 0 : (page - 1) * pageSize + 1;
  const endIdx = Math.min(total, page * pageSize);

  return (
    <div className="scroll">
      <div className="wrap" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
        <div className="panel-card">
          <div className="panel-card-bd" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
            <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(170px, 1fr))', gap: 10 }}>
              <input
                className="input input-sm"
                placeholder="搜索详情、对象 ID、动作、IP…"
                value={draft.q || ''}
                onChange={(e) => setDraft((p) => ({ ...p, q: e.target.value }))}
                onKeyDown={(e) => e.key === 'Enter' && runSearch()}
              />
              <select
                className="select select-sm"
                value={draft.category || ''}
                onChange={(e) => {
                  const category = e.target.value;
                  setDraft((p) => ({ ...p, category }));
                  setApplied((p) => ({ ...p, category, page: 1 }));
                }}
              >
                <option value="">全部事件分类</option>
                <option value="auth">登录与账号</option>
                <option value="runner">宿主机与 MCP</option>
                <option value="employee">数字员工</option>
                <option value="task,artifact">任务与产物</option>
                <option value="approval">高危审批</option>
                <option value="guard">安全与脱敏</option>
                <option value="factory,channel">工作区与渠道</option>
              </select>
              <select
                className="select select-sm"
                value={draft.resourceType || ''}
                onChange={(e) => {
                  const resourceType = e.target.value;
                  setDraft((p) => ({ ...p, resourceType }));
                  setApplied((p) => ({ ...p, resourceType, page: 1 }));
                }}
              >
                <option value="">全部对象类型</option>
                {result.resourceTypes.map((rt) => (
                  <option key={rt} value={rt}>
                    {describeResourceType(rt)} ({rt})
                  </option>
                ))}
              </select>
              <input
                className="input input-sm"
                placeholder="对象 ID，如 rn-hz-dt-7035"
                value={draft.resourceId || ''}
                onChange={(e) => setDraft((p) => ({ ...p, resourceId: e.target.value }))}
                onKeyDown={(e) => e.key === 'Enter' && runSearch()}
              />
              <select
                className="select select-sm"
                value={draft.actor || ''}
                onChange={(e) => {
                  const actor = e.target.value;
                  setDraft((p) => ({ ...p, actor }));
                  setApplied((p) => ({ ...p, actor, page: 1 }));
                }}
              >
                <option value="">全部操作人</option>
                {result.actors.map((actor) => (
                  <option key={actor} value={actor}>
                    {actor}
                  </option>
                ))}
              </select>
            </div>

            <div
              style={{
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'space-between',
                gap: 10,
                flexWrap: 'wrap',
              }}
            >
              <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                <div className="seg">
                  {(
                    [
                      ['all', '全部'],
                      ['today', '今日'],
                      ['7d', '近 7 天'],
                      ['30d', '近 30 天'],
                    ] as [RangeKey, string][]
                  ).map(([k, label]) => (
                    <button key={k} className={range === k ? 'active' : ''} onClick={() => pickRange(k)}>
                      {label}
                    </button>
                  ))}
                </div>
                <input
                  type="date"
                  className="input input-sm"
                  style={{ width: 138 }}
                  value={draft.from || ''}
                  onChange={(e) => {
                    setRange('custom');
                    setDraft((p) => ({ ...p, from: e.target.value }));
                  }}
                />
                <span style={{ color: 'var(--ink-3)', fontSize: 12 }}>至</span>
                <input
                  type="date"
                  className="input input-sm"
                  style={{ width: 138 }}
                  value={draft.to || ''}
                  onChange={(e) => {
                    setRange('custom');
                    setDraft((p) => ({ ...p, to: e.target.value }));
                  }}
                />
              </div>

              <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                <button className="btn btn-violet btn-sm" onClick={runSearch} disabled={loading}>
                  {loading ? '查询中…' : '查询'}
                </button>
                <button className="btn btn-sm" onClick={resetAll}>
                  重置
                </button>
                <button className="btn btn-sm" onClick={exportCSV}>
                  导出 CSV
                </button>
              </div>
            </div>
          </div>
        </div>

        {err && (
          <div role="alert" className="strip">
            {err}
          </div>
        )}

        <div className="panel-card">
          <div className="panel-card-hd">
            <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
              <span className="panel-card-t">审计流水列表</span>
              <span className="tag tag-lock">共 {total} 条记录</span>
            </div>
            <div style={{ display: 'flex', alignItems: 'center', gap: 8, fontSize: 12, color: 'var(--ink-3)' }}>
              <span>每页</span>
              <select
                className="select select-sm"
                style={{ width: 72 }}
                value={pageSize}
                onChange={(e) => {
                  const ps = Number(e.target.value) || 20;
                  setApplied((p) => ({ ...p, page: 1, pageSize: ps }));
                }}
              >
                <option value={20}>20</option>
                <option value={50}>50</option>
                <option value={100}>100</option>
              </select>
            </div>
          </div>

          {result.items.length ? (
            <div style={{ overflowX: 'auto' }}>
              <table className="htable">
                <thead>
                  <tr>
                    <th style={{ width: 156 }}>时间</th>
                    <th style={{ width: 170 }}>事件类型</th>
                    <th style={{ width: 140 }}>操作人</th>
                    <th style={{ width: 180 }}>目标对象</th>
                    <th>详情</th>
                  </tr>
                </thead>
                <tbody>
                  {result.items.map((a) => {
                    const meta = describeAuditAction(a.action);
                    return (
                      <tr key={a.id}>
                        <td className="mono" style={{ whiteSpace: 'nowrap', color: 'var(--ink-2)', fontSize: 12 }}>
                          {a.createdAt}
                        </td>
                        <td>
                          <span className={`pill ${meta.tagClass}`}>{meta.label}</span>
                          <div className="mono" style={{ fontSize: 11, color: 'var(--ink-3)', marginTop: 2 }}>
                            {a.action}
                          </div>
                        </td>
                        <td>
                          <strong style={{ fontSize: 12.5 }}>{a.actorName || '系统'}</strong>
                          {a.actorId && (
                            <div className="mono" style={{ fontSize: 11, color: 'var(--ink-3)' }}>
                              {a.actorId}
                            </div>
                          )}
                        </td>
                        <td>
                          <div style={{ fontSize: 12, color: 'var(--ink-2)' }}>{describeResourceType(a.resourceType)}</div>
                          {a.resourceId && (
                            <button
                              type="button"
                              className="mono tag tag-lock"
                              style={{ marginTop: 3, cursor: 'pointer' }}
                              title="点击按此对象 ID 筛选"
                              onClick={() => {
                                setDraft((p) => ({ ...p, resourceId: a.resourceId }));
                                setApplied((p) => ({ ...p, resourceId: a.resourceId, page: 1 }));
                              }}
                            >
                              {a.resourceId}
                            </button>
                          )}
                        </td>
                        <td style={{ color: 'var(--ink-2)', wordBreak: 'break-word', lineHeight: 1.55 }}>
                          {a.detail || '—'}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          ) : (
            <div style={{ padding: '42px 20px', textAlign: 'center', color: 'var(--ink-3)' }}>
              <div style={{ fontSize: 13.5, marginBottom: 10 }}>
                {loading ? '正在加载审计记录…' : '未找到符合条件的审计记录'}
              </div>
              {!loading && (
                <button className="btn btn-sm" onClick={resetAll}>
                  重置筛选条件
                </button>
              )}
            </div>
          )}

          <div
            style={{
              padding: '10px 15px',
              borderTop: '1px solid var(--line)',
              background: 'var(--surface-soft)',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
              gap: 10,
              fontSize: 12,
              color: 'var(--ink-2)',
            }}
          >
            <span>
              显示第 {startIdx}–{endIdx} 条 / 共 {total} 条
            </span>
            <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
              <button
                className="btn btn-sm"
                disabled={page <= 1 || loading}
                onClick={() => setApplied((p) => ({ ...p, page: page - 1 }))}
              >
                上一页
              </button>
              <span className="mono">
                {page} / {totalPages}
              </span>
              <button
                className="btn btn-sm"
                disabled={page >= totalPages || loading}
                onClick={() => setApplied((p) => ({ ...p, page: page + 1 }))}
              >
                下一页
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
