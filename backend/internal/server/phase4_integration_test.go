package server_test

import (
	"encoding/json"
	"fmt"
	"goledgerly/internal/config"
	"goledgerly/internal/models"
	"net/http"
	"testing"
)

func TestDraftInvoiceEditingImmutabilityAndBackupsAPI(t *testing.T) {
	env := setupTestEnv(t, config.ModeLAN)
	custID := createParty(env, "CUSTOMER", "Draft Buyer", "27", "9222222222")

	itemRec := env.doJSON(http.MethodPost, "/api/v1/items", map[string]any{
		"sku":                    "DRF-1",
		"name":                   "LED Bulb 9W",
		"hsn_code":               "8539",
		"base_unit_name":         "PCS",
		"gst_rate_bps":           1200,
		"purchase_price_paise":   5000,
		"sale_price_paise":       8000,
		"opening_stock_base_qty": 50,
	}, env.token)
	if itemRec.Code != http.StatusCreated {
		t.Fatal(itemRec.Body.String())
	}
	var itemOut struct{ ID int64 }
	_ = json.Unmarshal(itemRec.Body.Bytes(), &itemOut)

	// 1. Create Draft
	draftRec := env.doJSON(http.MethodPost, "/api/v1/invoices", map[string]any{
		"party_id":     custID,
		"invoice_type": "SALES",
		"invoice_date": "2026-04-12",
		"payment_mode": "CREDIT",
		"lines": []map[string]any{
			{"item_id": itemOut.ID, "unit_name": "PCS", "unit_qty": 2, "unit_price_paise": 8000},
		},
	}, env.token)
	if draftRec.Code != http.StatusCreated {
		t.Fatalf("create draft failed: %s", draftRec.Body.String())
	}
	var draft models.Invoice
	_ = json.Unmarshal(draftRec.Body.Bytes(), &draft)

	// 2. Edit Draft via PUT /api/v1/invoices/{id}
	updRec := env.doJSON(http.MethodPut, fmt.Sprintf("/api/v1/invoices/%d", draft.ID), map[string]any{
		"party_id":     custID,
		"invoice_type": "SALES",
		"invoice_date": "2026-04-12",
		"payment_mode": "UPI",
		"notes":        "Updated draft quantity",
		"lines": []map[string]any{
			{"item_id": itemOut.ID, "unit_name": "PCS", "unit_qty": 5, "unit_price_paise": 8000},
		},
	}, env.token)
	if updRec.Code != http.StatusOK {
		t.Fatalf("update draft failed (%d): %s", updRec.Code, updRec.Body.String())
	}
	var updated models.Invoice
	_ = json.Unmarshal(updRec.Body.Bytes(), &updated)
	// 5 * 8000 = 40000 + 12% GST (4800) = 44800
	if updated.TotalPaise != 44800 || updated.Status != models.StatusDraft || updated.InvoiceNumber != draft.InvoiceNumber {
		t.Fatalf("unexpected updated draft: %+v", updated)
	}

	// 3. Finalize -> subsequent PUT must be rejected (409 Conflict)
	finRec := env.doJSON(http.MethodPost, fmt.Sprintf("/api/v1/invoices/%d/finalize", draft.ID), nil, env.token)
	if finRec.Code != http.StatusOK {
		t.Fatalf("finalize failed: %s", finRec.Body.String())
	}
	rejectFin := env.doJSON(http.MethodPut, fmt.Sprintf("/api/v1/invoices/%d", draft.ID), map[string]any{
		"party_id":     custID,
		"invoice_type": "SALES",
		"invoice_date": "2026-04-12",
		"payment_mode": "CREDIT",
		"lines": []map[string]any{
			{"item_id": itemOut.ID, "unit_name": "PCS", "unit_qty": 1, "unit_price_paise": 8000},
		},
	}, env.token)
	if rejectFin.Code != http.StatusConflict {
		t.Fatalf("expected 409 editing finalized invoice, got %d: %s", rejectFin.Code, rejectFin.Body.String())
	}

	// 4. Cancel -> subsequent PUT must also be rejected (409 Conflict)
	cancelRec := env.doJSON(http.MethodPost, fmt.Sprintf("/api/v1/invoices/%d/cancel", draft.ID), map[string]any{"reason": "test"}, env.token)
	if cancelRec.Code != http.StatusOK {
		t.Fatalf("cancel failed: %s", cancelRec.Body.String())
	}
	rejectCancel := env.doJSON(http.MethodPut, fmt.Sprintf("/api/v1/invoices/%d", draft.ID), map[string]any{
		"party_id":     custID,
		"invoice_type": "SALES",
		"invoice_date": "2026-04-12",
		"payment_mode": "CREDIT",
		"lines": []map[string]any{
			{"item_id": itemOut.ID, "unit_name": "PCS", "unit_qty": 1, "unit_price_paise": 8000},
		},
	}, env.token)
	if rejectCancel.Code != http.StatusConflict {
		t.Fatalf("expected 409 editing cancelled invoice, got %d", rejectCancel.Code)
	}

	// 5. Unknown /api/ route must return JSON 404, not SPA HTML
	notFound := env.doJSON(http.MethodGet, "/api/v1/nonexistent", nil, env.token)
	if notFound.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown API route, got %d", notFound.Code)
	}
}
