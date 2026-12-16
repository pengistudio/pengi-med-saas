package y2026

import (
	"errors"
	"fmt"

	"pengi-med-saas/core/database"
	"pengi-med-saas/core/tenantdb"
	company_models "pengi-med-saas/features/companies/models"
	permission_data "pengi-med-saas/features/permissions/data"
	permission_models "pengi-med-saas/features/permissions/models"
	role_data "pengi-med-saas/features/users/data"
	user_models "pengi-med-saas/features/users/models"

	"gorm.io/gorm"
)

const addPromoteSriProductionPermissionID = "DB20261216_2"

// promoteSriProductionPlanHolder: every plan Feature that lets a clinic
// configure its SRI settings also lets its administrator move it to
// production, whatever the Feature's code in that environment.
const promoteSriProductionPlanHolder = "MANAGE_SRI_SETTINGS"

func init() {
	// Creates PROMOTE_SRI_PRODUCTION (the clinic administrator moves the
	// clinic from the SRI test environment to production, docs/adr/0006) and
	// gives it to the admin role only. It joins every plan Feature that holds
	// MANAGE_SRI_SETTINGS, so RequirePermission lets the same plans through.
	database.GlobalDBMap[addPromoteSriProductionPermissionID] = database.DBExecute{
		ID:      addPromoteSriProductionPermissionID,
		Execute: addPromoteSriProductionPermission,
	}
}

func addPromoteSriProductionPermission(db *gorm.DB) error {
	db = tenantdb.System(db).Session(&gorm.Session{})

	var perm permission_models.Permission
	for _, seed := range permission_data.BillingPermissions {
		if seed.ID == permission_data.PromoteSriProductionPermissionID {
			perm = seed
		}
	}
	if perm.ID == "" {
		return fmt.Errorf("permission '%s' missing from the billing catalog", permission_data.PromoteSriProductionPermissionID)
	}
	if err := db.Where(permission_models.Permission{BaseStringID: perm.BaseStringID}).FirstOrCreate(&perm).Error; err != nil {
		return fmt.Errorf("failed to create permission '%s': %w", perm.ID, err)
	}

	var admin user_models.Role
	switch err := db.Where(user_models.Role{Role: role_data.RoleAdmin}).First(&admin).Error; {
	case err == nil:
		if err := db.Model(&admin).Association("Permissions").Append(&perm); err != nil {
			return fmt.Errorf("failed to assign '%s' to the admin role: %w", perm.ID, err)
		}
		fmt.Printf("✅ Role %d (%s) holds %s.\n", admin.ID, admin.Role, perm.ID)
	case errors.Is(err, gorm.ErrRecordNotFound):
		fmt.Printf("⚠️  admin role not found, skipping %s role assignment.\n", perm.ID)
	default:
		return fmt.Errorf("failed to find the admin role: %w", err)
	}

	featureHolders := db.Table("feature_permissions").Select("feature_id").Where("permission_id = ?", promoteSriProductionPlanHolder)
	var features []company_models.Feature
	if err := db.Where("id IN (?)", featureHolders).Order("id").Find(&features).Error; err != nil {
		return fmt.Errorf("failed to list billing features: %w", err)
	}
	if len(features) == 0 {
		fmt.Printf("⚠️  No Feature holds %s; %s joins no plan here.\n", promoteSriProductionPlanHolder, perm.ID)
	}
	for i := range features {
		if err := db.Model(&features[i]).Association("Permissions").Append(&perm); err != nil {
			return fmt.Errorf("failed to associate '%s' with feature %s: %w", perm.ID, features[i].Code, err)
		}
		fmt.Printf("✅ Feature %s includes %s.\n", features[i].Code, perm.ID)
	}
	return nil
}
