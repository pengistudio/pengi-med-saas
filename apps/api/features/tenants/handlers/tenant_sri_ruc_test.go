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

	"pengi-med-saas/core/tenantfiles"
	tenant_models "pengi-med-saas/features/tenants/models"
	"pengi-med-saas/testutils"
)

// The issuer RUC is validated when it changes; a RUC stored before the check
// does not block saving the other settings.
func TestUpdateSriInfo_ValidatesTheRucOnlyWhenItChanges(t *testing.T) {
	for _, tc := range []struct {
		name, stored, sent string
		wantCode           int
	}{
		{"valid natural person", "", "1710034065001", http.StatusOK},
		{"valid sociedad", "", "1790012345001", http.StatusOK},
		{"bad cédula", "", "1710034066001", http.StatusBadRequest},
		{"bad province", "", "2590012345001", http.StatusBadRequest},
		{"shape only", "", "1234567890001", http.StatusBadRequest},
		{"unchanged legacy RUC", "1234567890001", "1234567890001", http.StatusOK},
		{"unchanged legacy RUC, with spaces", "1234567890001", " 1234567890001 ", http.StatusOK},
		{"legacy RUC changed to another invalid one", "1234567890001", "1234567891001", http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := testutils.SetupTestDB(t, &tenant_models.Tenant{})
			now := time.Now().UnixNano()
			tenant := tenant_models.Tenant{Name: "Clinic", Slug: fmt.Sprintf("ruc-%d", now), DisplayToken: fmt.Sprintf("tok-ruc-%d", now), TaxID: tc.stored}
			if err := db.Create(&tenant).Error; err != nil {
				t.Fatal(err)
			}
			body, _ := json.Marshal(map[string]any{"tax_id": tc.sent, "trade_name": "Consultorio",
				"corporate_name": "Consultorio S.A.", "address": "Av. Amazonas"})
			h := NewTenantHandler(db, zap.NewNop(), tenantfiles.Disk(t.TempDir()))
			c, _ := testutils.NewGinContext(tenant.ID, 1)
			c.Request = httptest.NewRequest(http.MethodPut, "/tenants/sri-info", bytes.NewBuffer(body))
			c.Request.Header.Set("Content-Type", "application/json")
			resp := h.UpdateSriInfo(c)
			if resp.Code != tc.wantCode {
				t.Fatalf("code = %d (%s), want %d", resp.Code, resp.Message, tc.wantCode)
			}
			if tc.wantCode == http.StatusBadRequest && resp.Message != "tenant.sri_info.tax_id.invalid" {
				t.Fatalf("message = %s", resp.Message)
			}
		})
	}
}
