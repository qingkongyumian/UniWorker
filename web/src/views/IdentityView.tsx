import { useEffect, useState } from 'react';
import { Copy, Fingerprint } from 'lucide-react';
import { api } from '../lib/api';
import type { DuplicateGroup, IdentityResolution, IdentityRule } from '../lib/types';
import { DataTable, Empty, SearchBox, Status, type Column } from '../components/ui';

const NAME_LABEL: Record<string, string> = { free: '可重名', warn: '可重名·需 handle 区分', unique: '不可重名' };
const TYPE_LABEL: Record<string, string> = {
  host: '电脑',
  employee: '数字员工',
  agent: 'Agent',
  mcp: 'MCP 服务',
  tool: 'MCP 工具',
  skill: '技能',
  project: '项目',
  task: '任务',
  run: '执行记录',
  plan: '定时计划',
  channel: '消息机器人',
  provider: '模型厂商',
  member: '成员',
  rule: '脱敏规则',
};
const VIA_LABEL: Record<string, string> = { uid: 'uid', id: 'ID 定位符', path: '路径定位符', code: '编号', alias: '已退役的 handle' };

export function IdentityView({ toast }: { toast: (v: string) => void }) {
  const [loc, setLoc] = useState('');
  const [res, setRes] = useState<IdentityResolution | null>(null);
  const [msg, setMsg] = useState('');
  const [busy, setBusy] = useState(false);
  const [rules, setRules] = useState<IdentityRule[]>([]);
  const [groups, setGroups] = useState<DuplicateGroup[]>([]);

  useEffect(() => {
    api
      .identityRules()
      .then((v) => setRules(v.rules || []))
      .catch((e: any) => toast(e.message));
    api
      .identityDuplicates()
      .then((v) => setGroups(v.groups || []))
      .catch((e: any) => toast(e.message));
  }, [toast]);

  async function resolve() {
    const term = loc.trim();
    if (!term) return;
    setBusy(true);
    setMsg('');
    setRes(null);
    try {
      setRes(await api.resolveIdentity(term));
    } catch (e: any) {
      setMsg(e.message);
    } finally {
      setBusy(false);
    }
  }

  async function copy(text: string, label: string) {
    try {
      await navigator.clipboard.writeText(text);
      toast(`已复制${label}`);
    } catch {
      toast('复制失败，请手动选择');
    }
  }

  const ruleColumns: Column<IdentityRule>[] = [
    { key: 'type', header: '资源', render: (r) => TYPE_LABEL[r.type] || r.type },
    { key: 'code', header: '编号前缀', render: (r) => (r.codePrefix ? <code className="mono">{r.codePrefix}-</code> : '—') },
    { key: 'parent', header: 'handle 唯一范围', render: (r) => (r.parent ? TYPE_LABEL[r.parent] || r.parent : '工作区') },
    {
      key: 'name',
      header: '展示名',
      render: (r) => (
        <Status tone={r.name === 'unique' ? 'danger' : r.name === 'warn' ? 'wait' : 'muted'}>{NAME_LABEL[r.name] || r.name}</Status>
      ),
    },
    { key: 'ver', header: '版本', render: (r) => (r.versioned ? '带版本，发布后不可变' : '—') },
  ];

  return (
    <div className="scroll">
      <div className="wrap identity-page">
        <div className="idv-laws">
          <div>
            <b>引用只存 uid</b>
            <span>授权、审计、外键只存 uid；改名、换电脑、归档都不会断引用。</span>
          </div>
          <div>
            <b>名字只用来显示</b>
            <span>重名时靠 handle + 作用域区分，不靠运气。</span>
          </div>
          <div>
            <b>标识永不复用</b>
            <span>删除或归档后 uid 与编号不回收，旧链接解析到「已删除」而不是指向别的资源。</span>
          </div>
        </div>

        <div className="idv-resolver">
          <div className="idv-resolver-hd">
            <Fingerprint size={15} />
            <b>定位符解析器</b>
            <span>支持 uid、uw:&lt;工作区&gt;:&lt;类型&gt;:&lt;uid&gt;、uw://… 路径与短码</span>
          </div>
          <div className="idv-resolver-row">
            <SearchBox value={loc} onChange={setLoc} placeholder="粘贴 uid、定位符或编号，例如 SE-001" />
            <button className="btn btn-violet" disabled={busy || !loc.trim()} onClick={resolve}>
              {busy ? '解析中…' : '解析'}
            </button>
          </div>
          {msg && <p className="idv-msg">{msg}</p>}
          {res && (
            <div className="idv-card">
              <div className="idv-card-hd">
                <b>{TYPE_LABEL[res.type] || res.type}</b>
                <Status tone={res.retired ? 'wait' : 'ok'}>{VIA_LABEL[res.via] || res.via}</Status>
                {res.retired && <span className="idv-retired">这个 handle 已退役，资源本身仍然有效</span>}
              </div>
              <div className="idv-kv">
                <span>uid</span>
                <code className="mono">{res.uid}</code>
                <span>编号</span>
                <code className="mono">{res.code || '—'}</code>
                <span>handle</span>
                <code className="mono">{res.handle || '—'}</code>
                <span>作用域</span>
                <code className="mono">{res.scope || '工作区'}</code>
                <span>ID 定位符</span>
                <span className="idv-loc">
                  <code className="mono">{res.idForm}</code>
                  <button className="btn btn-sm" onClick={() => copy(res.idForm, 'ID 定位符')}>
                    <Copy size={12} /> 复制
                  </button>
                </span>
                <span>路径定位符</span>
                <span className="idv-loc">
                  <code className="mono">{res.pathForm}</code>
                  <button className="btn btn-sm" onClick={() => copy(res.pathForm, '路径定位符')}>
                    <Copy size={12} /> 复制
                  </button>
                </span>
              </div>
              <small>授权、审计、外键存 ID 定位符；路径定位符给人读，改名后会变。</small>
            </div>
          )}
        </div>

        <div className="idv-section">
          <h3>命名规则</h3>
          <DataTable rows={rules} columns={ruleColumns} rowKey={(r) => r.type} empty={<Empty title="暂无规则" />} />
        </div>

        <div className="idv-section">
          <h3>重名体检 · {groups.length}</h3>
          {groups.length === 0 ? (
            <Empty title="没有需要处理的重名" hint="可重名的资源即使同名也会用 handle 区分" />
          ) : (
            <div className="idv-dups">
              {groups.map((g) => (
                <div key={`${g.type}:${g.scope}:${g.name}`} className="idv-dup">
                  <div className="idv-dup-hd">
                    <b>{g.name}</b>
                    <span>{TYPE_LABEL[g.type] || g.type}</span>
                    <Status tone={g.level === 'block' ? 'danger' : 'wait'}>
                      {g.level === 'block' ? '违规：作用域内不允许重名' : '需用 handle 区分'}
                    </Status>
                  </div>
                  <div className="idv-dup-members">
                    {g.members.map((m) => (
                      <code key={m} className="mono idv-member">
                        {m}
                      </code>
                    ))}
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
