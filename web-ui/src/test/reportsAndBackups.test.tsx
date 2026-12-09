import { describe, expect, it, vi, beforeEach } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { DashboardPage } from '../pages/DashboardPage';
import { ReportsPage } from '../pages/ReportsPage';
import { CompanySettingsPage } from '../pages/CompanySettingsPage';
import { api } from '../lib/api';
import { buildCSVContent } from '../lib/csv';

vi.mock('../features/auth/AuthContext', () => ({
  useAppContext: () => ({
    company: {
      id: 1,
      name: 'Shree Ganesh Electricals',
      gstin: '27AABCS1429B1Z5',
      state_code: '27',
      address: 'Mumbai',
      fy_start_month: 4,
      invoice_prefix: 'INV-',
      allow_negative_stock: false,
      purchase_accounting_policy: 'inventory',
      created_at: '',
      updated_at: '',
    },
    refreshCompany: vi.fn(),
  }),
}));

vi.mock('../components/Toast', () => ({
  useToast: () => ({ notify: vi.fn() }),
}));

describe('Phase 4 Dashboard, Reports, CSV, and Backups', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it('renders live Dashboard KPI cards from /reports/dashboard', async () => {
    vi.spyOn(api, 'getDashboard').mockResolvedValue({
      today_sales_paise: 17700,
      today_collections_paise: 10900,
      total_receivables_paise: 16800,
      total_payables_paise: 20000,
      low_stock_count: 3,
    });
    vi.spyOn(api, 'listInvoices').mockResolvedValue({
      items: [],
      total: 0,
      page: 1,
      page_size: 5,
    });
    vi.spyOn(api, 'listItems').mockResolvedValue({
      items: [],
      total: 0,
      page: 1,
      page_size: 8,
    });

    render(
      <MemoryRouter>
        <DashboardPage />
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getByText('₹177.00')).toBeInTheDocument();
      expect(screen.getByText('₹109.00')).toBeInTheDocument();
      expect(screen.getByText('₹168.00')).toBeInTheDocument();
      expect(screen.getByText('₹200.00')).toBeInTheDocument();
      expect(screen.getByText('3')).toBeInTheDocument();
    });
  });

  it('renders GST Summary, HSN breakdown, and Stock Valuation filtering in ReportsPage', async () => {
    vi.spyOn(api, 'getGSTSummary').mockResolvedValue({
      from_date: '2026-04-01',
      to_date: '2026-04-30',
      gstr1: {
        total_taxable_paise: 100000,
        cgst_paise: 9000,
        sgst_paise: 9000,
        igst_paise: 0,
        total_tax_paise: 18000,
        hsn_breakdown: [
          {
            hsn_code: '8536',
            taxable_paise: 100000,
            cgst_paise: 9000,
            sgst_paise: 9000,
            igst_paise: 0,
            total_tax_paise: 18000,
          },
        ],
      },
      gstr3b: {
        outward_taxable_supplies_paise: 100000,
        cgst_paise: 9000,
        sgst_paise: 9000,
        igst_paise: 0,
        total_tax_paise: 18000,
      },
    });
    vi.spyOn(api, 'listParties').mockResolvedValue({
      items: [],
      total: 0,
      page: 1,
      page_size: 50,
    });
    vi.spyOn(api, 'getStockSummary').mockResolvedValue({
      total_valuation_paise: 71000,
      total_item_count: 2,
      low_stock_item_count: 1,
      items: [
        {
          item_id: 1,
          item_name: 'Copper Cable',
          sku: 'CBL-1',
          hsn_code: '8544',
          current_stock_qty: 17,
          unit: 'MTR',
          reorder_threshold: 5,
          unit_cost_paise: 4000,
          total_valuation_paise: 68000,
          low_stock: false,
        },
        {
          item_id: 2,
          item_name: 'Low Switch',
          sku: 'SW-LOW',
          hsn_code: '8536',
          current_stock_qty: 3,
          unit: 'PCS',
          reorder_threshold: 10,
          unit_cost_paise: 1000,
          total_valuation_paise: 3000,
          low_stock: true,
        },
      ],
    });

    render(
      <MemoryRouter>
        <ReportsPage />
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getByText('8536')).toBeInTheDocument();
    });

    // Switch to Stock Valuation Summary tab and toggle low-stock only
    fireEvent.click(screen.getByRole('button', { name: 'Stock Valuation Summary' }));
    await waitFor(() => {
      expect(screen.getByText('Copper Cable')).toBeInTheDocument();
      expect(screen.getByText('Low Switch')).toBeInTheDocument();
    });

    fireEvent.click(screen.getByLabelText('Low-stock only'));
    expect(screen.queryByText('Copper Cable')).not.toBeInTheDocument();
    expect(screen.getByText('Low Switch')).toBeInTheDocument();
  });

  it('builds RFC-4180 CSV content accurately', () => {
    const csv = buildCSVContent(
      ['Item', 'Notes', 'Amount'],
      [['Switch, 6A', 'Line "A"', '100.00']],
    );
    expect(csv).toBe('Item,Notes,Amount\r\n"Switch, 6A","Line ""A""",100.00');
  });

  it('lists and creates verified database backups in CompanySettingsPage', async () => {
    vi.spyOn(api, 'getCompany').mockResolvedValue({
      id: 1,
      name: 'Shree Ganesh Electricals',
      state_code: '27',
      address: 'Mumbai',
      fy_start_month: 4,
      invoice_prefix: 'INV-',
      allow_negative_stock: false,
      purchase_accounting_policy: 'inventory',
      created_at: '',
      updated_at: '',
    });
    const listSpy = vi
      .spyOn(api, 'listBackups')
      .mockResolvedValueOnce({ items: [] })
      .mockResolvedValueOnce({
        items: [
          {
            id: 1,
            file_name: 'goledgerly-manual-20261209.db',
            size_bytes: 131072,
            sha256: 'abc',
            backup_type: 'manual',
            integrity_ok: true,
            status: 'success',
            created_at: '2026-12-09T00:00:00Z',
          },
        ],
      });
    const createSpy = vi.spyOn(api, 'createBackup').mockResolvedValue({
      id: 1,
      file_name: 'goledgerly-manual-20261209.db',
      size_bytes: 131072,
      sha256: 'abc',
      backup_type: 'manual',
      integrity_ok: true,
      status: 'success',
      created_at: '2026-12-09T00:00:00Z',
    });

    render(
      <MemoryRouter>
        <CompanySettingsPage />
      </MemoryRouter>,
    );

    const backupBtn = await screen.findByRole('button', { name: /Backup Database Now/i });
    fireEvent.click(backupBtn);

    await waitFor(() => {
      expect(createSpy).toHaveBeenCalledTimes(1);
      expect(listSpy).toHaveBeenCalledTimes(2);
      expect(screen.getByText('goledgerly-manual-20261209.db')).toBeInTheDocument();
      expect(screen.getByText('Verified')).toBeInTheDocument();
    });
  });
});
