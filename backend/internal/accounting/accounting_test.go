package accounting

import (
	"context"
	"database/sql"
	"goledgerly/internal/db"
	"path/filepath"
	"testing"
)

func TestValidateJournalEntry(t *testing.T) {
	valid := JournalEntryInput{
		CompanyID:   1,
		EntryNumber: "JV-001",
		EntryDate:   "2026-04-01",
		Lines: []JournalLineInput{
			{AccountID: 1, DebitPaise: 11800},
			{AccountID: 2, CreditPaise: 10000},
			{AccountID: 3, CreditPaise: 1800},
		},
	}
	if err := ValidateJournalEntry(valid); err != nil {
		t.Fatalf("expected valid journal entry, got: %v", err)
	}

	unbalanced := valid
	unbalanced.Lines = []JournalLineInput{
		{AccountID: 1, DebitPaise: 11800},
		{AccountID: 2, CreditPaise: 10000},
	}
	if err := ValidateJournalEntry(unbalanced); err == nil {
		t.Fatal("expected unbalanced journal entry to fail validation")
	}

	bothSides := valid
	bothSides.Lines = []JournalLineInput{
		{AccountID: 1, DebitPaise: 100, CreditPaise: 100},
		{AccountID: 2, CreditPaise: 100},
	}
	if err := ValidateJournalEntry(bothSides); err == nil {
		t.Fatal("expected line with both debit and credit to fail validation")
	}
}

func TestPostReverseAndOpeningBalance(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Open(ctx, db.Options{Path: filepath.Join(t.TempDir(), "acct.db")})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	_, err = conn.ExecContext(ctx, `
		INSERT INTO companies (id, name, state_code) VALUES (1, 'Bharat Hardware', '27');
		INSERT INTO accounts (id, company_id, code, name, account_type, is_system) VALUES
			(1, 1, '1000', 'Cash in Hand', 'asset', 1),
			(2, 1, '3900', 'Opening Balance Equity', 'equity', 1),
			(3, 1, '4000', 'Sales Account', 'income', 1);
	`)
	if err != nil {
		t.Fatalf("seed accounts: %v", err)
	}

	svc := NewService(conn)

	// 1. Opening balance of 50,000 paise (500 INR) in Cash.
	var obID int64
	if err := db.WithTx(ctx, conn, func(tx *sql.Tx) error {
		id, err := svc.PostOpeningBalanceTx(ctx, tx, 1, 1, 2, nil, 50000, true, "OB-001", "2026-04-01", nil)
		obID = id
		return err
	}); err != nil {
		t.Fatalf("post opening balance: %v", err)
	}
	if obID <= 0 {
		t.Fatal("expected positive opening balance entry ID")
	}

	// 2. Post a Cash Sale of 10,000 paise.
	var saleEntryID int64
	if err := db.WithTx(ctx, conn, func(tx *sql.Tx) error {
		id, err := svc.PostEntryTx(ctx, tx, JournalEntryInput{
			CompanyID:   1,
			EntryNumber: "JV-002",
			EntryDate:   "2026-04-02",
			Narration:   "Cash Sale",
			Lines: []JournalLineInput{
				{AccountID: 1, DebitPaise: 10000, Description: "Cash received"},
				{AccountID: 3, CreditPaise: 10000, Description: "Sales revenue"},
			},
		})
		saleEntryID = id
		return err
	}); err != nil {
		t.Fatalf("post sale entry: %v", err)
	}

	cashBal, err := svc.GetAccountBalance(ctx, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if cashBal != 60000 {
		t.Fatalf("expected Cash balance 60000 paise, got %d", cashBal)
	}

	// 3. Reverse the Cash Sale.
	if err := db.WithTx(ctx, conn, func(tx *sql.Tx) error {
		_, err := svc.ReverseEntryTx(ctx, tx, 1, saleEntryID, "JV-002-REV", "2026-04-02", "Customer cancelled", nil)
		return err
	}); err != nil {
		t.Fatalf("reverse entry: %v", err)
	}

	cashBalAfter, err := svc.GetAccountBalance(ctx, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if cashBalAfter != 50000 {
		t.Fatalf("expected Cash balance 50000 paise after reversal, got %d", cashBalAfter)
	}

	// 4. Reversing the same entry twice must fail.
	err = db.WithTx(ctx, conn, func(tx *sql.Tx) error {
		_, err := svc.ReverseEntryTx(ctx, tx, 1, saleEntryID, "JV-002-REV2", "2026-04-02", "Duplicate", nil)
		return err
	})
	if err == nil {
		t.Fatal("expected duplicate reversal to be rejected")
	}
}
