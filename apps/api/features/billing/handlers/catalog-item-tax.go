package billing_handlers

import (
	"errors"
	"strings"

	billing_models "pengi-med-saas/features/billing/models"
	sri_services "pengi-med-saas/features/billing/sri/services"
)

var errTaxRateWithoutCode = errors.New("a tax rate was sent without its IVA percentage code")

// catalogTaxFields are the tax fields of a catalog item create/update request.
type catalogTaxFields struct {
	Tax                  *float64
	TaxCode              *string
	TaxPercentageCode    *string
	IceTax               *float64
	IceTaxCode           *string
	IceTaxPercentageCode *string
}

// any reports whether the request sent any tax field.
func (f catalogTaxFields) any() bool {
	return f.Tax != nil || f.TaxCode != nil || f.TaxPercentageCode != nil ||
		f.IceTax != nil || f.IceTaxCode != nil || f.IceTaxPercentageCode != nil
}

// over fills the fields the request did not send with the item's stored values.
func (f catalogTaxFields) over(item billing_models.CatalogItem) catalogTaxFields {
	if f.Tax == nil {
		f.Tax = &item.Tax
	}
	if f.TaxCode == nil {
		f.TaxCode = &item.TaxCode
	}
	if f.TaxPercentageCode == nil {
		f.TaxPercentageCode = &item.TaxPercentageCode
	}
	if f.IceTax == nil {
		f.IceTax = &item.IceTax
	}
	if f.IceTaxCode == nil {
		f.IceTaxCode = &item.IceTaxCode
	}
	if f.IceTaxPercentageCode == nil {
		f.IceTaxPercentageCode = &item.IceTaxPercentageCode
	}
	return f
}

// applyTo validates the fields and writes the resolved tax on item. The IVA
// tarifa is derived from the codigoPorcentaje (tabla 17); the tax value the
// client sends is ignored. No tax at all is IVA 0% (health services, LRTI
// art. 56 n.º 2); a non-zero tax without a code is refused rather than guessed.
func (f catalogTaxFields) applyTo(item *billing_models.CatalogItem) error {
	code, percentageCode := strings.TrimSpace(deref(f.TaxCode)), strings.TrimSpace(deref(f.TaxPercentageCode))
	switch {
	case code == "" && percentageCode == "":
		if f.Tax != nil && *f.Tax != 0 {
			return errTaxRateWithoutCode
		}
		code, percentageCode = sri_services.TaxCodeIVA, sri_services.DefaultIVAPercentageCode
	case code == "":
		code = sri_services.TaxCodeIVA
	}
	var iceRate float64
	if f.IceTax != nil {
		iceRate = *f.IceTax
	}
	tax, err := sri_services.ResolveItemTax(code, percentageCode, deref(f.IceTaxCode), deref(f.IceTaxPercentageCode), iceRate)
	if err != nil {
		return err
	}
	item.TaxCode, item.TaxPercentageCode, item.Tax = tax.TaxCode, tax.TaxPercentageCode, tax.TaxRate
	item.IceTaxCode, item.IceTaxPercentageCode, item.IceTax = tax.IceTaxCode, tax.IcePercentageCode, tax.IceRate
	return nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// validSKU reports whether a SKU fits codigoPrincipal / codigoInterno (XSD
// maxLength 25 characters) once trimmed.
func validSKU(sku string) bool {
	return len([]rune(strings.TrimSpace(sku))) <= sri_services.MaxCodeLength
}
