package services

import (
	"encoding/xml"
	"fmt"
	"strings"

	"pengi-med-saas/core/money"
	tenant "pengi-med-saas/features/tenants/models"
)

// taxTotal is a totalConImpuestos entry as text; each document maps it to its
// own XSD struct.
type taxTotal struct {
	Code           string
	PercentageCode string
	Rate           string // percentage: "15.00"
	TaxableBase    string
	Value          string
}

// formatGroups renders ComputeAmounts' tax groups (already sorted by codigo,
// then codigoPorcentaje, so the same document always yields the same XML).
func formatGroups(groups []TaxAmount) []taxTotal {
	out := make([]taxTotal, 0, len(groups))
	for _, g := range groups {
		out = append(out, taxTotal{
			Code:           g.Code,
			PercentageCode: g.PercentageCode,
			Rate:           money.FormatRate(g.RateBP),
			TaxableBase:    money.Format(g.Base),
			Value:          money.Format(g.Value),
		})
	}
	return out
}

// checkLineTax refuses a line without an IVA code: it would emit
// <codigo></codigo>, which the XSD rejects.
func checkLineTax(docType, description, taxCode, percentageCode string) error {
	if strings.TrimSpace(taxCode) == "" || strings.TrimSpace(percentageCode) == "" {
		return fmt.Errorf("%w: %s line %q has no tax code", ErrInvalidLineTax, docType, description)
	}
	return nil
}

// optional returns nil for a blank value and the trimmed value otherwise: an
// optional XSD element that is present but empty violates its minLength.
func optional(value *string) *string {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	return &trimmed
}

// nilIfBlank is optional for a plain string.
func nilIfBlank(value string) *string { return optional(&value) }

func accountingObliged(tenantObj tenant.Tenant) string {
	if tenantObj.AccountingObliged {
		return "SI"
	}
	return "NO"
}

// marshalComprobante is a comprobante's XML as sent to the signer: the UTF-8
// declaration and the struct indented with two spaces. Shared by every
// document type so their bytes are built the same way.
func marshalComprobante(comprobante any) (string, error) {
	output, err := xml.MarshalIndent(comprobante, "", "  ")
	if err != nil {
		return "", err
	}
	return `<?xml version="1.0" encoding="UTF-8"?>` + "\n" + string(output), nil
}
