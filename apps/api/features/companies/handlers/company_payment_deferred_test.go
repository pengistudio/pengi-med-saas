package company_handlers

import (
	"net/http"
	"testing"
	"time"

	"pengi-med-saas/core/tenantdb"
	company_models "pengi-med-saas/features/companies/models"
	"pengi-med-saas/testutils"

	"go.uber.org/zap"
)

// schedule stores a pending change to "cheap" at the current expiry; paid
// adds a month of it, as a paid cheaper renewal does.
func (s switchSetup) schedule(t *testing.T, paid bool) {
	t.Helper()
	sub, _ := s.sub(t)
	at := sub.ExpiresAt
	updates := map[string]any{"next_plan_code": "cheap", "plan_change_at": at, "next_plan_paid": paid}
	if paid {
		updates["expires_at"] = company_models.AddMonths(at, 1)
	}
	if err := tenantdb.System(s.db).Model(&company_models.Subscription{}).Where("id = ?", sub.ID).Updates(updates).Error; err != nil {
		t.Fatal(err)
	}
}

func (s switchSetup) cancelChange(t *testing.T) (int, string) {
	t.Helper()
	h := NewCompanyPaymentHandler(s.db, zap.NewNop())
	c, _ := testutils.NewGinContext(s.fx.company.TenantID, int64(s.user))
	s.fx.signIn(c, s.user)
	res := h.CancelPlanChange(c)
	return res.Code, res.Message
}

// Cancelling a paid change would keep the dearer plan through months paid at
// the cheaper price: refused, nothing changes.
func TestCancelPlanChange_RefusesPaidChange(t *testing.T) {
	s := newSwitchSetup(t, 9341, time.Now().AddDate(0, 0, 20))
	s.schedule(t, true)

	code, msg := s.cancelChange(t)
	if code != http.StatusConflict || msg != "subscription.plan.change_already_paid" {
		t.Fatalf("cancel = %d %s, want 409 change_already_paid", code, msg)
	}
	if sub, _ := s.sub(t); sub.NextPlanCode != "cheap" || sub.PlanChangeAt == nil || !sub.NextPlanPaid {
		t.Errorf("paid change altered: %q %v %v", sub.NextPlanCode, sub.PlanChangeAt, sub.NextPlanPaid)
	}
}

func TestCancelPlanChange_RequestedChangeCanBeCancelled(t *testing.T) {
	s := newSwitchSetup(t, 9342, time.Now().AddDate(0, 0, 20))
	s.schedule(t, false)

	if code, msg := s.cancelChange(t); code != http.StatusOK {
		t.Fatalf("cancel = %d %s, want 200", code, msg)
	}
	if sub, _ := s.sub(t); sub.NextPlanCode != "" || sub.PlanChangeAt != nil {
		t.Errorf("change kept: %q %v", sub.NextPlanCode, sub.PlanChangeAt)
	}
}

// With a paid change pending, only more months of the scheduled plan can be
// bought; switching elsewhere or re-requesting it free is refused.
func TestPaySubscription_PaidChangeOnlyAllowsMoreMonthsOfIt(t *testing.T) {
	s := newSwitchSetup(t, 9343, time.Now().AddDate(0, 0, 20))
	s.schedule(t, true)
	before, _ := s.sub(t)

	for _, body := range []string{`{"plan_code":"max","months":1}`, `{"plan_code":"cheap"}`, `{}`, `{"plan_code":"free"}`} {
		if code, _ := s.pay(t, body); code != http.StatusConflict {
			t.Errorf("pay %s = %d, want 409", body, code)
		}
	}
	if after, _ := s.sub(t); after.NextPlanCode != "cheap" || !after.PlanChangeAt.Equal(*before.PlanChangeAt) || after.PlanCode != before.PlanCode {
		t.Fatalf("refused requests changed the subscription: %+v", after)
	}

	code, res := s.pay(t, `{"plan_code":"cheap","months":2}`)
	if code != http.StatusOK || res.SwitchType != "paid" || *s.checkout != 1 {
		t.Errorf("more months of the scheduled plan = %d %+v, want a paid checkout", code, res)
	}
}

func TestGetMySubscription_ReportsPaidChange(t *testing.T) {
	s := newSwitchSetup(t, 9344, time.Now().AddDate(0, 0, 20))
	s.schedule(t, true)
	h := NewCompanyPaymentHandler(s.db, zap.NewNop())
	c, _ := testutils.NewGinContext(s.fx.company.TenantID, int64(s.user))
	s.fx.signIn(c, s.user)
	res, ok := h.GetMySubscription(c).Data.(SubscriptionDetailResponse)
	if !ok || !res.NextPlanPaid || res.NextPlanCode != "cheap" {
		t.Errorf("detail = %+v, want next_plan_paid for cheap", res)
	}
}
