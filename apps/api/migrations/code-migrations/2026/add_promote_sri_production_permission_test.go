package y2026

import (
	"testing"

	"pengi-med-saas/core/database"
	company_models "pengi-med-saas/features/companies/models"
	permission_models "pengi-med-saas/features/permissions/models"
	user_models "pengi-med-saas/features/users/models"
	"pengi-med-saas/testutils"
)

func TestAddPromoteSriProductionPermission(t *testing.T) {
	db := testutils.SetupTestDB(t, &permission_models.Permission{}, &user_models.Role{}, &company_models.Feature{})
	if _, ok := database.GlobalDBMap[addPromoteSriProductionPermissionID]; !ok {
		t.Fatalf("migration %s not registered", addPromoteSriProductionPermissionID)
	}

	admin := createRoleWith(t, db, "admin")
	contador := createRoleWith(t, db, "contador", "READ_BILLING", "MANAGE_SRI_SETTINGS")
	recepcionista := createRoleWith(t, db, "recepcionista", "READ_BILLING", "SEND_SRI_DOCUMENT")

	billing := company_models.Feature{Code: "FACTURACION_PRO", Name: "Facturación"}
	billing.Permissions = []permission_models.Permission{{BaseStringID: database.BaseStringID{ID: "MANAGE_SRI_SETTINGS"}}}
	clinical := company_models.Feature{Code: "CLINICAL", Name: "Clínico"}
	clinical.Permissions = []permission_models.Permission{{BaseStringID: database.BaseStringID{ID: "READ_PATIENT"}}}
	for _, f := range []*company_models.Feature{&billing, &clinical} {
		if err := db.Create(f).Error; err != nil {
			t.Fatal(err)
		}
	}

	for i := 0; i < 2; i++ { // idempotent
		if err := database.GlobalDBMap[addPromoteSriProductionPermissionID].Execute(db); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}

	var perm permission_models.Permission
	if err := db.First(&perm, "id = ?", "PROMOTE_SRI_PRODUCTION").Error; err != nil {
		t.Fatalf("PROMOTE_SRI_PRODUCTION not created: %v", err)
	}
	if perm.Category != "BILLING" {
		t.Errorf("category = %q, want BILLING", perm.Category)
	}

	// Admin only: contador manages the SRI settings but must not move the
	// clinic to production.
	for _, tc := range []struct {
		role user_models.Role
		want bool
	}{
		{admin, true}, {contador, false}, {recepcionista, false},
	} {
		if got := has(rolePermissionIDs(t, db, tc.role.ID), "PROMOTE_SRI_PRODUCTION"); got != tc.want {
			t.Errorf("role %s holds PROMOTE_SRI_PRODUCTION = %v, want %v", tc.role.Role, got, tc.want)
		}
	}

	featureHas := func(f company_models.Feature) bool {
		var perms []permission_models.Permission
		if err := db.Model(&f).Association("Permissions").Find(&perms); err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, p := range perms {
			if p.ID == "PROMOTE_SRI_PRODUCTION" {
				n++
			}
		}
		if n > 1 {
			t.Errorf("feature %s holds PROMOTE_SRI_PRODUCTION %d times", f.Code, n)
		}
		return n == 1
	}
	if !featureHas(billing) {
		t.Errorf("a feature with MANAGE_SRI_SETTINGS (any code) should include PROMOTE_SRI_PRODUCTION")
	}
	if featureHas(clinical) {
		t.Errorf("clinical feature should not include PROMOTE_SRI_PRODUCTION")
	}
}
