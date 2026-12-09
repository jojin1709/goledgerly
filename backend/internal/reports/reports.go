package reports

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"goledgerly/internal/models"
	"strings"
	"time"
)

// DashboardSummary holds live KPIs for the active company.
type DashboardSummary struct {
	TodaySalesPaise       models.Paise `json:"today_sales_paise"`
	TodayCollectionsPaise models.Paise `json:"today_collections_paise"`
	TotalReceivablesPaise models.Paise `json:"total_receivables_paise"`
	TotalPayablesPaise    models.Paise `json:"total_payables_paise"`
	LowStockCount         int          `json:"low_stock_count"`
}

// HSNBreakdown summarizes taxable value and GST components by HSN code.
type HSNBreakdown struct {
	HSNCode       string       `json:"hsn_code"`
	TaxablePaise  models.Paise `json:"taxable_paise"`
	CGSTPaise     models.Paise `json:"cgst_paise"`
	SGSTPaise     models.Paise `json:"sgst_paise"`
	IGSTPaise     models.Paise `json:"igst_paise"`
	TotalTaxPaise models.Paise `json:"total_tax_paise"`
}

// GSTR1Summary holds outward supply totals and HSN-wise breakdown.
type GSTR1Summary struct {
	TotalTaxablePaise models.Paise   `json:"total_taxable_paise"`
	CGSTPaise         models.Paise   `json:"cgst_paise"`
	SGSTPaise         models.Paise   `json:"sgst_paise"`
	IGSTPaise         models.Paise   `json:"igst_paise"`
	TotalTaxPaise     models.Paise   `json:"total_tax_paise"`
	HSNBreakdown      []HSNBreakdown `json:"hsn_breakdown"`
}

// GSTR3BSummary holds outward taxable supply totals for GSTR-3B.
type GSTR3BSummary struct {
	OutwardTaxableSuppliesPaise models.Paise `json:"outward_taxable_supplies_paise"`
	CGSTPaise                   models.Paise `json:"cgst_paise"`
	SGSTPaise                   models.Paise `json:"sgst_paise"`
	IGSTPaise                   models.Paise `json:"igst_paise"`
	TotalTaxPaise               models.Paise `json:"total_tax_paise"`
}

// GSTSummaryReport combines GSTR-1 and GSTR-3B summaries for a date range.
type GSTSummaryReport struct {
	FromDate string        `json:"from_date"`
	ToDate   string        `json:"to_date"`
	GSTR1    GSTR1Summary  `json:"gstr1"`
	GSTR3B   GSTR3BSummary `json:"gstr3b"`
}

// PartyStatementLine represents one chronological ledger entry for a party.
type PartyStatementLine struct {
	Date                string       `json:"date"`
	ReferenceNumber     string       `json:"reference_number"`
	TransactionType     string       `json:"transaction_type"`
	Description         string       `json:"description"`
	DebitPaise          models.Paise `json:"debit_paise"`
	CreditPaise         models.Paise `json:"credit_paise"`
	RunningBalancePaise models.Paise `json:"running_balance_paise"`
	BalanceType         string       `json:"balance_type"`
}

// PartyStatementReport represents a customer/supplier ledger statement.
type PartyStatementReport struct {
	Party               models.Party         `json:"party"`
	FromDate            string               `json:"from_date"`
	ToDate              string               `json:"to_date"`
	OpeningBalancePaise models.Paise         `json:"opening_balance_paise"`
	OpeningBalanceType  string               `json:"opening_balance_type"`
	ClosingBalancePaise models.Paise         `json:"closing_balance_paise"`
	ClosingBalanceType  string               `json:"closing_balance_type"`
	Transactions        []PartyStatementLine `json:"transactions"`
}

// StockSummaryItem holds stock quantity and integer valuation for one item.
type StockSummaryItem struct {
	ItemID              int64          `json:"item_id"`
	ItemName            string         `json:"item_name"`
	SKU                 string         `json:"sku"`
	HSNCode             string         `json:"hsn_code"`
	CurrentStockQty     models.BaseQty `json:"current_stock_qty"`
	Unit                string         `json:"unit"`
	ReorderThreshold    models.BaseQty `json:"reorder_threshold"`
	UnitCostPaise       models.Paise   `json:"unit_cost_paise"`
	TotalValuationPaise models.Paise   `json:"total_valuation_paise"`
	LowStock            bool           `json:"low_stock"`
}

// StockSummaryReport aggregates inventory valuation across all company items.
type StockSummaryReport struct {
	TotalValuationPaise models.Paise       `json:"total_valuation_paise"`
	TotalItemCount      int                `json:"total_item_count"`
	LowStockItemCount   int                `json:"low_stock_item_count"`
	Items               []StockSummaryItem `json:"items"`
}

