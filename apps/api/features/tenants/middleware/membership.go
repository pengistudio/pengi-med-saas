package tenant_middleware

import (
	tenant_models "pengi-med-saas/features/tenants/models"
	user_models "pengi-med-saas/features/users/models"

	"gorm.io/gorm"
)

// tenantMembership is a tenant and the caller's place in it. EnvironmentID and
// CompanyID are nil when the user holds no role in any of its companies.
type tenantMembership struct {
	ID            uint
	RequireMFA    bool
	EnvironmentID *uint
	CompanyID     *uint
}

// findMembership looks up the tenant by slug together with the user's
// Environment in it, in one query: this runs on every tenant request. The
// error is non-nil when the tenant doesn't exist or the query fails.
func findMembership(db *gorm.DB, slug string, userID int64) (tenantMembership, error) {
	// Joined as a unit: a company the user has no role in must not produce a row.
	memberships := db.Model(&user_models.Environment{}).
		Select("environments.id AS environment_id, environments.company_id AS company_id, companies.tenant_id AS tenant_id").
		Joins("JOIN companies ON companies.id = environments.company_id AND companies.deleted_at IS NULL").
		Where("environments.user_id = ?", userID)

	var found tenantMembership
	err := db.Model(&tenant_models.Tenant{}).
		Select("tenants.id, tenants.require_mfa, membership.environment_id, membership.company_id").
		Joins("LEFT JOIN (?) AS membership ON membership.tenant_id = tenants.id", memberships).
		Where("tenants.slug = ?", slug).
		// A user with several roles in the clinic always gets the oldest one.
		Order("membership.environment_id").
		Take(&found).Error
	return found, err
}
