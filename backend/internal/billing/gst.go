package billing

import (
	"errors"
	"fmt"
	"goledgerly/internal/models"
)

// Indian GST State/UT Codes (2-digit codes per GSTN specification).
var validGSTStateCodes = map[string]string{
	"01": "Jammu and Kashmir",
	"02": "Himachal Pradesh",
	"03": "Punjab",
	"04": "Chandigarh",
	"05": "Uttarakhand",
	"06": "Haryana",
	"07": "Delhi",
	"08": "Rajasthan",
	"09": "Uttar Pradesh",
	"10": "Bihar",
	"11": "Sikkim",
	"12": "Arunachal Pradesh",
	"13": "Nagaland",
	"14": "Manipur",
	"15": "Mizoram",
	"16": "Tripura",
	"17": "Meghalaya",
	"18": "Assam",
	"19": "West Bengal",
	"20": "Jharkhand",
	"21": "Odisha",
	"22": "Chhattisgarh",
	"23": "Madhya Pradesh",
	"24": "Gujarat",
	"26": "Dadra and Nagar Haveli and Daman and Diu",
	"27": "Maharashtra",
	"29": "Karnataka",
	"30": "Goa",
	"31": "Lakshadweep",
	"32": "Kerala",
	"33": "Tamil Nadu",
	"34": "Puducherry",
	"35": "Andaman and Nicobar Islands",
	"36": "Telangana",
	"37": "Andhra Pradesh",
	"38": "Ladakh",
	"97": "Other Territory",
}

// ValidateStateCode verifies a 2-digit Indian GST state or UT code.
func ValidateStateCode(code string) error {
	if _, ok := validGSTStateCodes[code]; !ok {
		return fmt.Errorf("invalid Indian GST state code %q", code)
	}
	return nil
}

// TaxTreatment represents the GST classification of a supply.
// Kept extensible beyond simple state-code comparison (e.g., SEZ, Export, Exempt).
type TaxTreatment string

const (
	TreatmentTaxable   TaxTreatment = "taxable"
	TreatmentZeroRated TaxTreatment = "zero_rated"
	TreatmentExempt    TaxTreatment = "exempt"
)

// SupplyScope represents whether GST splits into CGST+SGST or IGST.
type SupplyScope string

const (
	ScopeIntraState SupplyScope = "intra_state"
	ScopeInterState SupplyScope = "inter_state"
)

// SupplyContext captures all inputs needed to classify a supply's place of supply
// and tax scope without assuming state-code equality is the only rule.
type SupplyContext struct {
	SupplierStateCode  string
	PlaceOfSupplyState string
	Treatment          TaxTreatment
	// ForceInterState handles special statutory cases such as SEZ supplies,
	// exports, or supplies to/from diplomatic missions regardless of state code.
	ForceInterState bool
}

// SupplyClassifier determines SupplyScope from a SupplyContext.
// Custom compliance rules can implement this interface in future phases.
type SupplyClassifier interface {
	Classify(ctx SupplyContext) (SupplyScope, error)
}

// DefaultSupplyClassifier implements standard Indian GST place-of-supply rules.
type DefaultSupplyClassifier struct{}

// Classify validates state codes and returns IntraState or InterState scope.
func (DefaultSupplyClassifier) Classify(ctx SupplyContext) (SupplyScope, error) {
	if err := ValidateStateCode(ctx.SupplierStateCode); err != nil {
		return "", fmt.Errorf("supplier state: %w", err)
	}
	if err := ValidateStateCode(ctx.PlaceOfSupplyState); err != nil {
		return "", fmt.Errorf("place of supply: %w", err)
	}
	if ctx.ForceInterState || ctx.SupplierStateCode != ctx.PlaceOfSupplyState {
		return ScopeInterState, nil
	}
	return ScopeIntraState, nil
}

// RoundingPolicy controls invoice-level rounding after line taxes are summed.
type RoundingPolicy string

