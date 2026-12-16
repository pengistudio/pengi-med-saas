package tenant_handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	core_errors "pengi-med-saas/core/errors"
	"pengi-med-saas/core/tenantfiles"
	billing_models "pengi-med-saas/features/billing/models"
	clinical_models "pengi-med-saas/features/clinical/models"
	tenant_models "pengi-med-saas/features/tenants/models"
	"pengi-med-saas/testutils"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

const promoteRUC = "1790012345001"

func newPromoteHandler(t *testing.T) (*TenantHandler, *gorm.DB) {
	t.Helper()
	db := testutils.SetupTestDB(t, &tenant_models.Tenant{}, &clinical_models.Patient{},
		&billing_models.Customer{}, &billing_models.CatalogItem{},
		&billing_models.Invoice{}, &billing_models.InvoiceItem{},
		&billing_models.CreditNote{}, &billing_models.CreditNoteItem{},
		&billing_models.DebitNote{}, &billing_models.DebitNoteMotive{})
	return NewTenantHandler(db, zap.NewNop(), tenantfiles.Disk(t.TempDir())), db
}

// eligibleTenant is a clinic in test with a valid RUC and a usable P12; with
// one authorized test invoice (withAuthorized) it meets every gate.
func eligibleTenant(t *testing.T, db *gorm.DB, withAuthorized bool) tenant_models.Tenant {
	t.Helper()
	now := time.Now().UnixNano()
	expires := time.Now().Add(365 * 24 * time.Hour)
	tenant := tenant_models.Tenant{Name: "Clinic", Slug: fmt.Sprintf("promote-%d", now), DisplayToken: fmt.Sprintf("tok-promote-%d", now),
		TaxID: promoteRUC, SriP12Path: "signature.p12", SriPassword: "legacy", SriCertExpiration: &expires}
	if err := db.Create(&tenant).Error; err != nil {
		t.Fatalf("create tenant: %v", err)
	}
	if tenant.SriEnvironment != tenant_models.SriEnvironmentTest {
		t.Fatalf("a new tenant starts in %q, want test (SRI_ENV unset)", tenant.SriEnvironment)
	}
	if withAuthorized {
		createInvoice(t, db, tenant.ID, billing_models.InvoiceStatusAuthorized, tenant_models.SriEnvironmentTest)
	}
	return tenant
}

func createInvoice(t *testing.T, db *gorm.DB, tenantID uint, status, env string) {
	t.Helper()
	invoice := billing_models.Invoice{TenantID: tenantID, DocumentCode: "01", EmissionType: "1", Sequential: fmt.Sprintf("%09d", time.Now().UnixNano()%1e9),
		IssueDate: time.Now(), EstablishmentCode: "001", EmissionPointCode: "001", Status: status}
	invoice.SriEnvironment = env
	invoice.AccessKey = testAccessKey(promoteRUC)
	if err := db.Create(&invoice).Error; err != nil {
		t.Fatalf("create invoice: %v", err)
	}
}

// testAccessKey is a 49-digit access key whose issuer is ruc.
func testAccessKey(ruc string) *string {
	key := "0112202601" + ruc + strings.Repeat("1", 26)
	return &key
}

func promote(t *testing.T, h *TenantHandler, tenantID uint, body map[string]any) (int, string) {
	t.Helper()
	raw, _ := json.Marshal(body)
	c, _ := testutils.NewGinContext(tenantID, 42)
	c.Set("user_id", int64(42))
	c.Set("username", "admin")
	c.Request = httptest.NewRequest(http.MethodPost, "/tenants/sri/production", bytes.NewReader(raw))
	c.Request.Header.Set("Content-Type", "application/json")
	resp := h.PromoteSriProduction(c)
	data, _ := json.Marshal(resp.Data)
	var parsed struct {
		ErrorCode string `json:"error_code"`
	}
	_ = json.Unmarshal(data, &parsed)
	return resp.Code, parsed.ErrorCode
}

