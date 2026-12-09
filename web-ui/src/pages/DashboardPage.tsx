import React, { useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  Plus,
  Users,
  Package,
  IndianRupee,
  AlertTriangle,
  RefreshCw,
} from 'lucide-react';
import { api, ApiError } from '../lib/api';
import { Currency } from '../components/Currency';
import { StatusBadge } from '../components/StatusBadge';
import { ErrorBanner, LoadingState } from '../components/Feedback';
import type { DashboardSummary, InvoiceDetail, ItemDetail } from '../types/api';

export const DashboardPage: React.FC = () => {
  const [summary, setSummary] = useState<DashboardSummary | null>(null);
  const [recentSales, setRecentSales] = useState<InvoiceDetail[]>([]);
  const [recentPurchases, setRecentPurchases] = useState<InvoiceDetail[]>([]);
  const [lowStockItems, setLowStockItems] = useState<ItemDetail[]>([]);
  const [lowStockTotal, setLowStockTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  const loadDashboard = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [dashRes, salesRes, purRes, lowRes] = await Promise.all([
        api.getDashboard(),
        api.listInvoices({ invoice_type: 'SALES', page: 1, page_size: 5 }),
        api.listInvoices({ invoice_type: 'PURCHASE', page: 1, page_size: 5 }),
        api.listItems({ low_stock: true, page: 1, page_size: 8 }),
      ]);
      setSummary(dashRes);
      setRecentSales(salesRes.items);
      setRecentPurchases(purRes.items);
      setLowStockItems(lowRes.items);
      setLowStockTotal(lowRes.total);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to load dashboard data');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadDashboard();
  }, [loadDashboard]);

  return (
    <div className="space-y-5">
      {/* Header & Quick Actions */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold text-[#0F172A]">Dashboard</h1>
          <p className="text-xs text-[#64748B]">
            Live accounting KPIs, inventory alerts, and recent documents.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            onClick={() => void loadDashboard()}
            title="Refresh dashboard"
            className="inline-flex items-center gap-1 rounded-md border border-[#E2E8F0] bg-white px-2.5 py-1.5 text-xs font-medium text-[#64748B] hover:text-[#0F172A]"
          >
            <RefreshCw className="h-3.5 w-3.5" /> Refresh
          </button>
          <Link
            to="/billing?type=SALES"
            className="inline-flex items-center gap-1.5 rounded-md bg-[#047857] px-3 py-1.5 text-xs font-medium text-white hover:bg-emerald-800"
          >
            <Plus className="h-3.5 w-3.5" /> New Sales Invoice
          </Link>
          <Link
            to="/billing?type=PURCHASE"
            className="inline-flex items-center gap-1.5 rounded-md bg-[#2563EB] px-3 py-1.5 text-xs font-medium text-white hover:bg-blue-700"
          >
            <Plus className="h-3.5 w-3.5" /> New Purchase Bill
          </Link>
          <Link
            to="/parties"
            className="inline-flex items-center gap-1.5 rounded-md border border-[#E2E8F0] bg-white px-3 py-1.5 text-xs font-medium text-[#0F172A] hover:bg-slate-50"
          >
            <Users className="h-3.5 w-3.5" /> Add Party
          </Link>
          <Link
            to="/items"
            className="inline-flex items-center gap-1.5 rounded-md border border-[#E2E8F0] bg-white px-3 py-1.5 text-xs font-medium text-[#0F172A] hover:bg-slate-50"
          >
            <Package className="h-3.5 w-3.5" /> Add Item
          </Link>
          <Link
            to="/payments"
            className="inline-flex items-center gap-1.5 rounded-md border border-[#E2E8F0] bg-white px-3 py-1.5 text-xs font-medium text-[#0F172A] hover:bg-slate-50"
          >
            <IndianRupee className="h-3.5 w-3.5" /> Record Payment
          </Link>
        </div>
      </div>

      {error && <ErrorBanner message={error} onRetry={loadDashboard} />}

      {/* 5 Live KPI Cards */}
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-5">
        {loading && !summary ? (
          Array.from({ length: 5 }).map((_, i) => (
            <div
              key={i}
              data-testid="kpi-skeleton"
              className="h-20 animate-pulse rounded-lg border border-[#E2E8F0] bg-white p-3.5"
            >
              <div className="h-3 w-24 rounded bg-slate-200" />
              <div className="mt-3 h-5 w-32 rounded bg-slate-200" />
            </div>
          ))
        ) : (
          <>
            <div className="rounded-lg border border-[#E2E8F0] bg-white p-3.5">
              <div className="text-xs font-medium text-[#64748B]">Today&apos;s Sales</div>
              <Currency
                paise={summary?.today_sales_paise ?? 0}
                className="mt-1.5 block text-lg font-bold text-[#0F172A]"
              />
            </div>
            <div className="rounded-lg border border-[#E2E8F0] bg-white p-3.5">
              <div className="text-xs font-medium text-[#64748B]">
                Today&apos;s Cash &amp; UPI Collections
              </div>
              <Currency
                paise={summary?.today_collections_paise ?? 0}
                className="mt-1.5 block text-lg font-bold text-[#047857]"
              />
            </div>
            <div className="rounded-lg border border-[#E2E8F0] bg-white p-3.5">
              <div className="text-xs font-medium text-[#64748B]">Outstanding Receivables</div>
              <Currency
                paise={summary?.total_receivables_paise ?? 0}
                className="mt-1.5 block text-lg font-bold text-[#2563EB]"
              />
            </div>
            <div className="rounded-lg border border-[#E2E8F0] bg-white p-3.5">
              <div className="text-xs font-medium text-[#64748B]">Outstanding Payables</div>
              <Currency
                paise={summary?.total_payables_paise ?? 0}
                className="mt-1.5 block text-lg font-bold text-[#0F172A]"
              />
            </div>
            <div className="rounded-lg border border-[#E2E8F0] bg-white p-3.5">
              <div className="text-xs font-medium text-[#64748B]">Low-Stock Items</div>
              <div
                className={`font-mono-tabular mt-1.5 text-lg font-bold ${
                  (summary?.low_stock_count ?? 0) > 0 ? 'text-amber-700' : 'text-[#047857]'
                }`}
              >
                {summary?.low_stock_count ?? 0}
              </div>
            </div>
          </>
        )}
      </div>

      {loading ? (
        <LoadingState message="Loading recent activity..." />
      ) : (
        <div className="grid grid-cols-1 gap-5 lg:grid-cols-3">
          {/* Recent Sales Invoices */}
          <div className="rounded-lg border border-[#E2E8F0] bg-white">
            <div className="flex items-center justify-between border-b border-[#E2E8F0] px-4 py-3">
              <h2 className="text-sm font-semibold text-[#0F172A]">Recent Sales Invoices</h2>
              <Link to="/invoices/sales" className="text-xs font-medium text-[#2563EB] hover:underline">
                View all
              </Link>
            </div>
            {recentSales.length === 0 ? (
              <p className="p-4 text-xs text-[#64748B]">No sales invoices yet.</p>
            ) : (
              <div className="divide-y divide-[#E2E8F0]">
                {recentSales.map((inv) => (
                  <Link
                    key={inv.id}
                    to={`/invoices/${inv.id}`}
                    className="flex items-center justify-between px-4 py-2.5 text-xs hover:bg-slate-50"
                  >
                    <div>
                      <div className="font-mono-tabular font-medium text-[#2563EB]">
                        {inv.invoice_number}
                      </div>
                      <div className="text-[#64748B]">
                        {inv.party_name} · {inv.invoice_date}
                      </div>
                    </div>
                    <div className="text-right">
                      <Currency paise={inv.total_paise} className="block font-semibold" />
                      <StatusBadge status={inv.status} />
                    </div>
                  </Link>
                ))}
              </div>
            )}
          </div>

          {/* Recent Purchase Bills */}
          <div className="rounded-lg border border-[#E2E8F0] bg-white">
            <div className="flex items-center justify-between border-b border-[#E2E8F0] px-4 py-3">
              <h2 className="text-sm font-semibold text-[#0F172A]">Recent Purchase Bills</h2>
              <Link to="/invoices/purchases" className="text-xs font-medium text-[#2563EB] hover:underline">
                View all
              </Link>
            </div>
            {recentPurchases.length === 0 ? (
              <p className="p-4 text-xs text-[#64748B]">No purchase bills yet.</p>
            ) : (
              <div className="divide-y divide-[#E2E8F0]">
                {recentPurchases.map((inv) => (
                  <Link
                    key={inv.id}
                    to={`/invoices/${inv.id}`}
                    className="flex items-center justify-between px-4 py-2.5 text-xs hover:bg-slate-50"
                  >
                    <div>
                      <div className="font-mono-tabular font-medium text-[#2563EB]">
                        {inv.invoice_number}
                      </div>
                      <div className="text-[#64748B]">
                        {inv.party_name} · {inv.invoice_date}
                      </div>
                    </div>
                    <div className="text-right">
                      <Currency paise={inv.total_paise} className="block font-semibold" />
                      <StatusBadge status={inv.status} />
                    </div>
                  </Link>
                ))}
              </div>
            )}
          </div>

          {/* Low-Stock Alerts */}
          <div className="rounded-lg border border-[#E2E8F0] bg-white">
            <div className="flex items-center justify-between border-b border-[#E2E8F0] px-4 py-3">
              <div className="flex items-center gap-1.5">
                <AlertTriangle className="h-4 w-4 text-amber-600" />
                <h2 className="text-sm font-semibold text-[#0F172A]">
                  Low-Stock Alerts ({lowStockTotal})
                </h2>
              </div>
              <Link to="/items" className="text-xs font-medium text-[#2563EB] hover:underline">
                Manage
              </Link>
            </div>
            {lowStockItems.length === 0 ? (
              <p className="p-4 text-xs text-[#64748B]">All items are above reorder thresholds.</p>
            ) : (
              <div className="divide-y divide-[#E2E8F0]">
                {lowStockItems.map((it) => (
                  <div
                    key={it.id}
                    className="flex items-center justify-between px-4 py-2.5 text-xs"
                  >
                    <div>
                      <div className="font-medium text-[#0F172A]">{it.name}</div>
                      <div className="font-mono-tabular text-[11px] text-[#64748B]">
                        SKU: {it.sku} · Min: {it.reorder_level_base_qty} {it.base_unit_name}
                      </div>
                    </div>
                    <div className="font-mono-tabular font-semibold text-amber-700">
                      {it.stock.base_qty} {it.base_unit_name}
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
};
