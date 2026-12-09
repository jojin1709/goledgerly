import React, { useCallback, useEffect, useState } from 'react';
import { Plus, Eye, X } from 'lucide-react';
import { api, ApiError } from '../lib/api';
import { Currency } from '../components/Currency';
import { Pagination } from '../components/Pagination';
import { EmptyState, ErrorBanner, LoadingState } from '../components/Feedback';
import { useToast } from '../components/Toast';
import { PaymentFormModal } from '../features/payments/PaymentFormModal';
import type { PaymentDetail } from '../types/api';

export const PaymentsPage: React.FC = () => {
  const { notify } = useToast();
  const [items, setItems] = useState<PaymentDetail[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const pageSize = 20;
  const [direction, setDirection] = useState('');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  const [modalOpen, setModalOpen] = useState(false);
  const [selected, setSelected] = useState<PaymentDetail | null>(null);

  const loadPayments = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await api.listPayments({
        direction: direction || undefined,
        page,
        page_size: pageSize,
      });
      setItems(res.items);
      setTotal(res.total);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to load payments');
    } finally {
      setLoading(false);
    }
  }, [direction, page]);

  useEffect(() => {
    void loadPayments();
  }, [loadPayments]);

  const openDetail = async (id: number) => {
    try {
      const detail = await api.getPayment(id);
      setSelected(detail);
    } catch (err) {
      notify('error', err instanceof ApiError ? err.message : 'Failed to load payment details');
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold text-[#0F172A]">Payments & Receipts</h1>
          <p className="text-xs text-[#64748B]">
            Customer receipts, supplier payouts, and invoice allocations.
          </p>
        </div>
        <button
          type="button"
          onClick={() => setModalOpen(true)}
          className="inline-flex items-center gap-1.5 rounded-md bg-[#047857] px-3.5 py-2 text-sm font-medium text-white hover:bg-emerald-800"
        >
          <Plus className="h-4 w-4" />
          Record Payment
        </button>
      </div>

      <div className="flex items-center gap-3 rounded-lg border border-[#E2E8F0] bg-white p-3">
        <select
          value={direction}
          onChange={(e) => {
            setDirection(e.target.value);
            setPage(1);
          }}
          className="rounded-md border border-[#E2E8F0] bg-white px-3 py-1.5 text-sm"
        >
          <option value="">All Directions</option>
          <option value="RECEIPT">Receipts (Money In)</option>
          <option value="PAYOUT">Payouts (Money Out)</option>
        </select>
      </div>

      {error && <ErrorBanner message={error} onRetry={loadPayments} />}

      {loading ? (
        <LoadingState message="Loading payments..." />
      ) : items.length === 0 ? (
        <EmptyState
          title="No payments recorded"
          description="Record a customer receipt or supplier payment to allocate against finalized invoices."
        />
      ) : (
        <div className="overflow-hidden rounded-lg border border-[#E2E8F0] bg-white">
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="border-b border-[#E2E8F0] bg-[#F8FAFC] text-xs font-medium text-[#64748B]">
                <tr>
                  <th className="px-4 py-2.5">Payment #</th>
                  <th className="px-4 py-2.5">Date</th>
                  <th className="px-4 py-2.5">Party</th>
                  <th className="px-4 py-2.5">Direction</th>
                  <th className="px-4 py-2.5">Mode</th>
                  <th className="px-4 py-2.5 text-right">Amount</th>
                  <th className="px-4 py-2.5 text-right">Allocated</th>
                  <th className="px-4 py-2.5 text-right">Unallocated</th>
                  <th className="px-4 py-2.5 text-right">View</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#E2E8F0]">
                {items.map((p) => (
                  <tr key={p.id} className="hover:bg-slate-50">
                    <td className="font-mono-tabular px-4 py-2.5 font-medium text-[#0F172A]">
                      {p.payment_number}
                    </td>
                    <td className="font-mono-tabular px-4 py-2.5 text-xs text-[#64748B]">
                      {p.payment_date}
                    </td>
                    <td className="px-4 py-2.5 font-medium">{p.party_name || `Party #${p.party_id}`}</td>
                    <td className="px-4 py-2.5 text-xs uppercase">
                      <span
                        className={
                          p.direction === 'receipt'
                            ? 'font-medium text-[#047857]'
                            : 'font-medium text-[#2563EB]'
                        }
                      >
                        {p.direction}
                      </span>
                    </td>
                    <td className="px-4 py-2.5 text-xs uppercase text-[#64748B]">
                      {p.mode.replace(/_/g, ' ')}
                    </td>
                    <td className="px-4 py-2.5 text-right font-medium">
                      <Currency paise={p.amount_paise} />
                    </td>
                    <td className="px-4 py-2.5 text-right text-[#64748B]">
                      <Currency paise={p.allocated_paise} />
                    </td>
                    <td className="px-4 py-2.5 text-right text-[#64748B]">
                      <Currency paise={p.unallocated_paise} />
                    </td>
                    <td className="px-4 py-2.5 text-right">
                      <button
                        type="button"
                        onClick={() => void openDetail(p.id)}
                        className="rounded p-1.5 text-[#64748B] hover:bg-slate-100 hover:text-[#2563EB]"
                      >
                        <Eye className="h-4 w-4" />
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <Pagination page={page} pageSize={pageSize} total={total} onPageChange={setPage} />
        </div>
      )}

      {/* Payment Detail Modal */}
      {selected && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/40 p-4">
          <div className="w-full max-w-md rounded-lg border border-[#E2E8F0] bg-white p-5 shadow-xl">
            <div className="flex items-center justify-between border-b border-[#E2E8F0] pb-3">
              <div>
                <h2 className="font-mono-tabular text-base font-semibold text-[#0F172A]">
                  {selected.payment_number}
                </h2>
                <p className="text-xs text-[#64748B]">
                  {selected.party_name} · {selected.payment_date}
                </p>
              </div>
              <button
                type="button"
                onClick={() => setSelected(null)}
                className="rounded p-1 text-[#64748B] hover:bg-slate-100"
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            <div className="mt-4 space-y-3 text-xs">
              <div className="flex justify-between">
                <span className="text-[#64748B]">Amount</span>
                <Currency paise={selected.amount_paise} className="font-semibold" />
              </div>
              <div className="flex justify-between">
                <span className="text-[#64748B]">Allocated</span>
                <Currency paise={selected.allocated_paise} />
              </div>
              <div className="flex justify-between">
                <span className="text-[#64748B]">Unallocated Advance</span>
                <Currency paise={selected.unallocated_paise} />
              </div>
              {selected.reference_no && (
                <div className="flex justify-between">
                  <span className="text-[#64748B]">Reference</span>
                  <span className="font-mono-tabular">{selected.reference_no}</span>
                </div>
              )}

              <div className="border-t border-[#E2E8F0] pt-3">
                <div className="mb-1.5 font-semibold uppercase text-[#64748B]">
                  Invoice Allocations
                </div>
                {selected.allocations.length === 0 ? (
                  <p className="text-[#64748B]">No invoice allocations (unallocated advance).</p>
                ) : (
                  <div className="space-y-1.5">
                    {selected.allocations.map((a) => (
                      <div key={a.id} className="flex justify-between rounded bg-[#F8FAFC] px-2.5 py-1.5">
                        <span className="font-mono-tabular">Invoice #{a.invoice_id}</span>
                        <Currency paise={a.allocated_paise} className="font-medium" />
                      </div>
                    ))}
                  </div>
                )}
              </div>
            </div>
          </div>
        </div>
      )}

      <PaymentFormModal
        open={modalOpen}
        onClose={() => setModalOpen(false)}
        onSaved={() => {
          notify('success', 'Payment recorded');
          void loadPayments();
        }}
      />
    </div>
  );
};
