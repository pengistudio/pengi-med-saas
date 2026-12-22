package subscription_middleware

import (
	"errors"

	"pengi-med-saas/core/tenantdb"
	company_models "pengi-med-saas/features/companies/models"
	company_services "pengi-med-saas/features/companies/services"
	user_models "pengi-med-saas/features/users/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// These lookups run on every authenticated request against a remote database,
// so each one is a single JOIN instead of a chain of Preloads. Rules they share:
//
//   - LEFT JOIN from the subscription/environment: a deleted or empty plan or
//     role still yields a row (with a NULL permission), which is "found, grants
//     nothing", not "missing".
//   - Raw joins get no soft-delete filter from GORM: every joined table carries
//     its own deleted_at IS NULL, and the next join hangs from that table's id,
//     so a deleted feature or role grants nothing.
//   - Nothing is cached across requests: a revocation applies to the next one.

const contextKeyRolePermissions = "caller_role_permissions"

// rolePermissions is callerRolePermissions' per-request memo.
type rolePermissions struct {
	environmentID uint
	permissions   map[string]bool
}

var (
	errNoCompany      = errors.New("the tenant has no company")
	errNoSubscription = errors.New("the company has no active subscription")
	errNoEnvironment  = errors.New("the environment doesn't exist")
)

type permissionRow struct {
	PermissionID *string
}

func permissionSet(rows []permissionRow) map[string]bool {
	set := make(map[string]bool, len(rows))
	for _, row := range rows {
		if row.PermissionID != nil {
			set[*row.PermissionID] = true
		}
	}
	return set
}

// subscriptionPermissions returns the permission IDs in the plan of the
// tenant's active subscription (the first by ID, if there are several).
// errNoCompany means the company lookup failed; any other error, that there is
// no active subscription or it couldn't be read.
func subscriptionPermissions(c *gin.Context, db *gorm.DB) (map[string]bool, error) {
	// Not the context's company_id: that is the caller's company, and the
	// subscription is the one of the tenant's first company.
	var company company_models.Company
	if err := tenantdb.For(c, db).Select("id").First(&company).Error; err != nil {
		return nil, errors.Join(errNoCompany, err)
	}

	active := company_services.ActiveSubscriptionQuery(db, company.ID).
		Select("subscriptions.plan_code").
		Order("subscriptions.id").
		Limit(1)
	var rows []permissionRow
	err := db.Table("(?) AS active", active).
		Select("permissions.id AS permission_id").
		Joins("LEFT JOIN plans ON plans.code = active.plan_code AND plans.deleted_at IS NULL").
		Joins("LEFT JOIN plan_features ON plan_features.plan_id = plans.id").
		Joins("LEFT JOIN features ON features.id = plan_features.feature_id AND features.deleted_at IS NULL").
		Joins("LEFT JOIN feature_permissions ON feature_permissions.feature_id = features.id").
		Joins("LEFT JOIN permissions ON permissions.id = feature_permissions.permission_id AND permissions.deleted_at IS NULL").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, errNoSubscription
	}
	return permissionSet(rows), nil
}

// environmentPermissions returns the permission IDs of the environment's role.
func environmentPermissions(db *gorm.DB, environmentID uint) (map[string]bool, error) {
	var rows []permissionRow
	err := db.Model(&user_models.Environment{}).
		Select("permissions.id AS permission_id").
		Joins("LEFT JOIN roles ON roles.id = environments.role_id AND roles.deleted_at IS NULL").
		Joins("LEFT JOIN role_permissions ON role_permissions.role_id = roles.id").
		Joins("LEFT JOIN permissions ON permissions.id = role_permissions.permission_id AND permissions.deleted_at IS NULL").
		Where("environments.id = ?", environmentID).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, errNoEnvironment
	}
	return permissionSet(rows), nil
}
