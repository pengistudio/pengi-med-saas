package subscription_middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"pengi-med-saas/core/database"
	"pengi-med-saas/core/tenantdb"
	company_models "pengi-med-saas/features/companies/models"
	permission_models "pengi-med-saas/features/permissions/models"
	tenant_middleware "pengi-med-saas/features/tenants/middleware"
	tenant_models "pengi-med-saas/features/tenants/models"
	user_models "pengi-med-saas/features/users/models"
	"pengi-med-saas/testutils"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// maxAccessQueries is what a RequirePermission route may spend before its
// handler: tenant + membership, company, subscription + plan permissions, role
// permissions. The database is remote, so each one is a network round trip.
const maxAccessQueries = 4

// queryCounter counts the statements GORM really sends (a subquery is built in
// DryRun and never traced).
type queryCounter struct {
	logger.Interface
	n atomic.Int64
}

func (q *queryCounter) LogMode(logger.LogLevel) logger.Interface { return q }

func (q *queryCounter) Trace(context.Context, time.Time, func() (string, int64), error) { q.n.Add(1) }

// accessFixture is a clinic whose plan and role both grant READ_PATIENT, and
// one user with that role. The plan also has PLAN_ONLY, the role ROLE_ONLY.
type accessFixture struct {
	t            *testing.T
	db           *gorm.DB
	counter      *queryCounter
	tenant       tenant_models.Tenant
	company      company_models.Company
	plan         company_models.Plan
	feature      company_models.Feature
	subscription company_models.Subscription
	role         user_models.Role
	environment  user_models.Environment
	userID       int64
}

func newAccessFixture(t *testing.T) *accessFixture {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db := testutils.SetupTestDB(t, &permission_models.Permission{}, &user_models.Role{}, &user_models.Environment{},
		&tenant_models.Tenant{}, &company_models.Company{}, &company_models.Feature{}, &company_models.Plan{},
		&company_models.Subscription{})

	f := &accessFixture{t: t, db: db, userID: 7}
	read := permission_models.Permission{BaseStringID: database.BaseStringID{ID: "READ_PATIENT"}}
	planOnly := permission_models.Permission{BaseStringID: database.BaseStringID{ID: "PLAN_ONLY"}}
	roleOnly := permission_models.Permission{BaseStringID: database.BaseStringID{ID: "ROLE_ONLY"}}
	f.create(&read, &planOnly, &roleOnly)

	f.tenant = tenant_models.Tenant{Name: "Clinic", Slug: "clinic", DisplayToken: "tok-clinic"}
	f.create(&f.tenant)
	f.company = company_models.Company{LegalName: "Clinic", TradeName: "Clinic", PlanCode: "PLAN", TenantID: f.tenant.ID}
	f.create(&f.company)
	f.feature = company_models.Feature{Code: "clinical", Name: "Clinical", Permissions: []permission_models.Permission{read, planOnly}}
	f.create(&f.feature)
	f.plan = company_models.Plan{Code: "PLAN", Name: "Plan", Features: []company_models.Feature{f.feature}}
	f.create(&f.plan)
	f.subscription = f.subscribe("PLAN", 24*time.Hour)
	f.role = user_models.Role{Role: "doctor", Permissions: []permission_models.Permission{read, roleOnly}}
	f.create(&f.role)
	f.environment = user_models.Environment{UserID: uint(f.userID), CompanyID: f.company.ID, RoleID: f.role.ID}
	f.create(&f.environment)

	f.counter = &queryCounter{Interface: logger.Discard}
	return f
}

func (f *accessFixture) create(rows ...any) {
	f.t.Helper()
	for _, row := range rows {
		if err := f.db.Create(row).Error; err != nil {
			f.t.Fatalf("create %T: %v", row, err)
		}
	}
}

func (f *accessFixture) delete(row any) {
	f.t.Helper()
	if err := f.db.Delete(row).Error; err != nil {
		f.t.Fatalf("delete %T: %v", row, err)
	}
}

func (f *accessFixture) exec(sql string, args ...any) {
	f.t.Helper()
	if err := f.db.Exec(sql, args...).Error; err != nil {
		f.t.Fatalf("%s: %v", sql, err)
	}
}

func (f *accessFixture) subscribe(planCode string, expiresIn time.Duration) company_models.Subscription {
	f.t.Helper()
	s := company_models.Subscription{Status: "active", PlanCode: planCode, CompanyID: f.company.ID, ExpiresAt: time.Now().Add(expiresIn)}
	f.create(&s)
	return s
}

type accessResult struct {
	code      int
	message   string
	errorCode string
}

