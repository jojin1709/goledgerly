package party

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"goledgerly/internal/accounting"
	"goledgerly/internal/billing"
	"goledgerly/internal/company"
	"goledgerly/internal/db"
	"goledgerly/internal/models"
	"strings"
	"time"
	"unicode"
)

// ErrDuplicateParty indicates a conflicting GSTIN or phone/name already exists.
var ErrDuplicateParty = errors.New("duplicate party")

// CreatePartyInput defines fields to create a customer or supplier.
type CreatePartyInput struct {
	CompanyID           int64        `json:"-"`
	PartyType           string       `json:"party_type"`
	Name                string       `json:"name"`
	GSTIN               string       `json:"gstin"`
	StateCode           string       `json:"state_code"`
	Phone               string       `json:"phone"`
	Email               string       `json:"email"`
	Address             string       `json:"billing_address"`
	CreditLimitPaise    models.Paise `json:"credit_limit_paise"`
	OpeningBalancePaise models.Paise `json:"opening_balance_paise"`
	OpeningBalanceType  string       `json:"opening_balance_type"`
	OpeningDate         string       `json:"opening_date"`
	CreatedByUserID     *int64       `json:"-"`
}

// UpdatePartyInput defines mutable profile fields (opening balances cannot be edited).
type UpdatePartyInput struct {
	PartyType        string       `json:"party_type"`
	Name             string       `json:"name"`
	GSTIN            string       `json:"gstin"`
	StateCode        string       `json:"state_code"`
	Phone            string       `json:"phone"`
	Email            string       `json:"email"`
	Address          string       `json:"billing_address"`
	CreditLimitPaise models.Paise `json:"credit_limit_paise"`
	IsActive         *bool        `json:"is_active"`
}

// ListFilter filters and paginates party listings.
type ListFilter struct {
	CompanyID int64
	Query     string
	PartyType string
	Page      int
	PageSize  int
}

// LedgerSummary summarizes posted debit/credit totals for a party.
type LedgerSummary struct {
	TotalDebitPaise  models.Paise `json:"total_debit_paise"`
	TotalCreditPaise models.Paise `json:"total_credit_paise"`
	NetBalancePaise  models.Paise `json:"net_balance_paise"` // >0 DR (receivable), <0 CR (payable)
	BalanceType      string       `json:"balance_type"`      // "DR", "CR", or "NIL"
}

// PartyWithBalance is returned in list and detail endpoints.
type PartyWithBalance struct {
	models.Party
	OutstandingPaise models.Paise `json:"outstanding_paise"`
	BalanceType      string       `json:"balance_type"`
}

// PartyDetail includes ledger summary and recent invoices.
type PartyDetail struct {
	PartyWithBalance
	LedgerSummary  LedgerSummary    `json:"ledger_summary"`
	RecentInvoices []models.Invoice `json:"recent_invoices"`
}

// Service manages parties and their ledger-derived balances.
type Service struct {
	conn *sql.DB
	acct *accounting.Service
}

// NewService constructs a party Service.
func NewService(conn *sql.DB, acct *accounting.Service) *Service {
	return &Service{conn: conn, acct: acct}
}