const (
	// RoundingNone keeps exact paise totals (RoundOffPaise = 0).
	RoundingNone RoundingPolicy = "none"
	// RoundingNearestRupee rounds invoice TotalPaise to the nearest 100 paise (1 INR)
	// using half-up rounding, recording the delta in RoundOffPaise.
	RoundingNearestRupee RoundingPolicy = "nearest_rupee"
)

// LineInput represents a single invoice line before GST calculation.
type LineInput struct {
	UnitQty        int64
	UnitPricePaise models.Paise
	DiscountPaise  models.Paise
	GSTRateBPS     models.BasisPoints
	Treatment      TaxTreatment
	IsTaxInclusive bool
}

// LineResult holds deterministic integer GST calculation outputs for one line.
//
// Rounding Policy (Line-Level):
//   - Tax-exclusive: Taxable = (UnitQty * UnitPricePaise) - DiscountPaise.
//     Inter-state: IGST = roundHalfUp(Taxable * GSTRateBPS, 10000).
//     Intra-state: CGST = roundHalfUp(Taxable * (GSTRateBPS/2), 10000) and
//     SGST = roundHalfUp(Taxable * (GSTRateBPS - GSTRateBPS/2), 10000),
//     ensuring CGST == SGST for all standard even-BPS GST slabs (5%, 12%, 18%, 28%).
//   - Tax-inclusive: InclusiveTotal = (UnitQty * UnitPricePaise) - DiscountPaise.
//     Taxable = roundHalfUp(InclusiveTotal * 10000, 10000 + GSTRateBPS).
//     TotalTax = InclusiveTotal - Taxable.
//     Inter-state: IGST = TotalTax.
//     Intra-state: CGST = TotalTax / 2, SGST = TotalTax - CGST, guaranteeing
//     Taxable + CGST + SGST == InclusiveTotal with zero paise drift.
type LineResult struct {
	GrossPaise     models.Paise
	DiscountPaise  models.Paise
	TaxablePaise   models.Paise
	CGSTPaise      models.Paise
	SGSTPaise      models.Paise
	IGSTPaise      models.Paise
	TotalTaxPaise  models.Paise
	LineTotalPaise models.Paise
}

// InvoiceInput represents an entire invoice's inputs for GST calculation.
type InvoiceInput struct {
	Supply         SupplyContext
	Lines          []LineInput
	RoundingPolicy RoundingPolicy
}

// InvoiceResult holds aggregated invoice totals and per-line breakdowns.
type InvoiceResult struct {
	Scope          SupplyScope
	Lines          []LineResult
	SubtotalPaise  models.Paise
	DiscountPaise  models.Paise
	TaxablePaise   models.Paise
	CGSTPaise      models.Paise
	SGSTPaise      models.Paise
	IGSTPaise      models.Paise
	RoundOffPaise  models.Paise
	TotalPaise     models.Paise
}

