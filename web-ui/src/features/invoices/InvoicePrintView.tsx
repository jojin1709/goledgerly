import React from 'react';
import { amountInWordsINR, formatGSTBPS, formatPaise } from '../../lib/money';
import { stateNameByCode } from '../../lib/states';
import type { Company, InvoiceDetail, PartyWithBalance } from '../../types/api';

interface InvoicePrintViewProps {
  invoice: InvoiceDetail;
  company: Company | null;
  party: PartyWithBalance | null;
}

export const InvoicePrintView: React.FC<InvoicePrintViewProps> = ({
  invoice,
  company,
  party,
}) => {
  const isSale = invoice.invoice_type === 'sale';
  const title = isSale ? 'TAX INVOICE' : 'PURCHASE BILL';

  return (
    <div className="print-sheet mx-auto max-w-[210mm] rounded-lg border border-[#E2E8F0] bg-white p-8 text-[#0F172A] shadow-sm">
      {/* Header */}
      <div className="flex items-start justify-between border-b-2 border-slate-800 pb-4">
        <div>
          <h2 className="text-lg font-bold uppercase tracking-wide">
            {company?.name ?? 'Business Name'}
          </h2>
          {company?.address && (
            <p className="mt-0.5 max-w-sm whitespace-pre-line text-xs text-slate-700">
              {company.address}
            </p>
          )}
          <div className="font-mono-tabular mt-1 space-x-3 text-xs text-slate-700">
            {company?.gstin && <span>GSTIN: {company.gstin}</span>}
            {company?.state_code && (
              <span>
                State: {company.state_code} ({stateNameByCode(company.state_code)})
              </span>
            )}
          </div>
          {company?.phone && (
            <p className="font-mono-tabular text-xs text-slate-700">Ph: {company.phone}</p>
          )}
        </div>

        <div className="text-right">
          <div className="text-base font-bold uppercase tracking-wider text-slate-900">
            {title}
          </div>
          <div className="font-mono-tabular mt-1 text-sm font-semibold">
            {invoice.invoice_number}
          </div>
          <div className="font-mono-tabular mt-0.5 text-xs text-slate-700">
            Date: {invoice.invoice_date}
          </div>
          <div className="mt-1 text-[11px] font-semibold uppercase text-slate-700">
            Status: {invoice.status}
          </div>
        </div>
      </div>

      {/* Party & Supply Details */}
      <div className="mt-4 grid grid-cols-2 gap-4 border-b border-slate-300 pb-4 text-xs">
        <div>
          <div className="text-[10px] font-semibold uppercase tracking-wider text-slate-500">
            {isSale ? 'Billed To' : 'Supplier'}
          </div>
          <div className="mt-0.5 text-sm font-semibold">
            {invoice.party_name || party?.name || `Party #${invoice.party_id}`}
          </div>
          {party?.address && <p className="mt-0.5 text-slate-700">{party.address}</p>}
          {party?.gstin && (
            <p className="font-mono-tabular mt-0.5 text-slate-700">GSTIN: {party.gstin}</p>
          )}
          {party?.phone && (
            <p className="font-mono-tabular text-slate-700">Ph: {party.phone}</p>
          )}
        </div>
        <div className="text-right">
          <div className="text-[10px] font-semibold uppercase tracking-wider text-slate-500">
            Supply Details
          </div>
          <p className="mt-0.5">
            Place of Supply:{' '}
            <span className="font-mono-tabular font-medium">
              {invoice.place_of_supply_state} ({stateNameByCode(invoice.place_of_supply_state)})
            </span>
          </p>
          <p className="mt-0.5">
            Tax Type:{' '}
            <span className="font-medium">
              {invoice.is_inter_state ? 'Inter-State (IGST)' : 'Intra-State (CGST + SGST)'}
            </span>
          </p>
          <p className="mt-0.5 uppercase">Payment Mode: {invoice.payment_mode.replace(/_/g, ' ')}</p>
        </div>
      </div>

      {/* Line Items Table */}
      <table className="mt-4 w-full border-collapse text-xs">
        <thead>
          <tr className="border-b border-slate-800 bg-slate-100 text-[11px] font-semibold uppercase">
            <th className="px-2 py-2 text-left">#</th>
            <th className="px-2 py-2 text-left">Item</th>
            <th className="px-2 py-2 text-left">HSN</th>
            <th className="px-2 py-2 text-right">Qty</th>
            <th className="px-2 py-2 text-right">Rate</th>
            <th className="px-2 py-2 text-right">Disc</th>
            <th className="px-2 py-2 text-right">Taxable</th>
            <th className="px-2 py-2 text-right">GST</th>
            <th className="px-2 py-2 text-right">Total</th>
          </tr>
        </thead>
        <tbody className="divide-y divide-slate-200">
          {invoice.items.map((it, idx) => (
            <tr key={it.id}>
              <td className="font-mono-tabular px-2 py-2">{idx + 1}</td>
              <td className="px-2 py-2 font-medium">
                {it.item_name || `Item #${it.item_id}`}
                {it.conversion_factor > 1 && (
                  <div className="font-mono-tabular text-[10px] text-slate-500">
                    1 {it.unit_name} = {it.conversion_factor} base ({it.base_qty} base)
                  </div>
                )}
              </td>
              <td className="font-mono-tabular px-2 py-2">{it.hsn_code || '—'}</td>
              <td className="font-mono-tabular px-2 py-2 text-right">
                {it.unit_qty} {it.unit_name}
              </td>
              <td className="font-mono-tabular px-2 py-2 text-right">
                {formatPaise(it.unit_price_paise)}
              </td>
              <td className="font-mono-tabular px-2 py-2 text-right">
                {formatPaise(it.discount_paise)}
              </td>
              <td className="font-mono-tabular px-2 py-2 text-right">
                {formatPaise(it.taxable_paise)}
              </td>
              <td className="font-mono-tabular px-2 py-2 text-right">
                <div>{formatGSTBPS(it.gst_rate_bps)}</div>
                <div className="text-[10px] text-slate-500">
                  {formatPaise(it.cgst_paise + it.sgst_paise + it.igst_paise)}
                </div>
              </td>
              <td className="font-mono-tabular px-2 py-2 text-right font-semibold">
                {formatPaise(it.line_total_paise)}
              </td>
            </tr>
          ))}
        </tbody>
      </table>

      {/* Summary & Bank Details */}
      <div className="mt-5 grid grid-cols-2 gap-6 border-t border-slate-800 pt-4 text-xs">
        <div className="space-y-3">
          <div>
            <div className="text-[10px] font-semibold uppercase text-slate-500">
              Amount in Words
            </div>
            <p className="mt-0.5 font-medium">{amountInWordsINR(invoice.total_paise)}</p>
          </div>
          {(company?.bank_account_details || company?.upi_id) && (
            <div>
              <div className="text-[10px] font-semibold uppercase text-slate-500">
                Bank & Payment Details
              </div>
              {company?.bank_account_details && (
                <p className="mt-0.5 whitespace-pre-line text-slate-700">
                  {company.bank_account_details}
                </p>
              )}
              {company?.upi_id && (
                <p className="font-mono-tabular mt-0.5 text-slate-700">UPI: {company.upi_id}</p>
              )}
            </div>
          )}
          {invoice.terms && (
            <div>
              <div className="text-[10px] font-semibold uppercase text-slate-500">
                Terms & Conditions
              </div>
              <p className="mt-0.5 whitespace-pre-line text-slate-700">{invoice.terms}</p>
            </div>
          )}
        </div>

        <div className="space-y-1.5">
          <div className="flex justify-between">
            <span className="text-slate-600">Subtotal</span>
            <span className="font-mono-tabular">{formatPaise(invoice.subtotal_paise)}</span>
          </div>
          {invoice.discount_paise > 0 && (
            <div className="flex justify-between">
              <span className="text-slate-600">Discount</span>
              <span className="font-mono-tabular">-{formatPaise(invoice.discount_paise)}</span>
            </div>
          )}
          <div className="flex justify-between">
            <span className="text-slate-600">Taxable Value</span>
            <span className="font-mono-tabular font-medium">
              {formatPaise(invoice.taxable_paise)}
            </span>
          </div>
          {!invoice.is_inter_state ? (
            <>
              <div className="flex justify-between">
                <span className="text-slate-600">CGST</span>
                <span className="font-mono-tabular">{formatPaise(invoice.cgst_paise)}</span>
              </div>
              <div className="flex justify-between">
                <span className="text-slate-600">SGST</span>
                <span className="font-mono-tabular">{formatPaise(invoice.sgst_paise)}</span>
              </div>
            </>
          ) : (
            <div className="flex justify-between">
              <span className="text-slate-600">IGST</span>
              <span className="font-mono-tabular">{formatPaise(invoice.igst_paise)}</span>
            </div>
          )}
          {invoice.round_off_paise !== 0 && (
            <div className="flex justify-between">
              <span className="text-slate-600">Round Off</span>
              <span className="font-mono-tabular">{formatPaise(invoice.round_off_paise)}</span>
            </div>
          )}
          <div className="flex justify-between border-t border-slate-800 pt-2 text-sm font-bold">
            <span>Grand Total</span>
            <span className="font-mono-tabular">{formatPaise(invoice.total_paise)}</span>
          </div>

          <div className="pt-10 text-right">
            <div className="inline-block border-t border-slate-500 px-4 pt-1 text-[11px] font-medium">
              Authorized Signatory
            </div>
          </div>
        </div>
      </div>
    </div>
  );
};