// NormalizePhone strips formatting characters and normalizes Indian +91 prefixes.
func NormalizePhone(phone string) string {
	var b strings.Builder
	for _, r := range phone {
		if unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	digits := b.String()
	if len(digits) == 12 && strings.HasPrefix(digits, "91") {
		digits = digits[2:]
	} else if len(digits) == 11 && strings.HasPrefix(digits, "0") {
		digits = digits[1:]
	}
	return digits
}

func normalizePartyType(pt string) (models.PartyType, error) {
	switch strings.ToLower(strings.TrimSpace(pt)) {
	case "customer":
		return models.PartyCustomer, nil
	case "supplier":
		return models.PartySupplier, nil
	case "both":
		return models.PartyBoth, nil
	default:
		return "", fmt.Errorf("invalid party_type %q: must be CUSTOMER, SUPPLIER, or BOTH", pt)
	}
}

// Create creates a party and atomically posts any opening balance to the ledger.
func (s *Service) Create(ctx context.Context, in CreatePartyInput) (PartyDetail, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return PartyDetail{}, errors.New("party name is required")
	}
	pType, err := normalizePartyType(in.PartyType)
	if err != nil {
		return PartyDetail{}, err
	}
	stateCode := strings.TrimSpace(in.StateCode)
	if err := billing.ValidateStateCode(stateCode); err != nil {
		return PartyDetail{}, err
	}
	gstin, err := billing.ValidateGSTIN(in.GSTIN, stateCode)
	if err != nil {
		return PartyDetail{}, err
	}
	if in.CreditLimitPaise < 0 {
		return PartyDetail{}, errors.New("credit_limit_paise cannot be negative")
	}
	if in.OpeningBalancePaise < 0 {
		return PartyDetail{}, errors.New("opening_balance_paise cannot be negative")
	}

	obType := strings.ToLower(strings.TrimSpace(in.OpeningBalanceType))
	if in.OpeningBalancePaise > 0 {
		if obType == "" {
			switch pType {
			case models.PartyCustomer:
				obType = "dr"
			case models.PartySupplier:
				obType = "cr"
			default:
				return PartyDetail{}, errors.New("opening_balance_type (DR or CR) is required when opening_balance_paise > 0 for BOTH party")
			}
		}
		if obType != "dr" && obType != "cr" {
			return PartyDetail{}, errors.New("opening_balance_type must be DR or CR")
		}
	} else {
		obType = ""
	}

	phone := NormalizePhone(in.Phone)
	obDate := strings.TrimSpace(in.OpeningDate)
	if obDate == "" {
		obDate = time.Now().Format("2006-01-02")
	}

	var partyID int64
	err = db.WithTx(ctx, s.conn, func(tx *sql.Tx) error {
		if err := company.SeedChartOfAccountsTx(ctx, tx, in.CompanyID); err != nil {
			return err
		}

		// Prevent duplicate GSTIN or duplicate (name + phone) within the company.
		if gstin != "" {
			var dup int
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM parties WHERE company_id = ? AND gstin = ?`, in.CompanyID, gstin).Scan(&dup); err != nil {
				return err
			}
			if dup > 0 {
				return fmt.Errorf("%w: GSTIN %s already exists", ErrDuplicateParty, gstin)
			}
		}
		if phone != "" {
			var dup int
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM parties WHERE company_id = ? AND lower(name) = lower(?) AND phone = ?`, in.CompanyID, name, phone).Scan(&dup); err != nil {
				return err
			}
			if dup > 0 {
				return fmt.Errorf("%w: party %q with phone %s already exists", ErrDuplicateParty, name, phone)
			}
		}

		res, err := tx.ExecContext(ctx, `
			INSERT INTO parties (
				company_id, party_type, name, gstin, state_code, address,
				phone, email, credit_limit_paise, opening_balance_paise, opening_balance_type
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			in.CompanyID, string(pType), name, gstin, stateCode, strings.TrimSpace(in.Address),
			phone, strings.TrimSpace(in.Email), in.CreditLimitPaise, in.OpeningBalancePaise, obType,
		)
		if err != nil {
			return fmt.Errorf("insert party: %w", err)
		}
		partyID, err = res.LastInsertId()
		if err != nil {
			return err
		}

		if in.OpeningBalancePaise > 0 {
			acctIDs, err := company.LookupAccountIDsTx(ctx, tx, in.CompanyID)
			if err != nil {
				return err
			}
			targetAcctCode := company.CodeAccountsReceivable
			if pType == models.PartySupplier || (pType == models.PartyBoth && obType == "cr") {
				targetAcctCode = company.CodeAccountsPayable
			}
			targetAcctID, ok := acctIDs[targetAcctCode]
			if !ok {
				return fmt.Errorf("missing system account %s", targetAcctCode)
			}
			equityAcctID, ok := acctIDs[company.CodeOpeningBalanceEquity]
			if !ok {
				return fmt.Errorf("missing system account %s", company.CodeOpeningBalanceEquity)
			}

			fy, err := db.FinancialYearForDate(obDate, 4)
			if err != nil {
				return err
			}
			entryNum, err := db.NextDocumentNumberTx(ctx, tx, in.CompanyID, "journal", fy, "OB-")
			if err != nil {
				return err
			}

			isDebit := obType == "dr"
			if _, err := s.acct.PostOpeningBalanceTx(
				ctx, tx, in.CompanyID, targetAcctID, equityAcctID,
				&partyID, in.OpeningBalancePaise, isDebit, entryNum, obDate, in.CreatedByUserID,
			); err != nil {
				return fmt.Errorf("post party opening balance: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return PartyDetail{}, err
	}

	return s.GetDetail(ctx, in.CompanyID, partyID)
}

// Update modifies mutable party fields; opening balances remain immutable.
func (s *Service) Update(ctx context.Context, companyID, partyID int64, in UpdatePartyInput) (PartyDetail, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return PartyDetail{}, errors.New("party name is required")
	}
	pType, err := normalizePartyType(in.PartyType)
	if err != nil {
		return PartyDetail{}, err
	}
	stateCode := strings.TrimSpace(in.StateCode)
	if err := billing.ValidateStateCode(stateCode); err != nil {
		return PartyDetail{}, err
	}
	gstin, err := billing.ValidateGSTIN(in.GSTIN, stateCode)
	if err != nil {
		return PartyDetail{}, err
	}
	if in.CreditLimitPaise < 0 {
		return PartyDetail{}, errors.New("credit_limit_paise cannot be negative")
	}
	phone := NormalizePhone(in.Phone)

	err = db.WithTx(ctx, s.conn, func(tx *sql.Tx) error {
		if gstin != "" {
			var dup int
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM parties WHERE company_id = ? AND gstin = ? AND id <> ?`, companyID, gstin, partyID).Scan(&dup); err != nil {
				return err
			}
			if dup > 0 {
				return fmt.Errorf("%w: GSTIN %s already exists", ErrDuplicateParty, gstin)
			}
		}

		isActive := 1
		if in.IsActive != nil && !*in.IsActive {
			isActive = 0
		}

		res, err := tx.ExecContext(ctx, `
			UPDATE parties SET
				party_type = ?, name = ?, gstin = ?, state_code = ?,
				address = ?, phone = ?, email = ?, credit_limit_paise = ?,
				is_active = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE id = ? AND company_id = ?`,
			string(pType), name, gstin, stateCode,
			strings.TrimSpace(in.Address), phone, strings.TrimSpace(in.Email),
			in.CreditLimitPaise, isActive, partyID, companyID,
		)
		if err != nil {
			return fmt.Errorf("update party: %w", err)
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return sql.ErrNoRows
		}
		return nil
	})
	if err != nil {
		return PartyDetail{}, err
	}

	return s.GetDetail(ctx, companyID, partyID)
}

