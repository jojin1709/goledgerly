import { describe, expect, it, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { CompanySettingsPage } from '../pages/CompanySettingsPage';
import { setThemeMode, getThemeMode } from '../lib/theme';
import { ToastProvider } from '../components/Toast';
import { api } from '../lib/api';

vi.mock('../features/auth/AuthContext', () => ({
  useAppContext: () => ({
    company: {
      id: 1,
      name: 'Apex Electricals',
      state_code: '27',
      address: '',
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

describe('Theme & Settings Tabs', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    document.documentElement.classList.remove('dark');
    const store = new Map<string, string>();
    Object.defineProperty(window, 'localStorage', {
      configurable: true,
      value: {
        getItem: (k: string) => store.get(k) ?? null,
        setItem: (k: string, v: string) => store.set(k, v),
        removeItem: (k: string) => store.delete(k),
        clear: () => store.clear(),
      },
    });
  });

  it('toggles dark class on documentElement', () => {
    setThemeMode('dark');
    expect(getThemeMode()).toBe('dark');
    expect(document.documentElement.classList.contains('dark')).toBe(true);

    setThemeMode('light');
    expect(document.documentElement.classList.contains('dark')).toBe(false);
  });

  it('renders Appearance, Updates, and Terms/Policies/Developer tabs', async () => {
    vi.spyOn(api, 'getCompany').mockResolvedValue({
      id: 1,
      name: 'Apex Electricals',
      state_code: '27',
      address: '',
      fy_start_month: 4,
      invoice_prefix: 'INV-',
      allow_negative_stock: false,
      purchase_accounting_policy: 'inventory',
      created_at: '',
      updated_at: '',
    });
    vi.spyOn(api, 'listBackups').mockResolvedValue({ items: [] });
    vi.spyOn(api, 'getSystemInfo').mockResolvedValue({
      app: 'GoLedgerly',
      version: '1.1.0',
      go_version: 'go1.23.6',
      mode: 'local',
      data_dir: 'C:\\Users\\Test\\Documents\\GoLedgerly',
      db_path: 'C:\\Users\\Test\\Documents\\GoLedgerly\\data\\goledgerly.db',
      backup_dir: 'C:\\Users\\Test\\Documents\\GoLedgerly\\backups',
      log_dir: 'C:\\Users\\Test\\Documents\\GoLedgerly\\logs',
      developer: 'JOJIN JOHN',
      license: 'GNU GPL-3.0',
      repo_url: 'https://github.com/jojin1709/goledgerly',
      linkedin_url: 'https://www.linkedin.com/in/jojin-john/',
      website_url: 'https://jojin1709.github.io/goledgerly/',
      sponsor_url: 'https://github.com/sponsors/jojin1709',
      support_email: 'jojinn1709@gmail.com',
    });

    render(
      <MemoryRouter>
        <ToastProvider>
          <CompanySettingsPage />
        </ToastProvider>
      </MemoryRouter>,
    );

    await waitFor(() => expect(screen.getByText('Settings & About')).toBeInTheDocument());

    fireEvent.click(screen.getByRole('button', { name: 'Appearance & Storage' }));
    expect(screen.getByText('Dark Mode')).toBeInTheDocument();
    expect(screen.getByText('C:\\Users\\Test\\Documents\\GoLedgerly')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'App Updates' }));
    expect(screen.getByRole('button', { name: /Check for Updates/i })).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: /Terms, Policies & Developer/i }));
    expect(screen.getByText('JOJIN JOHN')).toBeInTheDocument();
    expect(screen.getByText('Terms & Conditions')).toBeInTheDocument();
    expect(screen.getByText('Privacy Policy')).toBeInTheDocument();
    expect(screen.getByText('Security Policy')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: /LinkedIn/i })).toHaveAttribute(
      'href',
      'https://www.linkedin.com/in/jojin-john/',
    );
  });
});
