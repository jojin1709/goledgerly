import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { Plus, Trash2, CheckCircle2, Save, Printer, UserPlus, Keyboard } from 'lucide-react';
import { api, ApiError } from '../lib/api';
import { formatGSTBPS, formatPaise, paiseToInputString, parseRupeesToPaise } from '../lib/money';
import { previewInvoiceGST } from '../lib/gstPreview';
import { stateNameByCode } from '../lib/states';
import { useAppContext } from '../features/auth/AuthContext';
import { SearchableSelect } from '../components/SearchableSelect';
import { Currency } from '../components/Currency';
import { StatusBadge } from '../components/StatusBadge';
import { ErrorBanner } from '../components/Feedback';
import { ConfirmDialog } from '../components/ConfirmDialog';
import { useToast } from '../components/Toast';
import { PartyFormModal } from '../features/parties/PartyFormModal';
import type {
  InvoiceDetail,
  InvoicePaymentModeInput,
  InvoiceTypeInput,
  ItemDetail,
  PartyWithBalance,
  RoundingPolicy,
  SupplyTreatment,
} from '../types/api';

interface BillingRow {
  key: string;
  item: ItemDetail | null;
  unitName: string;
  unitQty: string;
  unitPriceStr: string;
  discountStr: string;
  gstRateBPS: number;
}

const emptyRow = (): BillingRow => ({
  key: `${Date.now()}-${Math.random()}`,
  item: null,
  unitName: '',
  unitQty: '1',
  unitPriceStr: '0.00',
  discountStr: '0.00',
  gstRateBPS: 1800,
});

