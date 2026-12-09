-- 001_initial_schema.sql
-- GoLedgerly Phase 1 Initial Database Schema
-- All monetary amounts are stored as INTEGER in paise (1 INR = 100 paise).
-- All GST rates are stored as INTEGER in basis points (e.g., 1800 = 18.00%).

CREATE TABLE IF NOT EXISTS companies (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL CHECK (length(trim(name)) > 0),
    trade_name TEXT NOT NULL DEFAULT '',
    gstin TEXT NOT NULL DEFAULT '' CHECK (gstin = '' OR length(gstin) = 15),
    state_code TEXT NOT NULL CHECK (length(state_code) = 2),
    address TEXT NOT NULL DEFAULT '',
    phone TEXT NOT NULL DEFAULT '',
    email TEXT NOT NULL DEFAULT '',
    fy_start_month INTEGER NOT NULL DEFAULT 4 CHECK (fy_start_month BETWEEN 1 AND 12),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE TABLE IF NOT EXISTS users (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    company_id INTEGER NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    username TEXT NOT NULL CHECK (length(trim(username)) > 0),
    full_name TEXT NOT NULL CHECK (length(trim(full_name)) > 0),
    password_hash TEXT NOT NULL CHECK (length(password_hash) > 0),
    role TEXT NOT NULL CHECK (role IN ('admin', 'manager', 'cashier', 'auditor')),
    is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    UNIQUE (company_id, username)
);

CREATE TABLE IF NOT EXISTS document_sequences (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    company_id INTEGER NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    doc_type TEXT NOT NULL CHECK (doc_type IN ('sale', 'purchase', 'credit_note', 'debit_note', 'journal', 'receipt', 'payout')),
    financial_year TEXT NOT NULL CHECK (length(trim(financial_year)) > 0),
    prefix TEXT NOT NULL DEFAULT '',
    next_number INTEGER NOT NULL DEFAULT 1 CHECK (next_number >= 1),
    UNIQUE (company_id, doc_type, financial_year)
);

CREATE TABLE IF NOT EXISTS parties (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    company_id INTEGER NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    party_type TEXT NOT NULL CHECK (party_type IN ('customer', 'supplier', 'both')),
    name TEXT NOT NULL CHECK (length(trim(name)) > 0),
    gstin TEXT NOT NULL DEFAULT '' CHECK (gstin = '' OR length(gstin) = 15),
    state_code TEXT NOT NULL CHECK (length(state_code) = 2),
    address TEXT NOT NULL DEFAULT '',
    phone TEXT NOT NULL DEFAULT '',
    email TEXT NOT NULL DEFAULT '',
    opening_balance_paise INTEGER NOT NULL DEFAULT 0,
    is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);
CREATE INDEX IF NOT EXISTS idx_parties_company_type ON parties(company_id, party_type);
CREATE INDEX IF NOT EXISTS idx_parties_name ON parties(company_id, name);

CREATE TABLE IF NOT EXISTS items (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    company_id INTEGER NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    sku TEXT NOT NULL CHECK (length(trim(sku)) > 0),
    name TEXT NOT NULL CHECK (length(trim(name)) > 0),
    hsn_code TEXT NOT NULL DEFAULT '',
    base_unit_name TEXT NOT NULL CHECK (length(trim(base_unit_name)) > 0),
    gst_rate_bps INTEGER NOT NULL DEFAULT 0 CHECK (gst_rate_bps >= 0 AND gst_rate_bps <= 10000),
    purchase_price_paise INTEGER NOT NULL DEFAULT 0 CHECK (purchase_price_paise >= 0),
    sale_price_paise INTEGER NOT NULL DEFAULT 0 CHECK (sale_price_paise >= 0),
    reorder_level_base_qty INTEGER NOT NULL DEFAULT 0 CHECK (reorder_level_base_qty >= 0),
    is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    UNIQUE (company_id, sku)
);
CREATE INDEX IF NOT EXISTS idx_items_name ON items(company_id, name);

CREATE TABLE IF NOT EXISTS item_units (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    item_id INTEGER NOT NULL REFERENCES items(id) ON DELETE CASCADE,
    unit_name TEXT NOT NULL CHECK (length(trim(unit_name)) > 0),
    conversion_factor INTEGER NOT NULL CHECK (conversion_factor > 0),
    barcode TEXT NOT NULL DEFAULT '',
    is_default_sale INTEGER NOT NULL DEFAULT 0 CHECK (is_default_sale IN (0, 1)),
    UNIQUE (item_id, unit_name)
);

CREATE TABLE IF NOT EXISTS stock_movements (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    company_id INTEGER NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    item_id INTEGER NOT NULL REFERENCES items(id) ON DELETE RESTRICT,
    movement_type TEXT NOT NULL CHECK (movement_type IN ('opening', 'purchase', 'sale', 'sale_return', 'purchase_return', 'adjustment')),
    quantity_delta INTEGER NOT NULL CHECK (quantity_delta <> 0),
    unit_cost_paise INTEGER NOT NULL DEFAULT 0 CHECK (unit_cost_paise >= 0),
    reference_type TEXT NOT NULL DEFAULT '',
    reference_id INTEGER NOT NULL DEFAULT 0,
    notes TEXT NOT NULL DEFAULT '',
    created_by_user_id INTEGER REFERENCES users(id) ON DELETE RESTRICT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);
CREATE INDEX IF NOT EXISTS idx_stock_movements_item ON stock_movements(company_id, item_id, created_at);

CREATE TABLE IF NOT EXISTS accounts (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    company_id INTEGER NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    code TEXT NOT NULL CHECK (length(trim(code)) > 0),
    name TEXT NOT NULL CHECK (length(trim(name)) > 0),
    account_type TEXT NOT NULL CHECK (account_type IN ('asset', 'liability', 'equity', 'income', 'expense')),
    parent_id INTEGER REFERENCES accounts(id) ON DELETE RESTRICT,
    is_system INTEGER NOT NULL DEFAULT 0 CHECK (is_system IN (0, 1)),
    opening_balance_paise INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    UNIQUE (company_id, code)
);

CREATE TABLE IF NOT EXISTS journal_entries (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    company_id INTEGER NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    entry_number TEXT NOT NULL CHECK (length(trim(entry_number)) > 0),
    entry_date TEXT NOT NULL CHECK (length(entry_date) = 10),
    narration TEXT NOT NULL DEFAULT '',
    reference_type TEXT NOT NULL DEFAULT '',
    reference_id INTEGER NOT NULL DEFAULT 0,
    is_posted INTEGER NOT NULL DEFAULT 0 CHECK (is_posted IN (0, 1)),
    reversed_entry_id INTEGER REFERENCES journal_entries(id) ON DELETE RESTRICT,
    created_by_user_id INTEGER REFERENCES users(id) ON DELETE RESTRICT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    UNIQUE (company_id, entry_number)
);
CREATE INDEX IF NOT EXISTS idx_journal_entries_date ON journal_entries(company_id, entry_date);

CREATE TABLE IF NOT EXISTS journal_lines (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    journal_entry_id INTEGER NOT NULL REFERENCES journal_entries(id) ON DELETE CASCADE,
    account_id INTEGER NOT NULL REFERENCES accounts(id) ON DELETE RESTRICT,
    party_id INTEGER REFERENCES parties(id) ON DELETE RESTRICT,
    debit_paise INTEGER NOT NULL DEFAULT 0 CHECK (debit_paise >= 0),
    credit_paise INTEGER NOT NULL DEFAULT 0 CHECK (credit_paise >= 0),
    description TEXT NOT NULL DEFAULT '',
    CHECK ((debit_paise > 0 AND credit_paise = 0) OR (credit_paise > 0 AND debit_paise = 0))
);
CREATE INDEX IF NOT EXISTS idx_journal_lines_entry ON journal_lines(journal_entry_id);
CREATE INDEX IF NOT EXISTS idx_journal_lines_account ON journal_lines(account_id);

CREATE TABLE IF NOT EXISTS invoices (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    company_id INTEGER NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    party_id INTEGER NOT NULL REFERENCES parties(id) ON DELETE RESTRICT,
    invoice_type TEXT NOT NULL CHECK (invoice_type IN ('sale', 'purchase', 'credit_note', 'debit_note')),
    invoice_number TEXT NOT NULL CHECK (length(trim(invoice_number)) > 0),
    invoice_date TEXT NOT NULL CHECK (length(invoice_date) = 10),
    place_of_supply_state TEXT NOT NULL CHECK (length(place_of_supply_state) = 2),
    is_inter_state INTEGER NOT NULL DEFAULT 0 CHECK (is_inter_state IN (0, 1)),
    is_tax_inclusive INTEGER NOT NULL DEFAULT 0 CHECK (is_tax_inclusive IN (0, 1)),
    status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'finalized', 'cancelled')),
    subtotal_paise INTEGER NOT NULL DEFAULT 0 CHECK (subtotal_paise >= 0),
    discount_paise INTEGER NOT NULL DEFAULT 0 CHECK (discount_paise >= 0),
    taxable_paise INTEGER NOT NULL DEFAULT 0 CHECK (taxable_paise >= 0),
    cgst_paise INTEGER NOT NULL DEFAULT 0 CHECK (cgst_paise >= 0),
    sgst_paise INTEGER NOT NULL DEFAULT 0 CHECK (sgst_paise >= 0),
    igst_paise INTEGER NOT NULL DEFAULT 0 CHECK (igst_paise >= 0),
    round_off_paise INTEGER NOT NULL DEFAULT 0,
    total_paise INTEGER NOT NULL DEFAULT 0 CHECK (total_paise >= 0),
    journal_entry_id INTEGER REFERENCES journal_entries(id) ON DELETE RESTRICT,
    cancelled_at TEXT,
    cancelled_by_user_id INTEGER REFERENCES users(id) ON DELETE RESTRICT,
    cancel_reason TEXT NOT NULL DEFAULT '',
    created_by_user_id INTEGER REFERENCES users(id) ON DELETE RESTRICT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    UNIQUE (company_id, invoice_type, invoice_number)
);
CREATE INDEX IF NOT EXISTS idx_invoices_party ON invoices(company_id, party_id, invoice_date);

