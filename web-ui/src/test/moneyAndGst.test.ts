import { describe, expect, it } from 'vitest';
import {
  amountInWordsINR,
  formatGSTBPS,
  formatPaise,
  paiseToInputString,
  parseRupeesToPaise,
} from '../lib/money';
import { previewInvoiceGST, previewLineGST } from '../lib/gstPreview';
import { isValidGSTINFormat } from '../lib/states';

describe('money utilities', () => {
  it('formats paise in Indian INR format', () => {
    expect(formatPaise(123456)).toBe('₹1,234.56');
    expect(formatPaise(0)).toBe('₹0.00');
    expect(paiseToInputString(15050)).toBe('150.50');
    expect(paiseToInputString(10005)).toBe('100.05');
  });

  it('safely converts rupee strings to integer paise without floating-point drift', () => {
    expect(parseRupeesToPaise('19.99')).toEqual({ ok: true, paise: 1999 });
    expect(parseRupeesToPaise('100')).toEqual({ ok: true, paise: 10000 });
    expect(parseRupeesToPaise('10.5')).toEqual({ ok: true, paise: 1050 });
    expect(parseRupeesToPaise('')).toEqual({ ok: true, paise: 0 });
    expect(parseRupeesToPaise('12.345').ok).toBe(false);
    expect(parseRupeesToPaise('-10').ok).toBe(false);
    expect(parseRupeesToPaise('abc').ok).toBe(false);
  });

  it('formats GST basis points and Indian amount in words', () => {
    expect(formatGSTBPS(1800)).toBe('18%');
    expect(formatGSTBPS(500)).toBe('5%');
    expect(amountInWordsINR(212400)).toBe('Two Thousand One Hundred Twenty Four Rupees Only');
    expect(amountInWordsINR(10050)).toBe('One Hundred Rupees and Fifty Paise Only');
  });

  it('validates GSTIN format', () => {
    expect(isValidGSTINFormat('27AABCS1429B1Z5')).toBe(true);
    expect(isValidGSTINFormat('')).toBe(true);
    expect(isValidGSTINFormat('INVALID123')).toBe(false);
  });
});

describe('GST preview calculations matching backend', () => {
  it('calculates intra-state 18% tax-exclusive accurately', () => {
    const res = previewLineGST(
      {
        unitQty: 1,
        unitPricePaise: 10000,
        discountPaise: 0,
        gstRateBPS: 1800,
        treatment: 'taxable',
        isTaxInclusive: false,
      },
      false,
    );
    expect(res.cgstPaise).toBe(900);
    expect(res.sgstPaise).toBe(900);
    expect(res.igstPaise).toBe(0);
    expect(res.lineTotalPaise).toBe(11800);
  });

  it('calculates inter-state half-up fractional paise boundaries', () => {
    const up = previewLineGST(
      {
        unitQty: 1,
        unitPricePaise: 25,
        discountPaise: 0,
        gstRateBPS: 1800,
        treatment: 'taxable',
        isTaxInclusive: false,
      },
      true,
    );
    expect(up.igstPaise).toBe(5);

    const down = previewLineGST(
      {
        unitQty: 1,
        unitPricePaise: 24,
        discountPaise: 0,
        gstRateBPS: 1800,
        treatment: 'taxable',
        isTaxInclusive: false,
      },
      true,
    );
    expect(down.igstPaise).toBe(4);
  });

  it('keeps zero paise drift on odd tax-inclusive amounts', () => {
    const res = previewLineGST(
      {
        unitQty: 1,
        unitPricePaise: 1000,
        discountPaise: 0,
        gstRateBPS: 1800,
        treatment: 'taxable',
        isTaxInclusive: true,
      },
      false,
    );
    expect(res.taxablePaise + res.cgstPaise + res.sgstPaise).toBe(1000);
  });

  it('supports invoice-level nearest-rupee rounding', () => {
    const inv = previewInvoiceGST(
      [
        {
          unitQty: 1,
          unitPricePaise: 10050,
          discountPaise: 0,
          gstRateBPS: 1800,
          treatment: 'taxable',
          isTaxInclusive: false,
        },
      ],
      true,
      0,
      'nearest_rupee',
    );
    expect(inv.igstPaise).toBe(1809);
    expect(inv.roundOffPaise).toBe(41);
    expect(inv.totalPaise).toBe(11900);
  });
});
