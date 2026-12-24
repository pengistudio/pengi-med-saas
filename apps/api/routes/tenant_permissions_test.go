package routes

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"pengi-med-saas/core/database"
	"pengi-med-saas/core/tenantfiles"
	company_models "pengi-med-saas/features/companies/models"
	permission_models "pengi-med-saas/features/permissions/models"
	tenant_handlers "pengi-med-saas/features/tenants/handlers"
	tenant_models "pengi-med-saas/features/tenants/models"
	role_data "pengi-med-saas/features/users/data"
	user_models "pengi-med-saas/features/users/models"
	"pengi-med-saas/testutils"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// tenantSettingsRouter mounts the tenant settings routes for a caller whose
// role holds exactly permissionIDs, on a plan with every canonical permission.
func tenantSettingsRouter(t *testing.T, permissionIDs []string) *gin.Engine {
	t.Helper()
	return tenantSettingsRouterWithPlan(t, permissionIDs)
}

// tenantSettingsRouterWithPlan is tenantSettingsRouter on a plan that also
// holds extraPlan (admin-only permissions are in no canonical role).
func tenantSettingsRouterWithPlan(t *testing.T, permissionIDs []string, extraPlan ...string) *gin.Engine {
	t.Helper()
	router, _ := tenantSettingsRouterWithDB(t, permissionIDs, extraPlan...)
	return router
}

// tenantSettingsRouterWithDB also returns the database behind the router.
func tenantSettingsRouterWithDB(t *testing.T, permissionIDs []string, extraPlan ...string) (*gin.Engine, *gorm.DB) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db := testutils.SetupTestDB(t, &permission_models.Permission{}, &user_models.Role{}, &user_models.Environment{},
		&tenant_models.Tenant{}, &company_models.Company{}, &company_models.Feature{}, &company_models.Plan{},
		&company_models.Subscription{})
	now := time.Now().UnixNano()
	tenant := tenant_models.Tenant{Name: "Clinic", Slug: fmt.Sprintf("tn-perm-%d", now), DisplayToken: fmt.Sprintf("tok-tn-perm-%d", now)}
	mustCreate(t, db, &tenant)

	role := user_models.Role{Role: fmt.Sprintf("role-%d", now)}
	for _, id := range permissionIDs {
		role.Permissions = append(role.Permissions, permission_models.Permission{BaseStringID: database.BaseStringID{ID: id}, Name: id})
	}
	mustCreate(t, db, &role)
	company := company_models.Company{LegalName: "Clinic", TradeName: "Clinic", PlanCode: "PLAN", TenantID: tenant.ID}
	mustCreate(t, db, &company)
	env := user_models.Environment{UserID: 7, CompanyID: company.ID, RoleID: role.ID}
	mustCreate(t, db, &env)
	plan := map[string]bool{}
	for _, ids := range role_data.RolePermissionMatrix {
		for _, id := range ids {
			plan[id] = true
		}
	}
	for _, id := range extraPlan {
		plan[id] = true
	}

	// A real plan and subscription: the routes must load it themselves, as in
	// production, where the /tenants group doesn't.
	feature := company_models.Feature{Code: fmt.Sprintf("feature-%d", now), Name: "Feature"}
	for id := range plan {
		perm := permission_models.Permission{BaseStringID: database.BaseStringID{ID: id}, Name: id}
		if err := db.Where(permission_models.Permission{BaseStringID: perm.BaseStringID}).FirstOrCreate(&perm).Error; err != nil {
			t.Fatalf("create permission %s: %v", id, err)
		}
		feature.Permissions = append(feature.Permissions, perm)
	}
	mustCreate(t, db, &company_models.Plan{Code: "PLAN", Name: "Plan", Features: []company_models.Feature{feature}})
	mustCreate(t, db, &company_models.Subscription{Status: "active", PlanCode: "PLAN", CompanyID: company.ID,
		ExpiresAt: time.Now().Add(24 * time.Hour)})

	router := gin.New()
	group := router.Group("/tenants", func(c *gin.Context) {
		c.Set("tenant_id", tenant.ID)
		c.Set("environment_id", env.ID)
		c.Set("user_id", int64(env.UserID))
		c.Set("username", "tester")
	})
	registerTenantSettingsRoutes(group, db, tenant_handlers.NewTenantHandler(db, zap.NewNop(), tenantfiles.Disk(t.TempDir())))
	return router, db
}

var sriWrites = []struct{ method, path string }{
	{http.MethodPut, "/tenants/sri/signature"},
	{http.MethodPut, "/tenants/sri/info"},
}