CREATE TABLE IF NOT EXISTS invoice_items (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    invoice_id INTEGER NOT NULL REFERENCES invoices(id) ON DELETE CASCADE,
    item_id INTEGER NOT NULL REFERENCES items(id) ON DELETE RESTRICT,
    unit_name TEXT NOT NULL CHECK (length(trim(unit_name)) > 0),
    unit_qty INTEGER NOT NULL CHECK (unit_qty > 0),
    conversion_factor INTEGER NOT NULL CHECK (conversion_factor > 0),
    base_qty INTEGER NOT NULL CHECK (base_qty > 0),
    unit_price_paise INTEGER NOT NULL CHECK (unit_price_paise >= 0),
    discount_paise INTEGER NOT NULL DEFAULT 0 CHECK (discount_paise >= 0),
    gst_rate_bps INTEGER NOT NULL DEFAULT 0 CHECK (gst_rate_bps >= 0 AND gst_rate_bps <= 10000),
    taxable_paise INTEGER NOT NULL DEFAULT 0 CHECK (taxable_paise >= 0),
    cgst_paise INTEGER NOT NULL DEFAULT 0 CHECK (cgst_paise >= 0),
    sgst_paise INTEGER NOT NULL DEFAULT 0 CHECK (sgst_paise >= 0),
    igst_paise INTEGER NOT NULL DEFAULT 0 CHECK (igst_paise >= 0),
    line_total_paise INTEGER NOT NULL DEFAULT 0 CHECK (line_total_paise >= 0)
);
CREATE INDEX IF NOT EXISTS idx_invoice_items_invoice ON invoice_items(invoice_id);

