import { MarkdownBody } from '../components/MarkdownBody';
import { useState, useEffect, useRef } from 'react';
import { api, openTaskSSE } from '../lib/api';
import type {
  Employee,
  Task,
  Message,
  Plan,
  FactoryMember,
  IMBinding,
  RunnerNode,
  Catalog,
} from '../lib/types';
import { taskStatusMeta } from '../lib/ui';
import { Chips, Drawer, Pager, Status } from '../components/ui';
type Toast = (s: string) => void;
const agents = (c: Catalog) => [
  ...c.agents.map((a) => [a, a]),
  ['eino', 'Eino · 标准'],
  ['readonly', 'Eino · 只读'],
];
export function allows(c: Catalog, key: string, id: string, legacy = false) {
  const ids = c.grants[key];
  return ids
    ? ids.includes('*') || ids.includes(id)
    : legacy || key === 'agent:eino' || key.startsWith('employee:');
}
function toggle(ids: string[], id: string) {
  return ids.includes(id) ? ids.filter((v) => v !== id) : [...ids, id];
}
export function Picker({
  c,
  emp,
  hosts,
  plan,
  change,
}: {
  c: Catalog;
  emp: Employee;
  hosts: RunnerNode[];
  plan: Plan;
  change: (p: Plan) => void;
}) {
  const permitted = (key: string) => allows(c, key, emp.id);
  const skills = c.skills.filter((v) =>
    allows(
      c,
      'skill:' + v,
      emp.id,
      emp.skills?.some((x) => x.name === v),
    ),
  );
  const tools = c.tools.filter(
    (t) =>
      permitted('tool:' + t.name) &&
      (plan.agent !== 'readonly' || t.read) &&
      (!emp.networkZone || emp.networkZone === 'default' || emp.networkZone === t.zone),
  );
  return (
    <div className="pick">
      <div className="edit-grid">
        <label>
          执行 Agent
          <select
            className="select"
            value={plan.agent}
            onChange={(e) => change({ ...plan, agent: e.target.value, host: '', tools: [] })}
          >
            <option value="" disabled>
              选择已授权 Agent
            </option>
            {agents(c)
              .filter(([v]) => permitted('agent:' + v))
              .map(([v, l]) => (
                <option key={v} value={v}>
                  {l}
                </option>
              ))}
          </select>
        </label>
        <label>
          本轮模型
          <select
            className="select"
            value={plan.model || ''}
            onChange={(e) => change({ ...plan, model: e.target.value })}
          >
            <option value="">系统默认模型</option>
            {c.models
              .filter((m) => permitted('model:' + m))
              .map((m) => (
                <option key={m}>{m}</option>
              ))}
          </select>
        </label>
        <label>
          工具宿主机
          <select
            className="select"
            value={plan.host}
            onChange={(e) => change({ ...plan, host: e.target.value, tools: [] })}
          >
            <option value="">不调用本机工具</option>
            {hosts
              .filter((h) => permitted('host:' + h.id))
              .map((h) => (
                <option key={h.id} disabled={!tools.some((t) => t.host === h.id)} value={h.id}>
                  {h.name}
                  {!tools.some((t) => t.host === h.id) && ' · 无可用工具'}
                </option>
              ))}
          </select>
        </label>
      </div>
      {plan.host && (
        <fieldset>
          <legend>MCP 工具</legend>
          {tools
            .filter((t) => t.host === plan.host)
            .map((t) => (
              <label key={t.name}>
                <input
                  type="checkbox"
                  checked={plan.tools.includes(t.name)}
                  onChange={() => change({ ...plan, tools: toggle(plan.tools, t.name) })}
                />
                {t.label} · {t.read ? '只读' : '需审批'}
              </label>
            ))}
        </fieldset>
      )}
      <fieldset>
        <legend>Skill · 已选 {plan.skills.length}</legend>
        {skills.map((v) => (
          <label key={v}>
            <input
              type="checkbox"
              checked={plan.skills.includes(v)}
              onChange={() => change({ ...plan, skills: toggle(plan.skills, v) })}
            />
            {v}
          </label>
        ))}
        {!skills.length && '暂无可用技能'}
      </fieldset>
      <small>仅显示当前员工可用的资源。缺少权限时请在资源全景中分配。</small>
    </div>
  );
}

