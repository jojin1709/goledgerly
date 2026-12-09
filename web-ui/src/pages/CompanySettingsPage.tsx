import React, { useCallback, useEffect, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import {
  Save,
  Loader2,
  Database,
  CheckCircle2,
  AlertCircle,
  Sun,
  Moon,
  Monitor,
  FolderOpen,
  Download,
  RefreshCw,
  ShieldCheck,
  FileText,
  Lock,
  ExternalLink,
  Heart,
  User,
} from 'lucide-react';
import { api, ApiError } from '../lib/api';
import { GST_STATES, isValidGSTINFormat } from '../lib/states';
import { getThemeMode, setThemeMode, type ThemeMode } from '../lib/theme';
import { useAppContext } from '../features/auth/AuthContext';
import { useToast } from '../components/Toast';
import { ErrorBanner, LoadingState } from '../components/Feedback';
import type {
  BackupRecord,
  PurchaseAccountingPolicy,
  SystemInfo,
  UpdateCompanyRequest,
  UpdateInfo,
} from '../types/api';

type SettingsTab = 'company' | 'appearance' | 'updates' | 'legal';

export const CompanySettingsPage: React.FC = () => {
  const { company, refreshCompany } = useAppContext();
  const { notify } = useToast();
  const [searchParams, setSearchParams] = useSearchParams();
  const initialTab = (searchParams.get('tab') as SettingsTab) || 'company';
  const [activeTab, setActiveTab] = useState<SettingsTab>(
    ['company', 'appearance', 'updates', 'legal'].includes(initialTab) ? initialTab : 'company',
  );

  useEffect(() => {
    const t = searchParams.get('tab') as SettingsTab | null;
    if (t && ['company', 'appearance', 'updates', 'legal'].includes(t)) {
      setActiveTab(t);
    }
  }, [searchParams]);

  const switchTab = (tab: SettingsTab) => {
    setActiveTab(tab);
    setSearchParams(tab === 'company' ? {} : { tab });
  };

  const [theme, setTheme] = useState<ThemeMode>(() => getThemeMode());
  const [sysInfo, setSysInfo] = useState<SystemInfo | null>(null);
  const [updateInfo, setUpdateInfo] = useState<UpdateInfo | null>(null);
  const [checkingUpdate, setCheckingUpdate] = useState(false);
  const [applyingUpdate, setApplyingUpdate] = useState(false);
  const [updateError, setUpdateError] = useState('');

  useEffect(() => {
    api.getSystemInfo().then(setSysInfo).catch(() => {});
  }, []);

  const handleThemeChange = (mode: ThemeMode) => {
    setThemeMode(mode);
    setTheme(mode);
    notify('success', `Theme set to ${mode}`);
  };

  const handleCheckUpdate = async () => {
    setCheckingUpdate(true);
    setUpdateError('');
    try {
      const info = await api.checkUpdate();
      setUpdateInfo(info);
      if (!info.update_available) {
        notify('success', `GoLedgerly v${info.current_version} is up to date.`);
      }
    } catch (err) {
      setUpdateError(err instanceof ApiError ? err.message : 'Unable to reach GitHub Releases. Check your internet connection.');
    } finally {
      setCheckingUpdate(false);
    }
  };

  const handleApplyUpdate = async () => {
    if (!updateInfo?.download_url || !updateInfo.asset_name) return;
    setApplyingUpdate(true);
    setUpdateError('');
    try {
      const res = await api.applyUpdate(updateInfo.download_url, updateInfo.asset_name);
      notify('success', res.message);
    } catch (err) {
      setUpdateError(err instanceof ApiError ? err.message : 'Failed to install update');
      setApplyingUpdate(false);
    }
  };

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
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold text-[#0F172A]">Settings &amp; About</h1>
          <p className="text-xs text-[#64748B]">
            Company &amp; GST configuration, dark mode, data storage paths, auto-updates, and legal policies.
          </p>
        </div>
        {sysInfo && (
          <span className="font-mono-tabular rounded border border-[#E2E8F0] bg-white px-2.5 py-1 text-xs text-[#64748B]">
            v{sysInfo.version} · {sysInfo.license}
          </span>
        )}
      </div>

      {/* Settings Navigation Tabs */}
      <div className="flex flex-wrap gap-1.5 border-b border-[#E2E8F0] pb-2">
        {(
          [
            { id: 'company', label: 'Company, GST & Backups' },
            { id: 'appearance', label: 'Appearance & Storage' },
            { id: 'updates', label: 'App Updates' },
            { id: 'legal', label: 'Terms, Policies & Developer' },
          ] as const
        ).map((tab) => (
          <button
            key={tab.id}
            type="button"
            onClick={() => switchTab(tab.id)}
            className={`rounded-md px-3 py-1.5 text-xs font-medium transition-colors ${
              activeTab === tab.id
                ? 'bg-[#047857] text-white'
                : 'bg-white text-[#64748B] border border-[#E2E8F0] hover:bg-slate-50 hover:text-[#0F172A]'
            }`}
          >
            {tab.label}
          </button>
        ))}
      </div>

      {activeTab === 'company' && (
        <>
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
        </>
      )}

      {activeTab === 'appearance' && (
        <div className="space-y-5">
          {/* Theme / Dark Mode */}
          <div className="rounded-lg border border-[#E2E8F0] bg-white p-5 shadow-sm">
            <h2 className="text-base font-semibold text-[#0F172A]">Appearance &amp; Theme</h2>
            <p className="mt-0.5 text-xs text-[#64748B]">
              Choose Light Mode, Dark Mode, or follow your Windows system theme. Printable GST invoices always render cleanly on white paper.
            </p>
            <div className="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-3">
              {(
                [
                  { id: 'light', label: 'Light Mode', desc: 'Crisp high-contrast ledger', icon: Sun },
                  { id: 'dark', label: 'Dark Mode', desc: 'Low-glare night billing', icon: Moon },
                  { id: 'system', label: 'System Default', desc: 'Match Windows theme', icon: Monitor },
                ] as const
              ).map((opt) => {
                const Icon = opt.icon;
                const selected = theme === opt.id;
                return (
                  <button
                    key={opt.id}
                    type="button"
                    onClick={() => handleThemeChange(opt.id)}
                    className={`flex items-start gap-3 rounded-lg border p-3.5 text-left transition-colors ${
                      selected
                        ? 'border-[#047857] bg-emerald-50'
                        : 'border-[#E2E8F0] bg-white hover:bg-slate-50'
                    }`}
                  >
                    <Icon className={`mt-0.5 h-4 w-4 ${selected ? 'text-[#047857]' : 'text-[#64748B]'}`} />
                    <div>
                      <p className="text-sm font-medium text-[#0F172A]">{opt.label}</p>
                      <p className="text-xs text-[#64748B]">{opt.desc}</p>
                    </div>
                  </button>
                );
              })}
            </div>
          </div>

          {/* Data Paths & Permissions */}
          <div className="rounded-lg border border-[#E2E8F0] bg-white p-5 shadow-sm">
            <div className="flex items-center gap-2">
              <FolderOpen className="h-4 w-4 text-[#047857]" />
              <h2 className="text-base font-semibold text-[#0F172A]">Data Storage &amp; Permissions</h2>
            </div>
            <p className="mt-1 text-xs text-[#64748B]">
              Your accounting ledger is stored strictly on your local disk inside your Documents folder and is preserved across upgrades and uninstalls.
            </p>
            <div className="mt-4 grid grid-cols-1 gap-3 md:grid-cols-2">
              {[
                { label: 'Accounting Data Root', value: sysInfo?.data_dir || '%USERPROFILE%\\Documents\\GoLedgerly' },
                { label: 'SQLite Database (WAL)', value: sysInfo?.db_path || '%USERPROFILE%\\Documents\\GoLedgerly\\data\\goledgerly.db' },
                { label: 'Automated Backups Folder', value: sysInfo?.backup_dir || '%USERPROFILE%\\Documents\\GoLedgerly\\backups' },
                { label: 'Application Logs Folder', value: sysInfo?.log_dir || '%USERPROFILE%\\Documents\\GoLedgerly\\logs' },
              ].map((item) => (
                <div key={item.label} className="rounded-md border border-[#E2E8F0] bg-[#F8FAFC] p-3">
                  <p className="text-[11px] font-medium uppercase tracking-wide text-[#64748B]">{item.label}</p>
                  <p className="font-mono-tabular mt-1 break-all text-xs text-[#0F172A]">{item.value}</p>
                </div>
              ))}
            </div>
            <div className="mt-4 rounded-md border border-[#E2E8F0] bg-[#F8FAFC] p-3 text-xs text-[#64748B]">
              <strong className="text-[#0F172A]">Offline-First Permission Scope:</strong> GoLedgerly only reads/writes to your local data directory, binds to <code className="font-mono-tabular">127.0.0.1</code> in local mode, and never sends telemetry. Outbound network access is only used when you explicitly click &ldquo;Check for Updates&rdquo;.
            </div>
          </div>
        </div>
      )}

      {activeTab === 'updates' && (
        <div className="rounded-lg border border-[#E2E8F0] bg-white p-5 shadow-sm">
          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[#E2E8F0] pb-4">
            <div>
              <h2 className="text-base font-semibold text-[#0F172A]">Software Updates (GitHub Releases)</h2>
              <p className="text-xs text-[#64748B]">
                Current version: <span className="font-mono-tabular font-medium text-[#0F172A]">v{sysInfo?.version ?? '1.1.0'}</span>
              </p>
            </div>
            <button
              type="button"
              disabled={checkingUpdate || applyingUpdate}
              onClick={() => void handleCheckUpdate()}
              className="inline-flex items-center gap-2 rounded-md bg-[#047857] px-3.5 py-2 text-xs font-medium text-white hover:bg-emerald-800 disabled:opacity-50"
            >
              {checkingUpdate ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <RefreshCw className="h-3.5 w-3.5" />}
              Check for Updates
            </button>
          </div>

          {updateError && (
            <div className="mt-4">
              <ErrorBanner message={updateError} onDismiss={() => setUpdateError('')} />
            </div>
          )}

          {updateInfo && (
            <div className="mt-4 rounded-lg border border-[#E2E8F0] bg-[#F8FAFC] p-4">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <div>
                  <p className="text-sm font-semibold text-[#0F172A]">
                    {updateInfo.update_available
                      ? `Update Available: v${updateInfo.latest_version}`
                      : `You are up to date (v${updateInfo.current_version})`}
                  </p>
                  {updateInfo.release_name && (
                    <p className="text-xs text-[#64748B]">{updateInfo.release_name}</p>
                  )}
                </div>
                {updateInfo.update_available && updateInfo.download_url && (
                  <button
                    type="button"
                    disabled={applyingUpdate}
                    onClick={() => void handleApplyUpdate()}
                    className="inline-flex items-center gap-2 rounded-md bg-[#2563EB] px-4 py-2 text-xs font-medium text-white hover:bg-blue-700 disabled:opacity-50"
                  >
                    {applyingUpdate ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Download className="h-3.5 w-3.5" />}
                    Download &amp; Install v{updateInfo.latest_version}
                  </button>
                )}
              </div>

              {updateInfo.release_notes && (
                <pre className="mt-3 max-h-48 overflow-y-auto whitespace-pre-wrap rounded border border-[#E2E8F0] bg-white p-3 text-xs text-[#64748B]">
                  {updateInfo.release_notes}
                </pre>
              )}

              {updateInfo.html_url && (
                <div className="mt-3">
                  <a
                    href={updateInfo.html_url}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="inline-flex items-center gap-1 text-xs font-medium text-[#2563EB] hover:underline"
                  >
                    View release on GitHub <ExternalLink className="h-3 w-3" />
                  </a>
                </div>
              )}
            </div>
          )}

          {!updateInfo && !checkingUpdate && (
            <p className="mt-4 text-xs text-[#64748B]">
              Click &ldquo;Check for Updates&rdquo; to query the official GoLedgerly GitHub Releases feed. Your accounting data in Documents\GoLedgerly is never overwritten during an update.
            </p>
          )}
        </div>
      )}

      {activeTab === 'legal' && (
        <div className="space-y-5">
          {/* Developer & Connect */}
          <div className="rounded-lg border border-[#E2E8F0] bg-white p-5 shadow-sm">
            <div className="flex items-center gap-2">
              <User className="h-4 w-4 text-[#047857]" />
              <h2 className="text-base font-semibold text-[#0F172A]">Developer &amp; Connect</h2>
            </div>
            <p className="mt-1 text-xs text-[#64748B]">
              Built in India by <strong className="text-[#0F172A]">{sysInfo?.developer ?? 'JOJIN JOHN'}</strong> — GoLedgerly is free, offline-first software licensed under {sysInfo?.license ?? 'GNU GPL-3.0'}.
            </p>
            <div className="mt-4 flex flex-wrap gap-2.5">
              <a
                href={sysInfo?.linkedin_url ?? 'https://www.linkedin.com/in/jojin-john/'}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex items-center gap-1.5 rounded-md border border-[#E2E8F0] bg-[#F8FAFC] px-3 py-1.5 text-xs font-medium text-[#0F172A] hover:border-[#2563EB] hover:text-[#2563EB]"
              >
                LinkedIn <ExternalLink className="h-3 w-3" />
              </a>
              <a
                href={sysInfo?.repo_url ?? 'https://github.com/jojin1709/goledgerly'}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex items-center gap-1.5 rounded-md border border-[#E2E8F0] bg-[#F8FAFC] px-3 py-1.5 text-xs font-medium text-[#0F172A] hover:border-[#047857] hover:text-[#047857]"
              >
                GitHub Repository <ExternalLink className="h-3 w-3" />
              </a>
              <a
                href={sysInfo?.website_url ?? 'https://jojin1709.github.io/goledgerly/'}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex items-center gap-1.5 rounded-md border border-[#E2E8F0] bg-[#F8FAFC] px-3 py-1.5 text-xs font-medium text-[#0F172A] hover:border-[#047857] hover:text-[#047857]"
              >
                Official Website <ExternalLink className="h-3 w-3" />
              </a>
              <a
                href={sysInfo?.sponsor_url ?? 'https://github.com/sponsors/jojin1709'}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex items-center gap-1.5 rounded-md border border-pink-200 bg-pink-50 px-3 py-1.5 text-xs font-medium text-pink-700 hover:bg-pink-100"
              >
                <Heart className="h-3 w-3" /> Sponsor on GitHub
              </a>
              <a
                href={`mailto:${sysInfo?.support_email ?? 'jojinn1709@gmail.com'}`}
                className="inline-flex items-center gap-1.5 rounded-md border border-[#E2E8F0] bg-[#F8FAFC] px-3 py-1.5 text-xs font-medium text-[#0F172A] hover:border-[#047857]"
              >
                {sysInfo?.support_email ?? 'jojinn1709@gmail.com'}
              </a>
            </div>
          </div>

          {/* Terms, Privacy, Security */}
          <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
            <div className="rounded-lg border border-[#E2E8F0] bg-white p-4 shadow-sm">
              <div className="flex items-center gap-2 text-sm font-semibold text-[#0F172A]">
                <FileText className="h-4 w-4 text-[#047857]" />
                Terms &amp; Conditions
              </div>
              <ul className="mt-2.5 space-y-1.5 text-xs text-[#64748B]">
                <li>Licensed under GNU General Public License v3.0 (GPL-3.0).</li>
                <li>Provided &ldquo;AS IS&rdquo; without warranty of any kind.</li>
                <li>GoLedgerly calculates GST summaries from recorded invoices, but you remain responsible for verifying statutory GSTR-1 / GSTR-3B filings with your CA or GST Portal.</li>
                <li>You retain 100% ownership of all SQLite ledger files and backups.</li>
              </ul>
            </div>

            <div className="rounded-lg border border-[#E2E8F0] bg-white p-4 shadow-sm">
              <div className="flex items-center gap-2 text-sm font-semibold text-[#0F172A]">
                <Lock className="h-4 w-4 text-[#047857]" />
                Privacy Policy
              </div>
              <ul className="mt-2.5 space-y-1.5 text-xs text-[#64748B]">
                <li>100% offline-first: zero telemetry, zero analytics, and zero cloud tracking.</li>
                <li>All invoices, party GSTINs, stock, and ledgers stay on your local disk.</li>
                <li>No account or sign-up is required with GoLedgerly Solutions.</li>
                <li>Network calls only occur to GitHub Releases if you manually click &ldquo;Check for Updates&rdquo;.</li>
              </ul>
            </div>

            <div className="rounded-lg border border-[#E2E8F0] bg-white p-4 shadow-sm">
              <div className="flex items-center gap-2 text-sm font-semibold text-[#0F172A]">
                <ShieldCheck className="h-4 w-4 text-[#047857]" />
                Security Policy
              </div>
              <ul className="mt-2.5 space-y-1.5 text-xs text-[#64748B]">
                <li>LAN mode enforces Argon2id password hashing, RBAC roles, and explicit CORS origin allowlists.</li>
                <li>SQLite runs in WAL mode with foreign keys and online <code className="font-mono-tabular">VACUUM INTO</code> backups verified via SHA-256 and <code className="font-mono-tabular">integrity_check</code>.</li>
                <li>Auto-updater only downloads executables from official <code className="font-mono-tabular">jojin1709/goledgerly</code> GitHub Release hosts.</li>
                <li>Report security issues privately to <span className="font-medium text-[#0F172A]">jojinn1709@gmail.com</span>.</li>
              </ul>
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
