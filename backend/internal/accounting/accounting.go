package accounting

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"goledgerly/internal/models"
	"strings"
)

// JournalLineInput specifies a single debit or credit line before posting.
type JournalLineInput struct {
	AccountID   int64
	PartyID     *int64
	DebitPaise  models.Paise
	CreditPaise models.Paise
	Description string
}

// JournalEntryInput specifies a complete double-entry journal to be validated and posted.
type JournalEntryInput struct {
	CompanyID       int64
	EntryNumber     string
	EntryDate       string
	Narration       string
	ReferenceType   string
	ReferenceID     int64
	CreatedByUserID *int64
	Lines           []JournalLineInput
}

// ValidateJournalEntry enforces double-entry invariants:
// 1. At least 2 lines.
// 2. Every line has strictly one non-zero side (debit > 0 XOR credit > 0) and non-negative amounts.
// 3. Total Debits == Total Credits > 0.
func ValidateJournalEntry(in JournalEntryInput) error {
	if in.CompanyID <= 0 {
		return errors.New("company_id must be positive")
	}
	if strings.TrimSpace(in.EntryNumber) == "" {
		return errors.New("entry_number must not be empty")
	}
	if len(in.EntryDate) != 10 {
		return errors.New("entry_date must be YYYY-MM-DD")
	}
	if len(in.Lines) < 2 {
		return errors.New("journal entry must have at least 2 lines")
	}

	var totalDebit, totalCredit models.Paise
	for i, line := range in.Lines {
		if line.AccountID <= 0 {
			return fmt.Errorf("line %d: account_id must be positive", i+1)
		}
		if line.DebitPaise < 0 || line.CreditPaise < 0 {
			return fmt.Errorf("line %d: debit and credit must be non-negative", i+1)
		}
		if (line.DebitPaise == 0 && line.CreditPaise == 0) || (line.DebitPaise > 0 && line.CreditPaise > 0) {
			return fmt.Errorf("line %d: exactly one of debit_paise or credit_paise must be positive", i+1)
		}
		totalDebit += line.DebitPaise
		totalCredit += line.CreditPaise
	}

	if totalDebit == 0 || totalDebit != totalCredit {
		return fmt.Errorf("unbalanced journal entry: total_debit=%d total_credit=%d", totalDebit, totalCredit)
	}
	return nil
}

// Service provides transactional double-entry journal posting and reversal.
type Service struct {
	db *sql.DB
}

// NewService creates an accounting Service.
func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

// PostEntryTx validates and posts an immutable journal entry inside tx.
func (s *Service) PostEntryTx(ctx context.Context, tx *sql.Tx, in JournalEntryInput) (int64, error) {
	if err := ValidateJournalEntry(in); err != nil {
		return 0, err
	}

	// Verify all referenced accounts belong to the same company.
	for i, line := range in.Lines {
		var count int
		if err := tx.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM accounts WHERE id = ? AND company_id = ?`,
			line.AccountID, in.CompanyID,
		).Scan(&count); err != nil {
			return 0, fmt.Errorf("verify account %d: %w", line.AccountID, err)
		}
		if count == 0 {
			return 0, fmt.Errorf("line %d: account %d does not exist for company %d", i+1, line.AccountID, in.CompanyID)
		}
	}

	res, err := tx.ExecContext(ctx, `
		INSERT INTO journal_entries (
			company_id, entry_number, entry_date, narration,
			reference_type, reference_id, is_posted, created_by_user_id
		) VALUES (?, ?, ?, ?, ?, ?, 1, ?)`,
		in.CompanyID, in.EntryNumber, in.EntryDate, in.Narration,
		in.ReferenceType, in.ReferenceID, in.CreatedByUserID,
	)
	if err != nil {
		return 0, fmt.Errorf("insert journal_entry: %w", err)
	}
	entryID, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("journal_entry last insert id: %w", err)
	}

	for _, line := range in.Lines {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO journal_lines (
				journal_entry_id, account_id, party_id, debit_paise, credit_paise, description
			) VALUES (?, ?, ?, ?, ?, ?)`,
			entryID, line.AccountID, line.PartyID, line.DebitPaise, line.CreditPaise, line.Description,
		); err != nil {
			return 0, fmt.Errorf("insert journal_line: %w", err)
		}
	}

	return entryID, nil
}

