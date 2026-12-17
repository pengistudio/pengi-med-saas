package company_services

import (
	"sync"
	"testing"
	"time"

	company_models "pengi-med-saas/features/companies/models"
	"pengi-med-saas/testutils"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

var settleExpiry = time.Date(2099, time.March, 15, 23, 59, 59, 0, company_models.SubscriptionLocation)

func settleDB(t *testing.T) (*gorm.DB, company_models.Company, company_models.Subscription) {
	t.Helper()
	db := testutils.SetupTestDB(t, &company_models.Company{}, &company_models.Plan{}, &company_models.Subscription{}, &company_models.SubscriptionPayment{})
	company := company_models.Company{TradeName: "Clínica Norte", PlanCode: "pro"}
	if err := db.Create(&company).Error; err != nil {
		t.Fatal(err)
	}
	for _, p := range []company_models.Plan{{Name: "Pro", Code: "pro", Price: 69}, {Name: "Max", Code: "max", Price: 149}} {
		if err := db.Create(&p).Error; err != nil {
			t.Fatal(err)
		}
	}
	sub := company_models.Subscription{CompanyID: company.ID, PlanCode: "pro", Status: "active", ExpiresAt: settleExpiry}
	if err := db.Omit("Plan", "Company").Create(&sub).Error; err != nil {
		t.Fatal(err)
	}
	db.First(&sub, sub.ID) // the stored expiry, as the handler would read it
	return db, company, sub
}

func createPayment(t *testing.T, db *gorm.DB, p company_models.SubscriptionPayment) company_models.SubscriptionPayment {
	t.Helper()
	if err := db.Omit("Subscription").Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	return p
}

func settleFixture(t *testing.T) (*gorm.DB, company_models.Subscription, company_models.SubscriptionPayment) {
	t.Helper()
	db, company, sub := settleDB(t)
	payment := createPayment(t, db, company_models.SubscriptionPayment{
		CompanyID: company.ID, SubscriptionID: sub.ID, OrderID: "order-" + t.Name(),
		Amount: 69, Currency: "USD", Status: "pending", TargetPlanCode: "pro", Months: 1,
	})
	return db, sub, payment
}

func paidFor(p company_models.SubscriptionPayment) GatewayPayment {
	return GatewayPayment{Status: "PAID", OrderID: p.OrderID, Amount: p.Amount, Currency: p.Currency}
}

func expiryOf(t *testing.T, db *gorm.DB, subID uint) time.Time {
	t.Helper()
	var sub company_models.Subscription
	if err := db.First(&sub, subID).Error; err != nil {
		t.Fatal(err)
	}
	return sub.ExpiresAt
}

func paymentOf(t *testing.T, db *gorm.DB, id uint) company_models.SubscriptionPayment {
	t.Helper()
	var p company_models.SubscriptionPayment
	if err := db.First(&p, id).Error; err != nil {
		t.Fatal(err)
	}
	return p
}

// A PAID notification delivered twice (or a webhook plus the return from
// checkout) extends the subscription once.
func TestSettlePayment_PaidTwiceAppliesOnce(t *testing.T) {
	db, sub, payment := settleFixture(t)
	want := time.Date(2099, time.April, 15, 23, 59, 59, 0, company_models.SubscriptionLocation)

	first, err := SettlePayment(db, zap.NewNop(), payment.ID, paidFor(payment))
	if err != nil || first != SettleApplied {
		t.Fatalf("first settle = %v %v, want applied", first, err)
	}
	gw := paidFor(payment)
	gw.Status = "paid"
	second, err := SettlePayment(db, zap.NewNop(), payment.ID, gw)
	if err != nil || second != SettleAlreadyPaid {
		t.Fatalf("second settle = %v %v, want already paid", second, err)
	}
	if got := expiryOf(t, db, sub.ID); !got.Equal(want) {
		t.Errorf("expiry = %s, want %s (one month)", got, want)
	}
}

func TestSettlePayment_ConcurrentPaidAppliesOnce(t *testing.T) {
	db, sub, payment := settleFixture(t)
	want := time.Date(2099, time.April, 15, 23, 59, 59, 0, company_models.SubscriptionLocation)

	const n = 4
	var wg sync.WaitGroup
	outcomes := make([]SettleOutcome, n)
	errs := make([]error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			outcomes[i], errs[i] = SettlePayment(db, zap.NewNop(), payment.ID, paidFor(payment))
		}(i)
	}
	wg.Wait()

	applied := 0
	for i := range outcomes {
		if errs[i] != nil {
			t.Fatalf("settle %d: %v", i, errs[i])
		}
		if outcomes[i] == SettleApplied {
			applied++
		}
	}
	if applied != 1 {
		t.Errorf("applied %d times, want 1", applied)
	}
	if got := expiryOf(t, db, sub.ID); !got.Equal(want) {
		t.Errorf("expiry = %s, want %s", got, want)
	}
}

