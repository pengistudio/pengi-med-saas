package company_services

import (
	"testing"
	"time"

	company_models "pengi-med-saas/features/companies/models"
	"pengi-med-saas/testutils"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

var (
	deferredToday = time.Date(2027, time.May, 10, 12, 0, 0, 0, company_models.SubscriptionLocation)
	deferredEnd   = time.Date(2027, time.June, 20, 23, 59, 59, 0, company_models.SubscriptionLocation)
)

// A clinic on "pro" ($69) running until deferredEnd, with "cheap" ($35) and
// "mid" ($49) for sale. now is fixed at deferredToday.
func deferredFixture(t *testing.T) (*gorm.DB, *company_models.Company, *company_models.Subscription) {
	t.Helper()
	now = func() time.Time { return deferredToday }
	t.Cleanup(func() { now = time.Now })
	db := testutils.SetupTestDB(t, &company_models.Company{}, &company_models.Plan{}, &company_models.Subscription{})
	company := &company_models.Company{TradeName: "Clínica Norte", PlanCode: "pro"}
	if err := db.Create(company).Error; err != nil {
		t.Fatal(err)
	}
	sub := &company_models.Subscription{CompanyID: company.ID, PlanCode: "pro", Status: "active", ExpiresAt: deferredEnd}
	if err := db.Omit("Plan", "Company").Create(sub).Error; err != nil {
		t.Fatal(err)
	}
	sub.Plan = company_models.Plan{Code: "pro", Price: 69}
	return db, company, sub
}

func pay(t *testing.T, db *gorm.DB, company *company_models.Company, sub *company_models.Subscription, plan string, months int) {
	t.Helper()
	p := &company_models.SubscriptionPayment{TargetPlanCode: plan, Months: months}
	if err := ApplyPaidSubscription(db, zap.NewNop(), sub, company, p); err != nil {
		t.Fatal(err)
	}
}

// Two cheap renewals before the change date: the switch stays at the end of
// the current plan's period; only the months are added.
func TestApplyPaid_SecondDeferredRenewalKeepsChangeDate(t *testing.T) {
	db, company, sub := deferredFixture(t)

	pay(t, db, company, sub, "cheap", 1)
	if sub.NextPlanCode != "cheap" || sub.PlanChangeAt == nil || !sub.PlanChangeAt.Equal(deferredEnd) || !sub.NextPlanPaid {
		t.Fatalf("first renewal: next %q at %v paid %v; want cheap at %s, paid", sub.NextPlanCode, sub.PlanChangeAt, sub.NextPlanPaid, deferredEnd)
	}

	pay(t, db, company, sub, "cheap", 2)
	if !sub.PlanChangeAt.Equal(deferredEnd) {
		t.Errorf("change date moved to %s, want %s", sub.PlanChangeAt, deferredEnd)
	}
	if want := company_models.AddMonths(deferredEnd, 3); !sub.ExpiresAt.Equal(want) {
		t.Errorf("expiry = %s, want %s (1 + 2 months)", sub.ExpiresAt, want)
	}
	if sub.PlanCode != "pro" {
		t.Errorf("plan = %s, want pro until the change date", sub.PlanCode)
	}
}

// A requested (unpaid) downgrade followed by paying the current plan again:
// the clinic keeps its plan, the downgrade is dropped.
func TestApplyPaid_CurrentRenewalDropsRequestedDowngrade(t *testing.T) {
	db, company, sub := deferredFixture(t)
	at := deferredEnd
	sub.NextPlanCode, sub.PlanChangeAt, sub.NextPlanPaid = "cheap", &at, false

	pay(t, db, company, sub, "pro", 1)
	if sub.NextPlanCode != "" || sub.PlanChangeAt != nil || sub.NextPlanPaid {
		t.Errorf("pending change kept: %q %v %v", sub.NextPlanCode, sub.PlanChangeAt, sub.NextPlanPaid)
	}
	if want := company_models.AddMonths(deferredEnd, 1); !sub.ExpiresAt.Equal(want) {
		t.Errorf("expiry = %s, want %s", sub.ExpiresAt, want)
	}
}

// A paid change followed by a current-plan renewal (only possible with an old
// checkout link): the paid change and its date stay; the months are added.
func TestApplyPaid_CurrentRenewalKeepsPaidChange(t *testing.T) {
	db, company, sub := deferredFixture(t)
	pay(t, db, company, sub, "cheap", 1)

	pay(t, db, company, sub, "pro", 1)
	if sub.NextPlanCode != "cheap" || !sub.PlanChangeAt.Equal(deferredEnd) || !sub.NextPlanPaid {
		t.Errorf("paid change lost: %q %v %v", sub.NextPlanCode, sub.PlanChangeAt, sub.NextPlanPaid)
	}
	if want := company_models.AddMonths(deferredEnd, 2); !sub.ExpiresAt.Equal(want) {
		t.Errorf("expiry = %s, want %s", sub.ExpiresAt, want)
	}
}

// A requested downgrade to one plan, then paying another cheaper plan: the
// paid one becomes the change, at the same date.
func TestApplyPaid_RequestedChangeReplacedByPaidOne(t *testing.T) {
	db, company, sub := deferredFixture(t)
	at := deferredEnd
	sub.NextPlanCode, sub.PlanChangeAt = "cheap", &at

	pay(t, db, company, sub, "mid", 1)
	if sub.NextPlanCode != "mid" || !sub.PlanChangeAt.Equal(deferredEnd) || !sub.NextPlanPaid {
		t.Errorf("change = %q at %v paid %v; want mid at %s, paid", sub.NextPlanCode, sub.PlanChangeAt, sub.NextPlanPaid, deferredEnd)
	}
}
