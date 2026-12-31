import React, { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react';
import { ChevronLeft, ChevronRight, Search, X } from 'lucide-react';

/* ---------- ErrorBoundary：按路由 key 重挂载 ---------- */

type BoundaryProps = { resetKey?: string; onReset?: () => void; children: React.ReactNode };
type BoundaryState = { error: Error | null };

export class ErrorBoundary extends React.Component<BoundaryProps, BoundaryState> {
  state: BoundaryState = { error: null };

  static getDerivedStateFromError(error: Error): BoundaryState {
    return { error };
  }

  componentDidUpdate(prev: BoundaryProps) {
    if (prev.resetKey !== this.props.resetKey && this.state.error) this.setState({ error: null });
  }

  render() {
    if (!this.state.error) return this.props.children;
    return (
      <div className="blank">
        <b>这个页面出错了</b>
        <span>{this.state.error.message}</span>
        <button
          className="btn"
          onClick={() => {
            this.setState({ error: null });
            this.props.onReset?.();
          }}
        >
          重试
        </button>
      </div>
    );
  }
}

/* ---------- Toast：队列，替代单条 prop 下传 ---------- */

type ToastItem = { id: number; text: string };
type ToastApi = { push: (text: string) => void };

const ToastCtx = createContext<ToastApi>({ push: () => {} });

export function ToastProvider({ children }: { children: React.ReactNode }) {
  const [items, setItems] = useState<ToastItem[]>([]);
  const push = useCallback((text: string) => {
    const id = Date.now() + Math.random();
    setItems((prev) => [...prev, { id, text }]);
    window.setTimeout(() => setItems((prev) => prev.filter((x) => x.id !== id)), 2600);
  }, []);
  const api = useMemo(() => ({ push }), [push]);
  return (
    <ToastCtx.Provider value={api}>
      {children}
      <div className="toast-wrap" role="status" aria-live="polite">
        {items.map((t) => (
          <div key={t.id} className="toast">
            {t.text}
          </div>
        ))}
      </div>
    </ToastCtx.Provider>
  );
}

export const useToast = () => useContext(ToastCtx);

/* ---------- Esc 关闭 ---------- */

function useEscape(open: boolean, onClose: () => void) {
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [open, onClose]);
}

/* ---------- Modal / Drawer ---------- */

export function Modal({
  open,
  title,
  onClose,
  children,
  footer,
  width,
}: {
  open: boolean;
  title: React.ReactNode;
  onClose: () => void;
  children: React.ReactNode;
  footer?: React.ReactNode;
  width?: number;
}) {
  useEscape(open, onClose);
  if (!open) return null;
  return (
    <div
      className="modal-shade"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div
        className="modal-card"
        role="dialog"
        aria-modal="true"
        aria-label={typeof title === 'string' ? title : undefined}
        style={width ? { width: `min(${width}px, 95vw)` } : undefined}
      >
        <div className="modal-hd">
          <h2>{title}</h2>
          <button type="button" className="icon-btn" onClick={onClose} aria-label="关闭">
            <X size={16} />
          </button>
        </div>
        <div className="modal-bd">{children}</div>
        {footer && <div className="end8">{footer}</div>}
      </div>
    </div>
  );
}

export function Drawer({
  open,
  title,
  onClose,
  children,
  width,
}: {
  open: boolean;
  title: React.ReactNode;
  onClose: () => void;
  children: React.ReactNode;
  width?: number;
}) {
  useEscape(open, onClose);
  if (!open) return null;
  return (
    <>
      <div
        className="drawer-shade"
        onMouseDown={(e) => {
          if (e.target === e.currentTarget) onClose();
        }}
      />
      <aside className="drawer" role="dialog" aria-modal="true" style={width ? { width: `min(${width}px, 92vw)` } : undefined}>
        <div className="drawer-hd">
          <b>{title}</b>
          <button type="button" className="icon-btn" onClick={onClose} aria-label="关闭">
            <X size={16} />
          </button>
        </div>
        <div className="drawer-body">{children}</div>
      </aside>
    </>
  );
}

/* ---------- 状态 ---------- */

import type { Tone } from '../lib/ui';
export type { Tone };

export function Status({ tone = 'muted', children }: { tone?: Tone; children: React.ReactNode }) {
  return <span className={`pill s-${tone}`}>{children}</span>;
}

/* ---------- 切换条 / 页签 / 计数 chips ---------- */

type Option<T extends string> = { value: T; label: React.ReactNode; count?: number };