// Service computes accounting and inventory reports from SQLite.
type Service struct {
	conn *sql.DB
}

// NewService constructs a reports Service.
func NewService(conn *sql.DB) *Service {
	return &Service{conn: conn}
}

// ValidateDateRange validates YYYY-MM-DD from/to dates and ensures from <= to.
func ValidateDateRange(fromStr, toStr string) (string, string, error) {
	fromTrim := strings.TrimSpace(fromStr)
	toTrim := strings.TrimSpace(toStr)
	if fromTrim == "" || toTrim == "" {
		return "", "", errors.New("both 'from' and 'to' query dates (YYYY-MM-DD) are required")
	}
	fromT, err := time.Parse("2006-01-02", fromTrim)
	if err != nil {
		return "", "", fmt.Errorf("invalid 'from' date %q: expected YYYY-MM-DD", fromTrim)
	}
	toT, err := time.Parse("2006-01-02", toTrim)
	if err != nil {
		return "", "", fmt.Errorf("invalid 'to' date %q: expected YYYY-MM-DD", toTrim)
	}
	if fromT.After(toT) {
		return "", "", errors.New("'from' date cannot be after 'to' date")
	}
	return fromTrim, toTrim, nil
}

// GetDashboard returns live KPIs for companyID as of todayDate (YYYY-MM-DD).
func (s *Service) GetDashboard(ctx context.Context, companyID int64, todayDate string) (DashboardSummary, error) {
	if todayDate == "" {
		todayDate = time.Now().Format("2006-01-02")
	}
	var out DashboardSummary

	// 1. Today's finalized sales invoices.
	if err := s.conn.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(total_paise), 0)
		FROM invoices
		WHERE company_id = ? AND invoice_type = 'sale' AND status = 'finalized' AND invoice_date = ?`,
		companyID, todayDate,
	).Scan(&out.TodaySalesPaise); err != nil {
		return DashboardSummary{}, fmt.Errorf("query today sales: %w", err)
	}

	// 2. Today's Cash & UPI collections:
	//    - Cash/UPI receipts recorded in payments table
	//    - Plus immediate Cash/UPI finalized sales (which settle directly without a separate payments row)
	var paymentCollections, immediateSaleCollections models.Paise
	if err := s.conn.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(amount_paise), 0)
		FROM payments
		WHERE company_id = ? AND direction = 'receipt' AND mode IN ('cash', 'upi') AND payment_date = ?`,
		companyID, todayDate,
	).Scan(&paymentCollections); err != nil {
		return DashboardSummary{}, fmt.Errorf("query today payment collections: %w", err)
	}
	if err := s.conn.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(total_paise), 0)
		FROM invoices
		WHERE company_id = ? AND invoice_type = 'sale' AND status = 'finalized'
		  AND payment_mode IN ('cash', 'upi') AND invoice_date = ?`,
		companyID, todayDate,
	).Scan(&immediateSaleCollections); err != nil {
		return DashboardSummary{}, fmt.Errorf("query today immediate collections: %w", err)
	}
	out.TodayCollectionsPaise = paymentCollections + immediateSaleCollections

	// 3. Outstanding receivables and payables derived from posted party ledger lines.
	rows, err := s.conn.QueryContext(ctx, `
		SELECT p.id, COALESCE(SUM(jl.debit_paise - jl.credit_paise), 0) AS net_bal
		FROM parties p
		LEFT JOIN journal_lines jl ON jl.party_id = p.id
		LEFT JOIN journal_entries je ON je.id = jl.journal_entry_id AND je.is_posted = 1 AND je.company_id = p.company_id
		WHERE p.company_id = ? AND p.is_active = 1
		GROUP BY p.id`,
		companyID,
	)
	if err != nil {
		return DashboardSummary{}, fmt.Errorf("query party balances: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var pid int64
		var net models.Paise
		if err := rows.Scan(&pid, &net); err != nil {
			return DashboardSummary{}, err
		}
		if net > 0 {
			out.TotalReceivablesPaise += net
		} else if net < 0 {
			out.TotalPayablesPaise += -net
		}
	}
	if err := rows.Err(); err != nil {
		return DashboardSummary{}, err
	}

	// 4. Low-stock item count.
	if err := s.conn.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM items i
		WHERE i.company_id = ? AND i.is_active = 1
		  AND COALESCE((
		      SELECT SUM(sm.quantity_delta)
		      FROM stock_movements sm
		      WHERE sm.company_id = i.company_id AND sm.item_id = i.id
		  ), 0) <= i.reorder_level_base_qty`,
		companyID,
	).Scan(&out.LowStockCount); err != nil {
		return DashboardSummary{}, fmt.Errorf("query low stock count: %w", err)
	}

	return out, nil
}