// Paid at the gateway but for another order, amount or currency (or with
// those missing): recorded for review, never applied.
func TestSettlePayment_GatewayMismatchGoesToReview(t *testing.T) {
	cases := map[string]func(*GatewayPayment){
		"other order":    func(g *GatewayPayment) { g.OrderID = "someone-else" },
		"empty order":    func(g *GatewayPayment) { g.OrderID = "" },
		"lower amount":   func(g *GatewayPayment) { g.Amount = 1 },
		"other currency": func(g *GatewayPayment) { g.Currency = "BRL" },
		"no currency":    func(g *GatewayPayment) { g.Currency = "" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			db, sub, payment := settleFixture(t)
			gw := paidFor(payment)
			mutate(&gw)

			outcome, err := SettlePayment(db, zap.NewNop(), payment.ID, gw)
			if err != nil || outcome != SettleReview {
				t.Fatalf("settle = %v %v, want review", outcome, err)
			}
			p := paymentOf(t, db, payment.ID)
			if p.Status != company_models.PaymentStatusReview || p.ReviewReason != ReviewGatewayMismatch {
				t.Errorf("payment = %s/%s, want review/%s", p.Status, p.ReviewReason, ReviewGatewayMismatch)
			}
			if got := expiryOf(t, db, sub.ID); !got.Equal(sub.ExpiresAt) {
				t.Errorf("expiry changed to %s", got)
			}
			// A later correct notification doesn't apply it either.
			if again, _ := SettlePayment(db, zap.NewNop(), payment.ID, paidFor(payment)); again != SettleReview {
				t.Errorf("after review: settle = %v, want review", again)
			}
		})
	}
}

// The exploit: open a cheap upgrade proration, renew the current plan (which
// supersedes it and moves the expiry), then pay the old link. It must not
// switch the plan; the money is recorded for review.
func TestSettlePayment_StaleUpgradeProrationGoesToReview(t *testing.T) {
	db, company, sub := settleDB(t)
	basis := sub.ExpiresAt
	upgrade := createPayment(t, db, company_models.SubscriptionPayment{
		CompanyID: company.ID, SubscriptionID: sub.ID, OrderID: "upgrade-1",
		Amount: 5, Currency: "USD", Status: "pending", TargetPlanCode: "max", Months: 0,
		BasisPlanCode: "pro", BasisExpiresAt: &basis,
	})
	// The renewal supersedes the proration (PaySubscription cancels pending ones).
	db.Model(&upgrade).Update("status", "cancelled")
	renewal := createPayment(t, db, company_models.SubscriptionPayment{
		CompanyID: company.ID, SubscriptionID: sub.ID, OrderID: "renewal-12",
		Amount: 690, Currency: "USD", Status: "pending", TargetPlanCode: "pro", Months: 12,
	})
	if out, err := SettlePayment(db, zap.NewNop(), renewal.ID, paidFor(renewal)); err != nil || out != SettleApplied {
		t.Fatalf("renewal = %v %v", out, err)
	}

	outcome, err := SettlePayment(db, zap.NewNop(), upgrade.ID, paidFor(upgrade))
	if err != nil || outcome != SettleReview {
		t.Fatalf("stale upgrade = %v %v, want review", outcome, err)
	}
	p := paymentOf(t, db, upgrade.ID)
	if p.Status != company_models.PaymentStatusReview || p.ReviewReason != ReviewStaleUpgrade {
		t.Errorf("payment = %s/%s, want review/%s", p.Status, p.ReviewReason, ReviewStaleUpgrade)
	}
	var after company_models.Subscription
	db.First(&after, sub.ID)
	if after.PlanCode != "pro" {
		t.Errorf("plan = %s, want pro (stale upgrade not applied)", after.PlanCode)
	}
}

// Even still pending, a proration whose subscription changed since it was
// priced is stale; an untouched one applies.
func TestSettlePayment_UpgradeProrationChecksItsBasis(t *testing.T) {
	db, company, sub := settleDB(t)
	basis := sub.ExpiresAt
	upgrade := createPayment(t, db, company_models.SubscriptionPayment{
		CompanyID: company.ID, SubscriptionID: sub.ID, OrderID: "upgrade-ok",
		Amount: 40, Currency: "USD", Status: "pending", TargetPlanCode: "max", Months: 0,
		BasisPlanCode: "pro", BasisExpiresAt: &basis,
	})
	if out, err := SettlePayment(db, zap.NewNop(), upgrade.ID, paidFor(upgrade)); err != nil || out != SettleApplied {
		t.Fatalf("fresh upgrade = %v %v, want applied", out, err)
	}
	var after company_models.Subscription
	db.First(&after, sub.ID)
	if after.PlanCode != "max" || !after.ExpiresAt.Equal(sub.ExpiresAt) {
		t.Errorf("after upgrade: plan %s expiry %s, want max and unchanged expiry", after.PlanCode, after.ExpiresAt)
	}

	moved := basis.AddDate(0, -1, 0)
	stale := createPayment(t, db, company_models.SubscriptionPayment{
		CompanyID: company.ID, SubscriptionID: sub.ID, OrderID: "upgrade-moved",
		Amount: 40, Currency: "USD", Status: "pending", TargetPlanCode: "max", Months: 0,
		BasisPlanCode: "max", BasisExpiresAt: &moved,
	})
	if out, _ := SettlePayment(db, zap.NewNop(), stale.ID, paidFor(stale)); out != SettleReview {
		t.Errorf("upgrade priced on another expiry = %v, want review", out)
	}
}

