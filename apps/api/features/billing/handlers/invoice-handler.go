package billing_handlers

import (
	"errors"
	"fmt"
	"net/http"
	"pengi-med-saas/core/tenantdb"
	"strconv"
	"strings"
	"time"

	"pengi-med-saas/core/envelope"
	core_errors "pengi-med-saas/core/errors"
	"pengi-med-saas/core/money"
	billing_dto "pengi-med-saas/features/billing/dto"
	billing_models "pengi-med-saas/features/billing/models"
	sri_document "pengi-med-saas/features/billing/sri-document"
	sri_services "pengi-med-saas/features/billing/sri/services"
	cash_models "pengi-med-saas/features/cash/models"
	cash_services "pengi-med-saas/features/cash/services"
	clinical_models "pengi-med-saas/features/clinical/models"
	tenant_models "pengi-med-saas/features/tenants/models"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type InvoiceHandler struct {
	db           *gorm.DB
	logger       *zap.Logger
	sriDocuments *sri_document.Lifecycle
}

func NewInvoiceHandler(db *gorm.DB, logger *zap.Logger, sriDocuments *sri_document.Lifecycle) *InvoiceHandler {
	return &InvoiceHandler{db: db, logger: logger, sriDocuments: sriDocuments}
}

func (h *InvoiceHandler) CreateInvoice(c *gin.Context) envelope.Response {
	tenantID, exists := c.Get("tenant_id")
	if !exists {
		return envelope.ErrorResponse(http.StatusUnauthorized, "billing.invoice.error.tenant_not_found", core_errors.ErrTenantNotFound)
	}
	db := tenantdb.For(c, h.db)

	var dto billing_dto.CreateInvoiceDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		h.logger.Error("Failed to bind CreateInvoice DTO", zap.Error(err))
		return envelope.ErrorResponse(http.StatusBadRequest, "billing.invoice.error.invalid_payload", core_errors.ErrBillingInvalidRequest)
	}
	dto.PaymentMethod = strings.TrimSpace(dto.PaymentMethod)
	if !sri_services.IsPaymentMethod(dto.PaymentMethod) {
		return envelope.ErrorResponse(http.StatusBadRequest, "billing.invoice.error.invalid_payment_method", core_errors.ErrBillingInvalidPaymentMethod)
	}

	establishment, emissionPoint, codesResp := h.emissionCodes(tenantID.(uint), dto.EstablishmentCode, dto.EmissionPointCode)
	if codesResp != nil {
		return *codesResp
	}
	environment, envResp := issueEnvironment(h.db, h.logger, tenantID.(uint))
	if envResp != nil {
		return *envResp
	}

	invoice := &billing_models.Invoice{
		EmissionType:      "1",
		PaymentMethod:     dto.PaymentMethod,
		Term:              fmt.Sprint(dto.Term),
		TimeUnit:          dto.TimeUnit,
		EstablishmentCode: establishment,
		EmissionPointCode: emissionPoint,
		Currency:          "USD",
		DocumentCode:      "01",
		IssueDate:         time.Now(),
		SriIssue:          billing_models.SriIssue{SriEnvironment: environment},
	}

	invoice.PatientID = dto.PatientID
	invoice.CustomerID = dto.CustomerID

	// The buyer: the customer when given, else the patient, else Consumidor
	// Final. Recorded now for display; rewritten right before each send.
	if dto.CustomerID != nil {
		var customer billing_models.Customer
		if err := db.First(&customer, *dto.CustomerID).Error; err != nil {
			return envelope.ErrorResponse(http.StatusNotFound, "billing.invoice.error.customer_not_found", core_errors.ErrBillingCustomerNotFound)
		}
		invoice.Customer = &customer
	}
	var patient *clinical_models.Patient
	if dto.PatientID != nil {
		// Another tenant's patient does not exist here (the lifecycle loads it
		// with a system handle, so it must never be stored).
		var p clinical_models.Patient
		if err := db.First(&p, *dto.PatientID).Error; err != nil {
			return envelope.ErrorResponse(http.StatusNotFound, "billing.invoice.error.patient_not_found", core_errors.ErrBillingInvalidRequest)
		}
		patient = &p
	}
	buyer := sri_services.ResolveLiveBuyer(invoice.Customer, patient)
	// A patient whose 10-digit document is not a valid cédula would be
	// declared as one and rejected by the SRI: fix the patient first.
	if !sri_services.ValidBuyerIdentification(buyer) {
		return envelope.ErrorResponse(http.StatusBadRequest, "billing.invoice.error.invalid_buyer_id", core_errors.ErrBillingInvalidBuyerID)
	}
	invoice.BuyerSnapshot = buyer.Snapshot()

	// Each line freezes the catalog item's tax, resolved against tabla 17.
	var items []billing_models.InvoiceItem
	for _, itemDTO := range dto.Items {
		var service billing_models.CatalogItem
		if err := db.First(&service, itemDTO.ProductID).Error; err != nil {
			h.logger.Error("Product/Service not found", zap.Uint("id", itemDTO.ProductID), zap.Error(err))
			return envelope.ErrorResponse(http.StatusNotFound, "billing.invoice.error.product_not_found", core_errors.ErrBillingProductNotFound)
		}
		item, err := billableItem(service, itemDTO.ProductID, itemDTO.Quantity, itemDTO.Discount)
		if err != nil {
			h.logger.Warn("Catalog item has no valid tax", zap.Uint("id", itemDTO.ProductID), zap.Error(err))
			return envelope.ErrorResponse(http.StatusBadRequest, "billing.invoice.error.invalid_item_tax", core_errors.ErrBillingInvalidTax)
		}
		items = append(items, item)
	}

	// Totals are always server-computed from the items — never trust
	// client-supplied aggregate totals for a document with legal/fiscal effect —
	// with the same calculation the XML and the RIDE use.
	lines := make([]sri_services.AmountLine, 0, len(items))
	for _, item := range items {
		lines = append(lines, sri_services.InvoiceItemAmountLine(item))
	}
	amounts, amountsErr := sri_services.ComputeAmounts(lines)
	if amountsErr != nil {
		h.logger.Warn("Items of one tax group have different rates", zap.Error(amountsErr))
		return envelope.ErrorResponse(http.StatusBadRequest, "billing.invoice.error.invalid_item_tax", core_errors.ErrBillingInvalidTax)
	}
	for i := range items {
		applyLineAmounts(&items[i].Discount, &items[i].Subtotal, &items[i].TaxAmount, &items[i].Total, amounts.Lines[i])
	}
	invoice.Items = items
	invoice.Subtotal = money.Float(amounts.Subtotal)
	invoice.Discount = money.Float(amounts.Discount)
	invoice.TaxTotal = money.Float(amounts.TaxTotal)
	invoice.Total = money.Float(amounts.Total)

	if buyer.IsFinalConsumer() && amounts.Total > money.Cents(billing_models.FinalConsumerMaxTotal) {
		return envelope.ErrorResponse(http.StatusBadRequest, "billing.invoice.error.final_consumer_limit", core_errors.ErrBillingInvalidRequest)
	}

	// Generate Sequential using GORM transaction to avoid race conditions
	err := db.Transaction(func(tx *gorm.DB) error {
		// Use the existing GenerateSequential method which expects the model to be saved
		// but since we added multi-tenant, it requires the tenant ID populated
		invoice.TenantID = tenantID.(uint)

		_, seqErr := invoice.GenerateSequential(tx)
		if seqErr != nil {
			return seqErr
		}

		// Customer is only loaded for the response: never write it back.
		return tx.Omit("Customer").Create(invoice).Error
	})

	if err != nil {
		h.logger.Error("Failed to create Invoice", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "billing.invoice.error.create_failed", core_errors.ErrBillingInvoiceCreateError)
	}

	created := []billing_models.Invoice{*invoice}
	if err := cash_services.ApplyPaymentStatus(db, created); err != nil {
		h.logger.Warn("Failed to compute invoice payment status", zap.Error(err))
	}
	invoice.PaidAmount, invoice.PaymentStatus = created[0].PaidAmount, created[0].PaymentStatus

	return envelope.SuccessResponse(invoice, "billing.invoice.create.success")
}

