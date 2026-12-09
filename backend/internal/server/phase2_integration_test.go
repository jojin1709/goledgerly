package server_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"goledgerly/internal/auth"
	"goledgerly/internal/company"
	"goledgerly/internal/config"
	"goledgerly/internal/db"
	"goledgerly/internal/models"
	"goledgerly/internal/server"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type testEnv struct {
	t       *testing.T
	conn    *sql.DB
	handler http.Handler
	authSvc *auth.Service
	token   string
}

func setupTestEnv(t *testing.T, mode config.ServerMode) *testEnv {
	t.Helper()
	ctx := context.Background()
	conn, err := db.Open(ctx, db.Options{Path: filepath.Join(t.TempDir(), "phase2.db")})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	cfg := config.DefaultConfig()
	cfg.Mode = mode
	cfg.AuthSecret = "test-phase2-secret-key-123456"
	cfg.AllowedOrigins = []string{"http://localhost:5173"}

	t.Setenv("GOLEDGERLY_ADMIN_PASSWORD", "AdminPass#2026")

	h, authSvc, err := server.BuildRouter(ctx, conn, cfg, nil)
	if err != nil {
		t.Fatalf("BuildRouter: %v", err)
	}

	env := &testEnv{t: t, conn: conn, handler: h, authSvc: authSvc}
	if mode == config.ModeLAN {
		loginRes, err := authSvc.Login(ctx, 1, "admin", "AdminPass#2026")
		if err != nil {
			t.Fatalf("admin login: %v", err)
		}
		env.token = loginRes.Token
	}
	return env
}

func (e *testEnv) doJSON(method, path string, body any, tok string) *httptest.ResponseRecorder {
	e.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			e.t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

func TestCompanyAndIdempotentCOASeeding(t *testing.T) {
	env := setupTestEnv(t, config.ModeLocal)

	// Verify 17 default accounts exist.
	var acctCount int
	if err := env.conn.QueryRow(`SELECT COUNT(*) FROM accounts WHERE company_id = 1`).Scan(&acctCount); err != nil {
		t.Fatal(err)
	}
	if acctCount != 17 {
		t.Fatalf("expected 17 seeded accounts, got %d", acctCount)
	}

	// Customize one account name and re-run PUT /api/v1/company; verify no duplication or overwrite.
	if _, err := env.conn.Exec(`UPDATE accounts SET name = 'Main Petty Cash' WHERE company_id = 1 AND code = '1010'`); err != nil {
		t.Fatal(err)
	}

	rec := env.doJSON(http.MethodPut, "/api/v1/company", map[string]any{
		"name":                       "Shree Ganesh Electricals",
		"gstin":                      "27AABCS1429B1Z5",
		"state_code":                 "27",
		"address":                    "Lohar Chawl, Mumbai",
		"phone":                      "9876543210",
		"invoice_prefix":             "SGE-",
		"default_invoice_terms":      "Subject to Mumbai jurisdiction",
		"bank_account_details":       "HDFC Bank A/C 123456",
		"upi_id":                     "sge@hdfcbank",
		"allow_negative_stock":       false,
		"purchase_accounting_policy": "inventory",
	}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /company failed (%d): %s", rec.Code, rec.Body.String())
	}

	// Invalid GSTIN state mismatch must fail.
	badRec := env.doJSON(http.MethodPut, "/api/v1/company", map[string]any{
		"name":       "Shree Ganesh Electricals",
		"gstin":      "29AABCS1429B1Z5",
		"state_code": "27",
	}, "")
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for GSTIN state mismatch, got %d", badRec.Code)
	}

	var acctCountAfter int
	var customName string
	_ = env.conn.QueryRow(`SELECT COUNT(*) FROM accounts WHERE company_id = 1`).Scan(&acctCountAfter)
	_ = env.conn.QueryRow(`SELECT name FROM accounts WHERE company_id = 1 AND code = '1010'`).Scan(&customName)
	if acctCountAfter != 17 || customName != "Main Petty Cash" {
		t.Fatalf("COA seeding violated idempotency: count=%d name=%q", acctCountAfter, customName)
	}
}

