import { useCallback, useEffect, useState } from 'react';
import { Activity, RefreshCw } from 'lucide-react';
import { api } from '../lib/api';
import type { NodeHit, RunRecord, TraceEvent } from '../lib/types';
import { DataTable, Drawer, Empty, SearchBox, Seg, Status, type Column, type Tone } from '../components/ui';

type Detail = {
  run: RunRecord;
  steps: TraceEvent[];
  snapshot: { selection: string; goal: string; output: string };
};

function runTone(status: string): Tone {
  if (status === 'done' || status === 'succeeded') return 'ok';
  if (status === 'running') return 'active';
  if (status === 'failed' || status === 'error') return 'danger';
  return 'muted';
}

const PAGE = 50;

export function RunsView({
  toast,
  onOpenTask,
}: {
  toast: (v: string) => void;
  onOpenTask: (taskId: string) => void;
}) {
  const [tab, setTab] = useState<'runs' | 'nodes'>('runs');
  const [runs, setRuns] = useState<RunRecord[]>([]);
  const [cursor, setCursor] = useState<{ started: string; id: string } | null>(null);
  const [more, setMore] = useState(false);
  const [loading, setLoading] = useState(false);
  const [q, setQ] = useState('');
  const [kind, setKind] = useState('');
  const [nodes, setNodes] = useState<NodeHit[]>([]);
  const [searched, setSearched] = useState(false);
  const [nodeLoading, setNodeLoading] = useState(false);
  const [openId, setOpenId] = useState('');
  const [detail, setDetail] = useState<Detail | null>(null);

  const loadRuns = useCallback(
    async (reset: boolean) => {
      setLoading(true);
      try {
        const params: Record<string, string> = { limit: String(PAGE) };
        if (!reset && cursor) {
          params.before = cursor.started;
          params.beforeId = cursor.id;
        }
        const list = (await api.listRuns(params)).runs || [];
        setRuns((prev) => (reset ? list : [...prev, ...list]));
        setMore(list.length >= PAGE);
        const last = list[list.length - 1];
        setCursor(last ? { started: last.startedAt, id: last.id } : null);
      } catch (e: any) {
        toast(e.message);
      } finally {
        setLoading(false);
      }
    },
    [cursor, toast],
  );

  useEffect(() => {
    void loadRuns(true);
    // 首次加载即可，游标变化由「加载更多」按钮驱动
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const search = useCallback(async () => {
    const term = q.trim();
    if (!term) return;
    setNodeLoading(true);
    setSearched(true);
    try {
      setNodes((await api.searchNodes({ q: term, kind: kind || undefined, limit: PAGE })).nodes || []);
    } catch (e: any) {
      toast(e.message);
    } finally {
      setNodeLoading(false);
    }
  }, [q, kind, toast]);

  const open = useCallback(
    async (id: string) => {
      setOpenId(id);
      setDetail(null);
      try {
        setDetail(await api.getRun(id));
      } catch (e: any) {
        toast(e.message);
        setOpenId('');
      }
    },
    [toast],
  );

  const columns: Column<RunRecord>[] = [
    { key: 'id', header: '执行记录', render: (r) => <code className="mono">{r.id}</code> },
    { key: 'task', header: '任务', render: (r) => r.taskTitle || r.taskId },
    { key: 'emp', header: '数字员工', render: (r) => r.employeeId },
    { key: 'status', header: '状态', render: (r) => <Status tone={runTone(r.status)}>{r.status}</Status> },
    { key: 'model', header: '模型', render: (r) => r.model || '—' },
    {
      key: 'tokens',
      header: 'Tokens',
      align: 'right',
      render: (r) => (r.promptTokens || 0) + (r.completionTokens || 0),
    },
    { key: 'started', header: '开始时间', render: (r) => r.startedAt },
  ];

  return (
    <div className="scroll">
      <div className="wrap runs-page">
        <div className="runs-toolbar">
          <Seg
            value={tab}
            onChange={setTab}
            options={[
              { value: 'runs', label: '执行记录' },
              { value: 'nodes', label: '节点检索' },
            ]}
          />
          {tab === 'runs' ? (
            <button className="btn btn-sm" disabled={loading} onClick={() => loadRuns(true)}>
              <RefreshCw size={12} /> 刷新
            </button>
          ) : (
            <>
              <SearchBox value={q} onChange={setQ} placeholder="检索节点名称、详情或 IO 载荷" />
              <select
                className="select select-sm"
                value={kind}
                onChange={(e) => setKind(e.target.value)}
                aria-label="节点类型"
              >
                <option value="">全部类型</option>
                <option value="system">system</option>
                <option value="llm">llm</option>
                <option value="tool">tool</option>
                <option value="hitl">hitl</option>
                <option value="error">error</option>
              </select>
              <button className="btn btn-violet btn-sm" disabled={nodeLoading || !q.trim()} onClick={search}>
                检索
              </button>
            </>
          )}
        </div>

        {tab === 'runs' ? (
          <>
            <DataTable
              rows={runs}
              columns={columns}
              rowKey={(r) => r.id}
              onRowClick={(r) => open(r.id)}
              empty={<Empty title="暂无执行记录" hint="任务执行后这里会列出每一次运行" />}
            />
            {more && (
              <div className="runs-more">
                <button className="btn btn-sm" disabled={loading} onClick={() => loadRuns(false)}>
                  {loading ? '加载中…' : '加载更多'}
                </button>
              </div>
            )}
          </>
        ) : !searched ? (
          <Empty title="输入检索词开始节点检索" hint="按节点名称、详情与 IO 载荷全文匹配；% 与 _ 按字面量处理" />
        ) : nodeLoading ? (
          <div className="blank">检索中…</div>
        ) : nodes.length === 0 ? (
          <Empty title="没有匹配的节点" />
        ) : (
          <div className="runs-nodes">
            {nodes.map((n) => (
              <button key={n.id} className="runs-node" onClick={() => open(n.runId)}>
                <div className="runs-node-hd">
                  <b>{n.name}</b>
                  <Status tone={n.kind === 'error' ? 'danger' : n.kind === 'hitl' ? 'wait' : 'muted'}>{n.kind}</Status>
                  <span className="mono runs-node-run">{n.runId}</span>
                </div>
                <div className="runs-node-task">{n.taskTitle || n.taskId}</div>
                {n.detail && <div className="runs-node-detail">{n.detail}</div>}
                <div className="runs-node-meta">
                  {n.createdAt} · {n.latencyMs} ms
                </div>
              </button>
            ))}
          </div>
        )}

        <Drawer
          open={!!openId}
          title={detail ? `执行记录 · ${detail.run.id}` : '执行记录'}
          onClose={() => {
            setOpenId('');
            setDetail(null);
          }}
          width={640}
        >
          {!detail ? (
            <div className="blank">正在读取…</div>
          ) : (
            <>
              <div className="runs-detail-hd">
                <div>
                  <b>{detail.run.taskTitle || detail.run.taskId}</b>
                  <div className="runs-detail-sub">
                    {detail.run.employeeId} · {detail.run.model || '默认模型'} · 第 {detail.run.attempt} 次
                  </div>
                </div>
                <Status tone={runTone(detail.run.status)}>{detail.run.status}</Status>
              </div>
              <div className="runs-kv">
                <span>开始</span>
                <span>{detail.run.startedAt}</span>
                <span>结束</span>
                <span>{detail.run.finishedAt || '未结束'}</span>
                <span>Tokens</span>
                <span>{(detail.run.promptTokens || 0) + (detail.run.completionTokens || 0)}</span>
                {detail.run.errorMsg && (
                  <>
                    <span>错误</span>
                    <span>{detail.run.errorMsg}</span>
                  </>
                )}
              </div>
              {detail.snapshot.goal && (
                <div className="runs-snap">
                  <b>本轮目标</b>
                  <p>{detail.snapshot.goal}</p>
                  {detail.snapshot.output && (
                    <>
                      <b>最后答复</b>
                      <p>{detail.snapshot.output}</p>
                    </>
                  )}
                </div>
              )}
              <div className="runs-steps">
                <b>节点 · {detail.steps.length}</b>
                {detail.steps.map((s) => (
                  <div key={s.id || `${s.seq}`} className="runs-step">
                    <div className="runs-step-hd">
                      <span className="mono">{s.kind}</span>
                      <b>{s.name}</b>
                      <span className="runs-step-ms">{s.latencyMs} ms</span>
                    </div>
                    {s.detail && <div className="runs-step-detail">{s.detail}</div>}
                  </div>
                ))}
                {!detail.steps.length && <p className="runs-empty">这次运行没有节点记录。</p>}
              </div>
              <button className="btn btn-sm" onClick={() => onOpenTask(detail.run.taskId)}>
                <Activity size={12} /> 前往任务
              </button>
            </>
          )}
        </Drawer>
      </div>
    </div>
  );
}
