import React, { useEffect, useState } from 'react';
import { Loader2, X } from 'lucide-react';
import { api, ApiError } from '../../lib/api';
import { paiseToInputString, parseRupeesToPaise } from '../../lib/money';
import { ErrorBanner } from '../../components/Feedback';
import type { ItemDetail } from '../../types/api';

interface ItemFormModalProps {
  open: boolean;
  editing?: ItemDetail | null;
  onClose: () => void;
  onSaved: (item: ItemDetail) => void;
}

const GST_SLABS = [0, 500, 1200, 1800, 2800];

export const ItemFormModal: React.FC<ItemFormModalProps> = ({
  open,
  editing,
  onClose,
  onSaved,
}) => {
  const [sku, setSku] = useState('');
  const [barcode, setBarcode] = useState('');
  const [name, setName] = useState('');
  const [category, setCategory] = useState('');
  const [hsnCode, setHsnCode] = useState('');
  const [baseUnit, setBaseUnit] = useState('PCS');
  const [altUnit, setAltUnit] = useState('');
  const [convFactor, setConvFactor] = useState('');
  const [purchasePrice, setPurchasePrice] = useState('0.00');
  const [salePrice, setSalePrice] = useState('0.00');
  const [mrp, setMrp] = useState('0.00');
  const [gstRateBPS, setGstRateBPS] = useState(1800);
  const [reorderLevel, setReorderLevel] = useState('0');
  const [openingStock, setOpeningStock] = useState('0');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!open) return;
    setError('');
    if (editing) {
      setSku(editing.sku);
      setBarcode(editing.barcode ?? '');
      setName(editing.name);
      setCategory(editing.category ?? '');
      setHsnCode(editing.hsn_code ?? '');
      setBaseUnit(editing.base_unit_name);
      const u0 = editing.units[0];
      setAltUnit(u0 ? u0.unit_name : '');
      setConvFactor(u0 ? String(u0.conversion_factor) : '');
      setPurchasePrice(paiseToInputString(editing.purchase_price_paise));
      setSalePrice(paiseToInputString(editing.sale_price_paise));
      setMrp(paiseToInputString(editing.mrp_paise));
      setGstRateBPS(editing.gst_rate_bps);
      setReorderLevel(String(editing.reorder_level_base_qty));
      setOpeningStock(String(editing.stock.base_qty));
    } else {
      setSku('');
      setBarcode('');
      setName('');
      setCategory('');
      setHsnCode('');
      setBaseUnit('PCS');
      setAltUnit('');
      setConvFactor('');
      setPurchasePrice('0.00');
      setSalePrice('0.00');
      setMrp('0.00');
      setGstRateBPS(1800);
      setReorderLevel('0');
      setOpeningStock('0');
    }
  }, [open, editing]);

  if (!open) return null;

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');

    if (!sku.trim() || !name.trim() || !baseUnit.trim()) {
      setError('SKU, Name, and Base Unit are required.');
      return;
    }

    const pPrice = parseRupeesToPaise(purchasePrice);
    const sPrice = parseRupeesToPaise(salePrice);
    const mrpRes = parseRupeesToPaise(mrp);
    if (!pPrice.ok || !sPrice.ok || !mrpRes.ok) {
      setError('Enter valid non-negative prices (up to 2 decimals).');
      return;
    }

    const factor = altUnit.trim() ? Number(convFactor) : 0;
    if (altUnit.trim() && (!Number.isInteger(factor) || factor <= 0)) {
      setError('Conversion factor must be a positive integer.');
      return;
    }

    const reorder = Number(reorderLevel);
    if (!Number.isInteger(reorder) || reorder < 0) {
      setError('Low-stock threshold must be a non-negative integer.');
      return;
    }

    setBusy(true);
    try {
      let saved: ItemDetail;
      if (editing) {
        saved = await api.updateItem(editing.id, {
          sku: sku.trim(),
          barcode: barcode.trim(),
          name: name.trim(),
          category: category.trim(),
          hsn_code: hsnCode.trim(),
          base_unit_name: baseUnit.trim().toUpperCase(),
          alt_unit_name: altUnit.trim().toUpperCase(),
          conversion_factor: factor,
          purchase_price_paise: pPrice.paise,
          sale_price_paise: sPrice.paise,
          mrp_paise: mrpRes.paise,
          gst_rate_bps: gstRateBPS,
          reorder_level_base_qty: reorder,
          is_active: editing.is_active,
        });
      } else {
        const opening = Number(openingStock);
        if (!Number.isInteger(opening) || opening < 0) {
          setError('Opening stock must be a non-negative integer.');
          setBusy(false);
          return;
        }
        saved = await api.createItem({
          sku: sku.trim(),
          barcode: barcode.trim(),
          name: name.trim(),
          category: category.trim(),
          hsn_code: hsnCode.trim(),
          base_unit_name: baseUnit.trim().toUpperCase(),
          alt_unit_name: altUnit.trim().toUpperCase(),
          conversion_factor: factor,
          purchase_price_paise: pPrice.paise,
          sale_price_paise: sPrice.paise,
          mrp_paise: mrpRes.paise,
          gst_rate_bps: gstRateBPS,
          reorder_level_base_qty: reorder,
          opening_stock_base_qty: opening,
        });
      }
      onSaved(saved);
      onClose();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to save item');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/40 p-4">
      <div
        role="dialog"
        aria-modal="true"
        className="w-full max-w-xl rounded-lg border border-[#E2E8F0] bg-white p-5 shadow-xl"
      >
        <div className="flex items-center justify-between border-b border-[#E2E8F0] pb-3">
          <h2 className="text-base font-semibold text-[#0F172A]">
            {editing ? 'Edit Item' : 'Add Item'}
          </h2>
          <button type="button" onClick={onClose} className="rounded p-1 text-[#64748B] hover:bg-slate-100">
            <X className="h-4 w-4" />
          </button>
        </div>

        <form onSubmit={handleSubmit} className="mt-4 space-y-3">
          {error && <ErrorBanner message={error} onDismiss={() => setError('')} />}

          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="block text-xs font-medium text-[#0F172A]">SKU *</label>
              <input
                type="text"
                required
                autoFocus
                value={sku}
                onChange={(e) => setSku(e.target.value)}
                className="font-mono-tabular mt-1 w-full rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm focus:border-[#047857] focus:outline-none"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-[#0F172A]">Barcode</label>
              <input
                type="text"
                value={barcode}
                onChange={(e) => setBarcode(e.target.value)}
                className="font-mono-tabular mt-1 w-full rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm focus:border-[#047857] focus:outline-none"
              />
            </div>
          </div>

          <div>
            <label className="block text-xs font-medium text-[#0F172A]">Product Name *</label>
            <input
              type="text"
              required
              value={name}
              onChange={(e) => setName(e.target.value)}
              className="mt-1 w-full rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm focus:border-[#047857] focus:outline-none"
            />
          </div>

          <div className="grid grid-cols-3 gap-3">
            <div>
              <label className="block text-xs font-medium text-[#0F172A]">Category</label>
              <input
                type="text"
                value={category}
                onChange={(e) => setCategory(e.target.value)}
                placeholder="Switchgear"
                className="mt-1 w-full rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm focus:border-[#047857] focus:outline-none"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-[#0F172A]">HSN Code</label>
              <input
                type="text"
                value={hsnCode}
                onChange={(e) => setHsnCode(e.target.value)}
                placeholder="8536"
                className="font-mono-tabular mt-1 w-full rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm focus:border-[#047857] focus:outline-none"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-[#0F172A]">GST Rate</label>
              <select
                value={gstRateBPS}
                onChange={(e) => setGstRateBPS(Number(e.target.value))}
                className="font-mono-tabular mt-1 w-full rounded-md border border-[#E2E8F0] bg-white px-2.5 py-1.5 text-sm focus:border-[#047857] focus:outline-none"
              >
                {GST_SLABS.map((bps) => (
                  <option key={bps} value={bps}>
                    {bps / 100}%
                  </option>
                ))}
              </select>
            </div>
          </div>

          <div className="grid grid-cols-3 gap-3">
            <div>
              <label className="block text-xs font-medium text-[#0F172A]">Base Unit *</label>
              <input
                type="text"
                required
                value={baseUnit}
                onChange={(e) => setBaseUnit(e.target.value.toUpperCase())}
                placeholder="PCS / MTR / KG"
                className="font-mono-tabular mt-1 w-full rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm uppercase focus:border-[#047857] focus:outline-none"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-[#0F172A]">Alternate Unit</label>
              <input
                type="text"
                value={altUnit}
                onChange={(e) => setAltUnit(e.target.value.toUpperCase())}
                placeholder="BOX / PACK"
                className="font-mono-tabular mt-1 w-full rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm uppercase focus:border-[#047857] focus:outline-none"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-[#0F172A]">Conversion Factor</label>
              <input
                type="number"
                min={1}
                disabled={!altUnit.trim()}
                value={convFactor}
                onChange={(e) => setConvFactor(e.target.value)}
                placeholder="e.g. 12"
                className="font-mono-tabular mt-1 w-full rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm disabled:bg-slate-50"
              />
            </div>
          </div>

          <div className="grid grid-cols-3 gap-3">
            <div>
              <label className="block text-xs font-medium text-[#0F172A]">Purchase Price (₹)</label>
              <input
                type="text"
                value={purchasePrice}
                onChange={(e) => setPurchasePrice(e.target.value)}
                className="font-mono-tabular mt-1 w-full rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm focus:border-[#047857] focus:outline-none"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-[#0F172A]">Selling Price (₹)</label>
              <input
                type="text"
                value={salePrice}
                onChange={(e) => setSalePrice(e.target.value)}
                className="font-mono-tabular mt-1 w-full rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm focus:border-[#047857] focus:outline-none"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-[#0F172A]">MRP (₹)</label>
              <input
                type="text"
                value={mrp}
                onChange={(e) => setMrp(e.target.value)}
                className="font-mono-tabular mt-1 w-full rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm focus:border-[#047857] focus:outline-none"
              />
            </div>
          </div>

          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="block text-xs font-medium text-[#0F172A]">Low-Stock Threshold (Base)</label>
              <input
                type="number"
                min={0}
                value={reorderLevel}
                onChange={(e) => setReorderLevel(e.target.value)}
                className="font-mono-tabular mt-1 w-full rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm focus:border-[#047857] focus:outline-none"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-[#0F172A]">
                Opening Stock (Base) {editing && <span className="text-[10px] text-[#64748B]">(Use Adjust Stock)</span>}
              </label>
              <input
                type="number"
                min={0}
                disabled={Boolean(editing)}
                value={openingStock}
                onChange={(e) => setOpeningStock(e.target.value)}
                className="font-mono-tabular mt-1 w-full rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm disabled:bg-slate-50"
              />
            </div>
          </div>

          <div className="flex justify-end gap-2 border-t border-[#E2E8F0] pt-3">
            <button
              type="button"
              onClick={onClose}
              className="rounded-md border border-[#E2E8F0] px-3.5 py-1.5 text-sm font-medium text-[#0F172A] hover:bg-slate-50"
            >
              Cancel
            </button>
            <button
              type="submit"
              disabled={busy}
              className="inline-flex items-center gap-1.5 rounded-md bg-[#047857] px-4 py-1.5 text-sm font-medium text-white hover:bg-emerald-800 disabled:opacity-50"
            >
              {busy && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
              {editing ? 'Update Item' : 'Save Item'}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
};
