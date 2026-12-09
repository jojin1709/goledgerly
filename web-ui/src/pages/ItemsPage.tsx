import React, { useCallback, useEffect, useState } from 'react';
import { Plus, Search, Pencil, SlidersHorizontal, History, X } from 'lucide-react';
import { api, ApiError } from '../lib/api';
import { formatGSTBPS } from '../lib/money';
import { Currency } from '../components/Currency';
import { StatusBadge } from '../components/StatusBadge';
import { Pagination } from '../components/Pagination';
import { EmptyState, ErrorBanner, LoadingState } from '../components/Feedback';
import { useToast } from '../components/Toast';
import { ItemFormModal } from '../features/items/ItemFormModal';
import { AdjustStockModal } from '../features/items/AdjustStockModal';
import type { ItemDetail } from '../types/api';

export const ItemsPage: React.FC = () => {
  const { notify } = useToast();
  const [items, setItems] = useState<ItemDetail[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const pageSize = 20;
  const [query, setQuery] = useState('');
  const [lowStockOnly, setLowStockOnly] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<ItemDetail | null>(null);
  const [adjustTarget, setAdjustTarget] = useState<ItemDetail | null>(null);
  const [historyItem, setHistoryItem] = useState<ItemDetail | null>(null);

  const loadItems = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await api.listItems({
        q: query.trim() || undefined,
        low_stock: lowStockOnly || undefined,
        page,
        page_size: pageSize,
      });
      setItems(res.items);
      setTotal(res.total);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to load items');
    } finally {
      setLoading(false);
    }
  }, [query, lowStockOnly, page]);

  useEffect(() => {
    void loadItems();
  }, [loadItems]);

  const openHistory = async (id: number) => {
    try {
      const detail = await api.getItem(id);
      setHistoryItem(detail);
    } catch (err) {
      notify('error', err instanceof ApiError ? err.message : 'Failed to load stock history');
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold text-[#0F172A]">Items & Stock</h1>
          <p className="text-xs text-[#64748B]">
            Multi-unit electrical & hardware catalog with immutable stock ledger.
          </p>
        </div>
        <button
          type="button"
          onClick={() => {
            setEditing(null);
            setFormOpen(true);
          }}
          className="inline-flex items-center gap-1.5 rounded-md bg-[#047857] px-3.5 py-2 text-sm font-medium text-white hover:bg-emerald-800"
        >
          <Plus className="h-4 w-4" />
          Add Item
        </button>
      </div>

      {/* Filters */}
      <div className="flex flex-wrap items-center gap-3 rounded-lg border border-[#E2E8F0] bg-white p-3">
        <div className="relative min-w-[240px] flex-1">
          <Search className="pointer-events-none absolute left-2.5 top-2.5 h-4 w-4 text-[#64748B]" />
          <input
            type="text"
            value={query}
            onChange={(e) => {
              setQuery(e.target.value);
              setPage(1);
            }}
            placeholder="Search by item name, SKU, barcode, or HSN..."
            className="w-full rounded-md border border-[#E2E8F0] py-1.5 pl-8 pr-3 text-sm focus:border-[#047857] focus:outline-none"
          />
        </div>
        <label className="inline-flex cursor-pointer items-center gap-2 text-sm text-[#0F172A]">
          <input
            type="checkbox"
            checked={lowStockOnly}
            onChange={(e) => {
              setLowStockOnly(e.target.checked);
              setPage(1);
            }}
            className="h-4 w-4 rounded border-[#E2E8F0] text-[#047857]"
          />
          <span>Low stock only</span>
        </label>
      </div>

      {error && <ErrorBanner message={error} onRetry={loadItems} />}

      {loading ? (
        <LoadingState message="Loading items..." />
      ) : items.length === 0 ? (
        <EmptyState
          title="No items found"
          description="Add products with base and alternate units to start billing."
        />
      ) : (
        <div className="overflow-hidden rounded-lg border border-[#E2E8F0] bg-white">
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="border-b border-[#E2E8F0] bg-[#F8FAFC] text-xs font-medium text-[#64748B]">
                <tr>
                  <th className="px-4 py-2.5">Item / SKU</th>
                  <th className="px-4 py-2.5">HSN / GST</th>
                  <th className="px-4 py-2.5">Units</th>
                  <th className="px-4 py-2.5 text-right">Purchase / Sale</th>
                  <th className="px-4 py-2.5 text-right">Available Stock</th>
                  <th className="px-4 py-2.5 text-right">Actions</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#E2E8F0]">
                {items.map((it) => {
                  const isLow = it.stock.base_qty <= it.reorder_level_base_qty;
                  return (
                    <tr key={it.id} className="hover:bg-slate-50">
                      <td className="px-4 py-2.5">
                        <div className="font-medium text-[#0F172A]">{it.name}</div>
                        <div className="font-mono-tabular text-[11px] text-[#64748B]">
                          SKU: {it.sku}
                          {it.barcode ? ` · ${it.barcode}` : ''}
                          {it.category ? ` · ${it.category}` : ''}
                        </div>
                      </td>
                      <td className="font-mono-tabular px-4 py-2.5 text-xs">
                        <div>{it.hsn_code || '—'}</div>
                        <div className="text-[#64748B]">{formatGSTBPS(it.gst_rate_bps)}</div>
                      </td>
                      <td className="font-mono-tabular px-4 py-2.5 text-xs">
                        <div>Base: {it.base_unit_name}</div>
                        {it.units[0] && (
                          <div className="text-[#64748B]">
                            1 {it.units[0].unit_name} = {it.units[0].conversion_factor} {it.base_unit_name}
                          </div>
                        )}
                      </td>
                      <td className="px-4 py-2.5 text-right text-xs">
                        <div>
                          <span className="text-[#64748B]">S:</span>{' '}
                          <Currency paise={it.sale_price_paise} className="font-medium" />
                        </div>
                        <div className="text-[#64748B]">
                          P: <Currency paise={it.purchase_price_paise} />
                        </div>
                      </td>
                      <td className="px-4 py-2.5 text-right">
                        <div className="font-mono-tabular font-medium text-[#0F172A]">
                          {it.stock.base_qty} {it.base_unit_name}
                        </div>
                        {it.stock.alt_unit_name && (
                          <div className="font-mono-tabular text-[11px] text-[#64748B]">
                            {it.stock.alt_whole_units} {it.stock.alt_unit_name}
                            {it.stock.alt_remainder_base ? ` + ${it.stock.alt_remainder_base} ${it.base_unit_name}` : ''}
                          </div>
                        )}
                        {isLow && (
                          <div className="mt-0.5">
                            <StatusBadge status="low_stock" />
                          </div>
                        )}
                      </td>
                      <td className="px-4 py-2.5 text-right">
                        <div className="inline-flex items-center gap-1">
                          <button
                            type="button"
                            onClick={() => void openHistory(it.id)}
                            title="Stock movement history"
                            className="rounded p-1.5 text-[#64748B] hover:bg-slate-100 hover:text-[#2563EB]"
                          >
                            <History className="h-4 w-4" />
                          </button>
                          <button
                            type="button"
                            onClick={() => setAdjustTarget(it)}
                            title="Adjust stock"
                            className="rounded p-1.5 text-[#64748B] hover:bg-slate-100 hover:text-[#047857]"
                          >
                            <SlidersHorizontal className="h-4 w-4" />
                          </button>
                          <button
                            type="button"
                            onClick={() => {
                              setEditing(it);
                              setFormOpen(true);
                            }}
                            title="Edit item"
                            className="rounded p-1.5 text-[#64748B] hover:bg-slate-100 hover:text-[#0F172A]"
                          >
                            <Pencil className="h-4 w-4" />
                          </button>
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
          <Pagination page={page} pageSize={pageSize} total={total} onPageChange={setPage} />
        </div>
      )}

      {/* Stock Movement History Modal */}
      {historyItem && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/40 p-4">
          <div className="w-full max-w-2xl rounded-lg border border-[#E2E8F0] bg-white p-5 shadow-xl">
            <div className="flex items-center justify-between border-b border-[#E2E8F0] pb-3">
              <div>
                <h2 className="text-base font-semibold text-[#0F172A]">
                  Stock Movements — {historyItem.name}
                </h2>
                <p className="font-mono-tabular text-xs text-[#64748B]">
                  Current Balance: {historyItem.stock.base_qty} {historyItem.base_unit_name}
                </p>
              </div>
              <button
                type="button"
                onClick={() => setHistoryItem(null)}
                className="rounded p-1 text-[#64748B] hover:bg-slate-100"
              >
                <X className="h-4 w-4" />
              </button>
            </div>
            <div className="mt-3 max-h-80 overflow-y-auto">
              {!historyItem.recent_movements?.length ? (
                <p className="py-6 text-center text-xs text-[#64748B]">No stock movements yet.</p>
              ) : (
                <table className="w-full text-left text-xs">
                  <thead className="border-b border-[#E2E8F0] text-[#64748B]">
                    <tr>
                      <th className="py-2">Type</th>
                      <th className="py-2 text-right">Delta ({historyItem.base_unit_name})</th>
                      <th className="py-2">Notes</th>
                      <th className="py-2 text-right">Date</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-[#E2E8F0]">
                    {historyItem.recent_movements.map((m) => (
                      <tr key={m.id}>
                        <td className="py-2 font-medium uppercase">{m.movement_type}</td>
                        <td
                          className={`font-mono-tabular py-2 text-right font-semibold ${
                            m.quantity_delta > 0 ? 'text-[#047857]' : 'text-rose-600'
                          }`}
                        >
                          {m.quantity_delta > 0 ? `+${m.quantity_delta}` : m.quantity_delta}
                        </td>
                        <td className="py-2 text-[#64748B]">{m.notes || m.reference_type || '—'}</td>
                        <td className="font-mono-tabular py-2 text-right text-[#64748B]">
                          {m.created_at.slice(0, 10)}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
            </div>
          </div>
        </div>
      )}

      <ItemFormModal
        open={formOpen}
        editing={editing}
        onClose={() => setFormOpen(false)}
        onSaved={() => {
          notify('success', editing ? 'Item updated' : 'Item created');
          void loadItems();
        }}
      />

      <AdjustStockModal
        item={adjustTarget}
        onClose={() => setAdjustTarget(null)}
        onAdjusted={() => {
          notify('success', 'Stock adjustment recorded');
          void loadItems();
        }}
      />
    </div>
  );
};
