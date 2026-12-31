import { Picker, allows } from '../views/Collaboration';
import type { Catalog, Plan, RunnerNode } from '../lib/types';
import React, { useState } from 'react';
import { api } from '../lib/api';
import type { Employee, Factory } from '../lib/types';

export function ConnectHostModal({
  factory,
  onClose,
  onToast,
}: {
  factory: Factory;
  onClose: () => void;
  onToast: (msg: string) => void;
}) {
  const [os, setOs] = useState<'win' | 'linux'>('win');
  const [zone, setZone] = useState('');
  const [vis, setVis] = useState('owner_only');
  const [lease, setLease] = useState(300);
  const [cmds, setCmds] = useState<Awaited<ReturnType<typeof api.createEnrollToken>> | null>(null);
  const code = React.useRef<HTMLElement>(null);
  React.useEffect(() => {
    if (!cmds) return;
    const timer = window.setTimeout(() => setCmds(null), 300000);
    return () => window.clearTimeout(timer);
  }, [cmds]);
  const [busy, setBusy] = useState(false);

  const generate = async () => {
    setBusy(true);
    try {
      const res = await api.createEnrollToken({
        networkZone: zone,
        defaultVisibility: vis,
        ttlSeconds: lease,
      });
      if (![res?.linuxCommand, res?.winCommand, res?.token].every((v) => typeof v === 'string' && v.trim())) {
        throw new Error('服务器未返回完整的安装命令，请刷新后重试');
      }
      setCmds(res);
      onToast('已生成一次性接入令牌（5 分钟有效）');
    } catch (e: any) {
      onToast(e?.message || '生成令牌失败');
    } finally {
      setBusy(false);
    }
  };

  const activeCmd = cmds ? (os === 'win' ? cmds.winCommand : cmds.linuxCommand) : '';

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(activeCmd);
      onToast('已复制安装命令');
    } catch {
      const selection = window.getSelection();
      if (selection && code.current) {
        selection.selectAllChildren(code.current);
        if (document.execCommand?.('copy')) {
          selection.removeAllRanges();
          onToast('已复制安装命令');
          return;
        }
      }
      onToast('请手动复制完整命令（Ctrl+C）');
    }
  };

  return (
    <div className="scrim" onClick={onClose}>
      <div className="dialog" onClick={(e) => e.stopPropagation()}>
        <div className="dlg-hdr">
          <h3>接入宿主机 · {factory.name}</h3>
          <button className="btn btn-ghost btn-sm" onClick={onClose}>
            ✕
          </button>
        </div>
        <div className="dlg-body">
          <div className="field">
            <label>目标系统</label>
            <div className="seg">
              <button className={os === 'win' ? 'active' : ''} onClick={() => setOs('win')}>
                Windows 电脑
              </button>
              <button className={os === 'linux' ? 'active' : ''} onClick={() => setOs('linux')}>
                Linux / WSL
              </button>
            </div>
          </div>
          <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
            <div className="field">
              <label>网络域标签</label>
              <input
                className="input"
                placeholder="自定义标签，可留空"
                disabled={busy || !!cmds}
                value={zone}
                onChange={(e) => setZone(e.target.value)}
              />
            </div>
            <div className="field">
              <label>默认可见范围</label>
              <select
                className="select"
                disabled={busy || !!cmds}
                value={vis}
                onChange={(e) => setVis(e.target.value)}
              >
                <option value="owner_only">仅自己（推荐）</option>

                <option value="org">工作区共享</option>
              </select>
            </div>
          </div>
          <div className="field">
            <label>设备接入时长（配对码均在 5 分钟后失效）</label>
            <select
              className="select"
              disabled={busy || !!cmds}
              value={lease}
              onChange={(e) => setLease(Number(e.target.value))}
            >
              <option value={300}>临时测试 · 接入 5 分钟</option>
              <option value={0}>长期使用 · 直到主动吊销</option>
            </select>
          </div>
          {window.location.protocol === 'http:' && (
            <div style={{ fontSize: 12, color: 'var(--ink-2)' }}>
              当前为 HTTP，安装包和配对码传输未受 TLS 保护。请勿在不可信网络执行。
            </div>
          )}
          {!cmds ? (
            <button className="btn btn-primary" disabled={busy} onClick={generate}>
              {busy ? '生成中…' : '生成一次性接入命令'}
            </button>
          ) : (
            <div className="field">
              <label>
                在新设备的 {os === 'win' ? 'PowerShell' : 'Linux / WSL 终端'} 运行，已在线的电脑无需重复接入
              </label>
              <div className="code-bar">
                <code ref={code} style={{ userSelect: 'all' }}>
                  {activeCmd}
                </code>
                <button className="btn btn-sm" onClick={copy}>
                  复制
                </button>
              </div>
              <div style={{ fontSize: 11.5, color: 'var(--ink-3)', marginTop: 6 }}>
                两个系统共用同一个配对码，只能使用一次。请勿转发或截图。
              </div>
            </div>
          )}
        </div>
        <div className="dlg-foot">
          <button className="btn" onClick={onClose}>
            关闭
          </button>
        </div>
      </div>
    </div>
  );
}

