import React, { useCallback, useEffect, useState } from 'react';
import { Save, Loader2, Database, CheckCircle2, AlertCircle } from 'lucide-react';
import { api, ApiError } from '../lib/api';
import { GST_STATES, isValidGSTINFormat } from '../lib/states';
import { useAppContext } from '../features/auth/AuthContext';
import { useToast } from '../components/Toast';
import { ErrorBanner, LoadingState } from '../components/Feedback';
import type { BackupRecord, PurchaseAccountingPolicy, UpdateCompanyRequest } from '../types/api';

export const CompanySettingsPage: React.FC = () => {
  const { company, refreshCompany } = useAppContext();
  const { notify } = useToast();

  const [form, setForm] = useState<UpdateCompanyRequest>({
    name: '',
    trade_name: '',
    gstin: '',
    state_code: '27',
    address: '',
    phone: '',
    email: '',
    fy_start_month: 4,
    invoice_prefix: 'INV-',
    default_invoice_terms: '',
    bank_account_details: '',
    upi_id: '',
    allow_negative_stock: false,
    purchase_accounting_policy: 'inventory',
  });
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  const [backups, setBackups] = useState<BackupRecord[]>([]);
  const [backupsLoading, setBackupsLoading] = useState(false);
  const [backupCreating, setBackupCreating] = useState(false);
  const [backupError, setBackupError] = useState('');

  const loadBackups = useCallback(async () => {
    setBackupsLoading(true);
    setBackupError('');
    try {
      const res = await api.listBackups();
      setBackups(res.items);
    } catch (err) {
      setBackupError(err instanceof ApiError ? err.message : 'Failed to load backup history');
    } finally {
      setBackupsLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadBackups();
  }, [loadBackups]);

  const handleCreateBackup = async () => {
    setBackupCreating(true);
    setBackupError('');
    try {
      const rec = await api.createBackup();
      notify('success', `Backup verified and saved: ${rec.file_name}`);
      await loadBackups();
    } catch (err) {
      const msg = err instanceof ApiError ? err.message : 'Backup failed';
      setBackupError(msg);
      notify('error', msg);
    } finally {
      setBackupCreating(false);
    }
  };

  useEffect(() => {
    (async () => {
      setLoading(true);
      try {
        const c = await api.getCompany();
        setForm({
          name: c.name,
          trade_name: c.trade_name ?? '',
          gstin: c.gstin ?? '',
          state_code: c.state_code,
          address: c.address ?? '',
          phone: c.phone ?? '',
          email: c.email ?? '',
          fy_start_month: c.fy_start_month,
          invoice_prefix: c.invoice_prefix,
          default_invoice_terms: c.default_invoice_terms ?? '',
          bank_account_details: c.bank_account_details ?? '',
          upi_id: c.upi_id ?? '',
          allow_negative_stock: c.allow_negative_stock,
          purchase_accounting_policy: c.purchase_accounting_policy,
        });
      } catch (err) {
        setError(err instanceof ApiError ? err.message : 'Failed to load company settings');
      } finally {
        setLoading(false);
      }
    })();
  }, [company?.id]);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');

    if (!form.name.trim()) {
      setError('Business name is required.');
      return;
    }
    const gstinNorm = (form.gstin ?? '').trim().toUpperCase();
    if (!isValidGSTINFormat(gstinNorm)) {
      setError('Invalid GSTIN format. Expected 15-character GSTIN (e.g., 27AABCS1429B1Z5).');
      return;
    }
    if (gstinNorm && gstinNorm.slice(0, 2) !== form.state_code) {
      setError(`GSTIN prefix (${gstinNorm.slice(0, 2)}) must match selected State (${form.state_code}).`);
      return;
    }

    setSaving(true);
    try {
      await api.updateCompany({ ...form, gstin: gstinNorm });
      await refreshCompany();
      notify('success', 'Company & GST settings saved');
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to update company settings');
    } finally {
      setSaving(false);
    }
  };

  if (loading) return <LoadingState message="Loading company settings..." />;

  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-xl font-semibold text-[#0F172A]">Company & GST Settings</h1>
        <p className="text-xs text-[#64748B]">
          Configure business identity, GST state, invoice numbering prefix, bank/UPI footer, and accounting policy.
        </p>
      </div>

      {error && <ErrorBanner message={error} onDismiss={() => setError('')} />}

      <form
        onSubmit={handleSubmit}
        className="rounded-lg border border-[#E2E8F0] bg-white p-5 shadow-sm"
      >
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          <div>
            <label className="block text-xs font-medium text-[#0F172A]">Business Name *</label>
            <input
              type="text"
              required
              value={form.name}
              onChange={(e) => setForm({ ...form, name: e.target.value })}
              className="mt-1 w-full rounded-md border border-[#E2E8F0] px-3 py-2 text-sm focus:border-[#047857] focus:outline-none focus:ring-1 focus:ring-[#047857]"
            />
          </div>

          <div>
            <label className="block text-xs font-medium text-[#0F172A]">Trade Name</label>
            <input
              type="text"
              value={form.trade_name}
              onChange={(e) => setForm({ ...form, trade_name: e.target.value })}
              className="mt-1 w-full rounded-md border border-[#E2E8F0] px-3 py-2 text-sm focus:border-[#047857] focus:outline-none focus:ring-1 focus:ring-[#047857]"
            />
          </div>

          <div>
            <label className="block text-xs font-medium text-[#0F172A]">GSTIN</label>
            <input
              type="text"
              maxLength={15}
              value={form.gstin}
              onChange={(e) => setForm({ ...form, gstin: e.target.value.toUpperCase() })}
              placeholder="27AABCS1429B1Z5"
              className="font-mono-tabular mt-1 w-full rounded-md border border-[#E2E8F0] px-3 py-2 text-sm uppercase focus:border-[#047857] focus:outline-none focus:ring-1 focus:ring-[#047857]"
            />
          </div>

          <div>
            <label className="block text-xs font-medium text-[#0F172A]">State *</label>
            <select
              value={form.state_code}
              onChange={(e) => setForm({ ...form, state_code: e.target.value })}
              className="mt-1 w-full rounded-md border border-[#E2E8F0] bg-white px-3 py-2 text-sm focus:border-[#047857] focus:outline-none focus:ring-1 focus:ring-[#047857]"
            >
              {GST_STATES.map((st) => (
                <option key={st.code} value={st.code}>
                  {st.code} — {st.name}
                </option>
              ))}
            </select>
          </div>

          <div>
            <label className="block text-xs font-medium text-[#0F172A]">Phone</label>
            <input
              type="text"
              value={form.phone}
              onChange={(e) => setForm({ ...form, phone: e.target.value })}
              className="font-mono-tabular mt-1 w-full rounded-md border border-[#E2E8F0] px-3 py-2 text-sm focus:border-[#047857] focus:outline-none focus:ring-1 focus:ring-[#047857]"
            />
          </div>

          <div>
            <label className="block text-xs font-medium text-[#0F172A]">Email</label>
            <input
              type="email"
              value={form.email}
              onChange={(e) => setForm({ ...form, email: e.target.value })}
              className="mt-1 w-full rounded-md border border-[#E2E8F0] px-3 py-2 text-sm focus:border-[#047857] focus:outline-none focus:ring-1 focus:ring-[#047857]"
            />
          </div>

          <div className="md:col-span-2">
            <label className="block text-xs font-medium text-[#0F172A]">Business Address</label>
            <textarea
              rows={2}
              value={form.address}
              onChange={(e) => setForm({ ...form, address: e.target.value })}
              className="mt-1 w-full rounded-md border border-[#E2E8F0] px-3 py-2 text-sm focus:border-[#047857] focus:outline-none focus:ring-1 focus:ring-[#047857]"
            />
          </div>

          <div>
            <label className="block text-xs font-medium text-[#0F172A]">Invoice Prefix</label>
            <input
              type="text"
              value={form.invoice_prefix}
              onChange={(e) => setForm({ ...form, invoice_prefix: e.target.value })}
              className="font-mono-tabular mt-1 w-full rounded-md border border-[#E2E8F0] px-3 py-2 text-sm focus:border-[#047857] focus:outline-none focus:ring-1 focus:ring-[#047857]"
            />
          </div>

          <div>
            <label className="block text-xs font-medium text-[#0F172A]">Financial Year Start Month</label>
            <select
              value={form.fy_start_month}
              onChange={(e) => setForm({ ...form, fy_start_month: Number(e.target.value) })}
              className="mt-1 w-full rounded-md border border-[#E2E8F0] bg-white px-3 py-2 text-sm focus:border-[#047857] focus:outline-none focus:ring-1 focus:ring-[#047857]"
            >
              <option value={4}>April (Indian FY)</option>
              <option value={1}>January (Calendar Year)</option>
            </select>
          </div>

          <div>
            <label className="block text-xs font-medium text-[#0F172A]">UPI ID (Invoice Footer)</label>
            <input
              type="text"
              value={form.upi_id}
              onChange={(e) => setForm({ ...form, upi_id: e.target.value })}
              placeholder="business@upi"
              className="font-mono-tabular mt-1 w-full rounded-md border border-[#E2E8F0] px-3 py-2 text-sm focus:border-[#047857] focus:outline-none focus:ring-1 focus:ring-[#047857]"
            />
          </div>

          <div>
            <label className="block text-xs font-medium text-[#0F172A]">Purchase Accounting Policy</label>
            <select
              value={form.purchase_accounting_policy}
              onChange={(e) =>
                setForm({
                  ...form,
                  purchase_accounting_policy: e.target.value as PurchaseAccountingPolicy,
                })
              }
              className="mt-1 w-full rounded-md border border-[#E2E8F0] bg-white px-3 py-2 text-sm focus:border-[#047857] focus:outline-none focus:ring-1 focus:ring-[#047857]"
            >
              <option value="inventory">Debit Inventory Account (Perpetual)</option>
              <option value="purchase">Debit Purchase Account (Periodic)</option>
            </select>
          </div>

          <div className="md:col-span-2">
            <label className="block text-xs font-medium text-[#0F172A]">
              Bank Account Details (Invoice Footer)
            </label>
            <textarea
              rows={2}
              value={form.bank_account_details}
              onChange={(e) => setForm({ ...form, bank_account_details: e.target.value })}
              placeholder="Bank Name, A/C No, IFSC, Branch"
              className="mt-1 w-full rounded-md border border-[#E2E8F0] px-3 py-2 text-sm focus:border-[#047857] focus:outline-none focus:ring-1 focus:ring-[#047857]"
            />
          </div>

          <div className="md:col-span-2">
            <label className="block text-xs font-medium text-[#0F172A]">Default Invoice Terms</label>
            <textarea
              rows={2}
              value={form.default_invoice_terms}
              onChange={(e) => setForm({ ...form, default_invoice_terms: e.target.value })}
              className="mt-1 w-full rounded-md border border-[#E2E8F0] px-3 py-2 text-sm focus:border-[#047857] focus:outline-none focus:ring-1 focus:ring-[#047857]"
            />
          </div>

          <div className="md:col-span-2">
            <label className="inline-flex cursor-pointer items-center gap-2 text-sm text-[#0F172A]">
              <input
                type="checkbox"
                checked={form.allow_negative_stock}
                onChange={(e) => setForm({ ...form, allow_negative_stock: e.target.checked })}
                className="h-4 w-4 rounded border-[#E2E8F0] text-[#047857] focus:ring-[#047857]"
              />
              <span>Allow negative stock on sales finalization and stock adjustments</span>
            </label>
          </div>
        </div>

        <div className="mt-5 flex justify-end border-t border-[#E2E8F0] pt-4">
          <button
            type="submit"
            disabled={saving}
            className="inline-flex items-center gap-2 rounded-md bg-[#047857] px-4 py-2 text-sm font-medium text-white hover:bg-emerald-800 disabled:opacity-50"
          >
            {saving ? <Loader2 className="h-4 w-4 animate-spin" /> : <Save className="h-4 w-4" />}
            Save Settings
          </button>
        </div>
      </form>

      {/* Database Backups Card */}
      <div className="rounded-lg border border-[#E2E8F0] bg-white p-5 shadow-sm">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[#E2E8F0] pb-3">
          <div className="flex items-center gap-2">
            <Database className="h-4 w-4 text-[#047857]" />
            <div>
              <h2 className="text-base font-semibold text-[#0F172A]">Database Backups</h2>
              <p className="text-xs text-[#64748B]">
                Online SQLite snapshots verified with PRAGMA integrity_check and SHA-256.
              </p>
            </div>
          </div>

          <button
            type="button"
            disabled={backupCreating}
            onClick={() => void handleCreateBackup()}
            className="inline-flex items-center gap-2 rounded-md bg-[#047857] px-3.5 py-2 text-xs font-medium text-white hover:bg-emerald-800 disabled:opacity-50"
          >
            {backupCreating ? (
              <Loader2 className="h-3.5 w-3.5 animate-spin" />
            ) : (
              <Database className="h-3.5 w-3.5" />
            )}
            Backup Database Now
          </button>
        </div>

        {backupError && (
          <div className="mt-3">
            <ErrorBanner message={backupError} onDismiss={() => setBackupError('')} />
          </div>
        )}

        <div className="mt-4">
          {backupsLoading ? (
            <LoadingState message="Loading backup history..." />
          ) : backups.length === 0 ? (
            <p className="py-4 text-center text-xs text-[#64748B]">
              No backups recorded yet. Click &ldquo;Backup Database Now&rdquo; to create a verified snapshot.
            </p>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead className="border-b border-[#E2E8F0] bg-[#F8FAFC] font-medium text-[#64748B]">
                  <tr>
                    <th className="px-3 py-2">Filename</th>
                    <th className="px-3 py-2">Type</th>
                    <th className="px-3 py-2">Created</th>
                    <th className="px-3 py-2 text-right">Size</th>
                    <th className="px-3 py-2 text-right">Verification</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[#E2E8F0]">
                  {backups.map((b) => (
                    <tr key={b.id}>
                      <td className="font-mono-tabular px-3 py-2 font-medium text-[#0F172A]">
                        {b.file_name}
                      </td>
                      <td className="px-3 py-2 uppercase text-[#64748B]">{b.backup_type}</td>
                      <td className="font-mono-tabular px-3 py-2 text-[#64748B]">
                        {b.created_at ? b.created_at.slice(0, 19).replace('T', ' ') : '—'}
                      </td>
                      <td className="font-mono-tabular px-3 py-2 text-right">
                        {(b.size_bytes / 1024).toFixed(1)} KB
                      </td>
                      <td className="px-3 py-2 text-right">
                        {b.status === 'success' && b.integrity_ok ? (
                          <span className="inline-flex items-center gap-1 text-emerald-700">
                            <CheckCircle2 className="h-3.5 w-3.5" /> Verified
                          </span>
                        ) : (
                          <span className="inline-flex items-center gap-1 text-rose-700">
                            <AlertCircle className="h-3.5 w-3.5" /> Failed
                          </span>
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      </div>
    </div>
  );
};
