import { describe, expect, it, vi, beforeEach } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { BillingPage } from '../pages/BillingPage';
import { api } from '../lib/api';

vi.mock('../features/auth/AuthContext', () => ({
  useAppContext: () => ({
    company: {
      id: 1,
      name: 'Test Electricals',
      state_code: '27',
      address: '',
      fy_start_month: 4,
      invoice_prefix: 'INV-',
      default_invoice_terms: 'Net 15',
      allow_negative_stock: false,
      purchase_accounting_policy: 'inventory',
      created_at: '',
      updated_at: '',
    },
  }),
}));

vi.mock('../components/Toast', () => ({
  useToast: () => ({ notify: vi.fn() }),
}));

describe('BillingPage keyboard navigation and duplicate submission guard', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(api, 'listParties').mockResolvedValue({
      items: [
        {
          id: 1,
          company_id: 1,
          party_type: 'customer',
          name: 'Apex Builders',
          state_code: '27',
          credit_limit_paise: 0,
          opening_balance_paise: 0,
          is_active: true,
          created_at: '',
          updated_at: '',
          outstanding_paise: 0,
          balance_type: 'NIL',
        },
      ],
      total: 1,
      page: 1,
      page_size: 50,
    });
    vi.spyOn(api, 'listItems').mockResolvedValue({
      items: [
        {
          id: 10,
          company_id: 1,
          sku: 'SW-01',
          name: 'Switch 6A',
          base_unit_name: 'PCS',
          gst_rate_bps: 1800,
          purchase_price_paise: 5000,
          sale_price_paise: 8000,
          mrp_paise: 9000,
          reorder_level_base_qty: 5,
          is_active: true,
          created_at: '',
          updated_at: '',
          units: [],
          stock: { base_qty: 50, base_unit_name: 'PCS' },
        },
      ],
      total: 1,
      page: 1,
      page_size: 50,
    });
  });

  it('adds a new line item when F4 is pressed', async () => {
    render(
      <MemoryRouter>
        <BillingPage />
      </MemoryRouter>,
    );

    expect(screen.getAllByPlaceholderText('Search item...')).toHaveLength(1);
    fireEvent.keyDown(window, { key: 'F4' });
    await waitFor(() => {
      expect(screen.getAllByPlaceholderText('Search item...')).toHaveLength(2);
    });
  });

  it('disables Save Draft while submission is in flight', async () => {
    let resolveCreate!: (v: never) => void;
    vi.spyOn(api, 'createInvoice').mockImplementation(
      () =>
        new Promise((resolve) => {
          resolveCreate = resolve as (v: never) => void;
        }),
    );

    render(
      <MemoryRouter>
        <BillingPage />
      </MemoryRouter>,
    );

    // Select party & item
    const partyInput = screen.getByPlaceholderText(/Search party/i);
    fireEvent.focus(partyInput);
    fireEvent.mouseDown(await screen.findByText('Apex Builders'));

    const itemInput = screen.getByPlaceholderText('Search item...');
    fireEvent.focus(itemInput);
    fireEvent.mouseDown(await screen.findByText('Switch 6A'));

    const saveBtn = screen.getByRole('button', { name: /Save Draft/i });
    fireEvent.click(saveBtn);

    await waitFor(() => {
      expect(saveBtn).toBeDisabled();
    });
    expect(api.createInvoice).toHaveBeenCalledTimes(1);
    resolveCreate({ id: 99 } as never);
  });
});
