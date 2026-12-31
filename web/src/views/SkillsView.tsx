import { useCallback, useEffect, useMemo, useState } from 'react';
import { Archive, BookOpen, RotateCcw, Upload } from 'lucide-react';
import { api } from '../lib/api';
import { MarkdownBody } from '../components/MarkdownBody';
import { Drawer, Empty, Modal, SearchBox, Seg, Status } from '../components/ui';

type Source = 'all' | 'builtin' | 'import';

export function SkillsView({ admin, toast }: { admin: boolean; toast: (v: string) => void }) {
  const [skills, setSkills] = useState<string[]>([]);
  const [archived, setArchived] = useState<string[]>([]);
  const [q, setQ] = useState('');
  const [source, setSource] = useState<Source>('all');
  const [showArchived, setShowArchived] = useState(false);
  const [reading, setReading] = useState('');
  const [body, setBody] = useState('');
  const [loading, setLoading] = useState(false);
  const [importOpen, setImportOpen] = useState(false);
  const [impName, setImpName] = useState('');
  const [impBody, setImpBody] = useState('');
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    try {
      const cat = await api.resources();
      setSkills(cat.skills || []);
      if (admin) setArchived((await api.archivedProfiles('skill')).names || []);
    } catch (e: any) {
      toast(e.message);
    }
  }, [admin, toast]);

  useEffect(() => {
    void load();
  }, [load]);

  const isImport = (name: string) => name.startsWith('import:');
  const label = (name: string) => (isImport(name) ? name.slice('import:'.length) : name);

  const cards = useMemo(() => {
    const names = [...skills, ...(showArchived ? archived : [])];
    const kw = q.trim().toLowerCase();
    return names
      .filter((n) => {
        if (source === 'builtin' && isImport(n)) return false;
        if (source === 'import' && !isImport(n)) return false;
        return !kw || n.toLowerCase().includes(kw);
      })
      .map((name) => ({ name, imported: isImport(name), isArchived: archived.includes(name) }));
  }, [skills, archived, showArchived, source, q]);

  async function read(name: string) {
    setReading(name);
    setBody('');
    if (!isImport(name)) return;
    setLoading(true);
    try {
      setBody((await api.profile('skill', name)).body);
    } catch (e: any) {
      toast(e.message);
    } finally {
      setLoading(false);
    }
  }

  async function toggleArchive(name: string, isArchived: boolean) {
    setBusy(true);
    try {
      if (isArchived) await api.restoreProfile('skill', name);
      else await api.archiveProfile('skill', name);
      toast(isArchived ? `已恢复「${label(name)}」` : `已归档「${label(name)}」，不再可授权`);
      await load();
    } catch (e: any) {
      toast(e.message);
    } finally {
      setBusy(false);
    }
  }

  async function submitImport() {
    setBusy(true);
    try {
      const r = await api.importProfile({ kind: 'skill', name: impName.trim(), body: impBody });
      toast(`已导入「${r.name}」，默认未授权`);
      setImportOpen(false);
      setImpName('');
      setImpBody('');
      await load();
    } catch (e: any) {
      toast(e.message);
    } finally {
      setBusy(false);
    }
  }

  async function pickFile(f: File) {
    try {
      setImpBody((await api.preview(f)).body);
    } catch (e: any) {
      toast(e.message);
    }
  }

  return (
    <div className="scroll">
      <div className="wrap skills-page">
        <div className="skills-toolbar">
          <SearchBox value={q} onChange={setQ} placeholder="搜索技能名称" />
          <Seg
            value={source}
            onChange={setSource}
            options={[
              { value: 'all', label: '全部' },
              { value: 'builtin', label: '内置' },
              { value: 'import', label: '导入' },
            ]}
          />
          {admin && (
            <label className="skills-archived">
              <input type="checkbox" checked={showArchived} onChange={(e) => setShowArchived(e.target.checked)} />
              显示已归档
            </label>
          )}
          {admin && (
            <button className="btn btn-violet btn-sm" onClick={() => setImportOpen(true)}>
              <Upload size={13} /> 导入技能
            </button>
          )}
        </div>

        {cards.length === 0 ? (
          <Empty title="没有匹配的技能" hint={admin ? '可以导入一个 SKILL.md' : undefined} />
        ) : (
          <div className="skill-grid">
            {cards.map((c) => (
              <div key={c.name} className={`skill-card${c.isArchived ? ' archived' : ''}`}>
                <div className="skill-card-hd">
                  <b>{label(c.name)}</b>
                  <Status tone={c.imported ? 'review' : 'muted'}>{c.imported ? '导入' : '内置'}</Status>
                </div>
                <code className="mono skill-handle">{c.name}</code>
                {c.isArchived && <Status tone="wait">已归档</Status>}
                <div className="skill-card-ft">
                  <button className="btn btn-sm" onClick={() => read(c.name)}>
                    <BookOpen size={12} /> 阅读
                  </button>
                  {admin && c.imported && (
                    <button className="btn btn-sm" disabled={busy} onClick={() => toggleArchive(c.name, c.isArchived)}>
                      {c.isArchived ? (
                        <>
                          <RotateCcw size={12} /> 恢复
                        </>
                      ) : (
                        <>
                          <Archive size={12} /> 归档
                        </>
                      )}
                    </button>
                  )}
                </div>
              </div>
            ))}
          </div>
        )}

        <Drawer open={!!reading} title={reading ? label(reading) : ''} onClose={() => setReading('')} width={620}>
          {reading && !isImport(reading) ? (
            <Empty title="内置技能" hint="正文在服务端 skills/ 目录，后端暂无读取接口" />
          ) : loading ? (
            <div className="blank">正在读取…</div>
          ) : body ? (
            <MarkdownBody text={body} />
          ) : (
            <Empty title="暂无正文" />
          )}
        </Drawer>

        <Modal
          open={importOpen}
          title="导入技能"
          onClose={() => setImportOpen(false)}
          footer={
            <>
              <button className="btn" onClick={() => setImportOpen(false)}>
                取消
              </button>
              <button className="btn btn-violet" disabled={busy || !impName.trim() || !impBody.trim()} onClick={submitImport}>
                导入
              </button>
            </>
          }
        >
          <label>
            标识（1–48 位小写英文、数字、横线或下划线）
            <input className="input" value={impName} onChange={(e) => setImpName(e.target.value)} placeholder="schema-grounding" />
          </label>
          <label>
            正文（SKILL.md，1–4000 字）
            <textarea
              className="textarea"
              rows={10}
              value={impBody}
              onChange={(e) => setImpBody(e.target.value)}
              placeholder="# 技能名称&#10;用途与调用方式…"
            />
          </label>
          <label>
            或从文件读取
            <input type="file" accept=".md,.zip,text/markdown" onChange={(e) => e.target.files?.[0] && pickFile(e.target.files[0])} />
          </label>
          <p className="skills-hint">导入后名称会加 import: 前缀，默认未授权，需要在「资源全景」里授权。</p>
        </Modal>
      </div>
    </div>
  );
}
