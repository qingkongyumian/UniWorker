import React, { useCallback, useEffect, useState } from 'react';
import { api } from '../lib/api';
import type { AuditLog, Employee, Factory, RunnerNode } from '../lib/types';
import { describeAuditAction } from './AuditView';
import { Seg, Status } from '../components/ui';

const AGENT_CLIS = new Set([
  'codex', 'claude', 'qoder', 'qodercli', 'qoderclicn', 'agy', 'antigravity',
  'cursor', 'cursor-agent', 'codebuddy', 'trae', 'traecli', 'opencode',
  'gemini', 'qwen', 'kimi', 'copilot', 'kiro-cli', 'aider',
]);

async function copyText(text: string): Promise<boolean> {
  if (navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {}
  }
  try {
    const ta = document.createElement('textarea');
    ta.value = text;
    ta.style.position = 'fixed';
    ta.style.opacity = '0';
    document.body.appendChild(ta);
    ta.select();
    const ok = document.execCommand('copy');
    document.body.removeChild(ta);
    return ok;
  } catch {
    return false;
  }
}

export function HostsView({
  factory,
  runners,
  employees: _employees,
  onReload,
  onOpenConnect,
  onOpenEmployee: _onOpenEmployee,
  onOpenAudit,
  onToast,
}: {
  factory: Factory;
  runners: RunnerNode[];
  employees: Employee[];
  onReload: () => void;
  onOpenConnect: () => void;
  onOpenEmployee: (empId: string) => void;
  onOpenAudit?: (resourceId: string) => void;
  onToast: (msg: string) => void;
}) {
  const [selectedId, setSelectedId] = useState('');
  const [tab, setTab] = useState<'mcp' | 'runtime' | 'settings'>('mcp');
  const [expandedMcps, setExpandedMcps] = useState<Record<string, boolean>>({});
  const [auditLogs, setAuditLogs] = useState<AuditLog[]>([]);
  const [auditLoading, setAuditLoading] = useState(false);
  const [view, setView] = useState<'console' | 'grid'>('console');

  const h = runners.find((r) => r.id === selectedId) || runners[0];

  const [formName, setFormName] = useState('');
  const [formZone, setFormZone] = useState('');
  const [formMaxConc, setFormMaxConc] = useState(2);
  const [formVis, setFormVis] = useState('owner_only');
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (!h) return;
    setFormName(h.name || '');
    setFormZone(h.networkZone || '');
    setFormMaxConc(h.maxConcurrentTasks || 2);
    setFormVis(h.visibility || 'owner_only');
  }, [h?.id, h?.name, h?.networkZone, h?.maxConcurrentTasks, h?.visibility]);

  const loadRunnerAudit = useCallback(async (runnerId: string) => {
    setAuditLoading(true);
    try {
      const res = await api.queryAudit({ resourceId: runnerId, pageSize: 12 });
      setAuditLogs(res.items || []);
    } catch {
      setAuditLogs([]);
    } finally {
      setAuditLoading(false);
    }
  }, []);

  useEffect(() => {
    if (h?.id && tab === 'runtime') {
      void loadRunnerAudit(h.id);
    }
  }, [h?.id, tab, loadRunnerAudit]);

  if (!runners.length) {
    return (
      <div className="scroll">
        <div style={{ maxWidth: 480, margin: '90px auto', textAlign: 'center' }}>
          <h3>为「{factory.name}」接入第一台宿主机</h3>
          <p style={{ color: 'var(--ink-2)' }}>
            在运行着需要使用工具的电脑上运行一行安装命令，纯出站加密连回当前工作区，无需开放任何公网端口。
          </p>
          <button className="btn btn-violet" onClick={onOpenConnect}>
            + 启动接入向导
          </button>
        </div>
      </div>
    );
  }

  const mcps = h.mcpServers || [];
  const onlineCount = runners.filter((r) => r.status === 'online').length;
  const totalMcps = runners.reduce((n, r) => n + (r.mcpServers || []).filter((m) => m.enabled).length, 0);

  const toggleVisibility = async (vis: string) => {
    try {
      await api.updateRunnerPolicy(h.id, { visibility: vis });
      onToast(
        `已更新可见范围为「${vis === 'owner_only' ? '仅自己' : vis === 'shared' ? '指定成员' : '工作区共享'}」`,
      );
      onReload();
    } catch (e: any) {
      onToast(e?.message || '更新失败');
    }
  };

  const saveDeviceSettings = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    try {
      const conc = Math.max(1, Math.min(16, Number(formMaxConc) || 2));
      await api.updateRunnerPolicy(h.id, {
        name: formName.trim(),
        networkZone: formZone.trim(),
        maxConcurrentTasks: conc,
        visibility: formVis,
      });
      onToast('已保存设备设置');
      onReload();
    } catch (err: any) {
      onToast(err?.message || '保存失败');
    } finally {
      setSaving(false);
    }
  };

  const runProbe = async () => {
    try {
      const r = await api.probeRunner(h.id);
      const list = r?.mcpServers || [];
      onToast(
        list.length
          ? `「${h.name}」探活完成：${list.length} 个 MCP，其中在线 ${list.filter((m: any) => m.healthStatus === 'online').length} 个`
          : `「${h.name}」当前没有已接入的 MCP，探活只检查已导入的服务。请在该电脑运行 uniworker-agent ui，在“自动发现的本机 MCP”中点击导入。`,
      );
      onReload();
    } catch (e: any) {
      onToast(e?.message || '探测失败（确认宿主机在线）');
    }
  };

  const probeHost = async (runner: RunnerNode) => {
    try {
      const r = await api.probeRunner(runner.id);
      const list = r?.mcpServers || [];
      onToast(
        `「${runner.name}」探活完成：${list.length} 个 MCP，在线 ${list.filter((m: { healthStatus?: string }) => m.healthStatus === 'online').length} 个`,
      );
      onReload();
    } catch (e: any) {
      onToast(e?.message || '探测失败（确认宿主机在线）');
    }
  };

  const runRevoke = async () => {
    if (!window.confirm(`确认吊销并断开宿主机「${h.name}」？`)) return;
    try {
      await api.revokeRunner(h.id);
      onToast('已吊销设备 Ed25519 公钥并断开隧道');
      onReload();
    } catch (e: any) {
      onToast(e?.message || '吊销失败');
    }
  };

  const handleCopy = async (text: string, label: string) => {
    const ok = await copyText(text);
    onToast(ok ? `已复制${label}` : '复制失败，请手动选中复制');
  };

  const isWin = (h.osArch || '').toLowerCase().includes('win');
  const caps = h.capabilities || [];
  const agentClis = caps.filter((c) => AGENT_CLIS.has(c.toLowerCase()));
  const sysTools = caps.filter((c) => !AGENT_CLIS.has(c.toLowerCase()));

  const uiCmd = isWin ? '& "$env:LOCALAPPDATA\\UniWorker\\uniworker-agent.exe" ui' : 'uniworker-agent ui';
  const uiPortHint = isWin ? '默认监听 127.0.0.1:19877' : '默认监听 127.0.0.1:19876';
  const svcCmd = isWin
    ? '& "$env:LOCALAPPDATA\\UniWorker\\uniworker-agent.exe" service status'
    : 'systemctl --user status uniworker-agent';
  const logPath = isWin ? '%USERPROFILE%\\.uniworker\\logs\\agent.log' : '~/.uniworker/logs/agent.log';

  if (view === 'grid') {
    return (
      <div className="scroll">
        <div className="wrap hosts-page">
          <div className="hosts-toolbar">
            <Seg
              value={view}
              onChange={setView}
              options={[
                { value: 'console', label: '分栏控制台' },
                { value: 'grid', label: '设备卡片' },
              ]}
            />
            <span className="hosts-count">
              {onlineCount} 在线 · {runners.length} 台 · {totalMcps} 个启用 MCP
            </span>
            <button className="btn btn-violet btn-sm" onClick={onOpenConnect}>
              + 接入电脑
            </button>
          </div>
          <div className="host-grid">
            {runners.map((x) => {
              const on = x.status === 'online';
              const list = x.mcpServers || [];
              const tools = list.reduce((n, m) => n + (m.tools?.length || 0), 0);
              return (
                <div key={x.id} className="host-card">
                  <div className="host-card-hd">
                    <b className="truncate">{x.name}</b>
                    <Status tone={on ? 'ok' : x.status === 'revoked' ? 'danger' : 'muted'}>
                      {on ? '在线' : x.status === 'revoked' ? '已吊销' : '离线'}
                    </Status>
                  </div>
                  <div className="host-card-meta">
                    {x.networkZone} · {x.osArch || '系统未知'} · Agent {x.agentVersion || '版本未知'}
                  </div>
                  <div className="host-card-kv">
                    <span>MCP</span>
                    <b>{list.length}</b>
                    <span>工具</span>
                    <b>{tools}</b>
                    <span>并发</span>
                    <b>
                      {x.activeTasks || 0} / {x.maxConcurrentTasks || 0}
                    </b>
                  </div>
                  <div className="host-card-ft">
                    {x.e2eeEnabled && <span className="tag tag-accent">E2EE</span>}
                    <span className="hosts-heartbeat mono">{x.lastHeartbeatAt || '无心跳'}</span>
                    <button className="btn btn-sm" onClick={() => probeHost(x)}>
                      探活
                    </button>
                    <button
                      className="btn btn-sm"
                      onClick={() => {
                        setSelectedId(x.id);
                        setView('console');
                      }}
                    >
                      打开控制台
                    </button>
                  </div>
                </div>
              );
            })}
          </div>
        </div>
      </div>
    );
  }

  return (
    <div className="wb">
      <aside className="wb-list" style={{ width: 292 }}>
        <div className="wb-list-hd">
          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
            <strong style={{ fontSize: 12.5 }}>已接入的电脑</strong>
            <span style={{ fontSize: 11.5, color: 'var(--ink-3)' }}>
              {onlineCount} 在线 · {totalMcps} MCP
            </span>
          </div>
          <Seg
            value={view}
            onChange={setView}
            options={[
              { value: 'console', label: '分栏控制台' },
              { value: 'grid', label: '设备卡片' },
            ]}
          />
        </div>
        <div className="wb-list-body">
          {runners.map((x) => {
            const on = x.status === 'online';
            return (
              <div
                key={x.id}
                className={`wb-item ${x.id === h.id ? 'active' : ''}`}
                onClick={() => {
                  setSelectedId(x.id);
                }}
              >
                <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8 }}>
                  <div style={{ display: 'flex', alignItems: 'center', gap: 7, minWidth: 0 }}>
                    <span className={`dot ${on ? 'dot-ok pulse' : 'dot-muted'}`} />
                    <strong className="truncate" style={{ fontSize: 13.5 }}>
                      {x.name}
                    </strong>
                  </div>
                  <span className="mono" style={{ fontSize: 11, color: on ? 'var(--ok)' : 'var(--ink-3)' }}>
                    {on ? '在线' : '离线'}
                  </span>
                </div>
                <div style={{ fontSize: 11.5, color: 'var(--ink-2)' }}>
                  {x.networkZone} · {x.osArch || '系统未知'}
                </div>
                <div
                  style={{ fontSize: 11, color: 'var(--ink-3)', display: 'flex', justifyContent: 'space-between' }}
                >
                  <span>
                    {(x.mcpServers || []).length} 个 MCP ·{' '}
                    {(x.mcpServers || []).reduce((n, m) => n + (m.tools?.length || 0), 0)} 个工具
                  </span>
                  <span>
                    {x.visibility === 'owner_only'
                      ? '仅自己'
                      : x.visibility === 'shared'
                        ? '指定成员'
                        : '工作区共享'}
                  </span>
                </div>
              </div>
            );
          })}
        </div>
      </aside>

      <section className="wb-main">
        <div
          style={{
            background: 'var(--surface)',
            borderBottom: '1px solid var(--line)',
            padding: '16px 24px 0',
            flexShrink: 0,
          }}
        >
          <div
            style={{
              display: 'flex',
              alignItems: 'flex-start',
              justifyContent: 'space-between',
              gap: 14,
              flexWrap: 'wrap',
            }}
          >
            <div>
              <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
                <h1 style={{ margin: 0, fontSize: 20, fontWeight: 750 }}>{h.name}</h1>
                <Status tone={h.status === 'online' ? 'ok' : 'muted'}>
                  {h.status === 'online' ? '在线' : h.status === 'revoked' ? '已吊销' : '离线'}
                </Status>
                {h.e2eeEnabled && <span className="tag tag-accent">E2EE 隧道</span>}
              </div>
              <div style={{ fontSize: 12, color: 'var(--ink-3)', marginTop: 4 }}>
                {h.networkZone} · {h.osArch || 'native'} · Agent {h.agentVersion || '版本未知'} ·{' '}
                <span className="mono">{h.keyFingerprint || h.id}</span>
              </div>
            </div>
            <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
              <select
                className="select select-sm"
                style={{ width: 116 }}
                value={h.visibility || 'owner_only'}
                onChange={(e) => toggleVisibility(e.target.value)}
              >
                <option value="owner_only">仅自己</option>
                <option value="shared">指定成员</option>
                <option value="org">工作区共享</option>
              </select>
              <button className="btn btn-sm" onClick={runProbe}>
                刷新已接入工具
              </button>
              <button className="btn btn-danger btn-sm" onClick={runRevoke}>
                吊销断开
              </button>
            </div>
          </div>
          <div className="utabs" style={{ padding: 0, borderBottom: 0, marginTop: 10 }}>
            <button className={`utab ${tab === 'mcp' ? 'active' : ''}`} onClick={() => setTab('mcp')}>
              本机工具 MCP <span className="utab-cnt">{mcps.length}</span>
            </button>
            <button className={`utab ${tab === 'runtime' ? 'active' : ''}`} onClick={() => setTab('runtime')}>
              设备能力与交互记录
            </button>
            <button className={`utab ${tab === 'settings' ? 'active' : ''}`} onClick={() => setTab('settings')}>
              设备设置与本机运维
            </button>
          </div>
        </div>

        <div className="wb-scroll">
          <div className="wb-col" style={{ maxWidth: 980 }}>
            <div className="metric-strip">
              <div className="metric-cell">
                <span className="metric-k">隧道状态</span>
                <span
                  className="metric-v"
                  style={{ color: h.status === 'online' ? 'var(--ok)' : 'var(--ink-3)', fontSize: 16 }}
                >
                  {h.status === 'online' ? '已连接' : '未连接'}
                </span>
                <span className="metric-sub">纯出站 · 不抢 VPN</span>
              </div>
              <div className="metric-cell">
                <span className="metric-k">活跃并发槽位</span>
                <span className="metric-v">
                  {h.activeTasks || 0}/{h.maxConcurrentTasks ?? '—'}
                </span>
                <span className="metric-sub">守护进程自动排队</span>
              </div>
              <div className="metric-cell">
                <span className="metric-k">已启用的 MCP</span>
                <span className="metric-v">
                  {mcps.filter((m) => m.enabled).length}/{mcps.length}
                </span>
                <span className="metric-sub">支持 mcp.d/ 热加载</span>
              </div>
              <div className="metric-cell">
                <span className="metric-k">端到端加密</span>
                <span className="metric-v" style={{ fontSize: 16 }}>
                  {h.e2eeEnabled ? '已开启' : '未开启'}
                </span>
                <span className="metric-sub">Ed25519 + AES-GCM</span>
              </div>
            </div>

            <div className="topo-bar">
              <strong style={{ color: 'var(--ink)' }}>{h.name}</strong>
              <span style={{ color: 'var(--ink-3)' }}>→</span>
              <strong style={{ color: 'var(--brand-accent)' }}>{factory.code} 工作区</strong>
              <span style={{ marginLeft: 'auto', fontSize: 11.5, color: 'var(--ink-3)' }}>
                本地管理命令 <span className="mono">uniworker-agent ui</span>
              </span>
            </div>

            {tab === 'mcp' && (
              <div className="panel-card">
                <div className="panel-card-hd">
                  <span className="panel-card-t">这台电脑已接入的 MCP 服务</span>
                  <span className="mono" style={{ fontSize: 11, color: 'var(--ink-3)' }}>
                    ~/.uniworker/mcp.d/ · 2s 自动更新
                  </span>
                </div>
                <div style={{ padding: '10px 16px', color: 'var(--ink-2)', fontSize: 12 }}>
                  要添加工具，请在这台电脑的终端运行 <code>uniworker-agent ui</code>
                  ，打开输出的网址，在“自动发现的本机 MCP”中选择导入。刷新只检查已接入的工具。
                </div>
                {mcps.length ? (
                  <table className="htable">
                    <thead>
                      <tr>
                        <th style={{ width: 150 }}>服务名称</th>
                        <th style={{ width: 140 }}>传输/模式</th>
                        <th>暴露工具</th>
                        <th style={{ width: 110 }}>安全保护</th>
                        <th style={{ textAlign: 'right', width: 92 }}>健康状态</th>
                      </tr>
                    </thead>
                    <tbody>
                      {mcps.map((m) => {
                        const tools = m.tools || [];
                        const expanded = Boolean(expandedMcps[m.mcpName]);
                        const shown = expanded ? tools : tools.slice(0, 8);
                        return (
                          <tr key={m.mcpName}>
                            <td>
                              <div style={{ display: 'flex', alignItems: 'center', gap: 7 }}>
                                <span className={`dot ${m.enabled ? 'dot-ok' : 'dot-muted'}`} />
                                <strong>{m.mcpName}</strong>
                              </div>
                            </td>
                            <td className="mono" style={{ fontSize: 11.5, color: 'var(--ink-2)' }}>
                              {m.transport} / {m.lifecycle}
                            </td>
                            <td>
                              {tools.length ? (
                                <div style={{ display: 'flex', flexWrap: 'wrap', gap: 5 }}>
                                  {shown.map((t) => (
                                    <span
                                      key={t.name}
                                      className={`mono tag ${t.readOnly ? 'tag-ok' : 'tag-lock'}`}
                                      title={(t.readOnly ? '只读 · ' : '') + (t.description || '')}
                                    >
                                      {t.name}
                                    </span>
                                  ))}
                                  {tools.length > 8 && (
                                    <button
                                      type="button"
                                      className="tag tag-accent"
                                      style={{ cursor: 'pointer', border: '1px dashed var(--brand-accent)' }}
                                      onClick={() =>
                                        setExpandedMcps((prev) => ({
                                          ...prev,
                                          [m.mcpName]: !expanded,
                                        }))
                                      }
                                    >
                                      {expanded ? '收起' : `+${tools.length - 8} 个工具`}
                                    </button>
                                  )}
                                </div>
                              ) : (
                                <span style={{ color: 'var(--ink-3)' }}>—</span>
                              )}
                            </td>
                            <td>
                              <span title="请在本机 Agent 配置中更改策略">
                                {m.policies?.readOnlySql ? 'SQL 只读' : '未声明只读'}
                              </span>
                            </td>
                            <td style={{ textAlign: 'right' }}>
                              <Status
                                tone={
                                  m.healthStatus === 'online'
                                    ? 'ok'
                                    : m.healthStatus === 'error'
                                      ? 'danger'
                                      : 'wait'
                                }
                              >
                                {m.healthStatus || '未知'}
                              </Status>
                            </td>
                          </tr>
                        );
                      })}
                    </tbody>
                  </table>
                ) : (
                  <div style={{ padding: 28, textAlign: 'center', color: 'var(--ink-3)', fontSize: 12.5 }}>
                    该宿主机尚未上报本地 MCP 服务，点击「刷新已接入工具」或在宿主机 `~/.uniworker/mcp.d/` 中放入
                    JSON/YAML 配置。
                  </div>
                )}
              </div>
            )}

            {tab === 'runtime' && (
              <>
                <div className="panel-card">
                  <div className="panel-card-hd">
                    <span className="panel-card-t">设备上报的运行时与本机 CLI</span>
                    <span className="tag tag-lock">共 {caps.length} 项</span>
                  </div>
                  <div className="panel-card-bd" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
                    <div>
                      <div style={{ fontSize: 12, fontWeight: 600, color: 'var(--ink-2)', marginBottom: 7 }}>
                        AI 编程与智能体 CLI
                      </div>
                      <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6 }}>
                        {agentClis.length ? (
                          agentClis.map((c) => (
                            <span key={c} className="mono tag tag-accent">
                              {c}
                            </span>
                          ))
                        ) : (
                          <span style={{ fontSize: 12, color: 'var(--ink-3)' }}>未检测到</span>
                        )}
                      </div>
                    </div>
                    <div>
                      <div style={{ fontSize: 12, fontWeight: 600, color: 'var(--ink-2)', marginBottom: 7 }}>
                        系统与开发工具
                      </div>
                      <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6 }}>
                        {sysTools.length ? (
                          sysTools.map((c) => (
                            <span key={c} className="mono tag tag-lock">
                              {c}
                            </span>
                          ))
                        ) : (
                          <span style={{ fontSize: 12, color: 'var(--ink-3)' }}>未检测到</span>
                        )}
                      </div>
                    </div>
                  </div>
                </div>

                <div className="panel-card">
                  <div className="panel-card-hd">
                    <span className="panel-card-t">这台电脑的平台交互记录</span>
                    <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                      <button
                        className="btn btn-sm"
                        onClick={() => void loadRunnerAudit(h.id)}
                        disabled={auditLoading}
                      >
                        {auditLoading ? '刷新中…' : '刷新记录'}
                      </button>
                      {onOpenAudit && (
                        <button className="btn btn-ghost btn-sm" onClick={() => onOpenAudit(h.id)}>
                          去审计中心查看全部 →
                        </button>
                      )}
                    </div>
                  </div>
                  {auditLogs.length ? (
                    <table className="htable">
                      <thead>
                        <tr>
                          <th style={{ width: 152 }}>时间</th>
                          <th style={{ width: 140 }}>事件类型</th>
                          <th style={{ width: 120 }}>操作人</th>
                          <th>交互详情</th>
                        </tr>
                      </thead>
                      <tbody>
                        {auditLogs.map((a) => {
                          const meta = describeAuditAction(a.action);
                          return (
                            <tr key={a.id}>
                              <td className="mono" style={{ fontSize: 11.5, color: 'var(--ink-2)', whiteSpace: 'nowrap' }}>
                                {a.createdAt}
                              </td>
                              <td>
                                <Status tone={meta.tone}>{meta.label}</Status>
                              </td>
                              <td style={{ fontSize: 12.5 }}>{a.actorName || '系统'}</td>
                              <td style={{ color: 'var(--ink-2)', wordBreak: 'break-word' }}>{a.detail || '—'}</td>
                            </tr>
                          );
                        })}
                      </tbody>
                    </table>
                  ) : (
                    <div style={{ padding: 26, textAlign: 'center', color: 'var(--ink-3)', fontSize: 12.5 }}>
                      {auditLoading ? '正在加载交互记录…' : '暂无与该设备相关的审计交互记录'}
                    </div>
                  )}
                </div>
              </>
            )}

            {tab === 'settings' && (
              <>
                <div className="panel-card">
                  <div className="panel-card-hd">
                    <span className="panel-card-t">当前设备参数设置</span>
                  </div>
                  <form className="panel-card-bd" onSubmit={saveDeviceSettings} style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
                    <div className="edit-grid">
                      <div className="field">
                        <label>设备显示名称</label>
                        <input
                          className="input input-sm"
                          value={formName}
                          onChange={(e) => setFormName(e.target.value)}
                          placeholder="如 HZ-DT-7035"
                        />
                      </div>
                      <div className="field">
                        <label>所属网络域</label>
                        <input
                          className="input input-sm"
                          value={formZone}
                          onChange={(e) => setFormZone(e.target.value)}
                          placeholder="如 office-dev / 客户 VPN"
                        />
                      </div>
                      <div className="field">
                        <label>最大并发槽位（1–16）</label>
                        <input
                          className="input input-sm"
                          type="number"
                          min={1}
                          max={16}
                          value={formMaxConc}
                          onChange={(e) => setFormMaxConc(Number(e.target.value))}
                        />
                      </div>
                      <div className="field">
                        <label>可见与共享范围</label>
                        <select className="select select-sm" value={formVis} onChange={(e) => setFormVis(e.target.value)}>
                          <option value="owner_only">仅自己</option>
                          <option value="shared">指定成员</option>
                          <option value="org">工作区共享</option>
                        </select>
                      </div>
                    </div>
                    <div>
                      <button type="submit" className="btn btn-violet btn-sm" disabled={saving}>
                        {saving ? '保存中…' : '保存设备设置'}
                      </button>
                    </div>
                  </form>
                </div>

                <div className="panel-card">
                  <div className="panel-card-hd">
                    <span className="panel-card-t">本机控制台与服务排障命令</span>
                    <span className="tag tag-lock">{isWin ? 'Windows' : 'Linux / WSL'}</span>
                  </div>
                  <div className="panel-card-bd" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
                    <div>
                      <div style={{ fontWeight: 600, fontSize: 12.5, marginBottom: 4 }}>
                        打开本机 Agent 管理页 <span style={{ color: 'var(--ink-3)', fontWeight: 400 }}>（导入/启停 MCP、查看实时日志 · {uiPortHint}）</span>
                      </div>
                      <div className="code-bar">
                        <code>{uiCmd}</code>
                        <button type="button" className="btn btn-sm" onClick={() => void handleCopy(uiCmd, '管理页命令')}>
                          复制
                        </button>
                      </div>
                    </div>

                    <div>
                      <div style={{ fontWeight: 600, fontSize: 12.5, marginBottom: 4 }}>查看开机自启与后台状态</div>
                      <div className="code-bar">
                        <code>{svcCmd}</code>
                        <button type="button" className="btn btn-sm" onClick={() => void handleCopy(svcCmd, '状态命令')}>
                          复制
                        </button>
                      </div>
                    </div>

                    <div>
                      <div style={{ fontWeight: 600, fontSize: 12.5, marginBottom: 4 }}>本机运行日志文件路径</div>
                      <div className="code-bar">
                        <code>{logPath}</code>
                        <button type="button" className="btn btn-sm" onClick={() => void handleCopy(logPath, '日志路径')}>
                          复制
                        </button>
                      </div>
                    </div>

                    <div
                      style={{
                        display: 'grid',
                        gridTemplateColumns: 'repeat(auto-fit, minmax(200px, 1fr))',
                        gap: 10,
                        paddingTop: 10,
                        borderTop: '1px solid var(--line)',
                        fontSize: 12,
                      }}
                    >
                      <div>
                        <div style={{ color: 'var(--ink-3)', fontSize: 11 }}>设备 ID</div>
                        <div className="mono" style={{ marginTop: 2 }}>{h.id}</div>
                      </div>
                      <div>
                        <div style={{ color: 'var(--ink-3)', fontSize: 11 }}>公钥指纹</div>
                        <div className="mono" style={{ marginTop: 2, wordBreak: 'break-all' }}>{h.keyFingerprint || '—'}</div>
                      </div>
                      <div>
                        <div style={{ color: 'var(--ink-3)', fontSize: 11 }}>最近心跳</div>
                        <div className="mono" style={{ marginTop: 2 }}>{h.lastHeartbeatAt || '—'}</div>
                      </div>
                      <div>
                        <div style={{ color: 'var(--ink-3)', fontSize: 11 }}>租约期限</div>
                        <div style={{ marginTop: 2 }}>{h.leaseExpiresAt || '长期有效'}</div>
                      </div>
                    </div>
                  </div>
                </div>
              </>
            )}
          </div>
        </div>
      </section>
    </div>
  );
}
