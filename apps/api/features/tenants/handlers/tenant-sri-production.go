package tenant_handlers

import (
	"errors"
	"net/http"
	"time"

	"pengi-med-saas/core/envelope"
	core_errors "pengi-med-saas/core/errors"
	"pengi-med-saas/core/tenantdb"
	tenant_models "pengi-med-saas/features/tenants/models"
	tenant_services "pengi-med-saas/features/tenants/services"
	auth_middleware "pengi-med-saas/features/users/middleware"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// PromoteSriProductionRequest confirms the move by typing the company's RUC.
// There is no environment field: this endpoint only goes from test to prod.
type PromoteSriProductionRequest struct {
	ConfirmTaxID string `json:"confirm_tax_id"`
}

// PromoteSriProduction moves the caller's clinic from the SRI test
// environment to production (docs/adr/0006-ambiente-sri-por-tenant.md). The
// tenant is the request's own (tenantdb.TenantID), never one from the body.
// It needs a valid RUC, a P12 uploaded and not expired, one comprobante
// authorized in pruebas and the RUC typed exactly. There is no way back from
// the clinic: returning to test is a backoffice operation.
func (h *TenantHandler) PromoteSriProduction(c *gin.Context) envelope.Response {
	tenantID := tenantdb.TenantID(c)
	var tenant tenant_models.Tenant
	if tenantID == 0 || h.db.First(&tenant, tenantID).Error != nil {
		return envelope.ErrorResponse(http.StatusNotFound, "error.not_found", core_errors.ErrTenantNotFound)
	}
	if tenant_models.IsSriProduction(tenant.SriEnvironment) {
		return envelope.ErrorResponse(http.StatusConflict, "billing.readiness.production.error.already", core_errors.ErrTenantSriAlreadyProduction)
	}
	var req PromoteSriProductionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrInvalidRequest)
	}

	eligibility, err := tenant_services.EvaluateProductionEligibility(tenantdb.For(c, h.db), tenant, time.Now())
	if err != nil {
		h.logger.Error("Failed to evaluate the SRI production eligibility", zap.Uint("tenant_id", tenantID), zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
	}
	if !eligibility.Eligible {
		return envelope.ErrorResponse(http.StatusUnprocessableEntity, "billing.readiness.production.error.not_eligible", core_errors.ErrTenantSriProductionNotEligible)
	}
	if err := tenant_services.ConfirmProduction(tenant, req.ConfirmTaxID); err != nil {
		// The RUC was already validated by the eligibility gates: a failure
		// here is a confirmation that does not match.
		return envelope.ErrorResponse(http.StatusBadRequest, "billing.readiness.production.error.confirmation", core_errors.ErrTenantSriProductionConfirmation)
	}

	switch err := tenant_services.PromoteToProduction(h.db, tenantID); {
	case errors.Is(err, tenant_services.ErrAlreadyProduction):
		return envelope.ErrorResponse(http.StatusConflict, "billing.readiness.production.error.already", core_errors.ErrTenantSriAlreadyProduction)
	case err != nil:
		h.logger.Error("Failed to move the tenant to the SRI production environment", zap.Uint("tenant_id", tenantID), zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
	}

	userID, _, _ := auth_middleware.GetUserFromContext(c)
	h.logger.Info("SRI environment changed by the clinic", zap.Uint("tenant_id", tenantID), zap.Int64("user_id", userID),
		zap.String("from", tenant_models.SriEnvironmentTest), zap.String("to", tenant_models.SriEnvironmentProd))

	return envelope.SuccessResponse(gin.H{"environment": tenant_services.EnvironmentProd}, "billing.readiness.production.success")
}
