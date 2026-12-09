import type {
  AdjustStockRequest,
  ApiErrorEnvelope,
  BackupRecord,
  Company,
  CreateInvoiceRequest,
  CreateItemRequest,
  CreatePartyRequest,
  CreatePaymentRequest,
  DashboardSummary,
  GSTSummaryReport,
  HealthResponse,
  InvoiceDetail,
  ItemDetail,
  LoginRequest,
  LoginResponse,
  PaginatedResponse,
  PartyDetail,
  PartyStatementReport,
  PartyWithBalance,
  ApplyUpdateResponse,
  PaymentDetail,
  StockSummaryReport,
  SystemInfo,
  UpdateCompanyRequest,
  UpdateInfo,
  UpdateItemRequest,
  UpdatePartyRequest,
  User,
  VersionResponse,
} from '../types/api';

const API_BASE = (import.meta.env.VITE_API_BASE_URL as string | undefined) || '/api/v1';

const TOKEN_STORAGE_KEY = 'goledgerly_auth_token';
const USER_STORAGE_KEY = 'goledgerly_auth_user';

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly isNetworkError: boolean;

  constructor(status: number, code: string, message: string, isNetworkError = false) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.isNetworkError = isNetworkError;
  }
}

type UnauthorizedListener = () => void;
const unauthorizedListeners = new Set<UnauthorizedListener>();

export function onUnauthorized(listener: UnauthorizedListener): () => void {
  unauthorizedListeners.add(listener);
  return () => {
    unauthorizedListeners.delete(listener);
  };
}

export function getStoredToken(): string | null {
  return sessionStorage.getItem(TOKEN_STORAGE_KEY);
}

export function getStoredUser(): User | null {
  const raw = sessionStorage.getItem(USER_STORAGE_KEY);
  if (!raw) return null;
  try {
    return JSON.parse(raw) as User;
  } catch {
    return null;
  }
}

export function storeSession(token: string, user: User): void {
  sessionStorage.setItem(TOKEN_STORAGE_KEY, token);
  sessionStorage.setItem(USER_STORAGE_KEY, JSON.stringify(user));
}

export function clearSession(): void {
  sessionStorage.removeItem(TOKEN_STORAGE_KEY);
  sessionStorage.removeItem(USER_STORAGE_KEY);
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  if (init.body && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json');
  }
  const token = getStoredToken();
  if (token) {
    headers.set('Authorization', `Bearer ${token}`);
  }

  let res: Response;
  try {
    res = await fetch(`${API_BASE}${path}`, {
      ...init,
      headers,
    });
  } catch {
    throw new ApiError(0, 'network_error', 'Unable to reach GoLedgerly server. Check if the backend is running.', true);
  }

  if (!res.ok) {
    let code = 'http_error';
    let message = `Request failed with status ${res.status}`;
    try {
      const payload = (await res.json()) as Partial<ApiErrorEnvelope>;
      if (payload.error?.code) code = payload.error.code;
      if (payload.error?.message) message = payload.error.message;
    } catch {
      // keep fallback message
    }
    if (res.status === 401 && path !== '/auth/login') {
      clearSession();
      unauthorizedListeners.forEach((fn) => fn());
    }
    throw new ApiError(res.status, code, message);
  }

  if (res.status === 204) {
    return undefined as T;
  }

  return (await res.json()) as T;
}

function toQuery(params: Record<string, string | number | boolean | undefined>): string {
  const qs = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) {
    if (v !== undefined && v !== '' && v !== false) {
      qs.set(k, String(v));
    }
  }
  const str = qs.toString();
  return str ? `?${str}` : '';
}