// GetDetail returns a party with its ledger-derived balance and recent invoices.
func (s *Service) GetDetail(ctx context.Context, companyID, partyID int64) (PartyDetail, error) {
	var p models.Party
	var pTypeStr string
	var activeInt int
	var createdStr, updatedStr string

	err := s.conn.QueryRowContext(ctx, `
		SELECT id, company_id, party_type, name, gstin, state_code, address,
		       phone, email, credit_limit_paise, opening_balance_paise,
		       opening_balance_type, is_active, created_at, updated_at
		FROM parties WHERE id = ? AND company_id = ?`,
		partyID, companyID,
	).Scan(
		&p.ID, &p.CompanyID, &pTypeStr, &p.Name, &p.GSTIN, &p.StateCode, &p.Address,
		&p.Phone, &p.Email, &p.CreditLimitPaise, &p.OpeningBalancePaise,
		&p.OpeningBalanceType, &activeInt, &createdStr, &updatedStr,
	)
	if err != nil {
		return PartyDetail{}, err
	}
	p.PartyType = models.PartyType(pTypeStr)
	p.IsActive = activeInt == 1
	p.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdStr)
	p.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updatedStr)

	summary, err := s.getLedgerSummary(ctx, companyID, partyID)
	if err != nil {
		return PartyDetail{}, err
	}

	recent, err := s.listRecentInvoices(ctx, companyID, partyID, 10)
	if err != nil {
		return PartyDetail{}, err
	}

	return PartyDetail{
		PartyWithBalance: PartyWithBalance{
			Party:            p,
			OutstandingPaise: absPaise(summary.NetBalancePaise),
			BalanceType:      summary.BalanceType,
		},
		LedgerSummary:  summary,
		RecentInvoices: recent,
	}, nil
}

