import { describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { App } from '../App';

describe('Full App render', () => {
  it('renders AppShell and Dashboard without crashing', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL) => {
        const url = String(input);
        if (url.endsWith('/health')) {
          return { ok: true, status: 200, json: async () => ({ status: 'healthy', database: 'ok', mode: 'local', timestamp: '' }) };
        }
        if (url.endsWith('/company')) {
          return { ok: true, status: 200, json: async () => ({ id: 1, name: 'Test Store', state_code: '27', fy_start_month: 4, invoice_prefix: 'INV-', allow_negative_stock: false, purchase_accounting_policy: 'inventory', created_at: '', updated_at: '' }) };
        }
        if (url.endsWith('/reports/dashboard')) {
          return { ok: true, status: 200, json: async () => ({ today_sales_paise: 0, today_collections_paise: 0, total_receivables_paise: 0, total_payables_paise: 0, low_stock_count: 0 }) };
        }
        return { ok: true, status: 200, json: async () => ({ items: [], total: 0, page: 1, page_size: 20 }) };
      }),
    );

    render(<App />);
    await waitFor(() => {
      expect(screen.getByText('GoLedgerly')).toBeInTheDocument();
      expect(screen.getByText('Test Store')).toBeInTheDocument();
    });
  });
});
