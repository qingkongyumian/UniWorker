import { useCallback, useEffect, useState } from 'react';
import { Copy, Plus } from 'lucide-react';
import { api } from '../lib/api';
import type { FactoryMember, RbacMenus, Role } from '../lib/types';
import { Drawer, Empty, Seg, Status } from '../components/ui';

const LEVELS: [string, string][] = [
  ['none', '不可见'],
  ['read', '只读'],
  ['edit', '可编辑'],
];

const SCOPES: [string, string][] = [
  ['all', '全部数据'],
  ['dept', '本部门'],
  ['own', '仅本人'],
  ['projects', '指定项目'],
];

function emptyRole(): Role {
  return {
    id: '',
    code: '',
    name: '',
    desc: '',
    builtin: false,
    dataScope: 'all',
    menus: {},
    projects: [],
    archivedAt: '',
    createdAt: '',
    updatedAt: '',
  };
}

export function RolesView({ admin, toast }: { admin: boolean; toast: (v: string) => void }) {
  const [roles, setRoles] = useState<Role[]>([]);
  const [menus, setMenus] = useState<RbacMenus | null>(null);
  const [users, setUsers] = useState<FactoryMember[]>([]);
  const [projects, setProjects] = useState<{ id: string; title: string }[]>([]);
  const [memberRoles, setMemberRoles] = useState<Record<string, string[]>>({});
  const [draft, setDraft] = useState<Role | null>(null);
  const [busy, setBusy] = useState('');

  const load = useCallback(async () => {
    try {
      const [roleRes, menuRes, userRes, workRes] = await Promise.all([
        api.roles(),
        api.rbacMenus(),
        api.listUsers(),
        api.work(),
      ]);
      setRoles(roleRes.roles || []);
      setMenus(menuRes);
      setUsers(userRes || []);
      setProjects((workRes.items || []).filter((w) => w.kind === 'project').map((w) => ({ id: w.id, title: w.title })));
      const next: Record<string, string[]> = {};
      for (const u of userRes || []) {
        const r = await api.userRoles(u.userId);
        next[u.userId] = (r.roles || []).map((x) => x.id);
      }
      setMemberRoles(next);
    } catch (e: any) {
      toast(e.message);
    }
  }, [toast]);

  useEffect(() => {
    void load();
  }, [load]);

  async function save() {
    if (!draft) return;
    setBusy('save');
    try {
      await api.saveRole(draft);
      toast(`已保存角色「${draft.name}」`);
      setDraft(null);
      await load();
    } catch (e: any) {
      toast(e.message);
    } finally {
      setBusy('');
    }
  }

  async function copy(r: Role) {
    setBusy('copy');
    try {
      const next: Role = { ...r, id: '', code: `${r.code}-COPY`, name: `${r.name} 副本`, builtin: false, archivedAt: '' };
      await api.saveRole(next);
      toast('已复制为新角色，可继续调整');
      await load();
    } catch (e: any) {
      toast(e.message);
    } finally {
      setBusy('');
    }
  }

  async function toggleArchive(r: Role) {
    setBusy(r.id);
    try {
      if (r.archivedAt) await api.restoreRole(r.id);
      else await api.archiveRole(r.id);
      await load();
    } catch (e: any) {
      toast(e.message);
    } finally {
      setBusy('');
    }
  }

  async function saveMemberRoles(userId: string) {
    setBusy(userId);
    try {
      await api.setUserRoles(userId, memberRoles[userId] || []);
      toast('已保存成员角色');
    } catch (e: any) {
      toast(e.message);
    } finally {
      setBusy('');
    }
  }

  const scopeLabel = (s: string) => SCOPES.find(([k]) => k === s)?.[1] || s;

  return (
    <div className="roles-page">
      <div className="roles-head">
        <span className="roles-hint">
          菜单权限与数据范围在服务端叠加在既有角色之上；只有开启 UNIWORKER_RBAC_ENFORCE 后才会真正生效。
        </span>
        {admin && (
          <button className="btn btn-violet btn-sm" onClick={() => setDraft(emptyRole())}>
            <Plus size={12} /> 新建角色
          </button>
        )}
      </div>

      {roles.length === 0 ? (
        <Empty title="还没有角色" />
      ) : (
        <div className="roles-list">
          {roles.map((r) => (
            <div key={r.id} className={`roles-card${r.archivedAt ? ' archived' : ''}`}>
              <div className="roles-card-hd">
                <b>{r.name}</b>
                <code className="mono">{r.code}</code>
                {r.builtin && <Status tone="muted">内置</Status>}
                {r.archivedAt && <Status tone="wait">已归档</Status>}
                <Status tone={r.dataScope === 'all' ? 'ok' : 'active'}>{scopeLabel(r.dataScope)}</Status>
              </div>
              {r.desc && <p className="roles-desc">{r.desc}</p>}
              {admin && (
                <div className="roles-card-ft">
                  <button className="btn btn-sm" onClick={() => setDraft({ ...r, menus: { ...r.menus }, projects: [...(r.projects || [])] })}>
                    {r.builtin ? '查看' : '编辑'}
                  </button>
                  <button className="btn btn-sm" disabled={busy === 'copy'} onClick={() => copy(r)}>
                    <Copy size={12} /> 复制
                  </button>
                  {!r.builtin && (
                    <button className="btn btn-sm" disabled={busy === r.id} onClick={() => toggleArchive(r)}>
                      {r.archivedAt ? '恢复' : '归档'}
                    </button>
                  )}
                </div>
              )}
            </div>
          ))}
        </div>
      )}

      <div className="roles-section">
        <h3>成员与角色</h3>
        {users.length === 0 ? (
          <Empty title="还没有成员" />
        ) : (
          <div className="roles-members">
            {users.map((u) => (
              <div key={u.userId} className="roles-member">
                <div className="roles-member-id">
                  <b>{u.displayName || u.username}</b>
                  <code className="mono">{u.username}</code>
                </div>
                <div className="roles-member-roles">
                  {roles
                    .filter((r) => !r.archivedAt)
                    .map((r) => {
                      const on = (memberRoles[u.userId] || []).includes(r.id);
                      return (
                        <button
                          key={r.id}
                          className={`roles-chip${on ? ' on' : ''}`}
                          disabled={!admin}
                          onClick={() => {
                            const cur = memberRoles[u.userId] || [];
                            const next = on ? cur.filter((x) => x !== r.id) : [...cur, r.id];
                            setMemberRoles({ ...memberRoles, [u.userId]: next });
                          }}
                        >
                          {r.name}
                        </button>
                      );
                    })}
                </div>
                {admin && (
                  <button className="btn btn-sm" disabled={busy === u.userId} onClick={() => saveMemberRoles(u.userId)}>
                    保存
                  </button>
                )}
              </div>
            ))}
          </div>
        )}
      </div>

      <Drawer open={!!draft} title={draft ? (draft.id ? `角色 · ${draft.name}` : '新建角色') : ''} onClose={() => setDraft(null)} width={620}>
        {draft && menus && (
          <>
            <div className="roles-form">
              <label>
                名称
                <input className="input" value={draft.name} readOnly={draft.builtin} onChange={(e) => setDraft({ ...draft, name: e.target.value })} />
              </label>
              <label>
                编号
                <input className="input" value={draft.code} readOnly={draft.builtin} onChange={(e) => setDraft({ ...draft, code: e.target.value })} placeholder="AUDIT-01" />
              </label>
              <label>
                说明
                <input className="input" value={draft.desc} readOnly={draft.builtin} onChange={(e) => setDraft({ ...draft, desc: e.target.value })} />
              </label>
            </div>

            <div className="roles-section">
              <h3>数据范围</h3>
              <Seg
                value={draft.dataScope}
                onChange={(v) => setDraft({ ...draft, dataScope: v })}
                options={SCOPES.map(([value, label]) => ({ value, label }))}
              />
              {draft.dataScope === 'projects' && (
                <div className="roles-projects">
                  {projects.length === 0 ? (
                    <span className="roles-hint">还没有项目可指定</span>
                  ) : (
                    projects.map((p) => {
                      const on = (draft.projects || []).includes(p.id);
                      return (
                        <button
                          key={p.id}
                          className={`roles-chip${on ? ' on' : ''}`}
                          onClick={() =>
                            setDraft({
                              ...draft,
                              projects: on ? draft.projects.filter((x) => x !== p.id) : [...(draft.projects || []), p.id],
                            })
                          }
                        >
                          {p.title || p.id}
                        </button>
                      );
                    })
                  )}
                </div>
              )}
            </div>

            <div className="roles-section">
              <h3>菜单权限</h3>
              {menus.groups.map((g) => (
                <div key={g.title} className="roles-group">
                  <b>{g.title}</b>
                  {g.items.map((it) => (
                    <div key={it.key} className="roles-menu-row">
                      <span>{it.label}</span>
                      <Seg
                        value={draft.menus[it.key] || 'none'}
                        onChange={(v) => setDraft({ ...draft, menus: { ...draft.menus, [it.key]: v } })}
                        options={LEVELS.map(([value, label]) => ({ value, label }))}
                      />
                    </div>
                  ))}
                </div>
              ))}
            </div>

            {!draft.builtin && (
              <button className="btn btn-violet" disabled={busy === 'save' || !draft.name || !draft.code} onClick={save}>
                保存角色
              </button>
            )}
          </>
        )}
      </Drawer>
    </div>
  );
}
