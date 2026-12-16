package billing_handlers

import (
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

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

type DebitNoteHandler struct {
	db           *gorm.DB
	logger       *zap.Logger
	sriDocuments *sri_document.Lifecycle
}

func NewDebitNoteHandler(db *gorm.DB, logger *zap.Logger, sriDocuments *sri_document.Lifecycle) *DebitNoteHandler {
	return &DebitNoteHandler{db: db, logger: logger, sriDocuments: sriDocuments}
}

func (h *DebitNoteHandler) CreateDebitNote(c *gin.Context) envelope.Response {
	tenantID, exists := c.Get("tenant_id")
	if !exists {
		return envelope.ErrorResponse(http.StatusUnauthorized, "billing.invoice.error.tenant_not_found", core_errors.ErrTenantNotFound)
	}
	db := tenantdb.For(c, h.db)

	var dto billing_dto.CreateDebitNoteDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		h.logger.Error("Failed to bind CreateDebitNote DTO", zap.Error(err))
		return envelope.ErrorResponse(http.StatusBadRequest, "billing.invoice.error.invalid_payload", core_errors.ErrBillingInvalidRequest)
	}

	var invoice billing_models.Invoice
	if err := db.First(&invoice, dto.InvoiceID).Error; err != nil {
		return envelope.ErrorResponse(http.StatusNotFound, "billing.invoice.error.not_found", core_errors.ErrBillingInvoiceNotFound)
	}
	if invoice.Status != billing_models.InvoiceStatusAuthorized {
		return envelope.ErrorResponse(http.StatusBadRequest, "billing.debit_note.error.invoice_not_authorized", core_errors.ErrBillingInvoiceNotAuthorized)
	}
	if resp := refuseFinalConsumerNote(db, invoice); resp != nil {
		return *resp
	}
	environment, envResp := noteEnvironment(h.db, h.logger, tenantID.(uint), invoice)
	if envResp != nil {
		return *envResp
	}

	debitNote := &billing_models.DebitNote{
		InvoiceID:         invoice.ID,
		EmissionType:      "1",
		EstablishmentCode: invoice.EstablishmentCode,
		EmissionPointCode: invoice.EmissionPointCode,
		Currency:          "DOLAR",
		DocumentCode:      billing_models.DebitNoteDocumentCode,
		IssueDate:         time.Now(),
		SriIssue:          billing_models.SriIssue{SriEnvironment: environment},
		// Like an invoice: created, never queued, until the user sends it.
		Status: billing_models.InvoiceStatusDraft,
	}

	// Each motive's tarifa is derived from its codigoPorcentaje (tabla 17); a
	// tax_rate the client sends must agree with it. Values are rounded to cents.
	var motives []billing_models.DebitNoteMotive
	for _, motiveDTO := range dto.Motives {
		reason := sri_services.SRIText(motiveDTO.Reason)
		if reason == "" {
			return envelope.ErrorResponse(http.StatusBadRequest, "billing.invoice.error.invalid_payload", core_errors.ErrBillingInvalidRequest)
		}
		tax, err := sri_services.ResolveItemTax(motiveDTO.TaxCode, motiveDTO.TaxPercentageCode, "", "", 0)
		if err != nil {
			return envelope.ErrorResponse(http.StatusBadRequest, "billing.debit_note.error.invalid_tax", core_errors.ErrBillingInvalidTax)
		}
		if motiveDTO.TaxRate != nil && money.RateBasisPoints(*motiveDTO.TaxRate) != money.RateBasisPoints(tax.TaxRate) {
			return envelope.ErrorResponse(http.StatusBadRequest, "billing.debit_note.error.tax_rate_mismatch", core_errors.ErrBillingDebitNoteTaxRateMismatch)
		}
		value := money.Cents(motiveDTO.Value)
		if value <= 0 {
			return envelope.ErrorResponse(http.StatusBadRequest, "billing.invoice.error.invalid_payload", core_errors.ErrBillingInvalidRequest)
		}
		motives = append(motives, billing_models.DebitNoteMotive{
			Reason:            reason,
			Value:             money.Float(value),
			TaxCode:           tax.TaxCode,
			TaxPercentageCode: tax.TaxPercentageCode,
			TaxRate:           tax.TaxRate,
		})
	}

	// Same calculation as the XML and the RIDE.
	amounts, amountsErr := sri_services.DebitNoteAmounts(billing_models.DebitNote{Motives: motives})
	if amountsErr != nil {
		return envelope.ErrorResponse(http.StatusBadRequest, "billing.debit_note.error.invalid_tax", core_errors.ErrBillingInvalidTax)
	}
	debitNote.Motives = motives
	debitNote.Subtotal = money.Float(amounts.Subtotal)
	debitNote.TaxTotal = money.Float(amounts.TaxTotal)
	debitNote.Total = money.Float(amounts.Total)

	err := db.Transaction(func(tx *gorm.DB) error {
		debitNote.TenantID = tenantID.(uint)

		if _, seqErr := debitNote.GenerateSequential(tx); seqErr != nil {
			return seqErr
		}

		return tx.Create(debitNote).Error
	})

	if err != nil {
		h.logger.Error("Failed to create DebitNote", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "billing.debit_note.error.create_failed", core_errors.ErrBillingDebitNoteCreateError)
	}

	return envelope.SuccessResponse(debitNote, "billing.debit_note.create.success")
}

