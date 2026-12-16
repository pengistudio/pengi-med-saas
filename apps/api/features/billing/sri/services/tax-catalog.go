package services

import (
	"errors"
	"strings"

	"pengi-med-saas/core/money"
)

// SRI tax codes (ficha técnica, tabla 16).
const (
	TaxCodeIVA = "2"
	TaxCodeICE = "3"
)

// DefaultIVAPercentageCode is IVA 0%: health services are taxed at 0% (LRTI
// art. 56 n.º 2), so a catalog item that declares no tax gets it.
const DefaultIVAPercentageCode = "0"

// iceNotSpecified is the frontend's "no ICE" sentinel percentage code.
const iceNotSpecified = "3000"

// ivaRates is tabla 17 of the ficha técnica: IVA codigoPorcentaje → tarifa in
// basis points. "8" (IVA diferenciado) has no fixed tarifa and is not
// accepted (variableRate).
var ivaRates = map[string]int64{
	"0":  0,    // 0%
	"2":  1200, // 12%
	"3":  1400, // 14%
	"4":  1500, // 15%
	"5":  500,  // 5%
	"6":  0,    // no objeto de impuesto
	"7":  0,    // exento de IVA
	"8":  variableRate,
	"10": 1300, // 13%
}

const variableRate = -1

// Errors of ResolveItemTax; handlers map any of them to a 400.
var (
	ErrTaxCodeMissing     = errors.New("tax code is missing")
	ErrTaxCodeUnsupported = errors.New("tax code is not IVA")
	ErrTaxPercentageCode  = errors.New("unknown or unsupported IVA percentage code")
	ErrIcePercentageCode  = errors.New("invalid ICE percentage code or rate")
)

// ErrInvalidLineTax: a stored line cannot be emitted because of its tax (no
// IVA code, or a tarifa that disagrees with another line of its group). The
// catalog item must be fixed and a new document issued.
var ErrInvalidLineTax = errors.New("a line has no valid tax")

// MaxCodeLength is the XSD maxLength of codigoPrincipal (factura V1.1.0 and
// V2.1.0) and codigoInterno (nota de crédito, nota de débito).
const MaxCodeLength = 25

// IVARate returns the tarifa of an IVA codigoPorcentaje as a fraction (0.15).
// ok is false for unknown codes and for "8" (no fixed tarifa).
func IVARate(percentageCode string) (rate float64, ok bool) {
	bp, ok := ivaRates[percentageCode]
	if !ok || bp == variableRate {
		return 0, false
	}
	return float64(bp) / 10_000, true
}

// ItemTax is the tax a billable line carries, resolved and coherent: IVA code,
// codigoPorcentaje and the tarifa derived from tabla 17; ICE only when it
// applies, with the caller's ad valorem rate (no ICE table in the backend).
type ItemTax struct {
	TaxCode           string
	TaxPercentageCode string
	TaxRate           float64 // fraction: 0.15 for 15%
	IceTaxCode        string  // "" when no ICE
	IcePercentageCode string
	IceRate           float64
}

// ResolveItemTax validates a line's tax and derives the IVA tarifa from its
// codigoPorcentaje: the backend is the source of truth, a tarifa sent by the
// client is ignored. ICE applies only with code "3" and a real percentage
// code (not empty, not the "3000" sentinel); otherwise it is cleared.
func ResolveItemTax(taxCode, percentageCode, iceCode, icePercentageCode string, iceRate float64) (ItemTax, error) {
	taxCode = strings.TrimSpace(taxCode)
	percentageCode = strings.TrimSpace(percentageCode)
	if taxCode == "" {
		return ItemTax{}, ErrTaxCodeMissing
	}
	if taxCode != TaxCodeIVA {
		return ItemTax{}, ErrTaxCodeUnsupported
	}
	rate, ok := IVARate(percentageCode)
	if !ok {
		return ItemTax{}, ErrTaxPercentageCode
	}
	tax := ItemTax{TaxCode: taxCode, TaxPercentageCode: percentageCode, TaxRate: rate}

	iceCode = strings.TrimSpace(iceCode)
	icePercentageCode = strings.TrimSpace(icePercentageCode)
	if !iceApplies(iceCode, icePercentageCode) {
		if iceCode != "" && iceCode != TaxCodeICE && iceCode != iceNotSpecified {
			return ItemTax{}, ErrIcePercentageCode
		}
		return tax, nil
	}
	if len(icePercentageCode) != 4 || strings.Trim(icePercentageCode, "0123456789") != "" || iceRate < 0 {
		return ItemTax{}, ErrIcePercentageCode
	}
	tax.IceTaxCode, tax.IcePercentageCode, tax.IceRate = TaxCodeICE, icePercentageCode, iceRate
	return tax, nil
}

// iceApplies reports whether a line's ICE fields declare a real ICE. The
// catalog form always sends code "3" with "3000" when ICE is off; legacy rows
// may carry "3000" as the code.
func iceApplies(iceCode, icePercentageCode string) bool {
	return iceCode == TaxCodeICE && icePercentageCode != "" && icePercentageCode != iceNotSpecified
}

// ivaBasisPoints is a line's IVA tarifa in basis points: the tabla 17 tarifa
// of its code, or the stored fractional rate for a code outside the table.
func ivaBasisPoints(percentageCode string, stored float64) int64 {
	if bp, ok := ivaRates[percentageCode]; ok && bp != variableRate {
		return bp
	}
	return money.RateBasisPoints(stored)
}
