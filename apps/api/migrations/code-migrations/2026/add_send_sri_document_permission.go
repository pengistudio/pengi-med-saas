package y2026

import (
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

const addSendSriDocumentPermissionID = "DB20261215_2"

// sendSriDocumentHolders: before SEND_SRI_DOCUMENT existed, sending to the
// SRI needed MANAGE_SRI_SETTINGS, and creating a document needed
// CREATE_BILLING. Every role (and plan Feature) with either keeps being able
// to send what it creates.
var sendSriDocumentHolders = []string{"CREATE_BILLING", "MANAGE_SRI_SETTINGS"}

func init() {
	// Creates SEND_SRI_DOCUMENT (sending invoices, credit and debit notes to
	// the SRI, split from MANAGE_SRI_SETTINGS) and grants it to admin and to
	// every role that holds CREATE_BILLING or MANAGE_SRI_SETTINGS (contador,
	// recepcionista; doctor holds neither). It also joins every plan Feature
	// that already contains one of them, whatever its code in that
	// environment, so RequirePermission lets the same plans through.
	database.GlobalDBMap[addSendSriDocumentPermissionID] = database.DBExecute{
		ID:      addSendSriDocumentPermissionID,
		Execute: addSendSriDocumentPermission,
	}
}

func addSendSriDocumentPermission(db *gorm.DB) error {
	db = tenantdb.System(db).Session(&gorm.Session{})

	var perm permission_models.Permission
	for _, seed := range permission_data.BillingPermissions {
		if seed.ID == permission_data.SendSriDocumentPermissionID {
			perm = seed
		}
	}
	if perm.ID == "" {
		return fmt.Errorf("permission '%s' missing from the billing catalog", permission_data.SendSriDocumentPermissionID)
	}
	if err := db.Where(permission_models.Permission{BaseStringID: perm.BaseStringID}).FirstOrCreate(&perm).Error; err != nil {
		return fmt.Errorf("failed to create permission '%s': %w", perm.ID, err)
	}

	// Roles are global (role_data), so there is no per-tenant pass.
	holders := db.Table("role_permissions").Select("role_id").Where("permission_id IN ?", sendSriDocumentHolders)
	var roles []user_models.Role
	if err := db.Where("id IN (?) OR role = ?", holders, role_data.RoleAdmin).Order("id").Find(&roles).Error; err != nil {
		return fmt.Errorf("failed to list billing roles: %w", err)
	}
	for i := range roles {
		if err := db.Model(&roles[i]).Association("Permissions").Append(&perm); err != nil {
			return fmt.Errorf("failed to assign '%s' to role %d (%s): %w", perm.ID, roles[i].ID, roles[i].Role, err)
		}
		fmt.Printf("✅ Role %d (%s) holds %s.\n", roles[i].ID, roles[i].Role, perm.ID)
	}

	featureHolders := db.Table("feature_permissions").Select("feature_id").Where("permission_id IN ?", sendSriDocumentHolders)
	var features []company_models.Feature
	if err := db.Where("id IN (?)", featureHolders).Order("id").Find(&features).Error; err != nil {
		return fmt.Errorf("failed to list billing features: %w", err)
	}
	if len(features) == 0 {
		fmt.Printf("⚠️  No Feature holds %v; %s joins no plan here.\n", sendSriDocumentHolders, perm.ID)
	}
	for i := range features {
		if err := db.Model(&features[i]).Association("Permissions").Append(&perm); err != nil {
			return fmt.Errorf("failed to associate '%s' with feature %s: %w", perm.ID, features[i].Code, err)
		}
		fmt.Printf("✅ Feature %s includes %s.\n", features[i].Code, perm.ID)
	}
	return nil
}
