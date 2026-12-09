import React, { useCallback, useEffect, useState } from 'react';
import { Plus, Search, Pencil, Eye, X } from 'lucide-react';
import { Link } from 'react-router-dom';
import { api, ApiError } from '../lib/api';
import { stateNameByCode } from '../lib/states';
import { Currency } from '../components/Currency';
import { StatusBadge } from '../components/StatusBadge';
import { Pagination } from '../components/Pagination';
import { EmptyState, ErrorBanner, LoadingState } from '../components/Feedback';
import { useToast } from '../components/Toast';
import { PartyFormModal } from '../features/parties/PartyFormModal';
import type { PartyDetail, PartyWithBalance, PaymentDetail } from '../types/api';

export const PartiesPage: React.FC = () => {
  const { notify } = useToast();
  const [items, setItems] = useState<PartyWithBalance[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const pageSize = 20;
  const [query, setQuery] = useState('');
  const [partyType, setPartyType] = useState('');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<PartyWithBalance | null>(null);
  const [selected, setSelected] = useState<PartyDetail | null>(null);
  const [selectedPayments, setSelectedPayments] = useState<PaymentDetail[]>([]);
  const [detailLoading, setDetailLoading] = useState(false);

  const loadParties = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await api.listParties({
        q: query.trim() || undefined,
        party_type: partyType || undefined,
        page,
        page_size: pageSize,
      });
      setItems(res.items);
      setTotal(res.total);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to load parties');
    } finally {
      setLoading(false);
    }
  }, [query, partyType, page]);

  useEffect(() => {
    void loadParties();
  }, [loadParties]);

  const openDetail = async (id: number) => {
    setDetailLoading(true);
    try {
      const [detail, payRes] = await Promise.all([
        api.getParty(id),
        api.listPayments({ party_id: id, page: 1, page_size: 10 }),
      ]);
      setSelected(detail);
      setSelectedPayments(payRes.items);
    } catch (err) {
      notify('error', err instanceof ApiError ? err.message : 'Failed to load party details');
    } finally {
      setDetailLoading(false);
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold text-[#0F172A]">Parties</h1>
          <p className="text-xs text-[#64748B]">Customers and suppliers with ledger-derived balances.</p>
        </div>
        <button
          type="button"
          onClick={() => {
            setEditing(null);
            setModalOpen(true);
          }}
          className="inline-flex items-center gap-1.5 rounded-md bg-[#047857] px-3.5 py-2 text-sm font-medium text-white hover:bg-emerald-800"
        >
          <Plus className="h-4 w-4" />
          Add Party
        </button>
      </div>

      {/* Search & Filters */}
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
            placeholder="Search by name, phone, or GSTIN..."
            className="w-full rounded-md border border-[#E2E8F0] py-1.5 pl-8 pr-3 text-sm focus:border-[#047857] focus:outline-none"
          />
        </div>
        <select
          value={partyType}
          onChange={(e) => {
            setPartyType(e.target.value);
            setPage(1);
          }}
          className="rounded-md border border-[#E2E8F0] bg-white px-3 py-1.5 text-sm focus:border-[#047857] focus:outline-none"
        >
          <option value="">All Types</option>
          <option value="CUSTOMER">Customers</option>
          <option value="SUPPLIER">Suppliers</option>
          <option value="BOTH">Both</option>
        </select>
      </div>

      {error && <ErrorBanner message={error} onRetry={loadParties} />}

      {loading ? (
        <LoadingState message="Loading parties..." />
      ) : items.length === 0 ? (
        <EmptyState
          title="No parties found"
          description="Add a customer or supplier to start billing and tracking ledgers."
        />
      ) : (
        <div className="overflow-hidden rounded-lg border border-[#E2E8F0] bg-white">
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="border-b border-[#E2E8F0] bg-[#F8FAFC] text-xs font-medium text-[#64748B]">
                <tr>
                  <th className="px-4 py-2.5">Name</th>
                  <th className="px-4 py-2.5">Type</th>
                  <th className="px-4 py-2.5">GSTIN / State</th>
                  <th className="px-4 py-2.5">Phone</th>
                  <th className="px-4 py-2.5 text-right">Outstanding</th>
                  <th className="px-4 py-2.5 text-right">Actions</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#E2E8F0]">
                {items.map((p) => (
                  <tr key={p.id} className="hover:bg-slate-50">
                    <td className="px-4 py-2.5 font-medium text-[#0F172A]">{p.name}</td>
                    <td className="px-4 py-2.5">
                      <StatusBadge status={p.party_type} />
                    </td>
                    <td className="px-4 py-2.5">
                      <div className="font-mono-tabular text-xs text-[#0F172A]">
                        {p.gstin || 'Unregistered'}
                      </div>
                      <div className="text-[11px] text-[#64748B]">
                        {p.state_code} — {stateNameByCode(p.state_code)}
                      </div>
                    </td>
                    <td className="font-mono-tabular px-4 py-2.5 text-xs text-[#64748B]">
                      {p.phone || '—'}
                    </td>
                    <td className="px-4 py-2.5 text-right">
                      <Currency paise={p.outstanding_paise} className="font-medium" />{' '}
                      {p.balance_type !== 'NIL' && (
                        <span className="font-mono-tabular text-[11px] text-[#64748B]">
                          {p.balance_type}
                        </span>
                      )}
                    </td>
                    <td className="px-4 py-2.5 text-right">
                      <div className="inline-flex items-center gap-1">
                        <button
                          type="button"
                          onClick={() => void openDetail(p.id)}
                          title="View ledger & invoices"
                          className="rounded p-1.5 text-[#64748B] hover:bg-slate-100 hover:text-[#2563EB]"
                        >
                          <Eye className="h-4 w-4" />
                        </button>
                        <button
                          type="button"
                          onClick={() => {
                            setEditing(p);
                            setModalOpen(true);
                          }}
                          title="Edit party"
                          className="rounded p-1.5 text-[#64748B] hover:bg-slate-100 hover:text-[#047857]"
                        >
                          <Pencil className="h-4 w-4" />
                        </button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <Pagination page={page} pageSize={pageSize} total={total} onPageChange={setPage} />
        </div>
      )}

      {/* Party Detail Drawer */}
      {(selected || detailLoading) && (
        <div className="fixed inset-0 z-40 flex justify-end bg-slate-900/30">
          <div className="flex h-full w-full max-w-xl flex-col border-l border-[#E2E8F0] bg-white shadow-xl">
            <div className="flex items-center justify-between border-b border-[#E2E8F0] px-5 py-3.5">
              <h2 className="text-base font-semibold text-[#0F172A]">
                {selected ? selected.name : 'Loading...'}
              </h2>
              <button
                type="button"
                onClick={() => setSelected(null)}
                className="rounded p-1 text-[#64748B] hover:bg-slate-100"
              >
                <X className="h-4 w-4" />
              </button>
            </div>
            {detailLoading || !selected ? (
              <LoadingState />
            ) : (
              <div className="flex-1 space-y-5 overflow-y-auto p-5 text-sm">
                <div className="grid grid-cols-2 gap-3 rounded-lg border border-[#E2E8F0] bg-[#F8FAFC] p-3.5 text-xs">
                  <div>
                    <span className="text-[#64748B]">GSTIN:</span>{' '}
                    <span className="font-mono-tabular font-medium">
                      {selected.gstin || 'Unregistered'}
                    </span>
                  </div>
                  <div>
                    <span className="text-[#64748B]">Phone:</span>{' '}
                    <span className="font-mono-tabular font-medium">{selected.phone || '—'}</span>
                  </div>
                  <div className="col-span-2">
                    <span className="text-[#64748B]">Address:</span>{' '}
                    <span>{selected.address || '—'}</span>
                  </div>
                </div>

                <div>
                  <h3 className="mb-2 text-xs font-semibold uppercase tracking-wide text-[#64748B]">
                    Ledger Summary
                  </h3>
                  <div className="grid grid-cols-3 gap-3">
                    <div className="rounded-md border border-[#E2E8F0] p-3">
                      <div className="text-[11px] text-[#64748B]">Total Debits</div>
                      <Currency
                        paise={selected.ledger_summary.total_debit_paise}
                        className="mt-1 block text-sm font-semibold"
                      />
                    </div>
                    <div className="rounded-md border border-[#E2E8F0] p-3">
                      <div className="text-[11px] text-[#64748B]">Total Credits</div>
                      <Currency
                        paise={selected.ledger_summary.total_credit_paise}
                        className="mt-1 block text-sm font-semibold"
                      />
                    </div>
                    <div className="rounded-md border border-[#E2E8F0] p-3">
                      <div className="text-[11px] text-[#64748B]">Net Balance</div>
                      <div className="mt-1 text-sm font-semibold text-[#047857]">
                        <Currency paise={selected.outstanding_paise} /> {selected.balance_type}
                      </div>
                    </div>
                  </div>
                </div>

                <div>
                  <h3 className="mb-2 text-xs font-semibold uppercase tracking-wide text-[#64748B]">
                    Recent Invoices
                  </h3>
                  {selected.recent_invoices.length === 0 ? (
                    <p className="text-xs text-[#64748B]">No invoices recorded yet.</p>
                  ) : (
                    <div className="divide-y divide-[#E2E8F0] rounded-md border border-[#E2E8F0]">
                      {selected.recent_invoices.map((inv) => (
                        <Link
                          key={inv.id}
                          to={`/invoices/${inv.id}`}
                          className="flex items-center justify-between px-3 py-2 text-xs hover:bg-slate-50"
                        >
                          <div>
                            <span className="font-mono-tabular font-medium text-[#2563EB]">
                              {inv.invoice_number}
                            </span>
                            <span className="ml-2 text-[#64748B]">{inv.invoice_date}</span>
                          </div>
                          <div className="flex items-center gap-2">
                            <StatusBadge status={inv.status} />
                            <Currency paise={inv.total_paise} className="font-medium" />
                          </div>
                        </Link>
                      ))}
                    </div>
                  )}
                </div>

                <div>
                  <h3 className="mb-2 text-xs font-semibold uppercase tracking-wide text-[#64748B]">
                    Recent Payments
                  </h3>
                  {selectedPayments.length === 0 ? (
                    <p className="text-xs text-[#64748B]">No payments recorded yet.</p>
                  ) : (
                    <div className="divide-y divide-[#E2E8F0] rounded-md border border-[#E2E8F0]">
                      {selectedPayments.map((pay) => (
                        <div key={pay.id} className="flex items-center justify-between px-3 py-2 text-xs">
                          <div>
                            <span className="font-mono-tabular font-medium">{pay.payment_number}</span>
                            <span className="ml-2 uppercase text-[#64748B]">{pay.mode}</span>
                          </div>
                          <Currency paise={pay.amount_paise} className="font-medium" />
                        </div>
                      ))}
                    </div>
                  )}
                </div>
              </div>
            )}
          </div>
        </div>
      )}

      <PartyFormModal
        open={modalOpen}
        editing={editing}
        onClose={() => setModalOpen(false)}
        onSaved={() => {
          notify('success', editing ? 'Party updated' : 'Party created');
          void loadParties();
        }}
      />
    </div>
  );
};
