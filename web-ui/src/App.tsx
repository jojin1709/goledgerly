import React, { useEffect, useState } from 'react';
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
  );
};

export default App;
