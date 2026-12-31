import { useState } from 'react';
import { api } from '../lib/api';

type FileList = Awaited<ReturnType<typeof api.files>>;
export function Attachments({ id, user, toast }: { id: string; user: string; toast: (s: string) => void }) {
  const [list, set] = useState<FileList>(),
    [busy, lock] = useState(false),
    [preview, view] = useState<{ key: string; value: string; image: boolean }>();
  async function request(fn: () => Promise<void>) {
    lock(true);
    try {
      await fn();
    } catch (e: any) {
      toast(e.message);
    } finally {
      lock(false);
    }
  }
  async function refresh() {
    view(undefined);
    set(await api.files(id));
  }
  async function read(f: FileList['files'][number], download: boolean) {
    const { content } = await api.file(id, f.id);
    const data = Uint8Array.from(atob(content), (c) => c.charCodeAt(0));
    if (download) {
      const url = URL.createObjectURL(new Blob([data], { type: 'application/octet-stream' }));
      const a = document.createElement('a');
      a.href = url;
      a.download = f.name;
      a.click();
      setTimeout(() => URL.revokeObjectURL(url), 10000);
    } else if (f.mime.startsWith('text/plain'))
      view({ key: f.id, value: new TextDecoder().decode(data.slice(0, 16384)), image: false });
    else if (['image/png', 'image/jpeg', 'image/webp'].includes(f.mime))
      view({ key: f.id, value: 'data:' + f.mime + ';base64,' + content, image: true });
  }
  return (
    <details
      onToggle={(e) => {
        if (e.currentTarget.open) void request(refresh);
        else set(undefined);
      }}
    >
      <summary>附件</summary>
      {list && (
        <>
          <p>
            个人已用 {(list.used / 1048576).toFixed(2)} / {list.budget / 1048576} MiB · 最多 200
            个文件。附件随所在项目共享，原文保存，不自动发给模型。请先移除敏感信息。
          </p>
          {list.write && (
            <label>
              上传附件 · 单个不超过 1 MiB
              <input
                type="file"
                disabled={busy}
                onChange={(e) => {
                  const f = e.target.files?.[0];
                  e.target.value = '';
                  if (!f) return;
                  if (!f.size || f.size > 1048576) {
                    toast('请上传非空且不超过 1 MiB 的文件');
                    return;
                  }
                  void request(async () => {
                    const bytes = new Uint8Array(await f.arrayBuffer());
                    let raw = '';
                    for (let i = 0; i < bytes.length; i += 8192)
                      raw += String.fromCharCode(...bytes.subarray(i, i + 8192));
                    await api.changeFile(id, { name: f.name, content: btoa(raw) });
                    await refresh();
                  });
                }}
              />
            </label>
          )}
          {list.files.map((f) => (
            <section key={f.id}>
              <div className="work-tabs">
                <strong>{f.name}</strong>
                <small>{f.size} B</small>
                {(f.mime.startsWith('text/plain') ||
                  ['image/png', 'image/jpeg', 'image/webp'].includes(f.mime)) && (
                  <button disabled={busy} className="btn" onClick={() => request(() => read(f, false))}>
                    预览
                  </button>
                )}
                <button className="btn" disabled={busy} onClick={() => request(() => read(f, true))}>
                  下载
                </button>
                {(user === f.owner || list.manage) && (
                  <button
                    className="btn"
                    disabled={busy}
                    onClick={() => {
                      if (confirm('永久删除此附件？'))
                        void request(async () => {
                          await api.changeFile(id, { remove: f.id });
                          await refresh();
                        });
                    }}
                  >
                    删除附件
                  </button>
                )}
              </div>
              {preview?.key === f.id &&
                (preview.image ? (
                  <img alt={f.name} src={preview.value} style={{ maxWidth: '100%', maxHeight: 280 }} />
                ) : (
                  <pre>
                    文本预览 · 前 16 KiB{'\n'}
                    {preview.value}
                  </pre>
                ))}
            </section>
          ))}
        </>
      )}
    </details>
  );
}
