export type Paise = number;
export type BasisPoints = number;
export type BaseQty = number;

export type UserRole = 'admin' | 'manager' | 'cashier' | 'auditor';

export interface User {
  id: number;
  company_id: number;
  username: string;
  full_name: string;
  role: UserRole;
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

export interface LoginRequest {
  company_id?: number;
  username: string;
  password: string;
}

export interface LoginResponse {
  token: string;
  expires_at: number;
  user: User;
}

export interface HealthResponse {
  status: 'healthy' | 'unhealthy';
  database: string;
  mode: 'local' | 'lan';
  timestamp: string;
}

export interface VersionResponse {
  app: string;
  version: string;
  go_version: string;
  mode: 'local' | 'lan';
}

export interface ApiErrorEnvelope {
  error: {
    code: string;
    message: string;
  };
}

export interface PaginatedResponse<T> {
  items: T[];
  total: number;
  page: number;
  page_size: number;
}

export type PurchaseAccountingPolicy = 'inventory' | 'purchase';

export interface Company {
  id: number;
  name: string;
  trade_name?: string;
  gstin?: string;
  state_code: string;
  address: string;
  phone?: string;
  email?: string;
  fy_start_month: number;
  invoice_prefix: string;
  default_invoice_terms?: string;
  bank_account_details?: string;
  upi_id?: string;
  allow_negative_stock: boolean;
  purchase_accounting_policy: PurchaseAccountingPolicy;
  created_at: string;
  updated_at: string;
}

export interface UpdateCompanyRequest {
  name: string;
  trade_name?: string;
  gstin?: string;
  state_code: string;
  address: string;
  phone?: string;
  email?: string;
  fy_start_month: number;
  invoice_prefix: string;
  default_invoice_terms?: string;
  bank_account_details?: string;
  upi_id?: string;
  allow_negative_stock: boolean;
  purchase_accounting_policy: PurchaseAccountingPolicy;
}

export type PartyType = 'customer' | 'supplier' | 'both';
export type PartyTypeInput = 'CUSTOMER' | 'SUPPLIER' | 'BOTH';
export type BalanceType = 'DR' | 'CR' | 'NIL';

export interface Party {
  id: number;
  company_id: number;
  party_type: PartyType;
  name: string;
  gstin?: string;
  state_code: string;
  address?: string;
  phone?: string;
  email?: string;
  credit_limit_paise: Paise;
  opening_balance_paise: Paise;
  opening_balance_type?: string;
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

export interface PartyWithBalance extends Party {
  outstanding_paise: Paise;
  balance_type: BalanceType;
}

export interface LedgerSummary {
  total_debit_paise: Paise;
  total_credit_paise: Paise;
  net_balance_paise: Paise;
  balance_type: BalanceType;
}

export interface PartyDetail extends PartyWithBalance {
  ledger_summary: LedgerSummary;
  recent_invoices: Invoice[];
}

export interface CreatePartyRequest {
  party_type: PartyTypeInput;
  name: string;
  gstin?: string;
  state_code: string;
  phone?: string;
  email?: string;
  billing_address?: string;
  credit_limit_paise?: Paise;
  opening_balance_paise?: Paise;
  opening_balance_type?: 'DR' | 'CR';
  opening_date?: string;
}

export interface UpdatePartyRequest {
  party_type: PartyTypeInput;
  name: string;
  gstin?: string;
  state_code: string;
  phone?: string;
  email?: string;
  billing_address?: string;
  credit_limit_paise?: Paise;
  is_active?: boolean;
}

export interface ItemUnit {
  id: number;
  item_id: number;
  unit_name: string;
  conversion_factor: number;
  barcode?: string;
  is_default_sale: boolean;
}

export interface StockBreakdown {
  base_qty: BaseQty;
  base_unit_name: string;
  alt_unit_name?: string;
  conversion_factor?: number;
  alt_whole_units?: number;
  alt_remainder_base?: BaseQty;
}

export interface StockMovement {
  id: number;
  company_id: number;
  item_id: number;
  movement_type: string;
  quantity_delta: BaseQty;
  unit_cost_paise: Paise;
  reference_type: string;
  reference_id: number;
  notes?: string;
  created_by_user_id?: number;
  created_at: string;
}

export interface ItemDetail {
  id: number;
  company_id: number;
  sku: string;
  barcode?: string;
  name: string;
  category?: string;
  hsn_code?: string;
  base_unit_name: string;
  gst_rate_bps: BasisPoints;
  purchase_price_paise: Paise;
  sale_price_paise: Paise;
  mrp_paise: Paise;
  reorder_level_base_qty: BaseQty;
  is_active: boolean;
  created_at: string;
  updated_at: string;
  units: ItemUnit[];
  stock: StockBreakdown;
  recent_movements?: StockMovement[];
}

export interface CreateItemRequest {
  sku: string;
  barcode?: string;
  name: string;
  category?: string;
  hsn_code?: string;
  base_unit_name: string;
  alt_unit_name?: string;
  conversion_factor?: number;
  purchase_price_paise: Paise;
  sale_price_paise: Paise;
  mrp_paise?: Paise;
  gst_rate_bps: BasisPoints;
  reorder_level_base_qty?: BaseQty;
  opening_stock_base_qty?: BaseQty;
}

export interface UpdateItemRequest {
  sku: string;
  barcode?: string;
  name: string;
  category?: string;
  hsn_code?: string;
  base_unit_name: string;
  alt_unit_name?: string;
  conversion_factor?: number;
  purchase_price_paise: Paise;
  sale_price_paise: Paise;
  mrp_paise?: Paise;
  gst_rate_bps: BasisPoints;
  reorder_level_base_qty?: BaseQty;
  is_active?: boolean;
}

export interface AdjustStockRequest {
  adjustment_type: 'IN' | 'OUT';
  unit_name?: string;
  quantity: number;
  reason: string;
  timestamp: string;
}

export type InvoiceType = 'sale' | 'purchase' | 'credit_note' | 'debit_note';
export type InvoiceTypeInput = 'SALES' | 'PURCHASE';
export type InvoiceStatus = 'draft' | 'finalized' | 'cancelled';
export type InvoicePaymentModeInput = 'CREDIT' | 'CASH' | 'UPI' | 'BANK_TRANSFER' | 'CHEQUE';
export type PaymentStatus = 'unpaid' | 'partially_paid' | 'paid';
export type SupplyTreatment = 'taxable' | 'zero_rated' | 'exempt';
export type RoundingPolicy = 'none' | 'nearest_rupee';

export interface InvoiceItem {
  id: number;
  invoice_id: number;
  item_id: number;
  item_name?: string;
  hsn_code?: string;
  unit_name: string;
  unit_qty: number;
  conversion_factor: number;
  base_qty: BaseQty;
  unit_price_paise: Paise;
  discount_paise: Paise;
  gst_rate_bps: BasisPoints;
  taxable_paise: Paise;
  cgst_paise: Paise;
  sgst_paise: Paise;
  igst_paise: Paise;
  line_total_paise: Paise;
}

export interface Invoice {
  id: number;
  company_id: number;
  party_id: number;
  invoice_type: InvoiceType;
  invoice_number: string;
  invoice_date: string;
  place_of_supply_state: string;
  is_inter_state: boolean;
  is_tax_inclusive: boolean;
  supply_treatment: SupplyTreatment;
  force_inter_state: boolean;
  status: InvoiceStatus;
  payment_mode: string;
  payment_status: PaymentStatus;
  paid_paise: Paise;
  subtotal_paise: Paise;
  discount_paise: Paise;
  taxable_paise: Paise;
  cgst_paise: Paise;
  sgst_paise: Paise;
  igst_paise: Paise;
  round_off_paise: Paise;
  total_paise: Paise;
  notes?: string;
  terms?: string;
  journal_entry_id?: number;
  cancelled_at?: string;
  cancelled_by_user_id?: number;
  cancel_reason?: string;
  created_by_user_id?: number;
  created_at: string;
  updated_at: string;
}

export interface InvoiceDetail extends Invoice {
  party_name?: string;
  items: InvoiceItem[];
}

export interface InvoiceLineRequest {
  item_id: number;
  unit_name: string;
  unit_qty: number;
  unit_price_paise: Paise;
  discount_paise: Paise;
  gst_rate_bps?: BasisPoints;
}

export interface CreateInvoiceRequest {
  party_id: number;
  invoice_type: InvoiceTypeInput;
  invoice_date: string;
  place_of_supply_state?: string;
  supply_treatment?: SupplyTreatment;
  force_inter_state?: boolean;
  is_tax_inclusive?: boolean;
  invoice_discount_paise?: Paise;
  rounding_policy?: RoundingPolicy;
  payment_mode: InvoicePaymentModeInput;
  notes?: string;
  terms?: string;
  lines: InvoiceLineRequest[];
}

export type PaymentDirectionInput = 'RECEIPT' | 'PAYOUT';
export type PaymentModeInput = 'CASH' | 'UPI' | 'BANK_TRANSFER' | 'CHEQUE';

export interface PaymentAllocation {
  id: number;
  payment_id: number;
  invoice_id: number;
  allocated_paise: Paise;
}

export interface PaymentDetail {
  id: number;
  company_id: number;
  party_id: number;
  party_name?: string;
  direction: 'receipt' | 'payout';
  payment_number: string;
  payment_date: string;
  mode: string;
  amount_paise: Paise;
  reference_no?: string;
  notes?: string;
  journal_entry_id?: number;
  created_by_user_id?: number;
  created_at: string;
  allocated_paise: Paise;
  unallocated_paise: Paise;
  allocations: PaymentAllocation[];
}

export interface CreatePaymentRequest {
  party_id: number;
  direction: PaymentDirectionInput;
  payment_date: string;
  mode: PaymentModeInput;
  amount_paise: Paise;
  reference_no?: string;
  notes?: string;
  allocations: Array<{
    invoice_id: number;
    allocated_paise: Paise;
  }>;
}

export interface DashboardSummary {
  today_sales_paise: Paise;
  today_collections_paise: Paise;
  total_receivables_paise: Paise;
  total_payables_paise: Paise;
  low_stock_count: number;
}

export interface HSNBreakdown {
  hsn_code: string;
  taxable_paise: Paise;
  cgst_paise: Paise;
  sgst_paise: Paise;
  igst_paise: Paise;
  total_tax_paise: Paise;
}

export interface GSTSummaryReport {
  from_date: string;
  to_date: string;
  gstr1: {
    total_taxable_paise: Paise;
    cgst_paise: Paise;
    sgst_paise: Paise;
    igst_paise: Paise;
    total_tax_paise: Paise;
    hsn_breakdown: HSNBreakdown[];
  };
  gstr3b: {
    outward_taxable_supplies_paise: Paise;
    cgst_paise: Paise;
    sgst_paise: Paise;
    igst_paise: Paise;
    total_tax_paise: Paise;
  };
}

export interface PartyStatementLine {
  date: string;
  reference_number: string;
  transaction_type: string;
  description: string;
  debit_paise: Paise;
  credit_paise: Paise;
  running_balance_paise: Paise;
  balance_type: BalanceType;
}

export interface PartyStatementReport {
  party: Party;
  from_date: string;
  to_date: string;
  opening_balance_paise: Paise;
  opening_balance_type: BalanceType;
  closing_balance_paise: Paise;
  closing_balance_type: BalanceType;
  transactions: PartyStatementLine[];
}

export interface StockSummaryItem {
  item_id: number;
  item_name: string;
  sku: string;
  hsn_code: string;
  current_stock_qty: BaseQty;
  unit: string;
  reorder_threshold: BaseQty;
  unit_cost_paise: Paise;
  total_valuation_paise: Paise;
  low_stock: boolean;
}

export interface StockSummaryReport {
  total_valuation_paise: Paise;
  total_item_count: number;
  low_stock_item_count: number;
  items: StockSummaryItem[];
}

export interface BackupRecord {
  id: number;
  file_name: string;
  size_bytes: number;
  sha256: string;
  backup_type: string;
  integrity_ok: boolean;
  status: 'success' | 'failed';
  error_message?: string;
  created_at: string;
}

export interface SystemInfo {
  app: string;
  version: string;
  go_version: string;
  mode: string;
  data_dir: string;
  db_path: string;
  backup_dir: string;
  log_dir: string;
  developer: string;
  license: string;
  repo_url: string;
  linkedin_url: string;
  website_url: string;
  sponsor_url: string;
  support_email: string;
}

export interface UpdateInfo {
  current_version: string;
  latest_version: string;
  update_available: boolean;
  release_name: string;
  release_notes: string;
  published_at: string;
  asset_name?: string;
  asset_size_bytes?: number;
  download_url?: string;
  html_url: string;
}

export interface ApplyUpdateResponse {
  status: string;
  installer_path: string;
  message: string;
}