export const BillingPage: React.FC = () => {
  const [searchParams] = useSearchParams();
  const navigate = useNavigate();
  const { company } = useAppContext();
  const { notify } = useToast();

  const initialType: InvoiceTypeInput =
    searchParams.get('type')?.toUpperCase() === 'PURCHASE' ? 'PURCHASE' : 'SALES';

  const [invoiceType, setInvoiceType] = useState<InvoiceTypeInput>(initialType);
  const [parties, setParties] = useState<PartyWithBalance[]>([]);
  const [items, setItems] = useState<ItemDetail[]>([]);
  const [selectedParty, setSelectedParty] = useState<PartyWithBalance | null>(null);
  const [invoiceDate, setInvoiceDate] = useState(() => new Date().toISOString().slice(0, 10));
  const [paymentMode, setPaymentMode] = useState<InvoicePaymentModeInput>('CREDIT');
  const [isTaxInclusive, setIsTaxInclusive] = useState(false);
  const [treatment, setTreatment] = useState<SupplyTreatment>('taxable');
  const [forceInterState, setForceInterState] = useState(false);
  const [roundingPolicy, setRoundingPolicy] = useState<RoundingPolicy>('none');
  const [invoiceDiscountStr, setInvoiceDiscountStr] = useState('0.00');
  const [notes, setNotes] = useState('');
  const [terms, setTerms] = useState('');
  const [rows, setRows] = useState<BillingRow[]>(() => [emptyRow()]);
  const [activeRowIdx, setActiveRowIdx] = useState<number>(0);

  const [savedInvoice, setSavedInvoice] = useState<InvoiceDetail | null>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [confirmFinalizeOpen, setConfirmFinalizeOpen] = useState(false);
  const [addPartyOpen, setAddPartyOpen] = useState(false);

  const partyInputRef = useRef<HTMLInputElement>(null);
  const rowRefs = useRef<Record<string, HTMLInputElement | null>>({});

  useEffect(() => {
    setInvoiceType(initialType);
  }, [initialType]);

  useEffect(() => {
    if (company?.default_invoice_terms && !terms && invoiceType === 'SALES') {
      setTerms(company.default_invoice_terms);
    }
  }, [company?.default_invoice_terms, invoiceType, terms]);

  const loadParties = useCallback(async (q = '') => {
    try {
      const res = await api.listParties({ q: q || undefined, page: 1, page_size: 50 });
      setParties(res.items);
    } catch {
      // handled by main error banner if needed
    }
  }, []);

  const loadItems = useCallback(async (q = '') => {
    try {
      const res = await api.listItems({ q: q || undefined, page: 1, page_size: 50 });
      setItems(res.items);
    } catch {
      // handled silently
    }
  }, []);

  useEffect(() => {
    void loadParties();
    void loadItems();
  }, [loadParties, loadItems]);

  const isInterState = useMemo(() => {
    if (forceInterState) return true;
    if (!company || !selectedParty) return false;
    return company.state_code !== selectedParty.state_code;
  }, [company, selectedParty, forceInterState]);

  const preview = useMemo(() => {
    const validLines = rows.map((r) => {
      const qty = Number(r.unitQty);
      const priceRes = parseRupeesToPaise(r.unitPriceStr);
      const discRes = parseRupeesToPaise(r.discountStr);
      return {
        unitQty: Number.isInteger(qty) && qty > 0 && r.item ? qty : 0,
        unitPricePaise: priceRes.ok ? priceRes.paise : 0,
        discountPaise: discRes.ok ? discRes.paise : 0,
        gstRateBPS: r.gstRateBPS,
        treatment,
        isTaxInclusive,
      };
    });
    const invDisc = parseRupeesToPaise(invoiceDiscountStr);
    return previewInvoiceGST(
      validLines,
      isInterState,
      invDisc.ok ? invDisc.paise : 0,
      roundingPolicy,
    );
  }, [rows, isInterState, invoiceDiscountStr, roundingPolicy, treatment, isTaxInclusive]);

  const addNewRowAndFocus = useCallback(() => {
    const next = emptyRow();
    setRows((prev) => {
      const updated = [...prev, next];
      setActiveRowIdx(updated.length - 1);
      return updated;
    });
    setTimeout(() => {
      rowRefs.current[`${next.key}-item`]?.focus();
    }, 0);
  }, []);

  const removeRow = useCallback((idx: number) => {
    setRows((prev) => {
      if (prev.length <= 1) return prev;
      return prev.filter((_, i) => i !== idx);
    });
  }, []);

  // Global keyboard shortcuts for Billing Screen
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'F2') {
        e.preventDefault();
        partyInputRef.current?.focus();
      } else if (e.key === 'F4') {
        e.preventDefault();
        addNewRowAndFocus();
      } else if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
        e.preventDefault();
        if (!busy && !savedInvoice?.status.includes('finalized')) {
          setConfirmFinalizeOpen(true);
        }
      } else if (e.key === 'Delete' && e.shiftKey) {
        e.preventDefault();
        removeRow(activeRowIdx);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [addNewRowAndFocus, removeRow, activeRowIdx, busy, savedInvoice]);

  const selectItemForRow = (idx: number, item: ItemDetail) => {
    const defaultPrice =
      invoiceType === 'SALES' ? item.sale_price_paise : item.purchase_price_paise;
    setRows((prev) =>
      prev.map((r, i) =>
        i === idx
          ? {
              ...r,
              item,
              unitName: item.base_unit_name,
              unitPriceStr: paiseToInputString(defaultPrice),
              gstRateBPS: item.gst_rate_bps,
            }
          : r,
      ),
    );
  };

  const handleRowEnter = (
    e: React.KeyboardEvent,
    rowIdx: number,
    field: 'unit' | 'qty' | 'price' | 'disc',
    rowKey: string,
  ) => {
    if (e.key !== 'Enter') return;
    e.preventDefault();
    const order: Array<'unit' | 'qty' | 'price' | 'disc'> = ['unit', 'qty', 'price', 'disc'];
    const pos = order.indexOf(field);
    if (pos < order.length - 1) {
      rowRefs.current[`${rowKey}-${order[pos + 1]}`]?.focus();
    } else if (rowIdx === rows.length - 1) {
      addNewRowAndFocus();
    } else {
      const nextKey = rows[rowIdx + 1].key;
      rowRefs.current[`${nextKey}-item`]?.focus();
    }
  };

  const buildRequestPayload = () => {
    if (!selectedParty) {
      return { ok: false as const, error: 'Please select a party (F2).' };
    }
    const nonEmptyRows = rows.filter((r) => r.item !== null);
    if (nonEmptyRows.length === 0) {
      return { ok: false as const, error: 'Add at least one line item.' };
    }

    const lines = [];
    for (let i = 0; i < nonEmptyRows.length; i++) {
      const r = nonEmptyRows[i];
      const qty = Number(r.unitQty);
      if (!Number.isInteger(qty) || qty <= 0) {
        return { ok: false as const, error: `Line ${i + 1}: quantity must be a positive integer.` };
      }
      const priceRes = parseRupeesToPaise(r.unitPriceStr);
      const discRes = parseRupeesToPaise(r.discountStr);
      if (!priceRes.ok || !discRes.ok) {
        return { ok: false as const, error: `Line ${i + 1}: enter valid amounts (max 2 decimals).` };
      }
      lines.push({
        item_id: r.item!.id,
        unit_name: r.unitName || r.item!.base_unit_name,
        unit_qty: qty,
        unit_price_paise: priceRes.paise,
        discount_paise: discRes.paise,
        gst_rate_bps: r.gstRateBPS,
      });
    }

    const invDisc = parseRupeesToPaise(invoiceDiscountStr);
    if (!invDisc.ok) {
      return { ok: false as const, error: `Invoice discount: ${invDisc.error}` };
    }

    return {
      ok: true as const,
      payload: {
        party_id: selectedParty.id,
        invoice_type: invoiceType,
        invoice_date: invoiceDate,
        place_of_supply_state: selectedParty.state_code,
        supply_treatment: treatment,
        force_inter_state: forceInterState,
        is_tax_inclusive: isTaxInclusive,
        invoice_discount_paise: invDisc.paise,
        rounding_policy: roundingPolicy,
        payment_mode: paymentMode,
        notes: notes.trim(),
        terms: terms.trim(),
        lines,
      },
    };
  };

  const handleSaveDraft = async (): Promise<InvoiceDetail | null> => {
    setError('');
    const built = buildRequestPayload();
    if (!built.ok) {
      setError(built.error);
      return null;
    }

    setBusy(true);
    try {
      const created = await api.createInvoice(built.payload);
      const refreshed = await api.getInvoice(created.id);
      setSavedInvoice(refreshed);
      notify('success', `Draft ${refreshed.invoice_number} saved`);
      return refreshed;
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to save draft invoice');
      return null;
    } finally {
      setBusy(false);
    }
  };

  const handleConfirmFinalize = async () => {
    setError('');
    let draft = savedInvoice;
    if (!draft) {
      const built = buildRequestPayload();
      if (!built.ok) {
        setError(built.error);
        setConfirmFinalizeOpen(false);
        return;
      }
      setBusy(true);
      try {
        draft = await api.createInvoice(built.payload);
      } catch (err) {
        setError(err instanceof ApiError ? err.message : 'Failed to create invoice');
        setBusy(false);
        setConfirmFinalizeOpen(false);
        return;
      }
    } else {
      setBusy(true);
    }

    try {
      await api.finalizeInvoice(draft.id);
      const refreshed = await api.getInvoice(draft.id);
      setSavedInvoice(refreshed);
      setConfirmFinalizeOpen(false);
      notify('success', `Invoice ${refreshed.invoice_number} finalized`);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Finalization failed');
      setConfirmFinalizeOpen(false);
    } finally {
      setBusy(false);
    }
  };

  const isLocked = savedInvoice !== null;

  const displaySummary = savedInvoice
    ? {
        subtotal: savedInvoice.subtotal_paise,
        discount: savedInvoice.discount_paise,
        taxable: savedInvoice.taxable_paise,
        cgst: savedInvoice.cgst_paise,
        sgst: savedInvoice.sgst_paise,
        igst: savedInvoice.igst_paise,
        roundOff: savedInvoice.round_off_paise,
        total: savedInvoice.total_paise,
        paid: savedInvoice.paid_paise,
        interState: savedInvoice.is_inter_state,
      }
    : {
        subtotal: preview.subtotalPaise,
        discount: preview.discountPaise,
        taxable: preview.taxablePaise,
        cgst: preview.cgstPaise,
        sgst: preview.sgstPaise,
        igst: preview.igstPaise,
        roundOff: preview.roundOffPaise,
        total: preview.totalPaise,
        paid: 0,
        interState: isInterState,
      };

  return (
    <div className="space-y-4">
      {/* Top Bar */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <h1 className="text-xl font-semibold text-[#0F172A]">
            {invoiceType === 'SALES' ? 'New Sales Invoice' : 'New Purchase Bill'}
          </h1>
          {savedInvoice && (
            <div className="flex items-center gap-2">
              <span className="font-mono-tabular rounded border border-[#E2E8F0] bg-white px-2 py-0.5 text-xs font-semibold">
                {savedInvoice.invoice_number}
              </span>
              <StatusBadge status={savedInvoice.status} />
            </div>
          )}
        </div>

        <div className="flex items-center gap-2">
          <div className="inline-flex rounded-md border border-[#E2E8F0] bg-white p-0.5 text-xs">
            <button
              type="button"
              disabled={isLocked}
              onClick={() => setInvoiceType('SALES')}
              className={`rounded px-3 py-1 font-medium ${
                invoiceType === 'SALES'
                  ? 'bg-[#047857] text-white'
                  : 'text-[#64748B] hover:text-[#0F172A]'
              } disabled:opacity-60`}
            >
              Sales Invoice
            </button>
            <button
              type="button"
              disabled={isLocked}
              onClick={() => setInvoiceType('PURCHASE')}
              className={`rounded px-3 py-1 font-medium ${
                invoiceType === 'PURCHASE'
                  ? 'bg-[#2563EB] text-white'
                  : 'text-[#64748B] hover:text-[#0F172A]'
              } disabled:opacity-60`}
            >
              Purchase Bill
            </button>
          </div>

          {savedInvoice && (
            <button
              type="button"
              onClick={() => navigate(`/invoices/${savedInvoice.id}?print=1`)}
              className="inline-flex items-center gap-1.5 rounded-md border border-[#E2E8F0] bg-white px-3 py-1.5 text-xs font-medium text-[#0F172A] hover:bg-slate-50"
            >
              <Printer className="h-3.5 w-3.5" />
              Print Preview
            </button>
          )}
        </div>
      </div>

      {/* Keyboard Hints */}
      <div className="flex flex-wrap items-center gap-4 rounded-md border border-[#E2E8F0] bg-white px-3 py-1.5 text-[11px] text-[#64748B]">
        <span className="inline-flex items-center gap-1 font-medium text-[#0F172A]">
          <Keyboard className="h-3.5 w-3.5 text-[#047857]" /> Shortcuts:
        </span>
        <span>
          <kbd className="font-mono-tabular rounded border px-1">F2</kbd> Party search
        </span>
        <span>
          <kbd className="font-mono-tabular rounded border px-1">F4</kbd> Add line
        </span>
        <span>
          <kbd className="font-mono-tabular rounded border px-1">Enter</kbd> Next cell / auto-row
        </span>
        <span>
          <kbd className="font-mono-tabular rounded border px-1">Shift+Del</kbd> Remove line
        </span>
        <span>
          <kbd className="font-mono-tabular rounded border px-1">Ctrl+Enter</kbd> Finalize
        </span>
      </div>

      {error && <ErrorBanner message={error} onDismiss={() => setError('')} />}

      {/* Header Section */}
      <div className="grid grid-cols-1 gap-4 rounded-lg border border-[#E2E8F0] bg-white p-4 lg:grid-cols-3">
        <div className="space-y-2 lg:col-span-2">
          <div className="flex items-center justify-between">
            <label className="text-xs font-medium text-[#0F172A]">
              {invoiceType === 'SALES' ? 'Customer *' : 'Supplier *'}
            </label>
            <button
              type="button"
              disabled={isLocked}
              onClick={() => setAddPartyOpen(true)}
              className="inline-flex items-center gap-1 text-xs font-medium text-[#2563EB] hover:underline disabled:opacity-40"
            >
              <UserPlus className="h-3 w-3" /> Inline Add Party
            </button>
          </div>
          <SearchableSelect<PartyWithBalance>
            inputRef={partyInputRef}
            disabled={isLocked}
            value={selectedParty?.id ?? null}
            placeholder="Search party by name, phone, or GSTIN (F2)..."
            onSearchChange={(q) => void loadParties(q)}
            onSelect={(opt) => setSelectedParty(opt.data)}
            options={parties.map((p) => ({
              value: p.id,
              label: p.name,
              sublabel: `${p.gstin || 'Unregistered'} · ${p.state_code} (${stateNameByCode(p.state_code)}) · ${p.phone || 'No phone'}`,
              data: p,
            }))}
          />
          {selectedParty && (
            <div className="flex flex-wrap gap-x-5 gap-y-1 rounded bg-[#F8FAFC] px-3 py-2 text-xs text-[#64748B]">
              <span>
                GSTIN: <strong className="font-mono-tabular text-[#0F172A]">{selectedParty.gstin || 'Unregistered'}</strong>
              </span>
              <span>
                State: <strong className="font-mono-tabular text-[#0F172A]">{selectedParty.state_code} — {stateNameByCode(selectedParty.state_code)}</strong>
              </span>
              <span>
                Phone: <strong className="font-mono-tabular text-[#0F172A]">{selectedParty.phone || '—'}</strong>
              </span>
              <span>
                Balance: <strong className="font-mono-tabular text-[#047857]">{formatPaise(selectedParty.outstanding_paise)} {selectedParty.balance_type}</strong>
              </span>
            </div>
          )}
        </div>

        <div className="grid grid-cols-2 gap-3">
          <div>
            <label className="block text-xs font-medium text-[#0F172A]">Invoice Date</label>
            <input
              type="date"
              disabled={isLocked}
              value={invoiceDate}
              onChange={(e) => setInvoiceDate(e.target.value)}
              className="font-mono-tabular mt-1 w-full rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm disabled:bg-slate-50"
            />
          </div>
          <div>
            <label className="block text-xs font-medium text-[#0F172A]">Payment Mode</label>
            <select
              disabled={isLocked}
              value={paymentMode}
              onChange={(e) => setPaymentMode(e.target.value as InvoicePaymentModeInput)}
              className="mt-1 w-full rounded-md border border-[#E2E8F0] bg-white px-2.5 py-1.5 text-sm disabled:bg-slate-50"
            >
              <option value="CREDIT">Credit</option>
              <option value="CASH">Cash</option>
              <option value="UPI">UPI</option>
              <option value="BANK_TRANSFER">Bank Transfer</option>
              <option value="CHEQUE">Cheque</option>
            </select>
          </div>
          <div>
            <label className="block text-xs font-medium text-[#0F172A]">Tax Pricing</label>
            <select
              disabled={isLocked}
              value={isTaxInclusive ? 'inclusive' : 'exclusive'}
              onChange={(e) => setIsTaxInclusive(e.target.value === 'inclusive')}
              className="mt-1 w-full rounded-md border border-[#E2E8F0] bg-white px-2.5 py-1.5 text-sm disabled:bg-slate-50"
            >
              <option value="exclusive">Tax Exclusive</option>
              <option value="inclusive">Tax Inclusive</option>
            </select>
          </div>
          <div>
            <label className="block text-xs font-medium text-[#0F172A]">Supply Treatment</label>
            <select
              disabled={isLocked}
              value={treatment}
              onChange={(e) => setTreatment(e.target.value as SupplyTreatment)}
              className="mt-1 w-full rounded-md border border-[#E2E8F0] bg-white px-2.5 py-1.5 text-sm disabled:bg-slate-50"
            >
              <option value="taxable">Taxable</option>
              <option value="zero_rated">Zero Rated</option>
              <option value="exempt">Exempt</option>
            </select>
          </div>
        </div>
      </div>

      {/* Line Items Grid */}
      <div className="overflow-visible rounded-lg border border-[#E2E8F0] bg-white">
        <div className="overflow-x-auto">
          <table className="w-full text-left text-xs">
            <thead className="border-b border-[#E2E8F0] bg-[#F8FAFC] font-medium text-[#64748B]">
              <tr>
                <th className="w-8 px-3 py-2">#</th>
                <th className="min-w-[240px] px-2 py-2">Item (Name / SKU / Barcode)</th>
                <th className="w-20 px-2 py-2">HSN</th>
                <th className="w-32 px-2 py-2">Unit</th>
                <th className="w-20 px-2 py-2 text-right">Qty</th>
                <th className="w-28 px-2 py-2 text-right">Rate (₹)</th>
                <th className="w-24 px-2 py-2 text-right">Disc (₹)</th>
                <th className="w-16 px-2 py-2 text-right">GST</th>
                <th className="w-28 px-2 py-2 text-right">Taxable</th>
                <th className="w-28 px-2 py-2 text-right">Row Total</th>
                <th className="w-10 px-2 py-2"></th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#E2E8F0]">
              {rows.map((row, idx) => {
                const linePreview = preview.lines[idx];
                const units = row.item
                  ? [
                      { name: row.item.base_unit_name, factor: 1 },
                      ...row.item.units.map((u) => ({
                        name: u.unit_name,
                        factor: u.conversion_factor,
                      })),
                    ]
                  : [];
                const activeFactor =
                  units.find((u) => u.name === row.unitName)?.factor ?? 1;

                return (
                  <tr
                    key={row.key}
                    onFocus={() => setActiveRowIdx(idx)}
                    className={activeRowIdx === idx ? 'bg-emerald-50/20' : ''}
                  >
                    <td className="font-mono-tabular px-3 py-2 text-[#64748B]">{idx + 1}</td>
                    <td className="px-2 py-1.5">
                      <SearchableSelect<ItemDetail>
                        disabled={isLocked}
                        inputRef={{
                          get current() {
                            return rowRefs.current[`${row.key}-item`] ?? null;
                          },
                          set current(el) {
                            rowRefs.current[`${row.key}-item`] = el;
                          },
                        } as React.RefObject<HTMLInputElement>}
                        value={row.item?.id ?? null}
                        placeholder="Search item..."
                        onSearchChange={(q) => void loadItems(q)}
                        onSelect={(opt) => {
                          selectItemForRow(idx, opt.data);
                          setTimeout(() => rowRefs.current[`${row.key}-qty`]?.focus(), 0);
                        }}
                        options={items.map((it) => ({
                          value: it.id,
                          label: it.name,
                          sublabel: `SKU: ${it.sku} · Stock: ${it.stock.base_qty} ${it.base_unit_name} · ${formatPaise(
                            invoiceType === 'SALES' ? it.sale_price_paise : it.purchase_price_paise,
                          )}`,
                          data: it,
                        }))}
                      />
                    </td>
                    <td className="font-mono-tabular px-2 py-2 text-[#64748B]">
                      {row.item?.hsn_code || '—'}
                    </td>
                    <td className="px-2 py-1.5">
                      <select
                        disabled={isLocked || !row.item}
                        value={row.unitName}
                        onChange={(e) => {
                          const nextUnit = e.target.value;
                          setRows((prev) =>
                            prev.map((r, i) => (i === idx ? { ...r, unitName: nextUnit } : r)),
                          );
                        }}
                        className="font-mono-tabular w-full rounded border border-[#E2E8F0] bg-white px-2 py-1 text-xs disabled:bg-slate-50"
                      >
                        {units.map((u) => (
                          <option key={u.name} value={u.name}>
                            {u.name} {u.factor > 1 ? `(×${u.factor})` : ''}
                          </option>
                        ))}
                      </select>
                      {activeFactor > 1 && (
                        <div className="font-mono-tabular mt-0.5 text-[10px] text-[#64748B]">
                          = {Number(row.unitQty || 0) * activeFactor} {row.item?.base_unit_name}
                        </div>
                      )}
                    </td>
                    <td className="px-2 py-1.5">
                      <input
                        ref={(el) => {
                          rowRefs.current[`${row.key}-qty`] = el;
                        }}
                        type="number"
                        min={1}
                        disabled={isLocked}
                        value={row.unitQty}
                        onChange={(e) =>
                          setRows((prev) =>
                            prev.map((r, i) => (i === idx ? { ...r, unitQty: e.target.value } : r)),
                          )
                        }
                        onKeyDown={(e) => handleRowEnter(e, idx, 'qty', row.key)}
                        className="font-mono-tabular w-full rounded border border-[#E2E8F0] px-2 py-1 text-right text-xs disabled:bg-slate-50"
                      />
                    </td>
                    <td className="px-2 py-1.5">
                      <input
                        ref={(el) => {
                          rowRefs.current[`${row.key}-price`] = el;
                        }}
                        type="text"
                        disabled={isLocked}
                        value={row.unitPriceStr}
                        onChange={(e) =>
                          setRows((prev) =>
                            prev.map((r, i) =>
                              i === idx ? { ...r, unitPriceStr: e.target.value } : r,
                            ),
                          )
                        }
                        onKeyDown={(e) => handleRowEnter(e, idx, 'price', row.key)}
                        className="font-mono-tabular w-full rounded border border-[#E2E8F0] px-2 py-1 text-right text-xs disabled:bg-slate-50"
                      />
                    </td>
                    <td className="px-2 py-1.5">
                      <input
                        ref={(el) => {
                          rowRefs.current[`${row.key}-disc`] = el;
                        }}
                        type="text"
                        disabled={isLocked}
                        value={row.discountStr}
                        onChange={(e) =>
                          setRows((prev) =>
                            prev.map((r, i) =>
                              i === idx ? { ...r, discountStr: e.target.value } : r,
                            ),
                          )
                        }
                        onKeyDown={(e) => handleRowEnter(e, idx, 'disc', row.key)}
                        className="font-mono-tabular w-full rounded border border-[#E2E8F0] px-2 py-1 text-right text-xs disabled:bg-slate-50"
                      />
                    </td>
                    <td className="font-mono-tabular px-2 py-2 text-right text-[#64748B]">
                      {formatGSTBPS(row.gstRateBPS)}
                    </td>
                    <td className="px-2 py-2 text-right">
                      <Currency paise={linePreview?.taxablePaise ?? 0} />
                    </td>
                    <td className="px-2 py-2 text-right font-semibold">
                      <Currency paise={linePreview?.lineTotalPaise ?? 0} />
                    </td>
                    <td className="px-2 py-1.5 text-center">
                      <button
                        type="button"
                        disabled={isLocked || rows.length <= 1}
                        onClick={() => removeRow(idx)}
                        className="rounded p-1 text-[#64748B] hover:bg-rose-50 hover:text-rose-600 disabled:opacity-30"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>

        <div className="flex items-center justify-between border-t border-[#E2E8F0] px-4 py-2">
          <button
            type="button"
            disabled={isLocked}
            onClick={addNewRowAndFocus}
            className="inline-flex items-center gap-1 text-xs font-medium text-[#047857] hover:underline disabled:opacity-40"
          >
            <Plus className="h-3.5 w-3.5" /> Add Line Item (F4)
          </button>

          <div className="flex items-center gap-4 text-xs">
            <label className="inline-flex items-center gap-1.5 text-[#64748B]">
              <input
                type="checkbox"
                disabled={isLocked}
                checked={forceInterState}
                onChange={(e) => setForceInterState(e.target.checked)}
                className="rounded border-[#E2E8F0]"
              />
              Force Inter-State (IGST / SEZ)
            </label>
            <select
              disabled={isLocked}
              value={roundingPolicy}
              onChange={(e) => setRoundingPolicy(e.target.value as RoundingPolicy)}
              className="rounded border border-[#E2E8F0] bg-white px-2 py-1 text-xs"
            >
              <option value="none">Exact Paise</option>
              <option value="nearest_rupee">Round to ₹1</option>
            </select>
          </div>
        </div>
      </div>

      {/* Bottom Summary & Notes */}
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
        <div className="space-y-3 rounded-lg border border-[#E2E8F0] bg-white p-4 lg:col-span-2">
          <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
            <div>
              <label className="block text-xs font-medium text-[#0F172A]">
                Invoice Discount (₹)
              </label>
              <input
                type="text"
                disabled={isLocked}
                value={invoiceDiscountStr}
                onChange={(e) => setInvoiceDiscountStr(e.target.value)}
                className="font-mono-tabular mt-1 w-full rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm disabled:bg-slate-50"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-[#0F172A]">Notes</label>
              <input
                type="text"
                disabled={isLocked}
                value={notes}
                onChange={(e) => setNotes(e.target.value)}
                className="mt-1 w-full rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm disabled:bg-slate-50"
              />
            </div>
          </div>
          <div>
            <label className="block text-xs font-medium text-[#0F172A]">Terms & Conditions</label>
            <textarea
              rows={2}
              disabled={isLocked}
              value={terms}
              onChange={(e) => setTerms(e.target.value)}
              className="mt-1 w-full rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm disabled:bg-slate-50"
            />
          </div>
        </div>

        <div className="rounded-lg border border-[#E2E8F0] bg-white p-4">
          <div className="space-y-1.5 text-xs">
            <div className="flex justify-between">
              <span className="text-[#64748B]">Subtotal</span>
              <Currency paise={displaySummary.subtotal} />
            </div>
            <div className="flex justify-between">
              <span className="text-[#64748B]">Discounts</span>
              <Currency paise={displaySummary.discount} />
            </div>
            <div className="flex justify-between font-medium">
              <span>Taxable Value</span>
              <Currency paise={displaySummary.taxable} />
            </div>
            {!displaySummary.interState ? (
              <>
                <div className="flex justify-between">
                  <span className="text-[#64748B]">CGST</span>
                  <Currency paise={displaySummary.cgst} />
                </div>
                <div className="flex justify-between">
                  <span className="text-[#64748B]">SGST</span>
                  <Currency paise={displaySummary.sgst} />
                </div>
              </>
            ) : (
              <div className="flex justify-between">
                <span className="text-[#64748B]">IGST</span>
                <Currency paise={displaySummary.igst} />
              </div>
            )}
            {displaySummary.roundOff !== 0 && (
              <div className="flex justify-between">
                <span className="text-[#64748B]">Round Off</span>
                <Currency paise={displaySummary.roundOff} />
              </div>
            )}
            <div className="flex justify-between border-t border-[#E2E8F0] pt-2 text-base font-bold text-[#0F172A]">
              <span>Grand Total</span>
              <Currency paise={displaySummary.total} />
            </div>
            {savedInvoice && (
              <div className="flex justify-between text-xs text-[#64748B]">
                <span>Paid / Outstanding</span>
                <span className="font-mono-tabular">
                  {formatPaise(savedInvoice.paid_paise)} /{' '}
                  {formatPaise(savedInvoice.total_paise - savedInvoice.paid_paise)}
                </span>
              </div>
            )}
          </div>

          <div className="mt-4 flex flex-col gap-2">
            {(!savedInvoice || savedInvoice.status === 'draft') && (
              <>
                {!savedInvoice && (
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => void handleSaveDraft()}
                    className="inline-flex w-full items-center justify-center gap-1.5 rounded-md border border-[#E2E8F0] bg-white px-4 py-2 text-sm font-medium text-[#0F172A] hover:bg-slate-50 disabled:opacity-50"
                  >
                    <Save className="h-4 w-4" />
                    Save Draft
                  </button>
                )}
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => setConfirmFinalizeOpen(true)}
                  className="inline-flex w-full items-center justify-center gap-1.5 rounded-md bg-[#047857] px-4 py-2 text-sm font-medium text-white hover:bg-emerald-800 disabled:opacity-50"
                >
                  <CheckCircle2 className="h-4 w-4" />
                  Finalize Invoice (Ctrl+Enter)
                </button>
              </>
            )}

            {savedInvoice && (
              <button
                type="button"
                onClick={() => {
                  setSavedInvoice(null);
                  setRows([emptyRow()]);
                  setInvoiceDiscountStr('0.00');
                  setNotes('');
                }}
                className="inline-flex w-full items-center justify-center gap-1.5 rounded-md border border-[#E2E8F0] bg-[#F8FAFC] px-4 py-2 text-sm font-medium text-[#0F172A] hover:bg-slate-100"
              >
                Create Another Invoice
              </button>
            )}
          </div>
        </div>
      </div>

      <ConfirmDialog
        open={confirmFinalizeOpen}
        title="Finalize Invoice?"
        description="Finalizing will post stock movements and a permanent double-entry journal entry. Finalized invoices cannot be edited or deleted."
        confirmLabel="Confirm & Finalize"
        busy={busy}
        onConfirm={() => void handleConfirmFinalize()}
        onCancel={() => setConfirmFinalizeOpen(false)}
      />

      <PartyFormModal
        open={addPartyOpen}
        defaultType={invoiceType === 'SALES' ? 'CUSTOMER' : 'SUPPLIER'}
        onClose={() => setAddPartyOpen(false)}
        onSaved={(p) => {
          setParties((prev) => [p, ...prev]);
          setSelectedParty(p);
          notify('success', `Party "${p.name}" added`);
        }}
      />
    </div>
  );
};
