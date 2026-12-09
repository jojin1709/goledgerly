import React, { useState } from 'react';
import { Link, NavLink, Outlet } from 'react-router-dom';
import {
  LayoutDashboard,
  FileText,
  ShoppingBag,
  Users,
  Package,
  IndianRupee,
  BarChart3,
  Settings,
  Search,
  LogOut,
  LogIn,
  Wifi,
  WifiOff,
  RefreshCw,
  Moon,
  Sun,
} from 'lucide-react';
import { useAppContext } from '../features/auth/AuthContext';
import { currentFinancialYear } from '../lib/states';
import { getThemeMode, resolveEffectiveTheme, setThemeMode } from '../lib/theme';

interface AppShellProps {
  onOpenCommandBar: () => void;
}

const NAV_ITEMS = [
  { to: '/', label: 'Dashboard', icon: LayoutDashboard, end: true },
  { to: '/invoices/sales', label: 'Sales Invoices', icon: FileText, end: false },
  { to: '/invoices/purchases', label: 'Purchase Bills', icon: ShoppingBag, end: false },
  { to: '/parties', label: 'Parties', icon: Users, end: false },
  { to: '/items', label: 'Items & Stock', icon: Package, end: false },
  { to: '/payments', label: 'Payments & Receipts', icon: IndianRupee, end: false },
  { to: '/reports', label: 'Reports', icon: BarChart3, end: false },
  { to: '/settings', label: 'Settings & About', icon: Settings, end: false },
];

