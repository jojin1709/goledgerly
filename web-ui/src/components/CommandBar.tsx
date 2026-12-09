import React, { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { Search, FileText, Users, Package, IndianRupee, BarChart3, Settings, X } from 'lucide-react';
import { api } from '../lib/api';
import type { ItemDetail, PartyWithBalance } from '../types/api';

interface CommandBarProps {
  open: boolean;
  onClose: () => void;
}

interface CommandEntry {
  id: string;
  label: string;
  sublabel?: string;
  to: string;
  icon: React.ReactNode;
}

const STATIC_COMMANDS: CommandEntry[] = [
  { id: 'new-sale', label: 'New Sales Invoice', to: '/billing?type=SALES', icon: <FileText className="h-4 w-4 text-[#047857]" /> },
  { id: 'new-purchase', label: 'New Purchase Bill', to: '/billing?type=PURCHASE', icon: <FileText className="h-4 w-4 text-[#2563EB]" /> },
  { id: 'nav-parties', label: 'Parties Directory (Add / Search)', to: '/parties', icon: <Users className="h-4 w-4" /> },
  { id: 'nav-items', label: 'Items & Stock (Add / Adjust)', to: '/items', icon: <Package className="h-4 w-4" /> },
  { id: 'nav-payments', label: 'Payments & Receipts', to: '/payments', icon: <IndianRupee className="h-4 w-4" /> },
  { id: 'nav-sales', label: 'Sales Invoices List', to: '/invoices/sales', icon: <FileText className="h-4 w-4" /> },
  { id: 'nav-purchases', label: 'Purchase Bills List', to: '/invoices/purchases', icon: <FileText className="h-4 w-4" /> },
  { id: 'nav-reports', label: 'Reports (GST, Party Ledger, Stock)', to: '/reports', icon: <BarChart3 className="h-4 w-4" /> },
  { id: 'nav-settings', label: 'Company & GST Settings', to: '/settings', icon: <Settings className="h-4 w-4" /> },
];

export const CommandBar: React.FC<CommandBarProps> = ({ open, onClose }) => {
  const navigate = useNavigate();
  const [query, setQuery] = useState('');
  const [parties, setParties] = useState<PartyWithBalance[]>([]);
  const [items, setItems] = useState<ItemDetail[]>([]);
  const [activeIdx, setActiveIdx] = useState(0);

  useEffect(() => {
    if (!open) {
      setQuery('');
      setParties([]);
      setItems([]);
      setActiveIdx(0);
      return;
    }
    const q = query.trim();
    if (!q) {
      setParties([]);
      setItems([]);
      return;
    }
    const timer = window.setTimeout(async () => {
      try {
        const [pRes, iRes] = await Promise.all([
          api.listParties({ q, page: 1, page_size: 5 }),
          api.listItems({ q, page: 1, page_size: 5 }),
        ]);
        setParties(pRes.items);
        setItems(iRes.items);
        setActiveIdx(0);
      } catch {
        // ignore search errors
      }
    }, 180);
    return () => window.clearTimeout(timer);
  }, [open, query]);

  if (!open) return null;

  const qLower = query.trim().toLowerCase();
  const navMatches = STATIC_COMMANDS.filter((c) =>
    !qLower ? true : c.label.toLowerCase().includes(qLower),
  );

  const dynamicEntries: CommandEntry[] = [
    ...parties.map((p) => ({
      id: `party-${p.id}`,
      label: p.name,
      sublabel: `Party · ${p.gstin || p.phone || p.state_code}`,
      to: '/parties',
      icon: <Users className="h-4 w-4 text-[#2563EB]" />,
    })),
    ...items.map((it) => ({
      id: `item-${it.id}`,
      label: it.name,
      sublabel: `Item · SKU ${it.sku} · Stock ${it.stock.base_qty} ${it.base_unit_name}`,
      to: '/items',
      icon: <Package className="h-4 w-4 text-[#047857]" />,
    })),
  ];

  const allEntries = [...navMatches, ...dynamicEntries];

  const handleKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'Escape') {
      e.preventDefault();
      onClose();
    } else if (e.key === 'ArrowDown') {
      e.preventDefault();
      setActiveIdx((i) => Math.min(allEntries.length - 1, i + 1));
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      setActiveIdx((i) => Math.max(0, i - 1));
    } else if (e.key === 'Enter' && allEntries[activeIdx]) {
      e.preventDefault();
      navigate(allEntries[activeIdx].to);
      onClose();
    }
  };

  return (
    <div className="no-print fixed inset-0 z-50 flex items-start justify-center bg-slate-900/40 p-4 pt-20">
      <div
        role="dialog"
        aria-modal="true"
        className="w-full max-w-lg overflow-hidden rounded-lg border border-[#E2E8F0] bg-white shadow-2xl"
      >
        <div className="flex items-center border-b border-[#E2E8F0] px-3 py-2.5">
          <Search className="mr-2 h-4 w-4 text-[#64748B]" />
          <input
            type="text"
            autoFocus
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            onKeyDown={handleKeyDown}
            placeholder="Jump to page or search parties & items (top 5 per resource)..."
            className="flex-1 text-sm text-[#0F172A] placeholder:text-[#64748B] focus:outline-none"
          />
          <button type="button" onClick={onClose} className="rounded p-1 text-[#64748B] hover:bg-slate-100">
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="max-h-80 overflow-y-auto py-1">
          {allEntries.length === 0 ? (
            <div className="px-4 py-6 text-center text-xs text-[#64748B]">
              No matching commands, parties, or items.
            </div>
          ) : (
            allEntries.map((entry, idx) => (
              <button
                key={entry.id}
                type="button"
                onClick={() => {
                  navigate(entry.to);
                  onClose();
                }}
                className={`flex w-full items-center gap-3 px-4 py-2 text-left text-sm ${
                  idx === activeIdx
                    ? 'bg-emerald-50 text-[#047857]'
                    : 'text-[#0F172A] hover:bg-slate-50'
                }`}
              >
                {entry.icon}
                <div className="min-w-0 flex-1">
                  <div className="truncate font-medium">{entry.label}</div>
                  {entry.sublabel && (
                    <div className="truncate text-[11px] text-[#64748B]">{entry.sublabel}</div>
                  )}
                </div>
              </button>
            ))
          )}
        </div>
      </div>
    </div>
  );
};
