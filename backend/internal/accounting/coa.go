package accounting

import (
	"context"
	"database/sql"
	"fmt"
	"goledgerly/internal/models"
)

// Standard system account codes seeded idempotently per company.
const (
	CodeCashInHand           = "1010"
	CodeBankAccount          = "1020"
	CodeAccountsReceivable   = "1100"
	CodeInventory            = "1200"
	CodeInputCGST            = "1310"
	CodeInputSGST            = "1320"
	CodeInputIGST            = "1330"
	CodeAccountsPayable      = "2100"
	CodeOutputCGST           = "2210"
	CodeOutputSGST           = "2220"
	CodeOutputIGST           = "2230"
	CodeOpeningBalanceEquity = "3900"
	CodeSales                = "4000"
	CodeSalesReturn          = "4100"
	CodePurchase             = "5000"
	CodePurchaseReturn       = "5100"
	CodeStockAdjustment      = "5200"
)

type defaultAccount struct {
	Code        string
	Name        string
	AccountType models.AccountType
}

var defaultChartOfAccounts = []defaultAccount{
	{CodeCashInHand, "Cash-in-Hand", models.AccountAsset},
	{CodeBankAccount, "Bank Account", models.AccountAsset},
	{CodeAccountsReceivable, "Accounts Receivable", models.AccountAsset},
	{CodeInventory, "Inventory Account", models.AccountAsset},
	{CodeInputCGST, "Input CGST", models.AccountAsset},
	{CodeInputSGST, "Input SGST", models.AccountAsset},
	{CodeInputIGST, "Input IGST", models.AccountAsset},
	{CodeAccountsPayable, "Accounts Payable", models.AccountLiability},
	{CodeOutputCGST, "Output CGST", models.AccountLiability},
	{CodeOutputSGST, "Output SGST", models.AccountLiability},
	{CodeOutputIGST, "Output IGST", models.AccountLiability},
	{CodeOpeningBalanceEquity, "Opening Balance Equity", models.AccountEquity},
	{CodeSales, "Sales Account", models.AccountIncome},
	{CodeSalesReturn, "Sales Return Account", models.AccountIncome},
	{CodePurchase, "Purchase Account", models.AccountExpense},
	{CodePurchaseReturn, "Purchase Return Account", models.AccountExpense},
	{CodeStockAdjustment, "Stock Adjustment Account", models.AccountExpense},
}

// SeedChartOfAccountsTx idempotently inserts all required default accounts for
// companyID without duplicating or overwriting existing customized accounts.
func SeedChartOfAccountsTx(ctx context.Context, tx *sql.Tx, companyID int64) error {
	for _, acc := range defaultChartOfAccounts {
		if _, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO accounts (company_id, code, name, account_type, is_system)
			VALUES (?, ?, ?, ?, 1)`,
			companyID, acc.Code, acc.Name, string(acc.AccountType),
		); err != nil {
			return fmt.Errorf("seed account %s: %w", acc.Code, err)
		}
	}
	return nil
}

// LookupAccountIDsTx resolves system account codes to IDs inside tx.
func LookupAccountIDsTx(ctx context.Context, tx *sql.Tx, companyID int64) (map[string]int64, error) {
	rows, err := tx.QueryContext(ctx, `SELECT code, id FROM accounts WHERE company_id = ?`, companyID)
	if err != nil {
		return nil, fmt.Errorf("query accounts: %w", err)
	}
	defer rows.Close()

	m := make(map[string]int64)
	for rows.Next() {
		var code string
		var id int64
		if err := rows.Scan(&code, &id); err != nil {
			return nil, err
		}
		m[code] = id
	}
	return m, rows.Err()
}
