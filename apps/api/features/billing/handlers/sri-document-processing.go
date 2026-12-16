package billing_handlers

import (
	"errors"
	"net/http"
	"pengi-med-saas/core/tenantdb"
	"strconv"

	"pengi-med-saas/core/envelope"
	core_errors "pengi-med-saas/core/errors"
	billing_dto "pengi-med-saas/features/billing/dto"
	sri_document "pengi-med-saas/features/billing/sri-document"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// enqueueSriDocument requests SRI processing of the :id document of kind for the
// current tenant. The lifecycle decides what processing means for its status.
func enqueueSriDocument(c *gin.Context, db *gorm.DB, logger *zap.Logger, docs *sri_document.Lifecycle, kind sri_document.Kind) envelope.Response {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		return envelope.ErrorResponse(http.StatusBadRequest, "billing.invoice.error.invalid_id", core_errors.ErrBillingInvalidRequest)
	}

	err = docs.Enqueue(tenantdb.For(c, db), kind, id)
	if err == nil {
		return envelope.SuccessResponse(nil, "billing.invoice.processing.queued")
	}
	resp := enqueueErrorResponse(err)
	if resp.Code >= http.StatusInternalServerError {
		logger.Error("Failed to enqueue SRI document", zap.String("kind", kind.Name), zap.Uint64("id", id), zap.Error(err))
	}
	return resp
}

// enqueueSriBatch queues every document of kind listed in id_list it can and
// answers, per document, whether it was queued or why not (see
// BatchQueueResult). At least one queued: 200, message "queued" when all were,
// "partial" otherwise. None queued because every one is already authorized:
// 200 too, message "all_authorized", queued 0 and each result an error
// E-BILL-037 (nothing to fix, nothing to send; before, a 409 E-BILL-036).
// None queued for any other cause: an error, the tenant-wide cause when there
// is one (expired signature, no address) so the user knows what to fix, else
// 409 E-BILL-036. Invoices, credit notes and debit notes share it
// (*/sri/process-batch).
func enqueueSriBatch(c *gin.Context, db *gorm.DB, logger *zap.Logger, docs *sri_document.Lifecycle, kind sri_document.Kind) envelope.Response {
	var idList billing_dto.InvoiceIDListDTO
	if err := c.ShouldBindJSON(&idList); err != nil || len(idList.IDList) == 0 {
		return envelope.ErrorResponse(http.StatusBadRequest, "billing.invoice.error.invalid_payload", core_errors.ErrBillingInvalidRequest)
	}

	tenantDB := tenantdb.For(c, db)
	result := billing_dto.BatchQueueResult{Results: make([]billing_dto.BatchQueueItem, 0, len(idList.IDList))}
	var signatureExpired, missingAddress, internal bool
	allAuthorized := true
	for _, id := range idList.IDList {
		err := docs.Enqueue(tenantDB, kind, id)
		item := billing_dto.BatchQueueItem{ID: id, Status: billing_dto.BatchQueued}
		if err != nil {
			resp := enqueueErrorResponse(err)
			appErr, _ := resp.Data.(core_errors.AppError)
			item = billing_dto.BatchQueueItem{ID: id, Status: billing_dto.BatchError, Message: resp.Message, ErrorCode: appErr.ErrorCode}
			if !errors.Is(err, sri_document.ErrAlreadyAuthorized) {
				allAuthorized = false
			}
			switch {
			case errors.Is(err, sri_document.ErrSignatureExpired):
				signatureExpired = true
			case errors.Is(err, sri_document.ErrMissingAddress):
				missingAddress = true
			case resp.Code >= http.StatusInternalServerError:
				internal = true
				logger.Error("Failed to enqueue SRI document", zap.String("kind", kind.Name), zap.Uint64("id", id), zap.Error(err))
			}
			result.Failed++
		} else {
			result.Queued++
		}
		result.Results = append(result.Results, item)
	}

	switch {
	case result.Failed == 0:
		return envelope.SuccessResponse(result, "billing.invoices.processing.queued")
	case result.Queued > 0:
		return envelope.SuccessResponse(result, "billing.invoices.processing.partial")
	case allAuthorized:
		return envelope.SuccessResponse(result, "billing.invoices.processing.all_authorized")
	case signatureExpired:
		return envelope.ErrorResponse(http.StatusBadRequest, "billing.sri.error.signature_expired", core_errors.ErrBillingSignatureExpired)
	case missingAddress:
		return envelope.ErrorResponse(http.StatusBadRequest, "billing.sri.error.missing_address", core_errors.ErrBillingMissingAddress)
	case internal:
		return envelope.ErrorResponse(http.StatusInternalServerError, "billing.invoice.error.enqueue_failed", core_errors.ErrInternal)
	default:
		return envelope.ErrorResponse(http.StatusConflict, "billing.invoices.processing.none_queued", core_errors.ErrBillingNothingQueued)
	}
}

// enqueueErrorResponse is the answer to a refused Enqueue: the same message
// and code for one document (*/sri/process) and for each document of a batch.
func enqueueErrorResponse(err error) envelope.Response {
	switch {
	case errors.Is(err, sri_document.ErrNotFound):
		return envelope.ErrorResponse(http.StatusNotFound, "billing.invoice.error.not_found", core_errors.ErrBillingInvoiceNotFound)
	case errors.Is(err, sri_document.ErrAlreadyAuthorized):
		return envelope.ErrorResponse(http.StatusBadRequest, "billing.invoice.error.already_authorized", core_errors.ErrBillingAlreadyAuthorized)
	case errors.Is(err, sri_document.ErrSignatureExpired):
		return envelope.ErrorResponse(http.StatusBadRequest, "billing.sri.error.signature_expired", core_errors.ErrBillingSignatureExpired)
	case errors.Is(err, sri_document.ErrMissingAddress):
		return envelope.ErrorResponse(http.StatusBadRequest, "billing.sri.error.missing_address", core_errors.ErrBillingMissingAddress)
	default:
		return envelope.ErrorResponse(http.StatusInternalServerError, "billing.invoice.error.enqueue_failed", core_errors.ErrInternal)
	}
}