func storedEnvironment(t *testing.T, db *gorm.DB, tenantID uint) string {
	t.Helper()
	var tenant tenant_models.Tenant
	if err := db.First(&tenant, tenantID).Error; err != nil {
		t.Fatalf("reload tenant: %v", err)
	}
	return tenant.SriEnvironment
}

func TestPromoteSriProduction_EligibleClinicMovesToProduction(t *testing.T) {
	h, db := newPromoteHandler(t)
	tenant := eligibleTenant(t, db, true)

	code, errCode := promote(t, h, tenant.ID, map[string]any{"confirm_tax_id": " " + promoteRUC + " "})
	if code != http.StatusOK {
		t.Fatalf("promote = %d %s, want 200", code, errCode)
	}
	if got := storedEnvironment(t, db, tenant.ID); got != tenant_models.SriEnvironmentProd {
		t.Fatalf("environment = %q, want prod", got)
	}

	// Already in production: a second confirmation changes nothing.
	code, errCode = promote(t, h, tenant.ID, map[string]any{"confirm_tax_id": promoteRUC})
	if code != http.StatusConflict || errCode != core_errors.ErrTenantSriAlreadyProduction.ErrorCode {
		t.Fatalf("second promote = %d %s, want 409 %s", code, errCode, core_errors.ErrTenantSriAlreadyProduction.ErrorCode)
	}
}

func TestPromoteSriProduction_EachGateBlocks(t *testing.T) {
	past := time.Now().Add(-24 * time.Hour)
	cases := []struct {
		name    string
		prepare func(t *testing.T, db *gorm.DB, tenant *tenant_models.Tenant)
		confirm string
	}{
		{"invalid RUC", func(t *testing.T, db *gorm.DB, tn *tenant_models.Tenant) {
			db.Model(tn).Update("tax_id", "1790012345")
		}, "1790012345"},
		{"no P12", func(t *testing.T, db *gorm.DB, tn *tenant_models.Tenant) {
			db.Model(tn).Update("sri_p12_path", "")
		}, promoteRUC},
		{"expired P12", func(t *testing.T, db *gorm.DB, tn *tenant_models.Tenant) {
			db.Model(tn).Update("sri_cert_expiration", past)
		}, promoteRUC},
		{"no authorized document", func(t *testing.T, db *gorm.DB, tn *tenant_models.Tenant) {}, promoteRUC},
		{"only pending test document", func(t *testing.T, db *gorm.DB, tn *tenant_models.Tenant) {
			createInvoice(t, db, tn.ID, billing_models.InvoiceStatusValidated, tenant_models.SriEnvironmentTest)
		}, promoteRUC},
		{"only a production document", func(t *testing.T, db *gorm.DB, tn *tenant_models.Tenant) {
			createInvoice(t, db, tn.ID, billing_models.InvoiceStatusAuthorized, tenant_models.SriEnvironmentProd)
		}, promoteRUC},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, db := newPromoteHandler(t)
			withAuthorized := tc.name == "invalid RUC" || tc.name == "no P12" || tc.name == "expired P12"
			tenant := eligibleTenant(t, db, withAuthorized)
			tc.prepare(t, db, &tenant)

			code, errCode := promote(t, h, tenant.ID, map[string]any{"confirm_tax_id": tc.confirm})
			if code != http.StatusUnprocessableEntity || errCode != core_errors.ErrTenantSriProductionNotEligible.ErrorCode {
				t.Fatalf("promote = %d %s, want 422 %s", code, errCode, core_errors.ErrTenantSriProductionNotEligible.ErrorCode)
			}
			if got := storedEnvironment(t, db, tenant.ID); got != tenant_models.SriEnvironmentTest {
				t.Fatalf("environment = %q, want test", got)
			}
		})
	}
}

