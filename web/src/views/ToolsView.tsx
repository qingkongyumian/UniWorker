import React, { useEffect, useState } from 'react';
import { api } from '../lib/api';
import { Status } from '../components/ui';
import type { MCPConnector, RedactionRule } from '../lib/types';

export function ToolsView({
  connectors,
  rules,
  tab,
  onReload,
  onToast,
}: {
  connectors: MCPConnector[];
  rules: RedactionRule[];
  tab: 'connectors' | 'redact';
  onReload: () => void;
  onToast: (msg: string) => void;
}) {
  const [profiles, list] = useState<Awaited<ReturnType<typeof api.resources>>>(),
    [kind, select] = useState('skill'),
    [body, edit] = useState(''),
    [original, compare] = useState(''),
    [source, base] = useState(''),
    [working, lock] = useState(false);
  function load() {
    api
      .resources()
      .then(list)
      .catch((e) => onToast(e.message));
  }
  useEffect(() => {
    if (tab === 'connectors') load();
  }, [tab]);
  const [sample, setSample] = useState('');
  const [redactRes, setRedactRes] = useState<{ text: string; totalHits: number }>({ text: '', totalHits: 0 });
  const [addOpen, setAddOpen] = useState(false);
  const [newName, setNewName] = useState('');
  const [newEp, setNewEp] = useState('');

  useEffect(() => {
    if (tab !== 'redact') return;
    let cancel = false;
    api
      .testRedact(sample)
      .then((r) => {
        if (!cancel) setRedactRes({ text: r.text, totalHits: r.totalHits });
      })
      .catch(() => {});
    return () => {
      cancel = true;
    };
  }, [sample, tab, rules]);

  const probe = async (id: string, name: string) => {
    try {
      await api.probeConnector(id);
      onToast(`已完成「${name}」真实 MCP ListTools 探测`);
      onReload();
    } catch (e: any) {
      onToast(e?.message || '探测失败');
    }
  };

  const toggleRule = async (id: string) => {
    try {
      await api.toggleRedactionRule(id);
      onToast('已更新隐私脱敏规则并热重载');
      onReload();
    } catch (e: any) {
      onToast(e?.message || '更新失败');
    }
  };

  const createConn = async () => {
    if (!newName.trim() || !newEp.trim()) return onToast('请填写名称和服务地址');
    try {
      await api.createConnector({
        name: newName.trim(),
        endpoint: newEp.trim(),
        proto: 'MCP Streamable HTTP',
        auth: '匿名探测',
        mode: '按需探测',
      });
      setAddOpen(false);
      setNewName('');
      setNewEp('');
      onToast('已保存服务地址，请点击探测');
      onReload();
    } catch (e: any) {
      onToast(e?.message || '创建失败');
    }
  };

  if (tab === 'connectors') {
    return (
      <div className="scroll">
        <div className="wrap">
          <details className="uw-card execution" style={{ marginBottom: 16 }}>
            <summary>导入外部 Skill 或 Agent 执行规程</summary>
            <p>
              仅导入经过审核的文本，不执行脚本。每个版本使用独立名称，保存后在资源全景授权。请勿粘贴密钥。
            </p>
            <form
              className="uw-form"
              onSubmit={async (e) => {
                e.preventDefault();
                const form = e.currentTarget;
                try {
                  const r = await api.importProfile(Object.fromEntries(new FormData(form)));
                  onToast(r.name + ' 已导入，请到资源全景授权');
                  form.reset();
                  edit('');
                  compare('');
                  base('');
                  load();
                } catch (err: any) {
                  onToast(err.message);
                }
              }}
            >
              <select
                disabled={working}
                name="kind"
                className="select"
                value={kind}
                onChange={(e) => {
                  select(e.target.value);
                  edit('');
                  compare('');
                  base('');
                }}
              >
                <option value="skill">Skill · Markdown</option>
                <option value="agent">Agent · Eino 执行规程</option>
              </select>
              <input
                className="input"
                name="name"
                required
                maxLength={48}
                placeholder="带版本的标识，如 report-v1"
              />
              <label>
                从已有版本载入并另存
                <select
                  className="input"
                  value={source}
                  disabled={working}
                  onChange={async (e) => {
                    const name = e.target.value;
                    lock(true);
                    try {
                      const text = name ? (await api.profile(kind, name)).body : '';
                      base(name);
                      compare(text);
                      edit(text);
                    } catch (e: any) {
                      onToast(e.message);
                    } finally {
                      lock(false);
                    }
                  }}
                >
                  <option value="">空白</option>
                  {(kind === 'skill' ? profiles?.skills : profiles?.agents)
                    ?.filter((n) => n.startsWith('import:'))
                    .map((n) => <option key={n}>{n}</option>)}
                </select>
              </label>
              <label>
                读取本地 Markdown 或含单个 SKILL.md 的 ZIP · 上限 1 MiB
                <input
                  type="file"
                  disabled={working}
                  accept=".md,.txt,.zip"
                  onChange={async (e) => {
                    const file = e.target.files?.[0];
                    e.target.value = '';
                    if (!file) return;
                    if (file.size > 1048576) {
                      onToast('文件超过 1 MiB');
                      return;
                    }
                    lock(true);
                    try {
                      edit((await api.preview(file)).body);
                    } catch (e: any) {
                      onToast(e.message);
                    } finally {
                      lock(false);
                    }
                  }}
                />
              </label>
              <textarea
                className="textarea"
                name="body"
                value={body}
                onChange={(e) => edit(e.target.value)}
                rows={7}
                required
                maxLength={4000}
                placeholder="粘贴 SKILL.md 或 Agent 执行规程"
              />
              {source && (
                <details>
                  <summary>与 {source} 逐行比较</summary>
                  <button type="button" className="btn" onClick={() => edit(original)}>
                    还原该版本正文
                  </button>
                  <pre style={{ whiteSpace: 'pre-wrap' }}>{diff(original, body)}</pre>
                </details>
              )}
              <button disabled={working} className="btn btn-violet">
                导入并等待授权
              </button>
            </form>
          </details>
          <div className="panel-card">
            <div className="panel-card-hd">
              <span className="panel-card-t">
                外部 MCP 服务目录 · 仅探测工具列表（{connectors.length} 个）
              </span>
              <button className="btn btn-violet btn-sm" onClick={() => setAddOpen(true)}>
                + 新增连接器
              </button>
            </div>
            <table className="htable">
              <thead>
                <tr>
                  <th>名称</th>
                  <th>协议类型</th>
                  <th>地址</th>
                  <th>暴露工具</th>
                  <th>状态</th>
                  <th style={{ textAlign: 'right' }}>操作</th>
                </tr>
              </thead>
              <tbody>
                {!connectors.length && (
                  <tr>
                    <td colSpan={6} style={{ padding: 28 }}>
                      尚未添加外部服务。电脑上安装的工具请到“电脑与本机 MCP”中管理。
                    </td>
                  </tr>
                )}
                {connectors.map((c) => (
                  <tr key={c.id}>
                    <td>
                      <strong>{c.name}</strong>
                    </td>
                    <td style={{ color: 'var(--ink-2)' }}>{c.proto}</td>
                    <td className="mono" style={{ fontSize: 11.5, color: 'var(--ink-3)' }}>
                      {c.endpoint || '内置能力'}
                    </td>
                    <td className="mono" style={{ fontSize: 11.5 }}>
                      {(c.tools || []).join(', ') || '—'}
                    </td>
                    <td>
                      <Status tone={c.enabled ? 'ok' : 'muted'}>
                        {c.enabled ? c.qps || '已启用' : '已停用'}
                      </Status>
                    </td>
                    <td style={{ textAlign: 'right', whiteSpace: 'nowrap' }}>
                      <button className="btn btn-sm" onClick={() => probe(c.id, c.name)}>
                        探测
                      </button>{' '}
                      <button
                        className="btn btn-sm"
                        onClick={async () => {
                          await api.toggleConnector(c.id);
                          onReload();
                        }}
                      >
                        {c.enabled ? '停用' : '启用'}
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>

        {addOpen && (
          <div className="scrim" onClick={() => setAddOpen(false)}>
            <div className="dialog" style={{ maxWidth: 460 }} onClick={(e) => e.stopPropagation()}>
              <div className="dlg-hdr">
                <h3>新增外部 MCP 连接器</h3>
                <button className="btn btn-ghost btn-sm" onClick={() => setAddOpen(false)}>
                  ✕
                </button>
              </div>
              <div className="dlg-body">
                <div className="field">
                  <label>连接器名称</label>
                  <input
                    className="input"
                    value={newName}
                    placeholder="如：内部 Jira MCP"
                    onChange={(e) => setNewName(e.target.value)}
                  />
                </div>
                <div className="field">
                  <label>Streamable HTTP 地址</label>
                  <input
                    className="input mono"
                    value={newEp}
                    placeholder="填写可访问的 MCP 服务地址"
                    onChange={(e) => setNewEp(e.target.value)}
                  />
                </div>
              </div>
              <div className="dlg-foot">
                <button className="btn" onClick={() => setAddOpen(false)}>
                  取消
                </button>
                <button className="btn btn-violet" onClick={createConn}>
                  保存
                </button>
              </div>
            </div>
          </div>
        )}
      </div>
    );
  }

  return (
    <div className="scroll">
      <div className="wrap" style={{ display: 'flex', flexDirection: 'column', gap: 18 }}>
        <div className="panel-card">
          <div className="panel-card-hd">
            <span className="panel-card-t">平台脱敏规则（本机 MCP 策略需要单独配置）</span>
          </div>
          <table className="htable">
            <thead>
              <tr>
                <th>规则名称</th>
                <th>匹配正则</th>
                <th>替换标签</th>
                <th>累计命中</th>
                <th style={{ textAlign: 'right' }}>启用</th>
              </tr>
            </thead>
            <tbody>
              {rules.map((r) => (
                <tr key={r.id}>
                  <td>
                    <strong>{r.name}</strong>
                  </td>
                  <td className="mono" style={{ fontSize: 11, color: 'var(--ink-3)' }}>
                    {r.pattern}
                  </td>
                  <td>
                    <span className="tag tag-accent mono">{r.replacement}</span>
                  </td>
                  <td className="mono">{r.hitsToday}</td>
                  <td style={{ textAlign: 'right' }}>
                    <button className={`sw ${r.enabled ? 'on' : ''}`} onClick={() => toggleRule(r.id)} />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>

        <div className="panel-card">
          <div className="panel-card-hd">
            <span className="panel-card-t">测试脱敏规则</span>
            <span className="tag tag-accent">命中 {redactRes.totalHits} 处敏感信息</span>
          </div>
          <div className="panel-card-bd">
            <div className="grid-2">
              <div className="field">
                <label>输入测试文本（请勿填写真实敏感信息）</label>
                <textarea
                  className="textarea mono"
                  rows={5}
                  value={sample}
                  onChange={(e) => setSample(e.target.value)}
                />
              </div>
              <div className="field">
                <label>出站 / 入模脱敏后结果</label>
                <div
                  style={{
                    minHeight: 118,
                    padding: '10px 12px',
                    borderRadius: 8,
                    border: '1px solid var(--line)',
                    background: 'var(--surface-soft)',
                    fontSize: 12.5,
                    lineHeight: 1.7,
                    whiteSpace: 'pre-wrap',
                  }}
                >
                  {redactRes.text || '…'}
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}

function diff(before: string, after: string) {
  const a = before.split('\n'),
    b = after.split('\n');
  return Array.from({ length: Math.max(a.length, b.length) }, (_, i) =>
    a[i] === b[i]
      ? '  ' + a[i]
      : [a[i] !== undefined ? '- ' + a[i] : '', b[i] !== undefined ? '+ ' + b[i] : '']
          .filter(Boolean)
          .join('\n'),
  ).join('\n');
}