export const api = {
  health: () => request<HealthResponse>('/health'),
  version: () => request<VersionResponse>('/version'),

  login: async (body: LoginRequest): Promise<LoginResponse> => {
    const res = await request<LoginResponse>('/auth/login', {
      method: 'POST',
      body: JSON.stringify(body),
    });
    storeSession(res.token, res.user);
    return res;
  },

  getCompany: () => request<Company>('/company'),
  updateCompany: (body: UpdateCompanyRequest) =>
    request<Company>('/company', { method: 'PUT', body: JSON.stringify(body) }),

  listParties: (params: { q?: string; party_type?: string; page?: number; page_size?: number } = {}) =>
    request<PaginatedResponse<PartyWithBalance>>(`/parties${toQuery(params)}`),
  getParty: (id: number) => request<PartyDetail>(`/parties/${id}`),
  createParty: (body: CreatePartyRequest) =>
    request<PartyDetail>('/parties', { method: 'POST', body: JSON.stringify(body) }),
  updateParty: (id: number, body: UpdatePartyRequest) =>
    request<PartyDetail>(`/parties/${id}`, { method: 'PUT', body: JSON.stringify(body) }),

  listItems: (params: { q?: string; category?: string; low_stock?: boolean; page?: number; page_size?: number } = {}) =>
    request<PaginatedResponse<ItemDetail>>(`/items${toQuery(params)}`),
  getItem: (id: number) => request<ItemDetail>(`/items/${id}`),
  createItem: (body: CreateItemRequest) =>
    request<ItemDetail>('/items', { method: 'POST', body: JSON.stringify(body) }),
  updateItem: (id: number, body: UpdateItemRequest) =>
    request<ItemDetail>(`/items/${id}`, { method: 'PUT', body: JSON.stringify(body) }),
  adjustStock: (id: number, body: AdjustStockRequest) =>
    request<ItemDetail>(`/items/${id}/adjust-stock`, { method: 'POST', body: JSON.stringify(body) }),

  listInvoices: (params: { invoice_type?: string; status?: string; party_id?: number; page?: number; page_size?: number } = {}) =>
    request<PaginatedResponse<InvoiceDetail>>(`/invoices${toQuery(params)}`),
  getInvoice: (id: number) => request<InvoiceDetail>(`/invoices/${id}`),
  createInvoice: (body: CreateInvoiceRequest) =>
    request<InvoiceDetail>('/invoices', { method: 'POST', body: JSON.stringify(body) }),
  updateInvoice: (id: number, body: CreateInvoiceRequest) =>
    request<InvoiceDetail>(`/invoices/${id}`, { method: 'PUT', body: JSON.stringify(body) }),
  finalizeInvoice: (id: number) =>
    request<InvoiceDetail>(`/invoices/${id}/finalize`, { method: 'POST' }),
  cancelInvoice: (id: number, reason: string) =>
    request<InvoiceDetail>(`/invoices/${id}/cancel`, { method: 'POST', body: JSON.stringify({ reason }) }),

  listPayments: (params: { party_id?: number; direction?: string; page?: number; page_size?: number } = {}) =>
    request<PaginatedResponse<PaymentDetail>>(`/payments${toQuery(params)}`),
  getPayment: (id: number) => request<PaymentDetail>(`/payments/${id}`),
  createPayment: (body: CreatePaymentRequest) =>
    request<PaymentDetail>('/payments', { method: 'POST', body: JSON.stringify(body) }),

  getDashboard: () => request<DashboardSummary>('/reports/dashboard'),
  getGSTSummary: (from: string, to: string) =>
    request<GSTSummaryReport>(`/reports/gst-summary${toQuery({ from, to })}`),
  getPartyStatement: (partyId: number, from: string, to: string) =>
    request<PartyStatementReport>(`/reports/party-statement/${partyId}${toQuery({ from, to })}`),
  getStockSummary: () => request<StockSummaryReport>('/reports/stock-summary'),

  listBackups: () => request<{ items: BackupRecord[] }>('/backups'),
  createBackup: () => request<BackupRecord>('/backups', { method: 'POST' }),

  getSystemInfo: () => request<SystemInfo>('/system/info'),
  checkUpdate: () => request<UpdateInfo>('/system/update/check'),
  applyUpdate: (download_url: string, asset_name: string) =>
    request<ApplyUpdateResponse>('/system/update/apply', {
      method: 'POST',
      body: JSON.stringify({ download_url, asset_name }),
    }),
};
