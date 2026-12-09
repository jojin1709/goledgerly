package billing

import (
	"goledgerly/internal/models"
	"testing"
)

func TestGSTSlabsIntraAndInterState(t *testing.T) {
	tests := []struct {
		name      string
		rateBPS   models.BasisPoints
		taxable   models.Paise
		scope     SupplyScope
		wantCGST  models.Paise
		wantSGST  models.Paise
		wantIGST  models.Paise
		wantTotal models.Paise
	}{
		{"5% intra-state", 500, 10000, ScopeIntraState, 250, 250, 0, 10500},
		{"12% intra-state", 1200, 10000, ScopeIntraState, 600, 600, 0, 11200},
		{"18% intra-state", 1800, 10000, ScopeIntraState, 900, 900, 0, 11800},
		{"28% intra-state", 2800, 10000, ScopeIntraState, 1400, 1400, 0, 12800},
		{"5% inter-state", 500, 10000, ScopeInterState, 0, 0, 500, 10500},
		{"12% inter-state", 1200, 10000, ScopeInterState, 0, 0, 1200, 11200},
		{"18% inter-state", 1800, 10000, ScopeInterState, 0, 0, 1800, 11800},
		{"28% inter-state", 2800, 10000, ScopeInterState, 0, 0, 2800, 12800},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res, err := CalculateLine(LineInput{
				UnitQty:        1,
				UnitPricePaise: tc.taxable,
				GSTRateBPS:     tc.rateBPS,
			}, tc.scope)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if res.CGSTPaise != tc.wantCGST || res.SGSTPaise != tc.wantSGST || res.IGSTPaise != tc.wantIGST || res.LineTotalPaise != tc.wantTotal {
				t.Fatalf("got CGST=%d SGST=%d IGST=%d Total=%d; want CGST=%d SGST=%d IGST=%d Total=%d",
					res.CGSTPaise, res.SGSTPaise, res.IGSTPaise, res.LineTotalPaise,
					tc.wantCGST, tc.wantSGST, tc.wantIGST, tc.wantTotal)
			}
		})
	}
}

func TestZeroRatedAndExempt(t *testing.T) {
	for _, tr := range []TaxTreatment{TreatmentZeroRated, TreatmentExempt} {
		res, err := CalculateLine(LineInput{
			UnitQty:        5,
			UnitPricePaise: 2500,
			GSTRateBPS:     1800,
			Treatment:      tr,
		}, ScopeInterState)
		if err != nil {
			t.Fatalf("unexpected error for %s: %v", tr, err)
		}
		if res.TotalTaxPaise != 0 || res.LineTotalPaise != 12500 {
			t.Fatalf("%s expected 0 tax and 12500 total, got tax=%d total=%d", tr, res.TotalTaxPaise, res.LineTotalPaise)
		}
	}
}

func TestTaxInclusivePricing(t *testing.T) {
	// 118.00 INR inclusive at 18% -> taxable 100.00 INR (10000 paise), CGST 900, SGST 900.
	res, err := CalculateLine(LineInput{
		UnitQty:        1,
		UnitPricePaise: 11800,
		GSTRateBPS:     1800,
		IsTaxInclusive: true,
	}, ScopeIntraState)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.TaxablePaise != 10000 || res.CGSTPaise != 900 || res.SGSTPaise != 900 || res.LineTotalPaise != 11800 {
		t.Fatalf("unexpected inclusive result: %+v", res)
	}

	// Odd total tax case: 1000 paise inclusive at 18% -> taxable = round(1000*10000/11800) = 847, totalTax = 153.
	// CGST + SGST + Taxable must equal 1000 exactly.
	resOdd, err := CalculateLine(LineInput{
		UnitQty:        1,
		UnitPricePaise: 1000,
		GSTRateBPS:     1800,
		IsTaxInclusive: true,
	}, ScopeIntraState)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resOdd.TaxablePaise+resOdd.CGSTPaise+resOdd.SGSTPaise != 1000 {
		t.Fatalf("inclusive sum drift: %+v", resOdd)
	}
}

func TestFractionalPaiseAndRoundingBoundaries(t *testing.T) {
	// 50 paise at 18% inter-state: 50 * 1800 / 10000 = 9.00 paise
	// 25 paise at 18% inter-state: 25 * 1800 / 10000 = 4.50 paise -> rounds half-up to 5 paise
	// 24 paise at 18% inter-state: 24 * 1800 / 10000 = 4.32 paise -> rounds down to 4 paise
	rUp, err := CalculateLine(LineInput{UnitQty: 1, UnitPricePaise: 25, GSTRateBPS: 1800}, ScopeInterState)
	if err != nil {
		t.Fatal(err)
	}
	if rUp.IGSTPaise != 5 {
		t.Fatalf("expected half-up 4.50 -> 5 paise, got %d", rUp.IGSTPaise)
	}

	rDown, err := CalculateLine(LineInput{UnitQty: 1, UnitPricePaise: 24, GSTRateBPS: 1800}, ScopeInterState)
	if err != nil {
		t.Fatal(err)
	}
	if rDown.IGSTPaise != 4 {
		t.Fatalf("expected 4.32 -> 4 paise, got %d", rDown.IGSTPaise)
	}
}

func TestInvoiceLevelRoundingAndExtensibleClassification(t *testing.T) {
	// Same state (Maharashtra 27 -> 27), but ForceInterState=true (e.g., SEZ supply).
	inv, err := CalculateInvoice(InvoiceInput{
		Supply: SupplyContext{
			SupplierStateCode:  "27",
			PlaceOfSupplyState: "27",
			ForceInterState:    true,
		},
		Lines: []LineInput{
			{UnitQty: 1, UnitPricePaise: 10050, GSTRateBPS: 1800}, // 10050 + 1809 = 11859
		},
		RoundingPolicy: RoundingNearestRupee,
	}, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if inv.Scope != ScopeInterState {
		t.Fatalf("expected ScopeInterState for ForceInterState, got %s", inv.Scope)
	}
	if inv.IGSTPaise != 1809 || inv.RoundOffPaise != 41 || inv.TotalPaise != 11900 {
		t.Fatalf("unexpected invoice totals: %+v", inv)
	}
}