// List returns paginated parties matching search query (name, phone, GSTIN) and type.
func (s *Service) List(ctx context.Context, f ListFilter) ([]PartyWithBalance, int, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 || f.PageSize > 100 {
		f.PageSize = 20
	}

	where := []string{"p.company_id = ?"}
	args := []any{f.CompanyID}

	if f.PartyType != "" {
		pt, err := normalizePartyType(f.PartyType)
		if err != nil {
			return nil, 0, err
		}
		where = append(where, "p.party_type = ?")
		args = append(args, string(pt))
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		like := "%" + q + "%"
		normPhone := NormalizePhone(q)
		if normPhone != "" {
			where = append(where, "(p.name LIKE ? OR p.gstin LIKE ? OR p.phone LIKE ? OR p.phone LIKE ?)")
			args = append(args, like, "%"+strings.ToUpper(q)+"%", like, "%"+normPhone+"%")
		} else {
			where = append(where, "(p.name LIKE ? OR p.gstin LIKE ? OR p.phone LIKE ?)")
			args = append(args, like, "%"+strings.ToUpper(q)+"%", like)
		}
	}

	whereSQL := strings.Join(where, " AND ")

	var total int
	if err := s.conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM parties p WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (f.Page - 1) * f.PageSize
	queryArgs := append(append([]any{}, args...), f.PageSize, offset)

	rows, err := s.conn.QueryContext(ctx, `
		SELECT p.id, p.company_id, p.party_type, p.name, p.gstin, p.state_code, p.address,
		       p.phone, p.email, p.credit_limit_paise, p.opening_balance_paise,
		       p.opening_balance_type, p.is_active, p.created_at, p.updated_at,
		       COALESCE((
		           SELECT SUM(jl.debit_paise - jl.credit_paise)
		           FROM journal_lines jl
		           JOIN journal_entries je ON je.id = jl.journal_entry_id
		           WHERE je.company_id = p.company_id AND je.is_posted = 1 AND jl.party_id = p.id
		       ), 0) AS net_bal
		FROM parties p
		WHERE `+whereSQL+`
		ORDER BY p.name ASC, p.id ASC
		LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]PartyWithBalance, 0)
	for rows.Next() {
		var item PartyWithBalance
		var pTypeStr string
		var activeInt int
		var createdStr, updatedStr string
		var netBal models.Paise
		if err := rows.Scan(
			&item.ID, &item.CompanyID, &pTypeStr, &item.Name, &item.GSTIN, &item.StateCode, &item.Address,
			&item.Phone, &item.Email, &item.CreditLimitPaise, &item.OpeningBalancePaise,
			&item.OpeningBalanceType, &activeInt, &createdStr, &updatedStr, &netBal,
		); err != nil {
			return nil, 0, err
		}
		item.PartyType = models.PartyType(pTypeStr)
		item.IsActive = activeInt == 1
		item.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdStr)
		item.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updatedStr)
		item.OutstandingPaise = absPaise(netBal)
		item.BalanceType = balanceType(netBal)
		out = append(out, item)
	}
	return out, total, rows.Err()
}

func (s *Service) getLedgerSummary(ctx context.Context, companyID, partyID int64) (LedgerSummary, error) {
	var sum LedgerSummary
	err := s.conn.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(jl.debit_paise), 0), COALESCE(SUM(jl.credit_paise), 0)
		FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.journal_entry_id
		WHERE je.company_id = ? AND je.is_posted = 1 AND jl.party_id = ?`,
		companyID, partyID,
	).Scan(&sum.TotalDebitPaise, &sum.TotalCreditPaise)
	if err != nil {
		return LedgerSummary{}, err
	}
	sum.NetBalancePaise = sum.TotalDebitPaise - sum.TotalCreditPaise
	sum.BalanceType = balanceType(sum.NetBalancePaise)
	return sum, nil
}

func (s *Service) listRecentInvoices(ctx context.Context, companyID, partyID int64, limit int) ([]models.Invoice, error) {
	rows, err := s.conn.QueryContext(ctx, `
		SELECT id, company_id, party_id, invoice_type, invoice_number, invoice_date,
		       place_of_supply_state, is_inter_state, is_tax_inclusive, status,
		       payment_mode, payment_status, paid_paise, total_paise
		FROM invoices
		WHERE company_id = ? AND party_id = ?
		ORDER BY invoice_date DESC, id DESC
		LIMIT ?`, companyID, partyID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.Invoice, 0)
	for rows.Next() {
		var inv models.Invoice
		var invType, status string
		var interInt, inclInt int
		if err := rows.Scan(
			&inv.ID, &inv.CompanyID, &inv.PartyID, &invType, &inv.InvoiceNumber, &inv.InvoiceDate,
			&inv.PlaceOfSupplyState, &interInt, &inclInt, &status,
			&inv.PaymentMode, &inv.PaymentStatus, &inv.PaidPaise, &inv.TotalPaise,
		); err != nil {
			return nil, err
		}
		inv.InvoiceType = models.InvoiceType(invType)
		inv.Status = models.InvoiceStatus(status)
		inv.IsInterState = interInt == 1
		inv.IsTaxInclusive = inclInt == 1
		out = append(out, inv)
	}
	return out, rows.Err()
}

func balanceType(net models.Paise) string {
	if net > 0 {
		return "DR"
	}
	if net < 0 {
		return "CR"
	}
	return "NIL"
}

func absPaise(v models.Paise) models.Paise {
	if v < 0 {
		return -v
	}
	return v
}