export function Resources({
  employees,
  hosts,
  admin,
  toast,
}: {
  employees: Employee[];
  hosts: RunnerNode[];
  admin: boolean;
  toast: Toast;
}) {
  const [catalog, set] = useState<Catalog>(),
    [members, setMembers] = useState<FactoryMember[]>([]),
    [resource, find] = useState(''),
    [focus, select] = useState(employees[0]?.id || ''),
    [query, search] = useState(''),
    [busy, lock] = useState(false);
  useEffect(() => {
    api
      .resources()
      .then(set)
      .catch((e) => toast(e.message));
    if (admin)
      api
        .listUsers()
        .then(setMembers)
        .catch((e) => toast(e.message));
  }, []);
  if (!catalog) return <p>正在读取授权…</p>;
  const c = catalog,
    emp = employees.find((e) => e.id === focus);
  function relationships(e: Employee) {
    const people = (prefix: string) =>
      members
        .filter(
          (m) =>
            m.status === 'active' &&
            (m.role === 'admin' ||
              ((prefix === 'employee' ? allows(c, 'api:run', m.userId, true) : m.role === 'approver') &&
                allows(c, prefix + ':' + e.id, m.userId, true))),
        )
        .map((m) => m.displayName);
    const targets = hosts.filter((h) => allows(c, 'host:' + h.id, e.id));
    const paths = targets.flatMap((h) =>
      (h.mcpServers || []).flatMap((m) =>
        (m.tools || [])
          .filter((t) => allows(c, 'tool:' + h.id + '__' + m.mcpName + '__' + t.name, e.id))
          .map((t) => h.name + ' → ' + m.mcpName + ' → ' + t.name),
      ),
    );
    return {
      id: e.id,
      name: e.name,
      values: [
        people('employee'),
        people('approval'),
        agents(c)
          .filter(([id]) => allows(c, 'agent:' + id, e.id))
          .map(([, label]) => label),
        ['默认模型', ...c.models.filter((m) => allows(c, 'model:' + m, e.id))],
        c.skills.filter((n) =>
          allows(
            c,
            'skill:' + n,
            e.id,
            e.skills?.some((s) => s.name === n),
          ),
        ),
        targets.map((h) => h.name + ' · ' + h.status),
        paths,
      ],
    };
  }
  function row(key: string, label: string, legacy = false, users = false) {
    const shared = (c.grants[key] ?? (users || key === 'agent:eino' ? ['*'] : [])).includes('*');
    const checked = allows(c, key, focus, legacy);
    const ids =
      c.grants[key] ??
      (key.startsWith('skill:')
        ? employees.filter((e) => e.skills?.some((x) => 'skill:' + x.name === key)).map((e) => e.id)
        : []);
    async function save(ids: string[]) {
      lock(true);
      try {
        const grants = await api.grant(key, ids);
        set({ ...c, grants });
      } catch (e: any) {
        toast(e.message);
      } finally {
        lock(false);
      }
    }
    return (
      <div className="grant" key={key}>
        <span>{label}</span>
        {admin && (
          <label>
            <input
              type="checkbox"
              checked={shared}
              disabled={busy}
              onChange={() => void save(shared ? [] : ['*'])}
            />
            全部{key.startsWith('approval:') ? '审批员' : users ? '成员' : '员工'}
          </label>
        )}
        {users ? (
          <div>
            {!shared &&
              members
                .filter((m) => !key.startsWith('approval:') || m.role !== 'user')
                .map((m) => (
                  <label key={m.userId}>
                    <input
                      type="checkbox"
                      disabled={busy || m.role === 'admin'}
                      checked={m.role === 'admin' || ids.includes(m.userId)}
                      onChange={() => void save(toggle(ids, m.userId))}
                    />
                    {m.displayName}
                  </label>
                ))}
          </div>
        ) : (
          <label>
            <input
              type="checkbox"
              checked={checked}
              disabled={!admin || shared || busy}
              onChange={() => void save(toggle(ids, focus))}
            />
            当前员工
          </label>
        )}
      </div>
    );
  }
  return (
    <>
      <div className="uw-card">
        <h2>资源全景</h2>
        <p>
          选择数字员工，查看谁能委派它，以及它能使用的 Agent、技能和电脑。
          {admin && '勾选立即生效，关闭共享会清空该项名单。'}
        </p>
        {admin && (
          <details className="access-map">
            <summary>全员资源关系 · 反查授权</summary>
            <p>
              按成员、员工、模型、技能、电脑或工具检索。表内显示授权关系，实际执行仍需设备在线、网络区域匹配和本机策略允许。
            </p>
            <input
              className="input"
              placeholder="输入资源或人员名称"
              value={resource}
              onChange={(e) => find(e.target.value)}
            />
            <div style={{ overflow: 'auto', maxHeight: 360 }}>
              <table>
                <thead>
                  <tr>
                    {['员工', '委派人', '审批人', 'Agent', '模型', 'Skill', '电脑', '电脑 → MCP → 工具'].map(
                      (x) => (
                        <th key={x}>{x}</th>
                      ),
                    )}
                  </tr>
                </thead>
                <tbody>
                  {employees
                    .map(relationships)
                    .filter((v) =>
                      [v.name, ...v.values.flat()]
                        .join(' ')
                        .toLowerCase()
                        .includes(resource.trim().toLowerCase()),
                    )
                    .map((v) => (
                      <tr key={v.id}>
                        <th>
                          <button
                            className={'btn ' + (v.id === focus ? 'btn-primary' : '')}
                            onClick={() => select(v.id)}
                          >
                            {v.name}
                          </button>
                        </th>
                        {v.values.map((values, i) => (
                          <td key={i}>{values.join('、') || '—'}</td>
                        ))}
                      </tr>
                    ))}
                </tbody>
              </table>
            </div>
          </details>
        )}
        <select className="select" value={focus} onChange={(e) => select(e.target.value)}>
          {employees.map((e) => (
            <option key={e.id} value={e.id}>
              {e.badge} · {e.name}
            </option>
          ))}
        </select>
        {emp && admin && row('employee:' + focus, '可委派成员', false, true)}
        {emp && admin && row('approval:' + focus, '可审批成员', false, true)}
      </div>
      {emp ? (
        <>
          <div className="uw-card">
            <h3>{emp.name} → 执行 Agent</h3>
            {admin && (
              <button
                className="btn"
                onClick={async () => {
                  const name = prompt('登记当前模型服务支持的备用模型 ID，将沿用同一服务地址和凭据');
                  if (!name?.trim()) return;
                  try {
                    await api.addModel(name.trim());
                    set(await api.resources());
                    toast('已登记，需授权后才能切换。请核对服务端支持的模型。');
                  } catch (e: any) {
                    toast(e.message);
                  }
                }}
              >
                登记备用模型
              </button>
            )}
            {c.models.map((m) => row('model:' + m, '模型 · ' + m))}
            {agents(c).map(([id, name]) => row('agent:' + id, name))}
          </div>
          <div className="uw-card">
            <h3>{emp.name} → 宿主机 → 本机 MCP → 工具</h3>
            <p>需同时授权宿主机与具体工具。电脑所有者在本机管理页导入、启停 MCP。发现的 CLI 仅作清单展示。</p>
            {!hosts.length && '尚未接入电脑'}
            {hosts.map((h) => (
              <section key={h.id} className="host-branch">
                {row('host:' + h.id, h.name + ' · ' + h.status + ' · ' + h.networkZone)}
                <small>本机发现　{h.capabilities?.join(' / ') || '未上报'}</small>
                {h.mcpServers?.map((m) => (
                  <div className="branch" key={m.mcpName}>
                    <strong>
                      {m.mcpName} · {m.healthStatus}
                    </strong>
                    {m.tools?.map((t) => row('tool:' + h.id + '__' + m.mcpName + '__' + t.name, t.name))}
                  </div>
                ))}
              </section>
            ))}
          </div>
          <div className="uw-card">
            <h3>{emp.name} → Skill</h3>
            <input
              className="input"
              placeholder="搜索已安装技能"
              value={query}
              onChange={(e) => search(e.target.value)}
            />
            {c.skills
              .filter((s) => s.includes(query))
              .map((s) =>
                row(
                  'skill:' + s,
                  s,
                  emp.skills?.some((x) => x.name === s),
                ),
              )}
            {!c.skills.length && <p>服务端技能目录为空，请检查挂载。</p>}
          </div>
        </>
      ) : (
        <p>请先创建数字员工。</p>
      )}
    </>
  );
}

