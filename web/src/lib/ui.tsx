import React from 'react';

export const CAT_THEME: Record<string, { tint: string; bg: string; deep: string }> = {
  研发提效: { tint: '#0d9488', bg: '#e6f6f4', deep: '#0c3b4c' },
  交付运维: { tint: '#2563eb', bg: '#e8f0fe', deep: '#173264' },
  商务法务: { tint: '#c26d18', bg: '#fdf2e6', deep: '#5e3410' },
  职能支持: { tint: '#6d4fc4', bg: '#f1edfd', deep: '#352269' },
};

export const PLAT_META: Record<string, { name: string; color: string; short: string; appLabel: string; secLabel: string; docs: string }> = {
  feishu: { name: '飞书', color: '#0089ff', short: '飞', appLabel: 'App ID', secLabel: 'App Secret', docs: 'open.feishu.cn' },
  dingtalk: { name: '钉钉', color: '#1677ff', short: '钉', appLabel: 'Client ID (AppKey)', secLabel: 'Client Secret', docs: 'open.dingtalk.com' },
  wecom: { name: '企业微信', color: '#07c160', short: '企', appLabel: 'Bot ID', secLabel: 'Secret', docs: 'work.weixin.qq.com' },
};

export function RoleIcon({ name }: { name: string }) {
  const map: Record<string, React.ReactNode> = {
    sql: <><ellipse cx="12" cy="5.5" rx="7.5" ry="2.8" /><path d="M4.5 5.5v13c0 1.55 3.36 2.8 7.5 2.8s7.5-1.25 7.5-2.8v-13M4.5 12c0 1.55 3.36 2.8 7.5 2.8s7.5-1.25 7.5-2.8" /></>,
    cfg: <><path d="M4 7h10M18 7h2M4 12h4M12 12h8M4 17h12" /><circle cx="16" cy="7" r="2" /><circle cx="10" cy="12" r="2" /><circle cx="18" cy="17" r="2" /></>,
    qa: <path d="M9 3h6M10 3v5.5L5.2 18a2 2 0 0 0 1.8 2.9h10a2 2 0 0 0 1.8-2.9L14 8.5V3" />,
    flow: <><rect x="3" y="4" width="6" height="5" rx="1.2" /><rect x="15" y="4" width="6" height="5" rx="1.2" /><rect x="9" y="15" width="6" height="5" rx="1.2" /><path d="M9 6.5h6M12 6.5v8.5" /></>,
    ops: <><path d="M12 3l6 6-8.5 8.5L4 19l1.5-5.5L14 5" /><path d="M15 6l3 3" /></>,
    mon: <path d="M3 12h4l2.5-6 5 12 2.5-6H21" />,
    news: <><rect x="4" y="4" width="16" height="16" rx="2" /><path d="M8 9h8M8 13h8M8 17h5" /></>,
    book: <><path d="M5 4h11a2 2 0 0 1 2 2v14H7a2 2 0 0 1-2-2V4z" /><path d="M9 9h5" /></>,
    law: <path d="M12 4v16M7 8h10M5 13l2-5 2 5a2 2 0 0 1-4 0zm10 0l2-5 2 5a2 2 0 0 1-4 0z" />,
    bell: <path d="M18 16v-5a6 6 0 1 0-12 0v5l-2 2h16l-2-2zM10 20a2 2 0 0 0 4 0" />,
    clk: <><circle cx="12" cy="12" r="8" /><path d="M12 7.5V12l3 2" /></>,
    mask: <><path d="M12 3l7 3.5v5.5c0 4.5-3 7.5-7 9-4-1.5-7-4.5-7-9V6.5L12 3z" /><path d="M9.5 12l1.8 1.8 3.2-3.6" /></>,
    bill: <><rect x="4" y="4" width="16" height="16" rx="2" /><path d="M8 9h8M8 13h5M8 17h3" /></>,
    hr: <path d="M12 12a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7zM5 20c1.4-3.2 4-4.5 7-4.5s5.6 1.3 7 4.5" />,
    spark: <path d="M12 3l2.2 5.8L20 11l-5.8 2.2L12 19l-2.2-5.8L4 11l5.8-2.2L12 3z" />,
  };
  const key = map[name] ? name : 'sql';
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6">
      {map[key]}
    </svg>
  );
}

export type Tone = 'review' | 'ok' | 'active' | 'danger' | 'wait' | 'muted';

export function taskStatusMeta(s: string): { l: string; tone: Tone; c: string } {
  if (s === 'done') return { l: '已完成', tone: 'ok', c: '#0e785e' };
  if (s === 'waiting_input') return { l: '待回复', tone: 'wait', c: '#9c5813' };
  if (s === 'waiting_approval') return { l: '待审批', tone: 'danger', c: '#b04135' };
  if (s === 'in_progress') return { l: '执行中', tone: 'active', c: '#2369ac' };
  if (s === 'cancelled') return { l: '已取消', tone: 'muted', c: '#5d6475' };
  if (s === 'blocked' || s === 'failed') return { l: s === 'blocked' ? '已阻塞' : '失败', tone: 'danger', c: '#b04135' };
  return { l: '待处理', tone: 'muted', c: '#5d6475' };
}

export const LockSvg = () => (
  <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
    <rect x="5" y="11" width="14" height="10" rx="2" /><path d="M8 11V7a4 4 0 0 1 8 0v4" />
  </svg>
);

export const EditSvg = () => (
  <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
    <path d="M12 20h9M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4L16.5 3.5z" />
  </svg>
);

export const CheckSvg = () => (
  <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.4">
    <path d="M20 6L9 17l-5-5" />
  </svg>
);
