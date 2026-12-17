package company_handlers

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"pengi-med-saas/core/tenantdb"
	"pengi-med-saas/core/utils"
	company_models "pengi-med-saas/features/companies/models"
	"pengi-med-saas/testutils"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// fakeGateway answers GetPayment with a fixed payment, counting calls.
type fakeGateway struct {
	payment *utils.DlocalPayment
	err     error
	calls   int
}

func (f *fakeGateway) GetPayment(id string) (*utils.DlocalPayment, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	p := *f.payment
	p.ID = id
	return &p, nil
}

type confirmSetup struct {
	db      *gorm.DB
	fx      accessFixture
	payment company_models.SubscriptionPayment
	expires time.Time
}

func newConfirmSetup(t *testing.T, tenant, user uint) confirmSetup {
	t.Helper()
	db := testutils.SetupTestDB(t, accessModels...)
	expires := time.Now().AddDate(0, 0, 10)
	fx := newAccessFixture(t, db, tenant, user, nil, []string{"MANAGE_CLINIC_SETTINGS"}, expires)
	payment := company_models.SubscriptionPayment{
		CompanyID: fx.company.ID, SubscriptionID: fx.sub.ID, DlocalPaymentID: "DP-1", OrderID: "order-1",
		Amount: 69, Currency: "USD", Status: "pending", TargetPlanCode: fx.sub.PlanCode, Months: 1,
	}
	if err := tenantdb.System(db).Create(&payment).Error; err != nil {
		t.Fatal(err)
	}
	// Reload: the DB may round the timestamp.
	var sub company_models.Subscription
	tenantdb.System(db).First(&sub, fx.sub.ID)
	return confirmSetup{db: db, fx: fx, payment: payment, expires: sub.ExpiresAt}
}

func (s confirmSetup) confirm(t *testing.T, gw paymentStatusSource, user uint) (int, string) {
	t.Helper()
	h := NewCompanyPaymentHandler(s.db, zap.NewNop())
	h.gateway = gw
	c, _ := testutils.NewGinContext(s.fx.company.TenantID, int64(user))
	s.fx.signIn(c, user)
	res := h.ConfirmPayment(c)
	return res.Code, res.Message
}

func (s confirmSetup) state(t *testing.T) (string, time.Time) {
	t.Helper()
	var p company_models.SubscriptionPayment
	var sub company_models.Subscription
	tenantdb.System(s.db).First(&p, s.payment.ID)
	tenantdb.System(s.db).First(&sub, s.fx.sub.ID)
	return p.Status, sub.ExpiresAt
}

// Coming back from checkout no longer pays anything by itself: while the
// gateway says PENDING the payment and the subscription stay as they were.
func TestConfirmPayment_PendingAtGatewayChangesNothing(t *testing.T) {
	const user uint = 61
	s := newConfirmSetup(t, 9311, user)
	gw := &fakeGateway{payment: &utils.DlocalPayment{Status: "PENDING", OrderID: "order-1", Amount: 69, Currency: "USD"}}

	code, msg := s.confirm(t, gw, user)
	if code != http.StatusOK || msg != "company.payment.confirm.pending" {
		t.Fatalf("confirm = %d %s, want 200 pending", code, msg)
	}
	if gw.calls != 1 {
		t.Errorf("gateway calls = %d, want 1", gw.calls)
	}
	status, expires := s.state(t)
	if status != "pending" || !expires.Equal(s.expires) {
		t.Errorf("payment %s, expiry %s; want pending and unchanged %s", status, expires, s.expires)
	}
}

func TestConfirmPayment_PaidAtGatewayRenewsOnce(t *testing.T) {
	const user uint = 62
	s := newConfirmSetup(t, 9312, user)
	gw := &fakeGateway{payment: &utils.DlocalPayment{Status: "PAID", OrderID: "order-1", Amount: 69, Currency: "USD"}}

	if code, msg := s.confirm(t, gw, user); code != http.StatusOK || msg != "company.payment.confirm.success" {
		t.Fatalf("confirm = %d %s, want 200 success", code, msg)
	}
	status, expires := s.state(t)
	want := company_models.AddMonths(s.expires, 1)
	if status != "paid" || !expires.Equal(want) {
		t.Fatalf("payment %s, expiry %s; want paid and %s", status, expires, want)
	}

	// A second return from checkout finds nothing pending and renews nothing.
	if code, _ := s.confirm(t, gw, user); code != http.StatusNotFound {
		t.Errorf("second confirm = %d, want 404", code)
	}
	if _, again := s.state(t); !again.Equal(want) {
		t.Errorf("expiry after second confirm = %s, want %s", again, want)
	}
}

// Paid at the gateway, but not this payment as created (another order, a
// smaller amount, another currency, or missing order): not applied, recorded
// for review, and the user is told it is under review.
func TestConfirmPayment_GatewayMismatchIsNotApplied(t *testing.T) {
	cases := map[string]utils.DlocalPayment{
		"other order":    {Status: "PAID", OrderID: "someone-else", Amount: 69, Currency: "USD"},
		"no order":       {Status: "PAID", Amount: 69, Currency: "USD"},
		"lower amount":   {Status: "PAID", OrderID: "order-1", Amount: 1, Currency: "USD"},
		"other currency": {Status: "PAID", OrderID: "order-1", Amount: 69, Currency: "EUR"},
	}
	tenant := uint(9320)
	for name, gwPayment := range cases {
		tenant++
		t.Run(name, func(t *testing.T) {
			const user uint = 64
			s := newConfirmSetup(t, tenant, user)
			p := gwPayment
			code, msg := s.confirm(t, &fakeGateway{payment: &p}, user)
			if code != http.StatusConflict || msg != "company.payment.confirm.review" {
				t.Fatalf("confirm = %d %s, want 409 review", code, msg)
			}
			status, expires := s.state(t)
			if status != company_models.PaymentStatusReview || !expires.Equal(s.expires) {
				t.Errorf("payment %s, expiry %s; want review and unchanged", status, expires)
			}
		})
	}
}

func TestConfirmPayment_RejectedOrUnreachableGateway(t *testing.T) {
	const user uint = 63
	s := newConfirmSetup(t, 9313, user)

	if code, msg := s.confirm(t, &fakeGateway{err: errors.New("timeout")}, user); code != http.StatusBadGateway || msg != "company.payment.confirm.gateway_error" {
		t.Errorf("gateway down: confirm = %d %s, want 502 gateway_error", code, msg)
	}
	if status, _ := s.state(t); status != "pending" {
		t.Errorf("payment after gateway error = %s, want pending", status)
	}

	rejected := &fakeGateway{payment: &utils.DlocalPayment{Status: "REJECTED", OrderID: "order-1", Amount: 69, Currency: "USD"}}
	if code, msg := s.confirm(t, rejected, user); code != http.StatusConflict || msg != "company.payment.confirm.not_paid" {
		t.Errorf("rejected: confirm = %d %s, want 409 not_paid", code, msg)
	}
	status, expires := s.state(t)
	if status != "rejected" || !expires.Equal(s.expires) {
		t.Errorf("payment %s, expiry %s; want rejected and unchanged", status, expires)
	}
}