export function Inbox({
  tasks,
  open,
  employees = [],
  runners = [],
}: {
  tasks: Task[];
  open: (id: string) => void;
  employees?: Employee[];
  runners?: RunnerNode[];
}) {
  const [chip, setChip] = useState('');
  const [who, setWho] = useState('');
  const [host, setHost] = useState('');
  const [zone, setZone] = useState('');
  const [page, setPage] = useState(0);
  const size = 10;

  const count = (s: string) => tasks.filter((t) => t.status === s).length;
  const chips = [
    { value: '', label: '全部', count: tasks.length },
    { value: 'waiting_approval', label: '待授权', count: count('waiting_approval') },
    { value: 'waiting_input', label: '待补充', count: count('waiting_input') },
    { value: 'failed', label: '失败', count: count('failed') },
    { value: 'blocked', label: '已阻塞', count: count('blocked') },
  ];
  const filtered = tasks.filter(
    (t) =>
      (!chip || t.status === chip) &&
      (!who || t.employeeId === who) &&
      (!host || t.runnerId === host) &&
      (!zone || t.networkZone === zone),
  );
  const pages = Math.max(1, Math.ceil(filtered.length / size));
  const cur = Math.min(page, pages - 1);
  const rows = filtered.slice(cur * size, cur * size + size);
  const hasFilter = !!(chip || who || host || zone);
  const zones = [...new Set(tasks.map((t) => t.networkZone).filter(Boolean))];
  const reset = () => {
    setChip('');
    setWho('');
    setHost('');
    setZone('');
    setPage(0);
  };

  return (
    <div className="uw-card">
      <h2>我的待办与新回复 · {tasks.length}</h2>
      <p>提问、失败和阻塞都回到原对话处理。高风险操作须在审批中心决定。</p>
      <Chips
        value={chip}
        onChange={(v) => {
          setChip(v);
          setPage(0);
        }}
        options={chips}
      />
      <div className="inbox-facets">
        <select
          className="select select-sm"
          value={who}
          onChange={(e) => {
            setWho(e.target.value);
            setPage(0);
          }}
          aria-label="员工"
        >
          <option value="">全部员工</option>
          {employees.map((e) => (
            <option key={e.id} value={e.id}>
              {e.name}
            </option>
          ))}
        </select>
        <select
          className="select select-sm"
          value={host}
          onChange={(e) => {
            setHost(e.target.value);
            setPage(0);
          }}
          aria-label="电脑"
        >
          <option value="">全部电脑</option>
          {runners.map((r) => (
            <option key={r.id} value={r.id}>
              {r.name}
            </option>
          ))}
        </select>
        <select
          className="select select-sm"
          value={zone}
          onChange={(e) => {
            setZone(e.target.value);
            setPage(0);
          }}
          aria-label="网络域"
        >
          <option value="">全部网络域</option>
          {zones.map((z) => (
            <option key={z} value={z}>
              {z}
            </option>
          ))}
        </select>
        {hasFilter && (
          <button className="btn btn-sm" onClick={reset}>
            重置
          </button>
        )}
      </div>
      {!filtered.length && <p>{hasFilter ? '没有匹配的待办。' : '暂无待办。'}</p>}
      {rows.map((t) => (
        <div className="uw-row" key={t.id}>
          <Status tone={taskStatusMeta(t.status).tone}>{taskStatusMeta(t.status).l}</Status>
          <div>
            <h3>
              {t.unread ? '● ' : ''}
              {t.title}
            </h3>
            <small>
              {t.requester} · {t.updatedAt} · {t.id}
            </small>
            <p>
              {t.preview?.replace(/^\[ASK\]\s*/, '') ||
                (t.status === 'failed'
                  ? t.steps?.filter((x) => x.kind === 'error').at(-1)?.detail
                  : t.approval?.status === 'pending'
                    ? t.approval.summary
                    : t.status === 'waiting_input'
                      ? '数字员工需要你补充信息'
                      : '请检查执行情况')}
            </p>
          </div>
          <button className="btn" onClick={() => open(t.id)}>
            查看对话 →
          </button>
        </div>
      ))}
      {filtered.length > size && (
        <Pager page={cur + 1} pageSize={size} total={filtered.length} onPage={(p) => setPage(p - 1)} />
      )}
    </div>
  );
}

