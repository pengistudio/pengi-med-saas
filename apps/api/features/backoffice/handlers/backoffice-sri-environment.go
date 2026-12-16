package backoffice_handlers

import (
	"net/http"
	"strings"

	"pengi-med-saas/core/config"
	"pengi-med-saas/core/envelope"
	core_errors "pengi-med-saas/core/errors"
	company_models "pengi-med-saas/features/companies/models"
	tenant_models "pengi-med-saas/features/tenants/models"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// UpdateSriEnvironmentRequest moves a company between the SRI ambientes.
// Moving to producción needs ConfirmTaxID: the company's RUC typed exactly,
// so it is never done by mistake; it also proves the RUC is set.
type UpdateSriEnvironmentRequest struct {
	Environment  string `json:"environment" binding:"required"` // "test" | "prod"
	ConfirmTaxID string `json:"confirm_tax_id"`
}

// UpdateSriEnvironment sets the ambiente the company's new documents are
// issued in (docs/adr/0006-ambiente-sri-por-tenant.md). It is the only way to
// change it: no clinic permission reaches it. Documents already created keep
// their own ambiente; drafts created in pruebas stay in pruebas. The
// backoffice audit trail records who did it.
func (h *BackofficeCompanyHandler) UpdateSriEnvironment(c *gin.Context) envelope.Response {
	var company company_models.Company
	if err := h.db.First(&company, c.Param("id")).Error; err != nil {
		return envelope.ErrorResponse(http.StatusNotFound, "company.not_found", core_errors.ErrCompanyNotFound)
	}
	var req UpdateSriEnvironmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrBackofficeInvalidRequest)
	}
	env := strings.ToLower(strings.TrimSpace(req.Environment))
	if env != tenant_models.SriEnvironmentTest && env != tenant_models.SriEnvironmentProd {
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrBackofficeInvalidRequest)
	}

	var tenant tenant_models.Tenant
	if err := h.db.First(&tenant, company.TenantID).Error; err != nil {
		return envelope.ErrorResponse(http.StatusNotFound, "company.not_found", core_errors.ErrCompanyNotFound)
	}
	if env == tenant_models.SriEnvironmentProd {
		ruc := strings.TrimSpace(tenant.TaxID)
		if !config.ValidRUC(ruc) {
			return envelope.ErrorResponse(http.StatusUnprocessableEntity, "backoffice.company.sri_environment.error.no_ruc", core_errors.ErrBackofficeSriEnvNoRUC)
		}
		if strings.TrimSpace(req.ConfirmTaxID) != ruc {
			return envelope.ErrorResponse(http.StatusBadRequest, "backoffice.company.sri_environment.error.confirmation", core_errors.ErrBackofficeSriEnvConfirmation)
		}
	}

	if err := h.db.Model(&tenant_models.Tenant{}).Where("id = ?", tenant.ID).Update("sri_environment", env).Error; err != nil {
		h.logger.Error("Failed to update the SRI environment", zap.Uint("tenant_id", tenant.ID), zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
	}
	h.logger.Info("SRI environment changed", zap.Uint("company_id", company.ID), zap.Uint("tenant_id", tenant.ID),
		zap.String("from", tenant.SriEnvironment), zap.String("to", env))

	h.db.Preload("Tenant").First(&company, company.ID)
	return envelope.SuccessResponse(company, "backoffice.company.sri_environment.update.success")
}
