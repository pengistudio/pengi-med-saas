package company_handlers

import (
	"fmt"
	"testing"
	"time"

	"pengi-med-saas/core/database"
	"pengi-med-saas/core/tenantdb"
	company_models "pengi-med-saas/features/companies/models"
	permission_models "pengi-med-saas/features/permissions/models"
	user_models "pengi-med-saas/features/users/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// accessModels are the tables accessFixture writes to.
var accessModels = []any{
	&permission_models.Permission{}, &company_models.Feature{}, &company_models.Plan{},
	&company_models.Company{}, &company_models.Subscription{}, &company_models.SubscriptionPayment{},
	&user_models.Role{}, &user_models.Environment{},
}

type accessFixture struct {
	company     company_models.Company
	sub         company_models.Subscription
	environment user_models.Environment
}

// newAccessFixture builds a clinic for tenantID whose plan includes planPerms,
// with one member (userID) whose role has rolePerms. expiresAt is the
// subscription's expiry.
func newAccessFixture(t *testing.T, db *gorm.DB, tenantID uint, userID uint, planPerms, rolePerms []string, expiresAt time.Time) accessFixture {
	t.Helper()
	sys := tenantdb.System(db)
	perm := func(ids []string) []permission_models.Permission {
		out := make([]permission_models.Permission, 0, len(ids))
		for _, id := range ids {
			p := permission_models.Permission{BaseStringID: database.BaseStringID{ID: id}, Name: id}
			if err := sys.Where(permission_models.Permission{BaseStringID: p.BaseStringID}).FirstOrCreate(&p).Error; err != nil {
				t.Fatal(err)
			}
			out = append(out, p)
		}
		return out
	}

	code := fmt.Sprintf("plan-%d", tenantID)
	feature := company_models.Feature{Code: "feat-" + code, Name: "All", Permissions: perm(planPerms)}
	if err := sys.Create(&feature).Error; err != nil {
		t.Fatal(err)
	}
	plan := company_models.Plan{Name: "Pro", Code: code, Price: 69, Features: []company_models.Feature{feature}}
	if err := sys.Omit("Features.*").Create(&plan).Error; err != nil {
		t.Fatal(err)
	}

	company := company_models.Company{LegalName: "Clínica", TradeName: "Clínica", PlanCode: code, TenantID: tenantID}
	if err := tenantdb.ForTenant(db, tenantID).Create(&company).Error; err != nil {
		t.Fatal(err)
	}
	sub := company_models.Subscription{CompanyID: company.ID, PlanCode: code, Status: "active", ExpiresAt: expiresAt}
	if err := sys.Omit("Plan", "Company").Create(&sub).Error; err != nil {
		t.Fatal(err)
	}

	role := user_models.Role{Role: fmt.Sprintf("role-%d", tenantID), Permissions: perm(rolePerms)}
	if err := sys.Omit("Permissions.*").Create(&role).Error; err != nil {
		t.Fatal(err)
	}
	env := user_models.Environment{UserID: userID, Name: "Member", RoleID: role.ID, CompanyID: company.ID}
	if err := sys.Omit("Role").Create(&env).Error; err != nil {
		t.Fatal(err)
	}
	return accessFixture{company: company, sub: sub, environment: env}
}

// signIn sets on c what AuthMiddleware + TenantMiddleware would.
func (f accessFixture) signIn(c *gin.Context, userID uint) {
	c.Set("user_id", int64(userID))
	c.Set("username", "member")
	c.Set("tenant_id", f.company.TenantID)
	c.Set("company_id", f.company.ID)
	c.Set("environment_id", f.environment.ID)
}