// GetGSTSummary computes GSTR-1 and GSTR-3B outward supply summaries from
// finalized sales invoices in [fromDate, toDate].
func (s *Service) GetGSTSummary(ctx context.Context, companyID int64, fromDate, toDate string) (GSTSummaryReport, error) {
	from, to, err := ValidateDateRange(fromDate, toDate)
	if err != nil {
		return GSTSummaryReport{}, err
	}

	rep := GSTSummaryReport{
		FromDate: from,
		ToDate:   to,
		GSTR1: GSTR1Summary{
			HSNBreakdown: make([]HSNBreakdown, 0),
		},
	}

	if err := s.conn.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(taxable_paise), 0),
		       COALESCE(SUM(cgst_paise), 0),
		       COALESCE(SUM(sgst_paise), 0),
		       COALESCE(SUM(igst_paise), 0)
		FROM invoices
		WHERE company_id = ? AND invoice_type = 'sale' AND status = 'finalized'
		  AND invoice_date >= ? AND invoice_date <= ?`,
		companyID, from, to,
	).Scan(
		&rep.GSTR1.TotalTaxablePaise,
		&rep.GSTR1.CGSTPaise,
		&rep.GSTR1.SGSTPaise,
		&rep.GSTR1.IGSTPaise,
	); err != nil {
		return GSTSummaryReport{}, fmt.Errorf("query gst totals: %w", err)
	}
	rep.GSTR1.TotalTaxPaise = rep.GSTR1.CGSTPaise + rep.GSTR1.SGSTPaise + rep.GSTR1.IGSTPaise

	rows, err := s.conn.QueryContext(ctx, `
		SELECT CASE WHEN trim(ii.hsn_code) = '' THEN 'UNSPECIFIED' ELSE ii.hsn_code END AS hsn,
		       COALESCE(SUM(ii.taxable_paise), 0),
		       COALESCE(SUM(ii.cgst_paise), 0),
		       COALESCE(SUM(ii.sgst_paise), 0),
		       COALESCE(SUM(ii.igst_paise), 0)
		FROM invoice_items ii
		JOIN invoices inv ON inv.id = ii.invoice_id
		WHERE inv.company_id = ? AND inv.invoice_type = 'sale' AND inv.status = 'finalized'
		  AND inv.invoice_date >= ? AND inv.invoice_date <= ?
		GROUP BY hsn
		ORDER BY hsn ASC`,
		companyID, from, to,
	)
	if err != nil {
		return GSTSummaryReport{}, fmt.Errorf("query hsn breakdown: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var h HSNBreakdown
		if err := rows.Scan(&h.HSNCode, &h.TaxablePaise, &h.CGSTPaise, &h.SGSTPaise, &h.IGSTPaise); err != nil {
			return GSTSummaryReport{}, err
		}
		h.TotalTaxPaise = h.CGSTPaise + h.SGSTPaise + h.IGSTPaise
		rep.GSTR1.HSNBreakdown = append(rep.GSTR1.HSNBreakdown, h)
	}
	if err := rows.Err(); err != nil {
		return GSTSummaryReport{}, err
	}

	rep.GSTR3B = GSTR3BSummary{
		OutwardTaxableSuppliesPaise: rep.GSTR1.TotalTaxablePaise,
		CGSTPaise:                   rep.GSTR1.CGSTPaise,
		SGSTPaise:                   rep.GSTR1.SGSTPaise,
		IGSTPaise:                   rep.GSTR1.IGSTPaise,
		TotalTaxPaise:               rep.GSTR1.TotalTaxPaise,
	}

	return rep, nil
}

// GetPartyStatement returns a chronological ledger statement for partyID over [fromDate, toDate].
func (s *Service) GetPartyStatement(ctx context.Context, companyID, partyID int64, fromDate, toDate string) (PartyStatementReport, error) {
	if partyID <= 0 {
		return PartyStatementReport{}, errors.New("invalid party ID")
	}
	from, to, err := ValidateDateRange(fromDate, toDate)
	if err != nil {
		return PartyStatementReport{}, err
	}

	var p models.Party
	var pTypeStr, createdStr, updatedStr string
	var activeInt int
	err = s.conn.QueryRowContext(ctx, `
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
		return PartyStatementReport{}, err
	}
	p.PartyType = models.PartyType(pTypeStr)
	p.IsActive = activeInt == 1
	p.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdStr)
	p.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updatedStr)

	var openingNet models.Paise
	if err := s.conn.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(jl.debit_paise - jl.credit_paise), 0)
		FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.journal_entry_id
		WHERE je.company_id = ? AND je.is_posted = 1 AND jl.party_id = ? AND je.entry_date < ?`,
		companyID, partyID, from,
	).Scan(&openingNet); err != nil {
		return PartyStatementReport{}, fmt.Errorf("query opening balance: %w", err)
	}

	rows, err := s.conn.QueryContext(ctx, `
		SELECT je.entry_date, je.entry_number, je.reference_type,
		       CASE WHEN trim(jl.description) <> '' THEN jl.description ELSE je.narration END AS descr,
		       jl.debit_paise, jl.credit_paise
		FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.journal_entry_id
		WHERE je.company_id = ? AND je.is_posted = 1 AND jl.party_id = ?
		  AND je.entry_date >= ? AND je.entry_date <= ?
		ORDER BY je.entry_date ASC, je.id ASC, jl.id ASC`,
		companyID, partyID, from, to,
	)
	if err != nil {
		return PartyStatementReport{}, fmt.Errorf("query party statement lines: %w", err)
	}
	defer rows.Close()

	running := openingNet
	txns := make([]PartyStatementLine, 0)
	for rows.Next() {
		var line PartyStatementLine
		if err := rows.Scan(
			&line.Date, &line.ReferenceNumber, &line.TransactionType,
			&line.Description, &line.DebitPaise, &line.CreditPaise,
		); err != nil {
			return PartyStatementReport{}, err
		}
		running += line.DebitPaise - line.CreditPaise
		line.RunningBalancePaise = absPaise(running)
		line.BalanceType = balType(running)
		txns = append(txns, line)
	}
	if err := rows.Err(); err != nil {
		return PartyStatementReport{}, err
	}

	return PartyStatementReport{
		Party:               p,
		FromDate:            from,
		ToDate:              to,
		OpeningBalancePaise: absPaise(openingNet),
		OpeningBalanceType:  balType(openingNet),
		ClosingBalancePaise: absPaise(running),
		ClosingBalanceType:  balType(running),
		Transactions:        txns,
	}, nil
}

// GetStockSummary returns current stock quantities and integer valuations across
// all active items for companyID.
//
// Valuation follows the existing historical cost ledger in stock_movements:
// unit cost is derived as the integer weighted inbound cost across positive
// stock movements (falling back to items.purchase_price_paise when no positive
// movements carry a cost), and total valuation = current_stock_qty * unit_cost_paise.
func (s *Service) GetStockSummary(ctx context.Context, companyID int64) (StockSummaryReport, error) {
	rows, err := s.conn.QueryContext(ctx, `
		SELECT i.id, i.name, i.sku, i.hsn_code, i.base_unit_name,
		       i.reorder_level_base_qty, i.purchase_price_paise,
		       COALESCE((
		           SELECT SUM(sm.quantity_delta)
		           FROM stock_movements sm
		           WHERE sm.company_id = i.company_id AND sm.item_id = i.id
		       ), 0) AS current_qty,
		       COALESCE((
		           SELECT SUM(sm.quantity_delta * sm.unit_cost_paise)
		           FROM stock_movements sm
		           WHERE sm.company_id = i.company_id AND sm.item_id = i.id
		             AND sm.quantity_delta > 0 AND sm.unit_cost_paise > 0
		       ), 0) AS inbound_cost_sum,
		       COALESCE((
		           SELECT SUM(sm.quantity_delta)
		           FROM stock_movements sm
		           WHERE sm.company_id = i.company_id AND sm.item_id = i.id
		             AND sm.quantity_delta > 0 AND sm.unit_cost_paise > 0
		       ), 0) AS inbound_qty_sum
		FROM items i
		WHERE i.company_id = ? AND i.is_active = 1
		ORDER BY i.name ASC, i.id ASC`,
		companyID,
	)
	if err != nil {
		return StockSummaryReport{}, fmt.Errorf("query stock summary: %w", err)
	}
	defer rows.Close()

	rep := StockSummaryReport{
		Items: make([]StockSummaryItem, 0),
	}

	for rows.Next() {
		var it StockSummaryItem
		var purchasePrice, inboundCostSum, inboundQtySum int64
		if err := rows.Scan(
			&it.ItemID, &it.ItemName, &it.SKU, &it.HSNCode, &it.Unit,
			&it.ReorderThreshold, &purchasePrice, &it.CurrentStockQty,
			&inboundCostSum, &inboundQtySum,
		); err != nil {
			return StockSummaryReport{}, err
		}

		unitCost := purchasePrice
		if inboundQtySum > 0 {
			unitCost = inboundCostSum / inboundQtySum
		}
		it.UnitCostPaise = unitCost
		if it.CurrentStockQty > 0 {
			it.TotalValuationPaise = it.CurrentStockQty * unitCost
		}
		it.LowStock = it.CurrentStockQty <= it.ReorderThreshold

		rep.TotalItemCount++
		if it.LowStock {
			rep.LowStockItemCount++
		}
		rep.TotalValuationPaise += it.TotalValuationPaise
		rep.Items = append(rep.Items, it)
	}
	return rep, rows.Err()
}

func balType(net models.Paise) string {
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