var allowed = accessResult{code: http.StatusNoContent}

// request sends an authenticated request through TenantMiddleware and the given
// handlers, on a db that counts its statements.
func (f *accessFixture) request(slug string, handlers func(db *gorm.DB) []gin.HandlerFunc) accessResult {
	f.t.Helper()
	db := f.db.Session(&gorm.Session{Logger: f.counter})
	router := gin.New()
	chain := []gin.HandlerFunc{
		func(c *gin.Context) {
			c.Set("user_id", f.userID)
			c.Set("username", "tester")
		},
		tenant_middleware.TenantMiddleware(db),
	}
	chain = append(chain, handlers(db)...)
	router.GET("/x", append(chain, func(c *gin.Context) { c.Status(http.StatusNoContent) })...)

	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("X-Tenant-Slug", slug)
	w := httptest.NewRecorder()
	f.counter.n.Store(0)
	router.ServeHTTP(w, req)

	return readResult(f.t, w)
}

func readResult(t *testing.T, w *httptest.ResponseRecorder) accessResult {
	t.Helper()
	got := accessResult{code: w.Code}
	if w.Body.Len() > 0 {
		var body struct {
			Message string `json:"message"`
			Data    struct {
				ErrorCode string `json:"error_code"`
			} `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode %q: %v", w.Body.String(), err)
		}
		got.message, got.errorCode = body.Message, body.Data.ErrorCode
	}
	return got
}

// require is a RequirePermission route, as the feature groups register it.
func (f *accessFixture) require(permissionIDs ...string) accessResult {
	f.t.Helper()
	return f.request(f.tenant.Slug, func(db *gorm.DB) []gin.HandlerFunc {
		handlers := []gin.HandlerFunc{SubscriptionMiddleware(db)}
		for _, id := range permissionIDs {
			handlers = append(handlers, RequirePermission(db, id))
		}
		return handlers
	})
}

// effective is EffectivePermissions on a route without SubscriptionMiddleware.
func (f *accessFixture) effective() map[string]bool {
	f.t.Helper()
	var perms map[string]bool
	f.request(f.tenant.Slug, func(db *gorm.DB) []gin.HandlerFunc {
		return []gin.HandlerFunc{func(c *gin.Context) { perms = EffectivePermissions(c, db) }}
	})
	return perms
}

func TestAccessChain(t *testing.T) {
	inactive := accessResult{403, "subscription.error.inactive", "E-BO-007"}
	notInPlan := accessResult{403, "subscription.error.feature_not_included", "E-PERM-002"}
	notInRole := accessResult{403, "permission.error.insufficient", "E-PERM-003"}
	notMember := accessResult{403, "tenant.error.forbidden", "E-TEN-005"}

	cases := []struct {
		name  string
		setup func(f *accessFixture)
		want  accessResult
	}{
		{"in plan and role", func(*accessFixture) {}, allowed},

		{"subscription inside the grace period", func(f *accessFixture) {
			f.db.Model(&f.subscription).Update("expires_at", time.Now().Add(-2*24*time.Hour))
		}, allowed},
		{"subscription past the grace period", func(f *accessFixture) {
			f.db.Model(&f.subscription).Update("expires_at", time.Now().Add(-4*24*time.Hour))
		}, inactive},
		{"subscription not active", func(f *accessFixture) {
			f.db.Model(&f.subscription).Update("status", "cancelled")
		}, inactive},
		{"subscription deleted", func(f *accessFixture) { f.delete(&f.subscription) }, inactive},
		{"subscription query fails", func(f *accessFixture) { f.exec("DROP TABLE subscriptions") }, inactive},
		{"plan permissions query fails", func(f *accessFixture) { f.exec("DROP TABLE feature_permissions") }, inactive},

		{"first active subscription has the permission, second doesn't", func(f *accessFixture) {
			f.create(&company_models.Plan{Code: "EMPTY", Name: "Empty"})
			f.subscribe("EMPTY", 48*time.Hour)
		}, allowed},
		{"second active subscription has the permission, first doesn't", func(f *accessFixture) {
			f.create(&company_models.Plan{Code: "EMPTY", Name: "Empty"})
			f.db.Model(&f.subscription).Update("plan_code", "EMPTY")
			f.subscribe("PLAN", 48*time.Hour)
		}, notInPlan},
		{"first subscription expired, second active", func(f *accessFixture) {
			f.db.Model(&f.subscription).Update("expires_at", time.Now().Add(-4*24*time.Hour))
			f.subscribe("PLAN", 48*time.Hour)
		}, allowed},

		{"plan deleted", func(f *accessFixture) { f.delete(&f.plan) }, notInPlan},
		{"plan missing", func(f *accessFixture) {
			f.db.Model(&f.subscription).Update("plan_code", "GONE")
		}, notInPlan},
		{"plan without features", func(f *accessFixture) { f.exec("DELETE FROM plan_features") }, notInPlan},
		{"feature deleted", func(f *accessFixture) { f.delete(&f.feature) }, notInPlan},
		{"feature deleted, another grants it", func(f *accessFixture) {
			other := company_models.Feature{Code: "other", Name: "Other"}
			f.create(&other)
			f.exec("INSERT INTO plan_features (plan_id, feature_id) VALUES (?, ?)", f.plan.ID, other.ID)
			f.exec("INSERT INTO feature_permissions (feature_id, permission_id) VALUES (?, 'READ_PATIENT')", other.ID)
			f.delete(&f.feature)
		}, allowed},
		{"feature without permissions", func(f *accessFixture) { f.exec("DELETE FROM feature_permissions") }, notInPlan},
		{"permission deleted", func(f *accessFixture) {
			f.exec("UPDATE permissions SET deleted_at = ? WHERE id = 'READ_PATIENT'", time.Now())
		}, notInPlan},

		{"role deleted", func(f *accessFixture) { f.delete(&f.role) }, notInRole},
		{"role missing", func(f *accessFixture) { f.db.Model(&f.environment).Update("role_id", 0) }, notInRole},
		{"role without permissions", func(f *accessFixture) { f.exec("DELETE FROM role_permissions") }, notInRole},
		{"role permissions query fails", func(f *accessFixture) { f.exec("DROP TABLE role_permissions") }, notMember},

		{"environment deleted", func(f *accessFixture) { f.delete(&f.environment) }, notMember},
		{"company deleted", func(f *accessFixture) { f.delete(&f.company) }, notMember},
		{"user of another tenant", func(f *accessFixture) {
			other := tenant_models.Tenant{Name: "Other", Slug: "other", DisplayToken: "tok-other"}
			f.create(&other)
			company := company_models.Company{LegalName: "Other", TradeName: "Other", PlanCode: "PLAN", TenantID: other.ID}
			f.create(&company)
			f.db.Model(&f.environment).Update("company_id", company.ID)
		}, notMember},
		// The subscription checked is the tenant's first company's, whichever
		// company the caller belongs to.
		{"member of the tenant's second company", func(f *accessFixture) {
			second := company_models.Company{LegalName: "Second", TradeName: "Second", PlanCode: "PLAN", TenantID: f.tenant.ID}
			f.create(&second)
			f.db.Model(&f.environment).Update("company_id", second.ID)
		}, allowed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newAccessFixture(t)
			tc.setup(f)

			if got := f.require("READ_PATIENT"); got != tc.want {
				t.Errorf("RequirePermission = %+v, want %+v", got, tc.want)
			}
			perms := f.effective()
			if perms["READ_PATIENT"] != (tc.want == allowed) {
				t.Errorf("EffectivePermissions = %v, want READ_PATIENT = %v", perms, tc.want == allowed)
			}
			if perms["PLAN_ONLY"] || perms["ROLE_ONLY"] || perms[""] {
				t.Errorf("EffectivePermissions = %v grants more than plan ∩ role", perms)
			}
		})
	}
}

func TestAccessChain_PlanAndRoleAreBothRequired(t *testing.T) {
	f := newAccessFixture(t)

	if got, want := f.require("PLAN_ONLY"), (accessResult{403, "permission.error.insufficient", "E-PERM-003"}); got != want {
		t.Errorf("permission only in the plan = %+v, want %+v", got, want)
	}
	if got, want := f.require("ROLE_ONLY"), (accessResult{403, "subscription.error.feature_not_included", "E-PERM-002"}); got != want {
		t.Errorf("permission only in the role = %+v, want %+v", got, want)
	}
}

func TestAccessChain_UnknownSlug(t *testing.T) {
	f := newAccessFixture(t)
	none := func(*gorm.DB) []gin.HandlerFunc { return nil }

	want := accessResult{404, "error.not_found", "E-TEN-001"}
	if got := f.request("unknown", none); got != want {
		t.Errorf("unknown slug = %+v, want %+v", got, want)
	}
	f.delete(&f.tenant)
	if got := f.request(f.tenant.Slug, none); got != want {
		t.Errorf("deleted tenant = %+v, want %+v", got, want)
	}
}

func TestSubscriptionMiddleware_CompanyMissing(t *testing.T) {
	f := newAccessFixture(t)
	c, w := testutils.NewGinContext(f.tenant.ID+1, f.userID)

	SubscriptionMiddleware(f.db)(c)

	want := accessResult{403, "company.not_found", "E-COMP-001"}
	if got := readResult(t, w); !c.IsAborted() || got != want {
		t.Fatalf("aborted=%v result=%+v, want %+v", c.IsAborted(), got, want)
	}
}

// RequireRolePermission routes skip the plan, so the role lookup alone has to
// reject deleted rows.
func TestRequireRolePermission_DeletedOrMissingRows(t *testing.T) {
	notMember := accessResult{403, "tenant.error.forbidden", "E-TEN-005"}
	notInRole := accessResult{403, "permission.error.insufficient", "E-PERM-003"}
	cases := []struct {
		name  string
		setup func(f *accessFixture) (environmentID uint)
		want  accessResult
	}{
		{"environment unset", func(*accessFixture) uint { return 0 }, notMember},
		{"environment unknown", func(f *accessFixture) uint { return f.environment.ID + 1 }, notMember},
		{"environment deleted", func(f *accessFixture) uint { f.delete(&f.environment); return f.environment.ID }, notMember},
		{"role deleted", func(f *accessFixture) uint { f.delete(&f.role); return f.environment.ID }, notInRole},
		{"permission deleted", func(f *accessFixture) uint {
			f.exec("UPDATE permissions SET deleted_at = ? WHERE id = 'READ_PATIENT'", time.Now())
			return f.environment.ID
		}, notInRole},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newAccessFixture(t)
			c, w := testutils.NewGinContext(f.tenant.ID, f.userID)
			c.Set("environment_id", tc.setup(f))

			RequireRolePermission(f.db, "READ_PATIENT")(c)

			if got := readResult(t, w); !c.IsAborted() || got != tc.want {
				t.Fatalf("aborted=%v result=%+v, want %+v", c.IsAborted(), got, tc.want)
			}
		})
	}
}

// Nothing is cached between requests: what changes in the database applies to
// the very next one.
func TestAccessChain_RevokingTakesEffectOnTheNextRequest(t *testing.T) {
	revocations := map[string]func(f *accessFixture){
		"role permission": func(f *accessFixture) { f.exec("DELETE FROM role_permissions") },
		"plan permission": func(f *accessFixture) { f.exec("DELETE FROM feature_permissions") },
		"subscription":    func(f *accessFixture) { f.db.Model(&f.subscription).Update("status", "cancelled") },
		"membership":      func(f *accessFixture) { f.delete(&f.environment) },
	}
	for name, revoke := range revocations {
		t.Run(name, func(t *testing.T) {
			f := newAccessFixture(t)
			if got := f.require("READ_PATIENT"); got != allowed {
				t.Fatalf("before revoking = %+v, want allowed", got)
			}
			revoke(f)
			if got := f.require("READ_PATIENT"); got.code != http.StatusForbidden {
				t.Fatalf("after revoking = %+v, want 403", got)
			}
		})
	}
}

func TestAccessChain_QueryCount(t *testing.T) {
	f := newAccessFixture(t)

	if got := f.require("READ_PATIENT"); got != allowed {
		t.Fatalf("request = %+v, want allowed", got)
	}
	if n := f.counter.n.Load(); n > maxAccessQueries {
		t.Errorf("a RequirePermission route ran %d queries before its handler, want at most %d", n, maxAccessQueries)
	}

	// A second check in the same request reuses the role's permissions.
	if got := f.require("READ_PATIENT", "READ_PATIENT"); got != allowed {
		t.Fatalf("request = %+v, want allowed", got)
	}
	if n := f.counter.n.Load(); n > maxAccessQueries {
		t.Errorf("a route with two permission checks ran %d queries, want at most %d", n, maxAccessQueries)
	}

	f.effective()
	if n := f.counter.n.Load(); n > maxAccessQueries {
		t.Errorf("EffectivePermissions route ran %d queries, want at most %d", n, maxAccessQueries)
	}
}

// Every query on a tenant table is bound to the tenant (docs/adr/0002).
func TestAccessChain_WorksInStrictMode(t *testing.T) {
	f := newAccessFixture(t)
	t.Cleanup(tenantdb.SetMode(tenantdb.Strict))

	if got := f.require("READ_PATIENT"); got != allowed {
		t.Fatalf("RequirePermission = %+v, want allowed", got)
	}
	if perms := f.effective(); !perms["READ_PATIENT"] {
		t.Fatalf("EffectivePermissions = %v, want READ_PATIENT", perms)
	}
}