// emissionCodes resolves the establecimiento and punto de emisión of a new
// invoice: each one sent must be three digits other than "000"; one left
// empty comes from the tenant's SRI settings. A wrong code would silently
// start another sequential counter from 1.
func (h *InvoiceHandler) emissionCodes(tenantID uint, establishment, emissionPoint string) (string, string, *envelope.Response) {
	establishment, emissionPoint = strings.TrimSpace(establishment), strings.TrimSpace(emissionPoint)
	for _, code := range []string{establishment, emissionPoint} {
		if code != "" && !tenant_models.ValidSriEmissionCode(code) {
			resp := envelope.ErrorResponse(http.StatusBadRequest, "billing.invoice.error.invalid_emission_codes", core_errors.ErrBillingInvalidEmissionCodes)
			return "", "", &resp
		}
	}
	if establishment != "" && emissionPoint != "" {
		return establishment, emissionPoint, nil
	}
	var tenant tenant_models.Tenant
	if err := h.db.First(&tenant, tenantID).Error; err != nil {
		h.logger.Error("Failed to load tenant SRI settings", zap.Uint("tenant_id", tenantID), zap.Error(err))
		resp := envelope.ErrorResponse(http.StatusNotFound, "billing.invoice.error.tenant_not_found", core_errors.ErrTenantNotFound)
		return "", "", &resp
	}
	defaultEstablishment, defaultEmissionPoint := tenant.SriEmissionCodes()
	if establishment == "" {
		establishment = defaultEstablishment
	}
	if emissionPoint == "" {
		emissionPoint = defaultEmissionPoint
	}
	return establishment, emissionPoint, nil
}