func TestPromoteSriProduction_NeedsTheRUCTyped(t *testing.T) {
	h, db := newPromoteHandler(t)
	tenant := eligibleTenant(t, db, true)
	for _, confirm := range []string{"", "1790012345", "1790012345002"} {
		code, errCode := promote(t, h, tenant.ID, map[string]any{"confirm_tax_id": confirm})
		if code != http.StatusBadRequest || errCode != core_errors.ErrTenantSriProductionConfirmation.ErrorCode {
			t.Errorf("confirm %q = %d %s, want 400 %s", confirm, code, errCode, core_errors.ErrTenantSriProductionConfirmation.ErrorCode)
		}
	}
	if got := storedEnvironment(t, db, tenant.ID); got != tenant_models.SriEnvironmentTest {
		t.Fatalf("environment = %q after refused moves, want test", got)
	}
}

// The tenant is the request's own: another clinic's authorized invoice does
// not count, and a tenant id or an environment in the body is ignored.
func TestPromoteSriProduction_CannotPromoteAnotherTenant(t *testing.T) {
	h, db := newPromoteHandler(t)
	other := eligibleTenant(t, db, true)
	own := eligibleTenant(t, db, false)

	code, errCode := promote(t, h, own.ID, map[string]any{"confirm_tax_id": promoteRUC, "tenant_id": other.ID, "environment": "prod"})
	if code != http.StatusUnprocessableEntity || errCode != core_errors.ErrTenantSriProductionNotEligible.ErrorCode {
		t.Fatalf("promote = %d %s, want 422: the other clinic's invoice must not count", code, errCode)
	}
	for _, id := range []uint{own.ID, other.ID} {
		if got := storedEnvironment(t, db, id); got != tenant_models.SriEnvironmentTest {
			t.Fatalf("tenant %d environment = %q, want test", id, got)
		}
	}
}

// A credit or debit note authorized in test counts as well as an invoice.
func TestHasAuthorizedTestDocument_CountsNotes(t *testing.T) {
	h, db := newPromoteHandler(t)
	tenant := eligibleTenant(t, db, false)
	invoice := billing_models.Invoice{TenantID: tenant.ID, DocumentCode: "01", Sequential: "000000001", IssueDate: time.Now(), Status: billing_models.InvoiceStatusDraft}
	if err := db.Create(&invoice).Error; err != nil {
		t.Fatal(err)
	}
	note := billing_models.DebitNote{TenantID: tenant.ID, InvoiceID: invoice.ID, DocumentCode: "05", Sequential: "000000001", IssueDate: time.Now(), Status: billing_models.InvoiceStatusAuthorized}
	note.SriEnvironment = tenant_models.SriEnvironmentTest
	note.AccessKey = testAccessKey(promoteRUC)
	if err := db.Create(&note).Error; err != nil {
		t.Fatal(err)
	}
	if code, errCode := promote(t, h, tenant.ID, map[string]any{"confirm_tax_id": promoteRUC}); code != http.StatusOK {
		t.Fatalf("promote with an authorized debit note = %d %s, want 200", code, errCode)
	}
}

// A document authorized under a previous RUC proves nothing about the current one.
func TestPromoteSriProduction_DocumentOfAPreviousRUCDoesNotCount(t *testing.T) {
	h, db := newPromoteHandler(t)
	tenant := eligibleTenant(t, db, true)
	const newRUC = "1790011674001"
	if err := db.Model(&tenant).Update("tax_id", newRUC).Error; err != nil {
		t.Fatal(err)
	}
	if code, errCode := promote(t, h, tenant.ID, map[string]any{"confirm_tax_id": newRUC}); code != http.StatusUnprocessableEntity {
		t.Fatalf("promote after changing the RUC = %d %s, want 422", code, errCode)
	}
	if env := storedEnvironment(t, db, tenant.ID); env != tenant_models.SriEnvironmentTest {
		t.Fatalf("environment = %q, want test", env)
	}
}
