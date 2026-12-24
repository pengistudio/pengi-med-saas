package tenant_handlers

import (
	"net/http"
	"net/mail"
	"unicode/utf8"

	"pengi-med-saas/core/envelope"
	core_errors "pengi-med-saas/core/errors"
	"pengi-med-saas/core/tenantdb"
	tenant_dto "pengi-med-saas/features/tenants/dto"
	tenant_models "pengi-med-saas/features/tenants/models"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// Longest contact values accepted, in characters.
const (
	maxOfficeAddress = 300 // same as the SRI address
	maxCity          = 100
	maxContactPhone  = 50 // room for two numbers
	maxContactEmail  = 254
)

// GetContact returns the contact data printed on the clinical documents.
func (h *TenantHandler) GetContact(c *gin.Context) envelope.Response {
	contact, errResp := h.contact(c)
	if errResp != nil {
		return *errResp
	}
	return envelope.SuccessResponse(contact, "tenant.contact.fetch.success")
}

// UpdateContact replaces the contact data printed on the clinical documents.
// Already signed documents keep what they were signed with.
func (h *TenantHandler) UpdateContact(c *gin.Context) envelope.Response {
	var dto tenant_dto.UpdateContactDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrInvalidRequest)
	}
	dto.Trim()
	if utf8.RuneCountInString(*dto.OfficeAddress) > maxOfficeAddress || utf8.RuneCountInString(*dto.City) > maxCity ||
		utf8.RuneCountInString(*dto.ContactPhone) > maxContactPhone || utf8.RuneCountInString(*dto.ContactEmail) > maxContactEmail {
		return envelope.ErrorResponse(http.StatusBadRequest, "tenant.contact.too_long", core_errors.ErrInvalidRequest)
	}
	if email := *dto.ContactEmail; email != "" {
		// The equality rejects the "Name <a@b.ec>" form ParseAddress accepts.
		if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email {
			return envelope.ErrorResponse(http.StatusBadRequest, "tenant.contact.email.invalid", core_errors.ErrInvalidRequest)
		}
	}

	// tenants is the tenant table itself (no tenant_id column): by primary
	// key, and only these columns.
	if err := h.db.Model(&tenant_models.Tenant{}).Where("id = ?", tenantdb.TenantID(c)).Updates(map[string]any{
		"office_address": *dto.OfficeAddress,
		"city":           *dto.City,
		"contact_phone":  *dto.ContactPhone,
		"contact_email":  *dto.ContactEmail,
	}).Error; err != nil {
		h.logger.Error("Failed to save the clinic's contact data", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
	}

	contact, errResp := h.contact(c)
	if errResp != nil {
		return *errResp
	}
	return envelope.SuccessResponse(contact, "tenant.contact.update.success")
}

// contact reads the contact data of the request's tenant.
func (h *TenantHandler) contact(c *gin.Context) (tenant_dto.ContactDTO, *envelope.Response) {
	var t tenant_models.Tenant
	if err := h.db.Select("id", "address", "office_address", "city", "contact_phone", "contact_email").
		Where("id = ?", tenantdb.TenantID(c)).Limit(1).Find(&t).Error; err != nil {
		h.logger.Error("Failed to read the clinic's contact data", zap.Error(err))
		resp := envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
		return tenant_dto.ContactDTO{}, &resp
	}
	if t.ID == 0 {
		resp := envelope.ErrorResponse(http.StatusNotFound, "error.not_found", core_errors.ErrTenantNotFound)
		return tenant_dto.ContactDTO{}, &resp
	}
	return tenant_dto.ContactDTO{
		OfficeAddress: t.OfficeAddress, City: t.City, ContactPhone: t.ContactPhone, ContactEmail: t.ContactEmail,
		RegisteredAddress: t.Address,
	}, nil
}