// dueChangeFixture: "pro" until settleExpiry, but a paid change to "cheap"
// whose date passed yesterday and was not applied yet.
func dueChangeFixture(t *testing.T) (*gorm.DB, company_models.Company, company_models.Subscription) {
	t.Helper()
	db, company, sub := settleDB(t)
	if err := db.Create(&company_models.Plan{Name: "Cheap", Code: "cheap", Price: 35}).Error; err != nil {
		t.Fatal(err)
	}
	due := time.Now().AddDate(0, 0, -1)
	if err := db.Model(&sub).Updates(map[string]any{"next_plan_code": "cheap", "plan_change_at": due, "next_plan_paid": true}).Error; err != nil {
		t.Fatal(err)
	}
	db.First(&sub, sub.ID)
	return db, company, sub
}

// A late cheap payment doesn't postpone a change whose date already passed:
// the change is applied first, then the months are added on the new plan.
func TestSettlePayment_DueChangeAppliedBeforeLatePayment(t *testing.T) {
	db, company, sub := dueChangeFixture(t)
	payment := createPayment(t, db, company_models.SubscriptionPayment{
		CompanyID: company.ID, SubscriptionID: sub.ID, OrderID: "late-cheap",
		Amount: 35, Currency: "USD", Status: "pending", TargetPlanCode: "cheap", Months: 1,
	})

	if out, err := SettlePayment(db, zap.NewNop(), payment.ID, paidFor(payment)); err != nil || out != SettleApplied {
		t.Fatalf("settle = %v %v, want applied", out, err)
	}
	var after company_models.Subscription
	var c company_models.Company
	db.First(&after, sub.ID)
	db.First(&c, company.ID)
	if after.PlanCode != "cheap" || c.PlanCode != "cheap" || after.NextPlanCode != "" || after.PlanChangeAt != nil || after.NextPlanPaid {
		t.Errorf("after: plan %s company %s next %q at %v paid %v; want cheap and no pending change",
			after.PlanCode, c.PlanCode, after.NextPlanCode, after.PlanChangeAt, after.NextPlanPaid)
	}
	if want := company_models.AddMonths(sub.ExpiresAt, 1); !after.ExpiresAt.Equal(want) {
		t.Errorf("expiry = %s, want %s", after.ExpiresAt, want)
	}
}

// An upgrade priced on "pro" is stale once the due change made the clinic
// "cheap": review, and the due change stays applied.
func TestSettlePayment_DueChangeMakesOldProrationStale(t *testing.T) {
	db, company, sub := dueChangeFixture(t)
	basis := sub.ExpiresAt
	upgrade := createPayment(t, db, company_models.SubscriptionPayment{
		CompanyID: company.ID, SubscriptionID: sub.ID, OrderID: "upgrade-on-pro",
		Amount: 40, Currency: "USD", Status: "pending", TargetPlanCode: "max", Months: 0,
		BasisPlanCode: "pro", BasisExpiresAt: &basis,
	})

	if out, err := SettlePayment(db, zap.NewNop(), upgrade.ID, paidFor(upgrade)); err != nil || out != SettleReview {
		t.Fatalf("settle = %v %v, want review", out, err)
	}
	var after company_models.Subscription
	db.First(&after, sub.ID)
	if after.PlanCode != "cheap" || after.NextPlanCode != "" {
		t.Errorf("plan %s next %q; want the due change applied and no upgrade", after.PlanCode, after.NextPlanCode)
	}
}

// A late REJECTED/EXPIRED never undoes a payment already marked paid.
func TestSettlePayment_PaidIsNeverDowngraded(t *testing.T) {
	db, _, payment := settleFixture(t)
	if _, err := SettlePayment(db, zap.NewNop(), payment.ID, paidFor(payment)); err != nil {
		t.Fatal(err)
	}
	outcome, err := SettlePayment(db, zap.NewNop(), payment.ID, GatewayPayment{Status: "EXPIRED"})
	if err != nil || outcome != SettleAlreadyPaid {
		t.Fatalf("settle expired = %v %v, want already paid", outcome, err)
	}
	if p := paymentOf(t, db, payment.ID); p.Status != "paid" {
		t.Errorf("status = %s, want paid", p.Status)
	}
}

func TestSettlePayment_PendingChangesNothing(t *testing.T) {
	db, sub, payment := settleFixture(t)
	before := expiryOf(t, db, sub.ID)
	gw := paidFor(payment)
	gw.Status = "PENDING"
	outcome, err := SettlePayment(db, zap.NewNop(), payment.ID, gw)
	if err != nil || outcome != SettlePending {
		t.Fatalf("settle pending = %v %v", outcome, err)
	}
	if p := paymentOf(t, db, payment.ID); p.Status != "pending" || !expiryOf(t, db, sub.ID).Equal(before) {
		t.Errorf("pending changed state: status %s", p.Status)
	}
}
