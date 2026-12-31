import { useEffect, useRef, useState } from 'react';
export function Preferences({ uid, toast }: { uid: string; toast: (s: string) => void }) {
  const slot = 'uw-user-' + uid;
  const [shortcut, select] = useState(localStorage.getItem(slot + 'key') || 'k'),
    [enabled, set] = useState(localStorage.getItem(slot + 'alerts') === 'yes');
  return (
    <section className="uw-card">
      <h2>个人偏好 · 当前浏览器</h2>
      <div className="work-tabs">
        <label>
          全局搜索
          <select
            className="input"
            value={shortcut}
            onChange={(e) => {
              select(e.target.value);
              localStorage.setItem(slot + 'key', e.target.value);
            }}
          >
            <option value="k">⌘ / Ctrl K</option>
            <option value="j">⌘ / Ctrl J</option>
            <option value="off">关闭</option>
          </select>
        </label>
        <label>
          <input
            type="checkbox"
            checked={enabled}
            onChange={async () => {
              if (!enabled) {
                try {
                  if (
                    !('Notification' in window) ||
                    !window.isSecureContext ||
                    (await Notification.requestPermission()) !== 'granted'
                  ) {
                    toast('通知不可用，请检查安全连接和站点权限');
                    return;
                  }
                } catch {
                  toast('无法开启浏览器通知');
                  return;
                }
              }
              localStorage.setItem(slot + 'alerts', enabled ? 'no' : 'yes');
              set(!enabled);
            }}
          />
          在后台标签页提醒我
        </label>
      </div>
      <p>页面打开时，新的任务待办、审批或项目更新会触发系统通知。通知不包含消息正文。</p>
    </section>
  );
}
export function BrowserAlert({ uid, events, onOpen }: { uid: string; events: string[]; onOpen: () => void }) {
  const previous = useRef<Set<string> | undefined>(undefined);
  useEffect(() => {
    const latest = new Set(events),
      old = previous.current;
    previous.current = latest;
    if (!old || document.visibilityState === 'visible' || !events.some((e) => !old.has(e))) return;
    if (
      !('Notification' in window) ||
      Notification.permission !== 'granted' ||
      localStorage.getItem('uw-user-' + uid + 'alerts') !== 'yes'
    )
      return;
    try {
      const n = new Notification('UniWorker 收件箱', { body: '有新的工作动态，点击查看。', tag: 'uw-inbox' });
      n.onclick = () => {
        window.focus();
        onOpen();
        n.close();
      };
      setTimeout(() => n.close(), 15000);
    } catch {}
  }, [events, uid, onOpen]);
  return null;
}
