package y2026

import (
	"testing"

	"pengi-med-saas/core/database"
	company_models "pengi-med-saas/features/companies/models"
	permission_models "pengi-med-saas/features/permissions/models"
	user_models "pengi-med-saas/features/users/models"
	"pengi-med-saas/testutils"
)

func TestAddSendSriDocumentPermission(t *testing.T) {
	db := testutils.SetupTestDB(t, &permission_models.Permission{}, &user_models.Role{}, &company_models.Feature{})
	if _, ok := database.GlobalDBMap[addSendSriDocumentPermissionID]; !ok {
		t.Fatalf("migration %s not registered", addSendSriDocumentPermissionID)
	}

	admin := createRoleWith(t, db, "admin")
	contador := createRoleWith(t, db, "contador", "READ_BILLING", "CREATE_BILLING", "MANAGE_SRI_SETTINGS")
	recepcionista := createRoleWith(t, db, "recepcionista", "READ_BILLING", "CREATE_BILLING")
	firmante := createRoleWith(t, db, "firmante", "MANAGE_SRI_SETTINGS")
	doctor := createRoleWith(t, db, "doctor", "READ_PATIENT")
	lector := createRoleWith(t, db, "lector", "READ_BILLING")

	billing := company_models.Feature{Code: "FACTURACION_PRO", Name: "Facturación"}
	billing.Permissions = []permission_models.Permission{{BaseStringID: database.BaseStringID{ID: "CREATE_BILLING"}}}
	clinical := company_models.Feature{Code: "CLINICAL", Name: "Clínico"}
	clinical.Permissions = []permission_models.Permission{{BaseStringID: database.BaseStringID{ID: "READ_PATIENT"}}}
	for _, f := range []*company_models.Feature{&billing, &clinical} {
		if err := db.Create(f).Error; err != nil {
			t.Fatal(err)
		}
	}

	for i := 0; i < 2; i++ { // idempotent
		if err := database.GlobalDBMap[addSendSriDocumentPermissionID].Execute(db); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}

	var count int64
	db.Model(&permission_models.Permission{}).Where("id = ?", "SEND_SRI_DOCUMENT").Count(&count)
	if count != 1 {
		t.Fatalf("want 1 SEND_SRI_DOCUMENT permission, got %d", count)
	}
	var perm permission_models.Permission
	db.First(&perm, "id = ?", "SEND_SRI_DOCUMENT")
	if perm.Category != "BILLING" {
		t.Errorf("category = %q, want BILLING", perm.Category)
	}

	for _, tc := range []struct {
		role user_models.Role
		want bool
	}{
		{admin, true}, {contador, true}, {recepcionista, true}, {firmante, true},
		{doctor, false}, {lector, false},
	} {
		if got := has(rolePermissionIDs(t, db, tc.role.ID), "SEND_SRI_DOCUMENT"); got != tc.want {
			t.Errorf("role %s holds SEND_SRI_DOCUMENT = %v, want %v", tc.role.Role, got, tc.want)
		}
	}

	featureHas := func(f company_models.Feature) bool {
		var perms []permission_models.Permission
		if err := db.Model(&f).Association("Permissions").Find(&perms); err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, p := range perms {
			if p.ID == "SEND_SRI_DOCUMENT" {
				n++
			}
		}
		if n > 1 {
			t.Errorf("feature %s holds SEND_SRI_DOCUMENT %d times", f.Code, n)
		}
		return n == 1
	}
	if !featureHas(billing) {
		t.Errorf("billing feature (any code) should include SEND_SRI_DOCUMENT")
	}
	if featureHas(clinical) {
		t.Errorf("clinical feature should not include SEND_SRI_DOCUMENT")
	}
}