function Question({ body, answer }: { body: string; answer?: (s: string) => void }) {
  const [picked, pick] = useState<string[]>([]);
  const value = body.replace(/^\s*\[ASK\]\s*/, '');
  if (value === body) return <MarkdownBody text={body} />;
  try {
    const q = JSON.parse(value);
    if (
      typeof q.question === 'string' &&
      Array.isArray(q.options) &&
      q.options.length >= 2 &&
      q.options.length <= 8 &&
      q.options.every((v: unknown) => typeof v === 'string' && v.trim() && v.length <= 180)
    )
      return (
        <div>
          {q.question}
          <div className="work-tabs">
            {q.options.map((v: string, i: number) => (
              <button
                key={i}
                disabled={!answer}
                className={'btn ' + (picked.includes(v) ? 'btn-primary' : '')}
                onClick={() => {
                  const next = q.multiple === true ? toggle(picked, v) : [v];
                  pick(next);
                  answer?.(next.join('、'));
                }}
              >
                {v}
              </button>
            ))}
          </div>
        </div>
      );
  } catch {}
  return <>{value}</>;
}
// ExecutionSwitch changes who executes a task: the employee and the agent profile.
function ExecutionSwitch({
  t,
  owner,
  reload,
  toast,
}: {
  t: Task;
  owner: boolean;
  reload: () => void;
  toast: Toast;
}) {
  const [state, set] = useState<{ employeeId: string; status: string; agents: string[] }>();
  const [employees, setEmployees] = useState<Employee[]>([]);
  const [employeeId, pickEmployee] = useState('');
  const [agent, pickAgent] = useState('');
  const [busy, lock] = useState(false);
  const running = ['in_progress', 'waiting_approval', 'waiting_input'].includes(t.status);

  useEffect(() => {
    let active = true;
    Promise.all([api.execution(t.id), api.listEmployees()])
      .then(([ex, emps]) => {
        if (!active) return;
        set(ex);
        setEmployees(emps.filter((e) => e.status !== '已归档'));
        pickEmployee(ex.employeeId);
        pickAgent(ex.selection?.agent || 'eino');
      })
      .catch((e) => toast(e.message));
    return () => {
      active = false;
    };
  }, [t.id, t.status]);

  if (!state || !owner) return null;
  return (
    <div className="uw-card">
      <strong>执行方</strong>
      <label>
        数字员工
        <select
          className="select"
          value={employeeId}
          disabled={running || busy}
          onChange={(e) => pickEmployee(e.target.value)}
        >
          {employees.map((e) => (
            <option key={e.id} value={e.id}>
              {e.name}
            </option>
          ))}
        </select>
      </label>
      <label>
        执行 Agent
        <select
          className="select"
          value={agent}
          disabled={running || busy}
          onChange={(e) => pickAgent(e.target.value)}
        >
          {state.agents.map((a) => (
            <option key={a} value={a}>
              {a === 'eino' ? 'Eino · 标准' : a === 'readonly' ? 'Eino · 只读' : a}
            </option>
          ))}
        </select>
      </label>
      <button
        className="btn btn-sm"
        disabled={running || busy}
        onClick={async () => {
          lock(true);
          try {
            await api.setExecution(t.id, { employeeId, agent });
            toast('执行方已切换');
            reload();
          } catch (e: any) {
            toast(e.message);
          } finally {
            lock(false);
          }
        }}
      >
        切换
      </button>
      {running && <small>任务执行中，结束后才能切换</small>}
    </div>
  );
}

// LiveLog streams the task's server-sent events so an execution can be watched while it runs.
function LiveLog({ t }: { t: Task }) {
  const [open, setOpen] = useState(false);
  const [follow, setFollow] = useState(true);
  const [lines, setLines] = useState<{ at: string; type: string; text: string }[]>([]);
  const body = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) return;
    const close = openTaskSSE(t.id, (type, data) => {
      setLines((v) => [...v.slice(-199), { at: new Date().toLocaleTimeString(), type, text: JSON.stringify(data) }]);
    });
    return close;
  }, [open, t.id]);
  useEffect(() => {
    if (follow && body.current) body.current.scrollTop = body.current.scrollHeight;
  }, [lines, follow]);
  return (
    <>
      <button className="btn btn-sm" onClick={() => setOpen(true)}>
        实时日志
        {t.status === 'in_progress' && <span className="dot dot-ok pulse" style={{ marginLeft: 6 }} />}
      </button>
      <Drawer open={open} title="实时日志" onClose={() => setOpen(false)} width={560}>
        <div className="live-toolbar">
          <button className={`btn btn-sm${follow ? ' btn-violet' : ''}`} onClick={() => setFollow(!follow)}>
            跟随
          </button>
          <button className="btn btn-sm" onClick={() => setLines([])}>
            清空
          </button>
          <span className="live-count">{lines.length} 条事件</span>
        </div>
        <div className="live-term" ref={body} style={{ maxHeight: 'none' }}>
          {lines.length ? (
            lines.map((l, i) => (
              <div className="log-line" key={i}>
                <span className="log-t">{l.at}</span>
                <span className="log-src src-eino">{l.type}</span>
                <span className="log-msg">{l.text}</span>
              </div>
            ))
          ) : (
            <small>等待事件…任务开始执行后这里会实时滚动。</small>
          )}
        </div>
      </Drawer>
    </>
  );
}

