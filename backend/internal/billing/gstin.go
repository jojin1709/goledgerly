package billing

import (
	"fmt"
	"regexp"
	"strings"
)

var gstinPattern = regexp.MustCompile(`^[0-9]{2}[A-Z]{5}[0-9]{4}[A-Z]{1}[1-9A-Z]{1}Z[0-9A-Z]{1}$`)

// NormalizeGSTIN trims whitespace and uppercases a GSTIN.
func NormalizeGSTIN(gstin string) string {
	return strings.ToUpper(strings.TrimSpace(gstin))
}

// ValidateGSTIN checks GSTIN format, state-code validity, and optional
// alignment with the party/company's configured 2-digit state code.
func ValidateGSTIN(gstin string, expectedStateCode string) (string, error) {
	norm := NormalizeGSTIN(gstin)
	if norm == "" {
		return "", nil
	}
	if !gstinPattern.MatchString(norm) {
		return "", fmt.Errorf("invalid GSTIN format %q", gstin)
	}
	prefix := norm[:2]
	if err := ValidateStateCode(prefix); err != nil {
		return "", fmt.Errorf("invalid GSTIN state prefix: %w", err)
	}
	if expectedStateCode != "" && prefix != expectedStateCode {
		return "", fmt.Errorf("GSTIN state prefix %q does not match state_code %q", prefix, expectedStateCode)
	}
	return norm, nil
}
