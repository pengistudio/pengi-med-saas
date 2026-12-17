package company_handlers

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"pengi-med-saas/core/tenantdb"
	"pengi-med-saas/core/utils"
	company_models "pengi-med-saas/features/companies/models"
	"pengi-med-saas/testutils"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

type switchSetup struct {
	db       *gorm.DB
	fx       accessFixture
	user     uint
	checkout *int32 // dLocal create-payment calls
	dlocal   *utils.DlocalClient
}

// newSwitchSetup: a clinic on a $69 plan expiring at expires, plus the plans
// "cheap" ($35), "max" ($149), "free" ($0) and "trial" ($0, not for sale).
func newSwitchSetup(t *testing.T, tenant uint, expires time.Time) switchSetup {
	t.Helper()
	db := testutils.SetupTestDB(t, append([]any{&company_models.PlanPricing{}}, accessModels...)...)
	const user uint = 71
	fx := newAccessFixture(t, db, tenant, user, nil, []string{"MANAGE_CLINIC_SETTINGS"}, expires)
	sys := tenantdb.System(db)
	for _, p := range []company_models.Plan{
		{Name: "Cheap", Code: "cheap", Price: 35},
		{Name: "Max", Code: "max", Price: 149},
		{Name: "Free", Code: "free", Price: 0},
		{Name: "Trial", Code: "trial", Price: 0},
	} {
		if err := sys.Create(&p).Error; err != nil {
			t.Fatal(err)
		}
	}
	// can_renew defaults to true on insert; the trial is not for sale.
	sys.Model(&company_models.Plan{}).Where("code = ?", "trial").Update("can_renew", false)

	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		_, _ = w.Write([]byte(`{"id":"DP-NEW","status":"PENDING","redirect_url":"https://checkout.test/x"}`))
	}))
	t.Cleanup(srv.Close)
	return switchSetup{db: db, fx: fx, user: user, checkout: &calls, dlocal: utils.NewDlocalClientWith(srv.URL, "k", "s")}
}

func (s switchSetup) pay(t *testing.T, body string) (int, PaySubscriptionResponse) {
	t.Helper()
	h := NewCompanyPaymentHandler(s.db, zap.NewNop())
	h.dlocal = s.dlocal
	c, _ := testutils.NewGinContext(s.fx.company.TenantID, int64(s.user))
	s.fx.signIn(c, s.user)
	c.Request = httptest.NewRequest(http.MethodPost, "/companies/subscriptions/pay", bytes.NewBufferString(body))
	c.Request.Header.Set("Content-Type", "application/json")
	res := h.PaySubscription(c)
	data, _ := res.Data.(PaySubscriptionResponse)
	return res.Code, data
}

func (s switchSetup) sub(t *testing.T) (company_models.Subscription, string) {
	t.Helper()
	var sub company_models.Subscription
	var company company_models.Company
	tenantdb.System(s.db).First(&sub, s.fx.sub.ID)
	tenantdb.System(s.db).First(&company, s.fx.company.ID)
	return sub, company.PlanCode
}

// A downgrade while active is stored for the period end (it used to be lost:
// Save with the preloaded Plan wrote the old plan back).
func TestPaySubscription_DeferredDowngradeIsStored(t *testing.T) {
	s := newSwitchSetup(t, 9331, time.Now().AddDate(0, 0, 20))
	code, res := s.pay(t, `{"plan_code":"cheap"}`)
	if code != http.StatusOK || res.SwitchType != "deferred" {
		t.Fatalf("pay = %d %+v, want deferred", code, res)
	}
	sub, _ := s.sub(t)
	if sub.NextPlanCode != "cheap" || sub.PlanChangeAt == nil || sub.PlanCode != s.fx.sub.PlanCode {
		t.Errorf("sub = plan %s next %q at %v; want current plan, next cheap", sub.PlanCode, sub.NextPlanCode, sub.PlanChangeAt)
	}
}