// ReverseEntryTx creates a new posted journal entry that swaps all debits and
// credits of originalEntryID. Posted entries are never mutated or deleted.
func (s *Service) ReverseEntryTx(ctx context.Context, tx *sql.Tx, companyID, originalEntryID int64, reversalNumber, reversalDate, reason string, userID *int64) (int64, error) {
	if strings.TrimSpace(reversalNumber) == "" {
		return 0, errors.New("reversal entry number must not be empty")
	}
	if len(reversalDate) != 10 {
		return 0, errors.New("reversal date must be YYYY-MM-DD")
	}

	var isPosted int
	var origNumber string
	err := tx.QueryRowContext(ctx,
		`SELECT is_posted, entry_number FROM journal_entries WHERE id = ? AND company_id = ?`,
		originalEntryID, companyID,
	).Scan(&isPosted, &origNumber)
	if err != nil {
		return 0, fmt.Errorf("load original journal entry %d: %w", originalEntryID, err)
	}
	if isPosted != 1 {
		return 0, errors.New("only posted journal entries can be reversed")
	}

	var existingReversalCount int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM journal_entries WHERE reversed_entry_id = ? AND company_id = ?`,
		originalEntryID, companyID,
	).Scan(&existingReversalCount); err != nil {
		return 0, fmt.Errorf("check existing reversal: %w", err)
	}
	if existingReversalCount > 0 {
		return 0, fmt.Errorf("journal entry %d has already been reversed", originalEntryID)
	}

	rows, err := tx.QueryContext(ctx,
		`SELECT account_id, party_id, debit_paise, credit_paise, description FROM journal_lines WHERE journal_entry_id = ? ORDER BY id ASC`,
		originalEntryID,
	)
	if err != nil {
		return 0, fmt.Errorf("query original journal lines: %w", err)
	}
	defer rows.Close()

	var revLines []JournalLineInput
	for rows.Next() {
		var l JournalLineInput
		var origDesc string
		if err := rows.Scan(&l.AccountID, &l.PartyID, &l.CreditPaise, &l.DebitPaise, &origDesc); err != nil {
			return 0, fmt.Errorf("scan journal line: %w", err)
		}
		l.Description = "Reversal: " + origDesc
		revLines = append(revLines, l)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	narration := fmt.Sprintf("Reversal of %s", origNumber)
	if strings.TrimSpace(reason) != "" {
		narration += ": " + reason
	}

	res, err := tx.ExecContext(ctx, `
		INSERT INTO journal_entries (
			company_id, entry_number, entry_date, narration,
			reference_type, reference_id, is_posted, reversed_entry_id, created_by_user_id
		) VALUES (?, ?, ?, ?, 'journal_reversal', ?, 1, ?, ?)`,
		companyID, reversalNumber, reversalDate, narration,
		originalEntryID, originalEntryID, userID,
	)
	if err != nil {
		return 0, fmt.Errorf("insert reversal header: %w", err)
	}
	revID, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}

	for _, line := range revLines {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO journal_lines (
				journal_entry_id, account_id, party_id, debit_paise, credit_paise, description
			) VALUES (?, ?, ?, ?, ?, ?)`,
			revID, line.AccountID, line.PartyID, line.DebitPaise, line.CreditPaise, line.Description,
		); err != nil {
			return 0, fmt.Errorf("insert reversal line: %w", err)
		}
	}

	return revID, nil
}

// PostOpeningBalanceTx posts an opening balance for targetAccountID against
// openingEquityAccountID (typically "Opening Balance Equity") so the general
// ledger remains balanced from day one.
// positive isDebit=true posts a Debit to targetAccountID (normal for Assets/Receivables);
// isDebit=false posts a Credit to targetAccountID (normal for Liabilities/Payables/Capital).
func (s *Service) PostOpeningBalanceTx(ctx context.Context, tx *sql.Tx, companyID, targetAccountID, openingEquityAccountID int64, partyID *int64, amountPaise models.Paise, isDebit bool, entryNumber, entryDate string, userID *int64) (int64, error) {
	if amountPaise <= 0 {
		return 0, errors.New("opening balance amount must be positive")
	}
	if targetAccountID == openingEquityAccountID {
		return 0, errors.New("target account and opening equity account must be distinct")
	}

	var lines []JournalLineInput
	if isDebit {
		lines = []JournalLineInput{
			{AccountID: targetAccountID, PartyID: partyID, DebitPaise: amountPaise, Description: "Opening balance"},
			{AccountID: openingEquityAccountID, CreditPaise: amountPaise, Description: "Opening balance offset"},
		}
	} else {
		lines = []JournalLineInput{
			{AccountID: openingEquityAccountID, DebitPaise: amountPaise, Description: "Opening balance offset"},
			{AccountID: targetAccountID, PartyID: partyID, CreditPaise: amountPaise, Description: "Opening balance"},
		}
	}

	return s.PostEntryTx(ctx, tx, JournalEntryInput{
		CompanyID:       companyID,
		EntryNumber:     entryNumber,
		EntryDate:       entryDate,
		Narration:       "Opening Balance Entry",
		ReferenceType:   "opening_balance",
		ReferenceID:     targetAccountID,
		CreatedByUserID: userID,
		Lines:           lines,
	})
}

// GetAccountBalance computes net debit-minus-credit balance in paise for posted entries.
func (s *Service) GetAccountBalance(ctx context.Context, companyID, accountID int64) (models.Paise, error) {
	var net models.Paise
	err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(jl.debit_paise - jl.credit_paise), 0)
		FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.journal_entry_id
		WHERE je.company_id = ? AND je.is_posted = 1 AND jl.account_id = ?`,
		companyID, accountID,
	).Scan(&net)
	if err != nil {
		return 0, fmt.Errorf("query account balance: %w", err)
	}
	return net, nil
}
