package billing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"goledgerly/internal/accounting"
	"goledgerly/internal/db"
	"goledgerly/internal/models"
	"strings"
	"time"
)

// PaymentAllocationInput links part or all of a payment to a finalized invoice.
type PaymentAllocationInput struct {
	InvoiceID      int64        `json:"invoice_id"`
	AllocatedPaise models.Paise `json:"allocated_paise"`
}

// CreatePaymentRequest defines the payload for POST /api/v1/payments.
type CreatePaymentRequest struct {
	CompanyID       int64                    `json:"-"`
	PartyID         int64                    `json:"party_id"`
	Direction       string                   `json:"direction"` // RECEIPT or PAYOUT
	PaymentDate     string                   `json:"payment_date"`
	Mode            string                   `json:"mode"` // CASH, UPI, BANK_TRANSFER, CHEQUE
	AmountPaise     models.Paise             `json:"amount_paise"`
	ReferenceNo     string                   `json:"reference_no"`
	Notes           string                   `json:"notes"`
	Allocations     []PaymentAllocationInput `json:"allocations"`
	CreatedByUserID *int64                   `json:"-"`
}

// PaymentListFilter filters and paginates payment listings.
type PaymentListFilter struct {
	CompanyID int64
	PartyID   int64
	Direction string
	Page      int
	PageSize  int
}

// PaymentDetail includes the payment header and its invoice allocations.
type PaymentDetail struct {
	models.Payment
	PartyName        string                     `json:"party_name,omitempty"`
	AllocatedPaise   models.Paise               `json:"allocated_paise"`
	UnallocatedPaise models.Paise               `json:"unallocated_paise"`
	Allocations      []models.PaymentAllocation `json:"allocations"`
}

// PaymentService manages customer receipts, supplier payouts, and invoice allocations.
type PaymentService struct {
	conn *sql.DB
	acct *accounting.Service
}

// NewPaymentService constructs a PaymentService.
func NewPaymentService(conn *sql.DB, acct *accounting.Service) *PaymentService {
	return &PaymentService{conn: conn, acct: acct}
}

func normalizePaymentDirection(raw string) (models.PaymentDirection, error) {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "RECEIPT":
		return models.PaymentReceipt, nil
	case "PAYOUT", "PAYMENT":
		return models.PaymentPayout, nil
	default:
		return "", fmt.Errorf("invalid direction %q: must be RECEIPT or PAYOUT", raw)
	}
}

func normalizePaymentMode(raw string) (string, error) {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "CASH":
		return "cash", nil
	case "UPI":
		return "upi", nil
	case "BANK_TRANSFER":
		return "bank_transfer", nil
	case "CHEQUE":
		return "cheque", nil
	default:
		return "", fmt.Errorf("invalid payment mode %q: must be CASH, UPI, BANK_TRANSFER, or CHEQUE", raw)
	}
}