CREATE TABLE IF NOT EXISTS payments (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    company_id INTEGER NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    party_id INTEGER NOT NULL REFERENCES parties(id) ON DELETE RESTRICT,
    direction TEXT NOT NULL CHECK (direction IN ('receipt', 'payout')),
    payment_number TEXT NOT NULL CHECK (length(trim(payment_number)) > 0),
    payment_date TEXT NOT NULL CHECK (length(payment_date) = 10),
    mode TEXT NOT NULL CHECK (mode IN ('cash', 'bank', 'upi', 'cheque', 'neft', 'rtgs')),
    amount_paise INTEGER NOT NULL CHECK (amount_paise > 0),
    reference_no TEXT NOT NULL DEFAULT '',
    journal_entry_id INTEGER REFERENCES journal_entries(id) ON DELETE RESTRICT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    UNIQUE (company_id, direction, payment_number)
);

CREATE TABLE IF NOT EXISTS payment_allocations (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    payment_id INTEGER NOT NULL REFERENCES payments(id) ON DELETE RESTRICT,
    invoice_id INTEGER NOT NULL REFERENCES invoices(id) ON DELETE RESTRICT,
    allocated_paise INTEGER NOT NULL CHECK (allocated_paise > 0),
    UNIQUE (payment_id, invoice_id)
);