// Only who manages SRI settings may replace the clinic's certificate or
// issuer data: a receptionist or a doctor of the clinic must not.
func TestTenantRoutes_SriWritesNeedManageSriSettings(t *testing.T) {
	for _, roleName := range []string{role_data.RoleRecepcionista, role_data.RoleDoctor} {
		router := tenantSettingsRouter(t, role_data.RolePermissionMatrix[roleName])
		for _, tc := range sriWrites {
			if w := serve(router, tc.method, tc.path, ""); w.Code != http.StatusForbidden {
				t.Errorf("%s %s %s = %d, want 403: %s", roleName, tc.method, tc.path, w.Code, w.Body.String())
			}
		}
	}
}

func TestTenantRoutes_ContadorReachesSriWrites(t *testing.T) {
	router := tenantSettingsRouter(t, role_data.RolePermissionMatrix[role_data.RoleContador])
	for _, tc := range sriWrites {
		// The empty body fails validation; what matters is the permission let it through.
		if w := serve(router, tc.method, tc.path, ""); w.Code == http.StatusForbidden {
			t.Errorf("contador %s %s = 403, want past the permission check: %s", tc.method, tc.path, w.Body.String())
		}
	}
}

// The logo is admin-only (MANAGE_CLINIC_BRANDING): no other canonical role
// may replace it, contador included.
func TestTenantRoutes_LogoNeedsManageClinicBranding(t *testing.T) {
	for _, roleName := range []string{role_data.RoleRecepcionista, role_data.RoleDoctor, role_data.RoleContador} {
		router := tenantSettingsRouter(t, role_data.RolePermissionMatrix[roleName])
		if w := serve(router, http.MethodPut, "/tenants/logo", ""); w.Code != http.StatusForbidden {
			t.Errorf("%s PUT /tenants/logo = %d, want 403: %s", roleName, w.Code, w.Body.String())
		}
	}
}

// The test plan holds only the canonical roles' permissions, so passing here
// shows the logo isn't gated on the plan.
func TestTenantRoutes_LogoNotGatedOnPlan(t *testing.T) {
	router := tenantSettingsRouter(t, []string{"MANAGE_CLINIC_BRANDING"})
	// The empty body fails validation; what matters is the permission let it through.
	if w := serve(router, http.MethodPut, "/tenants/logo", ""); w.Code == http.StatusForbidden {
		t.Errorf("PUT /tenants/logo = 403, want past the permission check: %s", w.Body.String())
	}
}

// The letterhead's contact data has the logo's gate: MANAGE_CLINIC_BRANDING,
// on any plan, to read and to write.
func TestTenantRoutes_ContactNeedsManageClinicBranding(t *testing.T) {
	const body = `{"office_address":"","city":"Quito","contact_phone":"","contact_email":""}`
	for _, roleName := range []string{role_data.RoleRecepcionista, role_data.RoleDoctor, role_data.RoleContador} {
		router := tenantSettingsRouter(t, role_data.RolePermissionMatrix[roleName])
		for _, method := range []string{http.MethodGet, http.MethodPut} {
			if w := serve(router, method, "/tenants/contact", body); w.Code != http.StatusForbidden {
				t.Errorf("%s %s /tenants/contact = %d, want 403: %s", roleName, method, w.Code, w.Body.String())
			}
		}
	}
	router := tenantSettingsRouter(t, []string{"MANAGE_CLINIC_BRANDING"})
	for _, method := range []string{http.MethodPut, http.MethodGet} {
		if w := serve(router, method, "/tenants/contact", body); w.Code != http.StatusOK {
			t.Errorf("%s /tenants/contact = %d, want 200: %s", method, w.Code, w.Body.String())
		}
	}
}

// Only the SRI routes load the plan: without an active subscription they are
// rejected, while the clinic's settings keep working.
func TestTenantRoutes_ExpiredSubscriptionBlocksOnlySri(t *testing.T) {
	router, db := tenantSettingsRouterWithDB(t, []string{"MANAGE_CLINIC_SETTINGS", "READ_BILLING"})
	if err := db.Model(&company_models.Subscription{}).Where("1 = 1").
		Update("expires_at", time.Now().AddDate(-1, 0, 0)).Error; err != nil {
		t.Fatal(err)
	}
	if w := serve(router, http.MethodGet, "/tenants/sri/status", ""); w.Code != http.StatusForbidden {
		t.Errorf("GET /tenants/sri/status = %d, want 403: %s", w.Code, w.Body.String())
	}
	if w := serve(router, http.MethodGet, "/tenants/settings", ""); w.Code != http.StatusOK {
		t.Errorf("GET /tenants/settings = %d, want 200: %s", w.Code, w.Body.String())
	}
}

