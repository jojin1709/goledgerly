import React, { createContext, useCallback, useContext, useEffect, useState } from 'react';
import {
  api,
  ApiError,
  clearSession,
  getStoredUser,
  onUnauthorized,
} from '../../lib/api';
import type { Company, HealthResponse, User } from '../../types/api';

type ConnectionStatus = 'connected' | 'reconnecting' | 'disconnected';

interface AuthContextValue {
  user: User | null;
  company: Company | null;
  health: HealthResponse | null;
  connectionStatus: ConnectionStatus;
  authRequired: boolean;
  loading: boolean;
  refreshCompany: () => Promise<void>;
  login: (username: string, password: string) => Promise<void>;
  logout: () => void;
  openLoginModal: () => void;
  closeLoginModal: () => void;
  loginModalOpen: boolean;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export const useAppContext = (): AuthContextValue => {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error('useAppContext must be used within AppProvider');
  return ctx;
};

export const AppProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const [user, setUser] = useState<User | null>(() => getStoredUser());
  const [company, setCompany] = useState<Company | null>(null);
  const [health, setHealth] = useState<HealthResponse | null>(null);
  const [connectionStatus, setConnectionStatus] = useState<ConnectionStatus>('reconnecting');
  const [authRequired, setAuthRequired] = useState(false);
  const [loginModalOpen, setLoginModalOpen] = useState(false);
  const [loading, setLoading] = useState(true);

  const checkHealth = useCallback(async () => {
    try {
      const h = await api.health();
      setHealth(h);
      setConnectionStatus(h.status === 'healthy' ? 'connected' : 'disconnected');
      return h;
    } catch {
      setConnectionStatus('disconnected');
      return null;
    }
  }, []);

  const refreshCompany = useCallback(async () => {
    try {
      const c = await api.getCompany();
      setCompany(c);
      setAuthRequired(false);
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        setAuthRequired(true);
        setLoginModalOpen(true);
      }
    }
  }, []);

  useEffect(() => {
    const unsub = onUnauthorized(() => {
      setUser(null);
      setAuthRequired(true);
      setLoginModalOpen(true);
    });
    return unsub;
  }, []);

  useEffect(() => {
    let mounted = true;
    (async () => {
      setLoading(true);
      const h = await checkHealth();
      if (mounted && h) {
        await refreshCompany();
      }
      if (mounted) setLoading(false);
    })();

    const timer = window.setInterval(() => {
      void checkHealth();
    }, 30000);

    return () => {
      mounted = false;
      window.clearInterval(timer);
    };
  }, [checkHealth, refreshCompany]);

  const login = useCallback(
    async (username: string, password: string) => {
      const res = await api.login({ company_id: 1, username, password });
      setUser(res.user);
      setAuthRequired(false);
      setLoginModalOpen(false);
      await refreshCompany();
    },
    [refreshCompany],
  );

  const logout = useCallback(() => {
    clearSession();
    setUser(null);
    if (health?.mode === 'lan') {
      setAuthRequired(true);
      setLoginModalOpen(true);
    }
  }, [health]);

  return (
    <AuthContext.Provider
      value={{
        user,
        company,
        health,
        connectionStatus,
        authRequired,
        loading,
        refreshCompany,
        login,
        logout,
        openLoginModal: () => setLoginModalOpen(true),
        closeLoginModal: () => {
          if (!authRequired) setLoginModalOpen(false);
        },
        loginModalOpen,
      }}
    >
      {children}
    </AuthContext.Provider>
  );
};