export function Thread({
  hosts,
  emp,
  t,
  owner,
  reload,
  toast,
}: {
  t: Task;
  hosts: RunnerNode[];
  emp?: Employee;
  owner: boolean;
  reload: () => void;
  toast: Toast;
}) {
  const [catalog, setCatalog] = useState<Catalog>();
  const [override, change] = useState<Plan>();
  const anchor = useRef<HTMLDivElement>(null);
  const [receipt, inspect] = useState<{ id: string; data: Awaited<ReturnType<typeof api.runContext>> }>();
  const [runs, setRuns] = useState<Awaited<ReturnType<typeof api.thread>>['runs']>([]);
  const [ms, set] = useState<Message[]>([]),
    [plan, select] = useState<Plan | null>(null),
    [text, edit] = useState(''),
    [busy, lock] = useState(false),
    [error, fail] = useState('');
  useEffect(() => {
    let active = true;
    api
      .thread(t.id)
      .then((v) => {
        if (active) {
          set(v.messages);
          setRuns(v.runs);
          if (t.unread && v.messages.length && t.status !== 'in_progress')
            api
              .seen(t.id, v.messages[0].seq)
              .then(reload)
              .catch((e) => toast(e.message));
          select(v.selection);
          fail('');
        }
      })
      .catch((e) => fail(e.message));
    return () => {
      active = false;
    };
  }, [t.id, t.status, t.checkpointId, t.unread]);
  useEffect(() => {
    if (ms.length) anchor.current?.scrollIntoView({ block: 'nearest' });
  }, [ms[0]?.seq]);
  const retry = t.status === 'failed',
    last = ms.at(-1),
    can = owner && ['failed', 'done', 'waiting_input'].includes(t.status);
  const legacy = !ms.length || (last?.seq === 1 && last.body !== t.prompt);
  async function send() {
    if (retry && !confirm('将从当前对话发起新一轮执行，可能重复调用工具。已核对上次执行的影响？')) return;
    lock(true);
    try {
      await api.reply(t, text, override);
      change(undefined);
      edit('');
      reload();
    } catch (e: any) {
      toast(e.message);
    } finally {
      lock(false);
    }
  }
  return (
    <section className="uw-card thread">
      <h3>任务对话</h3>
      <button
        className="btn btn-sm"
        onClick={() => prompt('仅有权限的用户可查看', location.href.split('#')[0] + '#task/' + t.id)}
      >
        对话链接
      </button>
      {runs.length > 0 && (
        <details className="execution">
          <summary>
            第 {runs[0].attempt} 轮 · {runs[0].model} · 查看执行记录
          </summary>
          {runs.map((r) => (
            <div key={r.id}>
              <button
                className="btn btn-sm"
                onClick={async () => {
                  if (receipt?.id === r.id) {
                    inspect(undefined);
                    return;
                  }
                  try {
                    inspect({ id: r.id, data: await api.runContext(t.id, r.id) });
                  } catch (e: any) {
                    toast(e.message);
                  }
                }}
              >
                第 {r.attempt} 轮上下文与输出
              </button>{' '}
              {r.startedAt} · {r.model} · {r.status} · {r.id}
              {receipt?.id === r.id && (
                <article>
                  <strong>资源快照</strong>
                  <p>
                    {[
                      receipt.data.selection.agent,
                      receipt.data.selection.host,
                      ...(receipt.data.selection.skills || []),
                      ...(receipt.data.selection.tools || []),
                    ]
                      .filter(Boolean)
                      .join(' · ')}
                  </p>
                  <strong>本轮输入 · 已脱敏</strong>
                  <p>{receipt.data.goal}</p>
                  <strong>本轮最后答复</strong>
                  <p>{receipt.data.output || '尚无公开答复'}</p>
                </article>
              )}
            </div>
          ))}
        </details>
      )}
      <LiveLog t={t} />
      <ExecutionSwitch t={t} owner={owner} reload={reload} toast={toast} />
      {plan && (
        <small>
          {plan.agent === 'readonly' ? 'Eino 只读' : plan.agent === 'eino' ? 'Eino' : plan.agent} ·{' '}
          {plan.model || '默认模型'} · {plan.host || '无本机工具'}
          {' · '}
          {[...plan.skills, ...(plan.tools || [])].join(' / ')}
        </small>
      )}
      {error && <p role="alert">{error}</p>}
      {last && last.seq > 1 && (
        <button
          className="btn btn-sm"
          onClick={async () => {
            try {
              const v = await api.thread(t.id, last.seq);
              set([...ms, ...v.messages]);
            } catch (e: any) {
              toast(e.message);
            }
          }}
        >
          加载更早的消息
        </button>
      )}
      {legacy && (
        <>
          <article className="user">{t.prompt}</article>
          {t.artifact?.payload?.markdown && <article><MarkdownBody text={String(t.artifact.payload.markdown)} /></article>}
        </>
      )}
      {ms
        .slice()
        .reverse()
        .map((m) => (
          <article key={m.seq} className={m.speaker}>
            <small>
              {m.speaker === 'user'
                ? t.requester
                : m.speaker === 'assistant'
                  ? '数字员工'
                  : m.speaker === 'error'
                    ? '执行失败'
                    : '系统'}
              {' · '}
              {m.at}
            </small>
            {m.speaker === 'tool' ? (
              <details>
                <summary>工具返回 · {m.body.split(' · ')[0]}</summary>
                {m.body}
              </details>
            ) : m.speaker === 'assistant' ? (
              <Question
                body={m.body}
                answer={can && ms[0] === m && t.status === 'waiting_input' ? edit : undefined}
              />
            ) : (
              m.body
            )}
            {m.speaker !== 'tool' && (
              <div className="work-tabs">
                {can && (
                  <button
                    className="btn btn-sm"
                    onClick={() =>
                      edit(('> #' + m.seq + ' ' + m.body.slice(0, 600) + '\n' + text).slice(0, 8000))
                    }
                  >
                    引用回复
                  </button>
                )}
                {owner && (
                  <button
                    className="btn btn-sm"
                    onClick={async () => {
                      const title = prompt('保存为个人议题，暂不执行', t.title.slice(0, 150));
                      if (!title?.trim()) return;
                      try {
                        const [item] = await api.changeWork({
                          action: 'save',
                          item: {
                            kind: 'issue',
                            title,
                            priority: '普通',
                            body: '来源 ' + t.id + ' · 消息 #' + m.seq + '\n' + m.body,
                          },
                        });
                        location.hash = 'work/' + item.id;
                      } catch (e: any) {
                        toast(e.message);
                      }
                    }}
                  >
                    转为议题
                  </button>
                )}
              </div>
            )}
          </article>
        ))}
      {retry && !ms.some((m) => m.speaker === 'error') && (
        <article className="error">
          {t.steps?.filter((s) => s.kind === 'error').at(-1)?.detail || '执行失败，请查看执行详情'}
        </article>
      )}
      {t.status === 'waiting_approval' && (
        <p>已暂停，等待审批中心处理 {t.approval?.tool}。聊天回复无法批准操作。</p>
      )}
      {t.status === 'in_progress' && owner && (
        <details>
          <summary>执行中 · 补充下一轮要求</summary>
          <p>本轮成功或提问后按分钟接续。失败时不会重跑。可在自动化中撤销。</p>
          <textarea
            className="textarea"
            maxLength={8000}
            value={text}
            onChange={(e) => edit(e.target.value)}
          />
          <button
            className="btn"
            disabled={busy || !text.trim()}
            onClick={async () => {
              lock(true);
              try {
                await api.plan('create', {
                  afterRun: true,
                  task: t.id,
                  checkpoint: t.checkpointId,
                  prompt: text,
                  title: '接续 · ' + t.title,
                });
                edit('');
                toast('已排入下一轮');
              } catch (e: any) {
                toast(e.message);
              } finally {
                lock(false);
              }
            }}
          >
            排入下一轮
          </button>
        </details>
      )}
      {can && (
        <>
          {emp && (
            <>
              <button
                className="btn btn-sm"
                onClick={async () => {
                  if (override) {
                    change(undefined);
                    return;
                  }
                  try {
                    const c = await api.resources();
                    setCatalog(c);
                    change(
                      plan
                        ? { ...plan, tools: plan.tools || [] }
                        : { agent: 'eino', host: '', skills: [], tools: [] },
                    );
                  } catch (e: any) {
                    toast(e.message);
                  }
                }}
              >
                {override ? '取消调整' : plan ? '调整本轮资源' : '选择本轮资源（旧任务未绑定）'}
              </button>
              {override && catalog && (
                <Picker c={catalog} emp={emp} hosts={hosts} plan={override} change={change} />
              )}
            </>
          )}
          <textarea
            className="textarea"
            value={text}
            maxLength={8000}
            onChange={(e) => edit(e.target.value)}
            placeholder={retry ? '补充修正要求（可选）' : '回复或继续追问…'}
            rows={3}
          />
          <footer>
            <small>{retry ? '新一轮会重新执行，先核对已完成的操作。' : '自动携带原始目标和近期对话'}</small>
            <button className="btn btn-violet" disabled={busy || (!retry && !text.trim())} onClick={send}>
              {retry ? '确认并重试' : '发送并继续'}
            </button>
          </footer>
          <div ref={anchor} />
        </>
      )}
    </section>
  );
}

