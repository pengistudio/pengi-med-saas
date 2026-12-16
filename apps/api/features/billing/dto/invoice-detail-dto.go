package billing_dto

import billing_models "pengi-med-saas/features/billing/models"

// InvoiceDetail is GET /billing/invoices/:id: the invoice as the list
// returns it, with its lines, plus what its credit notes (all but rejected
// and deleted ones) already credit, for the credit note form.
type InvoiceDetail struct {
	billing_models.Invoice
	// Shadows Invoice.Items (same json name): each line with its credit state.
	Items []InvoiceDetailItem `json:"items"`
	// Sum of the credit notes' totals (with taxes), informative.
	CreditedTotal float64 `json:"credited_total"`
	// The cap a new credit note is checked against is before taxes: the
	// notes' totalSinImpuestos, and the invoice's minus it (≥ 0). A note's
	// subtotal above remaining_subtotal is refused (409 E-BILL-034).
	CreditedSubtotal  float64 `json:"credited_subtotal"`
	RemainingSubtotal float64 `json:"remaining_subtotal"`
}

// InvoiceDetailItem is one invoice line. The credit rule is per product (a
// product may span several lines): what a product credited is spread over
// its lines in line order, so summing credited_quantity / remaining_quantity
// by product_id gives the product's credited and creditable units.
type InvoiceDetailItem struct {
	billing_models.InvoiceItem
	CreditedQuantity  float64 `json:"credited_quantity"`
	RemainingQuantity float64 `json:"remaining_quantity"`
}