// Create records a payment, posts its double-entry journal, and applies any
// invoice allocations atomically.
func (s *PaymentService) Create(ctx context.Context, req CreatePaymentRequest) (PaymentDetail, error) {
	if req.PartyID <= 0 {
		return PaymentDetail{}, errors.New("party_id is required")
	}
	dir, err := normalizePaymentDirection(req.Direction)
	if err != nil {
		return PaymentDetail{}, err
	}
	mode, err := normalizePaymentMode(req.Mode)
	if err != nil {
		return PaymentDetail{}, err
	}
	if req.AmountPaise <= 0 {
		return PaymentDetail{}, errors.New("amount_paise must be positive")
	}
	payDate := strings.TrimSpace(req.PaymentDate)
	if payDate == "" {
		payDate = time.Now().Format("2006-01-02")
	}
	if _, err := time.Parse("2006-01-02", payDate); err != nil {
		return PaymentDetail{}, errors.New("payment_date must be YYYY-MM-DD")
	}

	var totalAlloc models.Paise
	seenInv := make(map[int64]bool)
	for i, a := range req.Allocations {
		if a.InvoiceID <= 0 || a.AllocatedPaise <= 0 {
			return PaymentDetail{}, fmt.Errorf("allocation %d: invoice_id and positive allocated_paise are required", i+1)
		}
		if seenInv[a.InvoiceID] {
			return PaymentDetail{}, fmt.Errorf("duplicate allocation for invoice %d", a.InvoiceID)
		}
		seenInv[a.InvoiceID] = true
		totalAlloc += a.AllocatedPaise
	}
	if totalAlloc > req.AmountPaise {
		return PaymentDetail{}, fmt.Errorf("total allocated (%d) exceeds payment amount (%d)", totalAlloc, req.AmountPaise)
	}

	var paymentID int64
	err = db.WithTx(ctx, s.conn, func(tx *sql.Tx) error {
		if err := accounting.SeedChartOfAccountsTx(ctx, tx, req.CompanyID); err != nil {
			return err
		}

		var fyStart int
		if err := tx.QueryRowContext(ctx, `SELECT fy_start_month FROM companies WHERE id = ?`, req.CompanyID).Scan(&fyStart); err != nil {
			return err
		}

		var partyCount int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM parties WHERE id = ? AND company_id = ?`, req.PartyID, req.CompanyID).Scan(&partyCount); err != nil {
			return err
		}
		if partyCount == 0 {
			return fmt.Errorf("party %d not found", req.PartyID)
		}

		fy, err := db.FinancialYearForDate(payDate, fyStart)
		if err != nil {
			return err
		}
		prefix := "RCP-"
		if dir == models.PaymentPayout {
			prefix = "PAY-"
		}
		payNum, err := db.NextDocumentNumberTx(ctx, tx, req.CompanyID, string(dir), fy, prefix)
		if err != nil {
			return err
		}

		// Post double-entry journal.
		acctIDs, err := accounting.LookupAccountIDsTx(ctx, tx, req.CompanyID)
		if err != nil {
			return err
		}
		cashOrBankAcctID := acctIDs[accounting.CodeBankAccount]
		if mode == "cash" {
			cashOrBankAcctID = acctIDs[accounting.CodeCashInHand]
		}

		jvNum, err := db.NextDocumentNumberTx(ctx, tx, req.CompanyID, "journal", fy, "JV-")
		if err != nil {
			return err
		}

		pID := req.PartyID
		var lines []accounting.JournalLineInput
		if dir == models.PaymentReceipt {
			lines = []accounting.JournalLineInput{
				{AccountID: cashOrBankAcctID, DebitPaise: req.AmountPaise, Description: "Receipt " + payNum},
				{AccountID: acctIDs[accounting.CodeAccountsReceivable], PartyID: &pID, CreditPaise: req.AmountPaise, Description: "Receipt from customer " + payNum},
			}
		} else {
			lines = []accounting.JournalLineInput{
				{AccountID: acctIDs[accounting.CodeAccountsPayable], PartyID: &pID, DebitPaise: req.AmountPaise, Description: "Payment to supplier " + payNum},
				{AccountID: cashOrBankAcctID, CreditPaise: req.AmountPaise, Description: "Payout " + payNum},
			}
		}

		jeID, err := s.acct.PostEntryTx(ctx, tx, accounting.JournalEntryInput{
			CompanyID:       req.CompanyID,
			EntryNumber:     jvNum,
			EntryDate:       payDate,
			Narration:       fmt.Sprintf("%s %s (%s)", strings.ToUpper(string(dir)), payNum, mode),
			ReferenceType:   "payment",
			ReferenceID:     0,
			CreatedByUserID: req.CreatedByUserID,
			Lines:           lines,
		})
		if err != nil {
			return err
		}

		res, err := tx.ExecContext(ctx, `
			INSERT INTO payments (
				company_id, party_id, direction, payment_number, payment_date,
				mode, amount_paise, reference_no, notes, journal_entry_id, created_by_user_id
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			req.CompanyID, req.PartyID, string(dir), payNum, payDate,
			mode, req.AmountPaise, strings.TrimSpace(req.ReferenceNo),
			strings.TrimSpace(req.Notes), jeID, req.CreatedByUserID,
		)
		if err != nil {
			return fmt.Errorf("insert payment: %w", err)
		}
		paymentID, err = res.LastInsertId()
		if err != nil {
			return err
		}

		expectedInvType := models.InvoiceSale
		if dir == models.PaymentPayout {
			expectedInvType = models.InvoicePurchase
		}

		for _, alloc := range req.Allocations {
			var invPartyID int64
			var invType, invStatus string
			var totalPaise, paidPaise models.Paise
			err := tx.QueryRowContext(ctx, `
				SELECT party_id, invoice_type, status, total_paise, paid_paise
				FROM invoices WHERE id = ? AND company_id = ?`,
				alloc.InvoiceID, req.CompanyID,
			).Scan(&invPartyID, &invType, &invStatus, &totalPaise, &paidPaise)
			if err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return fmt.Errorf("invoice %d not found", alloc.InvoiceID)
				}
				return err
			}
			if invPartyID != req.PartyID {
				return fmt.Errorf("invoice %d belongs to a different party", alloc.InvoiceID)
			}
			if models.InvoiceType(invType) != expectedInvType {
				return fmt.Errorf("invoice %d type %s cannot be allocated to %s", alloc.InvoiceID, invType, dir)
			}
			if models.InvoiceStatus(invStatus) != models.StatusFinalized {
				return fmt.Errorf("invoice %d is not finalized (status: %s)", alloc.InvoiceID, invStatus)
			}
			outstanding := totalPaise - paidPaise
			if alloc.AllocatedPaise > outstanding {
				return fmt.Errorf("allocation %d exceeds invoice %d outstanding balance (%d)", alloc.AllocatedPaise, alloc.InvoiceID, outstanding)
			}

			if _, err := tx.ExecContext(ctx, `
				INSERT INTO payment_allocations (payment_id, invoice_id, allocated_paise)
				VALUES (?, ?, ?)`,
				paymentID, alloc.InvoiceID, alloc.AllocatedPaise,
			); err != nil {
				return fmt.Errorf("insert payment_allocation: %w", err)
			}

			newPaid := paidPaise + alloc.AllocatedPaise
			newStatus := "partially_paid"
			if newPaid >= totalPaise {
				newStatus = "paid"
			}
			if _, err := tx.ExecContext(ctx, `
				UPDATE invoices SET
					paid_paise = ?,
					payment_status = ?,
					updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
				WHERE id = ?`,
				newPaid, newStatus, alloc.InvoiceID,
			); err != nil {
				return fmt.Errorf("update invoice payment status: %w", err)
			}
		}

		_, err = tx.ExecContext(ctx, `
			INSERT INTO audit_logs (company_id, user_id, action, entity_type, entity_id, details)
			VALUES (?, ?, 'payment_created', 'payment', ?, ?)`,
			req.CompanyID, req.CreatedByUserID, paymentID, fmt.Sprintf("number=%s amount=%d allocated=%d", payNum, req.AmountPaise, totalAlloc),
		)
		return err
	})
	if err != nil {
		return PaymentDetail{}, err
	}

	return s.GetDetail(ctx, req.CompanyID, paymentID)
}