export function Members({ self, toast }: { self: string; toast: Toast }) {
  const [members, set] = useState<FactoryMember[]>([]);
  function load() {
    api
      .listUsers()
      .then(set)
      .catch((e) => toast(e.message));
  }
  useEffect(load, []);
  async function save(body: object) {
    try {
      await api.member(body);
      load();
      toast('用户已保存');
      return true;
    } catch (e: any) {
      toast(e.message);
      return false;
    }
  }
  const [policy, setPolicy] = useState<Catalog['grants']>({}),
    [saving, lock] = useState(false);
  useEffect(() => {
    api
      .resources()
      .then((c) => setPolicy(c.grants))
      .catch((e) => toast(e.message));
  }, []);
  const roles = (
    <>
      <option value="user">成员</option>
      <option value="approver">审批员</option>
      <option value="admin">管理员</option>
    </>
  );
  return (
    <>
      <section className="uw-card">
        <h2>用户与角色</h2>
        <p>
          成员可委派授权员工并管理本人任务。审批员另可处理授权范围内的审批单。管理员可查看所有任务并管理系统及资源。角色与状态变更会撤销旧登录。
        </p>
        {members.map((m) => (
          <div className="grant" key={m.userId}>
            <span>
              {m.displayName} · {m.username}　{m.dept}
            </span>
            <select
              disabled={m.userId === self}
              className="select"
              value={m.role}
              onChange={(e) => {
                if (confirm('确认变更该用户的权限？')) void save({ ...m, role: e.target.value });
              }}
            >
              {roles}
            </select>
            <button
              disabled={m.userId === self}
              className="btn"
              onClick={() => {
                if (confirm('确认更改该用户状态？'))
                  void save({ ...m, status: m.status === 'active' ? 'disabled' : 'active' });
              }}
            >
              {m.status === 'active' ? '停用' : '启用'}
            </button>
          </div>
        ))}
      </section>
      <section className="uw-card">
        <h3>接口权限</h3>
        <p>
          默认开放给成员。取消全部成员后仅允许勾选账号，管理员保留权限。资源和项目授权仍单独校验。撤销签发权不会注销已有令牌。
        </p>
        {Object.entries({
          run: '派发、继续与工具执行',
          work: '编辑项目、议题与评论',
          automation: '管理和触发自动化',
          analytics: '查看用量分析',
          search: '搜索对话',
          token: '签发个人令牌',
        }).map(([id, title]) => {
          const key = 'api:' + id,
            ids = policy[key] || ['*'];
          async function change(values: string[]) {
            lock(true);
            try {
              setPolicy(await api.grant(key, values));
            } catch (e: any) {
              toast(e.message);
            } finally {
              lock(false);
            }
          }
          return (
            <div key={key} className="grant">
              <span>{title}</span>
              <label>
                <input
                  type="checkbox"
                  disabled={saving}
                  checked={ids.includes('*')}
                  onChange={() => change(ids.includes('*') ? [] : ['*'])}
                />
                全部成员
              </label>
              <div>
                {!ids.includes('*') &&
                  members
                    .filter((m) => m.role !== 'admin')
                    .map((m) => (
                      <label key={m.userId}>
                        <input
                          type="checkbox"
                          disabled={saving}
                          checked={ids.includes(m.userId)}
                          onChange={() => change(toggle(ids, m.userId))}
                        />
                        {m.displayName}
                      </label>
                    ))}
              </div>
            </div>
          );
        })}
      </section>
      <form
        className="uw-card uw-form"
        onSubmit={async (e) => {
          e.preventDefault();
          const form = e.currentTarget;
          if (await save({ ...Object.fromEntries(new FormData(form)), status: 'active' })) form.reset();
        }}
      >
        <h3>新增用户</h3>
        <input className="input" name="username" required placeholder="登录账号" />
        <input className="input" name="displayName" required placeholder="姓名" />
        <input className="input" name="dept" placeholder="部门" />
        <select className="select" name="role">
          {roles}
        </select>
        <input
          className="input"
          name="password"
          type="password"
          required
          minLength={12}
          autoComplete="new-password"
          placeholder="初始密码，至少 12 位"
        />
        <button className="btn btn-violet" disabled={!window.isSecureContext}>
          {window.isSecureContext ? '创建用户' : '需通过 HTTPS 或本机访问'}
        </button>
      </form>
    </>
  );
}

