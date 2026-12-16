package tenant_handlers

import (
	"bytes"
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
)

func sriInfoBody(t *testing.T, withholdingAgent, rimpe string, microenterprise bool) string {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"tax_id": "1790012345001", "trade_name": "Consultorio", "corporate_name": "Consultorio S.A.",
		"address": "Av. Amazonas", "accounting_obliged": false, "special_contributor_number": "",
		"microenterprise_regime": microenterprise, "withholding_agent": withholdingAgent, "rimpe_taxpayer": rimpe,
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// putSriInfo saves the body on a fresh tenant whose legends start as
// "SI"/"5"/"RIMPE" and returns the response and the stored tenant.
func putSriInfo(t *testing.T, body string) (int, any, tenant_models.Tenant) {
	t.Helper()
	db := testutils.SetupTestDB(t, &tenant_models.Tenant{})
	now := time.Now().UnixNano()
	tenant := tenant_models.Tenant{
		Name: "Clinic", Slug: fmt.Sprintf("sri-info-%d", now), DisplayToken: fmt.Sprintf("tok-sri-info-%d", now),
		MicroenterpriseRegime: testutils.Ptr("SI"), WithholdingAgent: testutils.Ptr("5"), RimpeTaxpayer: testutils.Ptr(tenant_models.RimpeEntrepreneurLegend),
	}
	if err := db.Create(&tenant).Error; err != nil {
		t.Fatalf("create tenant: %v", err)
	}
	h := NewTenantHandler(db, zap.NewNop(), tenantfiles.Disk(t.TempDir()))
	c, _ := testutils.NewGinContext(tenant.ID, 1)
	c.Request = httptest.NewRequest(http.MethodPut, "/tenants/sri-info", bytes.NewBufferString(body))
	c.Request.Header.Set("Content-Type", "application/json")
	resp := h.UpdateSriInfo(c)

	var stored tenant_models.Tenant
	if err := db.First(&stored, tenant.ID).Error; err != nil {
		t.Fatal(err)
	}
	return resp.Code, resp.Data, stored
}

func deref(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

func TestUpdateSriInfo_NormalizesIssuerLegends(t *testing.T) {
	for _, tc := range []struct {
		name, agent, rimpe   string
		wantAgent, wantRimpe string
	}{
		{"blank legends", " ", "", "<nil>", "<nil>"},
		{"canonical values", "12345678", tenant_models.RimpeEntrepreneurLegend, "12345678", tenant_models.RimpeEntrepreneurLegend},
		{"popular business canonical", "1", tenant_models.RimpePopularBusinessLegend, "1", tenant_models.RimpePopularBusinessLegend},
		{"leading zeros and spaces", " 00000001 ", "rimpe", "1", tenant_models.RimpeEntrepreneurLegend},
		{"9 chars with a leading zero", "012345678", "contribuyente regimen rimpe", "12345678", tenant_models.RimpeEntrepreneurLegend},
		{"negocio popular short form", "", "Negocio popular", "<nil>", tenant_models.RimpePopularBusinessLegend},
		{"negocio popular without accent", "", "contribuyente negocio popular - regimen rimpe", "<nil>", tenant_models.RimpePopularBusinessLegend},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, _, stored := putSriInfo(t, sriInfoBody(t, tc.agent, tc.rimpe, true))
			if code != http.StatusOK {
				t.Fatalf("code = %d, want 200", code)
			}
			if got := deref(stored.WithholdingAgent); got != tc.wantAgent {
				t.Errorf("withholding_agent = %q, want %q", got, tc.wantAgent)
			}
			if got := deref(stored.RimpeTaxpayer); got != tc.wantRimpe {
				t.Errorf("rimpe_taxpayer = %q, want %q", got, tc.wantRimpe)
			}
			// microenterprise_regime: true is ignored and the old "SI" is cleared.
			if stored.MicroenterpriseRegime != nil {
				t.Errorf("microenterprise_regime = %q, want NULL", *stored.MicroenterpriseRegime)
			}
		})
	}
}

func TestUpdateSriInfo_RejectsInvalidIssuerLegends(t *testing.T) {
	for _, tc := range []struct {
		name, agent, rimpe string
		want               core_errors.AppError
	}{
		{"agent with letters", "NAC-DNCRASC20-00000001", "", core_errors.ErrTenantInvalidWithholdingAgent},
		{"agent of 9 digits", "123456789", "", core_errors.ErrTenantInvalidWithholdingAgent},
		{"agent all zeros", "0000", "", core_errors.ErrTenantInvalidWithholdingAgent},
		{"agent negative", "-5", "", core_errors.ErrTenantInvalidWithholdingAgent},
		{"rimpe SI", "", "SI", core_errors.ErrTenantInvalidRimpeTaxpayer},
		{"rimpe negated", "", "NO RIMPE", core_errors.ErrTenantInvalidRimpeTaxpayer},
		{"rimpe free text", "", "Régimen general", core_errors.ErrTenantInvalidRimpeTaxpayer},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, data, stored := putSriInfo(t, sriInfoBody(t, tc.agent, tc.rimpe, false))
			if code != http.StatusBadRequest {
				t.Fatalf("code = %d, want 400", code)
			}
			if appErr, ok := data.(core_errors.AppError); !ok || appErr.ErrorCode != tc.want.ErrorCode {
				t.Fatalf("data = %#v, want %s", data, tc.want.ErrorCode)
			}
			// Nothing is saved.
			if deref(stored.WithholdingAgent) != "5" || deref(stored.RimpeTaxpayer) != tenant_models.RimpeEntrepreneurLegend || deref(stored.MicroenterpriseRegime) != "SI" {
				t.Errorf("tenant changed on a rejected request: %q / %q / %q", deref(stored.WithholdingAgent), deref(stored.RimpeTaxpayer), deref(stored.MicroenterpriseRegime))
			}
		})
	}
}