CREATE TABLE IF NOT EXISTS audit_logs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    company_id INTEGER NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    user_id INTEGER REFERENCES users(id) ON DELETE RESTRICT,
    action TEXT NOT NULL CHECK (length(trim(action)) > 0),
    entity_type TEXT NOT NULL CHECK (length(trim(entity_type)) > 0),
    entity_id INTEGER NOT NULL DEFAULT 0,
    details TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);
CREATE INDEX IF NOT EXISTS idx_audit_logs_entity ON audit_logs(company_id, entity_type, entity_id);

CREATE TABLE IF NOT EXISTS backup_history (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    file_path TEXT NOT NULL CHECK (length(trim(file_path)) > 0),
    size_bytes INTEGER NOT NULL DEFAULT 0 CHECK (size_bytes >= 0),
    sha256 TEXT NOT NULL DEFAULT '',
    backup_type TEXT NOT NULL CHECK (backup_type IN ('manual', 'scheduled', 'pre_restore')),
    integrity_ok INTEGER NOT NULL DEFAULT 0 CHECK (integrity_ok IN (0, 1)),
    status TEXT NOT NULL CHECK (status IN ('success', 'failed')),
    error_message TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

-- Immutability Guards: Finalized financial records must never be silently deleted or altered.

CREATE TRIGGER IF NOT EXISTS trg_prevent_delete_non_draft_invoice
BEFORE DELETE ON invoices
WHEN OLD.status <> 'draft'
BEGIN
    SELECT RAISE(ABORT, 'finalized or cancelled invoices cannot be deleted');
END;

CREATE TRIGGER IF NOT EXISTS trg_prevent_delete_posted_journal
BEFORE DELETE ON journal_entries
WHEN OLD.is_posted = 1
BEGIN
    SELECT RAISE(ABORT, 'posted journal entries cannot be deleted');
END;

CREATE TRIGGER IF NOT EXISTS trg_prevent_update_posted_journal
BEFORE UPDATE ON journal_entries
WHEN OLD.is_posted = 1
BEGIN
    SELECT RAISE(ABORT, 'posted journal entries cannot be modified; use a reversal entry');
END;

CREATE TRIGGER IF NOT EXISTS trg_prevent_update_posted_journal_lines
BEFORE UPDATE ON journal_lines
WHEN EXISTS (SELECT 1 FROM journal_entries je WHERE je.id = OLD.journal_entry_id AND je.is_posted = 1)
BEGIN
    SELECT RAISE(ABORT, 'lines of a posted journal entry cannot be modified');
END;

CREATE TRIGGER IF NOT EXISTS trg_prevent_delete_posted_journal_lines
BEFORE DELETE ON journal_lines
WHEN EXISTS (SELECT 1 FROM journal_entries je WHERE je.id = OLD.journal_entry_id AND je.is_posted = 1)
BEGIN
    SELECT RAISE(ABORT, 'lines of a posted journal entry cannot be deleted');
END;

CREATE TRIGGER IF NOT EXISTS trg_prevent_update_stock_movements
BEFORE UPDATE ON stock_movements
BEGIN
    SELECT RAISE(ABORT, 'stock_movements are immutable; record a new adjustment movement');
END;

CREATE TRIGGER IF NOT EXISTS trg_prevent_delete_stock_movements
BEFORE DELETE ON stock_movements
BEGIN
    SELECT RAISE(ABORT, 'stock_movements cannot be deleted');
END;
