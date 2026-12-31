import { useEffect, useState } from 'react';
import { api } from '../lib/api';
import type { Employee, Task, RunnerNode, Plan, Catalog, Work } from '../lib/types';
import { Picker } from './Collaboration';
const empty: Plan = { agent: 'eino', tools: [], skills: [], host: '' };
type Props = {
  page: string;
  user: string;
  tasks: Task[];
  employees: Employee[];
  hosts: RunnerNode[];
  toast: (s: string) => void;
  open: (id: string) => void;
  work: (id: string) => void;
};
export function Operations({ page, user, tasks, employees, hosts, toast, open, work }: Props) {
  const [data, set] = useState<Awaited<ReturnType<typeof api.plans>>>({ plans: [], history: [] }),
    [archived, setArchived] = useState(false),
    [cat, catalog] = useState<Catalog>(),
    [employee, select] = useState(employees[0]?.id || ''),
    [selection, choose] = useState(empty),
    [output, setOutput] = useState('task'),
    [kind, mode] = useState('单次'),
    [key, secret] = useState(''),
    [busy, lock] = useState(false);
  const [query, type] = useState(''),
    [matches, found] = useState<Awaited<ReturnType<typeof api.search>>>([]),
    [items, list] = useState<Work[]>([]);
  const [rows, show] = useState<Awaited<ReturnType<typeof api.metrics>>>([]),
    [after, date] = useState(''),
    [group, by] = useState<'model' | 'started' | 'employee' | 'status'>('model');
  const store = 'uw-prices-' + user;
  const [prices, price] = useState<Record<string, number>>(() =>
    JSON.parse(localStorage.getItem(store) || '{}'),
  );
  useEffect(() => {
    if (!data.history.some((h) => h.outcome === '派发中')) return;
    const id = setTimeout(refresh, 2500);
    return () => clearTimeout(id);
  }, [data]);
  const q = query.trim().toLowerCase();
  const emp = employees.find((x) => x.id === employee);
  const fail = (e: Error) => toast(e.message);
  function refresh() {
    return api.plans(archived).then(set).catch(fail);
  }
  useEffect(() => {
    if (page === 'plans') {
      refresh();
      api.resources().then(catalog).catch(fail);
    }
    if (page === 'search')
      api
        .work()
        .then((r) => list(r.items))
        .catch(fail);
  }, []);
  useEffect(() => {
    let active = true;
    if (page === 'analytics')
      api
        .metrics(after)
        .then((v) => {
          if (active) show(v);
        })
        .catch(fail);
    return () => {
      active = false;
    };
  }, [after]);
  useEffect(() => {
    let active = true;
    found([]);
    if (!q) return;
    const t = setTimeout(
      () =>
        api
          .search(q)
          .then((v) => {
            if (active) found(v);
          })
          .catch(fail),
      220,
    );
    return () => {
      active = false;
      clearTimeout(t);
    };
  }, [q]);
  async function act(action: string, plan: object, form?: HTMLFormElement, eventKey?: string) {
    if (busy) return;
    lock(true);
    try {
      const r = await api.plan(action, plan, eventKey);
      if (r.secret) secret(r.secret);
      form?.reset();
      await refresh();
      if (r.task) open(r.task);
      else toast('计划已更新');
    } catch (e: any) {
      fail(e);
      await refresh();
    } finally {
      lock(false);
    }
  }
  if (page === 'search')
    return (
      <section className="work-page">
        <input
          autoFocus
          className="input"
          value={query}
          onChange={(e) => type(e.target.value)}
          placeholder="搜索项目、议题、评论、文档、任务和对话"
        />
        {q && (
          <>
            <h3>项目与议题</h3>
            {items
              .filter((v) =>
                [
                  v.title,
                  v.body,
                  v.labels,
                  ...(v.comments || []).filter((x) => !x.deleted).map((x) => x.body),
                ]
                  .join(' ')
                  .toLowerCase()
                  .includes(q),
              )
              .map((v) => (
                <p key={v.id}>
                  <button className="btn" onClick={() => work(v.id)}>
                    {v.title}
                  </button>
                  　{v.state}
                </p>
              ))}
            <h3>任务</h3>
            {tasks
              .filter((v) => (v.title + ' ' + v.id + ' ' + v.prompt).toLowerCase().includes(q))
              .map((v) => (
                <p key={v.id}>
                  <button className="btn" onClick={() => open(v.id)}>
                    {v.title}
                  </button>
                </p>
              ))}
            <h3>相关对话 · 最近 40 条</h3>
            {matches.map((v, i) => (
              <p key={i}>
                <button className="btn" onClick={() => open(v.id)}>
                  {v.title}
                </button>
                　{v.body}
              </p>
            ))}
          </>
        )}
      </section>
    );
  if (page === 'analytics') {
    const stats = new Map<string, { n: number; i: number; o: number; cost: number; unknown: boolean }>();
    for (const v of rows) {
      const k = (group === 'started' ? v.started.slice(0, 10) : v[group]) || '未记录';
      const s = stats.get(k) || { n: 0, i: 0, o: 0, cost: 0, unknown: false };
      s.n++;
      s.i += v.input;
      s.o += v.output;
      for (const field of ['input', 'output'] as const) {
        const p = prices[v.model + field];
        if (p === undefined) s.unknown = true;
        else s.cost += (v[field] * p) / 1e6;
      }
      stats.set(k, s);
    }
    return (
      <section className="work-page">
        <div className="work-tabs">
          从
          <input
            aria-label="起始日期"
            type="date"
            className="input"
            value={after}
            onChange={(e) => date(e.target.value)}
          />
          按
          <select className="input" value={group} onChange={(e) => by(e.target.value as typeof group)}>
            <option value="model">模型</option>
            <option value="employee">员工</option>
            <option value="started">日期</option>
            <option value="status">状态</option>
          </select>
          统计
        </div>
        <p>最近 {rows.length} 次运行（最多 5000 次）。仅统计已记录的 Token，估算费用不含缓存折扣。</p>
        <details>
          <summary>配置模型单价 · 元 / 百万 Token，仅此浏览器</summary>
          {Array.from(new Set(rows.map((v) => v.model)))
            .filter(Boolean)
            .map((m) => (
              <div className="work-tabs" key={m}>
                {m}
                {(['input', 'output'] as const).map((k) => (
                  <label key={k}>
                    {k === 'input' ? '输入' : '输出'}
                    <input
                      type="number"
                      min="0"
                      step="any"
                      value={prices[m + k] ?? ''}
                      onChange={(e) => {
                        const p = { ...prices };
                        if (!e.target.value) delete p[m + k];
                        else p[m + k] = Math.max(0, Number(e.target.value));
                        price(p);
                        localStorage.setItem(store, JSON.stringify(p));
                      }}
                    />
                  </label>
                ))}
              </div>
            ))}
        </details>
        <table style={{ width: '100%', textAlign: 'left' }}>
          <thead>
            <tr>
              {['分组', '运行', '输入', '输出', '估算费用'].map((x) => (
                <th key={x}>{x}</th>
              ))}
            </tr>
          </thead>
          <tbody>
            {Array.from(stats).map(([k, v]) => (
              <tr key={k}>
                <td>{group === 'employee' ? employees.find((e) => e.id === k)?.name || k : k}</td>
                <td>{v.n}</td>
                <td>{v.i}</td>
                <td>{v.o}</td>
                <td>{v.unknown ? '缺少单价' : '¥' + v.cost.toFixed(5)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>
    );
  }
  return (
    <section className="work-page">
      <details>
        <summary>新建自动化</summary>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            const f = new FormData(e.currentTarget);
            void act(
              'create',
              {
                output: kind === '跟进对话' ? 'task' : output,
                title: f.get('title'),
                prompt: f.get('prompt'),
                employee,
                selection,
                task: f.get('task') || '',
                due: f.get('due') ? Math.floor(new Date(String(f.get('due'))).getTime() / 1000) : 0,
                schedule: f.get('schedule') || '',
                hook: kind === 'Webhook',
                filter: f.get('filter') || '',
              },
              e.currentTarget,
            );
          }}
        >
          <div className="work-tabs">
            {['单次', '周期', '跟进对话', 'Webhook'].map((k) => (
              <button
                key={k}
                type="button"
                className={'btn ' + (k === kind ? 'btn-primary' : '')}
                onClick={() => mode(k)}
              >
                {k}
              </button>
            ))}
          </div>
          <input className="input" name="title" required placeholder="计划名称" />
          <textarea
            name="prompt"
            className="input"
            required
            maxLength={8000}
            placeholder="触发时发送的指令"
          />
          {kind === '周期' ? (
            <label>
              五段 Cron · 默认使用服务器时区
              <input className="input" key="cron" name="schedule" required defaultValue="0 9 * * 1-5" />
            </label>
          ) : kind === 'Webhook' ? (
            <label>
              事件名精确匹配，可留空
              <input key="filter" name="filter" className="input" />
            </label>
          ) : (
            <label>
              本地时间 · 按分钟检查
              <input key="due" className="input" name="due" type="datetime-local" required />
            </label>
          )}
          {kind === '跟进对话' ? (
            <select required name="task" className="input">
              <option value="">选择对话，期间如有新一轮执行则取消派发</option>
              {tasks
                .filter((t) => t.requesterId === user && ['done', 'waiting_input'].includes(t.status))
                .map((t) => (
                  <option value={t.id} key={t.id}>
                    {t.title}
                  </option>
                ))}
            </select>
          ) : (
            <>
              <select
                required
                className="input"
                value={employee}
                onChange={(e) => {
                  choose(empty);
                  select(e.target.value);
                }}
              >
                {employees.map((e) => (
                  <option key={e.id} value={e.id}>
                    {e.name}
                  </option>
                ))}
              </select>
              <label>
                输出方式
                <select
                  className="input"
                  name="output"
                  value={output}
                  onChange={(e) => {
                    setOutput(e.target.value);
                    choose({ ...selection, host: '', tools: [] });
                  }}
                >
                  <option value="task">创建任务 · 可审批和追问</option>
                  <option value="report">仅运行 · 文本报告保留在派发记录</option>
                </select>
              </label>
              {cat && emp && (
                <Picker
                  c={cat}
                  emp={emp}
                  hosts={output === 'report' ? [] : hosts}
                  plan={selection}
                  change={choose}
                />
              )}
            </>
          )}
          <button disabled={busy} className="btn btn-primary">
            保存并启用
          </button>
        </form>
      </details>
      {key && (
        <div style={{ overflowWrap: 'anywhere' }}>
          仅本次显示，请安全保存 Bearer 凭证　{key}{' '}
          <button className="btn" onClick={() => secret('')}>
            隐藏
          </button>
        </div>
      )}
      <header className="uw-heading">
        <h3>{archived ? '已归档计划' : '我的计划'} · {data.plans.length}</h3>
        <button className="btn" onClick={refresh}>
          刷新
        </button>
        <button
          className="btn"
          onClick={() => {
            setArchived(!archived);
          }}
        >
          {archived ? '查看在用计划' : '查看已归档'}
        </button>
      </header>
      {data.plans.map((v) => {
        const done = !v.hook && !v.schedule && !v.due;
        return (
          <details key={v.id}>
            <summary>
              {v.title}　
              {done
                ? '已结束'
                : !v.enabled
                  ? '已暂停'
                  : v.hook
                    ? '等待事件'
                    : new Date(v.due * 1000).toLocaleString()}
              　{v.schedule}
            </summary>
            <p>
              {v.output === 'report' ? '仅运行' : '任务对话'} ·{' '}
              {employees.find((x) => x.id === v.employee)?.name} · {v.prompt}
            </p>
            {v.hook && (
              <p>
                POST {location.origin}/hooks/plans/{v.id}　Authorization: Bearer …　JSON{' '}
                {JSON.stringify({ id: '唯一事件编号', event: v.filter })}
              </p>
            )}
            {!done && (
              <button
                disabled={busy}
                className="btn"
                onClick={() => act(v.enabled ? 'pause' : 'resume', { id: v.id })}
              >
                {v.enabled ? '暂停' : '恢复'}
              </button>
            )}
            {v.enabled && (
              <button disabled={busy} className="btn" onClick={() => act('run', { id: v.id })}>
                立即执行{!v.schedule && !v.hook ? '并结束计划' : ''}
              </button>
            )}
            <button
              disabled={busy}
              className="btn"
              onClick={() => act(archived ? 'restore' : 'archive', { id: v.id })}
            >
              {archived ? '恢复' : '归档'}
            </button>
          </details>
        );
      })}
      <h3>派发记录 · 最近 100 次</h3>
      {data.history.map((h) => (
        <section className="uw-card" key={h.plan + h.key}>
          {h.at}　{data.plans.find((v) => v.id === h.plan)?.title}　{h.outcome}{' '}
          {h.retryable && (
            <button
              disabled={busy}
              className="btn"
              onClick={() =>
                confirm('将重新校验权限并重试本次投递，生成报告可能消耗模型额度。') &&
                act('retry', { id: h.plan }, undefined, h.key)
              }
            >
              重试投递
            </button>
          )}
          {h.result && (
            <details>
              <summary>
                查看报告 · {h.model} · {h.input + h.output || '未报告'} Token
              </summary>
              <pre style={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>{h.result}</pre>
            </details>
          )}
          {h.task && (
            <button className="btn" onClick={() => open(h.task)}>
              查看对话
            </button>
          )}
        </section>
      ))}
    </section>
  );
}
