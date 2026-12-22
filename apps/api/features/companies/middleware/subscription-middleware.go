package subscription_middleware

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"pengi-med-saas/core/envelope"
	core_errors "pengi-med-saas/core/errors"
)

const ContextKeyAllowedPermissions = "allowed_permissions"

// SubscriptionMiddleware verifies that the tenant has an active subscription
// and loads the allowed permission IDs from the plan into the Gin context.
// Must run after TenantMiddleware (requires "tenant_id" in context).
func SubscriptionMiddleware(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID := c.GetUint("tenant_id")
		if tenantID == 0 {
			envelope.Abort(c, envelope.ErrorResponse(http.StatusUnauthorized, "error.unauthorized", core_errors.ErrTenantNotFound))
			return
		}

		allowed, err := subscriptionPermissions(c, db)
		if errors.Is(err, errNoCompany) {
			envelope.Abort(c, envelope.ErrorResponse(http.StatusForbidden, "company.not_found", core_errors.ErrCompanyNotFound))
			return
		}
		if err != nil {
			// E-BO-007 on a 403 is what the web app reads as "subscription expired".
			envelope.Abort(c, envelope.ErrorResponse(http.StatusForbidden, "subscription.error.inactive", core_errors.ErrBackofficeSubscriptionNotFound))
			return
		}

		c.Set(ContextKeyAllowedPermissions, allowed)
		c.Next()
	}
}

// GetAllowedPermissions retrieves the subscription permission set from context.
func GetAllowedPermissions(c *gin.Context) map[string]bool {
	val, exists := c.Get(ContextKeyAllowedPermissions)
	if !exists {
		return nil
	}
	perms, _ := val.(map[string]bool)
	return perms
}

// IsPermissionAllowed checks if a specific permission ID is within the subscription's plan.
func IsPermissionAllowed(c *gin.Context, permissionID string) bool {
	perms := GetAllowedPermissions(c)
	if perms == nil {
		return false
	}
	return perms[permissionID]
}

// RequirePermission returns a middleware that checks:
// 1. The permission is included in the active subscription's plan.
// 2. The authenticated user's role (for this company) has the permission.
// Must run after AuthMiddleware, TenantMiddleware, and SubscriptionMiddleware.
func RequirePermission(db *gorm.DB, permissionID string) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 1. Check subscription allows this permission
		if !IsPermissionAllowed(c, permissionID) {
			envelope.Abort(c, envelope.ErrorResponse(http.StatusForbidden, "subscription.error.feature_not_included", core_errors.ErrPermissionNotInPlan))
			return
		}

		checkRolePermission(db, permissionID)(c)
	}
}

// RequireRolePermission returns a middleware that checks ONLY that the
// authenticated user's role (for this company) has the given permission —
// unlike RequirePermission, it does NOT gate on the tenant's subscription
// plan. Use this for basic account administration (e.g. team management)
// that should never be a paid-tier-gated feature.
// Must run after AuthMiddleware and TenantMiddleware.
func RequireRolePermission(db *gorm.DB, permissionID string) gin.HandlerFunc {
	return checkRolePermission(db, permissionID)
}

// RequireAnyPermission is RequirePermission for routes that more than one
// permission opens: it passes when at least one of permissionIDs is both in the
// active subscription's plan and in the caller's role. A permission the plan
// includes but the role lacks (or the other way round) doesn't count.
// Must run after AuthMiddleware, TenantMiddleware, and SubscriptionMiddleware.
func RequireAnyPermission(db *gorm.DB, permissionIDs ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		var inPlan []string
		for _, id := range permissionIDs {
			if IsPermissionAllowed(c, id) {
				inPlan = append(inPlan, id)
			}
		}
		if len(inPlan) == 0 {
			envelope.Abort(c, envelope.ErrorResponse(http.StatusForbidden, "subscription.error.feature_not_included", core_errors.ErrPermissionNotInPlan))
			return
		}

		rolePerms, ok := callerRolePermissions(c, db)
		if !ok {
			envelope.Abort(c, envelope.ErrorResponse(http.StatusForbidden, "tenant.error.forbidden", core_errors.ErrTenantForbidden))
			return
		}
		for _, id := range inPlan {
			if rolePerms[id] {
				c.Next()
				return
			}
		}
		envelope.Abort(c, envelope.ErrorResponse(http.StatusForbidden, "permission.error.insufficient", core_errors.ErrPermissionDenied))
	}
}

// HasPermission is the RequirePermission check as a value, for handlers whose
// required permission depends on the payload (e.g. a cash movement's
// direction): the plan includes permissionID and the caller's role holds it.
// Must run after AuthMiddleware, TenantMiddleware, and SubscriptionMiddleware.
func HasPermission(c *gin.Context, db *gorm.DB, permissionID string) bool {
	if !IsPermissionAllowed(c, permissionID) {
		return false
	}
	rolePerms, ok := callerRolePermissions(c, db)
	return ok && rolePerms[permissionID]
}

// EffectivePermissions is the RequirePermission check for every permission at
// once, for routes that don't run SubscriptionMiddleware: the permissions both
// in the tenant's active subscription (grace period included) and in the
// caller's role. An expired subscription or a missing role yields an empty set.
// Must run after AuthMiddleware and TenantMiddleware.
func EffectivePermissions(c *gin.Context, db *gorm.DB) map[string]bool {
	effective := map[string]bool{}
	planPerms, err := subscriptionPermissions(c, db)
	if err != nil {
		return effective
	}
	rolePerms, ok := callerRolePermissions(c, db)
	if !ok {
		return effective
	}
	for id := range planPerms {
		if rolePerms[id] {
			effective[id] = true
		}
	}
	return effective
}

// callerRolePermissions returns the permission IDs of the caller's role in the
// tenant's company. TenantMiddleware already verified the caller holds this
// Environment; false means it is missing. A successful lookup is kept in c, so
// further checks in the same request don't repeat it; the map is shared, don't
// modify it.
func callerRolePermissions(c *gin.Context, db *gorm.DB) (map[string]bool, bool) {
	environmentID := c.GetUint("environment_id")
	if environmentID == 0 {
		return nil, false
	}
	if val, ok := c.Get(contextKeyRolePermissions); ok {
		if memo, ok := val.(rolePermissions); ok && memo.environmentID == environmentID {
			return memo.permissions, true
		}
	}
	perms, err := environmentPermissions(db, environmentID)
	if err != nil {
		return nil, false
	}
	c.Set(contextKeyRolePermissions, rolePermissions{environmentID: environmentID, permissions: perms})
	return perms, true
}

// checkRolePermission is the shared role-permission lookup used by both
// RequirePermission and RequireRolePermission.
func checkRolePermission(db *gorm.DB, permissionID string) gin.HandlerFunc {
	return func(c *gin.Context) {
		rolePerms, ok := callerRolePermissions(c, db)
		if !ok {
			envelope.Abort(c, envelope.ErrorResponse(http.StatusForbidden, "tenant.error.forbidden", core_errors.ErrTenantForbidden))
			return
		}
		if rolePerms[permissionID] {
			c.Next()
			return
		}
		envelope.Abort(c, envelope.ErrorResponse(http.StatusForbidden, "permission.error.insufficient", core_errors.ErrPermissionDenied))
	}
}