// GetAllInvoices lists the tenant's invoices, newest first, paginated
// (page, limit ≤ 100). status filters by one or more comma-separated SRI
// statuses (e.g. status=authorized for the credit/debit note pickers);
// search matches the sequential (alone or as estab-pto-secuencial), the
// status and the buyer's name or identification, case-insensitively.
func (h *InvoiceHandler) GetAllInvoices(c *gin.Context) envelope.Response {
	db := tenantdb.For(c, h.db)

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	search := c.Query("search")
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit

	baseQuery := db.Model(&billing_models.Invoice{})
	if search = strings.TrimSpace(search); search != "" {
		// LOWER … LIKE rather than ILIKE: same result on Postgres, and SQLite
		// (the CI test database) has no ILIKE.
		// The number matches as printed on the RIDE too (001-001-000000123,
		// or any part of it): || concatenates on both databases. The user's
		// % and _ are literal (ESCAPE '\' is read the same by SQLite and by
		// Postgres with standard_conforming_strings).
		like := "%" + searchLikeEscaper.Replace(strings.ToLower(search)) + "%"
		baseQuery = baseQuery.Where(`LOWER(sequential) LIKE ? ESCAPE '\' OR (establishment_code || '-' || emission_point_code || '-' || sequential) LIKE ? ESCAPE '\' OR LOWER(status) LIKE ? ESCAPE '\' OR LOWER(buyer_name) LIKE ? ESCAPE '\' OR LOWER(buyer_identification) LIKE ? ESCAPE '\'`, like, like, like, like, like)
	}
	if status := c.Query("status"); status != "" {
		baseQuery = baseQuery.Where("status IN ?", strings.Split(status, ","))
	}
	// sri_environment filters by ambiente: "test", "prod", or "current" (the
	// tenant's own, the only one a new nota may modify: noteEnvironment).
	if env := strings.TrimSpace(c.Query("sri_environment")); env != "" {
		if env == "current" {
			current, resp := issueEnvironment(h.db, h.logger, tenantdb.TenantID(c))
			if resp != nil {
				return *resp
			}
			env = current
		}
		baseQuery = baseQuery.Where("sri_environment = ?", tenant_models.NormalizeSriEnvironment(env))
	}

	var total int64
	if err := baseQuery.Count(&total).Error; err != nil {
		h.logger.Error("Failed to count invoices", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "billing.invoices.error.fetch_failed", core_errors.ErrInternal)
	}

	var invoices []billing_models.Invoice
	// Customer includes deleted ones: the invoice still names them.
	if err := baseQuery.Preload("Patient").Preload("Customer", func(tx *gorm.DB) *gorm.DB { return tx.Unscoped() }).Order("created_at DESC").Limit(limit).Offset(offset).Find(&invoices).Error; err != nil {
		h.logger.Error("Failed to fetch invoices", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "billing.invoices.error.fetch_failed", core_errors.ErrInternal)
	}

	// Collection status from the cash desk; a failure only leaves it null.
	if err := cash_services.ApplyPaymentStatus(db, invoices); err != nil {
		h.logger.Warn("Failed to compute invoice payment status", zap.Error(err))
	}

	return envelope.PagedSuccessResponse(invoices, int(total), page, limit, "billing.invoices.fetch.success")
}

