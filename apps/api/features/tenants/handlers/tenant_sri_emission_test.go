package tenant_handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.uber.org/zap"

	core_errors "pengi-med-saas/core/errors"
	"pengi-med-saas/core/tenantfiles"
	tenant_models "pengi-med-saas/features/tenants/models"
	"pengi-med-saas/testutils"

	"github.com/gin-gonic/gin"
)

// sriInfoBodyWith is sriInfoBody plus the given extra fields.
func sriInfoBodyWith(t *testing.T, extra map[string]any) string {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal([]byte(sriInfoBody(t, "", "", false)), &body); err != nil {
		t.Fatal(err)
	}
	for k, v := range extra {
		body[k] = v
	}
	out, _ := json.Marshal(body)
	return string(out)
}

func TestUpdateSriInfo_EmissionCodes(t *testing.T) {
	// Older clients do not send them: the stored value (column default 001) stays.
	code, _, stored := putSriInfo(t, sriInfoBody(t, "", "", false))
	if code != http.StatusOK || stored.SriEstablishmentCode != "001" || stored.SriEmissionPoint != "001" {
		t.Fatalf("without codes: %d %q-%q, want 200 001-001", code, stored.SriEstablishmentCode, stored.SriEmissionPoint)
	}

	code, _, stored = putSriInfo(t, sriInfoBodyWith(t, map[string]any{"sri_establishment_code": " 002 ", "sri_emission_point": "010"}))
	if code != http.StatusOK || stored.SriEstablishmentCode != "002" || stored.SriEmissionPoint != "010" {
		t.Fatalf("with codes: %d %q-%q, want 200 002-010", code, stored.SriEstablishmentCode, stored.SriEmissionPoint)
	}

	for _, bad := range []map[string]any{
		{"sri_establishment_code": "000"},
		{"sri_emission_point": "1"},
		{"sri_emission_point": "A01"},
		{"sri_establishment_code": ""},
	} {
		code, data, stored := putSriInfo(t, sriInfoBodyWith(t, bad))
		appErr, _ := data.(core_errors.AppError)
		if code != http.StatusBadRequest || appErr.ErrorCode != core_errors.ErrTenantInvalidEmissionCodes.ErrorCode {
			t.Errorf("%v = %d %v, want 400 %s", bad, code, data, core_errors.ErrTenantInvalidEmissionCodes.ErrorCode)
		}
		if stored.TaxID != "" {
			t.Errorf("%v: the tenant was saved", bad)
		}
	}
}

func TestGetSriStatus_IncludesEmissionCodes(t *testing.T) {
	db := testutils.SetupTestDB(t, &tenant_models.Tenant{})
	now := time.Now().UnixNano()
	tenant := tenant_models.Tenant{Name: "Clinic", Slug: fmt.Sprintf("sri-st-%d", now), DisplayToken: fmt.Sprintf("tok-sri-st-%d", now), SriEmissionPoint: "004"}
	if err := db.Create(&tenant).Error; err != nil {
		t.Fatal(err)
	}
	c, _ := testutils.NewGinContext(tenant.ID, 1)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	resp := NewTenantHandler(db, zap.NewNop(), tenantfiles.Disk(t.TempDir())).GetSriStatus(c)
	data := resp.Data.(gin.H)
	if resp.Code != http.StatusOK || data["sri_establishment_code"] != "001" || data["sri_emission_point"] != "004" || data["is_configured"] != false {
		t.Fatalf("status = %d %v", resp.Code, data)
	}
}
