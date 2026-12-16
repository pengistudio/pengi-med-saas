package billing_handlers

import (
	"net/http"

	"pengi-med-saas/core/envelope"
	core_errors "pengi-med-saas/core/errors"
	billing_models "pengi-med-saas/features/billing/models"
	tenant_models "pengi-med-saas/features/tenants/models"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// issueEnvironment is the ambiente a new document of tenantID is created in:
// the tenant's current SriEnvironment (docs/adr/0006-ambiente-sri-por-tenant.md).
// It is frozen on the document and picks its sequential counter.
func issueEnvironment(db *gorm.DB, logger *zap.Logger, tenantID uint) (string, *envelope.Response) {
	var tenant tenant_models.Tenant
	if err := db.Select("id", "sri_environment").First(&tenant, tenantID).Error; err != nil {
		logger.Error("Failed to load tenant SRI environment", zap.Uint("tenant_id", tenantID), zap.Error(err))
		resp := envelope.ErrorResponse(http.StatusNotFound, "billing.invoice.error.tenant_not_found", core_errors.ErrTenantNotFound)
		return "", &resp
	}
	return tenant_models.NormalizeSriEnvironment(tenant.SriEnvironment), nil
}

// noteEnvironment is the ambiente of a new nota on invoice: the tenant's, which
// must be the invoice's own. A nota on a pruebas invoice after the tenant moved
// to producción (or the reverse) would modify a document the other SRI
// ambiente never received, so it is refused.
func noteEnvironment(db *gorm.DB, logger *zap.Logger, tenantID uint, invoice billing_models.Invoice) (string, *envelope.Response) {
	env, resp := issueEnvironment(db, logger, tenantID)
	if resp != nil {
		return "", resp
	}
	if tenant_models.NormalizeSriEnvironment(invoice.SriEnvironment) != env {
		r := envelope.ErrorResponse(http.StatusConflict, "billing.note.error.environment_mismatch", core_errors.ErrBillingEnvironmentMismatch)
		return "", &r
	}
	return env, nil
}