// GetInvoiceByID returns one invoice of the tenant with its buyer, lines and
// collection status, plus what its credit notes already credit per line and
// in total (billing_dto.InvoiceDetail), for the credit note form.
func (h *InvoiceHandler) GetInvoiceByID(c *gin.Context) envelope.Response {
	db := tenantdb.For(c, h.db)
	invoiceID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		return envelope.ErrorResponse(http.StatusBadRequest, "billing.invoice.error.invalid_id", core_errors.ErrBillingInvalidRequest)
	}

	var invoice billing_models.Invoice
	// Customer includes deleted ones, as in the list.
	err = db.Preload("Patient").Preload("Customer", func(tx *gorm.DB) *gorm.DB { return tx.Unscoped() }).
		Preload("Items", func(tx *gorm.DB) *gorm.DB { return tx.Order("id") }).
		First(&invoice, invoiceID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return envelope.ErrorResponse(http.StatusNotFound, "billing.invoice.error.not_found", core_errors.ErrBillingInvoiceNotFound)
	}
	if err != nil {
		h.logger.Error("Failed to fetch invoice", zap.Uint64("invoice_id", invoiceID), zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "billing.invoices.error.fetch_failed", core_errors.ErrInternal)
	}

	credited, err := creditedSoFar(db, invoice.ID)
	if err != nil {
		h.logger.Error("Failed to fetch invoice credit notes", zap.Uint64("invoice_id", invoiceID), zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "billing.invoices.error.fetch_failed", core_errors.ErrInternal)
	}

	one := []billing_models.Invoice{invoice}
	if err := cash_services.ApplyPaymentStatus(db, one); err != nil {
		h.logger.Warn("Failed to compute invoice payment status", zap.Error(err))
	}
	invoice.PaidAmount, invoice.PaymentStatus = one[0].PaidAmount, one[0].PaymentStatus

	return envelope.SuccessResponse(invoiceCreditState(invoice, credited), "billing.invoices.fetch.success")
}

func (h *InvoiceHandler) DeleteInvoiceByID(c *gin.Context) envelope.Response {
	db := tenantdb.For(c, h.db)
	invoiceID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		return envelope.ErrorResponse(http.StatusBadRequest, "billing.invoice.error.invalid_id", core_errors.ErrBillingInvalidRequest)
	}

	// Checks and delete run in one transaction holding the invoice row: a
	// payment locks the same row first (cash lockInvoice), so none slips in
	// between; Enqueue does not lock it, so the delete itself is conditional
	// on status = draft and a document queued meanwhile is not deleted.
	var invoice billing_models.Invoice
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&invoice, invoiceID).Error; err != nil {
			return err
		}
		// Only a draft never queued for the SRI may disappear. Once queued it
		// may be received or authorized: the SRI way out is a credit note or
		// the anulación in its portal, never deleting it here (R6/H1).
		if invoice.Status != billing_models.InvoiceStatusDraft {
			return errInvoiceNotDraft
		}
		// Payments (refunds included) point at the invoice; deleting it would
		// orphan them while they still count in the cash totals.
		var payments int64
		if err := tx.Model(&cash_models.Payment{}).Where("invoice_id = ? AND status = ?", invoice.ID, cash_models.PaymentValid).Count(&payments).Error; err != nil {
			return err
		}
		if payments > 0 {
			return errInvoiceHasPayments
		}
		res := tx.Where("status = ?", billing_models.InvoiceStatusDraft).Delete(&invoice)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errInvoiceNotDraft
		}
		return nil
	})
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return envelope.ErrorResponse(http.StatusNotFound, "billing.invoice.error.not_found", core_errors.ErrBillingInvoiceNotFound)
	case errors.Is(err, errInvoiceNotDraft):
		return envelope.ErrorResponse(http.StatusConflict, "billing.invoice.error.delete_not_draft", core_errors.ErrBillingInvoiceNotDraft)
	case errors.Is(err, errInvoiceHasPayments):
		return envelope.ErrorResponse(http.StatusConflict, "billing.invoice.error.delete_has_payments", core_errors.ErrBillingInvoiceHasPayments)
	case err != nil:
		h.logger.Error("Failed to delete invoice", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "billing.invoice.error.delete_failed", core_errors.ErrInternal)
	}

	return envelope.SuccessResponse(invoice, "billing.invoice.delete.success")
}

