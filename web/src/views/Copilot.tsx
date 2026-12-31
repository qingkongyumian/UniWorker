import { useCallback, useEffect, useRef, useState } from 'react';
import { Mic, Paperclip, Sparkles, X } from 'lucide-react';
import { api } from '../lib/api';
import type { ApprovalRecord, Catalog, Employee } from '../lib/types';
import { MarkdownBody } from '../components/MarkdownBody';
import { Empty, Seg, Status } from '../components/ui';

type Tab = 'chat' | 'approvals' | 'mcp';
type Chat = Awaited<ReturnType<typeof api.chats>>[number];
type Turn = Awaited<ReturnType<typeof api.turns>>[number];

const QUICK = [
  '汇总今天待我处理的任务',
  '把当前项目拆解成可执行任务',
  '列出我有权使用的本机工具',
  '解释最近一次执行失败的原因',
];

// 只列真正做得到的事：助手是私聊，不调用工具、不创建任务。
const COMMANDS = [
  '对话：与数字员工私聊（不调用工具、不创建任务）',
  '待办快批：批准 / 拒绝待我决定的审批',
  '内部 MCP·CLI：查看可用工具、Agent、技能与模型',
  '引擎切换：选择本轮使用的模型与 Agent',
  '语音输入：浏览器支持时可用',
  '附图：仅作为消息备注，后端暂不支持视觉识别',
];

