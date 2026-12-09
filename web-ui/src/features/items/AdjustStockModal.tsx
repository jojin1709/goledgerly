import React, { useEffect, useState } from 'react';
import { Loader2, X } from 'lucide-react';
import { api, ApiError } from '../../lib/api';
import { ErrorBanner } from '../../components/Feedback';
import type { ItemDetail } from '../../types/api';

interface AdjustStockModalProps {
  item: ItemDetail | null;
  onClose: () => void;
  onAdjusted: (updated: ItemDetail) => void;
}

export const AdjustStockModal: React.FC<AdjustStockModalProps> = ({
  item,
  onClose,
  onAdjusted,
}) => {
  const [adjType, setAdjType] = useState<'IN' | 'OUT'>('IN');
  const [unitName, setUnitName] = useState('');
  const [quantity, setQuantity] = useState('1');
  const [reason, setReason] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!item) return;
    setAdjType('IN');
    setUnitName(item.base_unit_name);
    setQuantity('1');
    setReason('');
    setError('');
  }, [item]);

  if (!item) return null;

  const availableUnits = [
    { name: item.base_unit_name, factor: 1 },
    ...item.units.map((u) => ({ name: u.unit_name, factor: u.conversion_factor })),
  ];

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    const qty = Number(quantity);
    if (!Number.isInteger(qty) || qty <= 0) {
      setError('Quantity must be a positive integer.');
      return;
    }
    if (!reason.trim()) {
      setError('Adjustment reason is required.');
      return;
    }

    setBusy(true);
    try {
      const updated = await api.adjustStock(item.id, {
        adjustment_type: adjType,
        unit_name: unitName,
        quantity: qty,
        reason: reason.trim(),
        timestamp: new Date().toISOString(),
      });
      onAdjusted(updated);
      onClose();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Stock adjustment failed');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/40 p-4">
      <div
        role="dialog"
        aria-modal="true"
        className="w-full max-w-md rounded-lg border border-[#E2E8F0] bg-white p-5 shadow-xl"
      >
        <div className="flex items-center justify-between border-b border-[#E2E8F0] pb-3">
          <div>
            <h2 className="text-base font-semibold text-[#0F172A]">Adjust Stock</h2>
            <p className="text-xs text-[#64748B]">
              {item.name} (Current: <span className="font-mono-tabular">{item.stock.base_qty} {item.base_unit_name}</span>)
            </p>
          </div>
          <button type="button" onClick={onClose} className="rounded p-1 text-[#64748B] hover:bg-slate-100">
            <X className="h-4 w-4" />
          </button>
        </div>

        <form onSubmit={handleSubmit} className="mt-4 space-y-3.5">
          {error && <ErrorBanner message={error} onDismiss={() => setError('')} />}

          <div className="grid grid-cols-3 gap-3">
            <div>
              <label className="block text-xs font-medium text-[#0F172A]">Type *</label>
              <select
                value={adjType}
                onChange={(e) => setAdjType(e.target.value as 'IN' | 'OUT')}
                className="mt-1 w-full rounded-md border border-[#E2E8F0] bg-white px-2.5 py-1.5 text-sm"
              >
                <option value="IN">Increase (IN)</option>
                <option value="OUT">Decrease (OUT)</option>
              </select>
            </div>
            <div>
              <label className="block text-xs font-medium text-[#0F172A]">Unit *</label>
              <select
                value={unitName}
                onChange={(e) => setUnitName(e.target.value)}
                className="font-mono-tabular mt-1 w-full rounded-md border border-[#E2E8F0] bg-white px-2.5 py-1.5 text-sm"
              >
                {availableUnits.map((u) => (
                  <option key={u.name} value={u.name}>
                    {u.name} (×{u.factor})
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label className="block text-xs font-medium text-[#0F172A]">Quantity *</label>
              <input
                type="number"
                min={1}
                required
                value={quantity}
                onChange={(e) => setQuantity(e.target.value)}
                className="font-mono-tabular mt-1 w-full rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm"
              />
            </div>
          </div>

          <div>
            <label className="block text-xs font-medium text-[#0F172A]">Reason *</label>
            <input
              type="text"
              required
              autoFocus
              value={reason}
              onChange={(e) => setReason(e.target.value)}
              placeholder="e.g., Damaged in transit, Physical count reconciliation"
              className="mt-1 w-full rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm"
            />
          </div>

          <div className="flex justify-end gap-2 border-t border-[#E2E8F0] pt-3">
            <button
              type="button"
              onClick={onClose}
              className="rounded-md border border-[#E2E8F0] px-3.5 py-1.5 text-sm font-medium text-[#0F172A]"
            >
              Cancel
            </button>
            <button
              type="submit"
              disabled={busy}
              className="inline-flex items-center gap-1.5 rounded-md bg-[#047857] px-4 py-1.5 text-sm font-medium text-white hover:bg-emerald-800 disabled:opacity-50"
            >
              {busy && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
              Record Adjustment
            </button>
          </div>
        </form>
      </div>
    </div>
  );
};
