package billing_handlers

import (
	"net/http"

	"pengi-med-saas/core/envelope"
	core_errors "pengi-med-saas/core/errors"
	billing_models "pengi-med-saas/features/billing/models"
	sri_services "pengi-med-saas/features/billing/sri/services"

	"gorm.io/gorm"
)

// refuseFinalConsumerNote answers 400 when invoice was issued to Consumidor
// Final: the SRI does not accept credit or debit notes to that buyer (the
// lifecycle refuses them too, sri_document.ErrFinalConsumerNote). db is the
// request's tenant handle; the patient and customer are loaded only for an
// invoice from before buyer snapshots.
func refuseFinalConsumerNote(db *gorm.DB, invoice billing_models.Invoice) *envelope.Response {
	if invoice.BuyerSnapshot.IsEmpty() {
		if invoice.CustomerID != nil && invoice.Customer == nil {
			var customer billing_models.Customer
			if db.First(&customer, *invoice.CustomerID).Error == nil {
				invoice.Customer = &customer
			}
		}
		if invoice.PatientID != nil && invoice.Patient == nil {
			_ = db.Preload("Patient").First(&invoice, invoice.ID).Error
		}
	}
	if !sri_services.InvoiceBuyer(invoice).IsFinalConsumer() {
		return nil
	}
	resp := envelope.ErrorResponse(http.StatusBadRequest, "billing.note.error.final_consumer", core_errors.ErrBillingFinalConsumerNote)
	return &resp
}
