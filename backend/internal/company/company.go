package company

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"goledgerly/internal/accounting"
	"goledgerly/internal/billing"
	"goledgerly/internal/db"
	"goledgerly/internal/models"
	"strings"
	"time"
)

// Re-export system account codes from accounting for convenience.
const (
	CodeCashInHand           = accounting.CodeCashInHand
	CodeBankAccount          = accounting.CodeBankAccount
	CodeAccountsReceivable   = accounting.CodeAccountsReceivable
	CodeInventory            = accounting.CodeInventory
	CodeInputCGST            = accounting.CodeInputCGST
	CodeInputSGST            = accounting.CodeInputSGST
	CodeInputIGST            = accounting.CodeInputIGST
	CodeAccountsPayable      = accounting.CodeAccountsPayable
	CodeOutputCGST           = accounting.CodeOutputCGST
	CodeOutputSGST           = accounting.CodeOutputSGST
	CodeOutputIGST           = accounting.CodeOutputIGST
	CodeOpeningBalanceEquity = accounting.CodeOpeningBalanceEquity
	CodeSales                = accounting.CodeSales
	CodeSalesReturn          = accounting.CodeSalesReturn
	CodePurchase             = accounting.CodePurchase
	CodePurchaseReturn       = accounting.CodePurchaseReturn
	CodeStockAdjustment      = accounting.CodeStockAdjustment
)

// SeedChartOfAccountsTx delegates to accounting.SeedChartOfAccountsTx.
func SeedChartOfAccountsTx(ctx context.Context, tx *sql.Tx, companyID int64) error {
	return accounting.SeedChartOfAccountsTx(ctx, tx, companyID)
}

// UpdateCompanyInput defines editable business settings.
type UpdateCompanyInput struct {
	Name                     string `json:"name"`
	TradeName                string `json:"trade_name"`
	GSTIN                    string `json:"gstin"`
	StateCode                string `json:"state_code"`
	Address                  string `json:"address"`
	Phone                    string `json:"phone"`
	Email                    string `json:"email"`
	FYStartMonth             int    `json:"fy_start_month"`
	InvoicePrefix            string `json:"invoice_prefix"`
	DefaultInvoiceTerms      string `json:"default_invoice_terms"`
	BankAccountDetails       string `json:"bank_account_details"`
	UPIID                    string `json:"upi_id"`
	AllowNegativeStock       bool   `json:"allow_negative_stock"`
	PurchaseAccountingPolicy string `json:"purchase_accounting_policy"`
}

// Service manages company profile and chart of accounts seeding.
type Service struct {
	conn *sql.DB
}

// NewService creates a company Service.
func NewService(conn *sql.DB) *Service {
	return &Service{conn: conn}
}

