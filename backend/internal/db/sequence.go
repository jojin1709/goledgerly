package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// FinancialYearForDate returns the Indian financial year label (e.g., "2026-27")
// for a YYYY-MM-DD date string given fyStartMonth (default 4 = April).
func FinancialYearForDate(dateStr string, fyStartMonth int) (string, error) {
	if fyStartMonth < 1 || fyStartMonth > 12 {
		fyStartMonth = 4
	}
	t, err := time.Parse("2006-01-02", dateStr)
	if err != nil {
		return "", fmt.Errorf("invalid date %q: expected YYYY-MM-DD", dateStr)
	}
	startYear := t.Year()
	if int(t.Month()) < fyStartMonth {
		startYear--
	}
	return fmt.Sprintf("%04d-%02d", startYear, (startYear+1)%100), nil
}

// NextDocumentNumberTx atomically allocates the next sequential document number
// for (companyID, docType, financialYear) inside an active transaction using
// SQLite UPSERT + RETURNING so concurrent requests never collide.
func NextDocumentNumberTx(ctx context.Context, tx *sql.Tx, companyID int64, docType, financialYear, defaultPrefix string) (string, error) {
	if strings.TrimSpace(defaultPrefix) == "" {
		defaultPrefix = strings.ToUpper(docType) + "-"
	}

	var prefix string
	var allocated int64
	err := tx.QueryRowContext(ctx, `
		INSERT INTO document_sequences (company_id, doc_type, financial_year, prefix, next_number)
		VALUES (?, ?, ?, ?, 2)
		ON CONFLICT (company_id, doc_type, financial_year)
		DO UPDATE SET next_number = document_sequences.next_number + 1
		RETURNING prefix, next_number - 1`,
		companyID, docType, financialYear, defaultPrefix,
	).Scan(&prefix, &allocated)
	if err != nil {
		return "", fmt.Errorf("allocate sequence %s/%s: %w", docType, financialYear, err)
	}

	return fmt.Sprintf("%s%s/%05d", prefix, financialYear, allocated), nil
}
