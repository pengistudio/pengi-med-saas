package backoffice_handlers

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"pengi-med-saas/core/utils"
	company_models "pengi-med-saas/features/companies/models"
	"pengi-med-saas/testutils"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

type fakeNotifications struct {
	configured bool
	validSig   bool
	status     string
	orderID    string
	amount     float64 // 0 = the payment's own 69
	lookups    int
}

func (f *fakeNotifications) NotificationConfigured() bool { return f.configured }
func (f *fakeNotifications) VerifyNotificationSignature(string, []byte) bool {
	return f.validSig
}
func (f *fakeNotifications) GetPayment(id string) (*utils.DlocalPayment, error) {
	f.lookups++
	amount := f.amount
	if amount == 0 {
		amount = 69
	}
	return &utils.DlocalPayment{ID: id, Status: f.status, OrderID: f.orderID, Amount: amount, Currency: "USD"}, nil
}

func webhookFixture(t *testing.T) (*gorm.DB, company_models.Subscription, company_models.SubscriptionPayment) {
	t.Helper()
	db := testutils.SetupTestDB(t, &company_models.Company{}, &company_models.Plan{}, &company_models.Subscription{}, &company_models.SubscriptionPayment{})
	company := company_models.Company{TradeName: "Clínica", PlanCode: "pro"}
	if err := db.Create(&company).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&company_models.Plan{Name: "Pro", Code: "pro", Price: 69}).Error; err != nil {
		t.Fatal(err)
	}
	sub := company_models.Subscription{
		CompanyID: company.ID, PlanCode: "pro", Status: "active",
		ExpiresAt: time.Date(2099, time.March, 15, 23, 59, 59, 0, company_models.SubscriptionLocation),
	}
	if err := db.Omit("Plan", "Company").Create(&sub).Error; err != nil {
		t.Fatal(err)
	}
	payment := company_models.SubscriptionPayment{
		CompanyID: company.ID, SubscriptionID: sub.ID, DlocalPaymentID: "DP-9", OrderID: "order-9",
		Amount: 69, Currency: "USD", Status: "pending", TargetPlanCode: "pro", Months: 1,
	}
	if err := db.Omit("Subscription").Create(&payment).Error; err != nil {
		t.Fatal(err)
	}
	return db, sub, payment
}

func postWebhook(db *gorm.DB, gw dlocalNotifications, body string) int {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/webhooks/dlocal", bytes.NewBufferString(body))
	c.Request.Header.Set("Authorization", "V2-HMAC-SHA256, Signature: abc")
	h := &BackofficePaymentHandler{db: db, logger: zap.NewNop(), gateway: gw}
	return h.HandleDlocalWebhook(c).Code
}

func paymentState(t *testing.T, db *gorm.DB, sub company_models.Subscription, payment company_models.SubscriptionPayment) (string, time.Time) {
	t.Helper()
	var p company_models.SubscriptionPayment
	var s company_models.Subscription
	db.First(&p, payment.ID)
	db.First(&s, sub.ID)
	return p.Status, s.ExpiresAt
}

// With no DLOCAL secret nothing is trusted, whatever the body says.
func TestDlocalWebhook_RejectedWhenNotConfigured(t *testing.T) {
	db, sub, payment := webhookFixture(t)
	gw := &fakeNotifications{configured: false, validSig: true, status: "PAID"}

	if code := postWebhook(db, gw, `{"payment_id":"DP-9"}`); code != http.StatusServiceUnavailable {
		t.Fatalf("code = %d, want 503", code)
	}
	if status, expires := paymentState(t, db, sub, payment); status != "pending" || !expires.Equal(sub.ExpiresAt) || gw.lookups != 0 {
		t.Errorf("unconfigured webhook changed state: %s %s lookups=%d", status, expires, gw.lookups)
	}
}

func TestDlocalWebhook_RejectedWithBadSignature(t *testing.T) {
	db, sub, payment := webhookFixture(t)
	gw := &fakeNotifications{configured: true, validSig: false, status: "PAID"}

	if code := postWebhook(db, gw, `{"payment_id":"DP-9"}`); code != http.StatusUnauthorized {
		t.Fatalf("code = %d, want 401", code)
	}
	if status, _ := paymentState(t, db, sub, payment); status != "pending" {
		t.Errorf("status = %s, want pending", status)
	}
}

// The status comes from the gateway, and a repeated notification renews once.
func TestDlocalWebhook_PaidAppliedOnceAcrossRetries(t *testing.T) {
	db, sub, payment := webhookFixture(t)
	gw := &fakeNotifications{configured: true, validSig: true, status: "PAID", orderID: "order-9"}
	want := company_models.AddMonths(sub.ExpiresAt, 1)

	for i := 0; i < 2; i++ {
		if code := postWebhook(db, gw, `{"payment_id":"DP-9"}`); code != http.StatusOK {
			t.Fatalf("delivery %d: code = %d, want 200", i, code)
		}
	}
	status, expires := paymentState(t, db, sub, payment)
	if status != "paid" || !expires.Equal(want) {
		t.Errorf("payment %s, expiry %s; want paid and %s (one month)", status, expires, want)
	}
}

// Paid at the gateway for a different amount, or without the order id: the
// money is recorded for review, the subscription is not extended.
func TestDlocalWebhook_MismatchGoesToReview(t *testing.T) {
	for name, gw := range map[string]*fakeNotifications{
		"lower amount": {configured: true, validSig: true, status: "PAID", orderID: "order-9", amount: 1},
		"no order id":  {configured: true, validSig: true, status: "PAID"},
	} {
		t.Run(name, func(t *testing.T) {
			db, sub, payment := webhookFixture(t)
			if code := postWebhook(db, gw, `{"payment_id":"DP-9"}`); code != http.StatusOK {
				t.Fatalf("code = %d, want 200", code)
			}
			status, expires := paymentState(t, db, sub, payment)
			if status != company_models.PaymentStatusReview || !expires.Equal(sub.ExpiresAt) {
				t.Errorf("payment %s, expiry %s; want review and unchanged", status, expires)
			}
		})
	}
}

// A body that claims PAID is ignored when the gateway says otherwise.
func TestDlocalWebhook_BodyStatusIsIgnored(t *testing.T) {
	db, sub, payment := webhookFixture(t)
	gw := &fakeNotifications{configured: true, validSig: true, status: "PENDING", orderID: "order-9"}

	if code := postWebhook(db, gw, `{"payment_id":"DP-9","status":"PAID"}`); code != http.StatusOK {
		t.Fatalf("code = %d, want 200", code)
	}
	if status, expires := paymentState(t, db, sub, payment); status != "pending" || !expires.Equal(sub.ExpiresAt) {
		t.Errorf("payment %s, expiry %s; want unchanged", status, expires)
	}
}
