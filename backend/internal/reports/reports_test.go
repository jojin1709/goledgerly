package reports_test

import (
	"context"
	"goledgerly/internal/accounting"
	"goledgerly/internal/billing"
	"goledgerly/internal/company"
	"goledgerly/internal/db"
	"goledgerly/internal/inventory"
	"goledgerly/internal/models"
	"goledgerly/internal/party"
	"goledgerly/internal/reports"
	"path/filepath"
	"testing"
	"time"
)

func TestReportsSuiteAndCompanyIsolation(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Open(ctx, db.Options{Path: filepath.Join(t.TempDir(), "reports.db")})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	compSvc := company.NewService(conn)
	if _, err := compSvc.EnsureDefaultCompany(ctx); err != nil {
		t.Fatal(err)
	}
	// Seed a second company to verify isolation.
	if _, err := conn.ExecContext(ctx, `INSERT INTO companies (id, name, state_code) VALUES (2, 'Other Co', '29')`); err != nil {
		t.Fatal(err)
	}

	acctSvc := accounting.NewService(conn)
	invSvc := inventory.NewService(conn)
	partySvc := party.NewService(conn, acctSvc)
	invoiceSvc := billing.NewInvoiceService(conn, invSvc, acctSvc)
	paySvc := billing.NewPaymentService(conn, acctSvc)
	repSvc := reports.NewService(conn)

	today := time.Now().Format("2006-01-02")

	// 1. Parties with opening balances
	cust, err := partySvc.Create(ctx, party.CreatePartyInput{
		CompanyID:           1,
		PartyType:           "CUSTOMER",
		Name:                "Metro Electricals",
		StateCode:           "27",
		OpeningBalancePaise: 10000,
		OpeningBalanceType:  "DR",
		OpeningDate:         "2026-04-01",
	})
	if err != nil {
		t.Fatal(err)
	}
	sup, err := partySvc.Create(ctx, party.CreatePartyInput{
		CompanyID:           1,
		PartyType:           "SUPPLIER",
		Name:                "Wire Corp",
		StateCode:           "24",
		OpeningBalancePaise: 20000,
		OpeningBalanceType:  "CR",
		OpeningDate:         "2026-04-01",
	})
	if err != nil {
		t.Fatal(err)
	}

	// 2. Items (1 low-stock, 1 healthy)
	item1, err := invSvc.CreateItem(ctx, inventory.CreateItemInput{
		CompanyID:           1,
		SKU:                 "CBL-1",
		Name:                "Copper Cable",
		HSNCode:             "8544",
		BaseUnitName:        "MTR",
		GSTRateBPS:          1800,
		PurchasePricePaise:  4000,
		SalePricePaise:      5000,
		ReorderLevelBaseQty: 5,
		OpeningStockBaseQty: 20,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = invSvc.CreateItem(ctx, inventory.CreateItemInput{
		CompanyID:           1,
		SKU:                 "SW-LOW",
		Name:                "Low Stock Switch",
		HSNCode:             "8536",
		BaseUnitName:        "PCS",
		GSTRateBPS:          1800,
		PurchasePricePaise:  1000,
		SalePricePaise:      1500,
		ReorderLevelBaseQty: 10,
		OpeningStockBaseQty: 3,
	})
	if err != nil {
		t.Fatal(err)
	}

	// 3. Finalized credit sale today (2 MTR @ 5000 = 10000 + 18% GST 1800 = 11800)
	saleCredit, err := invoiceSvc.CreateDraft(ctx, billing.CreateInvoiceRequest{
		CompanyID:   1,
		PartyID:     cust.ID,
		InvoiceType: "SALES",
		InvoiceDate: today,
		PaymentMode: "CREDIT",
		Lines: []billing.InvoiceLineRequest{
			{ItemID: item1.ID, UnitName: "MTR", UnitQty: 2, UnitPricePaise: 5000},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := invoiceSvc.Finalize(ctx, 1, saleCredit.ID, nil); err != nil {
		t.Fatal(err)
	}

	// 4. Finalized immediate UPI sale today (1 MTR @ 5000 = 5000 + 18% GST 900 = 5900)
	saleUPI, err := invoiceSvc.CreateDraft(ctx, billing.CreateInvoiceRequest{
		CompanyID:   1,
		PartyID:     cust.ID,
		InvoiceType: "SALES",
		InvoiceDate: today,
		PaymentMode: "UPI",
		Lines: []billing.InvoiceLineRequest{
			{ItemID: item1.ID, UnitName: "MTR", UnitQty: 1, UnitPricePaise: 5000},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := invoiceSvc.Finalize(ctx, 1, saleUPI.ID, nil); err != nil {
		t.Fatal(err)
	}

	// 5. Draft invoice today (must be excluded from sales & GST reports)
	if _, err := invoiceSvc.CreateDraft(ctx, billing.CreateInvoiceRequest{
		CompanyID:   1,
		PartyID:     cust.ID,
		InvoiceType: "SALES",
		InvoiceDate: today,
		PaymentMode: "CREDIT",
		Lines: []billing.InvoiceLineRequest{
			{ItemID: item1.ID, UnitName: "MTR", UnitQty: 1, UnitPricePaise: 5000},
		},
	}); err != nil {
		t.Fatal(err)
	}

	// 6. Cash receipt of 5000 paise today against saleCredit
	if _, err := paySvc.Create(ctx, billing.CreatePaymentRequest{
		CompanyID:   1,
		PartyID:     cust.ID,
		Direction:   "RECEIPT",
		PaymentDate: today,
		Mode:        "CASH",
		AmountPaise: 5000,
		Allocations: []billing.PaymentAllocationInput{
			{InvoiceID: saleCredit.ID, AllocatedPaise: 5000},
		},
	}); err != nil {
		t.Fatal(err)
	}

	// Verify Dashboard KPIs:
	// Today sales = 11800 + 5900 = 17700
	// Today Cash & UPI collections = 5900 (UPI sale) + 5000 (Cash receipt) = 10900
	// Customer receivable = 10000 (OB) + 11800 (credit sale) - 5000 (receipt) = 16800
	// Supplier payable = 20000 (OB)
	// Low stock count = 1
	dash, err := repSvc.GetDashboard(ctx, 1, today)
	if err != nil {
		t.Fatal(err)
	}
	if dash.TodaySalesPaise != 17700 ||
		dash.TodayCollectionsPaise != 10900 ||
		dash.TotalReceivablesPaise != 16800 ||
		dash.TotalPayablesPaise != 20000 ||
		dash.LowStockCount != 1 {
		t.Fatalf("unexpected dashboard summary: %+v", dash)
	}

	// Verify Company 2 isolation -> all zeros
	dash2, err := repSvc.GetDashboard(ctx, 2, today)
	if err != nil {
		t.Fatal(err)
	}
	if dash2.TodaySalesPaise != 0 || dash2.TotalReceivablesPaise != 0 || dash2.LowStockCount != 0 {
		t.Fatalf("company 2 leaked data: %+v", dash2)
	}

	// Verify GST Summary:
	// Taxable = 10000 + 5000 = 15000, CGST = 1350, SGST = 1350, TotalTax = 2700
	gst, err := repSvc.GetGSTSummary(ctx, 1, today, today)
	if err != nil {
		t.Fatal(err)
	}
	if gst.GSTR1.TotalTaxablePaise != 15000 ||
		gst.GSTR1.CGSTPaise != 1350 ||
		gst.GSTR1.SGSTPaise != 1350 ||
		gst.GSTR1.TotalTaxPaise != 2700 ||
		len(gst.GSTR1.HSNBreakdown) != 1 ||
		gst.GSTR1.HSNBreakdown[0].HSNCode != "8544" {
		t.Fatalf("unexpected GST summary: %+v", gst)
	}

	// Verify Party Statement:
	// Opening balance on today (2026-04-01 < today) = 10000 DR
	// Transactions today: +11800 DR, -5000 CR -> Closing = 16800 DR
	stmt, err := repSvc.GetPartyStatement(ctx, 1, cust.ID, today, today)
	if err != nil {
		t.Fatal(err)
	}
	if stmt.OpeningBalancePaise != 10000 || stmt.OpeningBalanceType != "DR" ||
		stmt.ClosingBalancePaise != 16800 || stmt.ClosingBalanceType != "DR" ||
		len(stmt.Transactions) != 2 {
		t.Fatalf("unexpected party statement: %+v", stmt)
	}
	if stmt.Transactions[0].RunningBalancePaise != 21800 || stmt.Transactions[1].RunningBalancePaise != 16800 {
		t.Fatalf("unexpected running balances: %+v", stmt.Transactions)
	}

	// Verify Party ownership isolation
	if _, err := repSvc.GetPartyStatement(ctx, 2, cust.ID, today, today); err == nil {
		t.Fatal("expected error accessing company 1 party from company 2")
	}
	_ = sup

	// Verify Stock Summary:
	// item1: 20 - 3 = 17 MTR @ 4000 = 68000
	// item2: 3 PCS @ 1000 = 3000 (low stock)
	// total = 71000
	stock, err := repSvc.GetStockSummary(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if stock.TotalItemCount != 2 || stock.LowStockItemCount != 1 || stock.TotalValuationPaise != 71000 {
		t.Fatalf("unexpected stock summary: %+v", stock)
	}
	_ = models.StatusFinalized
}
