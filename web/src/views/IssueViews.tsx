import { useState } from 'react';
import type { Work } from '../lib/types';
type Props = { rows: Work[]; open: (v: Work) => void; get: (id: string) => Work | undefined };
const day = 86400000;
const date = (d: number) => new Date(d * day).toISOString().slice(0, 10);
export function Gantt({ rows, open, get }: Props) {
  const dates = rows
    .flatMap((v) => [v.start, v.due])
    .filter(Boolean)
    .map((d) => Date.parse(d) / day);
  if (!dates.length) return <div className="uw-card">暂无排期，在议题中设置开始或截止日期。</div>;
  const first = Math.min(...dates),
    last = Math.max(...dates),
    days = last - first + 1;
  const ticks = Math.min(8, days);
  return (
    <section className="uw-card gantt">
      <div style={{ minWidth: 840 }}>
        <div className="schedule-row">
          <strong>排期 · {days} 天</strong>
          <div style={{ display: 'flex', justifyContent: 'space-between' }}>
            {Array.from({ length: ticks }, (_, i) => (
              <small key={i}>{date(first + Math.round((i * (days - 1)) / Math.max(1, ticks - 1)))}</small>
            ))}
          </div>
        </div>
        {rows.map((v) => {
          const start = Date.parse(v.start || v.due) / day,
            end = Date.parse(v.due || v.start) / day,
            dep = get(v.blocker);
          return (
            <button className="schedule-row" key={v.id} onClick={() => open(v)}>
              <span>
                {v.title}
                <small>{dep ? '等待 ' + dep.title : v.state}</small>
              </span>
              <div>
                {Number.isFinite(start) ? (
                  <>
                    <small>
                      {date(start)} — {date(end)}
                    </small>
                    <div
                      style={{
                        marginLeft: (100 * (start - first)) / days + '%',
                        width: (100 * (end - start + 1)) / days + '%',
                        height: 9,
                        borderRadius: 5,
                        minWidth: 5,
                        background:
                          v.state === '已完成'
                            ? '#22956f'
                            : dep && dep.state !== '已完成'
                              ? '#c5741b'
                              : 'var(--brand-accent)',
                      }}
                    />
                  </>
                ) : (
                  '未排期'
                )}
              </div>
            </button>
          );
        })}
      </div>
    </section>
  );
}
export function IssueTable({
  rows,
  open,
  get,
  person,
  employee,
  uid,
}: Props & { person: Record<string, string>; employee: (id: string) => string; uid: string }) {
  const fields: Record<string, (v: Work) => string> = {
    标题: (v) => v.title,
    项目: (v) => get(v.project)?.title || '个人',
    状态: (v) => v.state,
    负责人: (v) => person[v.assignee] || '',
    员工: (v) => employee(v.employee),
    优先级: (v) => v.priority,
    开始日期: (v) => v.start,
    截止日期: (v) => v.due,
    标签: (v) => v.labels,
    更新: (v) => v.modified,
  };
  for (const v of rows)
    for (const k of Object.keys(v.fields || {})) fields['属性 · ' + k] = (x) => x.fields?.[k] || '';
  const key = 'uw-columns-' + uid;
  const [hidden, hide] = useState<string[]>(() => JSON.parse(localStorage.getItem(key) || '[]')),
    [sort, order] = useState('标题'),
    [asc, reverse] = useState(true);
  const cols = Object.keys(fields).filter((k) => !hidden.includes(k));
  return (
    <section className="uw-card gantt">
      <details>
        <summary>显示字段</summary>
        <div className="work-tabs">
          {Object.keys(fields)
            .slice(1)
            .map((k) => (
              <label key={k}>
                <input
                  type="checkbox"
                  checked={!hidden.includes(k)}
                  onChange={() => {
                    const next = hidden.includes(k) ? hidden.filter((x) => x !== k) : [...hidden, k];
                    hide(next);
                    localStorage.setItem(key, JSON.stringify(next));
                  }}
                />
                {k}
              </label>
            ))}
        </div>
      </details>
      <table>
        <thead>
          <tr>
            {cols.map((k) => (
              <th key={k}>
                <button
                  className="btn btn-sm"
                  onClick={() => {
                    order(k);
                    reverse(k === sort ? !asc : true);
                  }}
                >
                  {k}
                  {sort === k ? (asc ? ' ↑' : ' ↓') : ''}
                </button>
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows
            .slice()
            .sort(
              (a, b) =>
                (asc ? 1 : -1) *
                (fields[sort]?.(a) || '').localeCompare(fields[sort]?.(b) || '', 'zh', { numeric: true }),
            )
            .map((v) => (
              <tr key={v.id}>
                {cols.map((k) => (
                  <td key={k}>
                    {k === '标题' ? (
                      <button className="work-open" onClick={() => open(v)}>
                        {v.title}
                      </button>
                    ) : (
                      fields[k](v)
                    )}
                  </td>
                ))}
              </tr>
            ))}
        </tbody>
      </table>
    </section>
  );
}
