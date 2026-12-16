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

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type CreditNoteHandler struct {
	db           *gorm.DB
	logger       *zap.Logger
	sriDocuments *sri_document.Lifecycle
}

func NewCreditNoteHandler(db *gorm.DB, logger *zap.Logger, sriDocuments *sri_document.Lifecycle) *CreditNoteHandler {
	return &CreditNoteHandler{db: db, logger: logger, sriDocuments: sriDocuments}
}

func (h *CreditNoteHandler) CreateCreditNote(c *gin.Context) envelope.Response {
	tenantID, exists := c.Get("tenant_id")
	if !exists {
		return envelope.ErrorResponse(http.StatusUnauthorized, "billing.invoice.error.tenant_not_found", core_errors.ErrTenantNotFound)
	}
	db := tenantdb.For(c, h.db)

	var dto billing_dto.CreateCreditNoteDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		h.logger.Error("Failed to bind CreateCreditNote DTO", zap.Error(err))
		return envelope.ErrorResponse(http.StatusBadRequest, "billing.invoice.error.invalid_payload", core_errors.ErrBillingInvalidRequest)
	}
	if sri_services.SRIText(dto.Reason) == "" {
		return envelope.ErrorResponse(http.StatusBadRequest, "billing.invoice.error.invalid_payload", core_errors.ErrBillingInvalidRequest)
	}

	var invoice billing_models.Invoice
	if err := db.Preload("Items").First(&invoice, dto.InvoiceID).Error; err != nil {
		return envelope.ErrorResponse(http.StatusNotFound, "billing.invoice.error.not_found", core_errors.ErrBillingInvoiceNotFound)
	}
	if invoice.Status != billing_models.InvoiceStatusAuthorized {
		return envelope.ErrorResponse(http.StatusBadRequest, "billing.credit_note.error.invoice_not_authorized", core_errors.ErrBillingInvoiceNotAuthorized)
	}
	if resp := refuseFinalConsumerNote(db, invoice); resp != nil {
		return *resp
	}
	environment, envResp := noteEnvironment(h.db, h.logger, tenantID.(uint), invoice)
	if envResp != nil {
		return *envResp
	}

	creditNote := &billing_models.CreditNote{
		InvoiceID:         invoice.ID,
		EmissionType:      "1",
		EstablishmentCode: invoice.EstablishmentCode,
		EmissionPointCode: invoice.EmissionPointCode,
		Currency:          "DOLAR",
		DocumentCode:      billing_models.CreditNoteDocumentCode,
		Reason:            sri_services.SRIText(dto.Reason),
		IssueDate:         time.Now(),
		SriIssue:          billing_models.SriIssue{SriEnvironment: environment},
		// Like an invoice: created, never queued, until the user sends it.
		Status: billing_models.InvoiceStatusDraft,
	}

	// Each line credits a product of the invoice at the invoice's price and
	// tax (frozen when the invoice was issued), never the catalog's current
	// ones: the credit note corrects what was billed.
	billed := billedProducts(invoice.Items)
	for _, itemDTO := range dto.Items {
		if _, ok := billed[itemDTO.ProductID]; !ok {
			return envelope.ErrorResponse(http.StatusBadRequest, "billing.credit_note.error.item_not_in_invoice", core_errors.ErrBillingCreditNoteItemNotInvoiced)
		}
		if itemDTO.Discount < 0 {
			return envelope.ErrorResponse(http.StatusBadRequest, "billing.invoice.error.invalid_payload", core_errors.ErrBillingInvalidRequest)
		}
	}

	err := db.Transaction(func(tx *gorm.DB) error {
		creditNote.TenantID = tenantID.(uint)

		// The invoice row is locked so two credit notes created at once cannot
		// both fit in what is left to credit; the lines are priced here because
		// the last units of a product take what the earlier notes left.
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&billing_models.Invoice{}, invoice.ID).Error; err != nil {
			return err
		}
		done, err := creditedSoFar(tx, invoice.ID)
		if err != nil {
			return err
		}
		items, lines, err := creditLines(billed, done, dto.Items)
		if err != nil {
			return err
		}
		// Same calculation as the XML and the RIDE.
		amounts, err := sri_services.ComputeAmounts(lines)
		if err != nil {
			return fmt.Errorf("%w: %w", errCreditInvalidTax, err)
		}
		if err := checkCreditAmount(invoice, done, amounts.Subtotal); err != nil {
			return err
		}
		for i := range items {
			applyLineAmounts(&items[i].Discount, &items[i].Subtotal, &items[i].TaxAmount, &items[i].Total, amounts.Lines[i])
		}
		creditNote.Items = items
		creditNote.Subtotal = money.Float(amounts.Subtotal)
		creditNote.TaxTotal = money.Float(amounts.TaxTotal)
		creditNote.Total = money.Float(amounts.Total)

		if _, seqErr := creditNote.GenerateSequential(tx); seqErr != nil {
			return seqErr
		}

		return tx.Create(creditNote).Error
	})

	switch {
	case errors.Is(err, errCreditQuantityExceeded):
		return envelope.ErrorResponse(http.StatusConflict, "billing.credit_note.error.quantity_exceeded", core_errors.ErrBillingCreditNoteQuantityExceeded)
	case errors.Is(err, errCreditTotalExceeded):
		return envelope.ErrorResponse(http.StatusConflict, "billing.credit_note.error.total_exceeded", core_errors.ErrBillingCreditNoteTotalExceeded)
	case errors.Is(err, errCreditInvalidTax):
		h.logger.Warn("Items of one tax group have different rates", zap.Error(err))
		return envelope.ErrorResponse(http.StatusBadRequest, "billing.invoice.error.invalid_item_tax", core_errors.ErrBillingInvalidTax)
	case err != nil:
		h.logger.Error("Failed to create CreditNote", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "billing.credit_note.error.create_failed", core_errors.ErrBillingCreditNoteCreateError)
	}

	return envelope.SuccessResponse(creditNote, "billing.credit_note.create.success")
}