export const AppShell: React.FC<AppShellProps> = ({ onOpenCommandBar }) => {
  const {
    company,
    health,
    connectionStatus,
    user,
    logout,
    openLoginModal,
  } = useAppContext();

  const [effectiveTheme, setEffectiveTheme] = useState<'light' | 'dark'>(() =>
    resolveEffectiveTheme(getThemeMode()),
  );

  const toggleTheme = () => {
    const next = effectiveTheme === 'dark' ? 'light' : 'dark';
    setThemeMode(next);
    setEffectiveTheme(next);
  };

  const fyLabel = company ? currentFinancialYear(company.fy_start_month) : 'FY Unavailable';

  return (
    <div className="flex min-h-screen bg-[#F8FAFC] text-[#0F172A]">
      <aside className="no-print sticky top-0 flex h-screen w-60 shrink-0 flex-col border-r border-[#E2E8F0] bg-white">
        {/* Brand Header */}
        <div className="border-b border-[#E2E8F0] px-4 py-3.5">
          <div className="flex items-center justify-between">
            <span className="text-base font-bold tracking-tight text-[#047857]">
              GoLedgerly
            </span>
            <span className="font-mono-tabular rounded border border-[#E2E8F0] bg-[#F8FAFC] px-1.5 py-0.5 text-[10px] font-medium text-[#64748B]">
              {fyLabel}
            </span>
          </div>
          <p className="mt-1 truncate text-xs font-medium text-[#0F172A]" title={company?.name}>
            {company ? company.name : 'Company setup pending'}
          </p>
          {company?.gstin && (
            <p className="font-mono-tabular mt-0.5 truncate text-[11px] text-[#64748B]">
              GSTIN: {company.gstin}
            </p>
          )}
        </div>

        {/* Command Bar Trigger */}
        <div className="px-3 pt-3">
          <button
            type="button"
            onClick={onOpenCommandBar}
            className="flex w-full items-center justify-between rounded-md border border-[#E2E8F0] bg-[#F8FAFC] px-2.5 py-1.5 text-xs text-[#64748B] hover:border-slate-300 hover:text-[#0F172A]"
          >
            <span className="flex items-center gap-1.5">
              <Search className="h-3.5 w-3.5" />
              Quick search...
            </span>
            <kbd className="font-mono-tabular rounded border border-[#E2E8F0] bg-white px-1 py-0.5 text-[10px]">
              Ctrl+K
            </kbd>
          </button>
        </div>

        {/* Navigation */}
        <nav className="flex-1 space-y-0.5 overflow-y-auto px-3 py-3">
          {NAV_ITEMS.map((item) => {
            const Icon = item.icon;
            return (
              <NavLink
                key={item.to}
                to={item.to}
                end={item.end}
                className={({ isActive }) =>
                  `flex items-center gap-2.5 rounded-md px-2.5 py-2 text-[13px] font-medium transition-colors ${
                    isActive
                      ? 'bg-emerald-50 text-[#047857]'
                      : 'text-[#64748B] hover:bg-slate-50 hover:text-[#0F172A]'
                  }`
                }
              >
                <Icon className="h-4 w-4 shrink-0" />
                <span className="truncate">{item.label}</span>
              </NavLink>
            );
          })}
        </nav>

        {/* Bottom Connection & Session Status */}
        <div className="border-t border-[#E2E8F0] p-3 text-xs">
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-1.5">
              {connectionStatus === 'connected' && (
                <>
                  <Wifi className="h-3.5 w-3.5 text-[#047857]" />
                  <span className="font-medium text-[#047857]">Connected</span>
                </>
              )}
              {connectionStatus === 'reconnecting' && (
                <>
                  <RefreshCw className="h-3.5 w-3.5 animate-spin text-amber-600" />
                  <span className="font-medium text-amber-700">Connecting...</span>
                </>
              )}
              {connectionStatus === 'disconnected' && (
                <>
                  <WifiOff className="h-3.5 w-3.5 text-rose-600" />
                  <span className="font-medium text-rose-700">Disconnected</span>
                </>
              )}
            </div>
            <div className="flex items-center gap-1.5">
              <button
                type="button"
                onClick={toggleTheme}
                title={effectiveTheme === 'dark' ? 'Switch to Light Mode' : 'Switch to Dark Mode'}
                aria-label="Toggle color theme"
                className="rounded p-1 text-[#64748B] hover:bg-slate-100 hover:text-[#0F172A]"
              >
                {effectiveTheme === 'dark' ? (
                  <Sun className="h-3.5 w-3.5 text-amber-400" />
                ) : (
                  <Moon className="h-3.5 w-3.5" />
                )}
              </button>
              {health?.mode && (
                <span className="font-mono-tabular rounded bg-slate-100 px-1.5 py-0.5 text-[10px] uppercase text-[#64748B]">
                  {health.mode}
                </span>
              )}
            </div>
          </div>

          <div className="mt-2.5 flex items-center justify-between border-t border-slate-100 pt-2">
            {user ? (
              <>
                <div className="min-w-0">
                  <p className="truncate font-medium text-[#0F172A]">{user.full_name}</p>
                  <p className="text-[11px] uppercase text-[#64748B]">{user.role}</p>
                </div>
                <button
                  type="button"
                  onClick={logout}
                  title="Log out (clears local session)"
                  className="rounded p-1.5 text-[#64748B] hover:bg-slate-100 hover:text-rose-600"
                >
                  <LogOut className="h-3.5 w-3.5" />
                </button>
              </>
            ) : (
              <button
                type="button"
                onClick={openLoginModal}
                className="flex w-full items-center justify-center gap-1.5 rounded border border-[#E2E8F0] py-1.5 text-xs font-medium text-[#0F172A] hover:bg-slate-50"
              >
                <LogIn className="h-3.5 w-3.5" />
                Sign In
              </button>
            )}
          </div>

          <div className="mt-2 flex items-center justify-between border-t border-slate-100 pt-2 text-[11px] text-[#64748B]">
            <span>By JOJIN JOHN</span>
            <Link to="/settings?tab=legal" className="hover:text-[#047857] hover:underline">
              Terms &amp; Policies
            </Link>
          </div>
        </div>
      </aside>

      <main className="min-w-0 flex-1 overflow-x-hidden">
        <div className="mx-auto max-w-[1400px] p-5">
          <Outlet />
        </div>
      </main>
    </div>
  );
};
