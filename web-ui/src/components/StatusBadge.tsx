import React from 'react';

interface StatusBadgeProps {
  status: string;
}

const STYLES: Record<string, string> = {
  draft: 'bg-slate-100 text-slate-700 border-slate-300',
  finalized: 'bg-emerald-50 text-emerald-800 border-emerald-200',
  cancelled: 'bg-rose-50 text-rose-700 border-rose-200',
  paid: 'bg-emerald-50 text-emerald-800 border-emerald-200',
  partially_paid: 'bg-amber-50 text-amber-800 border-amber-200',
  unpaid: 'bg-slate-100 text-slate-700 border-slate-300',
  healthy: 'bg-emerald-50 text-emerald-800 border-emerald-200',
  low_stock: 'bg-amber-50 text-amber-800 border-amber-200',
  customer: 'bg-blue-50 text-blue-700 border-blue-200',
  supplier: 'bg-indigo-50 text-indigo-700 border-indigo-200',
  both: 'bg-teal-50 text-teal-800 border-teal-200',
};

export const StatusBadge: React.FC<StatusBadgeProps> = ({ status }) => {
  const key = status.toLowerCase();
  const cls = STYLES[key] ?? 'bg-slate-100 text-slate-700 border-slate-200';
  const label = key.replace(/_/g, ' ').toUpperCase();
  return (
    <span
      className={`inline-flex items-center rounded border px-2 py-0.5 text-[11px] font-medium tracking-wide ${cls}`}
    >
      {label}
    </span>
  );
};