// GetDetail retrieves a payment and its invoice allocations.
func (s *PaymentService) GetDetail(ctx context.Context, companyID, paymentID int64) (PaymentDetail, error) {
	var p models.Payment
	var dirStr, createdStr, partyName string
	err := s.conn.QueryRowContext(ctx, `
		SELECT pay.id, pay.company_id, pay.party_id, pt.name, pay.direction, pay.payment_number,
		       pay.payment_date, pay.mode, pay.amount_paise, pay.reference_no, pay.notes,
		       pay.journal_entry_id, pay.created_by_user_id, pay.created_at
		FROM payments pay
		JOIN parties pt ON pt.id = pay.party_id
		WHERE pay.id = ? AND pay.company_id = ?`,
		paymentID, companyID,
	).Scan(
		&p.ID, &p.CompanyID, &p.PartyID, &partyName, &dirStr, &p.PaymentNumber,
		&p.PaymentDate, &p.Mode, &p.AmountPaise, &p.ReferenceNo, &p.Notes,
		&p.JournalEntryID, &p.CreatedByUserID, &createdStr,
	)
	if err != nil {
		return PaymentDetail{}, err
	}
	p.Direction = models.PaymentDirection(dirStr)
	p.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdStr)

	rows, err := s.conn.QueryContext(ctx, `
		SELECT id, payment_id, invoice_id, allocated_paise
		FROM payment_allocations WHERE payment_id = ? ORDER BY id ASC`, paymentID)
	if err != nil {
		return PaymentDetail{}, err
	}
	defer rows.Close()

	allocs := make([]models.PaymentAllocation, 0)
	var allocSum models.Paise
	for rows.Next() {
		var a models.PaymentAllocation
		if err := rows.Scan(&a.ID, &a.PaymentID, &a.InvoiceID, &a.AllocatedPaise); err != nil {
			return PaymentDetail{}, err
		}
		allocSum += a.AllocatedPaise
		allocs = append(allocs, a)
	}
	if err := rows.Err(); err != nil {
		return PaymentDetail{}, err
	}

	return PaymentDetail{
		Payment:          p,
		PartyName:        partyName,
		AllocatedPaise:   allocSum,
		UnallocatedPaise: p.AmountPaise - allocSum,
		Allocations:      allocs,
	}, nil
}

