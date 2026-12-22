package tenant_middleware

import (
	"net/http"
	"pengi-med-saas/core/envelope"
	core_errors "pengi-med-saas/core/errors"
	auth_middleware "pengi-med-saas/features/users/middleware"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func TenantMiddleware(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		slug := c.GetHeader("X-Tenant-Slug")

		if slug == "" {
			envelope.Abort(c, envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrInvalidRequest))
			return
		}

		// An unknown slug is a 404 even without a user, so the lookup runs
		// first and the user is checked after it.
		userID, _, authenticated := auth_middleware.GetUserFromContext(c)
		tenant, err := findMembership(db, slug, userID)
		if err != nil {
			envelope.Abort(c, envelope.ErrorResponse(http.StatusNotFound, "error.not_found", core_errors.ErrTenantNotFound))
			return
		}
		if !authenticated {
			envelope.Abort(c, envelope.ErrorResponse(http.StatusUnauthorized, "error.unauthorized", core_errors.ErrAuthInvalidRequest))
			return
		}
		// The slug comes from a client header: only trust it for users who hold
		// a role (Environment) in the tenant's company.
		if tenant.EnvironmentID == nil || tenant.CompanyID == nil {
			envelope.Abort(c, envelope.ErrorResponse(http.StatusForbidden, "tenant.error.forbidden", core_errors.ErrTenantForbidden))
			return
		}

		// The clinic requires two-step verification: a user without one is
		// sent to enrol. Enrolment (/users/me/2fa, /users/me/passkeys) is not
		// behind this middleware, so it stays reachable. Only clinics with
		// the policy pay for the lookup.
		if tenant.RequireMFA {
			hasMFA, err := HasMFA(db, uint(userID))
			if err != nil {
				envelope.Abort(c, envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal))
				return
			}
			if !hasMFA {
				envelope.Abort(c, envelope.ErrorResponse(http.StatusForbidden, "tenant.security.mfa_required", core_errors.ErrAuthMFARequired))
				return
			}
		}

		c.Set("tenant_id", tenant.ID)
		c.Set("company_id", *tenant.CompanyID)
		c.Set("environment_id", *tenant.EnvironmentID)
		c.Next()
	}
}

func TenantScope(c *gin.Context) func(db *gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		tenantID := c.GetUint("tenant_id")
		userID, _, _ := auth_middleware.GetUserFromContext(c)

		return db.Set("audit_tenant_id", tenantID).
			Set("audit_user_id", userID).
			Where("tenant_id = ?", tenantID)
	}
}

// AuditScope inyecta información de auditoría sin aplicar condicionales WHERE.
// Útil para db.Create()
func AuditScope(c *gin.Context) func(db *gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		tenantID := c.GetUint("tenant_id")
		userID, _, _ := auth_middleware.GetUserFromContext(c)

		return db.Set("audit_tenant_id", tenantID).
			Set("audit_user_id", userID)
	}
}