export function NewTaskModal({
  employees,
  hosts,
  defaultEmpId,
  onClose,
  onCreated,
  onToast,
}: {
  employees: Employee[];
  hosts: RunnerNode[];
  defaultEmpId?: string;
  onClose: () => void;
  onCreated: (taskId: string) => void;
  onToast: (msg: string) => void;
}) {
  const [empId, setEmpId] = useState(defaultEmpId || employees[0]?.id || '');
  const [title, setTitle] = useState('');
  const [prompt, setPrompt] = useState('');
  const [busy, setBusy] = useState(false);

  const [catalog, setCatalog] = useState<Catalog>();
  const [plan, change] = useState<Plan>({ agent: '', host: '', skills: [], tools: [] });
  const current = employees.find((e) => e.id === empId);
  React.useEffect(() => {
    api
      .resources()
      .then(setCatalog)
      .catch((e) => onToast(e.message));
  }, []);
  React.useEffect(() => {
    if (catalog && current)
      change({
        agent:
          ['eino', 'readonly', ...catalog.agents].find((a) => allows(catalog, 'agent:' + a, empId)) || '',
        host: '',
        tools: [],
        skills: catalog.skills.filter((s) =>
          allows(
            catalog,
            'skill:' + s,
            empId,
            current.skills?.some((x) => x.name === s),
          ),
        ),
      });
  }, [empId, catalog]);
  const submit = async () => {
    setBusy(true);
    try {
      const emp = employees.find((e) => e.id === empId);
      const t = await api.createTask(
        empId,
        title.trim() || `${emp?.name || '数字员工'} · 业务任务`,
        prompt.trim(),
        plan,
      );
      onToast(t.status === 'failed' ? '任务执行失败，请查看错误记录' : `已提交任务 ${t.id}`);
      onCreated(t.id);
    } catch (e: any) {
      onToast(e?.message || '派发失败');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="scrim" onClick={onClose}>
      <div className="dialog" style={{ maxWidth: 630 }} onClick={(e) => e.stopPropagation()}>
        <div className="dlg-hdr">
          <h3>委派任务</h3>
          <button className="btn btn-ghost btn-sm" onClick={onClose}>
            ✕
          </button>
        </div>
        <div className="dlg-body">
          <div className="field">
            <label>指派工牌</label>
            <select className="select" value={empId} onChange={(e) => setEmpId(e.target.value)}>
              {employees.map((e) => (
                <option key={e.id} value={e.id}>
                  {e.badge} {e.name}
                </option>
              ))}
            </select>
          </div>
          <div className="field">
            {catalog && current && (
              <Picker c={catalog} emp={current} hosts={hosts} plan={plan} change={change} />
            )}
            <label>任务标题（可选）</label>
            <input
              className="input"
              value={title}
              placeholder="填写任务名称"
              onChange={(e) => setTitle(e.target.value)}
            />
          </div>
          <div className="field">
            <label>任务描述</label>
            <textarea
              className="textarea"
              rows={3}
              value={prompt}
              placeholder="描述你想让这位数字员工完成的工作…"
              onChange={(e) => setPrompt(e.target.value)}
            />
          </div>
        </div>
        <div className="dlg-foot">
          <button className="btn" onClick={onClose}>
            取消
          </button>
          <button
            className="btn btn-primary"
            disabled={busy || !plan.agent || (!!plan.host && !plan.tools.length) || !prompt.trim() || !empId}
            onClick={submit}
          >
            {busy ? '派发中…' : '派发'}
          </button>
        </div>
      </div>
    </div>
  );
}

export function CreateEmployeeModal({
  onClose,
  onCreated,
  onToast,
}: {
  onClose: () => void;
  onCreated: () => void;
  onToast: (msg: string) => void;
}) {
  const [name, setName] = useState('');
  const [category, setCategory] = useState('职能支持');
  const [duty, setDuty] = useState('');
  const [busy, setBusy] = useState(false);

  const submit = async () => {
    if (!name.trim() || !duty.trim()) {
      onToast('请填写岗位名称与职责设想');
      return;
    }
    setBusy(true);
    try {
      const e = await api.createEmployee({ name: name.trim(), category, duty: duty.trim() });
      onToast(`已颁发新工牌 ${e.badge} ${e.name}`);
      onCreated();
    } catch (ex: any) {
      onToast(ex?.message || '创建失败');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="scrim" onClick={onClose}>
      <div className="dialog" style={{ maxWidth: 460 }} onClick={(e) => e.stopPropagation()}>
        <div className="dlg-hdr">
          <h3>创建数字员工</h3>
          <button className="btn btn-ghost btn-sm" onClick={onClose}>
            ✕
          </button>
        </div>
        <div className="dlg-body">
          <div className="field">
            <label>岗位名称</label>
            <input
              className="input"
              value={name}
              placeholder="如：质检分析员"
              onChange={(e) => setName(e.target.value)}
            />
          </div>
          <div className="field">
            <label>所属分类</label>
            <select className="select" value={category} onChange={(e) => setCategory(e.target.value)}>
              <option>研发提效</option>
              <option>交付运维</option>
              <option>商务法务</option>
              <option>职能支持</option>
            </select>
          </div>
          <div className="field">
            <label>核心职责</label>
            <textarea className="textarea" rows={3} value={duty} onChange={(e) => setDuty(e.target.value)} />
          </div>
        </div>
        <div className="dlg-foot">
          <button className="btn" onClick={onClose}>
            取消
          </button>
          <button className="btn btn-primary" disabled={busy} onClick={submit}>
            {busy ? '颁发中…' : '颁发工牌'}
          </button>
        </div>
      </div>
    </div>
  );
}
