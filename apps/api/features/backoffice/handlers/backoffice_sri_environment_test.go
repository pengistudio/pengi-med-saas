package backoffice_handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	core_errors "pengi-med-saas/core/errors"
	company_models "pengi-med-saas/features/companies/models"
	tenant_models "pengi-med-saas/features/tenants/models"
	"pengi-med-saas/testutils"
)

const sriEnvRUC = "1790012345001"

func setupSriEnvironment(t *testing.T, taxID string) (*BackofficeCompanyHandler, *company_models.Company, func() string) {
	t.Helper()
	db := testutils.SetupTestDB(t, &tenant_models.Tenant{}, &company_models.Company{})
	h := NewBackofficeCompanyHandler(db, zap.NewNop())
	now := time.Now().UnixNano()
	tenant := tenant_models.Tenant{Name: "Clinic", Slug: fmt.Sprintf("sri-env-%d", now), DisplayToken: fmt.Sprintf("tok-sri-env-%d", now), TaxID: taxID}
	if err := db.Create(&tenant).Error; err != nil {
		t.Fatal(err)
	}
	if tenant.SriEnvironment != tenant_models.SriEnvironmentTest {
		t.Fatalf("a new tenant starts in %q, want test (SRI_ENV unset)", tenant.SriEnvironment)
	}
	company := company_models.Company{LegalName: "Clinic S.A.", TradeName: "Clinic", TenantID: tenant.ID}
	if err := db.Create(&company).Error; err != nil {
		t.Fatal(err)
	}
	current := func() string {
		var stored tenant_models.Tenant
		db.First(&stored, tenant.ID)
		return stored.SriEnvironment
	}
	return h, &company, current
}

func sriEnvCtx(companyID uint, body map[string]any) *gin.Context {
	raw, _ := json.Marshal(body)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPut, "/", bytes.NewReader(raw))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "id", Value: fmt.Sprint(companyID)}}
	return c
}

func errorCode(t *testing.T, data any) string {
	t.Helper()
	raw, _ := json.Marshal(data)
	var body struct {
		ErrorCode string `json:"error_code"`
	}
	_ = json.Unmarshal(raw, &body)
	return body.ErrorCode
}

func TestUpdateSriEnvironment_ProductionNeedsTheRUCTyped(t *testing.T) {
	h, company, current := setupSriEnvironment(t, sriEnvRUC)

	for _, confirm := range []string{"", "1790012345", "1790012345002"} {
		resp := h.UpdateSriEnvironment(sriEnvCtx(company.ID, map[string]any{"environment": "prod", "confirm_tax_id": confirm}))
		if resp.Code != http.StatusBadRequest || errorCode(t, resp.Data) != core_errors.ErrBackofficeSriEnvConfirmation.ErrorCode {
			t.Errorf("confirm %q: %d %v, want 400 %s", confirm, resp.Code, resp.Data, core_errors.ErrBackofficeSriEnvConfirmation.ErrorCode)
		}
	}
	if got := current(); got != tenant_models.SriEnvironmentTest {
		t.Fatalf("environment = %q after refused moves, want test", got)
	}

	resp := h.UpdateSriEnvironment(sriEnvCtx(company.ID, map[string]any{"environment": "prod", "confirm_tax_id": " " + sriEnvRUC + " "}))
	if resp.Code != http.StatusOK {
		t.Fatalf("confirmed move = %d %v", resp.Code, resp.Data)
	}
	if got := current(); got != tenant_models.SriEnvironmentProd {
		t.Fatalf("environment = %q, want prod", got)
	}

	// Back to pruebas needs no confirmation.
	if resp := h.UpdateSriEnvironment(sriEnvCtx(company.ID, map[string]any{"environment": "test"})); resp.Code != http.StatusOK {
		t.Fatalf("move back to test = %d %v", resp.Code, resp.Data)
	}
	if got := current(); got != tenant_models.SriEnvironmentTest {
		t.Fatalf("environment = %q, want test", got)
	}
}

func TestUpdateSriEnvironment_ProductionNeedsAValidRUC(t *testing.T) {
	h, company, current := setupSriEnvironment(t, "")
	resp := h.UpdateSriEnvironment(sriEnvCtx(company.ID, map[string]any{"environment": "prod", "confirm_tax_id": ""}))
	if resp.Code != http.StatusUnprocessableEntity || errorCode(t, resp.Data) != core_errors.ErrBackofficeSriEnvNoRUC.ErrorCode {
		t.Fatalf("no RUC = %d %v, want 422 %s", resp.Code, resp.Data, core_errors.ErrBackofficeSriEnvNoRUC.ErrorCode)
	}
	if got := current(); got != tenant_models.SriEnvironmentTest {
		t.Fatalf("environment = %q, want test", got)
	}
}

func TestUpdateSriEnvironment_RejectsUnknownValuesAndCompanies(t *testing.T) {
	h, company, current := setupSriEnvironment(t, sriEnvRUC)
	for _, env := range []string{"", "2", "production", "celcer"} {
		resp := h.UpdateSriEnvironment(sriEnvCtx(company.ID, map[string]any{"environment": env, "confirm_tax_id": sriEnvRUC}))
		if resp.Code != http.StatusBadRequest {
			t.Errorf("environment %q = %d, want 400", env, resp.Code)
		}
	}
	if got := current(); got != tenant_models.SriEnvironmentTest {
		t.Fatalf("environment = %q, want test", got)
	}
	if resp := h.UpdateSriEnvironment(sriEnvCtx(company.ID+99, map[string]any{"environment": "test"})); resp.Code != http.StatusNotFound {
		t.Fatalf("unknown company = %d, want 404", resp.Code)
	}
}

func TestNewTenant_StartsInSriEnvDefault(t *testing.T) {
	db := testutils.SetupTestDB(t, &tenant_models.Tenant{})
	t.Setenv("SRI_ENV", "prod")
	now := time.Now().UnixNano()
	tenant := tenant_models.Tenant{Name: "New", Slug: fmt.Sprintf("sri-env-new-%d", now), DisplayToken: fmt.Sprintf("tok-sri-env-new-%d", now)}
	if err := db.Create(&tenant).Error; err != nil {
		t.Fatal(err)
	}
	if tenant.SriEnvironment != tenant_models.SriEnvironmentProd {
		t.Fatalf("new tenant with SRI_ENV=prod starts in %q, want prod", tenant.SriEnvironment)
	}
}
