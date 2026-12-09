package models

import "time"

// Paise represents Indian currency in integer paise (1 INR = 100 paise).
type Paise = int64

// BasisPoints represents rates in 1/100th of a percent (e.g., 1800 = 18.00%).
type BasisPoints = int64

// BaseQty represents inventory quantity in integer base units.
type BaseQty = int64

// UserRole defines role-based authorization levels.
type UserRole string

const (
	RoleAdmin   UserRole = "admin"
	RoleManager UserRole = "manager"
	RoleCashier UserRole = "cashier"
	RoleAuditor UserRole = "auditor"
)

// Company represents a business entity using GoLedgerly.
type Company struct {
	ID                       int64     `json:"id"`
	Name                     string    `json:"name"`
	TradeName                string    `json:"trade_name,omitempty"`
	GSTIN                    string    `json:"gstin,omitempty"`
	StateCode                string    `json:"state_code"`
	Address                  string    `json:"address"`
	Phone                    string    `json:"phone,omitempty"`
	Email                    string    `json:"email,omitempty"`
	FYStartMonth             int       `json:"fy_start_month"`
	InvoicePrefix            string    `json:"invoice_prefix"`
	DefaultInvoiceTerms      string    `json:"default_invoice_terms,omitempty"`
	BankAccountDetails       string    `json:"bank_account_details,omitempty"`
	UPIID                    string    `json:"upi_id,omitempty"`
	AllowNegativeStock       bool      `json:"allow_negative_stock"`
	PurchaseAccountingPolicy string    `json:"purchase_accounting_policy"`
	CreatedAt                time.Time `json:"created_at"`
	UpdatedAt                time.Time `json:"updated_at"`
}

