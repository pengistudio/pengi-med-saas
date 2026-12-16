package billing_handlers

import (
	"pengi-med-saas/core/money"
	billing_models "pengi-med-saas/features/billing/models"
	sri_services "pengi-med-saas/features/billing/sri/services"
)

// billableItem is a factura/nota de crédito line for quantity units of a
// catalog item: it freezes the item's name, price and tax, the tax resolved
// against tabla 17 (the stored tarifa is re-derived from its code). An item
// without a valid IVA code is an error: it would emit <codigo></codigo>.
// Amounts are filled later by applyLineAmounts.
func billableItem(service billing_models.CatalogItem, productID uint, quantity uint, discount float64) (billing_models.InvoiceItem, error) {
	tax, err := sri_services.ResolveItemTax(service.TaxCode, service.TaxPercentageCode, service.IceTaxCode, service.IceTaxPercentageCode, service.IceTax)
	if err != nil {
		return billing_models.InvoiceItem{}, err
	}
	return billing_models.InvoiceItem{
		ProductID:        productID,
		Quantity:         float64(quantity),
		Description:      service.Name,
		UnitPrice:        service.UnitPrice,
		Discount:         discount,
		TaxCode:          tax.TaxCode,
		TaxPercentage:    tax.TaxPercentageCode,
		TaxRate:          tax.TaxRate,
		IceTaxCode:       tax.IceTaxCode,
		IceTaxPercentage: tax.IcePercentageCode,
		IceTax:           tax.IceRate,
	}, nil
}

// applyLineAmounts stores a line's computed amounts (the discount as clamped
// to the line's gross amount).
func applyLineAmounts(discount, subtotal, taxAmount, total *float64, line sri_services.LineAmounts) {
	*discount = money.Float(line.Discount)
	*subtotal = money.Float(line.Subtotal)
	*taxAmount = money.Float(line.TaxTotal)
	*total = money.Float(line.Subtotal + line.TaxTotal)
}