// searchLikeEscaper makes the LIKE wildcards of a search text literal.
var searchLikeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// Refusals of DeleteInvoiceByID's transaction.
var (
	errInvoiceNotDraft    = errors.New("invoice is not a draft")
	errInvoiceHasPayments = errors.New("invoice has valid payments")
)

func (h *InvoiceHandler) SRIInvoiceProcessing(c *gin.Context) envelope.Response {
	return enqueueSriDocument(c, h.db, h.logger, h.sriDocuments, sri_document.Invoice)
}

// MultipleSRIInvoiceProcessing queues every listed invoice it can (see
// enqueueSriBatch).
func (h *InvoiceHandler) MultipleSRIInvoiceProcessing(c *gin.Context) envelope.Response {
	return enqueueSriBatch(c, h.db, h.logger, h.sriDocuments, sri_document.Invoice)
}

// DownloadInvoiceRide serves the RIDE (Representación Impresa del Documento
// Electrónico) PDF for an authorized invoice. If it hasn't been generated yet
// (e.g. the invoice was authorized before this feature existed), it is
// generated on demand.
func (h *InvoiceHandler) DownloadInvoiceRide(c *gin.Context) {
	db := tenantdb.For(c, h.db)
	invoiceID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		envelope.Write(c, envelope.ErrorResponse(http.StatusBadRequest, "billing.invoice.error.invalid_id", core_errors.ErrBillingInvalidRequest))
		return
	}

	var invoice billing_models.Invoice
	if err := db.Preload("Patient").Preload("Items").First(&invoice, invoiceID).Error; err != nil {
		envelope.Write(c, envelope.ErrorResponse(http.StatusNotFound, "billing.invoice.error.not_found", core_errors.ErrBillingInvoiceNotFound))
		return
	}

	if invoice.Status != billing_models.InvoiceStatusAuthorized || invoice.AccessKey == nil {
		envelope.Write(c, envelope.ErrorResponse(http.StatusBadRequest, "billing.invoice.error.ride_not_authorized", core_errors.ErrBillingInvoiceRideNotReady))
		return
	}

	tenantID := tenantdb.TenantID(c)
	docs := h.sriDocuments.Documents()
	rideName := sri_document.RideName(*invoice.AccessKey)

	force := c.Query("force") == "true"
	var errFile error
	var pdfBytes []byte

	if !force {
		pdfBytes, errFile = docs.Files.Read(tenantID, rideName)
	}

	if force || errFile != nil {
		var tenant tenant_models.Tenant
		if err := h.db.First(&tenant, tenantID).Error; err != nil {
			envelope.Write(c, envelope.ErrorResponse(http.StatusInternalServerError, "billing.invoice.error.ride_generate_failed", core_errors.ErrBillingInvoiceRideGenerate))
			return
		}
		pdfBytes, errFile = sri_services.GenerateInvoiceRide(docs.Renderer, invoice, tenant, strings.TrimSpace(tenant.Address))
		if errFile != nil {
			h.logger.Error("Failed to generate RIDE on demand", zap.Uint64("invoice_id", invoiceID), zap.Error(errFile))
			envelope.Write(c, envelope.ErrorResponse(http.StatusInternalServerError, "billing.invoice.error.ride_generate_failed", core_errors.ErrBillingInvoiceRideGenerate))
			return
		}

		// Cache the newly generated RIDE for the next download.
		if err := docs.Files.Write(tenantID, rideName, pdfBytes); err != nil {
			h.logger.Warn("Failed to cache RIDE", zap.Uint64("invoice_id", invoiceID), zap.Error(err))
		}
	}

	fileName := fmt.Sprintf("factura_%s-%s-%s.pdf", invoice.EstablishmentCode, invoice.EmissionPointCode, invoice.Sequential)
	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", fileName))
	c.Data(http.StatusOK, "application/pdf", pdfBytes)
}

// DownloadInvoiceXML serves the SRI's authorized XML of an authorized invoice.
func (h *InvoiceHandler) DownloadInvoiceXML(c *gin.Context) {
	serveAuthorizedXML(c, h.db, h.logger, h.sriDocuments, sri_document.Invoice,
		envelope.ErrorResponse(http.StatusNotFound, "billing.invoice.error.not_found", core_errors.ErrBillingInvoiceNotFound))
}