// Free switches are stored, but only to plans offered for sale.
func TestPaySubscription_FreeSwitchOnlyToRenewablePlans(t *testing.T) {
	s := newSwitchSetup(t, 9332, time.Now().AddDate(0, 0, 20))

	if code, _ := s.pay(t, `{"plan_code":"trial"}`); code != http.StatusBadRequest {
		t.Errorf("switch to trial = %d, want 400", code)
	}
	if sub, companyPlan := s.sub(t); sub.PlanCode != s.fx.sub.PlanCode || companyPlan != s.fx.sub.PlanCode {
		t.Fatalf("trial switch changed the plan: %s / %s", sub.PlanCode, companyPlan)
	}

	code, res := s.pay(t, `{"plan_code":"free"}`)
	if code != http.StatusOK || res.SwitchType != "immediate" {
		t.Fatalf("switch to free = %d %+v", code, res)
	}
	if sub, companyPlan := s.sub(t); sub.PlanCode != "free" || companyPlan != "free" {
		t.Errorf("after free switch: sub %s company %s, want free", sub.PlanCode, companyPlan)
	}
}

// Upgrading with less than $1 of proration left is a free switch, and stored.
func TestPaySubscription_TinyProrationSwitchIsStored(t *testing.T) {
	s := newSwitchSetup(t, 9333, time.Now().Add(2*time.Hour))
	code, res := s.pay(t, `{"plan_code":"max"}`)
	if code != http.StatusOK || res.SwitchType != "immediate" || *s.checkout != 0 {
		t.Fatalf("pay = %d %+v (checkouts %d), want free immediate", code, res, *s.checkout)
	}
	if sub, companyPlan := s.sub(t); sub.PlanCode != "max" || companyPlan != "max" {
		t.Errorf("after switch: sub %s company %s, want max", sub.PlanCode, companyPlan)
	}
}

// An expired clinic has no time left to prorate: upgrading is a full paid
// renewal on the new plan, never a free switch.
func TestPaySubscription_ExpiredUpgradeIsNotFree(t *testing.T) {
	s := newSwitchSetup(t, 9334, time.Now().AddDate(0, 0, -5))
	code, res := s.pay(t, `{"plan_code":"max","months":1}`)
	if code != http.StatusOK || res.Free || res.SwitchType != "paid" || res.Amount != 149 || *s.checkout != 1 {
		t.Fatalf("pay = %d %+v (checkouts %d), want a paid $149 checkout", code, res, *s.checkout)
	}
	if sub, _ := s.sub(t); sub.PlanCode != s.fx.sub.PlanCode {
		t.Errorf("plan switched before paying: %s", sub.PlanCode)
	}
	var p company_models.SubscriptionPayment
	tenantdb.System(s.db).Where("order_id = ?", res.OrderID).First(&p)
	if p.Months != 1 || p.TargetPlanCode != "max" {
		t.Errorf("payment = %+v, want a 1-month renewal on max", p)
	}
}

// A proration records what it was priced from, so a later change makes it stale.
func TestPaySubscription_ProrationRecordsItsBasis(t *testing.T) {
	s := newSwitchSetup(t, 9335, time.Now().AddDate(0, 0, 20))
	code, res := s.pay(t, `{"plan_code":"max"}`)
	if code != http.StatusOK || res.SwitchType != "paid" || *s.checkout != 1 {
		t.Fatalf("pay = %d %+v", code, res)
	}
	var p company_models.SubscriptionPayment
	tenantdb.System(s.db).Where("order_id = ?", res.OrderID).First(&p)
	sub, _ := s.sub(t)
	if p.Months != 0 || p.BasisPlanCode != sub.PlanCode || p.BasisExpiresAt == nil || p.BasisExpiresAt.Unix() != sub.ExpiresAt.Unix() {
		t.Errorf("proration = months %d basis %s %v; want 0, %s %s", p.Months, p.BasisPlanCode, p.BasisExpiresAt, sub.PlanCode, sub.ExpiresAt)
	}
}
