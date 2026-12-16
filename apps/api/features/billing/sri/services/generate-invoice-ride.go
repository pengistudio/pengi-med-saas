package services

import (
	"pengi-med-saas/core/money"
	"pengi-med-saas/core/pdfrender"
	billing_models "pengi-med-saas/features/billing/models"
	billing_templates "pengi-med-saas/features/billing/templates"
	tenant "pengi-med-saas/features/tenants/models"
)

// buildInvoiceRideData builds the RIDE of a factura with the header every RIDE
// shares (buildRideHeader). invoice must be loaded with its Items (and Patient).
func buildInvoiceRideData(invoice billing_models.Invoice, tenantObj tenant.Tenant, establishmentAddress string) (billing_templates.InvoiceRideData, error) {
	header, err := buildRideHeader(rideDocument{
		kind: "invoice", id: invoice.ID, accessKey: invoice.AccessKey, authorizedAt: invoice.AuthorizedAt,
		issueDate: invoice.IssueDate, establishment: invoice.EstablishmentCode, emissionPoint: invoice.EmissionPointCode,
		sequential: invoice.Sequential, buyerInvoice: invoice, issue: invoice.SriIssue,
	}, tenantObj, establishmentAddress)
	if err != nil {
		return billing_templates.InvoiceRideData{}, err
	}

	// The same amounts the XML emitted.
	amounts, err := InvoiceAmounts(invoice)
	if err != nil {
		return billing_templates.InvoiceRideData{}, err
	}
	var items []billing_templates.InvoiceRideItem
	for i, item := range invoice.Items {
		line := amounts.Lines[i]
		items = append(items, billing_templates.InvoiceRideItem{
			Description: SRIText(item.Description),
			Quantity:    money.FormatMicros(line.QuantityMicros),
			UnitPrice:   money.FormatMicros(line.UnitPriceMicros),
			Discount:    money.Format(line.Discount),
			Total:       money.Format(line.Subtotal),
		})
	}

	// One forma de pago for the whole importeTotal, as the XML declares it.
	payments := ridePayments(invoice.PaymentMethod, amounts.Total)
	return billing_templates.InvoiceRideData{
		RideHeader:    header,
		Items:         items,
		Subtotal:      money.Format(amounts.Subtotal),
		Discount:      money.Format(amounts.Discount),
		TaxSummary:    rideTaxSummary(amounts.Groups),
		Total:         money.Format(amounts.Total),
		PaymentMethod: payments[0].Method,
		Payments:      payments,
	}, nil
}

// GenerateInvoiceRide renders the RIDE (Representación Impresa del Documento
// Electrónico) for an already-authorized invoice and returns the PDF bytes.
func GenerateInvoiceRide(renderer *pdfrender.Renderer, invoice billing_models.Invoice, tenantObj tenant.Tenant, establishmentAddress string) ([]byte, error) {
	data, err := buildInvoiceRideData(invoice, tenantObj, establishmentAddress)
	if err != nil {
		return nil, err
	}
	return renderer.Render(tenantObj.ID, billing_templates.InvoiceRide, data)
}
