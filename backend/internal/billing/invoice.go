package billing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"goledgerly/internal/accounting"
	"goledgerly/internal/db"
	"goledgerly/internal/inventory"
	"goledgerly/internal/models"
	"strings"
	"time"
)

// ErrInvalidStateTransition indicates an invalid invoice lifecycle operation.
var ErrInvalidStateTransition = errors.New("invalid invoice state transition")

// InvoiceLineRequest specifies one line item when creating a draft invoice.
type InvoiceLineRequest struct {
	ItemID         int64        `json:"item_id"`
	UnitName       string       `json:"unit_name"`
	UnitQty        int64        `json:"unit_qty"`
	UnitPricePaise models.Paise `json:"unit_price_paise"`
	DiscountPaise  models.Paise `json:"discount_paise"`
	GSTRateBPS     *int64       `json:"gst_rate_bps,omitempty"`
}

// CreateInvoiceRequest defines the payload for POST /api/v1/invoices.
type CreateInvoiceRequest struct {
	CompanyID          int64                `json:"-"`
	PartyID            int64                `json:"party_id"`
	InvoiceType        string               `json:"invoice_type"` // SALES or PURCHASE
	InvoiceDate        string               `json:"invoice_date"`
	PlaceOfSupplyState string               `json:"place_of_supply_state"`
	SupplyTreatment    string               `json:"supply_treatment"`
	ForceInterState    bool                 `json:"force_inter_state"`
	IsTaxInclusive     bool                 `json:"is_tax_inclusive"`
	InvoiceDiscount    models.Paise         `json:"invoice_discount_paise"`
	RoundingPolicy     RoundingPolicy       `json:"rounding_policy"`
	PaymentMode        string               `json:"payment_mode"` // CREDIT, CASH, UPI, BANK_TRANSFER, CHEQUE
	Notes              string               `json:"notes"`
	Terms              string               `json:"terms"`
	Lines              []InvoiceLineRequest `json:"lines"`
	CreatedByUserID    *int64               `json:"-"`
}

// CancelInvoiceRequest defines the payload for POST /api/v1/invoices/{id}/cancel.
type CancelInvoiceRequest struct {
	Reason string `json:"reason"`
	UserID *int64 `json:"-"`
}

// InvoiceListFilter filters and paginates invoice queries.
type InvoiceListFilter struct {
	CompanyID   int64
	InvoiceType string
	Status      string
	PartyID     int64
	Page        int
	PageSize    int
}

// InvoiceDetail combines an Invoice header with its persisted line items.
type InvoiceDetail struct {
	models.Invoice
	PartyName string               `json:"party_name,omitempty"`
	Items     []models.InvoiceItem `json:"items"`
}

// InvoiceService manages the invoice lifecycle (DRAFT -> FINALIZED -> CANCELLED),
// GST calculation, transactional numbering, stock movements, and journal posting.
//
// Stock Valuation Policy:
// Each stock movement records the transaction's effective base-unit cost in integer
// paise (TaxablePaise / BaseQty), maintaining an exact historical cost ledger
// without mixing FIFO and moving-average mutations.
type InvoiceService struct {
	conn       *sql.DB
	inv        *inventory.Service
	acct       *accounting.Service
	classifier SupplyClassifier
}

// NewInvoiceService constructs an InvoiceService.
func NewInvoiceService(conn *sql.DB, inv *inventory.Service, acct *accounting.Service) *InvoiceService {
	return &InvoiceService{
		conn:       conn,
		inv:        inv,
		acct:       acct,
		classifier: DefaultSupplyClassifier{},
	}
}

func normalizeInvoiceType(raw string) (models.InvoiceType, error) {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "SALES", "SALE":
		return models.InvoiceSale, nil
	case "PURCHASE":
		return models.InvoicePurchase, nil
	default:
		return "", fmt.Errorf("invalid invoice_type %q: must be SALES or PURCHASE", raw)
	}
}

func normalizeInvoicePaymentMode(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return "credit", nil
	}
	switch s {
	case "credit", "cash", "upi", "bank_transfer", "cheque":
		return s, nil
	default:
		return "", fmt.Errorf("invalid payment_mode %q", raw)
	}
}

type resolvedInvoiceLine struct {
	itemID   int64
	itemName string
	hsnCode  string
	unitName string
	factor   int64
	baseQty  int64
	input    LineInput
}

type validatedInvoiceParams struct {
	invType    models.InvoiceType
	payMode    string
	invDate    string
	treatment  TaxTreatment
	posState   string
	resolved   []resolvedInvoiceLine
	calcRes    InvoiceResult
	terms      string
	isInter    int
	isIncl     int
	forceInter int
}

