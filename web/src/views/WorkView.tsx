import { MarkdownBody } from '../components/MarkdownBody';
import { Transfers } from './Transfers';
import { Attachments } from './Attachments';
import { Gantt, IssueTable } from './IssueViews';
import { useEffect, useState } from 'react';
import type { Work, WorkKind, Employee, Task, Principal, Catalog, Plan, Proposal, RunnerNode } from '../lib/types';
import { api } from '../lib/api';
import { taskStatusMeta } from '../lib/ui';
import { KpiGrid, Status } from '../components/ui';
import { Picker } from './Collaboration';

const names: Record<WorkKind, string> = {
  issue: '议题',
  project: '项目',
  doc: '文档',
  squad: '小队',
  template: '快捷请求',
};
const states = ['待处理', '进行中', '待验收', '已完成'];
const toggle = (a: string[] | null, x: string) =>
  a?.includes(x) ? a.filter((v) => v !== x) : [...(a || []), x];
function draft(kind: WorkKind): Work {
  return {
    kind,
    id: '',
    title: '',
    body: '',
    owner: '',
    project: '',
    modified: '',
    version: 0,
    private: true,
    archived: false,
    members: [],
    steps: [],
    stage: 0,
    state: '待处理',
    employee: '',
    assignee: '',
    due: '',
    start: '',
    folder: '',
    priority: '普通',
    labels: '',
    parent: '',
    source: '',
    blocker: '',
    duplicate: '',
    tasks: [],
    fields: {},
    comments: [],
  };
}

