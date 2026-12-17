package billing_handlers

import (
	"net/http"
	"time"

	"pengi-med-saas/core/envelope"
	core_errors "pengi-med-saas/core/errors"
	"pengi-med-saas/core/tenantdb"
	"pengi-med-saas/core/tenantfiles"
	tenant_models "pengi-med-saas/features/tenants/models"
	tenant_services "pengi-med-saas/features/tenants/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// ReadinessHandler answers whether the clinic can issue comprobantes now.
type ReadinessHandler struct {
	db     *gorm.DB
	logger *zap.Logger
	files  tenantfiles.Store // where the tenant's P12 lives (the lifecycle's store)
}

func NewReadinessHandler(db *gorm.DB, logger *zap.Logger, files tenantfiles.Store) *ReadinessHandler {
	return &ReadinessHandler{db: db, logger: logger, files: files}
}

// GetReadiness returns the readiness checklist (tenant_services.Readiness):
// signature, issuer data, establecimiento / punto de emisión and ambiente.
// Any billing reader may see it: it holds codes and dates, never the
// certificate, its password or its path.
func (h *ReadinessHandler) GetReadiness(c *gin.Context) envelope.Response {
	var tenant tenant_models.Tenant
	if err := h.db.First(&tenant, tenantdb.TenantID(c)).Error; err != nil {
		return envelope.ErrorResponse(http.StatusNotFound, "error.not_found", core_errors.ErrTenantNotFound)
	}
	now := time.Now()
	readiness := tenant_services.Evaluate(tenant, h.files, now)
	if !tenant_models.IsSriProduction(tenant.SriEnvironment) {
		// What the clinic administrator still needs to move to production;
		// POST /tenants/sri/production checks it again.
		eligibility, err := tenant_services.EvaluateProductionEligibility(tenantdb.For(c, h.db), tenant, now)
		if err != nil {
			h.logger.Error("Failed to evaluate the SRI production eligibility", zap.Uint("tenant_id", tenant.ID), zap.Error(err))
			return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
		}
		readiness.Production = &eligibility
	}
	return envelope.SuccessResponse(readiness, "billing.readiness.fetch.success")
}
