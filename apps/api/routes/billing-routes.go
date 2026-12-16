package routes

import (
	"pengi-med-saas/core/envelope"
	"pengi-med-saas/core/logger"
	billing_handlers "pengi-med-saas/features/billing/handlers"
	sri_document "pengi-med-saas/features/billing/sri-document"
	subscription_middleware "pengi-med-saas/features/companies/middleware"
	permission_data "pengi-med-saas/features/permissions/data"
	tenant_middleware "pengi-med-saas/features/tenants/middleware"
	auth_middleware "pengi-med-saas/features/users/middleware"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func RegisterBillingRoutes(router *gin.RouterGroup, db *gorm.DB) {
	sriDocuments := sri_document.NewDefault(db, logger.Log)
	billingGroup := router.Group("/billing", auth_middleware.AuthMiddleware(), tenant_middleware.TenantMiddleware(db), subscription_middleware.SubscriptionMiddleware(db))
	registerBillingRoutes(billingGroup, db, sriDocuments)
}

// registerBillingRoutes mounts the billing routes on a group that already
// authenticated the user, bound the tenant and loaded the plan.
func registerBillingRoutes(billingGroup *gin.RouterGroup, db *gorm.DB, sriDocuments *sri_document.Lifecycle) {
	invoiceHandler := billing_handlers.NewInvoiceHandler(db, logger.Log, sriDocuments)
	catalogItemHandler := billing_handlers.NewCatalogItemHandler(db, logger.Log)
	customerHandler := billing_handlers.NewCustomerHandler(db, logger.Log)
	creditNoteHandler := billing_handlers.NewCreditNoteHandler(db, logger.Log, sriDocuments)
	debitNoteHandler := billing_handlers.NewDebitNoteHandler(db, logger.Log, sriDocuments)
	readinessHandler := billing_handlers.NewReadinessHandler(db, logger.Log, sriDocuments.Documents().Files)

	rp := subscription_middleware.RequirePermission
	// Sending a comprobante to the SRI: SEND_SRI_DOCUMENT (admin, contador,
	// recepcionista), not MANAGE_SRI_SETTINGS, which only guards the clinic's
	// signature and issuer data (routes/tenant-routes.go).
	send := rp(db, permission_data.SendSriDocumentPermissionID)

	// Whether the clinic can issue now (signature, issuer, establishment):
	// any billing reader, so the forms can warn before sending.
	billingGroup.GET("/readiness", rp(db, "READ_BILLING"), envelope.Handle(readinessHandler.GetReadiness))

	// Invoices
	billingGroup.POST("/invoices", rp(db, "CREATE_BILLING"), envelope.Handle(invoiceHandler.CreateInvoice))
	billingGroup.GET("/invoices", rp(db, "READ_BILLING"), envelope.Handle(invoiceHandler.GetAllInvoices))
	billingGroup.GET("/invoices/:id", rp(db, "READ_BILLING"), envelope.Handle(invoiceHandler.GetInvoiceByID))
	billingGroup.DELETE("/invoices/:id", rp(db, "DELETE_BILLING"), envelope.Handle(invoiceHandler.DeleteInvoiceByID))

	// Catalog Items
	billingGroup.POST("/catalog-items", rp(db, "CREATE_BILLING"), envelope.Handle(catalogItemHandler.CreateCatalogItem))
	billingGroup.GET("/catalog-items", rp(db, "READ_BILLING"), envelope.Handle(catalogItemHandler.GetAllCatalogItems))
	billingGroup.GET("/catalog-items/:id", rp(db, "READ_BILLING"), envelope.Handle(catalogItemHandler.GetCatalogItemByID))
	billingGroup.PUT("/catalog-items/:id", rp(db, "UPDATE_BILLING"), envelope.Handle(catalogItemHandler.UpdateCatalogItem))
	billingGroup.DELETE("/catalog-items/:id", rp(db, "DELETE_BILLING"), envelope.Handle(catalogItemHandler.DeleteCatalogItem))

	// Customers (third-party buyers)
	billingGroup.POST("/customers", rp(db, "CREATE_BILLING"), envelope.Handle(customerHandler.CreateCustomer))
	billingGroup.GET("/customers", rp(db, "READ_BILLING"), envelope.Handle(customerHandler.GetAllCustomers))
	billingGroup.GET("/customers/:id", rp(db, "READ_BILLING"), envelope.Handle(customerHandler.GetCustomerByID))
	billingGroup.PUT("/customers/:id", rp(db, "UPDATE_BILLING"), envelope.Handle(customerHandler.UpdateCustomer))
	billingGroup.DELETE("/customers/:id", rp(db, "DELETE_BILLING"), envelope.Handle(customerHandler.DeleteCustomer))

	// RabbitMQ Jobs
	billingGroup.POST("/invoices/:id/sri/process", send, envelope.Handle(invoiceHandler.SRIInvoiceProcessing))
	billingGroup.POST("/invoices/sri/process-batch", send, envelope.Handle(invoiceHandler.MultipleSRIInvoiceProcessing))
	billingGroup.GET("/invoices/:id/ride", rp(db, "READ_BILLING"), invoiceHandler.DownloadInvoiceRide)
	billingGroup.GET("/invoices/:id/xml", rp(db, "READ_BILLING"), invoiceHandler.DownloadInvoiceXML)
	billingGroup.POST("/invoices/:id/email", rp(db, "UPDATE_BILLING"), envelope.Handle(invoiceHandler.EmailInvoice))

	// Credit Notes
	billingGroup.POST("/credit-notes", rp(db, "CREATE_BILLING"), envelope.Handle(creditNoteHandler.CreateCreditNote))
	billingGroup.GET("/credit-notes", rp(db, "READ_BILLING"), envelope.Handle(creditNoteHandler.GetAllCreditNotes))
	billingGroup.POST("/credit-notes/:id/sri/process", send, envelope.Handle(creditNoteHandler.SRICreditNoteProcessing))
	billingGroup.POST("/credit-notes/sri/process-batch", send, envelope.Handle(creditNoteHandler.MultipleSRICreditNoteProcessing))
	billingGroup.GET("/credit-notes/:id/ride", rp(db, "READ_BILLING"), creditNoteHandler.DownloadCreditNoteRide)
	billingGroup.GET("/credit-notes/:id/xml", rp(db, "READ_BILLING"), creditNoteHandler.DownloadCreditNoteXML)
	billingGroup.POST("/credit-notes/:id/email", rp(db, "UPDATE_BILLING"), envelope.Handle(creditNoteHandler.EmailCreditNote))

	// Debit Notes
	billingGroup.POST("/debit-notes", rp(db, "CREATE_BILLING"), envelope.Handle(debitNoteHandler.CreateDebitNote))
	billingGroup.GET("/debit-notes", rp(db, "READ_BILLING"), envelope.Handle(debitNoteHandler.GetAllDebitNotes))
	billingGroup.POST("/debit-notes/:id/sri/process", send, envelope.Handle(debitNoteHandler.SRIDebitNoteProcessing))
	billingGroup.POST("/debit-notes/sri/process-batch", send, envelope.Handle(debitNoteHandler.MultipleSRIDebitNoteProcessing))
	billingGroup.GET("/debit-notes/:id/ride", rp(db, "READ_BILLING"), debitNoteHandler.DownloadDebitNoteRide)
	billingGroup.GET("/debit-notes/:id/xml", rp(db, "READ_BILLING"), debitNoteHandler.DownloadDebitNoteXML)
	billingGroup.POST("/debit-notes/:id/email", rp(db, "UPDATE_BILLING"), envelope.Handle(debitNoteHandler.EmailDebitNote))
}
