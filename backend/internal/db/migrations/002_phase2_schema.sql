-- 002_phase2_schema.sql
-- Phase 2 schema additions: business settings, party credit limits, item barcode/category/MRP,
-- invoice payment tracking & terms, and expanded payment modes.

ALTER TABLE companies ADD COLUMN invoice_prefix TEXT NOT NULL DEFAULT 'INV-';
ALTER TABLE companies ADD COLUMN default_invoice_terms TEXT NOT NULL DEFAULT '';
ALTER TABLE companies ADD COLUMN bank_account_details TEXT NOT NULL DEFAULT '';
ALTER TABLE companies ADD COLUMN upi_id TEXT NOT NULL DEFAULT '';
ALTER TABLE companies ADD COLUMN allow_negative_stock INTEGER NOT NULL DEFAULT 0 CHECK (allow_negative_stock IN (0, 1));
ALTER TABLE companies ADD COLUMN purchase_accounting_policy TEXT NOT NULL DEFAULT 'inventory' CHECK (purchase_accounting_policy IN ('inventory', 'purchase'));

ALTER TABLE parties ADD COLUMN credit_limit_paise INTEGER NOT NULL DEFAULT 0 CHECK (credit_limit_paise >= 0);
ALTER TABLE parties ADD COLUMN opening_balance_type TEXT NOT NULL DEFAULT '' CHECK (opening_balance_type IN ('', 'dr', 'cr'));
CREATE INDEX IF NOT EXISTS idx_parties_phone ON parties(company_id, phone);
CREATE UNIQUE INDEX IF NOT EXISTS idx_parties_company_gstin ON parties(company_id, gstin) WHERE gstin <> '';

ALTER TABLE items ADD COLUMN barcode TEXT NOT NULL DEFAULT '';
ALTER TABLE items ADD COLUMN category TEXT NOT NULL DEFAULT '';
ALTER TABLE items ADD COLUMN mrp_paise INTEGER NOT NULL DEFAULT 0 CHECK (mrp_paise >= 0);
CREATE UNIQUE INDEX IF NOT EXISTS idx_items_company_barcode ON items(company_id, barcode) WHERE barcode <> '';
CREATE INDEX IF NOT EXISTS idx_items_search ON items(company_id, name, sku);

ALTER TABLE invoices ADD COLUMN payment_mode TEXT NOT NULL DEFAULT 'credit' CHECK (payment_mode IN ('credit', 'cash', 'upi', 'bank_transfer', 'cheque'));
ALTER TABLE invoices ADD COLUMN payment_status TEXT NOT NULL DEFAULT 'unpaid' CHECK (payment_status IN ('unpaid', 'partially_paid', 'paid'));
ALTER TABLE invoices ADD COLUMN paid_paise INTEGER NOT NULL DEFAULT 0 CHECK (paid_paise >= 0);
ALTER TABLE invoices ADD COLUMN notes TEXT NOT NULL DEFAULT '';
ALTER TABLE invoices ADD COLUMN terms TEXT NOT NULL DEFAULT '';
ALTER TABLE invoices ADD COLUMN supply_treatment TEXT NOT NULL DEFAULT 'taxable' CHECK (supply_treatment IN ('taxable', 'zero_rated', 'exempt'));
ALTER TABLE invoices ADD COLUMN force_inter_state INTEGER NOT NULL DEFAULT 0 CHECK (force_inter_state IN (0, 1));

ALTER TABLE invoice_items ADD COLUMN item_name TEXT NOT NULL DEFAULT '';
ALTER TABLE invoice_items ADD COLUMN hsn_code TEXT NOT NULL DEFAULT '';

-- Recreate payments & payment_allocations to support 'bank_transfer', notes, and created_by_user_id.
DROP TABLE IF EXISTS payment_allocations;
DROP TABLE IF EXISTS payments;

CREATE TABLE payments (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    company_id INTEGER NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    party_id INTEGER NOT NULL REFERENCES parties(id) ON DELETE RESTRICT,
    direction TEXT NOT NULL CHECK (direction IN ('receipt', 'payout')),
    payment_number TEXT NOT NULL CHECK (length(trim(payment_number)) > 0),
    payment_date TEXT NOT NULL CHECK (length(payment_date) = 10),
    mode TEXT NOT NULL CHECK (mode IN ('cash', 'upi', 'bank_transfer', 'cheque', 'bank', 'neft', 'rtgs')),
    amount_paise INTEGER NOT NULL CHECK (amount_paise > 0),
    reference_no TEXT NOT NULL DEFAULT '',
    notes TEXT NOT NULL DEFAULT '',
    journal_entry_id INTEGER REFERENCES journal_entries(id) ON DELETE RESTRICT,
    created_by_user_id INTEGER REFERENCES users(id) ON DELETE RESTRICT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    UNIQUE (company_id, direction, payment_number)
);
CREATE INDEX IF NOT EXISTS idx_payments_party ON payments(company_id, party_id, payment_date);

CREATE TABLE payment_allocations (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    payment_id INTEGER NOT NULL REFERENCES payments(id) ON DELETE RESTRICT,
    invoice_id INTEGER NOT NULL REFERENCES invoices(id) ON DELETE RESTRICT,
    allocated_paise INTEGER NOT NULL CHECK (allocated_paise > 0),
    UNIQUE (payment_id, invoice_id)
);
CREATE INDEX IF NOT EXISTS idx_payment_allocations_invoice ON payment_allocations(invoice_id);