func (h *DebitNoteHandler) GetAllDebitNotes(c *gin.Context) envelope.Response {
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

	baseQuery := db.Model(&billing_models.DebitNote{})
	if search != "" {
		like := "%" + search + "%"
		baseQuery = baseQuery.Where("sequential ILIKE ? OR status ILIKE ?", like, like)
	}
	if status := c.Query("status"); status != "" {
		baseQuery = baseQuery.Where("status IN ?", strings.Split(status, ","))
	}

	var total int64
	if err := baseQuery.Count(&total).Error; err != nil {
		h.logger.Error("Failed to count debit notes", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "billing.debit_notes.error.fetch_failed", core_errors.ErrInternal)
	}

	var debitNotes []billing_models.DebitNote
	if err := baseQuery.Preload("Invoice").Preload("Invoice.Patient").Preload("Motives").Order("created_at DESC").Limit(limit).Offset(offset).Find(&debitNotes).Error; err != nil {
		h.logger.Error("Failed to fetch debit notes", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "billing.debit_notes.error.fetch_failed", core_errors.ErrInternal)
	}

	return envelope.PagedSuccessResponse(debitNotes, int(total), page, limit, "billing.debit_notes.fetch.success")
}

func (h *DebitNoteHandler) SRIDebitNoteProcessing(c *gin.Context) envelope.Response {
	return enqueueSriDocument(c, h.db, h.logger, h.sriDocuments, sri_document.DebitNote)
}

// MultipleSRIDebitNoteProcessing queues every listed debit note it can, with
// the invoices' batch contract (see enqueueSriBatch).
func (h *DebitNoteHandler) MultipleSRIDebitNoteProcessing(c *gin.Context) envelope.Response {
	return enqueueSriBatch(c, h.db, h.logger, h.sriDocuments, sri_document.DebitNote)
}

func debitNoteNotFound() envelope.Response {
	return envelope.ErrorResponse(http.StatusNotFound, "billing.debit_note.error.not_found", core_errors.ErrBillingDebitNoteNotFound)
}

// DownloadDebitNoteRide serves an authorized debit note's RIDE PDF.
func (h *DebitNoteHandler) DownloadDebitNoteRide(c *gin.Context) {
	serveNoteRide(c, h.db, h.logger, h.sriDocuments, sri_document.DebitNote, debitNoteNotFound(), "nota_debito", sri_document.DebitNoteRide)
}

// DownloadDebitNoteXML serves the SRI's authorized XML of an authorized debit note.
func (h *DebitNoteHandler) DownloadDebitNoteXML(c *gin.Context) {
	serveAuthorizedXML(c, h.db, h.logger, h.sriDocuments, sri_document.DebitNote, debitNoteNotFound())
}