function SenderList({ id, toast, people }: { id: string; toast: Toast; people: FactoryMember[] }) {
  const [rows, set] = useState<Awaited<ReturnType<typeof api.senders>>>([]);
  const [archived, setArchived] = useState(false);
  useEffect(() => {
    let active = true;
    api
      .senders(id, archived)
      .then((v) => {
        if (active) set(v);
      })
      .catch((e) => toast(e.message));
    return () => {
      active = false;
    };
  }, [id, people, archived]);
  return (
    <>
      <button className="btn btn-sm" onClick={() => setArchived(!archived)}>
        {archived ? '查看在用映射' : '查看已归档'}
      </button>
      {rows.map((row) => (
        <p key={row.id}>
          {row.external} → {people.find((m) => m.userId === row.user)?.displayName || row.user}
          <button
            className="btn"
            onClick={async () => {
              if (
                !archived &&
                !confirm('归档该发送人映射？新消息将无法触发任务，已启动的任务会继续执行，可随时恢复。')
              )
                return;
              try {
                await (archived ? api.restoreSender(id, row.id) : api.archiveSender(id, row.id));
                set((v) => v.filter((x) => x.id !== row.id));
                toast(archived ? '已恢复映射' : '已归档映射');
              } catch (e: any) {
                toast(e.message);
              }
            }}
          >
            {archived ? '恢复映射' : '归档映射'}
          </button>
        </p>
      ))}
      {!rows.length && <p className="muted">{archived ? '没有已归档的映射' : '还没有映射发送人'}</p>}
    </>
  );
}
export function Channels({ employees, toast }: { employees: Employee[]; toast: Toast }) {
  const [bindings, set] = useState<IMBinding[]>([]);
  const [archived, setArchived] = useState(false);
  const [revision, bump] = useState(0);
  const [people, setPeople] = useState<FactoryMember[]>([]);
  useEffect(() => {
    api
      .listUsers()
      .then(setPeople)
      .catch((e) => toast(e.message));
  }, []);
  const names: Record<string, string> = { feishu: '飞书', dingtalk: '钉钉', wecom: '企业微信' };
  function load() {
    api
      .listChannels(archived)
      .then((v) => set(v.bindings || []))
      .catch((e) => toast(e.message));
  }
  useEffect(load, [archived]);
  return (
    <>
      <div className="uw-card">
        <h2>企业消息</h2>
        <p>绑定应用与默认员工，映射发送人后，可启用厂商长连接。私聊返回文本，群聊仅返回任务编号。</p>
        <button className="btn" onClick={load}>
          刷新连接状态
        </button>
        <button className="btn" onClick={() => setArchived(!archived)}>
          {archived ? '查看在用接入' : '查看已归档'}
        </button>
        {bindings.map((b) => (
          <div className="uw-row" key={b.id}>
            <strong>{names[b.channel]}</strong>
            <div>
              {b.name} → {employees.find((e) => e.id === b.defaultEmployeeId)?.name} ·{' '}
              {b.routeMode === 'native'
                ? (
                    {
                      connected: '长连接已就绪',
                      connecting: '连接中',
                      reconnecting: '重连中',
                      missing: '桥接服务未安装',
                      invalid_event: '无法解析事件',
                      delivery_error: '连接或回写失败',
                    } as Record<string, string>
                  )[b.status] || b.status
                : b.enabled
                  ? '允许内部转入'
                  : '未连接'}{' '}
              · {b.messagesReceivedCnt} 条
              <details className="execution">
                <summary>映射发送人</summary>
                <small>{b.id}</small>
                <SenderList key={revision} id={b.id} toast={toast} people={people} />
                <form
                  className="uw-form"
                  onSubmit={async (e) => {
                    e.preventDefault();
                    try {
                      await api.mapSender(b.id, Object.fromEntries(new FormData(e.currentTarget)));
                      load();
                      bump((v) => v + 1);
                      toast('已绑定发送人');
                    } catch (err: any) {
                      toast(err.message);
                    }
                  }}
                >
                  <small>
                    {b.channel === 'feishu'
                      ? '飞书 open_id'
                      : b.channel === 'dingtalk'
                        ? '钉钉 senderStaffId'
                        : '企业微信 userid'}
                  </small>
                  <input className="input" name="external" placeholder="该应用内的外部用户 ID" required />
                  <select className="select" name="userId" required>
                    <option value="">选择平台成员</option>
                    {people
                      .filter((m) => m.status === 'active')
                      .map((m) => (
                        <option key={m.userId} value={m.userId}>
                          {m.displayName}
                        </option>
                      ))}
                  </select>
                  <button className="btn">
                    {b.routeMode === 'off' ? '绑定并保持停用' : '绑定并允许转入'}
                  </button>
                </form>
              </details>
              <details className="execution">
                <summary>厂商长连接</summary>
                <form
                  className="uw-form"
                  onSubmit={async (e) => {
                    e.preventDefault();
                    const el = e.currentTarget;
                    const f = new FormData(el);
                    if (
                      !confirm('启用后会连接厂商，已绑定成员发来的文本可触发模型调用并收到回复。确认启用？')
                    )
                      return;
                    try {
                      await api.updateChannel(
                        b.id,
                        'native',
                        String(f.get('tenant') || ''),
                        String(f.get('secret') || ''),
                      );
                      el.reset();
                      toast('启动中，请刷新连接状态');
                      load();
                    } catch (e: any) {
                      toast(e.message);
                    }
                  }}
                >
                  <p>
                    {b.appOrBotId} ·{' '}
                    {b.channel === 'wecom' ? '机器人 ID 与 Secret' : '企业自建应用 ID 与 Secret'}
                  </p>
                  {b.channel !== 'wecom' && (
                    <input
                      required
                      className="input"
                      name="tenant"
                      defaultValue={b.externalTenantKey}
                      placeholder={b.channel === 'feishu' ? 'tenant_key' : '企业 CorpId'}
                    />
                  )}
                  <input
                    required={!b.secretConfigured}
                    type="password"
                    className="input"
                    autoComplete="new-password"
                    name="secret"
                    placeholder={b.secretConfigured ? '留空沿用已保存的密钥' : '应用或机器人密钥'}
                  />
                  <button className="btn" disabled={!window.isSecureContext}>
                    启用或重连
                  </button>
                </form>
                {b.enabled && (
                  <button
                    className="btn"
                    onClick={async () => {
                      try {
                        await api.updateChannel(b.id, 'off');
                        load();
                      } catch (e: any) {
                        toast(e.message);
                      }
                    }}
                  >
                    停用消息接入
                  </button>
                )}
              </details>
            </div>
            <button
              className="btn"
              onClick={async () => {
                try {
                  await (archived ? api.restoreChannel(b.id) : api.archiveChannel(b.id));
                  toast(archived ? '已恢复' : '已归档');
                  load();
                } catch (e: any) {
                  toast(e.message);
                }
              }}
            >
              {archived ? '恢复' : '归档'}
            </button>
          </div>
        ))}
      </div>
      <form
        className="uw-card uw-form"
        onSubmit={async (e) => {
          e.preventDefault();
          const f = e.currentTarget;
          const d = new FormData(f);
          try {
            await api.createChannel({
              channel: String(d.get('channel')),
              name: String(d.get('name')),
              appOrBotId: String(d.get('appOrBotId')),
              secret: String(d.get('secret') || ''),
              defaultEmployeeId: String(d.get('employee')),
              routeMode: 'per_employee',
            });
            f.reset();
            load();
          } catch (e: any) {
            toast(e.message);
          }
        }}
      >
        <select className="select" name="channel">
          {Object.entries(names).map(([v, l]) => (
            <option key={v} value={v}>
              {l}
            </option>
          ))}
        </select>
        <input required className="input" name="name" placeholder="机器人名称" />
        <input required className="input" name="appOrBotId" placeholder="应用或机器人 ID" />
        <input
          className="input"
          name="secret"
          type="password"
          disabled={!window.isSecureContext}
          placeholder="应用密钥（可选，加密保存）"
        />
        <label>
          默认员工
          <select className="select" required name="employee">
            {employees.map((e) => (
              <option key={e.id} value={e.id}>
                {e.name}
              </option>
            ))}
          </select>
        </label>
        <button className="btn btn-violet" disabled={!employees.length}>
          保存草稿
        </button>
      </form>
    </>
  );
}

