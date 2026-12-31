import { useState } from 'react';
import type { Work, Employee } from '../lib/types';
import { api } from '../lib/api';
function download(data: object, name: string) {
  const blob = new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' });
  if (blob.size > 1800000) throw Error('导出内容超过 1.8 MB，请拆分项目');
  const link = document.createElement('a');
  link.href = URL.createObjectURL(blob);
  link.download = name + '.json';
  link.click();
  setTimeout(() => URL.revokeObjectURL(link.href), 30000);
}
type Props = {
  v: Work;
  items: Work[];
  employees: Employee[];
  toast: (s: string) => void;
  updated: (id: string) => void;
};
export function Transfers({ v, items, employees, toast, updated }: Props) {
  const [busy, lock] = useState(false);
  if (!['project', 'squad'].includes(v.kind) || v.archived) return null;
  const squad = v.kind === 'squad';
  function exportFile() {
    try {
      if (squad) {
        download(
          {
            format: 'uw-squad-v1',
            title: v.title,
            body: v.body,
            steps: v.steps?.map((id) => ({ id, name: employees.find((e) => e.id === id)?.name })) || [],
          },
          'squad',
        );
        return;
      }
      const children = items.filter(
        (x) => x.project === v.id && !x.archived && ['issue', 'doc'].includes(x.kind),
      );
      if (!children.length || children.length > 100) throw Error('一次可导出 1 至 100 条在用议题和文档');
      const ids = new Set(children.map((x) => x.id));
      const records = children.map((x) => {
        if ([x.parent, x.source, x.blocker, x.duplicate].some((id) => id && !ids.has(id)))
          throw Error('存在已归档的关联项，请恢复后导出');
        const {
          id,
          kind,
          title,
          body,
          folder,
          labels,
          fields,
          start,
          due,
          priority,
          state,
          parent,
          blocker,
          source,
          duplicate,
        } = x;
        return {
          id,
          kind,
          title,
          body,
          folder,
          labels,
          fields,
          start,
          due,
          priority,
          state,
          parent,
          blocker,
          source,
          duplicate,
        };
      });
      download({ format: 'uw-project-v1', items: records }, 'project');
    } catch (e: any) {
      toast(e.message);
    }
  }
  async function read(f: File) {
    lock(true);
    try {
      if (f.size > 1800000) throw Error('文件超过 1.8 MB');
      const data = JSON.parse(await f.text());
      if (squad) {
        if (data.format !== 'uw-squad-v1' || !Array.isArray(data.steps) || data.steps.length > 30)
          throw Error('请导入有效的小队文件');
        const steps = data.steps.map((x: { id: string; name: string }) => {
          const emp = employees.find((e) => e.id === x.id && e.name === x.name);
          if (!emp) throw Error('员工不可用或身份不匹配，请先核实成员');
          return emp.id;
        });
        if (!confirm('新建小队「' + data.title + '」，共 ' + steps.length + ' 个步骤。不会自动运行。'))
          return;
        const [item] = await api.changeWork({
          action: 'save',
          item: { kind: 'squad', title: data.title, body: data.body, steps },
        });
        updated(item.id);
      } else {
        if (data.format !== 'uw-project-v1' || !Array.isArray(data.items)) throw Error('请选择项目导出文件');
        if (
          !confirm(
            '向「' +
              v.title +
              '」新增 ' +
              data.items.length +
              ' 项。内容将按目标项目权限共享，原成员和执行记录不会复制。',
          )
        )
          return;
        await api.changeWork({ action: 'import', item: { id: v.id, version: v.version }, items: data.items });
        updated(v.id);
      }
      toast('导入完成');
    } catch (e: any) {
      toast(e.message);
    } finally {
      lock(false);
    }
  }
  return (
    <details>
      <summary>{squad ? '小队' : '项目'}导入与导出</summary>
      <p>
        {squad
          ? '导出岗位顺序，导入时创建新小队并重新检查成员。'
          : '复制在用议题、文档和关联，不包含成员、评论、附件、运行记录或权限。请在分享前检查正文。'}
      </p>
      <button className="btn" onClick={exportFile}>
        导出 JSON
      </button>
      <input
        type="file"
        disabled={busy}
        accept=".json"
        onChange={(e) => {
          const file = e.target.files?.[0];
          e.target.value = '';
          if (file) void read(file);
        }}
      />
    </details>
  );
}