// CalculateLine computes deterministic integer GST for a single line item.
func CalculateLine(in LineInput, scope SupplyScope) (LineResult, error) {
	if in.UnitQty <= 0 {
		return LineResult{}, errors.New("unit_qty must be positive")
	}
	if in.UnitPricePaise < 0 {
		return LineResult{}, errors.New("unit_price_paise cannot be negative")
	}
	if in.DiscountPaise < 0 {
		return LineResult{}, errors.New("discount_paise cannot be negative")
	}
	if in.GSTRateBPS < 0 || in.GSTRateBPS > 10000 {
		return LineResult{}, fmt.Errorf("gst_rate_bps %d out of range [0, 10000]", in.GSTRateBPS)
	}
	if scope != ScopeIntraState && scope != ScopeInterState {
		return LineResult{}, fmt.Errorf("invalid supply scope %q", scope)
	}

	gross := in.UnitQty * in.UnitPricePaise
	if in.DiscountPaise > gross {
		return LineResult{}, errors.New("discount_paise cannot exceed gross line amount")
	}
	netAmount := gross - in.DiscountPaise

	treatment := in.Treatment
	if treatment == "" {
		treatment = TreatmentTaxable
	}

	// Zero-rated or exempt supplies carry zero tax regardless of item slab.
	effectiveRate := in.GSTRateBPS
	if treatment == TreatmentZeroRated || treatment == TreatmentExempt || effectiveRate == 0 {
		return LineResult{
			GrossPaise:     gross,
			DiscountPaise:  in.DiscountPaise,
			TaxablePaise:   netAmount,
			LineTotalPaise: netAmount,
		}, nil
	}

	var taxable, cgst, sgst, igst models.Paise

	if in.IsTaxInclusive {
		taxable = roundDivHalfUp(netAmount*10000, 10000+effectiveRate)
		totalTax := netAmount - taxable
		if scope == ScopeInterState {
			igst = totalTax
		} else {
			cgst = totalTax / 2
			sgst = totalTax - cgst
		}
		return LineResult{
			GrossPaise:     gross,
			DiscountPaise:  in.DiscountPaise,
			TaxablePaise:   taxable,
			CGSTPaise:      cgst,
			SGSTPaise:      sgst,
			IGSTPaise:      igst,
			TotalTaxPaise:  totalTax,
			LineTotalPaise: netAmount,
		}, nil
	}

	// Tax-exclusive calculation.
	taxable = netAmount
	if scope == ScopeInterState {
		igst = roundDivHalfUp(taxable*effectiveRate, 10000)
	} else {
		cgstRate := effectiveRate / 2
		sgstRate := effectiveRate - cgstRate
		cgst = roundDivHalfUp(taxable*cgstRate, 10000)
		sgst = roundDivHalfUp(taxable*sgstRate, 10000)
	}
	totalTax := cgst + sgst + igst
	return LineResult{
		GrossPaise:     gross,
		DiscountPaise:  in.DiscountPaise,
		TaxablePaise:   taxable,
		CGSTPaise:      cgst,
		SGSTPaise:      sgst,
		IGSTPaise:      igst,
		TotalTaxPaise:  totalTax,
		LineTotalPaise: taxable + totalTax,
	}, nil
}

// CalculateInvoice computes line taxes and invoice-level totals with rounding.
func CalculateInvoice(in InvoiceInput, classifier SupplyClassifier) (InvoiceResult, error) {
	if classifier == nil {
		classifier = DefaultSupplyClassifier{}
	}
	if len(in.Lines) == 0 {
		return InvoiceResult{}, errors.New("invoice must have at least one line")
	}

	scope, err := classifier.Classify(in.Supply)
	if err != nil {
		return InvoiceResult{}, err
	}

	res := InvoiceResult{
		Scope: scope,
		Lines: make([]LineResult, 0, len(in.Lines)),
	}

	var rawTotal models.Paise
	for i, line := range in.Lines {
		// Apply supply-level exempt/zero-rated override if line didn't specify one.
		if line.Treatment == "" && in.Supply.Treatment != "" {
			line.Treatment = in.Supply.Treatment
		}
		lr, err := CalculateLine(line, scope)
		if err != nil {
			return InvoiceResult{}, fmt.Errorf("line %d: %w", i+1, err)
		}
		res.Lines = append(res.Lines, lr)
		res.SubtotalPaise += lr.GrossPaise
		res.DiscountPaise += lr.DiscountPaise
		res.TaxablePaise += lr.TaxablePaise
		res.CGSTPaise += lr.CGSTPaise
		res.SGSTPaise += lr.SGSTPaise
		res.IGSTPaise += lr.IGSTPaise
		rawTotal += lr.LineTotalPaise
	}

	policy := in.RoundingPolicy
	if policy == "" {
		policy = RoundingNone
	}

	switch policy {
	case RoundingNone:
		res.RoundOffPaise = 0
		res.TotalPaise = rawTotal
	case RoundingNearestRupee:
		rounded := roundDivHalfUp(rawTotal, 100) * 100
		res.RoundOffPaise = rounded - rawTotal
		res.TotalPaise = rounded
	default:
		return InvoiceResult{}, fmt.Errorf("unsupported rounding policy %q", policy)
	}

	return res, nil
}

// roundDivHalfUp performs deterministic integer division rounded half-up.
// den must be positive.
func roundDivHalfUp(num, den int64) int64 {
	if num >= 0 {
		return (num + den/2) / den
	}
	return -((-num + den/2) / den)
}
