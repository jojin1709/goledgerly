import React, { useCallback, useEffect, useState } from 'react';
import { useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { ArrowLeft, CheckCircle2, Ban, Printer } from 'lucide-react';
import { api, ApiError } from '../lib/api';
import { useAppContext } from '../features/auth/AuthContext';
import { InvoicePrintView } from '../features/invoices/InvoicePrintView';
import { StatusBadge } from '../components/StatusBadge';
import { ConfirmDialog } from '../components/ConfirmDialog';
import { ErrorBanner, LoadingState } from '../components/Feedback';
import { useToast } from '../components/Toast';
import type { InvoiceDetail, PartyWithBalance } from '../types/api';

export const InvoiceDetailPage: React.FC = () => {
  const { id } = useParams<{ id: string }>();
  const [searchParams] = useSearchParams();
  const navigate = useNavigate();
  const { company } = useAppContext();
  const { notify } = useToast();

  const [invoice, setInvoice] = useState<InvoiceDetail | null>(null);
  const [party, setParty] = useState<PartyWithBalance | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const [finalizeOpen, setFinalizeOpen] = useState(false);
  const [cancelOpen, setCancelOpen] = useState(false);
  const [cancelReason, setCancelReason] = useState('');

  const loadDetail = useCallback(async () => {
    const invId = Number(id);
    if (!Number.isInteger(invId) || invId <= 0) {
      setError('Invalid invoice ID.');
      setLoading(false);
      return;
    }
    setLoading(true);
    setError('');
    try {
      const inv = await api.getInvoice(invId);
      setInvoice(inv);
      try {
        const p = await api.getParty(inv.party_id);
        setParty(p);
      } catch {
        setParty(null);
      }
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to load invoice');
    } finally {
      setLoading(false);
    }
  }, [id]);

  useEffect(() => {
    void loadDetail();
  }, [loadDetail]);

  useEffect(() => {
    if (searchParams.get('print') === '1' && invoice && !loading) {
      const t = window.setTimeout(() => window.print(), 200);
      return () => window.clearTimeout(t);
    }
  }, [searchParams, invoice, loading]);

  const handleFinalize = async () => {
    if (!invoice) return;
    setBusy(true);
    try {
      await api.finalizeInvoice(invoice.id);
      await loadDetail();
      setFinalizeOpen(false);
      notify('success', `Invoice ${invoice.invoice_number} finalized`);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Finalization failed');
      setFinalizeOpen(false);
    } finally {
      setBusy(false);
    }
  };

  const handleCancel = async () => {
    if (!invoice) return;
    setBusy(true);
    try {
      await api.cancelInvoice(invoice.id, cancelReason.trim() || 'Cancelled by user');
      await loadDetail();
      setCancelOpen(false);
      notify('success', `Invoice ${invoice.invoice_number} cancelled and reversed`);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Cancellation failed');
      setCancelOpen(false);
    } finally {
      setBusy(false);
    }
  };

  if (loading) return <LoadingState message="Loading invoice..." />;
  if (error && !invoice) return <ErrorBanner message={error} onRetry={loadDetail} />;
  if (!invoice) return null;

  return (
    <div className="space-y-4">
      {/* Action Bar (Hidden during print) */}
      <div className="no-print flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <button
            type="button"
            onClick={() => navigate(-1)}
            className="inline-flex items-center gap-1 rounded-md border border-[#E2E8F0] bg-white px-2.5 py-1.5 text-xs font-medium text-[#0F172A] hover:bg-slate-50"
          >
            <ArrowLeft className="h-3.5 w-3.5" />
            Back
          </button>
          <span className="font-mono-tabular text-base font-semibold text-[#0F172A]">
            {invoice.invoice_number}
          </span>
          <StatusBadge status={invoice.status} />
          <StatusBadge status={invoice.payment_status} />
        </div>

        <div className="flex items-center gap-2">
          {invoice.status === 'draft' && (
            <button
              type="button"
              disabled={busy}
              onClick={() => setFinalizeOpen(true)}
              className="inline-flex items-center gap-1.5 rounded-md bg-[#047857] px-3 py-1.5 text-xs font-medium text-white hover:bg-emerald-800 disabled:opacity-50"
            >
              <CheckCircle2 className="h-3.5 w-3.5" />
              Finalize Invoice
            </button>
          )}
          {invoice.status === 'finalized' && (
            <button
              type="button"
              disabled={busy}
              onClick={() => setCancelOpen(true)}
              className="inline-flex items-center gap-1.5 rounded-md border border-rose-200 bg-rose-50 px-3 py-1.5 text-xs font-medium text-rose-700 hover:bg-rose-100 disabled:opacity-50"
            >
              <Ban className="h-3.5 w-3.5" />
              Cancel Invoice
            </button>
          )}
          <button
            type="button"
            onClick={() => window.print()}
            className="inline-flex items-center gap-1.5 rounded-md border border-[#E2E8F0] bg-white px-3 py-1.5 text-xs font-medium text-[#0F172A] hover:bg-slate-50"
          >
            <Printer className="h-3.5 w-3.5" />
            Print A4
          </button>
        </div>
      </div>

      {invoice.status === 'draft' && (
        <div className="no-print rounded-md border border-slate-200 bg-slate-50 px-3.5 py-2 text-xs text-[#64748B]">
          This invoice is in <strong>DRAFT</strong> status. Editing an existing draft is not supported by the Phase 2 API; you can finalize it or create a new invoice.
        </div>
      )}

      {invoice.status === 'cancelled' && (
        <div className="no-print rounded-md border border-rose-200 bg-rose-50 px-3.5 py-2 text-xs text-rose-800">
          Cancelled: {invoice.cancel_reason || 'No reason recorded'}
          {invoice.cancelled_at ? ` (${invoice.cancelled_at.slice(0, 10)})` : ''}
        </div>
      )}

      {error && <ErrorBanner message={error} onDismiss={() => setError('')} />}

      <InvoicePrintView invoice={invoice} company={company} party={party} />

      <ConfirmDialog
        open={finalizeOpen}
        title="Finalize Draft Invoice?"
        description="This will post stock movements and a balanced journal entry. This action cannot be undone."
        confirmLabel="Finalize"
        busy={busy}
        onConfirm={() => void handleFinalize()}
        onCancel={() => setFinalizeOpen(false)}
      />

      <ConfirmDialog
        open={cancelOpen}
        title="Cancel Finalized Invoice?"
        description="Cancelling will create a reversing journal entry and reversing stock movements while preserving this invoice's history."
        confirmLabel="Cancel & Reverse"
        destructive
        busy={busy}
        onConfirm={() => void handleCancel()}
        onCancel={() => setCancelOpen(false)}
      >
        <label className="block text-xs font-medium text-[#0F172A]">Cancellation Reason</label>
        <input
          type="text"
          value={cancelReason}
          onChange={(e) => setCancelReason(e.target.value)}
          placeholder="e.g., Customer returned order"
          className="mt-1 w-full rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm"
        />
      </ConfirmDialog>
    </div>
  );
};
