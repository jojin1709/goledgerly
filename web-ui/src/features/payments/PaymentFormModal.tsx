import React, { useCallback, useEffect, useState } from 'react';
import { Loader2, X } from 'lucide-react';
import { api, ApiError } from '../../lib/api';
import { formatPaise, paiseToInputString, parseRupeesToPaise } from '../../lib/money';
import { SearchableSelect } from '../../components/SearchableSelect';
import { ErrorBanner } from '../../components/Feedback';
import type {
  InvoiceDetail,
  PartyWithBalance,
  PaymentDetail,
  PaymentDirectionInput,
  PaymentModeInput,
} from '../../types/api';

interface PaymentFormModalProps {
  open: boolean;
  onClose: () => void;
  onSaved: (payment: PaymentDetail) => void;
}

export const PaymentFormModal: React.FC<PaymentFormModalProps> = ({
  open,
  onClose,
  onSaved,
}) => {
  const [direction, setDirection] = useState<PaymentDirectionInput>('RECEIPT');
  const [parties, setParties] = useState<PartyWithBalance[]>([]);
  const [selectedParty, setSelectedParty] = useState<PartyWithBalance | null>(null);
  const [paymentDate, setPaymentDate] = useState(() => new Date().toISOString().slice(0, 10));
  const [mode, setMode] = useState<PaymentModeInput>('UPI');
  const [amountStr, setAmountStr] = useState('');
  const [referenceNo, setReferenceNo] = useState('');
  const [notes, setNotes] = useState('');
  const [openInvoices, setOpenInvoices] = useState<InvoiceDetail[]>([]);
  const [allocMap, setAllocMap] = useState<Record<number, string>>({});
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const loadParties = useCallback(async (q = '') => {
    try {
      const res = await api.listParties({ q: q || undefined, page: 1, page_size: 50 });
      setParties(res.items);
    } catch {
      // handled
    }
  }, []);

  useEffect(() => {
    if (!open) return;
    setError('');
    setSelectedParty(null);
    setAmountStr('');
    setReferenceNo('');
    setNotes('');
    setOpenInvoices([]);
    setAllocMap({});
    void loadParties();
  }, [open, loadParties]);

  useEffect(() => {
    if (!open || !selectedParty) {
      setOpenInvoices([]);
      setAllocMap({});
      return;
    }
    const targetType = direction === 'RECEIPT' ? 'SALES' : 'PURCHASE';
    (async () => {
      try {
        const res = await api.listInvoices({
          party_id: selectedParty.id,
          invoice_type: targetType,
          status: 'finalized',
          page: 1,
          page_size: 50,
        });
        const unpaid = res.items.filter((inv) => inv.total_paise > inv.paid_paise);
        setOpenInvoices(unpaid);
        setAllocMap({});
      } catch {
        setOpenInvoices([]);
      }
    })();
  }, [open, selectedParty, direction]);

  if (!open) return null;

  const amtRes = parseRupeesToPaise(amountStr);
  const paymentPaise = amtRes.ok ? amtRes.paise : 0;

  let totalAllocatedPaise = 0;
  for (const inv of openInvoices) {
    const r = parseRupeesToPaise(allocMap[inv.id] ?? '');
    if (r.ok) totalAllocatedPaise += r.paise;
  }

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');

    if (!selectedParty) {
      setError('Select a party.');
      return;
    }
    if (!amtRes.ok || amtRes.paise <= 0) {
      setError('Enter a positive payment amount (up to 2 decimal places).');
      return;
    }

    const allocations: Array<{ invoice_id: number; allocated_paise: number }> = [];
    for (const inv of openInvoices) {
      const raw = (allocMap[inv.id] ?? '').trim();
      if (!raw) continue;
      const r = parseRupeesToPaise(raw);
      if (!r.ok) {
        setError(`Invalid allocation for ${inv.invoice_number}: ${r.error}`);
        return;
      }
      if (r.paise > 0) {
        const outstanding = inv.total_paise - inv.paid_paise;
        if (r.paise > outstanding) {
          setError(
            `Allocation for ${inv.invoice_number} exceeds outstanding (${formatPaise(outstanding)}).`,
          );
          return;
        }
        allocations.push({ invoice_id: inv.id, allocated_paise: r.paise });
      }
    }

    const sumAlloc = allocations.reduce((s, a) => s + a.allocated_paise, 0);
    if (sumAlloc > amtRes.paise) {
      setError('Total allocated amount cannot exceed payment amount.');
      return;
    }

    setBusy(true);
    try {
      const created = await api.createPayment({
        party_id: selectedParty.id,
        direction,
        payment_date: paymentDate,
        mode,
        amount_paise: amtRes.paise,
        reference_no: referenceNo.trim(),
        notes: notes.trim(),
        allocations,
      });
      onSaved(created);
      onClose();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to record payment');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/40 p-4">
      <div
        role="dialog"
        aria-modal="true"
        className="flex max-h-[90vh] w-full max-w-2xl flex-col rounded-lg border border-[#E2E8F0] bg-white shadow-xl"
      >
        <div className="flex items-center justify-between border-b border-[#E2E8F0] px-5 py-3.5">
          <h2 className="text-base font-semibold text-[#0F172A]">Record Payment / Receipt</h2>
          <button type="button" onClick={onClose} className="rounded p-1 text-[#64748B] hover:bg-slate-100">
            <X className="h-4 w-4" />
          </button>
        </div>

        <form onSubmit={handleSubmit} className="flex-1 space-y-4 overflow-y-auto p-5">
          {error && <ErrorBanner message={error} onDismiss={() => setError('')} />}

          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="block text-xs font-medium text-[#0F172A]">Direction *</label>
              <select
                value={direction}
                onChange={(e) => setDirection(e.target.value as PaymentDirectionInput)}
                className="mt-1 w-full rounded-md border border-[#E2E8F0] bg-white px-2.5 py-1.5 text-sm"
              >
                <option value="RECEIPT">Customer Receipt (Money In)</option>
                <option value="PAYOUT">Supplier Payment (Money Out)</option>
              </select>
            </div>
            <div>
              <label className="block text-xs font-medium text-[#0F172A]">Payment Mode *</label>
              <select
                value={mode}
                onChange={(e) => setMode(e.target.value as PaymentModeInput)}
                className="mt-1 w-full rounded-md border border-[#E2E8F0] bg-white px-2.5 py-1.5 text-sm"
              >
                <option value="CASH">Cash</option>
                <option value="UPI">UPI</option>
                <option value="BANK_TRANSFER">Bank Transfer</option>
                <option value="CHEQUE">Cheque</option>
              </select>
            </div>
          </div>

          <div>
            <label className="mb-1 block text-xs font-medium text-[#0F172A]">Party *</label>
            <SearchableSelect<PartyWithBalance>
              value={selectedParty?.id ?? null}
              placeholder="Search customer or supplier..."
              onSearchChange={(q) => void loadParties(q)}
              onSelect={(opt) => setSelectedParty(opt.data)}
              options={parties.map((p) => ({
                value: p.id,
                label: p.name,
                sublabel: `${p.party_type.toUpperCase()} · Balance: ${formatPaise(p.outstanding_paise)} ${p.balance_type}`,
                data: p,
              }))}
            />
          </div>

          <div className="grid grid-cols-3 gap-3">
            <div>
              <label className="block text-xs font-medium text-[#0F172A]">Date *</label>
              <input
                type="date"
                value={paymentDate}
                onChange={(e) => setPaymentDate(e.target.value)}
                className="font-mono-tabular mt-1 w-full rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-[#0F172A]">Amount (₹) *</label>
              <input
                type="text"
                required
                value={amountStr}
                onChange={(e) => setAmountStr(e.target.value)}
                placeholder="0.00"
                className="font-mono-tabular mt-1 w-full rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-[#0F172A]">Reference #</label>
              <input
                type="text"
                value={referenceNo}
                onChange={(e) => setReferenceNo(e.target.value)}
                placeholder="UTR / Cheque #"
                className="font-mono-tabular mt-1 w-full rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm"
              />
            </div>
          </div>

          <div>
            <label className="block text-xs font-medium text-[#0F172A]">Notes</label>
            <input
              type="text"
              value={notes}
              onChange={(e) => setNotes(e.target.value)}
              className="mt-1 w-full rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm"
            />
          </div>

          {/* Invoice Allocations */}
          {selectedParty && (
            <div className="rounded-lg border border-[#E2E8F0] bg-[#F8FAFC] p-3">
              <div className="mb-2 flex items-center justify-between text-xs">
                <span className="font-semibold text-[#0F172A]">
                  Allocate to Open Invoices (Optional — unallocated remains as advance)
                </span>
                <span className="font-mono-tabular text-[#64748B]">
                  Allocated: {formatPaise(totalAllocatedPaise)} / {formatPaise(paymentPaise)}
                </span>
              </div>

              {openInvoices.length === 0 ? (
                <p className="text-xs text-[#64748B]">
                  No unpaid finalized {direction === 'RECEIPT' ? 'sales' : 'purchase'} invoices for this party.
                </p>
              ) : (
                <div className="max-h-48 space-y-2 overflow-y-auto">
                  {openInvoices.map((inv) => {
                    const outstanding = inv.total_paise - inv.paid_paise;
                    return (
                      <div
                        key={inv.id}
                        className="flex items-center justify-between gap-3 rounded border border-[#E2E8F0] bg-white px-3 py-2 text-xs"
                      >
                        <div>
                          <div className="font-mono-tabular font-medium text-[#0F172A]">
                            {inv.invoice_number}
                          </div>
                          <div className="font-mono-tabular text-[11px] text-[#64748B]">
                            {inv.invoice_date} · Outstanding: {formatPaise(outstanding)}
                          </div>
                        </div>
                        <div className="flex items-center gap-2">
                          <button
                            type="button"
                            onClick={() =>
                              setAllocMap((prev) => ({
                                ...prev,
                                [inv.id]: paiseToInputString(outstanding),
                              }))
                            }
                            className="rounded border border-[#E2E8F0] px-2 py-1 text-[11px] text-[#2563EB] hover:bg-slate-50"
                          >
                            Full
                          </button>
                          <input
                            type="text"
                            value={allocMap[inv.id] ?? ''}
                            onChange={(e) =>
                              setAllocMap((prev) => ({ ...prev, [inv.id]: e.target.value }))
                            }
                            placeholder="0.00"
                            className="font-mono-tabular w-28 rounded border border-[#E2E8F0] px-2 py-1 text-right text-xs"
                          />
                        </div>
                      </div>
                    );
                  })}
                </div>
              )}
            </div>
          )}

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
              Save Payment
            </button>
          </div>
        </form>
      </div>
    </div>
  );
};