func TestPartiesAndOpeningBalances(t *testing.T) {
	env := setupTestEnv(t, config.ModeLocal)

	// Customer with DR opening balance 25,000 paise
	custRec := env.doJSON(http.MethodPost, "/api/v1/parties", map[string]any{
		"party_type":            "CUSTOMER",
		"name":                  "Aarti Traders",
		"gstin":                 "27AAACA1234A1Z5",
		"state_code":            "27",
		"phone":                 "+91 98200-11223",
		"opening_balance_paise": 25000,
		"opening_balance_type":  "DR",
		"opening_date":          "2026-04-01",
	}, "")
	if custRec.Code != http.StatusCreated {
		t.Fatalf("create customer failed (%d): %s", custRec.Code, custRec.Body.String())
	}
	var custResp struct {
		ID               int64  `json:"id"`
		Phone            string `json:"phone"`
		OutstandingPaise int64  `json:"outstanding_paise"`
		BalanceType      string `json:"balance_type"`
	}
	_ = json.Unmarshal(custRec.Body.Bytes(), &custResp)
	if custResp.Phone != "9820011223" || custResp.OutstandingPaise != 25000 || custResp.BalanceType != "DR" {
		t.Fatalf("unexpected customer response: %+v", custResp)
	}

	// Supplier with CR opening balance 40,000 paise (inter-state Gujarat 24)
	supRec := env.doJSON(http.MethodPost, "/api/v1/parties", map[string]any{
		"party_type":            "SUPPLIER",
		"name":                  "Polycab Distributors",
		"gstin":                 "24AAACP1234A1Z5",
		"state_code":            "24",
		"phone":                 "9825012345",
		"opening_balance_paise": 40000,
		"opening_balance_type":  "CR",
		"opening_date":          "2026-04-01",
	}, "")
	if supRec.Code != http.StatusCreated {
		t.Fatalf("create supplier failed (%d): %s", supRec.Code, supRec.Body.String())
	}

	// BOTH party
	bothRec := env.doJSON(http.MethodPost, "/api/v1/parties", map[string]any{
		"party_type": "BOTH",
		"name":       "Universal Hardware",
		"state_code": "27",
		"phone":      "9811122233",
	}, "")
	if bothRec.Code != http.StatusCreated {
		t.Fatalf("create BOTH party failed (%d): %s", bothRec.Code, bothRec.Body.String())
	}

	// Search by normalized phone
	searchRec := env.doJSON(http.MethodGet, "/api/v1/parties?q=9820011223", nil, "")
	if searchRec.Code != http.StatusOK {
		t.Fatalf("search parties failed: %d", searchRec.Code)
	}
}

