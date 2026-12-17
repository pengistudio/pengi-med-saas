package billing_handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	billing_models "pengi-med-saas/features/billing/models"
	clinical_models "pengi-med-saas/features/clinical/models"
	tenant_models "pengi-med-saas/features/tenants/models"
	"pengi-med-saas/testutils"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

func readinessJSON(t *testing.T, db *gorm.DB, tenantID uint) map[string]any {
	t.Helper()
	c, _ := testutils.NewGinContext(tenantID, 1)
	c.Request = httptest.NewRequest(http.MethodGet, "/billing/readiness", nil)
	resp := NewReadinessHandler(db, zap.NewNop(), nil).GetReadiness(c)
	if resp.Code != http.StatusOK {
		t.Fatalf("GetReadiness = %d %v", resp.Code, resp.Data)
	}
	raw, _ := json.Marshal(resp.Data)
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	return body
}

// The readiness tells the web whether the clinic may move itself to
// production and what is missing, so the web does not repeat the rules.
func TestGetReadiness_ExposesProductionEligibility(t *testing.T) {
	db := testutils.SetupTestDB(t, &tenant_models.Tenant{}, &clinical_models.Patient{}, &billing_models.Customer{},
		&billing_models.Invoice{}, &billing_models.InvoiceItem{}, &billing_models.CreditNote{}, &billing_models.CreditNoteItem{},
		&billing_models.DebitNote{}, &billing_models.DebitNoteMotive{})
	newTenant := func(env string) tenant_models.Tenant {
		now := time.Now().UnixNano()
		expires := time.Now().Add(365 * 24 * time.Hour)
		tn := tenant_models.Tenant{Name: "Clinic", Slug: fmt.Sprintf("ready-%d", now), DisplayToken: fmt.Sprintf("tok-ready-%d", now),
			TaxID: "1790012345001", SriP12Path: "signature.p12", SriPassword: "legacy", SriCertExpiration: &expires, SriEnvironment: env}
		if err := db.Create(&tn).Error; err != nil {
			t.Fatal(err)
		}
		return tn
	}

	missing := newTenant(tenant_models.SriEnvironmentTest)
	production, _ := readinessJSON(t, db, missing.ID)["production"].(map[string]any)
	if production == nil || production["eligible"] != false {
		t.Fatalf("production = %v, want not eligible", production)
	}
	if list, _ := production["missing"].([]any); len(list) != 1 || list[0] != "authorized_test_document" {
		t.Fatalf("missing = %v, want [authorized_test_document]", production["missing"])
	}

	eligible := newTenant(tenant_models.SriEnvironmentTest)
	invoice := billing_models.Invoice{TenantID: eligible.ID, DocumentCode: "01", Sequential: "000000001", IssueDate: time.Now(), Status: billing_models.InvoiceStatusAuthorized}
	invoice.SriEnvironment = tenant_models.SriEnvironmentTest
	// Issued with the tenant's RUC (positions 11-23 of the access key).
	accessKey := "0112202601" + eligible.TaxID + strings.Repeat("1", 26)
	invoice.AccessKey = &accessKey
	if err := db.Create(&invoice).Error; err != nil {
		t.Fatal(err)
	}
	production, _ = readinessJSON(t, db, eligible.ID)["production"].(map[string]any)
	if production == nil || production["eligible"] != true {
		t.Fatalf("production = %v, want eligible", production)
	}
	if list, ok := production["missing"].([]any); !ok || len(list) != 0 {
		t.Fatalf("missing = %#v, want an empty list (never null)", production["missing"])
	}

	prod := newTenant(tenant_models.SriEnvironmentProd)
	if _, ok := readinessJSON(t, db, prod.ID)["production"]; ok {
		t.Fatalf("a tenant in production must not get the production field")
	}
}
