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

const addImportPatientDataPermissionID = "DB20261216_3"

// importPatientDataPlanHolder: every plan Feature that lets a clinic create
// patients also lets its administrator import them (and their past
// consultations), whatever the Feature's code in that environment. Today that
// is every plan, the trial included.
const importPatientDataPlanHolder = "CREATE_PATIENT"

func init() {
	// Creates IMPORT_PATIENT_DATA (import patients and past consultations
	// from Excel/CSV, and undo an import) and gives it to the admin role only.
	// It joins every plan Feature that holds CREATE_PATIENT, so
	// RequirePermission lets the same plans through.
	database.GlobalDBMap[addImportPatientDataPermissionID] = database.DBExecute{
		ID:      addImportPatientDataPermissionID,
		Execute: addImportPatientDataPermission,
	}
}

func addImportPatientDataPermission(db *gorm.DB) error {
	db = tenantdb.System(db).Session(&gorm.Session{})

	var perm permission_models.Permission
	for _, seed := range permission_data.ClinicalPermissions {
		if seed.ID == permission_data.ImportPatientDataPermissionID {
			perm = seed
		}
	}
	if perm.ID == "" {
		return fmt.Errorf("permission '%s' missing from the clinical catalog", permission_data.ImportPatientDataPermissionID)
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

	featureHolders := db.Table("feature_permissions").Select("feature_id").Where("permission_id = ?", importPatientDataPlanHolder)
	var features []company_models.Feature
	if err := db.Where("id IN (?)", featureHolders).Order("id").Find(&features).Error; err != nil {
		return fmt.Errorf("failed to list clinical features: %w", err)
	}
	if len(features) == 0 {
		fmt.Printf("⚠️  No Feature holds %s; %s joins no plan here.\n", importPatientDataPlanHolder, perm.ID)
	}
	for i := range features {
		if err := db.Model(&features[i]).Association("Permissions").Append(&perm); err != nil {
			return fmt.Errorf("failed to associate '%s' with feature %s: %w", perm.ID, features[i].Code, err)
		}
		fmt.Printf("✅ Feature %s includes %s.\n", features[i].Code, perm.ID)
	}
	return nil
}