export function Seg<T extends string>({
  value,
  onChange,
  options,
}: {
  value: T;
  onChange: (v: T) => void;
  options: Option<T>[];
}) {
  return (
    <div className="seg8" role="tablist">
      {options.map((o) => (
        <button
          key={o.value}
          type="button"
          role="tab"
          aria-selected={value === o.value}
          className={value === o.value ? 'chosen' : undefined}
          onClick={() => onChange(o.value)}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}

export function Tabs<T extends string>({
  value,
  onChange,
  options,
}: {
  value: T;
  onChange: (v: T) => void;
  options: Option<T>[];
}) {
  return (
    <div className="tab8" role="tablist">
      {options.map((o) => (
        <button
          key={o.value}
          type="button"
          role="tab"
          aria-selected={value === o.value}
          className={value === o.value ? 'on' : undefined}
          onClick={() => onChange(o.value)}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}

export function Chips<T extends string>({
  value,
  onChange,
  options,
}: {
  value: T;
  onChange: (v: T) => void;
  options: Option<T>[];
}) {
  return (
    <div className="chips8">
      {options.map((o) => (
        <button key={o.value} type="button" className={value === o.value ? 'on' : undefined} onClick={() => onChange(o.value)}>
          {o.label}
          {o.count !== undefined && <span>{o.count}</span>}
        </button>
      ))}
    </div>
  );
}

/* ---------- 开关 ---------- */

export function Switch({
  checked,
  onChange,
  label,
  warn,
  disabled,
}: {
  checked: boolean;
  onChange: (next: boolean) => void;
  label: string;
  warn?: boolean;
  disabled?: boolean;
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      disabled={disabled}
      className={`sw8${checked ? ' on' : ''}${warn ? ' warn' : ''}`}
      onClick={() => {
        if (!disabled) onChange(!checked);
      }}
    >
      <i />
    </button>
  );
}

export function SwitchRow({
  label,
  hint,
  children,
}: {
  label: React.ReactNode;
  hint?: React.ReactNode;
  children: React.ReactNode;
}) {
  return (
    <div className="switch-row">
      <div>
        <b>{label}</b>
        {hint && <div className="switch-hint">{hint}</div>}
      </div>
      {children}
    </div>
  );
}

/* ---------- 表格 / 分页 / 搜索 / 空态 / KPI ---------- */

export type Column<T> = {
  key: string;
  header: React.ReactNode;
  width?: string;
  align?: 'left' | 'right';
  sort?: (a: T, b: T) => number;
  render: (row: T) => React.ReactNode;
};

export function DataTable<T>({
  rows,
  columns,
  rowKey,
  onRowClick,
  empty,
}: {
  rows: T[];
  columns: Column<T>[];
  rowKey: (row: T) => string;
  onRowClick?: (row: T) => void;
  empty?: React.ReactNode;
}) {
  const [sortKey, setSortKey] = useState<string | null>(null);
  const [asc, setAsc] = useState(true);

  const sorted = useMemo(() => {
    const col = columns.find((c) => c.key === sortKey);
    if (!col?.sort) return rows;
    const copy = [...rows].sort(col.sort);
    return asc ? copy : copy.reverse();
  }, [rows, columns, sortKey, asc]);

  if (rows.length === 0) return <>{empty ?? <Empty />}</>;

  return (
    <div className="table-wrap">
      <table className="gtable dt">
        <thead>
          <tr>
            {columns.map((c) => (
              <th
                key={c.key}
                className={c.sort ? 'th-sort' : undefined}
                style={{ width: c.width, textAlign: c.align }}
                onClick={
                  c.sort
                    ? () => {
                        if (sortKey === c.key) setAsc(!asc);
                        else {
                          setSortKey(c.key);
                          setAsc(true);
                        }
                      }
                    : undefined
                }
              >
                {c.header}
                {c.sort && sortKey === c.key ? (asc ? ' ↑' : ' ↓') : null}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {sorted.map((r) => (
            <tr
              key={rowKey(r)}
              className={onRowClick ? 'click-row' : undefined}
              onClick={onRowClick ? () => onRowClick(r) : undefined}
            >
              {columns.map((c) => (
                <td key={c.key} style={{ textAlign: c.align }}>
                  {c.render(r)}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

export function Pager({
  page,
  pageSize,
  total,
  onPage,
}: {
  page: number;
  pageSize: number;
  total: number;
  onPage: (next: number) => void;
}) {
  const pages = Math.max(1, Math.ceil(total / pageSize));
  return (
    <div className="pager">
      <span>
        共 {total} 条 · 第 {page} / {pages} 页
      </span>
      <button type="button" className="icon-btn" disabled={page <= 1} onClick={() => onPage(page - 1)} aria-label="上一页">
        <ChevronLeft size={15} />
      </button>
      <button type="button" className="icon-btn" disabled={page >= pages} onClick={() => onPage(page + 1)} aria-label="下一页">
        <ChevronRight size={15} />
      </button>
    </div>
  );
}

export function SearchBox({
  value,
  onChange,
  placeholder,
  autoFocus,
}: {
  value: string;
  onChange: (next: string) => void;
  placeholder?: string;
  autoFocus?: boolean;
}) {
  return (
    <label className="query">
      <Search size={14} />
      <input value={value} onChange={(e) => onChange(e.target.value)} placeholder={placeholder} autoFocus={autoFocus} />
      {value && (
        <button type="button" className="icon-btn" onClick={() => onChange('')} aria-label="清空">
          <X size={13} />
        </button>
      )}
    </label>
  );
}

export function Empty({
  title = '暂无数据',
  hint,
  action,
}: {
  title?: React.ReactNode;
  hint?: React.ReactNode;
  action?: React.ReactNode;
}) {
  return (
    <div className="blank">
      <b>{title}</b>
      {hint && <span>{hint}</span>}
      {action}
    </div>
  );
}

export function KpiGrid({ items }: { items: { label: string; value: React.ReactNode }[] }) {
  return (
    <div className="kpi-grid">
      {items.map((i) => (
        <div className="kpi-card" key={i.label}>
          <span>{i.label}</span>
          <strong>{i.value}</strong>
        </div>
      ))}
    </div>
  );
}