export function WorkView({
  user,
  employees,
  tasks,
  hosts,
  toast,
  open,
  initial,
  notices,
  changeNotice,
}: {
  user: Principal;
  employees: Employee[];
  tasks: Task[];
  hosts: RunnerNode[];
  toast: (s: string) => void;
  open: (id: string) => void;
  initial: string;
  notices: { id: string }[];
  changeNotice: (action: string, rows: Work[]) => void;
}) {
  const [items, set] = useState<Work[]>([]),
    [people, roster] = useState<Record<string, string>>({}),
    [folder, group] = useState(''),
    [kind, tab] = useState<WorkKind>('issue'),
    [project, scope] = useState(''),
    [q, search] = useState(''),
    [state, status] = useState(''),
    [mode, view] = useState('列表'),
    [archived, archive] = useState(false),
    [ids, mark] = useState<string[]>([]),
    [busy, lock] = useState(false),
    [item, show] = useState<Work>(),
    [editing, edit] = useState(false),
    [mention, notify] = useState(''),
    [proposal, suggest] = useState(''),
    [fromProject, backToProject] = useState(''),
    [line, annotate] = useState(0),
    [reply, quote] = useState(''),
    [text, type] = useState(''),
    [history, versions] = useState<Awaited<ReturnType<typeof api.history>>>([]),
    [cat, catalog] = useState<Catalog>(),
    [selection, choose] = useState<Plan>(),
    [sort, order] = useState('最近更新');
  const [planText, setPlanText] = useState('');
  const [planBusy, setPlanBusy] = useState(false);
  const [planByProject, setPlanByProject] = useState<Record<string, Proposal[]>>({});
  const [createdByProject, setCreatedByProject] = useState<Record<string, Record<string, string>>>({});
  const [planEmp, setPlanEmp] = useState<Record<string, string>>({});
  const key = 'uw-view-' + user.userId;
  const [saved, save] = useState<
    Record<string, { kind: WorkKind; project: string; q: string; state: string; mode: string; sort: string }>
  >(() => JSON.parse(localStorage.getItem(key) || '{}'));
  const [pins, pin] = useState<string[]>(() => JSON.parse(localStorage.getItem(key + '-pins') || '[]'));
  const em = (id: string) => employees.find((v) => v.id === id);
  const get = (id: string) => items.find((v) => v.id === id);
  function focus(v?: Work, e = false) {
    show(v);
    edit(e);
    versions([]);
    quote('');
    notify('');
    suggest('');
    annotate(0);
    type('');
    choose(undefined);
  }
  async function load(id = '') {
    try {
      const data = await api.work();
      set(data.items);
      roster(data.people);
      if (id) {
        const v = data.items.find((x) => x.id === id);
        if (!v) toast('对象不存在或无访问权限');
        if (v) {
          tab(v.kind);
          focus(v);
        }
      }
    } catch (e: any) {
      toast(e.message);
    }
  }
  useEffect(() => {
    void load(initial);
  }, [initial]);
  function patch(x: Partial<Work>) {
    if (item) show({ ...item, ...x });
  }
  async function act(action: string, extra: object = {}, v = item) {
    if (busy) return;
    lock(true);
    try {
      const result = await api.changeWork({
        action,
        item: v ? { id: v.id, version: v.version } : undefined,
        ...extra,
      });
      const first = result[0];
      if (action === 'batch') {
        mark([]);
        await load();
        return;
      }
      if (action === 'delete' || action === 'archive') {
        focus();
        await load();
        return;
      }
      if (action === 'start') {
        open(first.tasks.at(-1)!);
        return;
      }
      if (action === 'save') {
        tab(first.kind);
        group('');
        scope('');
        search('');
        status('');
        archive(false);
      }
      await load(first.id);
    } catch (e: any) {
      toast(e.message);
    } finally {
      lock(false);
    }
  }
  function create(k: WorkKind, extra: Partial<Work> = {}) {
    focus({ ...draft(k), project: ['issue', 'doc'].includes(k) ? project : '', ...extra }, true);
  }
  const filtered = items
    .filter(
      (v) =>
        v.kind === kind &&
        (!['project', 'doc'].includes(kind) || !folder || v.folder === folder) &&
        v.archived === archived &&
        (!project || v.project === project || v.kind === 'project') &&
        (!state || v.state === state) &&
        [
          v.title,
          v.body,
          v.labels,
          v.id,
          people[v.assignee],
          em(v.employee)?.name,
          ...(v.comments || []).map((c) => c.body),
        ]
          .join(' ')
          .toLowerCase()
          .includes(q.toLowerCase()),
    )
    .sort(
      (a, b) =>
        Number(pins.includes(b.id)) - Number(pins.includes(a.id)) ||
        (sort === '截止日期'
          ? (a.due || '9999').localeCompare(b.due || '9999')
          : sort === '标题'
            ? a.title.localeCompare(b.title)
            : 0),
    );
  const projects = items.filter((v) => v.kind === 'project' && !v.archived);
  const options = (list: Work[]) =>
    list.map((v) => (
      <option key={v.id} value={v.id}>
        {v.title}
      </option>
    ));
  function setKind(k: WorkKind) {
    tab(k);
    group('');
    status('');
    scope('');
    search('');
    mark([]);
    archive(false);
  }
  function progress(v: Work) {
    const issues = items.filter((x) => x.project === v.id && x.kind === 'issue' && !x.archived);
    return issues.filter((x) => x.state === '已完成').length + ' / ' + issues.length + ' 已验收';
  }
  function card(v: Work) {
    const task = tasks.find((t) => t.id === v.tasks?.at(-1));
    return (
      <div key={v.id} className="work-row">
        {v.kind === 'issue' && !archived && (
          <input
            aria-label={'选择 ' + v.title}
            type="checkbox"
            checked={ids.includes(v.id)}
            onChange={() => mark(toggle(ids, v.id))}
          />
        )}
        <button className="work-open" onClick={() => focus(v)}>
          <strong>
            {v.folder && v.folder + ' / '}
            {v.title}
          </strong>
          <small>
            {v.kind === 'project'
              ? progress(v)
              : v.kind === 'issue'
                ? [
                    get(v.project)?.title || '个人',
                    v.priority,
                    v.state,
                    v.due,
                    task && '运行' + taskStatusMeta(task.status).l,
                  ]
                    .filter(Boolean)
                    .join(' · ')
                : v.labels || v.modified}
          </small>
          {v.kind === 'issue' && (
            <small>
              {[
                people[v.assignee],
                em(v.employee)?.name,
                v.labels,
                v.blocker && get(v.blocker)?.state !== '已完成' ? '被阻塞' : '',
              ]
                .filter(Boolean)
                .join(' / ')}
            </small>
          )}
        </button>
        <button
          className="btn btn-sm"
          title="固定到顶部"
          onClick={() => {
            const next = toggle(pins, v.id);
            pin(next);
            localStorage.setItem(key + '-pins', JSON.stringify(next));
          }}
        >
          {pins.includes(v.id) ? '★' : '☆'}
        </button>
      </div>
    );
  }
  const v = item;
  async function runPlan() {
    if (!v) return;
    setPlanBusy(true);
    try {
      const res = await api.planProject(v.id, planText);
      setPlanByProject((prev) => ({ ...prev, [v.id]: res.proposals || [] }));
      setPlanText('');
    } catch (e: any) {
      toast(e.message);
    } finally {
      setPlanBusy(false);
    }
  }

  async function adoptProposal(p: Proposal) {
    if (!v) return;
    const employeeId = planEmp[p.id];
    if (!employeeId) return;
    try {
      const task = await api.createTask(employeeId, p.title, p.body, undefined, v.id);
      setCreatedByProject((prev) => ({ ...prev, [v.id]: { ...(prev[v.id] || {}), [p.id]: task.id } }));
      toast(`已创建任务 ${task.id}`);
      await load();
    } catch (e: any) {
      toast(e.message);
    }
  }

  const projectHead =
    v && v.kind === 'project' && v.id
      ? (() => {
          const issues = items.filter((x) => x.kind === 'issue' && x.project === v.id && !x.archived);
          const done = issues.filter((x) => x.state === '已完成').length;
          const doing = issues.filter((x) => x.state === '进行中').length;
          const review = issues.filter((x) => x.state === '待验收').length;
          const paused = issues.filter((x) => x.state === '已暂停').length;
          const repos = (v.fields?.repos || '').split(',').map((r) => r.trim()).filter(Boolean);
          const isPaused = v.fields?.paused === '1';
          return (
            <div className="work-proj">
              <KpiGrid
                items={[
                  { label: '议题', value: issues.length },
                  { label: '已完成', value: done },
                  { label: '进行中', value: doing },
                  { label: '待验收', value: review },
                ]}
              />
              <div className="work-proj-bar">
                <span>进度 {issues.length ? Math.round((done / issues.length) * 100) : 0}%</span>
                {paused > 0 && <span>· {paused} 条议题已暂停</span>}
                {isPaused && <Status tone="wait">项目已暂停</Status>}
                <button
                  className="btn btn-sm"
                  disabled={busy}
                  onClick={() =>
                    void act('save', {
                      item: { ...v, fields: { ...(v.fields || {}), paused: isPaused ? '' : '1' } },
                    })
                  }
                >
                  {isPaused ? '恢复项目' : '暂停项目'}
                </button>
              </div>
              {repos.length > 0 && (
                <div className="work-repos">
                  {repos.map((r) => (
                    <code key={r} className="mono work-repo">
                      {r}
                    </code>
                  ))}
                </div>
              )}
            </div>
          );
        })()
      : null;
  const projectItem = get(v?.project || '');
  const manage =
    v && (user.role === 'admin' || v.owner === user.userId || projectItem?.owner === user.userId);
  const canEdit =
    v &&
    (manage ||
      v.assignee === user.userId ||
      (v.kind === 'doc' && projectItem?.members?.includes(user.userId)));
  const related = (k: WorkKind) =>
    items.filter((x) => x.kind === k && x.id !== v?.id && x.project === v?.project && !x.archived);
  const staff = employees.map((e) => (
    <option key={e.id} value={e.id}>
      {e.name}
    </option>
  ));
  const columns = [...new Set([...states, ...filtered.map((x) => x.state)])];
  return (
    <div className="work-page">
      <header className="uw-heading">
        <div className="work-tabs">
          {(Object.keys(names) as WorkKind[]).map((k) => (
            <button key={k} className={'btn ' + (kind === k ? 'btn-primary' : '')} onClick={() => setKind(k)}>
              {names[k]}
            </button>
          ))}
        </div>
        <button className="btn btn-violet" onClick={() => create(kind)}>
          ＋ 新建{names[kind]}
        </button>
      </header>
      <div className="work-tabs">
        <input
          className="input"
          placeholder="搜索标题、正文、标签、讨论"
          value={q}
          onChange={(e) => search(e.target.value)}
        />
        {['issue', 'doc'].includes(kind) && (
          <select
            className="select"
            value={project}
            onChange={(e) => {
              scope(e.target.value);
              mark([]);
            }}
          >
            <option value="">所有项目</option>
            {options(projects)}
          </select>
        )}
        {['project', 'doc'].includes(kind) && (
          <select className="select" value={folder} onChange={(e) => group(e.target.value)}>
            <option value="">所有文件夹</option>
            {Array.from(new Set(items.filter((x) => x.kind === kind && x.folder).map((x) => x.folder))).map(
              (f) => (
                <option key={f}>{f}</option>
              ),
            )}
          </select>
        )}
        {kind === 'issue' && (
          <>
            <select className="select" value={mode} onChange={(e) => view(e.target.value)}>
              {['列表', '看板', '时间线', '甘特图', '表格'].map((x) => (
                <option key={x}>{x}</option>
              ))}
            </select>
            <select className="select" value={state} onChange={(e) => status(e.target.value)}>
              <option value="">全部状态</option>
              {[...new Set([...states, ...items.filter((x) => x.kind === 'issue').map((x) => x.state)])].map(
                (x) => (
                  <option key={x}>{x}</option>
                ),
              )}
            </select>
          </>
        )}
        <select className="select" value={sort} onChange={(e) => order(e.target.value)}>
          {['最近更新', '标题', '截止日期'].map((x) => (
            <option key={x}>{x}</option>
          ))}
        </select>
        <label>
          <input
            type="checkbox"
            checked={archived}
            onChange={() => {
              archive(!archived);
              mark([]);
            }}
          />{' '}
          已归档
        </label>
        <button
          className="btn"
          onClick={() => {
            const name = prompt('在本机保存视图名称');
            if (name) {
              const next = { ...saved, [name]: { kind, project, q, state, mode, sort } };
              save(next);
              localStorage.setItem(key, JSON.stringify(next));
            }
          }}
        >
          保存视图
        </button>
        <button className="btn" onClick={() => void load()}>
          同步
        </button>
      </div>
      <div className="work-tabs">
        {Object.entries(saved).map(([k, z]) => (
          <button
            className="btn btn-sm"
            key={k}
            onClick={() => {
              setKind(z.kind);
              scope(z.project);
              search(z.q);
              status(z.state);
              view(z.mode);
              order(z.sort);
            }}
          >
            {k}
          </button>
        ))}
        {ids.length > 0 && (
          <select
            className="select"
            value=""
            onChange={(e) => void act('batch', { ids, item: { state: e.target.value } })}
          >
            <option value="" disabled>
              批量修改 {ids.length} 项
            </option>
            {states.map((s) => (
              <option key={s}>{s}</option>
            ))}
          </select>
        )}
      </div>
      {!filtered.length ? (
        <div className="uw-card">没有符合条件的{names[kind]}。</div>
      ) : kind === 'issue' && mode === '甘特图' ? (
        <Gantt rows={filtered} open={focus} get={get} />
      ) : kind === 'issue' && mode === '表格' ? (
        <IssueTable
          uid={user.userId}
          rows={filtered}
          get={get}
          open={focus}
          person={people}
          employee={(id) => em(id)?.name || ''}
        />
      ) : kind === 'issue' && mode !== '列表' ? (
        <div className="work-board">
          {(mode === '时间线' ? [...new Set(filtered.map((x) => x.due || '未排期'))].sort() : columns).map(
            (col) => (
              <section key={col}>
                <h3>{col}</h3>
                {filtered
                  .filter((x) => (mode === '时间线' ? (x.due || '未排期') === col : x.state === col))
                  .map(card)}
              </section>
            ),
          )}
        </div>
      ) : (
        <div className="uw-card">{filtered.map(card)}</div>
      )}
      {v && v.kind === 'project' && !editing ? (
        <div className="scroll">
          <div className="wrap proj-page">
            <div className="proj-hero">
              <div className="proj-hero-hd">
                <button className="btn btn-sm" onClick={() => focus()}>
                  ← 返回项目列表
                </button>
                <button className="btn btn-sm" onClick={() => edit(true)}>
                  编辑
                </button>
              </div>
              <h1>{v.title}</h1>
              {v.body && <p className="proj-duty">{v.body}</p>}
              <div className="proj-meta">
                <span>负责人 {people[v.owner] || v.owner || '—'}</span>
                <span>· {v.private ? '私有项目' : '工作区可见'}</span>
                <span>· {v.due ? `截止 ${v.due}` : '未排期'}</span>
                {v.folder && <span>· 文件夹 {v.folder}</span>}
              </div>
              {projectHead}
            </div>
            <div className="proj-plan">
              <h3>主管规划</h3>
              <p className="proj-plan-hint">描述阶段目标，主管 Agent 会拆解成任务建议；确认后一键创建到当前项目。</p>
              <div className="proj-plan-row">
                <input
                  className="input"
                  value={planText}
                  onChange={(e) => setPlanText(e.target.value)}
                  placeholder="例如：把订单对账自动化"
                />
                <button className="btn btn-violet" disabled={planBusy || !planText.trim()} onClick={runPlan}>
                  {planBusy ? '拆解中…' : '拆解'}
                </button>
              </div>
              {(planByProject[v.id] || []).length > 0 && (
                <div className="proj-proposals">
                  {(planByProject[v.id] || []).map((p) => {
                    const created = (createdByProject[v.id] || {})[p.id];
                    return (
                      <div key={p.id} className="proj-prop">
                        <div className="proj-prop-hd">
                          <b>{p.title}</b>
                          <Status tone={p.priority === '高' ? 'wait' : 'muted'}>{p.priority}</Status>
                          {created && <Status tone="ok">已创建 {created}</Status>}
                        </div>
                        {p.body && <p>{p.body}</p>}
                        {!created && (
                          <div className="proj-prop-ft">
                            <select
                              className="select select-sm"
                              value={planEmp[p.id] || p.employeeId || ''}
                              onChange={(e) => setPlanEmp({ ...planEmp, [p.id]: e.target.value })}
                              aria-label="执行员工"
                            >
                              <option value="">选择执行员工</option>
                              {employees.map((e) => (
                                <option key={e.id} value={e.id}>
                                  {e.badge} · {e.name}
                                </option>
                              ))}
                            </select>
                            <button
                              className="btn btn-sm"
                              disabled={!(planEmp[p.id] || p.employeeId)}
                              onClick={() => adoptProposal(p)}
                            >
                              创建任务
                            </button>
                          </div>
                        )}
                      </div>
                    );
                  })}
                </div>
              )}
            </div>

            <div className="proj-lanes">
              {['待处理', '进行中', '待验收', '已完成'].map((st) => {
                const list = items.filter(
                  (x) => x.kind === 'issue' && x.project === v.id && !x.archived && x.state === st,
                );
                return (
                  <div className="proj-lane" key={st}>
                    <h3>
                      <span>{st}</span>
                      <b>{list.length}</b>
                    </h3>
                    {list.map((x) => (
                      <button
                        key={x.id}
                        className="proj-card"
                        onClick={() => {
                          backToProject(v.id);
                          focus(x);
                        }}
                      >
                        <span className="mono proj-card-id">{x.id}</span>
                        <b>{x.title}</b>
                        <small>{x.assignee ? people[x.assignee] || x.assignee : '未指派'}</small>
                      </button>
                    ))}
                    {!list.length && <p className="proj-empty">暂无</p>}
                  </div>
                );
              })}
            </div>
          </div>
        </div>
      ) : v && (
        <div className="scrim">
          <section className="dialog work-dialog">
            <div className="dlg-hdr">
              <h3>
                {editing ? (v.id ? '编辑' : '新建') : names[v.kind]}{' '}
                {editing ? names[v.kind] : '· ' + v.title}
              </h3>
              <button
                className="btn btn-sm"
                onClick={() => {
                  const back = fromProject ? items.find((x) => x.id === fromProject) : undefined;
                  backToProject('');
                  focus(back);
                }}
              >
                关闭
              </button>
            </div>
            <div className="dlg-body">
              {!editing && v.kind === 'issue' && v.id && (
                <div className="work-proj-bar">
                  {v.state === '已暂停' && <Status tone="wait">议题已暂停</Status>}
                  <button
                    className="btn btn-sm"
                    disabled={busy}
                    onClick={() =>
                      void act('save', {
                        item:
                          v.state === '已暂停'
                            ? { ...v, state: v.fields?.pausedFrom || '进行中', fields: { ...(v.fields || {}), pausedFrom: '' } }
                            : { ...v, state: '已暂停', fields: { ...(v.fields || {}), pausedFrom: v.state } },
                      })
                    }
                  >
                    {v.state === '已暂停' ? '恢复议题' : '暂停议题'}
                  </button>
                </div>
              )}
              {editing ? (
                <form
                  className="uw-form"
                  onSubmit={(e) => {
                    e.preventDefault();
                    void act('save', { item: v });
                  }}
                >
                  <input
                    className="input"
                    required
                    placeholder="标题"
                    value={v.title}
                    maxLength={160}
                    onChange={(e) => patch({ title: e.target.value })}
                  />
                  <textarea
                    className="textarea"
                    placeholder="正文或执行要求"
                    rows={v.kind === 'doc' ? 12 : 4}
                    value={v.body}
                    onChange={(e) => patch({ body: e.target.value })}
                  />
                  <input
                    className="input"
                    placeholder="标签"
                    value={v.labels}
                    onChange={(e) => patch({ labels: e.target.value })}
                  />
                  {['project', 'doc'].includes(v.kind) && (
                    <label>
                      文件夹
                      <input
                        className="input"
                        list="folders"
                        placeholder="输入或选择文件夹"
                        value={v.folder}
                        maxLength={80}
                        onChange={(e) => patch({ folder: e.target.value })}
                      />
                      <datalist id="folders">
                        {Array.from(
                          new Set(items.filter((x) => x.kind === v.kind && x.folder).map((x) => x.folder)),
                        ).map((f) => (
                          <option key={f}>{f}</option>
                        ))}
                      </datalist>
                    </label>
                  )}
                  {v.kind === 'project' && (
                    <label>
                      代码仓库（逗号分隔）
                      <input
                        className="input"
                        placeholder="repo-a, repo-b"
                        value={v.fields?.repos || ''}
                        onChange={(e) => patch({ fields: { ...(v.fields || {}), repos: e.target.value } })}
                      />
                    </label>
                  )}
                  {v.kind === 'project' && (
                    <>
                      <label>
                        <input
                          type="checkbox"
                          checked={v.private}
                          onChange={() => patch({ private: !v.private })}
                        />{' '}
                        私有项目
                      </label>
                      <fieldset>
                        <legend>项目成员 · 负责人为创建人</legend>
                        {Object.entries(people)
                          .filter(([id]) => id !== user.userId)
                          .map(([id, name]) => (
                            <label key={id}>
                              <input
                                type="checkbox"
                                checked={v.members?.includes(id) || false}
                                onChange={() => patch({ members: toggle(v.members, id) })}
                              />
                              {name}　
                            </label>
                          ))}
                      </fieldset>
                    </>
                  )}
                  {['squad', 'project'].includes(v.kind) && (
                    <div>
                      <p>{v.kind === 'squad' ? '首位为队长，后续按顺序交接' : '新议题默认工作流'}</p>
                      {v.steps?.map((x, i) => (
                        <button
                          type="button"
                          className="btn btn-sm"
                          key={i}
                          onClick={() => patch({ steps: v.steps.filter((_, j) => i !== j) })}
                        >
                          {i + 1} · {em(x)?.name || x} ×
                        </button>
                      ))}
                      <select
                        className="select"
                        value=""
                        onChange={(e) => patch({ steps: [...(v.steps || []), e.target.value] })}
                      >
                        <option disabled value="">
                          加入执行步骤…
                        </option>
                        {staff}
                      </select>
                    </div>
                  )}
                  {['issue', 'doc'].includes(v.kind) && (
                    <div className="edit-grid">
                      <label>
                        项目
                        <select
                          className="select"
                          value={v.project}
                          disabled={!!v.id}
                          onChange={(e) =>
                            patch({
                              project: e.target.value,
                              assignee: '',
                              parent: '',
                              source: '',
                              blocker: '',
                              duplicate: '',
                            })
                          }
                        >
                          <option value="">仅自己</option>
                          {options(projects)}
                        </select>
                      </label>
                      <label>
                        {v.kind === 'issue' ? '父议题' : '上级文档'}
                        <select
                          className="select"
                          value={v.parent}
                          onChange={(e) => patch({ parent: e.target.value })}
                        >
                          <option value="">无</option>
                          {options(related(v.kind))}
                        </select>
                      </label>
                    </div>
                  )}
                  {v.kind === 'issue' && (
                    <>
                      <div className="edit-grid">
                        <label>
                          负责人
                          <select
                            className="select"
                            value={v.assignee}
                            onChange={(e) => patch({ assignee: e.target.value })}
                          >
                            <option value="">待分派</option>
                            {Object.entries(people)
                              .filter(([id]) =>
                                v.project
                                  ? projectItem?.members?.includes(id) || id === projectItem?.owner
                                  : id === user.userId,
                              )
                              .map(([id, name]) => (
                                <option key={id} value={id}>
                                  {name}
                                </option>
                              ))}
                          </select>
                        </label>
                        <label>
                          数字员工
                          <select
                            className="select"
                            value={v.employee}
                            onChange={(e) => patch({ employee: e.target.value })}
                          >
                            <option value="">暂不指定</option>
                            {staff}
                          </select>
                        </label>
                        <label>
                          优先级
                          <select
                            className="select"
                            value={v.priority}
                            onChange={(e) => patch({ priority: e.target.value })}
                          >
                            {['紧急', '高', '普通', '低'].map((x) => (
                              <option key={x}>{x}</option>
                            ))}
                          </select>
                        </label>
                        <label>
                          开始日期
                          <input
                            className="input"
                            type="date"
                            value={v.start}
                            onChange={(e) => patch({ start: e.target.value })}
                          />
                        </label>
                        <label>
                          截止日期
                          <input
                            className="input"
                            type="date"
                            value={v.due}
                            onChange={(e) => patch({ due: e.target.value })}
                          />
                        </label>
                        <label>
                          状态
                          <input
                            className="input"
                            list="work-states"
                            value={v.state}
                            onChange={(e) => patch({ state: e.target.value })}
                          />
                          <datalist id="work-states">
                            {states.map((s) => (
                              <option key={s}>{s}</option>
                            ))}
                          </datalist>
                        </label>
                        <label>
                          上下文来源
                          <select
                            className="select"
                            value={v.source}
                            onChange={(e) => patch({ source: e.target.value })}
                          >
                            <option value="">无</option>
                            {options(related('doc'))}
                            {!v.id && options(items.filter((x) => x.kind === 'squad' && !x.archived))}
                          </select>
                        </label>
                        {(['blocker', 'duplicate'] as const).map((k) => (
                          <label key={k}>
                            {k === 'blocker' ? '等待此议题完成' : '重复于'}
                            <select
                              className="select"
                              value={v[k]}
                              onChange={(e) => patch({ [k]: e.target.value })}
                            >
                              <option value="">无</option>
                              {options(related('issue'))}
                            </select>
                          </label>
                        ))}
                      </div>
                      <div>
                        {Object.entries(v.fields || {}).map(([k, x]) => (
                          <label key={k}>
                            {k}
                            <input
                              className="input"
                              value={x}
                              onChange={(e) => patch({ fields: { ...v.fields, [k]: e.target.value } })}
                            />
                          </label>
                        ))}
                        <button
                          type="button"
                          className="btn"
                          onClick={() => {
                            const key = prompt('属性名称');
                            if (key) patch({ fields: { ...v.fields, [key]: '' } });
                          }}
                        >
                          ＋ 自定义属性
                        </button>
                      </div>
                    </>
                  )}
                  <button disabled={busy} className="btn btn-violet">
                    保存{names[v.kind]}
                  </button>
                </form>
              ) : (
                <>
                  <small>
                    {people[v.owner]} · v{v.version} · {v.modified} · {v.labels}
                  </small>
                  {v.kind === 'doc' ? (
                    <>
                      <MarkdownBody text={v.body} />
                      <details>
                        <summary>按段落批注</summary>
                        {v.body.split('\n').map(
                          (body, i) =>
                            body && (
                              <div key={i}>
                                <button
                                  className="btn btn-sm"
                                  onClick={() => {
                                    annotate(i + 1);
                                    document
                                      .querySelector<HTMLTextAreaElement>('.work-dialog textarea')
                                      ?.focus();
                                  }}
                                >
                                  第 {i + 1} 行批注
                                </button>{' '}
                                {body}
                                {v.comments
                                  ?.filter(
                                    (c) => !c.deleted && c.line === i + 1 && body.startsWith(c.anchor || ''),
                                  )
                                  .map((c) => (
                                    <blockquote key={c.id}>
                                      {c.name} · {c.body}
                                    </blockquote>
                                  ))}
                              </div>
                            ),
                        )}
                      </details>
                    </>
                  ) : (
                    <MarkdownBody text={v.body} />
                  )}
                  {v.kind === 'issue' && (
                    <p>
                      {[
                        v.state,
                        v.priority,
                        v.due,
                        people[v.assignee],
                        em(v.employee)?.name,
                        ...Object.entries(v.fields || {}).map((x) => x.join(' = ')),
                      ]
                        .filter(Boolean)
                        .join(' · ')}
                    </p>
                  )}
                  {v.steps?.length > 0 && (
                    <p>
                      工作流　
                      {v.steps.map((x, i) => (
                        <Status key={i} tone={v.stage === i ? 'review' : 'muted'}>
                          {i + 1} · {em(x)?.name || x}
                        </Status>
                      ))}
                    </p>
                  )}
                  <div className="work-tabs">
                    {canEdit && !v.archived && (
                      <button className="btn" onClick={() => edit(true)}>
                        编辑
                      </button>
                    )}
                    {manage && (
                      <button className="btn" onClick={() => act('archive')}>
                        {v.archived ? '恢复' : '归档'}
                      </button>
                    )}
                    {manage && !v.archived && (
                      <button className="btn" onClick={() => confirm('从工作区删除此项？') && act('delete')}>
                        删除
                      </button>
                    )}
                    <button
                      className="btn"
                      onClick={async () => {
                        try {
                          versions(history.length ? [] : await api.history(v.id));
                        } catch (e: any) {
                          toast(e.message);
                        }
                      }}
                    >
                      版本历史
                    </button>
                    <button
                      className="btn"
                      onClick={() =>
                        prompt('仅有权限的用户可查看', location.href.split('#')[0] + '#work/' + v.id)
                      }
                    >
                      内部链接
                    </button>
                    <button
                      className="btn"
                      onClick={() =>
                        changeNotice(notices.some((n) => n.id === v.id) ? 'mute' : 'follow', [v])
                      }
                    >
                      {notices.some((n) => n.id === v.id) ? '取消订阅' : '订阅更新'}
                    </button>
                    {!v.archived && (
                      <button
                        className="btn"
                        onClick={() =>
                          create('issue', {
                            project: v.kind === 'project' ? v.id : v.project,
                            source: ['doc', 'squad'].includes(v.kind) ? v.id : '',
                            parent: v.kind === 'issue' ? v.id : '',
                            ...(v.kind === 'template' ? { title: v.title, body: v.body } : {}),
                          })
                        }
                      >
                        {v.kind === 'issue' ? '＋ 子议题' : '创建议题'}
                      </button>
                    )}
                    {v.kind === 'project' && (
                      <button
                        className="btn"
                        onClick={() => {
                          setKind('issue');
                          scope(v.id);
                          focus();
                        }}
                      >
                        项目议题 · {progress(v)}
                      </button>
                    )}
                  </div>
                  {['project', 'issue', 'doc'].includes(v.kind) && (
                    <Attachments key={v.id} id={v.id} user={user.userId} toast={toast} />
                  )}
                  {canEdit && (
                    <Transfers
                      key={'transfer-' + v.id}
                      v={v}
                      items={items}
                      employees={employees}
                      toast={toast}
                      updated={load}
                    />
                  )}
                  {history.map((h) => (
                    <details key={h.version}>
                      <summary>
                        v{h.version} · {h.title} · {h.actor} · {h.at}
                      </summary>
                      <MarkdownBody text={h.body} />
                      {canEdit && (
                        <button
                          className="btn"
                          onClick={() => {
                            patch({ title: h.title, body: h.body });
                            edit(true);
                          }}
                        >
                          还原到编辑器
                        </button>
                      )}
                    </details>
                  ))}
                  {v.kind === 'issue' && (
                    <>
                      {[
                        v.parent,
                        v.blocker,
                        v.duplicate,
                        v.source,
                        ...items.filter((x) => x.parent === v.id).map((x) => x.id),
                      ]
                        .filter(Boolean)
                        .map((id, i) => (
                          <button key={i} className="btn btn-sm" onClick={() => focus(get(id))}>
                            {id === v.blocker
                              ? '等待'
                              : id === v.parent
                                ? '父议题'
                                : id === v.duplicate
                                  ? '重复于'
                                  : id === v.source
                                    ? '文档'
                                    : '子议题'}{' '}
                            · {get(id)?.title}
                          </button>
                        ))}
                      {v.tasks?.map((id) => {
                        const t = tasks.find((x) => x.id === id);
                        return (
                          <button className="btn" key={id} disabled={!t} onClick={() => open(id)}>
                            {t ? id + ' · ' + taskStatusMeta(t.status).l : '仅运行发起人可查看'}
                          </button>
                        );
                      })}
                      {canEdit && !v.archived && (
                        <div className="work-tabs">
                          <button
                            className="btn btn-violet"
                            disabled={!em(v.employee) || busy}
                            onClick={async () => {
                              try {
                                catalog(await api.resources());
                                choose({ agent: 'eino', host: '', tools: [], skills: [] });
                              } catch (e: any) {
                                toast(e.message);
                              }
                            }}
                          >
                            选择资源并执行
                          </button>
                          {v.stage + 1 < v.steps?.length && (
                            <button className="btn" onClick={() => act('next')}>
                              移交下一步
                            </button>
                          )}
                          {v.state !== '已完成' && (
                            <button
                              className="btn"
                              onClick={() => act('save', { item: { ...v, state: '已完成' } })}
                            >
                              验收完成
                            </button>
                          )}
                        </div>
                      )}
                      {selection && cat && em(v.employee) && (
                        <>
                          <Picker
                            c={cat}
                            hosts={hosts}
                            emp={em(v.employee)!}
                            plan={selection}
                            change={choose}
                          />
                          <button
                            className="btn btn-violet"
                            disabled={busy}
                            onClick={() => act('start', { selection })}
                          >
                            启动本次执行
                          </button>
                        </>
                      )}
                    </>
                  )}
                  {['issue', 'doc'].includes(v.kind) && !v.archived && (
                    <>
                      <h3>讨论 · {v.comments?.length || 0}</h3>
                      {[...(v.comments || [])]
                        .sort((a, b) => Number(b.pinned) - Number(a.pinned))
                        .map((c) => (
                          <div className="work-comment" key={c.id}>
                            <small>
                              {c.name} · {c.at} {c.pinned && ' · 已置顶'} {c.resolved && ' · 已解决'}
                            </small>
                            {!c.deleted && c.line && (
                              <blockquote>
                                第 {c.line} 行 · {c.anchor}{' '}
                                {!v.body.split('\n')[c.line - 1]?.startsWith(c.anchor || '') &&
                                  '（原文已变更）'}
                              </blockquote>
                            )}
                            {!c.deleted && c.mention && <small>@{people[c.mention]}</small>}
                            {!c.deleted && c.proposed && (
                              <p>
                                建议指派给 {em(c.proposed)?.name || '不可用员工'}{' '}
                                {c.accepted
                                  ? '已采纳'
                                  : canEdit &&
                                    em(c.proposed) && (
                                      <button
                                        className="btn"
                                        onClick={() => act('adopt', { commentId: c.id })}
                                      >
                                        采纳指派 · 暂不执行
                                      </button>
                                    )}
                              </p>
                            )}
                            {c.reply && (
                              <blockquote>
                                {v.comments.find((x) => x.id === c.reply)?.body.slice(0, 160)}
                              </blockquote>
                            )}
                            <MarkdownBody text={c.deleted ? '评论已归档' : c.body} />
                            {c.deleted && (c.author === user.userId || manage) && (
                              <div className="work-tabs">
                                <button
                                  className="btn btn-sm"
                                  onClick={() => act('unremove', { commentId: c.id })}
                                >
                                  恢复
                                </button>
                              </div>
                            )}
                            {!c.deleted && (
                              <div className="work-tabs">
                                {['👍', '🎉', '👀', '🤔'].map((r) => (
                                  <button
                                    key={r}
                                    className={
                                      'btn btn-sm ' +
                                      (c.reactions?.[r]?.includes(user.userId) ? 'btn-primary' : '')
                                    }
                                    onClick={() => act('react', { commentId: c.id, text: r })}
                                  >
                                    {r} {c.reactions?.[r]?.length || ''}
                                  </button>
                                ))}
                                {[
                                  ['reply', '回复'],
                                  ['like', '♥ ' + (c.likes?.length || 0)],
                                  ['pin', c.pinned ? '取消置顶' : '置顶'],
                                  ['resolve', c.resolved ? '重开' : '解决'],
                                  ['child', '创建子议题'],
                                  ['edit', '编辑'],
                                  ['remove', '归档'],
                                ]
                                  .filter(
                                    ([k]) =>
                                      !(k === 'child' && v.kind !== 'issue') &&
                                      !(k === 'pin' && !canEdit) &&
                                      !(
                                        ['edit', 'remove', 'resolve'].includes(k) &&
                                        c.author !== user.userId &&
                                        !manage
                                      ),
                                  )
                                  .map(([k, l]) => (
                                    <button
                                      key={k}
                                      className="btn btn-sm"
                                      onClick={() => {
                                        if (k === 'reply') quote(c.id);
                                        else if (k === 'child')
                                          create('issue', { project: v.project, parent: v.id, body: c.body });
                                        else if (k === 'edit') {
                                          const next = prompt('编辑评论', c.body);
                                          if (next) void act(k, { text: next, commentId: c.id });
                                        } else if (k !== 'remove' || confirm('归档这条评论？之后可以恢复。'))
                                          void act(k, { commentId: c.id });
                                      }}
                                    >
                                      {l}
                                    </button>
                                  ))}
                              </div>
                            )}
                          </div>
                        ))}
                      <div className="work-tabs">
                        <select className="select" value={mention} onChange={(e) => notify(e.target.value)}>
                          <option value="">@ 提醒成员</option>
                          {Object.entries(people)
                            .filter(
                              ([id]) =>
                                id === v.owner ||
                                id === projectItem?.owner ||
                                projectItem?.members?.includes(id),
                            )
                            .map(([id, name]) => (
                              <option key={id} value={id}>
                                {name}
                              </option>
                            ))}
                        </select>
                        {v.kind === 'issue' && (
                          <select
                            className="select"
                            value={proposal}
                            onChange={(e) => suggest(e.target.value)}
                          >
                            <option value="">@ 建议数字员工</option>
                            {staff}
                          </select>
                        )}
                        {line > 0 && (
                          <button className="btn" onClick={() => annotate(0)}>
                            第 {line} 行 ×
                          </button>
                        )}
                      </div>
                      {(proposal || mention) && (
                        <p>
                          {mention && people[mention] + ' 将收到订阅提醒（已取消订阅除外）。'}
                          {proposal && '建议由 ' + em(proposal)?.name + ' 处理，采纳后需单独确认资源并启动。'}
                        </p>
                      )}
                      {reply && (
                        <button className="btn" onClick={() => quote('')}>
                          取消回复
                        </button>
                      )}
                      <textarea
                        className="textarea"
                        rows={3}
                        placeholder="发表讨论，最近四条未解决评论会随下次执行送入模型"
                        value={text}
                        onChange={(e) => type(e.target.value)}
                      />
                      <button
                        className="btn btn-violet"
                        disabled={!text.trim() || busy}
                        onClick={() =>
                          act('comment', { text, commentId: reply, mention, proposed: proposal, line })
                        }
                      >
                        发表评论
                      </button>
                    </>
                  )}
                </>
              )}
            </div>
          </section>
        </div>
      )}
    </div>
  );
}