func TestFullSalesPurchasePaymentAndCancellationLifecycle(t *testing.T) {
	env := setupTestEnv(t, config.ModeLocal)

	// 1. Create intra-state customer (27) and inter-state customer (29) and supplier (24)
	cIntra := createParty(env, "CUSTOMER", "Mumbai Builders", "27", "9000000001")
	cInter := createParty(env, "CUSTOMER", "Bangalore Infra", "29", "9000000002")
	sup := createParty(env, "SUPPLIER", "Havells Depot", "24", "9000000003")

	// 2. Create item: 1 Box = 12 Pieces, opening stock 24 Pieces, GST 18%
	itemRec := env.doJSON(http.MethodPost, "/api/v1/items", map[string]any{
		"sku":                    "MCB-16A",
		"barcode":                "8901234567890",
		"name":                   "MCB 16A Single Pole",
		"category":               "Switchgear",
		"hsn_code":               "8536",
		"base_unit_name":         "PCS",
		"alt_unit_name":          "BOX",
		"conversion_factor":      12,
		"purchase_price_paise":   10000,
		"sale_price_paise":       15000,
		"mrp_paise":              18000,
		"gst_rate_bps":           1800,
		"reorder_level_base_qty": 10,
		"opening_stock_base_qty": 24,
	}, "")
	if itemRec.Code != http.StatusCreated {
		t.Fatalf("create item failed (%d): %s", itemRec.Code, itemRec.Body.String())
	}
	var itemResp struct {
		ID    int64 `json:"id"`
		Stock struct {
			BaseQty       int64 `json:"base_qty"`
			AltWholeUnits int64 `json:"alt_whole_units"`
		} `json:"stock"`
	}
	_ = json.Unmarshal(itemRec.Body.Bytes(), &itemResp)
	if itemResp.Stock.BaseQty != 24 || itemResp.Stock.AltWholeUnits != 2 {
		t.Fatalf("unexpected initial stock: %+v", itemResp.Stock)
	}

	// Manual stock adjustment: +1 BOX (+12 PCS) -> 36 PCS
	adjRec := env.doJSON(http.MethodPost, fmt.Sprintf("/api/v1/items/%d/adjust-stock", itemResp.ID), map[string]any{
		"adjustment_type": "IN",
		"unit_name":       "BOX",
		"quantity":        1,
		"reason":          "Found extra box in rack",
		"timestamp":       time.Now().UTC().Format(time.RFC3339),
	}, "")
	if adjRec.Code != http.StatusOK {
		t.Fatalf("adjust stock failed (%d): %s", adjRec.Code, adjRec.Body.String())
	}
	_ = json.Unmarshal(adjRec.Body.Bytes(), &itemResp)
	if itemResp.Stock.BaseQty != 36 {
		t.Fatalf("expected 36 PCS after +1 BOX adjustment, got %d", itemResp.Stock.BaseQty)
	}

	// 3. Intra-state Sales Invoice (1 BOX = 12 PCS at 180000 paise/BOX, 18% GST -> CGST 16200 + SGST 16200, Total 212400)
	saleIntra := createAndFinalizeInvoice(env, "SALES", cIntra, "27", "CREDIT", itemResp.ID, "BOX", 1, 180000)
	if saleIntra.CGSTPaise != 16200 || saleIntra.SGSTPaise != 16200 || saleIntra.IGSTPaise != 0 || saleIntra.TotalPaise != 212400 {
		t.Fatalf("unexpected intra-state GST: %+v", saleIntra)
	}

	// Stock should now be 36 - 12 = 24 PCS
	assertItemStock(env, itemResp.ID, 24)

	// 4. Inter-state Sales Invoice (5 PCS at 15000 paise/PCS = 75000 + 18% IGST 13500 = 88500)
	saleInter := createAndFinalizeInvoice(env, "SALES", cInter, "29", "CREDIT", itemResp.ID, "PCS", 5, 15000)
	if saleInter.IGSTPaise != 13500 || saleInter.CGSTPaise != 0 || saleInter.TotalPaise != 88500 {
		t.Fatalf("unexpected inter-state GST: %+v", saleInter)
	}
	assertItemStock(env, itemResp.ID, 19)

	// 5. Partial and Full Payment on intra-state invoice (212400 total)
	pay1 := env.doJSON(http.MethodPost, "/api/v1/payments", map[string]any{
		"party_id":     cIntra,
		"direction":    "RECEIPT",
		"payment_date": "2026-04-05",
		"mode":         "UPI",
		"amount_paise": 100000,
		"reference_no": "UPI-111",
		"allocations":  []map[string]any{{"invoice_id": saleIntra.ID, "allocated_paise": 100000}},
	}, "")
	if pay1.Code != http.StatusCreated {
		t.Fatalf("partial payment failed (%d): %s", pay1.Code, pay1.Body.String())
	}
	assertInvoicePaymentStatus(env, saleIntra.ID, "partially_paid", 100000)

	pay2 := env.doJSON(http.MethodPost, "/api/v1/payments", map[string]any{
		"party_id":     cIntra,
		"direction":    "RECEIPT",
		"payment_date": "2026-04-06",
		"mode":         "BANK_TRANSFER",
		"amount_paise": 112400,
		"reference_no": "NEFT-222",
		"allocations":  []map[string]any{{"invoice_id": saleIntra.ID, "allocated_paise": 112400}},
	}, "")
	if pay2.Code != http.StatusCreated {
		t.Fatalf("full payment failed (%d): %s", pay2.Code, pay2.Body.String())
	}
	assertInvoicePaymentStatus(env, saleIntra.ID, "paid", 212400)

	// 6. Purchase Bill (1 BOX = 12 PCS at 120000 paise/BOX, inter-state 24 -> IGST 21600, Total 141600)
	pur := createAndFinalizeInvoice(env, "PURCHASE", sup, "24", "CREDIT", itemResp.ID, "BOX", 1, 120000)
	if pur.IGSTPaise != 21600 || pur.TotalPaise != 141600 {
		t.Fatalf("unexpected purchase GST: %+v", pur)
	}
	// Stock should increase 19 + 12 = 31 PCS
	assertItemStock(env, itemResp.ID, 31)

	// Verify Input IGST account (1330) has debit balance 21600
	var inputIGSTBal int64
	_ = env.conn.QueryRow(`
		SELECT COALESCE(SUM(jl.debit_paise - jl.credit_paise), 0)
		FROM journal_lines jl
		JOIN accounts a ON a.id = jl.account_id
		WHERE a.company_id = 1 AND a.code = ?`, company.CodeInputIGST).Scan(&inputIGSTBal)
	if inputIGSTBal != 21600 {
		t.Fatalf("expected Input IGST 21600, got %d", inputIGSTBal)
	}

	// 7. Cancel inter-state sales invoice & verify idempotency (no double reversal)
	cancel1 := env.doJSON(http.MethodPost, fmt.Sprintf("/api/v1/invoices/%d/cancel", saleInter.ID), map[string]any{
		"reason": "Order cancelled by customer",
	}, "")
	if cancel1.Code != http.StatusOK {
		t.Fatalf("cancel failed (%d): %s", cancel1.Code, cancel1.Body.String())
	}
	// Stock should revert 31 + 5 = 36 PCS
	assertItemStock(env, itemResp.ID, 36)

	// Duplicate cancellation must be idempotent (stock remains 36, no second reversal entry)
	cancel2 := env.doJSON(http.MethodPost, fmt.Sprintf("/api/v1/invoices/%d/cancel", saleInter.ID), map[string]any{
		"reason": "Retry cancel",
	}, "")
	if cancel2.Code != http.StatusOK {
		t.Fatalf("duplicate cancel failed (%d): %s", cancel2.Code, cancel2.Body.String())
	}
	assertItemStock(env, itemResp.ID, 36)

	var revCount int
	_ = env.conn.QueryRow(`SELECT COUNT(*) FROM journal_entries WHERE reversed_entry_id = ?`, *saleInter.JournalEntryID).Scan(&revCount)
	if revCount != 1 {
		t.Fatalf("expected exactly 1 reversal journal entry, got %d", revCount)
	}

	// 8. Verify every posted journal entry balances (Total Debits == Total Credits)
	var unbalancedCount int
	_ = env.conn.QueryRow(`
		SELECT COUNT(*) FROM (
			SELECT journal_entry_id, SUM(debit_paise) AS d, SUM(credit_paise) AS c
			FROM journal_lines GROUP BY journal_entry_id HAVING d <> c
		)`).Scan(&unbalancedCount)
	if unbalancedCount != 0 {
		t.Fatalf("found %d unbalanced journal entries", unbalancedCount)
	}
}

