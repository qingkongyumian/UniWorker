import { useState } from 'react';
import { api } from '../lib/api';
type Row = Awaited<ReturnType<typeof api.notices>>[number];
export function Notices({
  rows,
  open,
  change,
}: {
  rows: Row[];
  open: (id: string) => void;
  change: (action: string, v: Row[]) => void;
}) {
  const [tab, set] = useState('更新');
  if (!rows.length) return null;
  const items = rows.filter(
    (v) => (v.archived ? '归档' : v.until > Date.now() / 1000 ? '稍后' : '更新') === tab,
  );
  return (
    <section className="uw-card">
      <div className="work-tabs">
        <h3>项目与议题</h3>
        {['更新', '稍后', '归档'].map((k) => (
          <button key={k} className={'btn ' + (tab === k ? 'btn-primary' : '')} onClick={() => set(k)}>
            {k}
          </button>
        ))}
        {items.length > 0 &&
          (tab === '更新' ? (
            <>
              <button className="btn" onClick={() => change('read', items)}>
                全部已读
              </button>
              <button className="btn" onClick={() => change('archive', items)}>
                全部归档
              </button>
            </>
          ) : (
            <button className="btn" onClick={() => change('restore', items)}>
              全部恢复
            </button>
          ))}
      </div>
      {items.map((v) => (
        <div className="uw-row" key={v.id}>
          <button
            className="work-open"
            onClick={() => {
              change('read', [v]);
              open(v.id);
            }}
          >
            {!v.read && '● '}
            {v.title}　<small>{v.at}</small>
          </button>
          <div className="work-tabs">
            {tab === '更新' ? (
              <>
                <button className="btn" onClick={() => change(v.read ? 'unread' : 'read', [v])}>
                  {v.read ? '标为未读' : '标为已读'}
                </button>
                <button className="btn" onClick={() => change('later', [v])}>
                  延后 1 小时
                </button>
                <button className="btn" onClick={() => change('archive', [v])}>
                  归档通知
                </button>
              </>
            ) : (
              <button className="btn" onClick={() => change('restore', [v])}>
                恢复提醒
              </button>
            )}
          </div>
        </div>
      ))}
    </section>
  );
}
