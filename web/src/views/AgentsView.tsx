import { useCallback, useEffect, useMemo, useState } from 'react';
import { Plus, RefreshCw } from 'lucide-react';
import { api } from '../lib/api';
import type { AgentCatalogEntry, AgentMatrixRow, RunnerAgentInstance, ServerAgent } from '../lib/types';
import { DataTable, Drawer, Empty, Modal, Seg, Status, type Column, type Tone } from '../components/ui';

type Chip = 'all' | 'online' | 'offline' | 'drift';

function instTone(a: RunnerAgentInstance): Tone {
  if (!a.enabled || a.status === 'missing') return 'muted';
  if (a.status === 'online') return 'ok';
  if (a.status === 'error') return 'danger';
  return 'wait';
}

function instLabel(a: RunnerAgentInstance): string {
  if (!a.enabled || a.status === 'missing') return '已暂停';
  if (a.status === 'online') return '可用';
  if (a.status === 'error') return '异常';
  return a.status || '未知';
}

function drift(a: RunnerAgentInstance): boolean {
  return !!a.latestVersion && !!a.version && a.version !== a.latestVersion;
}

export function AgentsView({
  admin,
  toast,
  onOpenHost,
}: {
  admin: boolean;
  toast: (v: string) => void;
  onOpenHost?: (runnerId: string) => void;
}) {
  const [hosts, setHosts] = useState<AgentMatrixRow[]>([]);
  const [catalog, setCatalog] = useState<AgentCatalogEntry[]>([]);
  const [serverAgents, setServerAgents] = useState<ServerAgent[]>([]);
  const [keyConfigured, setKeyConfigured] = useState(false);
  const [view, setView] = useState<'matrix' | 'table'>('matrix');
  const [chip, setChip] = useState<Chip>('all');
  const [onlyWithInstances, setOnlyWithInstances] = useState(false);
  const [open, setOpen] = useState<{ host: AgentMatrixRow; inst: RunnerAgentInstance } | null>(null);
  const [busy, setBusy] = useState('');
  const [registerOpen, setRegisterOpen] = useState(false);
  const [draft, setDraft] = useState<ServerAgent>({ id: '', name: '', binary: '', version: '', path: '', kind: 'cli', credentialMode: 'env', providerId: '', sandboxDir: '', slots: 1, activeSlots: 0, enabled: true, createdAt: '' });
  const [catalogEdit, setCatalogEdit] = useState<AgentCatalogEntry | null>(null);

  const load = useCallback(async () => {
    try {
      const [matrix, cat, sa] = await Promise.all([api.agents(), api.agentCatalog(), api.serverAgents()]);
      setHosts(matrix.hosts || []);
      setCatalog(cat.catalog || []);
      setServerAgents(sa.agents || []);
      setKeyConfigured(!!sa.keyConfigured);
    } catch (e: any) {
      toast(e.message);
    }
  }, [toast]);

  useEffect(() => {
    void load();
  }, [load]);

  const all = useMemo(() => hosts.flatMap((h) => h.instances.map((inst) => ({ host: h, inst }))), [hosts]);

  const keep = useCallback(
    (a: RunnerAgentInstance) => {
      if (chip === 'online') return a.enabled && a.status === 'online';
      if (chip === 'offline') return !a.enabled || a.status !== 'online';
      if (chip === 'drift') return drift(a);
      return true;
    },
    [chip],
  );

  const counts = useMemo(
    () => ({
      all: all.length,
      online: all.filter((x) => x.inst.enabled && x.inst.status === 'online').length,
      offline: all.filter((x) => !x.inst.enabled || x.inst.status !== 'online').length,
      drift: all.filter((x) => drift(x.inst)).length,
    }),
    [all],
  );

  const rows = useMemo(() => {
    const visibleHosts = onlyWithInstances ? hosts.filter((h) => h.instances.length > 0) : hosts;
    return visibleHosts.map((h) => ({ host: h, instances: h.instances.filter(keep) }));
  }, [hosts, onlyWithInstances, keep]);

  const agentKeys = useMemo(() => {
    const keys = new Set<string>();
    for (const r of rows) for (const a of r.instances) keys.add(a.agentKey);
    return [...keys].sort();
  }, [rows]);

  const flat = useMemo(() => rows.flatMap((r) => r.instances.map((inst) => ({ host: r.host, inst }))), [rows]);

  const columns: Column<{ host: AgentMatrixRow; inst: RunnerAgentInstance }>[] = [
    { key: 'agent', header: 'Agent', render: ({ inst }) => <b>{inst.name || inst.agentKey}</b> },
    { key: 'host', header: '所在电脑', render: ({ host }) => host.runnerName || host.runnerId },
    { key: 'ver', header: '版本', render: ({ inst }) => (inst.version ? <code className="mono">{inst.version}</code> : '—') },
    { key: 'status', header: '状态', render: ({ inst }) => <Status tone={instTone(inst)}>{instLabel(inst)}</Status> },
    {
      key: 'drift',
      header: '版本落后',
      render: ({ inst }) => (drift(inst) ? <Status tone="wait">落后于 {inst.latestVersion}</Status> : '—'),
    },
    { key: 'slots', header: '槽位', align: 'right', render: ({ inst }) => `${inst.activeSlots} / ${inst.slots}` },
  ];

  async function probe(id: string) {
    setBusy(id);
    try {
      const r = await api.probeServerAgent(id);
      toast(r.ok ? `探活成功：${r.version || '已获取路径'}` : `探活失败：${r.error || '未知错误'}`);
      await load();
    } catch (e: any) {
      toast(e.message);
    } finally {
      setBusy('');
    }
  }

  async function toggleArchive(a: ServerAgent) {
    setBusy(a.id);
    try {
      if (a.archivedAt) await api.restoreServerAgent(a.id);
      else await api.archiveServerAgent(a.id);
      await load();
    } catch (e: any) {
      toast(e.message);
    } finally {
      setBusy('');
    }
  }

  async function submitRegister() {
    setBusy('register');
    try {
      await api.saveServerAgent(draft);
      toast(`已登记「${draft.name}」`);
      setRegisterOpen(false);
      setDraft({ ...draft, id: '', name: '', binary: '', sandboxDir: '', providerId: '' });
      await load();
    } catch (e: any) {
      toast(e.message);
    } finally {
      setBusy('');
    }
  }

  async function submitCatalog() {
    if (!catalogEdit) return;
    setBusy('catalog');
    try {
      await api.saveAgentCatalog(catalogEdit);
      toast(`已更新 ${catalogEdit.agentKey} 的目录信息`);
      setCatalogEdit(null);
      await load();
    } catch (e: any) {
      toast(e.message);
    } finally {
      setBusy('');
    }
  }

  const peers = open ? all.filter((x) => x.inst.agentKey === open.inst.agentKey && x.inst.id !== open.inst.id) : [];

  return (
    <div className="scroll">
      <div className="wrap agents-page">
        <div className="agents-toolbar">
          <Seg
            value={view}
            onChange={setView}
            options={[
              { value: 'matrix', label: '运行时矩阵' },
              { value: 'table', label: '表格' },
            ]}
          />
          <div className="chips8 agents-chips">
            {(
              [
                ['all', '全部', counts.all],
                ['online', '可用', counts.online],
                ['offline', '暂停离线', counts.offline],
                ['drift', '版本落后', counts.drift],
              ] as [Chip, string, number][]
            ).map(([key, label, n]) => (
              <button key={key} className={chip === key ? 'on' : undefined} onClick={() => setChip(key)}>
                {label}
                <span>{n}</span>
              </button>
            ))}
          </div>
          <label className="agents-only">
            <input type="checkbox" checked={onlyWithInstances} onChange={(e) => setOnlyWithInstances(e.target.checked)} />
            只看有实例的电脑
          </label>
          <button className="btn btn-sm" onClick={load}>
            <RefreshCw size={12} /> 刷新
          </button>
        </div>

        {view === 'matrix' ? (
          agentKeys.length === 0 ? (
            <Empty title="还没有上报任何 Agent 实例" hint="电脑上的 uniworker-agent 会在连接时上报本机 Agent 清单" />
          ) : (
            <div className="agents-matrix">
              <div className="agents-matrix-hd">
                <span>运行时 × 电脑</span>
                {rows.map((r) => (
                  <span key={r.host.runnerId}>{r.host.runnerName || r.host.runnerId}</span>
                ))}
              </div>
              {agentKeys.map((key) => (
                <div className="agents-matrix-row" key={key}>
                  <span className="agents-key">{key}</span>
                  {rows.map((r) => {
                    const inst = r.instances.find((a) => a.agentKey === key);
                    return (
                      <button
                        key={r.host.runnerId}
                        className={`agents-cell${inst ? ' filled' : ''}`}
                        disabled={!inst}
                        onClick={() => inst && setOpen({ host: r.host, inst })}
                      >
                        {inst ? (
                          <>
                            <Status tone={instTone(inst)}>{instLabel(inst)}</Status>
                            <small>{inst.version || '未知版本'}</small>
                            {drift(inst) && <small className="agents-drift">落后</small>}
                          </>
                        ) : (
                          '—'
                        )}
                      </button>
                    );
                  })}
                </div>
              ))}
            </div>
          )
        ) : (
          <DataTable
            rows={flat}
            columns={columns}
            rowKey={({ inst }) => inst.id}
            onRowClick={(x) => setOpen(x)}
            empty={<Empty title="没有匹配的 Agent 实例" />}
          />
        )}

        <div className="agents-section">
          <div className="agents-section-hd">
            <h3>Agent 目录 · {catalog.length}</h3>
            {admin && (
              <button
                className="btn btn-sm"
                onClick={() => setCatalogEdit({ agentKey: '', name: '', latestVersion: '', installHint: '' })}
              >
                <Plus size={12} /> 新增
              </button>
            )}
          </div>
          {catalog.length === 0 ? (
            <Empty title="目录为空" hint={admin ? '登记最新版本后，矩阵里才会判定「版本落后」' : undefined} />
          ) : (
            <div className="agents-catalog">
              {catalog.map((c) => (
                <div key={c.agentKey} className="agents-cat">
                  <div>
                    <b>{c.name || c.agentKey}</b>
                    <code className="mono">{c.agentKey}</code>
                  </div>
                  <span>最新 {c.latestVersion || '未登记'}</span>
                  <span className="agents-hint">{c.installHint}</span>
                  {admin && (
                    <button className="btn btn-sm" onClick={() => setCatalogEdit(c)}>
                      编辑
                    </button>
                  )}
                </div>
              ))}
            </div>
          )}
        </div>

        <div className="agents-section">
          <div className="agents-section-hd">
            <h3>服务端本机 Agent · {serverAgents.length}</h3>
            <span className="agents-hint">模型密钥：{keyConfigured ? '已配置（不回显）' : '未配置'}</span>
            {admin && (
              <button className="btn btn-violet btn-sm" onClick={() => setRegisterOpen(true)}>
                <Plus size={12} /> 登记
              </button>
            )}
          </div>
          {serverAgents.length === 0 ? (
            <Empty title="还没有登记服务端 Agent" hint="本阶段只做登记与探活，不参与任务执行" />
          ) : (
            <div className="agents-catalog">
              {serverAgents.map((a) => (
                <div key={a.id} className={`agents-cat${a.archivedAt ? ' archived' : ''}`}>
                  <div>
                    <b>{a.name}</b>
                    <code className="mono">{a.binary}</code>
                  </div>
                  <span>{a.version || '未探活'}</span>
                  <span className="agents-hint">{a.sandboxDir || '未设置沙箱'}</span>
                  {admin && (
                    <>
                      <button className="btn btn-sm" disabled={busy === a.id} onClick={() => probe(a.id)}>
                        探活
                      </button>
                      <button className="btn btn-sm" disabled={busy === a.id} onClick={() => toggleArchive(a)}>
                        {a.archivedAt ? '恢复' : '归档'}
                      </button>
                    </>
                  )}
                </div>
              ))}
            </div>
          )}
        </div>

        <Drawer
          open={!!open}
          title={open ? `${open.inst.name || open.inst.agentKey} · ${open.host.runnerName || open.host.runnerId}` : ''}
          onClose={() => setOpen(null)}
          width={520}
        >
          {open && (
            <>
              <div className="agents-kv">
                <span>Agent</span>
                <code className="mono">{open.inst.agentKey}</code>
                <span>handle</span>
                <code className="mono">{open.inst.handle}</code>
                <span>版本</span>
                <span>
                  {open.inst.version || '未知'}
                  {drift(open.inst) ? `（目录最新 ${open.inst.latestVersion}）` : ''}
                </span>
                <span>状态</span>
                <span>
                  <Status tone={instTone(open.inst)}>{instLabel(open.inst)}</Status>
                </span>
                <span>命令</span>
                <code className="mono">{open.inst.cmd || '—'}</code>
                <span>模型</span>
                <span>{open.inst.model || '默认'}</span>
                <span>槽位</span>
                <span>
                  {open.inst.activeSlots} / {open.inst.slots}
                </span>
                <span>最近上报</span>
                <span>{open.inst.reportedAt || '—'}</span>
                {open.inst.lastError && (
                  <>
                    <span>最近错误</span>
                    <span>{open.inst.lastError}</span>
                  </>
                )}
              </div>
              {peers.length > 0 && (
                <div className="agents-peers">
                  <b>同类实例</b>
                  {peers.map((p) => (
                    <button key={p.inst.id} className="agents-peer" onClick={() => setOpen(p)}>
                      <span>{p.host.runnerName || p.host.runnerId}</span>
                      <Status tone={instTone(p.inst)}>{instLabel(p.inst)}</Status>
                      <small>{p.inst.version || '未知版本'}</small>
                    </button>
                  ))}
                </div>
              )}
              {onOpenHost && (
                <button className="btn btn-sm" onClick={() => onOpenHost(open.host.runnerId)}>
                  在电脑中查看
                </button>
              )}
            </>
          )}
        </Drawer>

        <Modal
          open={registerOpen}
          title="登记服务端 Agent"
          onClose={() => setRegisterOpen(false)}
          footer={
            <>
              <button className="btn" onClick={() => setRegisterOpen(false)}>
                取消
              </button>
              <button className="btn btn-violet" disabled={busy === 'register' || !draft.id || !draft.name || !draft.binary} onClick={submitRegister}>
                登记
              </button>
            </>
          }
        >
          <label>
            标识
            <input className="input" value={draft.id} onChange={(e) => setDraft({ ...draft, id: e.target.value })} placeholder="sa-codex" />
          </label>
          <label>
            名称
            <input className="input" value={draft.name} onChange={(e) => setDraft({ ...draft, name: e.target.value })} placeholder="本机 Codex" />
          </label>
          <label>
            可执行文件
            <input className="input" value={draft.binary} onChange={(e) => setDraft({ ...draft, binary: e.target.value })} placeholder="codex" />
          </label>
          <label>
            沙箱目录（必须落在 UNIWORKER_AGENT_SANDBOX_ROOTS 白名单内）
            <input className="input" value={draft.sandboxDir} onChange={(e) => setDraft({ ...draft, sandboxDir: e.target.value })} placeholder="/srv/agents/codex" />
          </label>
        </Modal>

        <Modal
          open={!!catalogEdit}
          title={catalogEdit ? `编辑目录 · ${catalogEdit.agentKey}` : ''}
          onClose={() => setCatalogEdit(null)}
          footer={
            <>
              <button className="btn" onClick={() => setCatalogEdit(null)}>
                取消
              </button>
              <button className="btn btn-violet" disabled={busy === 'catalog'} onClick={submitCatalog}>
                保存
              </button>
            </>
          }
        >
          {catalogEdit && (
            <>
              <label>
                Agent 标识
                <input
                  className="input"
                  value={catalogEdit.agentKey}
                  readOnly={catalog.some((c) => c.agentKey === catalogEdit.agentKey)}
                  onChange={(e) => setCatalogEdit({ ...catalogEdit, agentKey: e.target.value })}
                  placeholder="codex"
                />
              </label>
              <label>
                名称
                <input className="input" value={catalogEdit.name} onChange={(e) => setCatalogEdit({ ...catalogEdit, name: e.target.value })} />
              </label>
              <label>
                最新版本
                <input className="input" value={catalogEdit.latestVersion} onChange={(e) => setCatalogEdit({ ...catalogEdit, latestVersion: e.target.value })} placeholder="1.3.0" />
              </label>
              <label>
                安装提示
                <input className="input" value={catalogEdit.installHint} onChange={(e) => setCatalogEdit({ ...catalogEdit, installHint: e.target.value })} />
              </label>
            </>
          )}
        </Modal>
      </div>
    </div>
  );
}