func TestConcurrencyUniqueNumberingAndStockRollback(t *testing.T) {
	env := setupTestEnv(t, config.ModeLocal)
	custID := createParty(env, "CUSTOMER", "Concurrent Buyer", "27", "9111111111")

	itemRec := env.doJSON(http.MethodPost, "/api/v1/items", map[string]any{
		"sku":                    "WIRE-1MM",
		"name":                   "Copper Wire 1mm",
		"base_unit_name":         "MTR",
		"gst_rate_bps":           1800,
		"sale_price_paise":       2000,
		"opening_stock_base_qty": 10,
	}, "")
	if itemRec.Code != http.StatusCreated {
		t.Fatal(itemRec.Body.String())
	}
	var itemResp struct{ ID int64 }
	_ = json.Unmarshal(itemRec.Body.Bytes(), &itemResp)

	// Simultaneous invoice creations -> all must succeed with unique invoice numbers.
	const n = 10
	var wg sync.WaitGroup
	nums := make(chan string, n)
	ids := make(chan int64, n)

	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := env.doJSON(http.MethodPost, "/api/v1/invoices", map[string]any{
				"party_id":     custID,
				"invoice_type": "SALES",
				"invoice_date": "2026-04-10",
				"payment_mode": "CREDIT",
				"lines": []map[string]any{
					{"item_id": itemResp.ID, "unit_name": "MTR", "unit_qty": 6, "unit_price_paise": 2000},
				},
			}, "")
			if rec.Code == http.StatusCreated {
				var out models.Invoice
				_ = json.Unmarshal(rec.Body.Bytes(), &out)
				nums <- out.InvoiceNumber
				ids <- out.ID
			}
		}()
	}
	wg.Wait()
	close(nums)
	close(ids)

	seen := make(map[string]bool)
	var invIDs []int64
	for num := range nums {
		if seen[num] {
			t.Fatalf("duplicate invoice number generated: %s", num)
		}
		seen[num] = true
	}
	if len(seen) != n {
		t.Fatalf("expected %d unique invoice numbers, got %d", n, len(seen))
	}
	for id := range ids {
		invIDs = append(invIDs, id)
	}

	// Concurrent finalization of two 6-MTR invoices when stock is 10 MTR:
	// Only 1 can succeed; the other must roll back cleanly leaving stock at 4 MTR.
	var finWG sync.WaitGroup
	var mu sync.Mutex
	successes := 0
	for i := 0; i < 2; i++ {
		finWG.Add(1)
		go func(invID int64) {
			defer finWG.Done()
			rec := env.doJSON(http.MethodPost, fmt.Sprintf("/api/v1/invoices/%d/finalize", invID), nil, "")
			if rec.Code == http.StatusOK {
				mu.Lock()
				successes++
				mu.Unlock()
			}
		}(invIDs[i])
	}
	finWG.Wait()

	if successes != 1 {
		t.Fatalf("expected exactly 1 finalization to succeed, got %d", successes)
	}
	assertItemStock(env, itemResp.ID, 4)
}