export function Copilot({
  open,
  onClose,
  employees,
  toast,
  onOpenTask,
}: {
  open: boolean;
  onClose: () => void;
  employees: Employee[];
  toast: (v: string) => void;
  onOpenTask?: (taskId: string) => void;
}) {
  const [tab, setTab] = useState<Tab>('chat');
  const [chats, setChats] = useState<Chat[]>([]);
  const [turns, setTurns] = useState<Turn[]>([]);
  const [chatId, setChatId] = useState('');
  const [employee, setEmployee] = useState(employees[0]?.id || '');
  const [cat, setCat] = useState<Catalog>();
  const [model, setModel] = useState('');
  const [agent, setAgent] = useState('eino');
  const [text, setText] = useState('');
  const [attach, setAttach] = useState('');
  const [busy, setBusy] = useState(false);
  const [approvals, setApprovals] = useState<ApprovalRecord[]>([]);
  const [showCommands, setShowCommands] = useState(false);
  const [listening, setListening] = useState(false);
  const [seconds, setSeconds] = useState(0);
  const recRef = useRef<{ stop?: () => void } | null>(null);
  const timerRef = useRef<number>(0);

  const load = useCallback(async () => {
    try {
      const [chatList, catalog, aps] = await Promise.all([api.chats(), api.resources(), api.listApprovals()]);
      setChats(chatList || []);
      setCat(catalog);
      setApprovals((aps || []).filter((a) => a.status === 'pending'));
    } catch (e: any) {
      toast(e.message);
    }
  }, [toast]);

  useEffect(() => {
    if (open) void load();
  }, [open, load]);

  const stopVoice = useCallback(() => {
    recRef.current?.stop?.();
    recRef.current = null;
    setListening(false);
    window.clearInterval(timerRef.current);
  }, []);

  useEffect(() => {
    if (!open) stopVoice();
    return () => stopVoice();
  }, [open, stopVoice]);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [open, onClose]);

  async function openChat(id: string) {
    setChatId(id);
    setTurns([]);
    if (!id) return;
    try {
      setTurns(await api.turns(id));
    } catch (e: any) {
      toast(e.message);
    }
  }

  async function send() {
    const body = text.trim();
    if (!body || busy) return;
    setBusy(true);
    try {
      const current = chats.find((c) => c.id === chatId);
      const res = await api.chat({
        action: 'send',
        chat: current || { employee },
        text: attach ? `${body}\n\n（附图：${attach}）` : body,
        selection: { agent, host: '', tools: [], skills: [], model: model || undefined },
      });
      setChatId(res.id);
      setText('');
      setAttach('');
      setChats(await api.chats());
      setTurns(await api.turns(res.id));
    } catch (e: any) {
      toast(e.message);
    } finally {
      setBusy(false);
    }
  }

  async function decide(id: string, approve: boolean) {
    setBusy(true);
    try {
      await api.decideApproval(id, { approve, note: approve ? '助手快批通过' : '助手快批拒绝' });
      toast(approve ? '已批准' : '已拒绝');
      setApprovals((await api.listApprovals()).filter((a) => a.status === 'pending'));
    } catch (e: any) {
      toast(e.message);
    } finally {
      setBusy(false);
    }
  }

  function startVoice() {
    const SR = (window as any).SpeechRecognition || (window as any).webkitSpeechRecognition;
    if (!SR) {
      toast('当前浏览器不支持语音输入');
      return;
    }
    const rec = new SR();
    rec.lang = 'zh-CN';
    rec.interimResults = false;
    rec.onresult = (ev: any) => {
      const spoken = ev?.results?.[0]?.[0]?.transcript || '';
      if (spoken) setText((prev) => (prev ? `${prev} ${spoken}` : spoken));
    };
    rec.onend = () => stopVoice();
    rec.onerror = () => stopVoice();
    recRef.current = rec;
    rec.start();
    setListening(true);
    setSeconds(0);
    timerRef.current = window.setInterval(() => setSeconds((s) => s + 1), 1000);
  }

  if (!open) return null;

  return (
    <>
      <div className="copilot-shade" onClick={onClose} />
      <aside className="copilot" role="dialog" aria-label="AI 助手">
        <header className="copilot-hd">
          <div className="copilot-title">
            <Sparkles size={15} />
            <b>AI 助手</b>
          </div>
          <select className="select select-sm" value={model} onChange={(e) => setModel(e.target.value)} aria-label="模型">
            <option value="">默认模型</option>
            {(cat?.models || []).map((m) => (
              <option key={m} value={m}>
                {m}
              </option>
            ))}
          </select>
          <select className="select select-sm" value={agent} onChange={(e) => setAgent(e.target.value)} aria-label="Agent">
            {(cat?.agents || ['eino']).map((a) => (
              <option key={a} value={a}>
                {a}
              </option>
            ))}
          </select>
          <button type="button" className="icon-btn" onClick={onClose} aria-label="关闭">
            <X size={16} />
          </button>
        </header>

        <div className="copilot-tabs">
          <Seg
            value={tab}
            onChange={setTab}
            options={[
              { value: 'chat', label: '对话闭环' },
              { value: 'approvals', label: `待办快批 ${approvals.length}` },
              { value: 'mcp', label: '内部 MCP·CLI' },
            ]}
          />
        </div>

        <div className="copilot-body">
          {tab === 'chat' && (
            <>
              <div className="copilot-chat-bar">
                <select className="select select-sm" value={chatId} onChange={(e) => openChat(e.target.value)} aria-label="历史对话">
                  <option value="">新对话</option>
                  {chats
                    .filter((c) => !c.archived)
                    .map((c) => (
                      <option key={c.id} value={c.id}>
                        {c.pinned ? '★ ' : ''}
                        {c.title}
                      </option>
                    ))}
                </select>
                {!chatId && (
                  <select className="select select-sm" value={employee} onChange={(e) => setEmployee(e.target.value)} aria-label="对话员工">
                    {employees.map((e) => (
                      <option key={e.id} value={e.id}>
                        {e.name}
                      </option>
                    ))}
                  </select>
                )}
              </div>
              {turns.length === 0 ? (
                <Empty title="开始一段对话" hint="助手不会调用工具，也不会创建任务" />
              ) : (
                <div className="copilot-turns">
                  {turns
                    .slice()
                    .reverse()
                    .map((t) => (
                      <div key={t.version} className="copilot-turn">
                        <article className="user">{t.prompt}</article>
                        <article>
                          <small>
                            {t.at} · {t.model}
                          </small>
                          <MarkdownBody text={t.answer} />
                        </article>
                      </div>
                    ))}
                </div>
              )}
            </>
          )}

          {tab === 'approvals' &&
            (approvals.length === 0 ? (
              <Empty title="没有待我决定的审批" />
            ) : (
              <div className="copilot-approvals">
                {approvals.map((a) => (
                  <div key={a.id} className="copilot-approval">
                    <div className="copilot-approval-hd">
                      <b>{a.tool || '受保护调用'}</b>
                      <Status tone={a.risk === 'high' ? 'danger' : 'wait'}>{a.risk || '风险未知'}</Status>
                    </div>
                    <p>{a.summary}</p>
                    <div className="copilot-approval-ft">
                      {a.taskId && onOpenTask && (
                        <button className="btn btn-sm" onClick={() => onOpenTask(a.taskId)}>
                          查看任务
                        </button>
                      )}
                      <button className="btn btn-sm" disabled={busy} onClick={() => decide(a.id, false)}>
                        拒绝
                      </button>
                      <button className="btn btn-violet btn-sm" disabled={busy} onClick={() => decide(a.id, true)}>
                        批准
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            ))}

          {tab === 'mcp' && (
            <div className="copilot-mcp">
              <b>工具 · {(cat?.tools || []).length}</b>
              {(cat?.tools || []).length === 0 ? (
                <span className="copilot-hint">还没有已接入的本机工具</span>
              ) : (
                (cat?.tools || []).map((t) => (
                  <div key={`${t.host}:${t.name}`} className="copilot-tool">
                    <code className="mono">{t.label || t.name}</code>
                    <span className="copilot-hint">{t.host}</span>
                    <Status tone={t.read ? 'ok' : 'wait'}>{t.read ? '只读' : '需审批'}</Status>
                  </div>
                ))
              )}
              <b>Agent · {(cat?.agents || []).length}</b>
              {(cat?.agents || []).map((a) => (
                <code key={a} className="mono copilot-item">
                  {a}
                </code>
              ))}
              <b>技能 · {(cat?.skills || []).length}</b>
              {(cat?.skills || []).map((s) => (
                <code key={s} className="mono copilot-item">
                  {s}
                </code>
              ))}
              <b>模型 · {(cat?.models || []).length}</b>
              {(cat?.models || []).map((m) => (
                <code key={m} className="mono copilot-item">
                  {m}
                </code>
              ))}
            </div>
          )}
        </div>

        {tab === 'chat' && (
          <footer className="copilot-ft">
            <div className="copilot-quick">
              {QUICK.map((q) => (
                <button key={q} className="copilot-chip" onClick={() => setText(q)}>
                  {q}
                </button>
              ))}
            </div>
            <details className="copilot-commands" open={showCommands} onToggle={(e) => setShowCommands(e.currentTarget.open)}>
              <summary>支持的命令（{COMMANDS.length}）</summary>
              <ul>
                {COMMANDS.map((c) => (
                  <li key={c}>{c}</li>
                ))}
              </ul>
            </details>
            <textarea
              className="textarea"
              rows={3}
              value={text}
              disabled={busy}
              maxLength={8000}
              placeholder="输入消息，Ctrl+Enter 发送"
              onChange={(e) => setText(e.target.value)}
              onKeyDown={(e) => {
                if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
                  e.preventDefault();
                  void send();
                }
              }}
            />
            {attach && <div className="copilot-attach">附图：{attach}（仅作为备注，后端暂不支持视觉识别）</div>}
            <div className="copilot-actions">
              <label className="copilot-file">
                <Paperclip size={13} />
                <input
                  type="file"
                  accept="image/*"
                  onChange={(e) => setAttach(e.target.files?.[0]?.name || '')}
                />
              </label>
              <button type="button" className={`btn btn-sm${listening ? ' btn-violet' : ''}`} onClick={listening ? stopVoice : startVoice}>
                <Mic size={13} /> {listening ? `录音中 ${seconds}s` : '语音'}
              </button>
              <button className="btn btn-violet" disabled={busy || !text.trim()} onClick={send}>
                {busy ? '处理中…' : '发送'}
              </button>
            </div>
          </footer>
        )}
      </aside>
    </>
  );
}
