import React, { useState } from 'react';
import { Lock, Loader2, X } from 'lucide-react';
import { ApiError } from '../../lib/api';
import { useAppContext } from './AuthContext';

export const LoginModal: React.FC = () => {
  const { login, loginModalOpen, authRequired, closeLoginModal } = useAppContext();
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  if (!loginModalOpen) return null;

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    if (!username.trim() || !password) {
      setError('Enter both username and password.');
      return;
    }
    setBusy(true);
    try {
      await login(username.trim(), password);
      setPassword('');
    } catch (err) {
      if (err instanceof ApiError) {
        setError(err.message);
      } else {
        setError('Unable to sign in. Please try again.');
      }
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="no-print fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4">
      <div
        role="dialog"
        aria-modal="true"
        className="w-full max-w-sm rounded-lg border border-[#E2E8F0] bg-white p-6 shadow-xl"
      >
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-2">
            <div className="rounded-md bg-emerald-50 p-2 text-[#047857]">
              <Lock className="h-4 w-4" />
            </div>
            <div>
              <h2 className="text-base font-semibold text-[#0F172A]">Sign in to GoLedgerly</h2>
              <p className="text-xs text-[#64748B]">
                {authRequired
                  ? 'Authentication required for LAN access'
                  : 'Sign in with your operator account'}
              </p>
            </div>
          </div>
          {!authRequired && (
            <button
              type="button"
              onClick={closeLoginModal}
              className="rounded p-1 text-[#64748B] hover:bg-slate-100"
            >
              <X className="h-4 w-4" />
            </button>
          )}
        </div>

        <form onSubmit={handleSubmit} className="mt-5 space-y-4">
          {error && (
            <div
              role="alert"
              className="rounded-md border border-rose-200 bg-rose-50 px-3 py-2 text-xs text-rose-700"
            >
              {error}
            </div>
          )}

          <div>
            <label className="block text-xs font-medium text-[#0F172A]">Username</label>
            <input
              type="text"
              autoFocus
              autoComplete="username"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              className="mt-1 w-full rounded-md border border-[#E2E8F0] px-3 py-2 text-sm focus:border-[#047857] focus:outline-none focus:ring-1 focus:ring-[#047857]"
              placeholder="e.g. admin"
            />
          </div>

          <div>
            <label className="block text-xs font-medium text-[#0F172A]">Password</label>
            <input
              type="password"
              autoComplete="current-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              className="mt-1 w-full rounded-md border border-[#E2E8F0] px-3 py-2 text-sm focus:border-[#047857] focus:outline-none focus:ring-1 focus:ring-[#047857]"
              placeholder="Enter password"
            />
          </div>

          <button
            type="submit"
            disabled={busy}
            className="flex w-full items-center justify-center gap-2 rounded-md bg-[#047857] px-4 py-2 text-sm font-medium text-white hover:bg-emerald-800 disabled:opacity-50"
          >
            {busy && <Loader2 className="h-4 w-4 animate-spin" />}
            Sign In
          </button>
        </form>
      </div>
    </div>
  );
};