// The UI settings apply to the whole clinic: admin only
// (MANAGE_CLINIC_SETTINGS), no other canonical role may change them.
func TestTenantRoutes_UISettingsNeedManageClinicSettings(t *testing.T) {
	for _, roleName := range []string{role_data.RoleRecepcionista, role_data.RoleDoctor, role_data.RoleContador} {
		router := tenantSettingsRouter(t, role_data.RolePermissionMatrix[roleName])
		if w := serve(router, http.MethodPut, "/tenants/settings", "{}"); w.Code != http.StatusForbidden {
			t.Errorf("%s PUT /tenants/settings = %d, want 403: %s", roleName, w.Code, w.Body.String())
		}
	}
}

// Reading them stays open: every user's screens follow the clinic settings.
func TestTenantRoutes_UISettingsWritableWithPermission(t *testing.T) {
	router := tenantSettingsRouter(t, []string{"MANAGE_CLINIC_SETTINGS"})
	if w := serve(router, http.MethodPut, "/tenants/settings", "{}"); w.Code != http.StatusOK {
		t.Errorf("PUT /tenants/settings = %d, want 200: %s", w.Code, w.Body.String())
	}
	if w := serve(router, http.MethodGet, "/tenants/settings", ""); w.Code != http.StatusOK {
		t.Errorf("GET /tenants/settings = %d, want 200: %s", w.Code, w.Body.String())
	}
}

// H11: the SRI status names the issuer and the signature state, so it needs
// READ_BILLING (and billing in the plan) like the rest of billing; it used to
// answer any member of the clinic.
func TestTenantRoutes_SriStatusNeedsReadBilling(t *testing.T) {
	for _, roleName := range []string{role_data.RoleRecepcionista, role_data.RoleContador} {
		router := tenantSettingsRouter(t, role_data.RolePermissionMatrix[roleName])
		if w := serve(router, http.MethodGet, "/tenants/sri/status", ""); w.Code != http.StatusOK {
			t.Errorf("%s GET /tenants/sri/status = %d, want 200: %s", roleName, w.Code, w.Body.String())
		}
	}
	router := tenantSettingsRouter(t, role_data.RolePermissionMatrix[role_data.RoleDoctor])
	if w := serve(router, http.MethodGet, "/tenants/sri/status", ""); w.Code != http.StatusForbidden {
		t.Errorf("doctor GET /tenants/sri/status = %d, want 403: %s", w.Code, w.Body.String())
	}
}

// Moving the clinic to SRI production is admin only: contador manages the
// SRI settings (MANAGE_SRI_SETTINGS) but must not reach it, nor any other
// canonical role, even on a plan that includes PROMOTE_SRI_PRODUCTION.
func TestTenantRoutes_SriProductionNeedsPromoteSriProduction(t *testing.T) {
	for _, roleName := range []string{role_data.RoleContador, role_data.RoleRecepcionista, role_data.RoleDoctor} {
		router := tenantSettingsRouterWithPlan(t, role_data.RolePermissionMatrix[roleName], "PROMOTE_SRI_PRODUCTION")
		if w := serve(router, http.MethodPost, "/tenants/sri/production", "{}"); w.Code != http.StatusForbidden {
			t.Errorf("%s POST /tenants/sri/production = %d, want 403: %s", roleName, w.Code, w.Body.String())
		}
	}
}

func TestTenantRoutes_AdminReachesSriProduction(t *testing.T) {
	router := tenantSettingsRouterWithPlan(t, []string{"PROMOTE_SRI_PRODUCTION"}, "PROMOTE_SRI_PRODUCTION")
	// The tenant has no RUC or signature: the gates refuse it, past the permission check.
	if w := serve(router, http.MethodPost, "/tenants/sri/production", "{}"); w.Code == http.StatusForbidden {
		t.Errorf("POST /tenants/sri/production = 403, want past the permission check: %s", w.Body.String())
	}
}

// It is a plan permission too: a plan without it (no billing) blocks even admin.
func TestTenantRoutes_SriProductionGatedOnPlan(t *testing.T) {
	router := tenantSettingsRouter(t, []string{"PROMOTE_SRI_PRODUCTION"})
	if w := serve(router, http.MethodPost, "/tenants/sri/production", "{}"); w.Code != http.StatusForbidden {
		t.Errorf("POST /tenants/sri/production on a plan without it = %d, want 403: %s", w.Code, w.Body.String())
	}
}