func (h *CreditNoteHandler) GetAllCreditNotes(c *gin.Context) envelope.Response {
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

	baseQuery := db.Model(&billing_models.CreditNote{})
	if search != "" {
		like := "%" + search + "%"
		baseQuery = baseQuery.Where("sequential ILIKE ? OR status ILIKE ?", like, like)
	}
	if status := c.Query("status"); status != "" {
		baseQuery = baseQuery.Where("status IN ?", strings.Split(status, ","))
	}

	var total int64
	if err := baseQuery.Count(&total).Error; err != nil {
		h.logger.Error("Failed to count credit notes", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "billing.credit_notes.error.fetch_failed", core_errors.ErrInternal)
	}

	var creditNotes []billing_models.CreditNote
	if err := baseQuery.Preload("Invoice").Preload("Invoice.Patient").Order("created_at DESC").Limit(limit).Offset(offset).Find(&creditNotes).Error; err != nil {
		h.logger.Error("Failed to fetch credit notes", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "billing.credit_notes.error.fetch_failed", core_errors.ErrInternal)
	}

	return envelope.PagedSuccessResponse(creditNotes, int(total), page, limit, "billing.credit_notes.fetch.success")
}

func (h *CreditNoteHandler) SRICreditNoteProcessing(c *gin.Context) envelope.Response {
	return enqueueSriDocument(c, h.db, h.logger, h.sriDocuments, sri_document.CreditNote)
}

// MultipleSRICreditNoteProcessing queues every listed credit note it can,
// with the invoices' batch contract (see enqueueSriBatch).
func (h *CreditNoteHandler) MultipleSRICreditNoteProcessing(c *gin.Context) envelope.Response {
	return enqueueSriBatch(c, h.db, h.logger, h.sriDocuments, sri_document.CreditNote)
}

func creditNoteNotFound() envelope.Response {
	return envelope.ErrorResponse(http.StatusNotFound, "billing.credit_note.error.not_found", core_errors.ErrBillingCreditNoteNotFound)
}

// DownloadCreditNoteRide serves an authorized credit note's RIDE PDF.
func (h *CreditNoteHandler) DownloadCreditNoteRide(c *gin.Context) {
	serveNoteRide(c, h.db, h.logger, h.sriDocuments, sri_document.CreditNote, creditNoteNotFound(), "nota_credito", sri_document.CreditNoteRide)
}

// DownloadCreditNoteXML serves the SRI's authorized XML of an authorized credit note.
func (h *CreditNoteHandler) DownloadCreditNoteXML(c *gin.Context) {
	serveAuthorizedXML(c, h.db, h.logger, h.sriDocuments, sri_document.CreditNote, creditNoteNotFound())
}