func (s *InvoiceService) validateAndCalculateTx(ctx context.Context, tx *sql.Tx, req CreateInvoiceRequest) (validatedInvoiceParams, error) {
	invType, err := normalizeInvoiceType(req.InvoiceType)
	if err != nil {
		return validatedInvoiceParams{}, err
	}
	if req.PartyID <= 0 {
		return validatedInvoiceParams{}, errors.New("party_id is required")
	}
	if len(req.Lines) == 0 {
		return validatedInvoiceParams{}, errors.New("invoice must contain at least one line item")
	}
	if req.InvoiceDiscount < 0 {
		return validatedInvoiceParams{}, errors.New("invoice_discount_paise cannot be negative")
	}
	payMode, err := normalizeInvoicePaymentMode(req.PaymentMode)
	if err != nil {
		return validatedInvoiceParams{}, err
	}
	invDate := strings.TrimSpace(req.InvoiceDate)
	if invDate == "" {
		invDate = time.Now().Format("2006-01-02")
	}
	if _, err := time.Parse("2006-01-02", invDate); err != nil {
		return validatedInvoiceParams{}, errors.New("invoice_date must be YYYY-MM-DD")
	}

	treatment := TaxTreatment(strings.ToLower(strings.TrimSpace(req.SupplyTreatment)))
	if treatment == "" {
		treatment = TreatmentTaxable
	}
	if treatment != TreatmentTaxable && treatment != TreatmentZeroRated && treatment != TreatmentExempt {
		return validatedInvoiceParams{}, fmt.Errorf("invalid supply_treatment %q", req.SupplyTreatment)
	}

	var compState, defaultTerms string
	err = tx.QueryRowContext(ctx, `
		SELECT state_code, default_invoice_terms
		FROM companies WHERE id = ?`, req.CompanyID,
	).Scan(&compState, &defaultTerms)
	if err != nil {
		return validatedInvoiceParams{}, fmt.Errorf("load company: %w", err)
	}

	var partyState string
	err = tx.QueryRowContext(ctx, `
		SELECT state_code FROM parties WHERE id = ? AND company_id = ?`,
		req.PartyID, req.CompanyID,
	).Scan(&partyState)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return validatedInvoiceParams{}, fmt.Errorf("party %d not found", req.PartyID)
		}
		return validatedInvoiceParams{}, err
	}

	posState := strings.TrimSpace(req.PlaceOfSupplyState)
	if posState == "" {
		posState = partyState
	}

	resolved := make([]resolvedInvoiceLine, 0, len(req.Lines))
	var totalGrossAfterLineDisc models.Paise

	for i, l := range req.Lines {
		if l.ItemID <= 0 || l.UnitQty <= 0 {
			return validatedInvoiceParams{}, fmt.Errorf("line %d: item_id and positive unit_qty are required", i+1)
		}
		if l.UnitPricePaise < 0 || l.DiscountPaise < 0 {
			return validatedInvoiceParams{}, fmt.Errorf("line %d: unit_price_paise and discount_paise cannot be negative", i+1)
		}

		var itemName, hsn, baseUnit string
		var itemRateBPS models.BasisPoints
		err := tx.QueryRowContext(ctx, `
			SELECT name, hsn_code, base_unit_name, gst_rate_bps
			FROM items WHERE id = ? AND company_id = ?`,
			l.ItemID, req.CompanyID,
		).Scan(&itemName, &hsn, &baseUnit, &itemRateBPS)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return validatedInvoiceParams{}, fmt.Errorf("line %d: item %d not found", i+1, l.ItemID)
			}
			return validatedInvoiceParams{}, err
		}

		unitName := strings.TrimSpace(l.UnitName)
		factor := int64(1)
		if unitName == "" || strings.EqualFold(unitName, baseUnit) {
			unitName = baseUnit
		} else {
			err := tx.QueryRowContext(ctx, `
				SELECT unit_name, conversion_factor
				FROM item_units WHERE item_id = ? AND lower(unit_name) = lower(?)`,
				l.ItemID, unitName,
			).Scan(&unitName, &factor)
			if err != nil {
				return validatedInvoiceParams{}, fmt.Errorf("line %d: unit %q not configured for item %d", i+1, l.UnitName, l.ItemID)
			}
		}

		baseQty, err := inventory.ConvertToBaseUnits(l.UnitQty, factor)
		if err != nil {
			return validatedInvoiceParams{}, fmt.Errorf("line %d: %w", i+1, err)
		}

		rateBPS := itemRateBPS
		if l.GSTRateBPS != nil {
			rateBPS = *l.GSTRateBPS
		}

		gross := l.UnitQty * l.UnitPricePaise
		if l.DiscountPaise > gross {
			return validatedInvoiceParams{}, fmt.Errorf("line %d: discount exceeds gross amount", i+1)
		}
		totalGrossAfterLineDisc += (gross - l.DiscountPaise)

		resolved = append(resolved, resolvedInvoiceLine{
			itemID:   l.ItemID,
			itemName: itemName,
			hsnCode:  hsn,
			unitName: unitName,
			factor:   factor,
			baseQty:  baseQty,
			input: LineInput{
				UnitQty:        l.UnitQty,
				UnitPricePaise: l.UnitPricePaise,
				DiscountPaise:  l.DiscountPaise,
				GSTRateBPS:     rateBPS,
				Treatment:      treatment,
				IsTaxInclusive: req.IsTaxInclusive,
			},
		})
	}

	if req.InvoiceDiscount > totalGrossAfterLineDisc {
		return validatedInvoiceParams{}, errors.New("invoice_discount_paise cannot exceed subtotal after line discounts")
	}
	if req.InvoiceDiscount > 0 && totalGrossAfterLineDisc > 0 {
		remaining := req.InvoiceDiscount
		for i := range resolved {
			lineNet := resolved[i].input.UnitQty*resolved[i].input.UnitPricePaise - resolved[i].input.DiscountPaise
			var share models.Paise
			if i == len(resolved)-1 {
				share = remaining
			} else {
				share = (req.InvoiceDiscount * lineNet) / totalGrossAfterLineDisc
				remaining -= share
			}
			resolved[i].input.DiscountPaise += share
		}
	}

	gstLines := make([]LineInput, len(resolved))
	for i, r := range resolved {
		gstLines[i] = r.input
	}

	calcRes, err := CalculateInvoice(InvoiceInput{
		Supply: SupplyContext{
			SupplierStateCode:  compState,
			PlaceOfSupplyState: posState,
			Treatment:          treatment,
			ForceInterState:    req.ForceInterState,
		},
		Lines:          gstLines,
		RoundingPolicy: req.RoundingPolicy,
	}, s.classifier)
	if err != nil {
		return validatedInvoiceParams{}, err
	}

	terms := strings.TrimSpace(req.Terms)
	if terms == "" && invType == models.InvoiceSale {
		terms = defaultTerms
	}

	isInter := 0
	if calcRes.Scope == ScopeInterState {
		isInter = 1
	}
	isIncl := 0
	if req.IsTaxInclusive {
		isIncl = 1
	}
	forceInter := 0
	if req.ForceInterState {
		forceInter = 1
	}

	return validatedInvoiceParams{
		invType:    invType,
		payMode:    payMode,
		invDate:    invDate,
		treatment:  treatment,
		posState:   posState,
		resolved:   resolved,
		calcRes:    calcRes,
		terms:      terms,
		isInter:    isInter,
		isIncl:     isIncl,
		forceInter: forceInter,
	}, nil
}

