import React, { Component, useEffect, useState } from 'react';
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import { AppProvider } from './features/auth/AuthContext';
import { LoginModal } from './features/auth/LoginScreen';
import { ToastProvider } from './components/Toast';
import { AppShell } from './layouts/AppShell';
import { CommandBar } from './components/CommandBar';
import { DashboardPage } from './pages/DashboardPage';
import { BillingPage } from './pages/BillingPage';
import { InvoicesPage } from './pages/InvoicesPage';
import { InvoiceDetailPage } from './pages/InvoiceDetailPage';
import { PartiesPage } from './pages/PartiesPage';
import { ItemsPage } from './pages/ItemsPage';
import { PaymentsPage } from './pages/PaymentsPage';
import { ReportsPage } from './pages/ReportsPage';
import { CompanySettingsPage } from './pages/CompanySettingsPage';

interface ErrorBoundaryState {
  hasError: boolean;
  message: string;
}

class AppErrorBoundary extends Component<{ children: React.ReactNode }, ErrorBoundaryState> {
  state: ErrorBoundaryState = { hasError: false, message: '' };

  static getDerivedStateFromError(error: Error): ErrorBoundaryState {
    return { hasError: true, message: error?.message || 'Unexpected application error' };
  }

  render() {
    if (this.state.hasError) {
      return (
        <div className="min-h-screen bg-[#F8FAFC] flex items-center justify-center p-6">
          <div className="max-w-md w-full bg-white border border-[#E2E8F0] rounded-lg p-6 shadow-sm">
            <h1 className="text-lg font-semibold text-[#0F172A]">GoLedgerly encountered an error</h1>
            <p className="mt-2 text-sm text-[#64748B]">{this.state.message}</p>
            <button
              type="button"
              onClick={() => window.location.reload()}
              className="mt-4 px-4 py-2 text-sm font-medium text-white bg-[#047857] rounded-md hover:bg-[#065F46]"
            >
              Reload Application
            </button>
          </div>
        </div>
      );
    }
    return this.props.children;
  }
}

export const App: React.FC = () => {
  const [commandOpen, setCommandOpen] = useState(false);

  useEffect(() => {
    const handler = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setCommandOpen((prev) => !prev);
      }
    };
    window.addEventListener('keydown', handler);
    return () => window.removeEventListener('keydown', handler);
  }, []);

  return (
    <AppErrorBoundary>
      <BrowserRouter>
      <ToastProvider>
        <AppProvider>
          <Routes>
            <Route element={<AppShell onOpenCommandBar={() => setCommandOpen(true)} />}>
              <Route path="/" element={<DashboardPage />} />
              <Route path="/billing" element={<BillingPage />} />
              <Route path="/invoices/sales" element={<InvoicesPage mode="SALES" />} />
              <Route path="/invoices/purchases" element={<InvoicesPage mode="PURCHASE" />} />
              <Route path="/invoices/:id" element={<InvoiceDetailPage />} />
              <Route path="/parties" element={<PartiesPage />} />
              <Route path="/items" element={<ItemsPage />} />
              <Route path="/payments" element={<PaymentsPage />} />
              <Route path="/reports" element={<ReportsPage />} />
              <Route path="/settings" element={<CompanySettingsPage />} />
              <Route path="*" element={<Navigate to="/" replace />} />
            </Route>
          </Routes>
          <CommandBar open={commandOpen} onClose={() => setCommandOpen(false)} />
          <LoginModal />
        </AppProvider>
      </ToastProvider>
      </BrowserRouter>
    </AppErrorBoundary>
  );
};

export default App;
