package routes

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"pengi-med-saas/core/database"
	"pengi-med-saas/core/logger"
	"pengi-med-saas/core/tenantfiles"
	billing_models "pengi-med-saas/features/billing/models"
	sri_document "pengi-med-saas/features/billing/sri-document"
	subscription_middleware "pengi-med-saas/features/companies/middleware"
	permission_models "pengi-med-saas/features/permissions/models"
	tenant_models "pengi-med-saas/features/tenants/models"
	role_data "pengi-med-saas/features/users/data"
	user_models "pengi-med-saas/features/users/models"
	"pengi-med-saas/testutils"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// canonicalPlan is a plan with every permission a canonical role holds.
func canonicalPlan() map[string]bool {
	plan := map[string]bool{}
	for _, ids := range role_data.RolePermissionMatrix {
		for _, id := range ids {
			plan[id] = true
		}
	}
	return plan
}

// billingRouter mounts the billing routes for a caller whose role holds
// exactly permissionIDs, on a plan with exactly plan.
func billingRouter(t *testing.T, permissionIDs []string, plan map[string]bool) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	logger.Log = zap.NewNop()
	db := testutils.SetupTestDB(t, &permission_models.Permission{}, &user_models.Role{}, &user_models.Environment{},
		&tenant_models.Tenant{}, &billing_models.Invoice{}, &billing_models.CreditNote{}, &billing_models.DebitNote{})
	now := time.Now().UnixNano()
	tenant := tenant_models.Tenant{Name: "Clinic", Slug: fmt.Sprintf("bill-perm-%d", now), DisplayToken: fmt.Sprintf("tok-bill-perm-%d", now)}
	mustCreate(t, db, &tenant)
	role := user_models.Role{Role: fmt.Sprintf("role-%d", now)}
	for _, id := range permissionIDs {
		role.Permissions = append(role.Permissions, permission_models.Permission{BaseStringID: database.BaseStringID{ID: id}, Name: id})
	}
	mustCreate(t, db, &role)
	env := user_models.Environment{UserID: 7, CompanyID: 1, RoleID: role.ID}
	mustCreate(t, db, &env)

	router := gin.New()
	group := router.Group("/billing", func(c *gin.Context) {
		c.Set("tenant_id", tenant.ID)
		c.Set("environment_id", env.ID)
		c.Set("user_id", int64(env.UserID))
		c.Set(subscription_middleware.ContextKeyAllowedPermissions, plan)
	})
	docs := sri_document.New(db, zap.NewNop(), nil, nil, sri_document.Documents{Files: tenantfiles.Memory()})
	registerBillingRoutes(group, db, docs)
	return router
}

// The ways of sending a comprobante to the SRI. The ids do not exist: past
// the permission check the answer is 404/409, never 403.
var sriSends = []struct{ method, path, body string }{
	{http.MethodPost, "/billing/invoices/999999/sri/process", ""},
	{http.MethodPost, "/billing/invoices/sri/process-batch", `{"id_list":[999999]}`},
	{http.MethodPost, "/billing/credit-notes/999999/sri/process", ""},
	{http.MethodPost, "/billing/credit-notes/sri/process-batch", `{"id_list":[999999]}`},
	{http.MethodPost, "/billing/debit-notes/999999/sri/process", ""},
	{http.MethodPost, "/billing/debit-notes/sri/process-batch", `{"id_list":[999999]}`},
}

// GET /billing/invoices/:id: any billing reader (role and plan); past the
// check a missing invoice is a 404.
func TestBillingRoutes_InvoiceDetailNeedsReadBilling(t *testing.T) {
	const path = "/billing/invoices/999999"
	if w := serve(billingRouter(t, []string{"READ_BILLING"}, canonicalPlan()), http.MethodGet, path, ""); w.Code != http.StatusNotFound {
		t.Errorf("READ_BILLING GET %s = %d, want 404: %s", path, w.Code, w.Body.String())
	}
	if w := serve(billingRouter(t, []string{"CREATE_BILLING"}, canonicalPlan()), http.MethodGet, path, ""); w.Code != http.StatusForbidden {
		t.Errorf("without READ_BILLING GET %s = %d, want 403", path, w.Code)
	}
	plan := canonicalPlan()
	delete(plan, "READ_BILLING")
	if w := serve(billingRouter(t, []string{"READ_BILLING"}, plan), http.MethodGet, path, ""); w.Code != http.StatusForbidden {
		t.Errorf("plan without READ_BILLING GET %s = %d, want 403", path, w.Code)
	}
}

// Reception sends what it bills; contador and admin too. Before
// SEND_SRI_DOCUMENT the receptionist got a 403 (H2).
func TestBillingRoutes_SendNeedsSendSriDocument(t *testing.T) {
	for _, roleName := range []string{role_data.RoleRecepcionista, role_data.RoleContador} {
		router := billingRouter(t, role_data.RolePermissionMatrix[roleName], canonicalPlan())
		for _, tc := range sriSends {
			if w := serve(router, tc.method, tc.path, tc.body); w.Code == http.StatusForbidden {
				t.Errorf("%s %s %s = 403, want past the permission check: %s", roleName, tc.method, tc.path, w.Body.String())
			}
		}
	}
	for name, perms := range map[string][]string{
		role_data.RoleDoctor:             role_data.RolePermissionMatrix[role_data.RoleDoctor],
		"MANAGE_SRI_SETTINGS only":       {"READ_BILLING", "MANAGE_SRI_SETTINGS"},
		"CREATE_BILLING without sending": {"READ_BILLING", "CREATE_BILLING"},
	} {
		router := billingRouter(t, perms, canonicalPlan())
		for _, tc := range sriSends {
			if w := serve(router, tc.method, tc.path, tc.body); w.Code != http.StatusForbidden {
				t.Errorf("%s %s %s = %d, want 403: %s", name, tc.method, tc.path, w.Code, w.Body.String())
			}
		}
	}
}

// Plan + role: a plan without SEND_SRI_DOCUMENT refuses it even to a role
// that holds it.
func TestBillingRoutes_SendGatedOnPlan(t *testing.T) {
	plan := canonicalPlan()
	delete(plan, "SEND_SRI_DOCUMENT")
	router := billingRouter(t, role_data.RolePermissionMatrix[role_data.RoleRecepcionista], plan)
	for _, tc := range sriSends {
		if w := serve(router, tc.method, tc.path, tc.body); w.Code != http.StatusForbidden {
			t.Errorf("%s %s = %d, want 403 (not in plan): %s", tc.method, tc.path, w.Code, w.Body.String())
		}
	}
}

// The readiness checklist: any billing reader, no SRI settings permission.
func TestBillingRoutes_ReadinessNeedsReadBilling(t *testing.T) {
	for _, roleName := range []string{role_data.RoleRecepcionista, role_data.RoleContador} {
		router := billingRouter(t, role_data.RolePermissionMatrix[roleName], canonicalPlan())
		if w := serve(router, http.MethodGet, "/billing/readiness", ""); w.Code != http.StatusOK {
			t.Errorf("%s GET /billing/readiness = %d, want 200: %s", roleName, w.Code, w.Body.String())
		}
	}
	router := billingRouter(t, role_data.RolePermissionMatrix[role_data.RoleDoctor], canonicalPlan())
	if w := serve(router, http.MethodGet, "/billing/readiness", ""); w.Code != http.StatusForbidden {
		t.Errorf("doctor GET /billing/readiness = %d, want 403", w.Code)
	}
}
