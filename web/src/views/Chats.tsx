import { MarkdownBody } from '../components/MarkdownBody';
import { useEffect, useState } from 'react';
import type { Employee, Catalog, Plan } from '../lib/types';
import { api } from '../lib/api';
import { Picker } from './Collaboration';
const empty: Plan = { agent: 'eino', host: '', tools: [], skills: [] };
export function Chats({ employees, toast }: { employees: Employee[]; toast: (s: string) => void }) {
  const [chats, list] = useState<Awaited<ReturnType<typeof api.chats>>>([]),
    [turns, show] = useState<Awaited<ReturnType<typeof api.turns>>>([]),
    [id, select] = useState(''),
    [archived, archive] = useState(false),
    [employee, assign] = useState(employees[0]?.id || ''),
    [cat, catalog] = useState<Catalog>(),
    [selection, choose] = useState(empty),
    [text, edit] = useState(''),
    [busy, lock] = useState(false);
  const current = chats.find((c) => c.id === id),
    emp = employees.find((e) => e.id === (current?.employee || employee));
  function fail(e: Error) {
    toast(e.message);
  }
  useEffect(() => {
    api.chats().then(list).catch(fail);
    api.resources().then(catalog).catch(fail);
  }, []);
  function clear() {
    select('');
    edit('');
    show([]);
    choose(empty);
  }
  async function act(action: string, target = id) {
    if (busy) return;
    lock(true);
    try {
      if (action === 'open') {
        const next = await api.turns(target);
        clear();
        show(next);
        select(target);
        return;
      }
      if (action === 'more') {
        show([...turns, ...(await api.turns(id, turns.at(-1)?.version))]);
        return;
      }
      const result = await api.chat({
        action,
        chat: action === 'send' ? current || { employee } : { id: target },
        text: action === 'send' ? text : '',
        selection,
      });
      const data = await api.chats();
      list(data);
      if (action === 'send') {
        select(result.id);
        edit('');
        show(await api.turns(result.id));
      } else if (action === 'archived' && id === target) clear();
    } catch (e: any) {
      fail(e);
      if (id) {
        list(await api.chats());
        show(await api.turns(id));
      }
    } finally {
      lock(false);
    }
  }
  return (
    <main className="work-page">
      <div className="work-tabs">
        <button
          className="btn"
          disabled={busy}
          onClick={() => {
            clear();
            archive(false);
          }}
        >
          新私聊
        </button>
        <label>
          <input
            disabled={busy}
            type="checkbox"
            checked={archived}
            onChange={() => {
              archive(!archived);
              clear();
            }}
          />
          已归档
        </label>
        <select
          className="input"
          aria-label="私聊列表"
          disabled={busy}
          value={id}
          onChange={(e) => (e.target.value ? act('open', e.target.value) : clear())}
        >
          <option value="">选择历史私聊</option>
          {chats
            .filter((c) => c.archived === archived)
            .map((c) => (
              <option key={c.id} value={c.id}>
                {c.pinned ? '★ ' : ''}
                {c.title}
              </option>
            ))}
        </select>
        {current && (
          <>
            <button className="btn" disabled={busy} onClick={() => act('pinned')}>
              {current.pinned ? '取消固定' : '固定私聊'}
            </button>
            <button className="btn" disabled={busy} onClick={() => act('archived')}>
              {current.archived ? '恢复私聊' : '归档私聊'}
            </button>
          </>
        )}
      </div>
      <section className="uw-card thread">
        <h3>{current?.title || '与数字员工私聊'}</h3>
        <p>仅本人可通过平台查看。内容会发送到所选模型，保存在服务器。不会创建任务或调用工具。</p>
        {current ? (
          <strong>{emp?.name || '该员工已不可用'}</strong>
        ) : (
          !archived && (
            <select
              className="input"
              aria-label="私聊员工"
              disabled={busy}
              value={employee}
              onChange={(e) => {
                assign(e.target.value);
                choose(empty);
              }}
            >
              {employees.map((e) => (
                <option key={e.id} value={e.id}>
                  {e.name}
                </option>
              ))}
            </select>
          )
        )}
        {(turns.at(-1)?.version || 0) > 1 && (
          <button className="btn" disabled={busy} onClick={() => act('more')}>
            加载更早对话
          </button>
        )}
        {turns
          .slice()
          .reverse()
          .map((t) => (
            <div key={t.version}>
              <article className="user">{t.prompt}</article>
              <article>
                <small>
                  {t.at} · {t.model}
                </small>
                <MarkdownBody text={t.answer} />
              </article>
            </div>
          ))}
        {emp && cat && !archived && (
          <>
            <details>
              <summary>本轮模型、技能与 Agent</summary>
              <Picker c={cat} emp={emp} hosts={[]} plan={selection} change={choose} />
            </details>
            <textarea
              className="textarea"
              value={text}
              disabled={busy}
              maxLength={8000}
              placeholder="输入私聊消息"
              onChange={(e) => edit(e.target.value)}
            />
            <button disabled={busy || !text.trim()} className="btn btn-primary" onClick={() => act('send')}>
              {busy ? '处理中…' : '发送私聊'}
            </button>
          </>
        )}
      </section>
    </main>
  );
}