// User represents an authenticated operator or administrator.
type User struct {
	ID           int64     `json:"id"`
	CompanyID    int64     `json:"company_id"`
	Username     string    `json:"username"`
	FullName     string    `json:"full_name"`
	PasswordHash string    `json:"-"`
	Role         UserRole  `json:"role"`
	IsActive     bool      `json:"is_active"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// DocumentSequence tracks sequential numbering per document type and financial year.
type DocumentSequence struct {
	ID            int64  `json:"id"`
	CompanyID     int64  `json:"company_id"`
	DocType       string `json:"doc_type"`
	FinancialYear string `json:"financial_year"`
	Prefix        string `json:"prefix"`
	NextNumber    int64  `json:"next_number"`
}

// PartyType distinguishes customers, suppliers, or both.
type PartyType string

const (
	PartyCustomer PartyType = "customer"
	PartySupplier PartyType = "supplier"
	PartyBoth     PartyType = "both"
)

// Party represents a customer or supplier.
type Party struct {
	ID                  int64     `json:"id"`
	CompanyID           int64     `json:"company_id"`
	PartyType           PartyType `json:"party_type"`
	Name                string    `json:"name"`
	GSTIN               string    `json:"gstin,omitempty"`
	StateCode           string    `json:"state_code"`
	Address             string    `json:"address,omitempty"`
	Phone               string    `json:"phone,omitempty"`
	Email               string    `json:"email,omitempty"`
	CreditLimitPaise    Paise     `json:"credit_limit_paise"`
	OpeningBalancePaise Paise     `json:"opening_balance_paise"`
	OpeningBalanceType  string    `json:"opening_balance_type,omitempty"`
	IsActive            bool      `json:"is_active"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

// Item represents an inventory SKU in the electrical/hardware catalog.
type Item struct {
	ID                  int64       `json:"id"`
	CompanyID           int64       `json:"company_id"`
	SKU                 string      `json:"sku"`
	Barcode             string      `json:"barcode,omitempty"`
	Name                string      `json:"name"`
	Category            string      `json:"category,omitempty"`
	HSNCode             string      `json:"hsn_code,omitempty"`
	BaseUnitName        string      `json:"base_unit_name"`
	GSTRateBPS          BasisPoints `json:"gst_rate_bps"`
	PurchasePricePaise  Paise       `json:"purchase_price_paise"`
	SalePricePaise      Paise       `json:"sale_price_paise"`
	MRPPaise            Paise       `json:"mrp_paise"`
	ReorderLevelBaseQty BaseQty     `json:"reorder_level_base_qty"`
	IsActive            bool        `json:"is_active"`
	CreatedAt           time.Time   `json:"created_at"`
	UpdatedAt           time.Time   `json:"updated_at"`
}

// ItemUnit defines a secondary unit conversion relative to the item's base unit.
// Example: 1 Box = 12 Pieces -> UnitName="Box", ConversionFactor=12.
type ItemUnit struct {
	ID               int64  `json:"id"`
	ItemID           int64  `json:"item_id"`
	UnitName         string `json:"unit_name"`
	ConversionFactor int64  `json:"conversion_factor"`
	Barcode          string `json:"barcode,omitempty"`
	IsDefaultSale    bool   `json:"is_default_sale"`
}

// MovementType classifies stock ledger entries.
type MovementType string

const (
	MovementOpening    MovementType = "opening"
	MovementPurchase   MovementType = "purchase"
	MovementSale       MovementType = "sale"
	MovementSaleReturn MovementType = "sale_return"
	MovementPurchReturn MovementType = "purchase_return"
	MovementAdjustment MovementType = "adjustment"
)

// StockMovement is an immutable stock ledger entry in base units.
type StockMovement struct {
	ID              int64        `json:"id"`
	CompanyID       int64        `json:"company_id"`
	ItemID          int64        `json:"item_id"`
	MovementType    MovementType `json:"movement_type"`
	QuantityDelta   BaseQty      `json:"quantity_delta"`
	UnitCostPaise   Paise        `json:"unit_cost_paise"`
	ReferenceType   string       `json:"reference_type"`
	ReferenceID     int64        `json:"reference_id"`
	Notes           string       `json:"notes,omitempty"`
	CreatedByUserID *int64       `json:"created_by_user_id,omitempty"`
	CreatedAt       time.Time    `json:"created_at"`
}

// InvoiceType distinguishes sales, purchases, and credit/debit notes.
type InvoiceType string

const (
	InvoiceSale       InvoiceType = "sale"
	InvoicePurchase   InvoiceType = "purchase"
	InvoiceCreditNote InvoiceType = "credit_note"
	InvoiceDebitNote  InvoiceType = "debit_note"
)

// InvoiceStatus tracks lifecycle without ever deleting finalized records.
type InvoiceStatus string

const (
	StatusDraft     InvoiceStatus = "draft"
	StatusFinalized InvoiceStatus = "finalized"
	StatusCancelled InvoiceStatus = "cancelled"
)

// Invoice represents a GST-compliant sales or purchase document.
type Invoice struct {
	ID                 int64         `json:"id"`
	CompanyID          int64         `json:"company_id"`
	PartyID            int64         `json:"party_id"`
	InvoiceType        InvoiceType   `json:"invoice_type"`
	InvoiceNumber      string        `json:"invoice_number"`
	InvoiceDate        string        `json:"invoice_date"`
	PlaceOfSupplyState string        `json:"place_of_supply_state"`
	IsInterState       bool          `json:"is_inter_state"`
	IsTaxInclusive     bool          `json:"is_tax_inclusive"`
	SupplyTreatment    string        `json:"supply_treatment"`
	ForceInterState    bool          `json:"force_inter_state"`
	Status             InvoiceStatus `json:"status"`
	PaymentMode        string        `json:"payment_mode"`
	PaymentStatus      string        `json:"payment_status"`
	PaidPaise          Paise         `json:"paid_paise"`
	SubtotalPaise      Paise         `json:"subtotal_paise"`
	DiscountPaise      Paise         `json:"discount_paise"`
	TaxablePaise       Paise         `json:"taxable_paise"`
	CGSTPaise          Paise         `json:"cgst_paise"`
	SGSTPaise          Paise         `json:"sgst_paise"`
	IGSTPaise          Paise         `json:"igst_paise"`
	RoundOffPaise      Paise         `json:"round_off_paise"`
	TotalPaise         Paise         `json:"total_paise"`
	Notes              string        `json:"notes,omitempty"`
	Terms              string        `json:"terms,omitempty"`
	JournalEntryID     *int64        `json:"journal_entry_id,omitempty"`
	CancelledAt        *time.Time    `json:"cancelled_at,omitempty"`
	CancelledByUserID  *int64        `json:"cancelled_by_user_id,omitempty"`
	CancelReason       string        `json:"cancel_reason,omitempty"`
	CreatedByUserID    *int64        `json:"created_by_user_id,omitempty"`
	CreatedAt          time.Time     `json:"created_at"`
	UpdatedAt          time.Time     `json:"updated_at"`
}

// InvoiceItem represents a line item on an invoice.
type InvoiceItem struct {
	ID               int64       `json:"id"`
	InvoiceID        int64       `json:"invoice_id"`
	ItemID           int64       `json:"item_id"`
	ItemName         string      `json:"item_name,omitempty"`
	HSNCode          string      `json:"hsn_code,omitempty"`
	UnitName         string      `json:"unit_name"`
	UnitQty          int64       `json:"unit_qty"`
	ConversionFactor int64       `json:"conversion_factor"`
	BaseQty          BaseQty     `json:"base_qty"`
	UnitPricePaise   Paise       `json:"unit_price_paise"`
	DiscountPaise    Paise       `json:"discount_paise"`
	GSTRateBPS       BasisPoints `json:"gst_rate_bps"`
	TaxablePaise     Paise       `json:"taxable_paise"`
	CGSTPaise        Paise       `json:"cgst_paise"`
	SGSTPaise        Paise       `json:"sgst_paise"`
	IGSTPaise        Paise       `json:"igst_paise"`
	LineTotalPaise   Paise       `json:"line_total_paise"`
}

// AccountType represents the 5 standard accounting classifications.
type AccountType string

const (
	AccountAsset     AccountType = "asset"
	AccountLiability AccountType = "liability"
	AccountEquity    AccountType = "equity"
	AccountIncome    AccountType = "income"
	AccountExpense   AccountType = "expense"
)

// Account represents a general ledger account.
type Account struct {
	ID                  int64       `json:"id"`
	CompanyID           int64       `json:"company_id"`
	Code                string      `json:"code"`
	Name                string      `json:"name"`
	AccountType         AccountType `json:"account_type"`
	ParentID            *int64      `json:"parent_id,omitempty"`
	IsSystem            bool        `json:"is_system"`
	OpeningBalancePaise Paise       `json:"opening_balance_paise"`
	CreatedAt           time.Time   `json:"created_at"`
}

// JournalEntry represents a balanced double-entry accounting header.
type JournalEntry struct {
	ID              int64     `json:"id"`
	CompanyID       int64     `json:"company_id"`
	EntryNumber     string    `json:"entry_number"`
	EntryDate       string    `json:"entry_date"`
	Narration       string    `json:"narration"`
	ReferenceType   string    `json:"reference_type"`
	ReferenceID     int64     `json:"reference_id"`
	IsPosted        bool      `json:"is_posted"`
	ReversedEntryID *int64    `json:"reversed_entry_id,omitempty"`
	CreatedByUserID *int64    `json:"created_by_user_id,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
}

// JournalLine represents a single debit or credit line within a JournalEntry.
type JournalLine struct {
	ID             int64  `json:"id"`
	JournalEntryID int64  `json:"journal_entry_id"`
	AccountID      int64  `json:"account_id"`
	PartyID        *int64 `json:"party_id,omitempty"`
	DebitPaise     Paise  `json:"debit_paise"`
	CreditPaise    Paise  `json:"credit_paise"`
	Description    string `json:"description,omitempty"`
}

// PaymentDirection distinguishes receipts from payouts.
type PaymentDirection string

const (
	PaymentReceipt PaymentDirection = "receipt"
	PaymentPayout  PaymentDirection = "payout"
)

// Payment represents a cash, bank, or UPI payment record.
type Payment struct {
	ID              int64            `json:"id"`
	CompanyID       int64            `json:"company_id"`
	PartyID         int64            `json:"party_id"`
	Direction       PaymentDirection `json:"direction"`
	PaymentNumber   string           `json:"payment_number"`
	PaymentDate     string           `json:"payment_date"`
	Mode            string           `json:"mode"`
	AmountPaise     Paise            `json:"amount_paise"`
	ReferenceNo     string           `json:"reference_no,omitempty"`
	Notes           string           `json:"notes,omitempty"`
	JournalEntryID  *int64           `json:"journal_entry_id,omitempty"`
	CreatedByUserID *int64           `json:"created_by_user_id,omitempty"`
	CreatedAt       time.Time        `json:"created_at"`
}

// PaymentAllocation links a payment to specific invoices.
type PaymentAllocation struct {
	ID             int64 `json:"id"`
	PaymentID      int64 `json:"payment_id"`
	InvoiceID      int64 `json:"invoice_id"`
	AllocatedPaise Paise `json:"allocated_paise"`
}

// AuditLog records security-sensitive and financial state changes.
type AuditLog struct {
	ID         int64     `json:"id"`
	CompanyID  int64     `json:"company_id"`
	UserID     *int64    `json:"user_id,omitempty"`
	Action     string    `json:"action"`
	EntityType string    `json:"entity_type"`
	EntityID   int64     `json:"entity_id"`
	Details    string    `json:"details"`
	CreatedAt  time.Time `json:"created_at"`
}

// BackupRecord tracks backup operations and integrity verification results.
type BackupRecord struct {
	ID             int64     `json:"id"`
	FilePath       string    `json:"file_path"`
	SizeBytes      int64     `json:"size_bytes"`
	SHA256         string    `json:"sha256"`
	BackupType     string    `json:"backup_type"`
	IntegrityOK    bool      `json:"integrity_ok"`
	Status         string    `json:"status"`
	ErrorMessage   string    `json:"error_message,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
}
