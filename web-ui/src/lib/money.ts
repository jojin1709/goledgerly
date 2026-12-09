import type { BasisPoints, Paise } from '../types/api';

const inrFormatter = new Intl.NumberFormat('en-IN', {
  style: 'currency',
  currency: 'INR',
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
});

/**
 * Formats integer paise as Indian Rupees (e.g., 123456 -> "₹1,234.56").
 */
export function formatPaise(paise: Paise): string {
  if (!Number.isFinite(paise)) return inrFormatter.format(0);
  const rounded = Math.trunc(paise);
  return inrFormatter.format(rounded / 100);
}

/**
 * Converts integer paise to a plain decimal string without floating-point drift.
 */
export function paiseToInputString(paise: Paise): string {
  const neg = paise < 0;
  const abs = Math.abs(Math.trunc(paise));
  const rupees = Math.trunc(abs / 100);
  const rem = abs % 100;
  const str = `${rupees}.${rem.toString().padStart(2, '0')}`;
  return neg ? `-${str}` : str;
}

/**
 * Safely parses a user-entered rupee string (at most 2 decimal places) into
 * integer paise without using parseFloat arithmetic.
 */
export function parseRupeesToPaise(
  raw: string,
): { ok: true; paise: Paise } | { ok: false; error: string } {
  const trimmed = raw.trim();
  if (trimmed === '') {
    return { ok: true, paise: 0 };
  }
  if (!/^\d+(\.\d{1,2})?$/.test(trimmed)) {
    return { ok: false, error: 'Enter a valid non-negative amount with up to 2 decimal places' };
  }
  const [rupeePart, decPart = ''] = trimmed.split('.');
  const paisePart = decPart.padEnd(2, '0');
  const rupees = Number(rupeePart);
  const paise = Number(paisePart);
  const total = rupees * 100 + paise;
  if (!Number.isSafeInteger(total)) {
    return { ok: false, error: 'Amount is too large' };
  }
  return { ok: true, paise: total };
}

/**
 * Formats GST basis points for display (e.g., 1800 -> "18%", 500 -> "5%").
 */
export function formatGSTBPS(bps: BasisPoints): string {
  const whole = Math.trunc(bps / 100);
  const frac = Math.abs(bps % 100);
  if (frac === 0) return `${whole}%`;
  return `${whole}.${frac.toString().padStart(2, '0').replace(/0+$/, '')}%`;
}

const ONES = [
  '',
  'One',
  'Two',
  'Three',
  'Four',
  'Five',
  'Six',
  'Seven',
  'Eight',
  'Nine',
  'Ten',
  'Eleven',
  'Twelve',
  'Thirteen',
  'Fourteen',
  'Fifteen',
  'Sixteen',
  'Seventeen',
  'Eighteen',
  'Nineteen',
];

const TENS = [
  '',
  '',
  'Twenty',
  'Thirty',
  'Forty',
  'Fifty',
  'Sixty',
  'Seventy',
  'Eighty',
  'Ninety',
];

function twoDigitsToWords(n: number): string {
  if (n < 20) return ONES[n];
  const t = Math.trunc(n / 10);
  const o = n % 10;
  return o === 0 ? TENS[t] : `${TENS[t]} ${ONES[o]}`;
}

function integerToIndianWords(n: number): string {
  if (n === 0) return 'Zero';
  const parts: string[] = [];
  const crore = Math.trunc(n / 10000000);
  let rem = n % 10000000;
  const lakh = Math.trunc(rem / 100000);
  rem %= 100000;
  const thousand = Math.trunc(rem / 1000);
  rem %= 1000;
  const hundred = Math.trunc(rem / 100);
  const units = rem % 100;

  if (crore > 0) parts.push(`${integerToIndianWords(crore)} Crore`);
  if (lakh > 0) parts.push(`${twoDigitsToWords(lakh)} Lakh`);
  if (thousand > 0) parts.push(`${twoDigitsToWords(thousand)} Thousand`);
  if (hundred > 0) parts.push(`${ONES[hundred]} Hundred`);
  if (units > 0) parts.push(twoDigitsToWords(units));
  return parts.join(' ');
}

/**
 * Converts integer paise to Indian Rupees in words for A4 GST invoice printouts.
 */
export function amountInWordsINR(paise: Paise): string {
  const abs = Math.abs(Math.trunc(paise));
  const rupees = Math.trunc(abs / 100);
  const remPaise = abs % 100;
  const rupeeWords = `${integerToIndianWords(rupees)} Rupees`;
  if (remPaise === 0) {
    return `${rupeeWords} Only`;
  }
  return `${rupeeWords} and ${twoDigitsToWords(remPaise)} Paise Only`;
}