func TestSecurityLANAuthRBACAndNoPasswordLeak(t *testing.T) {
	env := setupTestEnv(t, config.ModeLAN)

	// Unauthenticated request in LAN mode -> 401
	unauth := env.doJSON(http.MethodGet, "/api/v1/parties", nil, "")
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated in LAN mode, got %d", unauth.Code)
	}

	// Invalid token -> 401
	badTok := env.doJSON(http.MethodGet, "/api/v1/parties", nil, "invalid.token.here")
	if badTok.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for invalid token, got %d", badTok.Code)
	}

	// Login response must never expose password_hash
	loginRec := env.doJSON(http.MethodPost, "/api/v1/auth/login", map[string]any{
		"username": "admin",
		"password": "AdminPass#2026",
	}, "")
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login failed (%d): %s", loginRec.Code, loginRec.Body.String())
	}
	if strings.Contains(loginRec.Body.String(), "password_hash") || strings.Contains(loginRec.Body.String(), "AdminPass#2026") {
		t.Fatal("login response leaked password or hash")
	}

	// Create cashier user and verify RBAC blocks PUT /api/v1/company (admin-only) -> 403
	_, err := env.authSvc.CreateUser(context.Background(), 1, "counter1", "Counter Staff", "Cashier#2026", models.RoleCashier)
	if err != nil {
		t.Fatal(err)
	}
	cashierLogin, err := env.authSvc.Login(context.Background(), 1, "counter1", "Cashier#2026")
	if err != nil {
		t.Fatal(err)
	}

	forbidden := env.doJSON(http.MethodPut, "/api/v1/company", map[string]any{
		"name":       "Hijacked Name",
		"state_code": "27",
	}, cashierLogin.Token)
	if forbidden.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cashier updating company, got %d", forbidden.Code)
	}
}

