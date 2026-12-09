import React, { useCallback, useEffect, useState } from 'react';
import { Download, Printer, Search, Filter } from 'lucide-react';
import { api, ApiError } from '../lib/api';
import { downloadCSV } from '../lib/csv';
import { formatPaise, paiseToInputString } from '../lib/money';
import { stateNameByCode } from '../lib/states';
import { useAppContext } from '../features/auth/AuthContext';
import { Currency } from '../components/Currency';
import { StatusBadge } from '../components/StatusBadge';
import { SearchableSelect } from '../components/SearchableSelect';
import { EmptyState, ErrorBanner, LoadingState } from '../components/Feedback';
import type {
  GSTSummaryReport,
  PartyStatementReport,
  PartyWithBalance,
  StockSummaryReport,
} from '../types/api';

type ReportTab = 'gst' | 'party' | 'stock';

function defaultMonthRange(): { from: string; to: string } {
  const now = new Date();
  const y = now.getFullYear();
  const m = String(now.getMonth() + 1).padStart(2, '0');
  const d = String(now.getDate()).padStart(2, '0');
  return { from: `${y}-${m}-01`, to: `${y}-${m}-${d}` };
}

export const ReportsPage: React.FC = () => {
  const { company } = useAppContext();
  const [activeTab, setActiveTab] = useState<ReportTab>('gst');

  // GST Summary state
  const initRange = defaultMonthRange();
  const [gstFrom, setGstFrom] = useState(initRange.from);
  const [gstTo, setGstTo] = useState(initRange.to);
  const [gstReport, setGstReport] = useState<GSTSummaryReport | null>(null);
  const [gstLoading, setGstLoading] = useState(false);
  const [gstError, setGstError] = useState('');

  // Party Ledger Statement state
  const [parties, setParties] = useState<PartyWithBalance[]>([]);
  const [selectedParty, setSelectedParty] = useState<PartyWithBalance | null>(null);
  const [stmtFrom, setStmtFrom] = useState(initRange.from);
  const [stmtTo, setStmtTo] = useState(initRange.to);
  const [stmtReport, setStmtReport] = useState<PartyStatementReport | null>(null);
  const [stmtLoading, setStmtLoading] = useState(false);
  const [stmtError, setStmtError] = useState('');

  // Stock Valuation Summary state
  const [stockReport, setStockReport] = useState<StockSummaryReport | null>(null);
  const [stockLoading, setStockLoading] = useState(false);
  const [stockError, setStockError] = useState('');
  const [stockSearch, setStockSearch] = useState('');
  const [lowStockOnly, setLowStockOnly] = useState(false);

  const loadGST = useCallback(async () => {
    setGstLoading(true);
    setGstError('');
    try {
      const res = await api.getGSTSummary(gstFrom, gstTo);
      setGstReport(res);
    } catch (err) {
      setGstError(err instanceof ApiError ? err.message : 'Failed to load GST summary');
    } finally {
      setGstLoading(false);
    }
  }, [gstFrom, gstTo]);

  const loadParties = useCallback(async (q = '') => {
    try {
      const res = await api.listParties({ q: q || undefined, page: 1, page_size: 50 });
      setParties(res.items);
    } catch {
      // ignore
    }
  }, []);

  const loadStatement = useCallback(async () => {
    if (!selectedParty) {
      setStmtError('Select a customer or supplier first.');
      return;
    }
    setStmtLoading(true);
    setStmtError('');
    try {
      const res = await api.getPartyStatement(selectedParty.id, stmtFrom, stmtTo);
      setStmtReport(res);
    } catch (err) {
      setStmtError(err instanceof ApiError ? err.message : 'Failed to load party statement');
    } finally {
      setStmtLoading(false);
    }
  }, [selectedParty, stmtFrom, stmtTo]);

  const loadStockSummary = useCallback(async () => {
    setStockLoading(true);
    setStockError('');
    try {
      const res = await api.getStockSummary();
      setStockReport(res);
    } catch (err) {
      setStockError(err instanceof ApiError ? err.message : 'Failed to load stock summary');
    } finally {
      setStockLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadGST();
    void loadParties();
  }, [loadGST, loadParties]);

  useEffect(() => {
    if (activeTab === 'stock' && !stockReport && !stockLoading) {
      void loadStockSummary();
    }
  }, [activeTab, stockReport, stockLoading, loadStockSummary]);

  const filteredStockItems = (stockReport?.items ?? []).filter((it) => {
    if (lowStockOnly && !it.low_stock) return false;
    const q = stockSearch.trim().toLowerCase();
    if (!q) return true;
    return (
      it.item_name.toLowerCase().includes(q) ||
      it.sku.toLowerCase().includes(q) ||
      it.hsn_code.toLowerCase().includes(q)
    );
  });

  const exportGSTCSV = () => {
    if (!gstReport) return;
    downloadCSV(
      `gst-summary-${gstReport.from_date}-to-${gstReport.to_date}.csv`,
      ['HSN Code', 'Taxable (INR)', 'CGST (INR)', 'SGST (INR)', 'IGST (INR)', 'Total Tax (INR)'],
      [
        ...gstReport.gstr1.hsn_breakdown.map((h) => [
          h.hsn_code,
          paiseToInputString(h.taxable_paise),
          paiseToInputString(h.cgst_paise),
          paiseToInputString(h.sgst_paise),
          paiseToInputString(h.igst_paise),
          paiseToInputString(h.total_tax_paise),
        ]),
        [
          'TOTAL',
          paiseToInputString(gstReport.gstr1.total_taxable_paise),
          paiseToInputString(gstReport.gstr1.cgst_paise),
          paiseToInputString(gstReport.gstr1.sgst_paise),
          paiseToInputString(gstReport.gstr1.igst_paise),
          paiseToInputString(gstReport.gstr1.total_tax_paise),
        ],
      ],
    );
  };

  const exportStatementCSV = () => {
    if (!stmtReport) return;
    downloadCSV(
      `party-statement-${stmtReport.party.name.replace(/\s+/g, '_')}-${stmtReport.from_date}-to-${stmtReport.to_date}.csv`,
      ['Date', 'Reference', 'Type', 'Description', 'Debit (INR)', 'Credit (INR)', 'Running Balance (INR)', 'DR/CR'],
      [
        [
          stmtReport.from_date,
          '',
          'OPENING',
          'Opening Balance',
          '',
          '',
          paiseToInputString(stmtReport.opening_balance_paise),
          stmtReport.opening_balance_type,
        ],
        ...stmtReport.transactions.map((t) => [
          t.date,
          t.reference_number,
          t.transaction_type,
          t.description,
          paiseToInputString(t.debit_paise),
          paiseToInputString(t.credit_paise),
          paiseToInputString(t.running_balance_paise),
          t.balance_type,
        ]),
        [
          stmtReport.to_date,
          '',
          'CLOSING',
          'Closing Balance',
          '',
          '',
          paiseToInputString(stmtReport.closing_balance_paise),
          stmtReport.closing_balance_type,
        ],
      ],
    );
  };

  const exportStockCSV = () => {
    downloadCSV(
      `stock-valuation-summary.csv`,
      ['Item Name', 'SKU', 'HSN', 'Quantity', 'Unit', 'Unit Cost (INR)', 'Total Valuation (INR)', 'Status'],
      filteredStockItems.map((it) => [
        it.item_name,
        it.sku,
        it.hsn_code,
        it.current_stock_qty,
        it.unit,
        paiseToInputString(it.unit_cost_paise),
        paiseToInputString(it.total_valuation_paise),
        it.low_stock ? 'LOW STOCK' : 'OK',
      ]),
    );
  };

  return (
    <div className="space-y-4">
      <div className="no-print flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold text-[#0F172A]">Reports</h1>
          <p className="text-xs text-[#64748B]">
            GST accounting summaries, chronological party statements, and inventory valuation.
          </p>
        </div>

        <div className="inline-flex rounded-md border border-[#E2E8F0] bg-white p-0.5 text-xs">
          {(
            [
              ['gst', 'GST Summary'],
              ['party', 'Party Ledger Statement'],
              ['stock', 'Stock Valuation Summary'],
            ] as const
          ).map(([key, label]) => (
            <button
              key={key}
              type="button"
              onClick={() => setActiveTab(key)}
              className={`rounded px-3 py-1.5 font-medium ${
                activeTab === key
                  ? 'bg-[#047857] text-white'
                  : 'text-[#64748B] hover:text-[#0F172A]'
              }`}
            >
              {label}
            </button>
          ))}
        </div>
      </div>

      {/* TAB 1: GST SUMMARY */}
      {activeTab === 'gst' && (
        <div className="space-y-4">
          <div className="flex flex-wrap items-end justify-between gap-3 rounded-lg border border-[#E2E8F0] bg-white p-3.5">
            <div className="flex flex-wrap items-end gap-3">
              <div>
                <label className="block text-xs font-medium text-[#0F172A]">From Date</label>
                <input
                  type="date"
                  value={gstFrom}
                  onChange={(e) => setGstFrom(e.target.value)}
                  className="font-mono-tabular mt-1 rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm"
                />
              </div>
              <div>
                <label className="block text-xs font-medium text-[#0F172A]">To Date</label>
                <input
                  type="date"
                  value={gstTo}
                  onChange={(e) => setGstTo(e.target.value)}
                  className="font-mono-tabular mt-1 rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm"
                />
              </div>
              <button
                type="button"
                onClick={() => void loadGST()}
                className="inline-flex items-center gap-1.5 rounded-md bg-[#047857] px-3.5 py-2 text-xs font-medium text-white hover:bg-emerald-800"
              >
                <Filter className="h-3.5 w-3.5" /> Apply Filter
              </button>
            </div>
            <button
              type="button"
              disabled={!gstReport}
              onClick={exportGSTCSV}
              className="inline-flex items-center gap-1.5 rounded-md border border-[#E2E8F0] bg-white px-3 py-2 text-xs font-medium text-[#0F172A] hover:bg-slate-50 disabled:opacity-40"
            >
              <Download className="h-3.5 w-3.5" /> Export CSV
            </button>
          </div>

          {gstError && <ErrorBanner message={gstError} onRetry={loadGST} />}

          {gstLoading ? (
            <LoadingState message="Calculating GST summary..." />
          ) : gstReport ? (
            <>
              <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
                <div className="rounded-lg border border-[#E2E8F0] bg-white p-4">
                  <h2 className="text-sm font-semibold text-[#0F172A]">
                    GSTR-1 — Outward Supplies
                  </h2>
                  <p className="text-[11px] text-[#64748B]">
                    Accounting summary from finalized sales invoices ({gstReport.from_date} to {gstReport.to_date}).
                  </p>
                  <div className="mt-3 space-y-1.5 text-xs">
                    <div className="flex justify-between">
                      <span className="text-[#64748B]">Total Taxable Value</span>
                      <Currency paise={gstReport.gstr1.total_taxable_paise} className="font-semibold" />
                    </div>
                    <div className="flex justify-between">
                      <span className="text-[#64748B]">CGST</span>
                      <Currency paise={gstReport.gstr1.cgst_paise} />
                    </div>
                    <div className="flex justify-between">
                      <span className="text-[#64748B]">SGST</span>
                      <Currency paise={gstReport.gstr1.sgst_paise} />
                    </div>
                    <div className="flex justify-between">
                      <span className="text-[#64748B]">IGST</span>
                      <Currency paise={gstReport.gstr1.igst_paise} />
                    </div>
                    <div className="flex justify-between border-t border-[#E2E8F0] pt-2 font-semibold">
                      <span>Total Tax</span>
                      <Currency paise={gstReport.gstr1.total_tax_paise} />
                    </div>
                  </div>
                </div>

                <div className="rounded-lg border border-[#E2E8F0] bg-white p-4">
                  <h2 className="text-sm font-semibold text-[#0F172A]">
                    GSTR-3B — Outward Tax Summary
                  </h2>
                  <p className="text-[11px] text-[#64748B]">
                    Summary of outward taxable supplies and tax liabilities for internal accounting review.
                  </p>
                  <div className="mt-3 space-y-1.5 text-xs">
                    <div className="flex justify-between">
                      <span className="text-[#64748B]">Outward Taxable Supplies</span>
                      <Currency paise={gstReport.gstr3b.outward_taxable_supplies_paise} className="font-semibold" />
                    </div>
                    <div className="flex justify-between">
                      <span className="text-[#64748B]">Total CGST</span>
                      <Currency paise={gstReport.gstr3b.cgst_paise} />
                    </div>
                    <div className="flex justify-between">
                      <span className="text-[#64748B]">Total SGST</span>
                      <Currency paise={gstReport.gstr3b.sgst_paise} />
                    </div>
                    <div className="flex justify-between">
                      <span className="text-[#64748B]">Total IGST</span>
                      <Currency paise={gstReport.gstr3b.igst_paise} />
                    </div>
                    <div className="flex justify-between border-t border-[#E2E8F0] pt-2 font-semibold">
                      <span>Total Tax Liability</span>
                      <Currency paise={gstReport.gstr3b.total_tax_paise} />
                    </div>
                  </div>
                </div>
              </div>

              <div className="overflow-hidden rounded-lg border border-[#E2E8F0] bg-white">
                <div className="border-b border-[#E2E8F0] px-4 py-2.5 text-xs font-semibold text-[#0F172A]">
                  HSN-Wise Tax Breakdown
                </div>
                {gstReport.gstr1.hsn_breakdown.length === 0 ? (
                  <p className="p-4 text-xs text-[#64748B]">No finalized sales in selected date range.</p>
                ) : (
                  <div className="overflow-x-auto">
                    <table className="w-full text-left text-xs">
                      <thead className="border-b border-[#E2E8F0] bg-[#F8FAFC] font-medium text-[#64748B]">
                        <tr>
                          <th className="px-4 py-2">HSN Code</th>
                          <th className="px-4 py-2 text-right">Taxable Value</th>
                          <th className="px-4 py-2 text-right">CGST</th>
                          <th className="px-4 py-2 text-right">SGST</th>
                          <th className="px-4 py-2 text-right">IGST</th>
                          <th className="px-4 py-2 text-right">Total Tax</th>
                        </tr>
                      </thead>
                      <tbody className="divide-y divide-[#E2E8F0]">
                        {gstReport.gstr1.hsn_breakdown.map((row) => (
                          <tr key={row.hsn_code} className="hover:bg-slate-50">
                            <td className="font-mono-tabular px-4 py-2 font-medium">{row.hsn_code}</td>
                            <td className="px-4 py-2 text-right"><Currency paise={row.taxable_paise} /></td>
                            <td className="px-4 py-2 text-right"><Currency paise={row.cgst_paise} /></td>
                            <td className="px-4 py-2 text-right"><Currency paise={row.sgst_paise} /></td>
                            <td className="px-4 py-2 text-right"><Currency paise={row.igst_paise} /></td>
                            <td className="px-4 py-2 text-right font-semibold"><Currency paise={row.total_tax_paise} /></td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}
              </div>
            </>
          ) : null}
        </div>
      )}

      {/* TAB 2: PARTY LEDGER STATEMENT */}
      {activeTab === 'party' && (
        <div className="space-y-4">
          <div className="no-print flex flex-wrap items-end justify-between gap-3 rounded-lg border border-[#E2E8F0] bg-white p-3.5">
            <div className="grid flex-1 grid-cols-1 gap-3 md:grid-cols-4">
              <div className="md:col-span-2">
                <label className="mb-1 block text-xs font-medium text-[#0F172A]">
                  Customer / Supplier
                </label>
                <SearchableSelect<PartyWithBalance>
                  value={selectedParty?.id ?? null}
                  placeholder="Select party..."
                  onSearchChange={(q) => void loadParties(q)}
                  onSelect={(opt) => setSelectedParty(opt.data)}
                  options={parties.map((p) => ({
                    value: p.id,
                    label: p.name,
                    sublabel: `${p.party_type.toUpperCase()} · ${p.gstin || p.phone || p.state_code}`,
                    data: p,
                  }))}
                />
              </div>
              <div>
                <label className="block text-xs font-medium text-[#0F172A]">From Date</label>
                <input
                  type="date"
                  value={stmtFrom}
                  onChange={(e) => setStmtFrom(e.target.value)}
                  className="font-mono-tabular mt-1 w-full rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm"
                />
              </div>
              <div>
                <label className="block text-xs font-medium text-[#0F172A]">To Date</label>
                <input
                  type="date"
                  value={stmtTo}
                  onChange={(e) => setStmtTo(e.target.value)}
                  className="font-mono-tabular mt-1 w-full rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm"
                />
              </div>
            </div>

            <div className="flex items-center gap-2">
              <button
                type="button"
                onClick={() => void loadStatement()}
                className="inline-flex items-center gap-1.5 rounded-md bg-[#047857] px-3.5 py-2 text-xs font-medium text-white hover:bg-emerald-800"
              >
                <Filter className="h-3.5 w-3.5" /> Apply Filter
              </button>
              <button
                type="button"
                disabled={!stmtReport}
                onClick={() => window.print()}
                className="inline-flex items-center gap-1.5 rounded-md border border-[#E2E8F0] bg-white px-3 py-2 text-xs font-medium text-[#0F172A] hover:bg-slate-50 disabled:opacity-40"
              >
                <Printer className="h-3.5 w-3.5" /> Print
              </button>
              <button
                type="button"
                disabled={!stmtReport}
                onClick={exportStatementCSV}
                className="inline-flex items-center gap-1.5 rounded-md border border-[#E2E8F0] bg-white px-3 py-2 text-xs font-medium text-[#0F172A] hover:bg-slate-50 disabled:opacity-40"
              >
                <Download className="h-3.5 w-3.5" /> Export CSV
              </button>
            </div>
          </div>

          {stmtError && <ErrorBanner message={stmtError} />}

          {stmtLoading ? (
            <LoadingState message="Loading party statement..." />
          ) : !stmtReport ? (
            <EmptyState
              title="Select a party and date range"
              description="Choose a customer or supplier and click Apply Filter to generate a chronological ledger statement."
            />
          ) : (
            <div className="print-sheet rounded-lg border border-[#E2E8F0] bg-white p-6">
              <div className="flex flex-wrap items-start justify-between gap-4 border-b border-[#E2E8F0] pb-4">
                <div>
                  <h2 className="text-base font-bold text-[#0F172A]">
                    {company?.name ?? 'GoLedgerly'}
                  </h2>
                  {company?.gstin && (
                    <p className="font-mono-tabular text-xs text-[#64748B]">
                      GSTIN: {company.gstin}
                    </p>
                  )}
                </div>
                <div className="text-right">
                  <div className="text-sm font-bold uppercase text-[#0F172A]">
                    Party Ledger Statement
                  </div>
                  <div className="font-mono-tabular text-xs text-[#64748B]">
                    {stmtReport.from_date} to {stmtReport.to_date}
                  </div>
                </div>
              </div>

              <div className="mt-4 flex flex-wrap items-center justify-between gap-4 rounded bg-[#F8FAFC] p-3 text-xs">
                <div>
                  <div className="font-semibold text-[#0F172A]">{stmtReport.party.name}</div>
                  <div className="font-mono-tabular text-[#64748B]">
                    {stmtReport.party.gstin || 'Unregistered'} · {stmtReport.party.state_code} ({stateNameByCode(stmtReport.party.state_code)})
                  </div>
                </div>
                <div className="flex gap-6">
                  <div>
                    <div className="text-[11px] text-[#64748B]">Opening Balance</div>
                    <div className="font-mono-tabular font-semibold">
                      {formatPaise(stmtReport.opening_balance_paise)} {stmtReport.opening_balance_type}
                    </div>
                  </div>
                  <div>
                    <div className="text-[11px] text-[#64748B]">Closing Balance</div>
                    <div className="font-mono-tabular font-semibold text-[#047857]">
                      {formatPaise(stmtReport.closing_balance_paise)} {stmtReport.closing_balance_type}
                    </div>
                  </div>
                </div>
              </div>

              <div className="mt-4 overflow-x-auto">
                <table className="w-full text-left text-xs">
                  <thead className="border-b border-[#E2E8F0] bg-[#F8FAFC] font-medium text-[#64748B]">
                    <tr>
                      <th className="px-3 py-2">Date</th>
                      <th className="px-3 py-2">Ref #</th>
                      <th className="px-3 py-2">Type</th>
                      <th className="px-3 py-2">Description</th>
                      <th className="px-3 py-2 text-right">Debit</th>
                      <th className="px-3 py-2 text-right">Credit</th>
                      <th className="px-3 py-2 text-right">Balance</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-[#E2E8F0]">
                    <tr className="bg-slate-50/70 font-medium">
                      <td className="font-mono-tabular px-3 py-2">{stmtReport.from_date}</td>
                      <td className="px-3 py-2">—</td>
                      <td className="px-3 py-2">OPENING</td>
                      <td className="px-3 py-2">Opening Balance</td>
                      <td className="px-3 py-2 text-right">—</td>
                      <td className="px-3 py-2 text-right">—</td>
                      <td className="font-mono-tabular px-3 py-2 text-right">
                        {formatPaise(stmtReport.opening_balance_paise)} {stmtReport.opening_balance_type}
                      </td>
                    </tr>
                    {stmtReport.transactions.map((t, idx) => (
                      <tr key={`${t.reference_number}-${idx}`}>
                        <td className="font-mono-tabular px-3 py-2">{t.date}</td>
                        <td className="font-mono-tabular px-3 py-2">{t.reference_number}</td>
                        <td className="px-3 py-2 uppercase text-[#64748B]">{t.transaction_type}</td>
                        <td className="px-3 py-2">{t.description}</td>
                        <td className="px-3 py-2 text-right">
                          {t.debit_paise > 0 ? <Currency paise={t.debit_paise} /> : '—'}
                        </td>
                        <td className="px-3 py-2 text-right">
                          {t.credit_paise > 0 ? <Currency paise={t.credit_paise} /> : '—'}
                        </td>
                        <td className="font-mono-tabular px-3 py-2 text-right font-medium">
                          {formatPaise(t.running_balance_paise)} {t.balance_type}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          )}
        </div>
      )}

      {/* TAB 3: STOCK VALUATION SUMMARY */}
      {activeTab === 'stock' && (
        <div className="space-y-4">
          {stockReport && (
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
              <div className="rounded-lg border border-[#E2E8F0] bg-white p-3.5">
                <div className="text-xs text-[#64748B]">Total Inventory Valuation</div>
                <Currency
                  paise={stockReport.total_valuation_paise}
                  className="mt-1 block text-lg font-bold text-[#047857]"
                />
              </div>
              <div className="rounded-lg border border-[#E2E8F0] bg-white p-3.5">
                <div className="text-xs text-[#64748B]">Total Active Items</div>
                <div className="font-mono-tabular mt-1 text-lg font-bold text-[#0F172A]">
                  {stockReport.total_item_count}
                </div>
              </div>
              <div className="rounded-lg border border-[#E2E8F0] bg-white p-3.5">
                <div className="text-xs text-[#64748B]">Low-Stock Items</div>
                <div className="font-mono-tabular mt-1 text-lg font-bold text-amber-700">
                  {stockReport.low_stock_item_count}
                </div>
              </div>
            </div>
          )}

          <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-[#E2E8F0] bg-white p-3">
            <div className="flex flex-wrap items-center gap-3">
              <div className="relative min-w-[240px]">
                <Search className="pointer-events-none absolute left-2.5 top-2.5 h-4 w-4 text-[#64748B]" />
                <input
                  type="text"
                  value={stockSearch}
                  onChange={(e) => setStockSearch(e.target.value)}
                  placeholder="Filter by item, SKU, or HSN..."
                  className="w-full rounded-md border border-[#E2E8F0] py-1.5 pl-8 pr-3 text-sm"
                />
              </div>
              <label className="inline-flex cursor-pointer items-center gap-2 text-sm">
                <input
                  type="checkbox"
                  checked={lowStockOnly}
                  onChange={(e) => setLowStockOnly(e.target.checked)}
                  className="h-4 w-4 rounded border-[#E2E8F0] text-[#047857]"
                />
                <span>Low-stock only</span>
              </label>
            </div>
            <button
              type="button"
              disabled={filteredStockItems.length === 0}
              onClick={exportStockCSV}
              className="inline-flex items-center gap-1.5 rounded-md border border-[#E2E8F0] bg-white px-3 py-1.5 text-xs font-medium text-[#0F172A] hover:bg-slate-50 disabled:opacity-40"
            >
              <Download className="h-3.5 w-3.5" /> Export CSV
            </button>
          </div>

          {stockError && <ErrorBanner message={stockError} onRetry={loadStockSummary} />}

          {stockLoading ? (
            <LoadingState message="Calculating stock valuation..." />
          ) : filteredStockItems.length === 0 ? (
            <EmptyState title="No matching items" description="Adjust your filters or add items." />
          ) : (
            <div className="overflow-hidden rounded-lg border border-[#E2E8F0] bg-white">
              <div className="overflow-x-auto">
                <table className="w-full text-left text-xs">
                  <thead className="border-b border-[#E2E8F0] bg-[#F8FAFC] font-medium text-[#64748B]">
                    <tr>
                      <th className="px-4 py-2.5">Item Name</th>
                      <th className="px-4 py-2.5">SKU</th>
                      <th className="px-4 py-2.5">HSN</th>
                      <th className="px-4 py-2.5 text-right">Qty</th>
                      <th className="px-4 py-2.5">Unit</th>
                      <th className="px-4 py-2.5 text-right">Unit Cost</th>
                      <th className="px-4 py-2.5 text-right">Total Valuation</th>
                      <th className="px-4 py-2.5 text-right">Status</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-[#E2E8F0]">
                    {filteredStockItems.map((it) => (
                      <tr key={it.item_id} className="hover:bg-slate-50">
                        <td className="px-4 py-2.5 font-medium text-[#0F172A]">{it.item_name}</td>
                        <td className="font-mono-tabular px-4 py-2.5 text-[#64748B]">{it.sku}</td>
                        <td className="font-mono-tabular px-4 py-2.5 text-[#64748B]">{it.hsn_code || '—'}</td>
                        <td className="font-mono-tabular px-4 py-2.5 text-right font-medium">{it.current_stock_qty}</td>
                        <td className="font-mono-tabular px-4 py-2.5">{it.unit}</td>
                        <td className="px-4 py-2.5 text-right"><Currency paise={it.unit_cost_paise} /></td>
                        <td className="px-4 py-2.5 text-right font-semibold"><Currency paise={it.total_valuation_paise} /></td>
                        <td className="px-4 py-2.5 text-right">
                          {it.low_stock ? (
                            <StatusBadge status="low_stock" />
                          ) : (
                            <StatusBadge status="healthy" />
                          )}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          )}
        </div>
      )}
    </div>
  );
};
