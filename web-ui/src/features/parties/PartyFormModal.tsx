import React, { useEffect, useState } from 'react';
import { Loader2, X } from 'lucide-react';
import { api, ApiError } from '../../lib/api';
import { paiseToInputString, parseRupeesToPaise } from '../../lib/money';
import { GST_STATES, isValidGSTINFormat } from '../../lib/states';
import { ErrorBanner } from '../../components/Feedback';
import type { PartyDetail, PartyTypeInput, PartyWithBalance } from '../../types/api';

interface PartyFormModalProps {
  open: boolean;
  editing?: PartyWithBalance | null;
  defaultType?: PartyTypeInput;
  onClose: () => void;
  onSaved: (party: PartyDetail) => void;
}

export const PartyFormModal: React.FC<PartyFormModalProps> = ({
  open,
  editing,
  defaultType = 'CUSTOMER',
  onClose,
  onSaved,
}) => {
  const [partyType, setPartyType] = useState<PartyTypeInput>(defaultType);
  const [name, setName] = useState('');
  const [gstin, setGstin] = useState('');
  const [stateCode, setStateCode] = useState('27');
  const [phone, setPhone] = useState('');
  const [email, setEmail] = useState('');
  const [address, setAddress] = useState('');
  const [creditLimit, setCreditLimit] = useState('0.00');
  const [openingBalance, setOpeningBalance] = useState('0.00');
  const [openingType, setOpeningType] = useState<'DR' | 'CR'>('DR');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!open) return;
    setError('');
    if (editing) {
      setPartyType(editing.party_type.toUpperCase() as PartyTypeInput);
      setName(editing.name);
      setGstin(editing.gstin ?? '');
      setStateCode(editing.state_code);
      setPhone(editing.phone ?? '');
      setEmail(editing.email ?? '');
      setAddress(editing.address ?? '');
      setCreditLimit(paiseToInputString(editing.credit_limit_paise));
      setOpeningBalance(paiseToInputString(editing.opening_balance_paise));
      setOpeningType(
        editing.opening_balance_type?.toUpperCase() === 'CR' ? 'CR' : 'DR',
      );
    } else {
      setPartyType(defaultType);
      setName('');
      setGstin('');
      setStateCode('27');
      setPhone('');
      setEmail('');
      setAddress('');
      setCreditLimit('0.00');
      setOpeningBalance('0.00');
      setOpeningType(defaultType === 'SUPPLIER' ? 'CR' : 'DR');
    }
  }, [open, editing, defaultType]);

  if (!open) return null;

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');

    if (!name.trim()) {
      setError('Party name is required.');
      return;
    }
    const gstinNorm = gstin.trim().toUpperCase();
    if (!isValidGSTINFormat(gstinNorm)) {
      setError('Invalid GSTIN format.');
      return;
    }
    if (gstinNorm && gstinNorm.slice(0, 2) !== stateCode) {
      setError(`GSTIN prefix (${gstinNorm.slice(0, 2)}) must match State (${stateCode}).`);
      return;
    }

    const creditRes = parseRupeesToPaise(creditLimit);
    if (!creditRes.ok) {
      setError(`Credit limit: ${creditRes.error}`);
      return;
    }

    setBusy(true);
    try {
      let saved: PartyDetail;
      if (editing) {
        saved = await api.updateParty(editing.id, {
          party_type: partyType,
          name: name.trim(),
          gstin: gstinNorm,
          state_code: stateCode,
          phone: phone.trim(),
          email: email.trim(),
          billing_address: address.trim(),
          credit_limit_paise: creditRes.paise,
          is_active: editing.is_active,
        });
      } else {
        const obRes = parseRupeesToPaise(openingBalance);
        if (!obRes.ok) {
          setError(`Opening balance: ${obRes.error}`);
          setBusy(false);
          return;
        }
        saved = await api.createParty({
          party_type: partyType,
          name: name.trim(),
          gstin: gstinNorm,
          state_code: stateCode,
          phone: phone.trim(),
          email: email.trim(),
          billing_address: address.trim(),
          credit_limit_paise: creditRes.paise,
          opening_balance_paise: obRes.paise,
          opening_balance_type: obRes.paise > 0 ? openingType : undefined,
        });
      }
      onSaved(saved);
      onClose();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to save party');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/40 p-4">
      <div
        role="dialog"
        aria-modal="true"
        className="w-full max-w-lg rounded-lg border border-[#E2E8F0] bg-white p-5 shadow-xl"
      >
        <div className="flex items-center justify-between border-b border-[#E2E8F0] pb-3">
          <h2 className="text-base font-semibold text-[#0F172A]">
            {editing ? 'Edit Party' : 'Add Party'}
          </h2>
          <button type="button" onClick={onClose} className="rounded p-1 text-[#64748B] hover:bg-slate-100">
            <X className="h-4 w-4" />
          </button>
        </div>

        <form onSubmit={handleSubmit} className="mt-4 space-y-3.5">
          {error && <ErrorBanner message={error} onDismiss={() => setError('')} />}

          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="block text-xs font-medium text-[#0F172A]">Party Type *</label>
              <select
                value={partyType}
                onChange={(e) => setPartyType(e.target.value as PartyTypeInput)}
                className="mt-1 w-full rounded-md border border-[#E2E8F0] bg-white px-2.5 py-1.5 text-sm focus:border-[#047857] focus:outline-none"
              >
                <option value="CUSTOMER">Customer</option>
                <option value="SUPPLIER">Supplier</option>
                <option value="BOTH">Both</option>
              </select>
            </div>
            <div>
              <label className="block text-xs font-medium text-[#0F172A]">State *</label>
              <select
                value={stateCode}
                onChange={(e) => setStateCode(e.target.value)}
                className="mt-1 w-full rounded-md border border-[#E2E8F0] bg-white px-2.5 py-1.5 text-sm focus:border-[#047857] focus:outline-none"
              >
                {GST_STATES.map((s) => (
                  <option key={s.code} value={s.code}>
                    {s.code} — {s.name}
                  </option>
                ))}
              </select>
            </div>
          </div>

          <div>
            <label className="block text-xs font-medium text-[#0F172A]">Party Name *</label>
            <input
              type="text"
              required
              autoFocus
              value={name}
              onChange={(e) => setName(e.target.value)}
              className="mt-1 w-full rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm focus:border-[#047857] focus:outline-none"
            />
          </div>

          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="block text-xs font-medium text-[#0F172A]">GSTIN</label>
              <input
                type="text"
                maxLength={15}
                value={gstin}
                onChange={(e) => setGstin(e.target.value.toUpperCase())}
                placeholder="27AAACA1234A1Z5"
                className="font-mono-tabular mt-1 w-full rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm uppercase focus:border-[#047857] focus:outline-none"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-[#0F172A]">Phone</label>
              <input
                type="text"
                value={phone}
                onChange={(e) => setPhone(e.target.value)}
                placeholder="9876543210"
                className="font-mono-tabular mt-1 w-full rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm focus:border-[#047857] focus:outline-none"
              />
            </div>
          </div>

          <div>
            <label className="block text-xs font-medium text-[#0F172A]">Billing Address</label>
            <input
              type="text"
              value={address}
              onChange={(e) => setAddress(e.target.value)}
              className="mt-1 w-full rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm focus:border-[#047857] focus:outline-none"
            />
          </div>

          <div className="grid grid-cols-3 gap-3">
            <div>
              <label className="block text-xs font-medium text-[#0F172A]">Credit Limit (₹)</label>
              <input
                type="text"
                value={creditLimit}
                onChange={(e) => setCreditLimit(e.target.value)}
                className="font-mono-tabular mt-1 w-full rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm focus:border-[#047857] focus:outline-none"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-[#0F172A]">
                Opening Bal (₹) {editing && <span className="text-[10px] text-[#64748B]">(Locked)</span>}
              </label>
              <input
                type="text"
                disabled={Boolean(editing)}
                value={openingBalance}
                onChange={(e) => setOpeningBalance(e.target.value)}
                className="font-mono-tabular mt-1 w-full rounded-md border border-[#E2E8F0] px-2.5 py-1.5 text-sm disabled:bg-slate-50"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-[#0F172A]">DR / CR</label>
              <select
                disabled={Boolean(editing)}
                value={openingType}
                onChange={(e) => setOpeningType(e.target.value as 'DR' | 'CR')}
                className="mt-1 w-full rounded-md border border-[#E2E8F0] bg-white px-2.5 py-1.5 text-sm disabled:bg-slate-50"
              >
                <option value="DR">DR (Receivable)</option>
                <option value="CR">CR (Payable)</option>
              </select>
            </div>
          </div>

          <div className="flex justify-end gap-2 border-t border-[#E2E8F0] pt-3">
            <button
              type="button"
              onClick={onClose}
              className="rounded-md border border-[#E2E8F0] px-3.5 py-1.5 text-sm font-medium text-[#0F172A] hover:bg-slate-50"
            >
              Cancel
            </button>
            <button
              type="submit"
              disabled={busy}
              className="inline-flex items-center gap-1.5 rounded-md bg-[#047857] px-4 py-1.5 text-sm font-medium text-white hover:bg-emerald-800 disabled:opacity-50"
            >
              {busy && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
              {editing ? 'Update Party' : 'Save Party'}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
};
