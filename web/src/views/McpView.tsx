import { useMemo, useState } from 'react';
import { Blocks, ChevronDown, Copy, RefreshCw } from 'lucide-react';
import { api } from '../lib/api';
import type { RunnerMCPServer, RunnerNode } from '../lib/types';
import { DataTable, Empty, SearchBox, Seg, Status, Switch, SwitchRow, type Column, type Tone } from '../components/ui';

type Row = { runner: RunnerNode; mcp: RunnerMCPServer };
type ToolRow = RunnerMCPServer['tools'][number] & { mcp: RunnerMCPServer; runner: RunnerNode };

const TRANSPORT_LABEL: Record<string, string> = { stdio: 'stdio', streamable_http: 'HTTP', sse: 'SSE' };

function healthOf(r: Row): { label: string; tone: Tone } {
  if (!r.mcp.enabled || r.mcp.healthStatus === 'disabled') return { label: '已停用', tone: 'muted' };
  if (r.runner.status !== 'online') return { label: '离线', tone: 'danger' };
  if (r.mcp.healthStatus === 'online') return { label: '在线', tone: 'ok' };
  return { label: '异常', tone: 'wait' };
}

function needsApproval(m: RunnerMCPServer) {
  return !!m.policies?.requireHitl || (m.tools || []).some((t) => !t.readOnly);
}

