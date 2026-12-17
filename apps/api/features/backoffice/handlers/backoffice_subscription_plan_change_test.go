package backoffice_handlers

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"pengi-med-saas/core/envelope"
	company_models "pengi-med-saas/features/companies/models"
	"pengi-med-saas/testutils"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// An admin setting another plan drops any scheduled change, which would
// otherwise switch the clinic again on its date.
func TestUpdateSubscription_PlanChangeClearsScheduledChange(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := testutils.SetupTestDB(t, &company_models.Company{}, &company_models.Plan{}, &company_models.Subscription{})
	company := company_models.Company{TradeName: "Clínica Norte"}
	if err := db.Create(&company).Error; err != nil {
		t.Fatal(err)
	}
	at := time.Now().AddDate(0, 0, 10)
	sub := company_models.Subscription{
		CompanyID: company.ID, PlanCode: "pro", Status: "active", ExpiresAt: time.Now().AddDate(0, 2, 0),
		NextPlanCode: "cheap", PlanChangeAt: &at, NextPlanPaid: true,
	}
	if err := db.Omit("Plan", "Company").Create(&sub).Error; err != nil {
		t.Fatal(err)
	}

	h := NewBackofficeSubscriptionHandler(db, zap.NewNop())
	router := gin.New()
	router.PUT("/backoffice/subscriptions/:id", envelope.Handle(h.UpdateSubscription))
	put := func(body string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPut, "/backoffice/subscriptions/"+strconv.FormatUint(uint64(sub.ID), 10), strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("PUT %s = %d: %s", body, w.Code, w.Body.String())
		}
	}
	reload := func() company_models.Subscription {
		var s company_models.Subscription
		db.First(&s, sub.ID)
		return s
	}

	// Same plan (e.g. only the status): the scheduled change stays.
	put(`{"plan_code":"pro","status":"active"}`)
	if s := reload(); s.NextPlanCode != "cheap" || s.PlanChangeAt == nil || !s.NextPlanPaid {
		t.Fatalf("same plan cleared the change: %q %v %v", s.NextPlanCode, s.PlanChangeAt, s.NextPlanPaid)
	}

	put(`{"plan_code":"max"}`)
	if s := reload(); s.PlanCode != "max" || s.NextPlanCode != "" || s.PlanChangeAt != nil || s.NextPlanPaid {
		t.Errorf("after admin plan change: plan %s next %q at %v paid %v", s.PlanCode, s.NextPlanCode, s.PlanChangeAt, s.NextPlanPaid)
	}
}