// List returns paginated payments.
func (s *PaymentService) List(ctx context.Context, f PaymentListFilter) ([]PaymentDetail, int, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 || f.PageSize > 100 {
		f.PageSize = 20
	}

	where := []string{"pay.company_id = ?"}
	args := []any{f.CompanyID}
	if f.PartyID > 0 {
		where = append(where, "pay.party_id = ?")
		args = append(args, f.PartyID)
	}
	if f.Direction != "" {
		dir, err := normalizePaymentDirection(f.Direction)
		if err != nil {
			return nil, 0, err
		}
		where = append(where, "pay.direction = ?")
		args = append(args, string(dir))
	}

	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM payments pay WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (f.Page - 1) * f.PageSize
	queryArgs := append(append([]any{}, args...), f.PageSize, offset)

	rows, err := s.conn.QueryContext(ctx, `
		SELECT pay.id, pay.company_id, pay.party_id, pt.name, pay.direction, pay.payment_number,
		       pay.payment_date, pay.mode, pay.amount_paise, pay.reference_no, pay.notes,
		       pay.journal_entry_id, pay.created_by_user_id, pay.created_at,
		       COALESCE((SELECT SUM(pa.allocated_paise) FROM payment_allocations pa WHERE pa.payment_id = pay.id), 0) AS alloc_sum
		FROM payments pay
		JOIN parties pt ON pt.id = pay.party_id
		WHERE `+whereSQL+`
		ORDER BY pay.payment_date DESC, pay.id DESC
		LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]PaymentDetail, 0)
	for rows.Next() {
		var d PaymentDetail
		var dirStr, createdStr string
		if err := rows.Scan(
			&d.ID, &d.CompanyID, &d.PartyID, &d.PartyName, &dirStr, &d.PaymentNumber,
			&d.PaymentDate, &d.Mode, &d.AmountPaise, &d.ReferenceNo, &d.Notes,
			&d.JournalEntryID, &d.CreatedByUserID, &createdStr, &d.AllocatedPaise,
		); err != nil {
			return nil, 0, err
		}
		d.Direction = models.PaymentDirection(dirStr)
		d.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdStr)
		d.UnallocatedPaise = d.AmountPaise - d.AllocatedPaise
		out = append(out, d)
	}
	return out, total, rows.Err()
}
