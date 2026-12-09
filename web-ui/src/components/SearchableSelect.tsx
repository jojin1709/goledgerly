import React, { useEffect, useRef, useState } from 'react';
import { ChevronDown, Search } from 'lucide-react';

export interface SelectOption<T> {
  value: number | string;
  label: string;
  sublabel?: string;
  data: T;
}

interface SearchableSelectProps<T> {
  options: SelectOption<T>[];
  value: number | string | null;
  placeholder?: string;
  searchPlaceholder?: string;
  inputRef?: React.RefObject<HTMLInputElement>;
  onSearchChange?: (q: string) => void;
  onSelect: (option: SelectOption<T>) => void;
  disabled?: boolean;
}

export function SearchableSelect<T>({
  options,
  value,
  placeholder = 'Select...',
  searchPlaceholder = 'Type to search...',
  inputRef,
  onSearchChange,
  onSelect,
  disabled = false,
}: SearchableSelectProps<T>) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState('');
  const [activeIdx, setActiveIdx] = useState(0);
  const containerRef = useRef<HTMLDivElement>(null);

  const selected = options.find((o) => o.value === value) ?? null;

  const filtered = onSearchChange
    ? options
    : options.filter((o) => {
        const q = query.trim().toLowerCase();
        if (!q) return true;
        return (
          o.label.toLowerCase().includes(q) ||
          (o.sublabel?.toLowerCase().includes(q) ?? false)
        );
      });

  useEffect(() => {
    const handler = (e: MouseEvent) => {
      if (containerRef.current && !containerRef.current.contains(e.target as Node)) {
        setOpen(false);
      }
    };
    document.addEventListener('mousedown', handler);
    return () => document.removeEventListener('mousedown', handler);
  }, []);

  const handleKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (!open && (e.key === 'ArrowDown' || e.key === 'Enter')) {
      setOpen(true);
      return;
    }
    if (!open) return;

    if (e.key === 'ArrowDown') {
      e.preventDefault();
      setActiveIdx((i) => Math.min(filtered.length - 1, i + 1));
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      setActiveIdx((i) => Math.max(0, i - 1));
    } else if (e.key === 'Enter') {
      if (filtered[activeIdx]) {
        e.preventDefault();
        onSelect(filtered[activeIdx]);
        setOpen(false);
        setQuery('');
      }
    } else if (e.key === 'Escape') {
      setOpen(false);
    }
  };

  return (
    <div ref={containerRef} className="relative">
      <div className="relative flex items-center">
        <Search className="pointer-events-none absolute left-2.5 h-3.5 w-3.5 text-[#64748B]" />
        <input
          ref={inputRef}
          type="text"
          disabled={disabled}
          value={open ? query : selected ? selected.label : query}
          placeholder={selected ? selected.label : placeholder}
          onFocus={() => {
            setOpen(true);
            setActiveIdx(0);
          }}
          onChange={(e) => {
            const v = e.target.value;
            setQuery(v);
            setOpen(true);
            setActiveIdx(0);
            onSearchChange?.(v);
          }}
          onKeyDown={handleKeyDown}
          className="w-full rounded-md border border-[#E2E8F0] bg-white py-1.5 pl-8 pr-7 text-sm text-[#0F172A] placeholder:text-[#64748B] focus:border-[#047857] focus:outline-none focus:ring-1 focus:ring-[#047857] disabled:bg-slate-50"
        />
        <ChevronDown className="pointer-events-none absolute right-2.5 h-3.5 w-3.5 text-[#64748B]" />
      </div>

      {open && (
        <div className="absolute left-0 right-0 z-30 mt-1 max-h-60 overflow-auto rounded-md border border-[#E2E8F0] bg-white py-1 shadow-lg">
          {filtered.length === 0 ? (
            <div className="px-3 py-2 text-xs text-[#64748B]">
              {searchPlaceholder} — no matches
            </div>
          ) : (
            filtered.map((opt, idx) => (
              <button
                key={opt.value}
                type="button"
                onMouseDown={(e) => {
                  e.preventDefault();
                  onSelect(opt);
                  setOpen(false);
                  setQuery('');
                }}
                className={`flex w-full flex-col px-3 py-1.5 text-left text-sm ${
                  idx === activeIdx
                    ? 'bg-emerald-50 text-[#047857]'
                    : 'text-[#0F172A] hover:bg-slate-50'
                }`}
              >
                <span className="font-medium">{opt.label}</span>
                {opt.sublabel && (
                  <span className="font-mono-tabular text-[11px] text-[#64748B]">
                    {opt.sublabel}
                  </span>
                )}
              </button>
            ))
          )}
        </div>
      )}
    </div>
  );
}