export function Sessions({ toast }: { toast: Toast }) {
  const [rows, set] = useState<Awaited<ReturnType<typeof api.sessions>>>([]),
    [token, reveal] = useState(''),
    [busy, lock] = useState(false);
  function refresh() {
    api
      .sessions()
      .then(set)
      .catch((e) => toast(e.message));
  }
  useEffect(refresh, []);
  async function submit(body: object) {
    lock(true);
    reveal('');
    try {
      const v = await api.session(body);
      reveal(v.token || '');
      refresh();
    } catch (e: any) {
      toast(e.message);
    } finally {
      lock(false);
    }
  }
  return (
    <section className="uw-card">
      <h2>登录设备与个人令牌</h2>
      <p>仅显示启用会话登记后创建的有效登录。设备名称来自浏览器声明。</p>
      {rows.map((v) => (
        <div key={v.id} className="uw-row">
          <div style={{ overflowWrap: 'anywhere' }}>
            {v.current ? '当前设备 · ' : ''}
            {v.label || '未知客户端'}
            <p>
              {v.scope || '网页登录'} · {new Date(v.issued).toLocaleString()} 至{' '}
              {new Date(v.expires * 1000).toLocaleString()}
            </p>
          </div>
          {!v.current && (
            <button className="btn" disabled={busy} onClick={() => submit({ id: v.id })}>
              撤销
            </button>
          )}
        </div>
      ))}
      <details
        onToggle={(e) => {
          if (!e.currentTarget.open) reveal('');
        }}
      >
        <summary>创建命令行令牌</summary>
        <form
          className="uw-form"
          onSubmit={(e) => {
            e.preventDefault();
            const body = Object.fromEntries(new FormData(e.currentTarget));
            e.currentTarget.reset();
            void submit(body);
          }}
        >
          <p>
            7 天后过期。仅限普通成员权限，包含已授权员工列表和本人任务。执行权限可消耗模型额度和调用授权工具。
          </p>
          <input name="label" placeholder="用途或设备名称" className="input" required />
          <select className="input" name="scope">
            <option value="tasks.read">只读</option>
            <option value="tasks.run">读取、派发、回复、取消</option>
          </select>
          <input
            type="password"
            name="password"
            placeholder="验证当前密码"
            autoComplete="current-password"
            required
            className="input"
          />
          <button className="btn" disabled={busy || !window.isSecureContext}>
            生成令牌
          </button>
        </form>
        {token && (
          <label>
            只显示一次，请安全保存
            <textarea className="textarea" readOnly value={token} onFocus={(e) => e.target.select()} />
          </label>
        )}
      </details>
    </section>
  );
}