// EnsureDefaultCompany creates company ID=1 if no company exists yet and seeds
// its default chart of accounts idempotently.
func (s *Service) EnsureDefaultCompany(ctx context.Context) (models.Company, error) {
	var count int
	if err := s.conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM companies`).Scan(&count); err != nil {
		return models.Company{}, fmt.Errorf("count companies: %w", err)
	}
	if count == 0 {
		if err := db.WithTx(ctx, s.conn, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `
				INSERT INTO companies (id, name, state_code, address, fy_start_month, invoice_prefix, purchase_accounting_policy)
				VALUES (1, 'My Electrical & Hardware Store', '27', '', 4, 'INV-', 'inventory')`)
			if err != nil {
				return fmt.Errorf("insert default company: %w", err)
			}
			return SeedChartOfAccountsTx(ctx, tx, 1)
		}); err != nil {
			return models.Company{}, err
		}
	} else {
		if err := db.WithTx(ctx, s.conn, func(tx *sql.Tx) error {
			return SeedChartOfAccountsTx(ctx, tx, 1)
		}); err != nil {
			return models.Company{}, err
		}
	}
	return s.Get(ctx, 1)
}

// Get retrieves a company by ID.
func (s *Service) Get(ctx context.Context, companyID int64) (models.Company, error) {
	var c models.Company
	var allowNeg int
	var createdStr, updatedStr string
	err := s.conn.QueryRowContext(ctx, `
		SELECT id, name, trade_name, gstin, state_code, address, phone, email,
		       fy_start_month, invoice_prefix, default_invoice_terms,
		       bank_account_details, upi_id, allow_negative_stock,
		       purchase_accounting_policy, created_at, updated_at
		FROM companies WHERE id = ?`, companyID,
	).Scan(
		&c.ID, &c.Name, &c.TradeName, &c.GSTIN, &c.StateCode, &c.Address,
		&c.Phone, &c.Email, &c.FYStartMonth, &c.InvoicePrefix,
		&c.DefaultInvoiceTerms, &c.BankAccountDetails, &c.UPIID,
		&allowNeg, &c.PurchaseAccountingPolicy, &createdStr, &updatedStr,
	)
	if err != nil {
		return models.Company{}, err
	}
	c.AllowNegativeStock = allowNeg == 1
	c.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdStr)
	c.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updatedStr)
	return c, nil
}

// Update validates and updates company settings, seeding accounts idempotently.
func (s *Service) Update(ctx context.Context, companyID int64, in UpdateCompanyInput) (models.Company, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return models.Company{}, errors.New("business name is required")
	}
	stateCode := strings.TrimSpace(in.StateCode)
	if err := billing.ValidateStateCode(stateCode); err != nil {
		return models.Company{}, err
	}
	gstin, err := billing.ValidateGSTIN(in.GSTIN, stateCode)
	if err != nil {
		return models.Company{}, err
	}
	fyStart := in.FYStartMonth
	if fyStart == 0 {
		fyStart = 4
	}
	if fyStart < 1 || fyStart > 12 {
		return models.Company{}, errors.New("fy_start_month must be between 1 and 12")
	}
	prefix := strings.TrimSpace(in.InvoicePrefix)
	if prefix == "" {
		prefix = "INV-"
	}
	policy := strings.TrimSpace(strings.ToLower(in.PurchaseAccountingPolicy))
	if policy == "" {
		policy = "inventory"
	}
	if policy != "inventory" && policy != "purchase" {
		return models.Company{}, errors.New("purchase_accounting_policy must be 'inventory' or 'purchase'")
	}

	allowNeg := 0
	if in.AllowNegativeStock {
		allowNeg = 1
	}

	if err := db.WithTx(ctx, s.conn, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
			UPDATE companies SET
				name = ?, trade_name = ?, gstin = ?, state_code = ?,
				address = ?, phone = ?, email = ?, fy_start_month = ?,
				invoice_prefix = ?, default_invoice_terms = ?,
				bank_account_details = ?, upi_id = ?,
				allow_negative_stock = ?, purchase_accounting_policy = ?,
				updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE id = ?`,
			name, strings.TrimSpace(in.TradeName), gstin, stateCode,
			strings.TrimSpace(in.Address), strings.TrimSpace(in.Phone), strings.TrimSpace(in.Email),
			fyStart, prefix, strings.TrimSpace(in.DefaultInvoiceTerms),
			strings.TrimSpace(in.BankAccountDetails), strings.TrimSpace(in.UPIID),
			allowNeg, policy, companyID,
		)
		if err != nil {
			return fmt.Errorf("update company: %w", err)
		}
		rows, _ := res.RowsAffected()
		if rows == 0 {
			return sql.ErrNoRows
		}
		return SeedChartOfAccountsTx(ctx, tx, companyID)
	}); err != nil {
		return models.Company{}, err
	}

	return s.Get(ctx, companyID)
}

// LookupAccountIDsTx delegates to accounting.LookupAccountIDsTx.
func LookupAccountIDsTx(ctx context.Context, tx *sql.Tx, companyID int64) (map[string]int64, error) {
	return accounting.LookupAccountIDsTx(ctx, tx, companyID)
}
