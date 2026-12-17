package integration_handlers

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"pengi-med-saas/core/config"
	"pengi-med-saas/core/database"
	google_calendar "pengi-med-saas/core/google"
	"pengi-med-saas/core/tenantdb"
	company_models "pengi-med-saas/features/companies/models"
	integration_models "pengi-med-saas/features/integrations/models"
	permission_models "pengi-med-saas/features/permissions/models"
	tenant_models "pengi-med-saas/features/tenants/models"
	user_models "pengi-med-saas/features/users/models"
	"pengi-med-saas/testutils"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

type googleFixture struct {
	db     *gorm.DB
	tenant tenant_models.Tenant
	env    user_models.Environment
	userID uint
}

// newGoogleFixture: a tenant + company with one member whose role has perms.
func newGoogleFixture(t *testing.T, perms ...string) googleFixture {
	t.Helper()
	t.Setenv("GOOGLE_CLIENT_ID", "client")
	t.Setenv("GOOGLE_CLIENT_SECRET", "secret")
	t.Setenv("GOOGLE_REDIRECT_URL", "https://api.example.test/integrations/google/callback")
	db := testutils.SetupTestDB(t,
		&tenant_models.Tenant{}, &company_models.Company{}, &permission_models.Permission{},
		&user_models.Role{}, &user_models.Environment{}, &integration_models.TenantIntegration{},
	)
	sys := tenantdb.System(db)

	tenant := tenant_models.Tenant{Name: "Clínica Norte", Slug: "clinica-norte-gtest"}
	if err := sys.Create(&tenant).Error; err != nil {
		t.Fatal(err)
	}
	company := company_models.Company{LegalName: "Clínica", TradeName: "Clínica", PlanCode: "pro", TenantID: tenant.ID}
	if err := tenantdb.ForTenant(db, tenant.ID).Omit("Tenant").Create(&company).Error; err != nil {
		t.Fatal(err)
	}
	role := user_models.Role{Role: "role-gtest"}
	for _, id := range perms {
		role.Permissions = append(role.Permissions, permission_models.Permission{BaseStringID: database.BaseStringID{ID: id}, Name: id})
	}
	if err := sys.Create(&role).Error; err != nil {
		t.Fatal(err)
	}
	const userID uint = 77
	env := user_models.Environment{UserID: userID, Name: "Admin", RoleID: role.ID, CompanyID: company.ID}
	if err := sys.Omit("Role").Create(&env).Error; err != nil {
		t.Fatal(err)
	}
	return googleFixture{db: db, tenant: tenant, env: env, userID: userID}
}

func callback(h *GoogleIntegrationHandler, state string) string {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/integrations/google/callback?code=abc&state="+url.QueryEscape(state), nil)
	h.Callback(c)
	return w.Header().Get("Location")
}

// auth-url signs a state bound to the requesting member and tenant.
func TestGoogleGetAuthURL_SignsStateForCaller(t *testing.T) {
	f := newGoogleFixture(t, GooglePermission)
	h := NewGoogleIntegrationHandler(f.db, zap.NewNop())

	c, _ := testutils.NewGinContext(f.tenant.ID, int64(f.userID))
	c.Set("user_id", int64(f.userID))
	c.Set("username", "admin")
	c.Set("environment_id", f.env.ID)
	res := h.GetAuthURL(c)
	if res.Code != http.StatusOK {
		t.Fatalf("auth-url = %d %s", res.Code, res.Message)
	}
	authURL, _ := url.Parse(res.Data.(gin.H)["url"].(string))
	state := authURL.Query().Get("state")
	if strings.Contains(state, f.tenant.Slug) {
		t.Errorf("state still carries the slug: %s", state)
	}
	st, err := google_calendar.VerifyState([]byte(config.Get().AuthKey), state, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if st.TenantID != f.tenant.ID || st.EnvironmentID != f.env.ID || st.UserID != f.userID {
		t.Errorf("state = %+v", st)
	}
}

// Knowing a clinic's slug is no longer enough to link a Google account to it.
func TestGoogleCallback_RejectsUnsignedState(t *testing.T) {
	f := newGoogleFixture(t, GooglePermission)
	h := NewGoogleIntegrationHandler(f.db, zap.NewNop())

	if loc := callback(h, f.tenant.Slug); !strings.HasSuffix(loc, "/settings?google=error") {
		t.Errorf("redirect = %s, want the error page", loc)
	}
	var n int64
	tenantdb.System(f.db).Model(&integration_models.TenantIntegration{}).Count(&n)
	if n != 0 {
		t.Errorf("%d integrations saved, want none", n)
	}
}

// A valid state from a member whose role can't manage the integration (e.g.
// the role changed after auth-url) is refused before talking to Google.
func TestGoogleCallback_RejectsRequesterWithoutPermission(t *testing.T) {
	f := newGoogleFixture(t, "READ_PATIENT")
	h := NewGoogleIntegrationHandler(f.db, zap.NewNop())

	state, err := google_calendar.SignState([]byte(config.Get().AuthKey), f.tenant.ID, f.env.ID, f.userID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if loc := callback(h, state); !strings.HasSuffix(loc, "/settings?google=error") {
		t.Errorf("redirect = %s, want the error page", loc)
	}
}

// The state names an Environment of another user: refused.
func TestGoogleStillAllowed_ChecksUserAndTenant(t *testing.T) {
	f := newGoogleFixture(t, GooglePermission)
	h := NewGoogleIntegrationHandler(f.db, zap.NewNop())

	ok := google_calendar.OAuthState{TenantID: f.tenant.ID, EnvironmentID: f.env.ID, UserID: f.userID}
	if !h.stillAllowed(ok) {
		t.Fatal("legit requester refused")
	}
	otherUser := ok
	otherUser.UserID = f.userID + 1
	otherTenant := ok
	otherTenant.TenantID = f.tenant.ID + 1000
	for name, st := range map[string]google_calendar.OAuthState{"other user": otherUser, "other tenant": otherTenant} {
		if h.stillAllowed(st) {
			t.Errorf("%s allowed", name)
		}
	}
}
