import { useEffect, useState } from 'react';
import { api } from '../lib/api';
import type { Employee } from '../lib/types';
export function Staff({
  employees,
  close,
  reload,
  toast,
  initial,
}: {
  employees: Employee[];
  close: () => void;
  reload: () => Promise<void>;
  toast: (s: string) => void;
  initial: string;
}) {
  const [archived, list] = useState<Record<string, string>>({}),
    [id, select] = useState(initial || employees[0]?.id || ''),
    [busy, lock] = useState(false);
  const employee = employees.find((x) => x.id === id);
  async function refresh() {
    list(await api.archived());
  }
  useEffect(() => {
    void refresh().catch((e) => toast(e.message));
  }, []);
  async function act(action: string, target: string, extra: object = {}) {
    lock(true);
    try {
      let next = target;
      if (action === 'copy') {
        if (!employee) return;
        const name = prompt(
          '复制岗位职责，资源按新员工默认策略重新授权。请填写名称。',
          employee.name + ' 副本',
        );
        if (!name?.trim()) return;
        next = (
          await api.createEmployee({
            name,
            category: employee.category,
            duty: employee.duty,
            role: employee.role,
            supervisor: employee.supervisor,
          })
        ).id;
      } else await api.staff(target, { action, ...extra });
      await reload();
      await refresh();
      select(action === 'archive' ? '' : next);
      toast('员工档案已更新');
    } catch (e: any) {
      toast(e.message);
    } finally {
      lock(false);
    }
  }
  return (
    <div className="scrim">
      <section className="dialog work-dialog">
        <div className="dlg-hdr">
          <h3>管理数字员工</h3>
          <button className="btn" onClick={close}>
            关闭
          </button>
        </div>
        <div className="dlg-body">
          <select aria-label="在岗员工" className="input" value={id} onChange={(e) => select(e.target.value)}>
            <option value="">选择员工</option>
            {employees.map((e) => (
              <option key={e.id} value={e.id}>
                {e.badge} · {e.name}
              </option>
            ))}
          </select>
          {employee && (
            <form
              className="uw-form"
              key={id + employee.activeRevisionId}
              onSubmit={(e) => {
                e.preventDefault();
                const data = new FormData(e.currentTarget);
                void act('edit', id, {
                  name: data.get('name'),
                  duty: data.get('duty'),
                  revision: employee.activeRevisionId,
                  budget: Number(data.get('budget')),
                });
              }}
            >
              <label>
                名称
                <input required className="input" name="name" defaultValue={employee.name} maxLength={80} />
              </label>
              <label>
                岗位指令
                <textarea
                  required
                  className="textarea"
                  name="duty"
                  rows={6}
                  defaultValue={employee.duty}
                  maxLength={8000}
                />
              </label>
              <label>
                Token 预算 · 已用 {employee.usedTokens}
                <input
                  className="input"
                  name="budget"
                  type="number"
                  min="1"
                  max="10000000000"
                  required
                  defaultValue={employee.budgetTokens}
                />
              </label>
              <div className="work-tabs">
                <button disabled={busy} className="btn btn-primary">
                  保存为新版本
                </button>
                <button type="button" disabled={busy} className="btn" onClick={() => act('copy', id)}>
                  复制已保存的岗位
                </button>
                <button
                  type="button"
                  disabled={busy}
                  className="btn"
                  onClick={() => confirm('归档后将停止新委派。恢复时保留原有授权。') && act('archive', id)}
                >
                  归档员工
                </button>
              </div>
              <small>保存后旧版本的任务无法继续执行，请先处理所有待办。</small>
              {employee.revisions?.map((r) => (
                <details key={r.id}>
                  <summary>
                    {r.ver} · {r.author} · {r.note}
                  </summary>
                  <pre>{r.yamlSpec}</pre>
                </details>
              ))}
            </form>
          )}
          <h3>已归档 · {Object.keys(archived).length}</h3>
          {Object.entries(archived).map(([key, name]) => (
            <div key={key} className="uw-row">
              {name}
              <button disabled={busy} className="btn" onClick={() => act('restore', key)}>
                恢复员工
              </button>
            </div>
          ))}
        </div>
      </section>
    </div>
  );
}