func createParty(env *testEnv, pType, name, state, phone string) int64 {
	rec := env.doJSON(http.MethodPost, "/api/v1/parties", map[string]any{
		"party_type": pType,
		"name":       name,
		"state_code": state,
		"phone":      phone,
	}, env.token)
	if rec.Code != http.StatusCreated {
		env.t.Fatalf("createParty(%s) failed (%d): %s", name, rec.Code, rec.Body.String())
	}
	var out struct{ ID int64 }
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out.ID
}

func createAndFinalizeInvoice(env *testEnv, invType string, partyID int64, posState, payMode string, itemID int64, unit string, qty, price int64) models.Invoice {
	rec := env.doJSON(http.MethodPost, "/api/v1/invoices", map[string]any{
		"party_id":              partyID,
		"invoice_type":          invType,
		"invoice_date":          "2026-04-04",
		"place_of_supply_state": posState,
		"payment_mode":          payMode,
		"lines": []map[string]any{
			{"item_id": itemID, "unit_name": unit, "unit_qty": qty, "unit_price_paise": price},
		},
	}, env.token)
	if rec.Code != http.StatusCreated {
		env.t.Fatalf("create invoice failed (%d): %s", rec.Code, rec.Body.String())
	}
	var draft models.Invoice
	_ = json.Unmarshal(rec.Body.Bytes(), &draft)

	fin := env.doJSON(http.MethodPost, fmt.Sprintf("/api/v1/invoices/%d/finalize", draft.ID), nil, env.token)
	if fin.Code != http.StatusOK {
		env.t.Fatalf("finalize invoice failed (%d): %s", fin.Code, fin.Body.String())
	}
	var finalized models.Invoice
	_ = json.Unmarshal(fin.Body.Bytes(), &finalized)
	return finalized
}

func assertItemStock(env *testEnv, itemID, expectedBase int64) {
	env.t.Helper()
	rec := env.doJSON(http.MethodGet, fmt.Sprintf("/api/v1/items/%d", itemID), nil, env.token)
	if rec.Code != http.StatusOK {
		env.t.Fatalf("get item failed: %d", rec.Code)
	}
	var out struct {
		Stock struct {
			BaseQty int64 `json:"base_qty"`
		} `json:"stock"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if out.Stock.BaseQty != expectedBase {
		env.t.Fatalf("item %d stock: got %d, want %d", itemID, out.Stock.BaseQty, expectedBase)
	}
}

func assertInvoicePaymentStatus(env *testEnv, invoiceID int64, wantStatus string, wantPaid int64) {
	env.t.Helper()
	rec := env.doJSON(http.MethodGet, fmt.Sprintf("/api/v1/invoices/%d", invoiceID), nil, env.token)
	if rec.Code != http.StatusOK {
		env.t.Fatalf("get invoice failed: %d", rec.Code)
	}
	var inv models.Invoice
	_ = json.Unmarshal(rec.Body.Bytes(), &inv)
	if inv.PaymentStatus != wantStatus || inv.PaidPaise != wantPaid {
		env.t.Fatalf("invoice %d payment: got status=%q paid=%d; want status=%q paid=%d",
			invoiceID, inv.PaymentStatus, inv.PaidPaise, wantStatus, wantPaid)
	}
}
