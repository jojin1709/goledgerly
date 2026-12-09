import React, { useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { Plus, Eye } from 'lucide-react';
import { api, ApiError } from '../lib/api';
import { Currency } from '../components/Currency';
import { StatusBadge } from '../components/StatusBadge';
import { Pagination } from '../components/Pagination';
import { EmptyState, ErrorBanner, LoadingState } from '../components/Feedback';
import type { InvoiceDetail } from '../types/api';

interface InvoicesPageProps {
  mode: 'SALES' | 'PURCHASE';
}

export const InvoicesPage: React.FC<InvoicesPageProps> = ({ mode }) => {
  const [items, setItems] = useState<InvoiceDetail[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const pageSize = 20;
  const [statusFilter, setStatusFilter] = useState('');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  const loadInvoices = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await api.listInvoices({
        invoice_type: mode,
        status: statusFilter || undefined,
        page,
        page_size: pageSize,
      });
      setItems(res.items);
      setTotal(res.total);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to load invoices');
    } finally {
      setLoading(false);
    }
  }, [mode, statusFilter, page]);

  useEffect(() => {
    setPage(1);
  }, [mode]);

  useEffect(() => {
    void loadInvoices();
  }, [loadInvoices]);

  const title = mode === 'SALES' ? 'Sales Invoices' : 'Purchase Bills';

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold text-[#0F172A]">{title}</h1>
          <p className="text-xs text-[#64748B]">
            Filter by lifecycle status. Finalized invoices are immutable; use cancellation for reversals.
          </p>
        </div>
        <Link
          to={`/billing?type=${mode}`}
          className="inline-flex items-center gap-1.5 rounded-md bg-[#047857] px-3.5 py-2 text-sm font-medium text-white hover:bg-emerald-800"
        >
          <Plus className="h-4 w-4" />
          {mode === 'SALES' ? 'New Sales Invoice' : 'New Purchase Bill'}
        </Link>
      </div>

      <div className="flex flex-wrap items-center gap-3 rounded-lg border border-[#E2E8F0] bg-white p-3">
        <select
          value={statusFilter}
          onChange={(e) => {
            setStatusFilter(e.target.value);
            setPage(1);
          }}
          className="rounded-md border border-[#E2E8F0] bg-white px-3 py-1.5 text-sm focus:border-[#047857] focus:outline-none"
        >
          <option value="">All Statuses</option>
          <option value="draft">Draft</option>
          <option value="finalized">Finalized</option>
          <option value="cancelled">Cancelled</option>
        </select>
      </div>

      {error && <ErrorBanner message={error} onRetry={loadInvoices} />}

      {loading ? (
        <LoadingState message={`Loading ${title.toLowerCase()}...`} />
      ) : items.length === 0 ? (
        <EmptyState
          title={`No ${title.toLowerCase()} found`}
          description="Create your first document from the billing screen."
        />
      ) : (
        <div className="overflow-hidden rounded-lg border border-[#E2E8F0] bg-white">
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="border-b border-[#E2E8F0] bg-[#F8FAFC] text-xs font-medium text-[#64748B]">
                <tr>
                  <th className="px-4 py-2.5">Invoice #</th>
                  <th className="px-4 py-2.5">Date</th>
                  <th className="px-4 py-2.5">Party</th>
                  <th className="px-4 py-2.5">Status</th>
                  <th className="px-4 py-2.5">Payment</th>
                  <th className="px-4 py-2.5 text-right">Grand Total</th>
                  <th className="px-4 py-2.5 text-right">Paid</th>
                  <th className="px-4 py-2.5 text-right">Outstanding</th>
                  <th className="px-4 py-2.5 text-right">View</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#E2E8F0]">
                {items.map((inv) => {
                  const outstanding = inv.total_paise - inv.paid_paise;
                  return (
                    <tr key={inv.id} className="hover:bg-slate-50">
                      <td className="font-mono-tabular px-4 py-2.5 font-medium text-[#2563EB]">
                        <Link to={`/invoices/${inv.id}`} className="hover:underline">
                          {inv.invoice_number}
                        </Link>
                      </td>
                      <td className="font-mono-tabular px-4 py-2.5 text-xs text-[#64748B]">
                        {inv.invoice_date}
                      </td>
                      <td className="px-4 py-2.5 font-medium text-[#0F172A]">
                        {inv.party_name || `Party #${inv.party_id}`}
                      </td>
                      <td className="px-4 py-2.5">
                        <StatusBadge status={inv.status} />
                      </td>
                      <td className="px-4 py-2.5">
                        <StatusBadge status={inv.payment_status} />
                      </td>
                      <td className="px-4 py-2.5 text-right font-medium">
                        <Currency paise={inv.total_paise} />
                      </td>
                      <td className="px-4 py-2.5 text-right text-[#64748B]">
                        <Currency paise={inv.paid_paise} />
                      </td>
                      <td className="px-4 py-2.5 text-right font-medium">
                        <Currency paise={outstanding} />
                      </td>
                      <td className="px-4 py-2.5 text-right">
                        <Link
                          to={`/invoices/${inv.id}`}
                          className="inline-flex rounded p-1.5 text-[#64748B] hover:bg-slate-100 hover:text-[#2563EB]"
                        >
                          <Eye className="h-4 w-4" />
                        </Link>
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
    </div>
  );
};