// CreateDraft creates a DRAFT invoice with transactional sequential numbering and
// persisted GST calculations.
func (s *InvoiceService) CreateDraft(ctx context.Context, req CreateInvoiceRequest) (InvoiceDetail, error) {
	var invoiceID int64
	err := db.WithTx(ctx, s.conn, func(tx *sql.Tx) error {
		params, err := s.validateAndCalculateTx(ctx, tx, req)
		if err != nil {
			return err
		}

		var invPrefix string
		var fyStart int
		if err := tx.QueryRowContext(ctx, `SELECT invoice_prefix, fy_start_month FROM companies WHERE id = ?`, req.CompanyID).
			Scan(&invPrefix, &fyStart); err != nil {
			return fmt.Errorf("load company sequence settings: %w", err)
		}

		fy, err := db.FinancialYearForDate(params.invDate, fyStart)
		if err != nil {
			return err
		}
		seqPrefix := invPrefix
		if params.invType == models.InvoicePurchase {
			seqPrefix = "PUR-"
		}
		invNumber, err := db.NextDocumentNumberTx(ctx, tx, req.CompanyID, string(params.invType), fy, seqPrefix)
		if err != nil {
			return err
		}

		res, err := tx.ExecContext(ctx, `
			INSERT INTO invoices (
				company_id, party_id, invoice_type, invoice_number, invoice_date,
				place_of_supply_state, is_inter_state, is_tax_inclusive,
				supply_treatment, force_inter_state, status, payment_mode,
				payment_status, paid_paise, subtotal_paise, discount_paise,
				taxable_paise, cgst_paise, sgst_paise, igst_paise,
				round_off_paise, total_paise, notes, terms, created_by_user_id
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'draft', ?, 'unpaid', 0, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			req.CompanyID, req.PartyID, string(params.invType), invNumber, params.invDate,
			params.posState, params.isInter, params.isIncl, string(params.treatment), params.forceInter,
			params.payMode, params.calcRes.SubtotalPaise, params.calcRes.DiscountPaise,
			params.calcRes.TaxablePaise, params.calcRes.CGSTPaise, params.calcRes.SGSTPaise, params.calcRes.IGSTPaise,
			params.calcRes.RoundOffPaise, params.calcRes.TotalPaise, strings.TrimSpace(req.Notes), params.terms,
			req.CreatedByUserID,
		)
		if err != nil {
			return fmt.Errorf("insert invoice: %w", err)
		}
		invoiceID, err = res.LastInsertId()
		if err != nil {
			return err
		}

		return insertInvoiceItemsTx(ctx, tx, invoiceID, params.resolved, params.calcRes.Lines)
	})
	if err != nil {
		return InvoiceDetail{}, err
	}

	return s.GetDetail(ctx, req.CompanyID, invoiceID)
}

// UpdateDraft updates an existing DRAFT invoice, recalculating all line items
// and GST totals. Finalized and cancelled invoices are strictly immutable.
func (s *InvoiceService) UpdateDraft(ctx context.Context, companyID, invoiceID int64, req CreateInvoiceRequest) (InvoiceDetail, error) {
	req.CompanyID = companyID
	err := db.WithTx(ctx, s.conn, func(tx *sql.Tx) error {
		var statusStr, existingType string
		err := tx.QueryRowContext(ctx,
			`SELECT status, invoice_type FROM invoices WHERE id = ? AND company_id = ?`,
			invoiceID, companyID,
		).Scan(&statusStr, &existingType)
		if err != nil {
			return err
		}
		if models.InvoiceStatus(statusStr) != models.StatusDraft {
			return fmt.Errorf("%w: only draft invoices can be edited (current status: %s)", ErrInvalidStateTransition, statusStr)
		}

		params, err := s.validateAndCalculateTx(ctx, tx, req)
		if err != nil {
			return err
		}
		if string(params.invType) != existingType {
			return fmt.Errorf("%w: cannot change invoice_type of existing draft", ErrInvalidStateTransition)
		}

		res, err := tx.ExecContext(ctx, `
			UPDATE invoices SET
				party_id = ?, invoice_date = ?, place_of_supply_state = ?,
				is_inter_state = ?, is_tax_inclusive = ?, supply_treatment = ?,
				force_inter_state = ?, payment_mode = ?,
				subtotal_paise = ?, discount_paise = ?, taxable_paise = ?,
				cgst_paise = ?, sgst_paise = ?, igst_paise = ?,
				round_off_paise = ?, total_paise = ?,
				notes = ?, terms = ?,
				updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE id = ? AND company_id = ? AND status = 'draft'`,
			req.PartyID, params.invDate, params.posState,
			params.isInter, params.isIncl, string(params.treatment),
			params.forceInter, params.payMode,
			params.calcRes.SubtotalPaise, params.calcRes.DiscountPaise, params.calcRes.TaxablePaise,
			params.calcRes.CGSTPaise, params.calcRes.SGSTPaise, params.calcRes.IGSTPaise,
			params.calcRes.RoundOffPaise, params.calcRes.TotalPaise,
			strings.TrimSpace(req.Notes), params.terms,
			invoiceID, companyID,
		)
		if err != nil {
			return fmt.Errorf("update draft invoice: %w", err)
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return fmt.Errorf("%w: invoice is no longer a draft", ErrInvalidStateTransition)
		}

		if _, err := tx.ExecContext(ctx, `DELETE FROM invoice_items WHERE invoice_id = ?`, invoiceID); err != nil {
			return fmt.Errorf("clear old draft items: %w", err)
		}
		return insertInvoiceItemsTx(ctx, tx, invoiceID, params.resolved, params.calcRes.Lines)
	})
	if err != nil {
		return InvoiceDetail{}, err
	}

	return s.GetDetail(ctx, companyID, invoiceID)
}

func insertInvoiceItemsTx(ctx context.Context, tx *sql.Tx, invoiceID int64, resolved []resolvedInvoiceLine, lines []LineResult) error {
	for i, r := range resolved {
		lr := lines[i]
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO invoice_items (
				invoice_id, item_id, item_name, hsn_code, unit_name, unit_qty,
				conversion_factor, base_qty, unit_price_paise, discount_paise,
				gst_rate_bps, taxable_paise, cgst_paise, sgst_paise, igst_paise, line_total_paise
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			invoiceID, r.itemID, r.itemName, r.hsnCode, r.unitName, r.input.UnitQty,
			r.factor, r.baseQty, r.input.UnitPricePaise, lr.DiscountPaise,
			r.input.GSTRateBPS, lr.TaxablePaise, lr.CGSTPaise, lr.SGSTPaise, lr.IGSTPaise, lr.LineTotalPaise,
		); err != nil {
			return fmt.Errorf("insert invoice_item: %w", err)
		}
	}
	return nil
}

// Finalize transitions DRAFT -> FINALIZED, posts stock movements, and posts a
// balanced double-entry journal entry in a single transaction.
func (s *InvoiceService) Finalize(ctx context.Context, companyID, invoiceID int64, userID *int64) (InvoiceDetail, error) {
	err := db.WithTx(ctx, s.conn, func(tx *sql.Tx) error {
		if err := accounting.SeedChartOfAccountsTx(ctx, tx, companyID); err != nil {
			return err
		}

		var allowNegInt, fyStart int
		var purchasePolicy string
		if err := tx.QueryRowContext(ctx, `
			SELECT allow_negative_stock, purchase_accounting_policy, fy_start_month
			FROM companies WHERE id = ?`, companyID,
		).Scan(&allowNegInt, &purchasePolicy, &fyStart); err != nil {
			return err
		}
		allowNeg := allowNegInt == 1

		var inv models.Invoice
		var invTypeStr, statusStr string
		err := tx.QueryRowContext(ctx, `
			SELECT id, company_id, party_id, invoice_type, invoice_number, invoice_date,
			       status, payment_mode, taxable_paise, cgst_paise, sgst_paise, igst_paise,
			       round_off_paise, total_paise
			FROM invoices WHERE id = ? AND company_id = ?`,
			invoiceID, companyID,
		).Scan(
			&inv.ID, &inv.CompanyID, &inv.PartyID, &invTypeStr, &inv.InvoiceNumber, &inv.InvoiceDate,
			&statusStr, &inv.PaymentMode, &inv.TaxablePaise, &inv.CGSTPaise, &inv.SGSTPaise, &inv.IGSTPaise,
			&inv.RoundOffPaise, &inv.TotalPaise,
		)
		if err != nil {
			return err
		}
		inv.InvoiceType = models.InvoiceType(invTypeStr)
		inv.Status = models.InvoiceStatus(statusStr)

		if inv.Status != models.StatusDraft {
			return fmt.Errorf("%w: cannot finalize invoice in status %q", ErrInvalidStateTransition, inv.Status)
		}

		items, err := loadInvoiceItemsTx(ctx, tx, invoiceID)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			return errors.New("invoice has no items")
		}

		// 1. Post stock movements.
		movType := models.MovementSale
		if inv.InvoiceType == models.InvoicePurchase {
			movType = models.MovementPurchase
		}
		for _, it := range items {
			unitCost := it.TaxablePaise / it.BaseQty
			if _, err := s.inv.RecordMovementTx(ctx, tx, inventory.MovementInput{
				CompanyID:        companyID,
				ItemID:           it.ItemID,
				MovementType:     movType,
				UnitQty:          it.UnitQty,
				ConversionFactor: it.ConversionFactor,
				UnitCostPaise:    unitCost,
				ReferenceType:    string(inv.InvoiceType) + "_invoice",
				ReferenceID:      inv.ID,
				Notes:            fmt.Sprintf("%s %s", strings.ToUpper(string(inv.InvoiceType)), inv.InvoiceNumber),
				CreatedByUserID:  userID,
				AllowNegative:    allowNeg,
			}); err != nil {
				return err
			}
		}

		// 2. Build and post double-entry journal entry.
		acctIDs, err := accounting.LookupAccountIDsTx(ctx, tx, companyID)
		if err != nil {
			return err
		}

		fy, err := db.FinancialYearForDate(inv.InvoiceDate, fyStart)
		if err != nil {
			return err
		}
		jvNum, err := db.NextDocumentNumberTx(ctx, tx, companyID, "journal", fy, "JV-")
		if err != nil {
			return err
		}

		lines, err := buildInvoiceJournalLines(inv, acctIDs, purchasePolicy)
		if err != nil {
			return err
		}

		jeID, err := s.acct.PostEntryTx(ctx, tx, accounting.JournalEntryInput{
			CompanyID:       companyID,
			EntryNumber:     jvNum,
			EntryDate:       inv.InvoiceDate,
			Narration:       fmt.Sprintf("%s Invoice %s", strings.ToUpper(string(inv.InvoiceType)), inv.InvoiceNumber),
			ReferenceType:   string(inv.InvoiceType) + "_invoice",
			ReferenceID:     inv.ID,
			CreatedByUserID: userID,
			Lines:           lines,
		})
		if err != nil {
			return err
		}

		payStatus := "unpaid"
		paidPaise := models.Paise(0)
		if inv.PaymentMode != "credit" {
			payStatus = "paid"
			paidPaise = inv.TotalPaise
		}

		if _, err := tx.ExecContext(ctx, `
			UPDATE invoices SET
				status = 'finalized',
				payment_status = ?,
				paid_paise = ?,
				journal_entry_id = ?,
				updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE id = ?`,
			payStatus, paidPaise, jeID, inv.ID,
		); err != nil {
			return err
		}

		_, err = tx.ExecContext(ctx, `
			INSERT INTO audit_logs (company_id, user_id, action, entity_type, entity_id, details)
			VALUES (?, ?, 'invoice_finalized', 'invoice', ?, ?)`,
			companyID, userID, inv.ID, fmt.Sprintf("invoice_number=%s total_paise=%d journal_entry_id=%d", inv.InvoiceNumber, inv.TotalPaise, jeID),
		)
		return err
	})
	if err != nil {
		return InvoiceDetail{}, err
	}

	return s.GetDetail(ctx, companyID, invoiceID)
}

// Cancel transitions FINALIZED -> CANCELLED, reversing the journal entry and stock
// movements atomically. Calling Cancel on an already-cancelled invoice is idempotent.
func (s *InvoiceService) Cancel(ctx context.Context, companyID, invoiceID int64, req CancelInvoiceRequest) (InvoiceDetail, error) {
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		reason = "Cancelled by user"
	}

	var alreadyCancelled bool
	err := db.WithTx(ctx, s.conn, func(tx *sql.Tx) error {
		var inv models.Invoice
		var invTypeStr, statusStr string
		var fyStart int
		if err := tx.QueryRowContext(ctx, `SELECT fy_start_month FROM companies WHERE id = ?`, companyID).Scan(&fyStart); err != nil {
			return err
		}

		err := tx.QueryRowContext(ctx, `
			SELECT id, company_id, party_id, invoice_type, invoice_number, invoice_date,
			       status, journal_entry_id
			FROM invoices WHERE id = ? AND company_id = ?`,
			invoiceID, companyID,
		).Scan(
			&inv.ID, &inv.CompanyID, &inv.PartyID, &invTypeStr, &inv.InvoiceNumber,
			&inv.InvoiceDate, &statusStr, &inv.JournalEntryID,
		)
		if err != nil {
			return err
		}
		inv.InvoiceType = models.InvoiceType(invTypeStr)
		inv.Status = models.InvoiceStatus(statusStr)

		if inv.Status == models.StatusCancelled {
			alreadyCancelled = true
			return nil
		}
		if inv.Status != models.StatusFinalized {
			return fmt.Errorf("%w: only finalized invoices can be cancelled (current: %s)", ErrInvalidStateTransition, inv.Status)
		}
		if inv.JournalEntryID == nil {
			return errors.New("finalized invoice missing journal_entry_id")
		}

		// 1. Reverse the original posted journal entry.
		fy, err := db.FinancialYearForDate(inv.InvoiceDate, fyStart)
		if err != nil {
			return err
		}
		revNum, err := db.NextDocumentNumberTx(ctx, tx, companyID, "journal", fy, "REV-")
		if err != nil {
			return err
		}
		revDate := time.Now().Format("2006-01-02")
		if _, err := s.acct.ReverseEntryTx(ctx, tx, companyID, *inv.JournalEntryID, revNum, revDate, reason, req.UserID); err != nil {
			return fmt.Errorf("reverse invoice journal: %w", err)
		}

		// 2. Create reversing stock movements.
		items, err := loadInvoiceItemsTx(ctx, tx, invoiceID)
		if err != nil {
			return err
		}
		revMovType := models.MovementSaleReturn
		if inv.InvoiceType == models.InvoicePurchase {
			revMovType = models.MovementPurchReturn
		}
		for _, it := range items {
			unitCost := it.TaxablePaise / it.BaseQty
			if _, err := s.inv.RecordMovementTx(ctx, tx, inventory.MovementInput{
				CompanyID:        companyID,
				ItemID:           it.ItemID,
				MovementType:     revMovType,
				UnitQty:          it.UnitQty,
				ConversionFactor: it.ConversionFactor,
				UnitCostPaise:    unitCost,
				ReferenceType:    "invoice_cancellation",
				ReferenceID:      inv.ID,
				Notes:            fmt.Sprintf("Cancel %s: %s", inv.InvoiceNumber, reason),
				CreatedByUserID:  req.UserID,
				AllowNegative:    true,
			}); err != nil {
				return fmt.Errorf("reverse stock movement: %w", err)
			}
		}

		// 3. Preserve original invoice & record cancellation metadata.
		if _, err := tx.ExecContext(ctx, `
			UPDATE invoices SET
				status = 'cancelled',
				cancelled_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now'),
				cancelled_by_user_id = ?,
				cancel_reason = ?,
				updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE id = ?`,
			req.UserID, reason, inv.ID,
		); err != nil {
			return err
		}

		_, err = tx.ExecContext(ctx, `
			INSERT INTO audit_logs (company_id, user_id, action, entity_type, entity_id, details)
			VALUES (?, ?, 'invoice_cancelled', 'invoice', ?, ?)`,
			companyID, req.UserID, inv.ID, fmt.Sprintf("invoice_number=%s reason=%s", inv.InvoiceNumber, reason),
		)
		return err
	})
	if err != nil {
		return InvoiceDetail{}, err
	}
	_ = alreadyCancelled

	return s.GetDetail(ctx, companyID, invoiceID)
}

// GetDetail loads an invoice and its line items.
func (s *InvoiceService) GetDetail(ctx context.Context, companyID, invoiceID int64) (InvoiceDetail, error) {
	var inv models.Invoice
	var invTypeStr, statusStr, createdStr, updatedStr string
	var interInt, inclInt, forceInt int
	var cancelledAtStr sql.NullString
	var partyName string

	err := s.conn.QueryRowContext(ctx, `
		SELECT i.id, i.company_id, i.party_id, p.name, i.invoice_type, i.invoice_number,
		       i.invoice_date, i.place_of_supply_state, i.is_inter_state, i.is_tax_inclusive,
		       i.supply_treatment, i.force_inter_state, i.status, i.payment_mode,
		       i.payment_status, i.paid_paise, i.subtotal_paise, i.discount_paise,
		       i.taxable_paise, i.cgst_paise, i.sgst_paise, i.igst_paise,
		       i.round_off_paise, i.total_paise, i.notes, i.terms, i.journal_entry_id,
		       i.cancelled_at, i.cancelled_by_user_id, i.cancel_reason, i.created_by_user_id,
		       i.created_at, i.updated_at
		FROM invoices i
		JOIN parties p ON p.id = i.party_id
		WHERE i.id = ? AND i.company_id = ?`,
		invoiceID, companyID,
	).Scan(
		&inv.ID, &inv.CompanyID, &inv.PartyID, &partyName, &invTypeStr, &inv.InvoiceNumber,
		&inv.InvoiceDate, &inv.PlaceOfSupplyState, &interInt, &inclInt,
		&inv.SupplyTreatment, &forceInt, &statusStr, &inv.PaymentMode,
		&inv.PaymentStatus, &inv.PaidPaise, &inv.SubtotalPaise, &inv.DiscountPaise,
		&inv.TaxablePaise, &inv.CGSTPaise, &inv.SGSTPaise, &inv.IGSTPaise,
		&inv.RoundOffPaise, &inv.TotalPaise, &inv.Notes, &inv.Terms, &inv.JournalEntryID,
		&cancelledAtStr, &inv.CancelledByUserID, &inv.CancelReason, &inv.CreatedByUserID,
		&createdStr, &updatedStr,
	)
	if err != nil {
		return InvoiceDetail{}, err
	}

	inv.InvoiceType = models.InvoiceType(invTypeStr)
	inv.Status = models.InvoiceStatus(statusStr)
	inv.IsInterState = interInt == 1
	inv.IsTaxInclusive = inclInt == 1
	inv.ForceInterState = forceInt == 1
	inv.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdStr)
	inv.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updatedStr)
	if cancelledAtStr.Valid {
		if t, parseErr := time.Parse(time.RFC3339Nano, cancelledAtStr.String); parseErr == nil {
			inv.CancelledAt = &t
		}
	}

	rows, err := s.conn.QueryContext(ctx, `
		SELECT id, invoice_id, item_id, item_name, hsn_code, unit_name, unit_qty,
		       conversion_factor, base_qty, unit_price_paise, discount_paise,
		       gst_rate_bps, taxable_paise, cgst_paise, sgst_paise, igst_paise, line_total_paise
		FROM invoice_items WHERE invoice_id = ? ORDER BY id ASC`, invoiceID)
	if err != nil {
		return InvoiceDetail{}, err
	}
	defer rows.Close()

	items := make([]models.InvoiceItem, 0)
	for rows.Next() {
		var it models.InvoiceItem
		if err := rows.Scan(
			&it.ID, &it.InvoiceID, &it.ItemID, &it.ItemName, &it.HSNCode, &it.UnitName,
			&it.UnitQty, &it.ConversionFactor, &it.BaseQty, &it.UnitPricePaise,
			&it.DiscountPaise, &it.GSTRateBPS, &it.TaxablePaise, &it.CGSTPaise,
			&it.SGSTPaise, &it.IGSTPaise, &it.LineTotalPaise,
		); err != nil {
			return InvoiceDetail{}, err
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return InvoiceDetail{}, err
	}

	return InvoiceDetail{
		Invoice:   inv,
		PartyName: partyName,
		Items:     items,
	}, nil
}

// List returns paginated invoices.
func (s *InvoiceService) List(ctx context.Context, f InvoiceListFilter) ([]InvoiceDetail, int, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 || f.PageSize > 100 {
		f.PageSize = 20
	}

	where := []string{"i.company_id = ?"}
	args := []any{f.CompanyID}

	if f.InvoiceType != "" {
		it, err := normalizeInvoiceType(f.InvoiceType)
		if err != nil {
			return nil, 0, err
		}
		where = append(where, "i.invoice_type = ?")
		args = append(args, string(it))
	}
	if f.Status != "" {
		where = append(where, "i.status = ?")
		args = append(args, strings.ToLower(strings.TrimSpace(f.Status)))
	}
	if f.PartyID > 0 {
		where = append(where, "i.party_id = ?")
		args = append(args, f.PartyID)
	}

	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM invoices i WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (f.Page - 1) * f.PageSize
	queryArgs := append(append([]any{}, args...), f.PageSize, offset)

	rows, err := s.conn.QueryContext(ctx, `
		SELECT i.id, i.company_id, i.party_id, p.name, i.invoice_type, i.invoice_number,
		       i.invoice_date, i.place_of_supply_state, i.is_inter_state, i.status,
		       i.payment_mode, i.payment_status, i.paid_paise, i.total_paise
		FROM invoices i
		JOIN parties p ON p.id = i.party_id
		WHERE `+whereSQL+`
		ORDER BY i.invoice_date DESC, i.id DESC
		LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]InvoiceDetail, 0)
	for rows.Next() {
		var d InvoiceDetail
		var invTypeStr, statusStr string
		var interInt int
		if err := rows.Scan(
			&d.ID, &d.CompanyID, &d.PartyID, &d.PartyName, &invTypeStr, &d.InvoiceNumber,
			&d.InvoiceDate, &d.PlaceOfSupplyState, &interInt, &statusStr,
			&d.PaymentMode, &d.PaymentStatus, &d.PaidPaise, &d.TotalPaise,
		); err != nil {
			return nil, 0, err
		}
		d.InvoiceType = models.InvoiceType(invTypeStr)
		d.Status = models.InvoiceStatus(statusStr)
		d.IsInterState = interInt == 1
		out = append(out, d)
	}
	return out, total, rows.Err()
}

func loadInvoiceItemsTx(ctx context.Context, tx *sql.Tx, invoiceID int64) ([]models.InvoiceItem, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT id, invoice_id, item_id, unit_name, unit_qty, conversion_factor,
		       base_qty, taxable_paise
		FROM invoice_items WHERE invoice_id = ? ORDER BY id ASC`, invoiceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []models.InvoiceItem
	for rows.Next() {
		var it models.InvoiceItem
		if err := rows.Scan(
			&it.ID, &it.InvoiceID, &it.ItemID, &it.UnitName,
			&it.UnitQty, &it.ConversionFactor, &it.BaseQty, &it.TaxablePaise,
		); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

func buildInvoiceJournalLines(inv models.Invoice, acctIDs map[string]int64, purchasePolicy string) ([]accounting.JournalLineInput, error) {
	totalTax := inv.CGSTPaise + inv.SGSTPaise + inv.IGSTPaise
	netRevenueOrCost := inv.TotalPaise - totalTax // equals TaxablePaise + RoundOffPaise

	var settlementAcctID int64
	var settlementPartyID *int64

	switch inv.PaymentMode {
	case "credit":
		if inv.InvoiceType == models.InvoiceSale {
			settlementAcctID = acctIDs[accounting.CodeAccountsReceivable]
		} else {
			settlementAcctID = acctIDs[accounting.CodeAccountsPayable]
		}
		pID := inv.PartyID
		settlementPartyID = &pID
	case "cash":
		settlementAcctID = acctIDs[accounting.CodeCashInHand]
	case "upi", "bank_transfer", "cheque":
		settlementAcctID = acctIDs[accounting.CodeBankAccount]
	default:
		return nil, fmt.Errorf("unsupported payment_mode %q", inv.PaymentMode)
	}

	var lines []accounting.JournalLineInput
	if inv.InvoiceType == models.InvoiceSale {
		lines = append(lines, accounting.JournalLineInput{
			AccountID:   settlementAcctID,
			PartyID:     settlementPartyID,
			DebitPaise:  inv.TotalPaise,
			Description: "Sale settlement " + inv.InvoiceNumber,
		})
		if netRevenueOrCost > 0 {
			lines = append(lines, accounting.JournalLineInput{
				AccountID:   acctIDs[accounting.CodeSales],
				CreditPaise: netRevenueOrCost,
				Description: "Sales revenue " + inv.InvoiceNumber,
			})
		}
		if inv.CGSTPaise > 0 {
			lines = append(lines, accounting.JournalLineInput{
				AccountID:   acctIDs[accounting.CodeOutputCGST],
				CreditPaise: inv.CGSTPaise,
				Description: "Output CGST " + inv.InvoiceNumber,
			})
		}
		if inv.SGSTPaise > 0 {
			lines = append(lines, accounting.JournalLineInput{
				AccountID:   acctIDs[accounting.CodeOutputSGST],
				CreditPaise: inv.SGSTPaise,
				Description: "Output SGST " + inv.InvoiceNumber,
			})
		}
		if inv.IGSTPaise > 0 {
			lines = append(lines, accounting.JournalLineInput{
				AccountID:   acctIDs[accounting.CodeOutputIGST],
				CreditPaise: inv.IGSTPaise,
				Description: "Output IGST " + inv.InvoiceNumber,
			})
		}
		return lines, nil
	}

	// Purchase invoice accounting (strictly separate from sales).
	costAcctCode := accounting.CodeInventory
	if purchasePolicy == "purchase" {
		costAcctCode = accounting.CodePurchase
	}
	if netRevenueOrCost > 0 {
		lines = append(lines, accounting.JournalLineInput{
			AccountID:   acctIDs[costAcctCode],
			DebitPaise:  netRevenueOrCost,
			Description: "Purchase cost " + inv.InvoiceNumber,
		})
	}
	if inv.CGSTPaise > 0 {
		lines = append(lines, accounting.JournalLineInput{
			AccountID:   acctIDs[accounting.CodeInputCGST],
			DebitPaise:  inv.CGSTPaise,
			Description: "Input CGST " + inv.InvoiceNumber,
		})
	}
	if inv.SGSTPaise > 0 {
		lines = append(lines, accounting.JournalLineInput{
			AccountID:   acctIDs[accounting.CodeInputSGST],
			DebitPaise:  inv.SGSTPaise,
			Description: "Input SGST " + inv.InvoiceNumber,
		})
	}
	if inv.IGSTPaise > 0 {
		lines = append(lines, accounting.JournalLineInput{
			AccountID:   acctIDs[accounting.CodeInputIGST],
			DebitPaise:  inv.IGSTPaise,
			Description: "Input IGST " + inv.InvoiceNumber,
		})
	}
	lines = append(lines, accounting.JournalLineInput{
		AccountID:   settlementAcctID,
		PartyID:     settlementPartyID,
		CreditPaise: inv.TotalPaise,
		Description: "Purchase settlement " + inv.InvoiceNumber,
	})
	return lines, nil
}