export function McpView({
  runners,
  reload,
  toast,
}: {
  runners: RunnerNode[];
  reload: () => void;
  toast: (v: string) => void;
}) {
  const [q, setQ] = useState('');
  const [tab, setTab] = useState<'services' | 'tools'>('services');
  const [fTransport, setFTransport] = useState('');
  const [fHealth, setFHealth] = useState('');
  const [fRisk, setFRisk] = useState('');
  const [fHost, setFHost] = useState('');
  const [open, setOpen] = useState('');
  const [busy, setBusy] = useState('');

  const rows = useMemo<Row[]>(
    () => runners.flatMap((r) => (r.mcpServers || []).map((m) => ({ runner: r, mcp: m }))),
    [runners],
  );

  const dupCount = useMemo(() => {
    const map = new Map<string, number>();
    for (const r of rows) {
      const key = r.mcp.mcpName.toLowerCase();
      map.set(key, (map.get(key) || 0) + 1);
    }
    return map;
  }, [rows]);

  const base = rows.filter((r) => {
    if (fTransport && r.mcp.transport !== fTransport) return false;
    if (fHealth && healthOf(r).label !== fHealth) return false;
    if (fRisk === 'hitl' && !needsApproval(r.mcp)) return false;
    if (fRisk === 'ro' && needsApproval(r.mcp)) return false;
    if (fHost && r.runner.id !== fHost) return false;
    return true;
  });

  const kw = q.trim().toLowerCase();
  const services = base.filter(
    (r) =>
      !kw ||
      r.mcp.mcpName.toLowerCase().includes(kw) ||
      r.runner.name.toLowerCase().includes(kw) ||
      (r.mcp.tools || []).some((t) => t.name.toLowerCase().includes(kw)),
  );
  const tools: ToolRow[] = base
    .flatMap((r) => (r.mcp.tools || []).map((t) => ({ ...t, mcp: r.mcp, runner: r.runner })))
    .filter(
      (t) =>
        !kw ||
        t.name.toLowerCase().includes(kw) ||
        t.mcp.mcpName.toLowerCase().includes(kw) ||
        t.runner.name.toLowerCase().includes(kw),
    );

  const hasFilter = !!(fTransport || fHealth || fRisk || fHost || kw);
  const clearAll = () => {
    setFTransport('');
    setFHealth('');
    setFRisk('');
    setFHost('');
    setQ('');
  };

  async function probe(runner: RunnerNode) {
    setBusy(runner.id);
    try {
      const res = await api.probeRunner(runner.id);
      const list = res?.mcpServers || [];
      const online = list.filter((m: { healthStatus?: string }) => m.healthStatus === 'online').length;
      toast(`「${runner.name}」探活完成：${list.length} 个 MCP，在线 ${online} 个`);
      reload();
    } catch (e: any) {
      toast(e.message);
    } finally {
      setBusy('');
    }
  }

  async function copy(text: string, label: string) {
    try {
      await navigator.clipboard.writeText(text);
      toast(`已复制${label}`);
    } catch {
      toast('复制失败，请手动选择');
    }
  }

  const toolColumns: Column<ToolRow>[] = [
    { key: 'name', header: '工具', render: (t) => <code className="mono">{t.name}</code> },
    { key: 'mcp', header: '所属 MCP', render: (t) => t.mcp.mcpName },
    { key: 'host', header: '所在电脑', render: (t) => t.runner.name },
    { key: 'zone', header: '网络域', render: (t) => t.runner.networkZone },
    {
      key: 'ro',
      header: '调用方式',
      render: (t) => (t.readOnly ? <Status tone="ok">只读直通</Status> : <Status tone="wait">需审批</Status>),
    },
    {
      key: 'act',
      header: '',
      align: 'right',
      render: (t) => (
        <button className="btn btn-sm" onClick={() => copy(`${t.runner.id}__${t.mcp.mcpName}__${t.name}`, '工具标识')}>
          <Copy size={12} /> 复制
        </button>
      ),
    },
  ];

  return (
    <div className="scroll">
      <div className="wrap mcp-page">
        <div className="mcp-toolbar">
          <SearchBox value={q} onChange={setQ} placeholder="搜索 MCP、工具或电脑" />
          <Seg
            value={tab}
            onChange={setTab}
            options={[
              { value: 'services', label: `服务 ${services.length}` },
              { value: 'tools', label: `全部工具 ${tools.length}` },
            ]}
          />
        </div>

        <div className="mcp-facets">
          <select className="select select-sm" value={fTransport} onChange={(e) => setFTransport(e.target.value)} aria-label="接入类型">
            <option value="">全部接入类型</option>
            <option value="stdio">stdio</option>
            <option value="streamable_http">HTTP</option>
            <option value="sse">SSE</option>
          </select>
          <select className="select select-sm" value={fHealth} onChange={(e) => setFHealth(e.target.value)} aria-label="状态">
            <option value="">全部状态</option>
            <option value="在线">在线</option>
            <option value="异常">异常</option>
            <option value="离线">离线</option>
            <option value="已停用">已停用</option>
          </select>
          <select className="select select-sm" value={fRisk} onChange={(e) => setFRisk(e.target.value)} aria-label="风险">
            <option value="">全部风险</option>
            <option value="ro">全部只读</option>
            <option value="hitl">含需审批</option>
          </select>
          <select className="select select-sm" value={fHost} onChange={(e) => setFHost(e.target.value)} aria-label="所在电脑">
            <option value="">全部电脑</option>
            {runners.map((r) => (
              <option key={r.id} value={r.id}>
                {r.name}
              </option>
            ))}
          </select>
          {hasFilter && (
            <button className="btn btn-sm" onClick={clearAll}>
              清除筛选
            </button>
          )}
        </div>

        {tab === 'services' ? (
          services.length === 0 ? (
            <Empty title="没有匹配的 MCP 服务" hint={hasFilter ? '试试清除筛选条件' : '接入电脑后会在此列出本机 MCP'} />
          ) : (
            <div className="mcp-list">
              {services.map((r) => {
                const o = open === r.mcp.id;
                const h = healthOf(r);
                const list = r.mcp.tools || [];
                const hit = list.filter((t) => !t.readOnly).length;
                const dup = dupCount.get(r.mcp.mcpName.toLowerCase()) || 1;
                return (
                  <div key={r.mcp.id} className={`mcp-row${o ? ' open' : ''}`} id={`mcp-${r.mcp.id}`}>
                    <button className="mcp-head" aria-expanded={o} onClick={() => setOpen(o ? '' : r.mcp.id)}>
                      <ChevronDown size={16} className={`chev${o ? ' on' : ''}`} />
                      <span className="rt-ico">
                        <Blocks size={15} />
                      </span>
                      <span className="mcp-title">
                        <b>{r.mcp.mcpName}</b>
                      </span>
                      {dup > 1 && (
                        <span className="dup-badge" title="多台电脑上有同名 MCP，靠所在电脑区分">
                          同名 ×{dup}
                        </span>
                      )}
                      <span className="host-chip">
                        <i />
                        {r.runner.name}
                      </span>
                      <span className="node-kind">{TRANSPORT_LABEL[r.mcp.transport] || r.mcp.transport}</span>
                      <span className="risk-bar" title={`${list.length - hit} 只读 · ${hit} 需审批`}>
                        <i className="ro" style={{ flex: Math.max(list.length - hit, 0.0001) }} />
                        <i className="hitl" style={{ flex: Math.max(hit, 0.0001) }} />
                      </span>
                      <span className="sub">
                        {list.length} 工具{hit ? ` · ${hit} 需审批` : ''}
                      </span>
                      <Status tone={h.tone}>{h.label}</Status>
                    </button>
                    {o && (
                      <div className="mcp-body">
                        <div className="kv-mini">
                          <span>接入方式</span>
                          <span>{TRANSPORT_LABEL[r.mcp.transport] || r.mcp.transport}</span>
                          <span>生命周期</span>
                          <span>{r.mcp.lifecycle}</span>
                          <span>所在电脑</span>
                          <span>
                            {r.runner.name} · {r.runner.networkZone}
                          </span>
                          <span>最近探活</span>
                          <span>{r.mcp.lastProbeAt || '未探活'}</span>
                          {r.mcp.lastError && (
                            <>
                              <span>最近错误</span>
                              <span>{r.mcp.lastError}</span>
                            </>
                          )}
                        </div>

                        <div className="mcp-policy">
                          <SwitchRow label="SQL 只读（AST 校验）" hint="在本机 Agent 配置中更改">
                            <Switch checked={!!r.mcp.policies?.readOnlySql} onChange={() => {}} label="SQL 只读" disabled />
                          </SwitchRow>
                          <SwitchRow label="PII 脱敏" hint="在本机 Agent 配置中更改">
                            <Switch checked={!!r.mcp.policies?.redactPii} onChange={() => {}} label="PII 脱敏" disabled />
                          </SwitchRow>
                          <SwitchRow label="整体需人工审批" hint="在本机 Agent 配置中更改">
                            <Switch checked={!!r.mcp.policies?.requireHitl} onChange={() => {}} label="整体需人工审批" warn disabled />
                          </SwitchRow>
                        </div>

                        <div className="mcp-actions">
                          <button className="btn btn-sm" disabled={busy === r.runner.id} onClick={() => probe(r.runner)}>
                            <RefreshCw size={12} /> {busy === r.runner.id ? '探活中…' : '探活'}
                          </button>
                        </div>

                        <DataTable
                          rows={list}
                          rowKey={(t) => t.name}
                          columns={[
                            { key: 'name', header: '工具', render: (t) => <code className="mono">{t.name}</code> },
                            { key: 'desc', header: '说明', render: (t) => t.description || '—' },
                            {
                              key: 'ro',
                              header: '调用方式',
                              render: (t) =>
                                t.readOnly ? <Status tone="ok">只读直通</Status> : <Status tone="wait">需审批</Status>,
                            },
                            {
                              key: 'act',
                              header: '',
                              align: 'right',
                              render: (t) => (
                                <button className="btn btn-sm" onClick={() => copy(t.name, '工具名')}>
                                  <Copy size={12} /> 复制
                                </button>
                              ),
                            },
                          ]}
                          empty={<Empty title="该 MCP 暂无工具" />}
                        />
                      </div>
                    )}
                  </div>
                );
              })}
            </div>
          )
        ) : (
          <DataTable
            rows={tools}
            columns={toolColumns}
            rowKey={(t) => `${t.runner.id}:${t.mcp.mcpName}:${t.name}`}
            empty={<Empty title="没有匹配的工具" />}
          />
        )}
      </div>
    </div>
  );
}
