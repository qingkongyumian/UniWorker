import { useState } from 'react';
import { Members } from './Collaboration';
import { RolesView } from './RolesView';
import { Seg } from '../components/ui';

export function MembersRoles({
  self,
  admin,
  toast,
}: {
  self: string;
  admin: boolean;
  toast: (v: string) => void;
}) {
  const [tab, setTab] = useState<'members' | 'roles'>('members');
  return (
    <>
      <div className="work-tabs" style={{ marginBottom: 12 }}>
        <Seg
          value={tab}
          onChange={setTab}
          options={[
            { value: 'members', label: '成员' },
            { value: 'roles', label: '角色' },
          ]}
        />
      </div>
      {tab === 'members' ? <Members self={self} toast={toast} /> : <RolesView admin={admin} toast={toast} />}
    </>
  );
}
