package y2026

import (
	"sort"
	"testing"

	"pengi-med-saas/core/database"
	permission_models "pengi-med-saas/features/permissions/models"
	user_models "pengi-med-saas/features/users/models"

	"gorm.io/gorm"
)

func createRoleWith(t *testing.T, db *gorm.DB, name string, permIDs ...string) user_models.Role {
	t.Helper()
	role := user_models.Role{Role: name}
	for _, id := range permIDs {
		role.Permissions = append(role.Permissions, permission_models.Permission{BaseStringID: database.BaseStringID{ID: id}, Name: id})
	}
	if err := db.Create(&role).Error; err != nil {
		t.Fatalf("create role %s: %v", name, err)
	}
	return role
}

func rolePermissionIDs(t *testing.T, db *gorm.DB, roleID uint) []string {
	t.Helper()
	var role user_models.Role
	if err := db.Preload("Permissions").First(&role, roleID).Error; err != nil {
		t.Fatalf("reload role: %v", err)
	}
	ids := make([]string, 0, len(role.Permissions))
	for _, p := range role.Permissions {
		ids = append(ids, p.ID)
	}
	sort.Strings(ids)
	return ids
}

func has(ids []string, id string) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}
