import type { BasisPoints, Paise, RoundingPolicy, SupplyTreatment } from '../types/api';

export interface PreviewLineInput {
  unitQty: number;
  unitPricePaise: Paise;
  discountPaise: Paise;
  gstRateBPS: BasisPoints;
  treatment: SupplyTreatment;
  isTaxInclusive: boolean;
}

export interface PreviewLineResult {
  grossPaise: Paise;
  discountPaise: Paise;
  taxablePaise: Paise;
  cgstPaise: Paise;
  sgstPaise: Paise;
  igstPaise: Paise;
  totalTaxPaise: Paise;
  lineTotalPaise: Paise;
}

export interface PreviewInvoiceResult {
  isInterState: boolean;
  lines: PreviewLineResult[];
  subtotalPaise: Paise;
  discountPaise: Paise;
  taxablePaise: Paise;
  cgstPaise: Paise;
  sgstPaise: Paise;
  igstPaise: Paise;
  roundOffPaise: Paise;
  totalPaise: Paise;
}

function roundDivHalfUp(num: number, den: number): number {
  if (num >= 0) {
    return Math.trunc((num + Math.trunc(den / 2)) / den);
  }
  return -Math.trunc((-num + Math.trunc(den / 2)) / den);
}

/**
 * Frontend GST preview matching backend/internal/billing/gst.go integer rounding.
 * Used purely for live UI preview; the Go backend remains authoritative on save/finalize.
 */
export function previewLineGST(
  line: PreviewLineInput,
  isInterState: boolean,
): PreviewLineResult {
  const qty = Math.max(0, Math.trunc(line.unitQty));
  const price = Math.max(0, Math.trunc(line.unitPricePaise));
  const disc = Math.max(0, Math.trunc(line.discountPaise));
  const gross = qty * price;
  const clampedDisc = Math.min(disc, gross);
  const net = gross - clampedDisc;

  if (
    qty === 0 ||
    line.treatment === 'exempt' ||
    line.treatment === 'zero_rated' ||
    line.gstRateBPS <= 0
  ) {
    return {
      grossPaise: gross,
      discountPaise: clampedDisc,
      taxablePaise: net,
      cgstPaise: 0,
      sgstPaise: 0,
      igstPaise: 0,
      totalTaxPaise: 0,
      lineTotalPaise: net,
    };
  }

  const rate = Math.trunc(line.gstRateBPS);

  if (line.isTaxInclusive) {
    const taxable = roundDivHalfUp(net * 10000, 10000 + rate);
    const totalTax = net - taxable;
    let cgst = 0;
    let sgst = 0;
    let igst = 0;
    if (isInterState) {
      igst = totalTax;
    } else {
      cgst = Math.trunc(totalTax / 2);
      sgst = totalTax - cgst;
    }
    return {
      grossPaise: gross,
      discountPaise: clampedDisc,
      taxablePaise: taxable,
      cgstPaise: cgst,
      sgstPaise: sgst,
      igstPaise: igst,
      totalTaxPaise: totalTax,
      lineTotalPaise: net,
    };
  }

  const taxable = net;
  let cgst = 0;
  let sgst = 0;
  let igst = 0;
  if (isInterState) {
    igst = roundDivHalfUp(taxable * rate, 10000);
  } else {
    const cgstRate = Math.trunc(rate / 2);
    const sgstRate = rate - cgstRate;
    cgst = roundDivHalfUp(taxable * cgstRate, 10000);
    sgst = roundDivHalfUp(taxable * sgstRate, 10000);
  }
  const totalTax = cgst + sgst + igst;
  return {
    grossPaise: gross,
    discountPaise: clampedDisc,
    taxablePaise: taxable,
    cgstPaise: cgst,
    sgstPaise: sgst,
    igstPaise: igst,
    totalTaxPaise: totalTax,
    lineTotalPaise: taxable + totalTax,
  };
}

/**
 * Computes invoice-level GST preview matching backend/internal/billing/invoice.go
 * proportional invoice-discount allocation and rounding policy.
 */
export function previewInvoiceGST(
  lines: PreviewLineInput[],
  isInterState: boolean,
  invoiceDiscountPaise: Paise,
  roundingPolicy: RoundingPolicy,
): PreviewInvoiceResult {
  const totalNet = lines.reduce((acc, l) => {
    const gross = Math.max(0, Math.trunc(l.unitQty)) * Math.max(0, Math.trunc(l.unitPricePaise));
    return acc + Math.max(0, gross - Math.max(0, Math.trunc(l.discountPaise)));
  }, 0);

  const clampedInvDisc = Math.min(Math.max(0, Math.trunc(invoiceDiscountPaise)), totalNet);
  let remaining = clampedInvDisc;

  const adjusted = lines.map((l, idx) => {
    const gross = Math.max(0, Math.trunc(l.unitQty)) * Math.max(0, Math.trunc(l.unitPricePaise));
    const lineNet = Math.max(0, gross - Math.max(0, Math.trunc(l.discountPaise)));
    let share = 0;
    if (clampedInvDisc > 0 && totalNet > 0) {
      if (idx === lines.length - 1) {
        share = remaining;
      } else {
        share = Math.trunc((clampedInvDisc * lineNet) / totalNet);
        remaining -= share;
      }
    }
    return {
      ...l,
      discountPaise: Math.max(0, Math.trunc(l.discountPaise)) + share,
    };
  });

  const lineResults = adjusted.map((l) => previewLineGST(l, isInterState));
  let subtotalPaise = 0;
  let discountPaise = 0;
  let taxablePaise = 0;
  let cgstPaise = 0;
  let sgstPaise = 0;
  let igstPaise = 0;
  let rawTotal = 0;

  for (const lr of lineResults) {
    subtotalPaise += lr.grossPaise;
    discountPaise += lr.discountPaise;
    taxablePaise += lr.taxablePaise;
    cgstPaise += lr.cgstPaise;
    sgstPaise += lr.sgstPaise;
    igstPaise += lr.igstPaise;
    rawTotal += lr.lineTotalPaise;
  }

  let roundOffPaise = 0;
  let totalPaise = rawTotal;
  if (roundingPolicy === 'nearest_rupee') {
    const rounded = roundDivHalfUp(rawTotal, 100) * 100;
    roundOffPaise = rounded - rawTotal;
    totalPaise = rounded;
  }

  return {
    isInterState,
    lines: lineResults,
    subtotalPaise,
    discountPaise,
    taxablePaise,
    cgstPaise,
    sgstPaise,
    igstPaise,
    roundOffPaise,
    totalPaise,
  };
}
