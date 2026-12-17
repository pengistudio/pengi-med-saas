package tenant_handlers

import (
	"encoding/json"
	"net/http"
	"testing"

	tenant_models "pengi-med-saas/features/tenants/models"
)

// Saving the SRI settings never changes the ambiente: they have no such
// field, and one smuggled into the body is ignored. Only POST
// /tenants/sri/production (admin, after its gates) or the backoffice change
// it (ADR 0006).
func TestUpdateSriInfo_CannotChangeTheSriEnvironment(t *testing.T) {
	var body map[string]any
	if err := json.Unmarshal([]byte(sriInfoBody(t, "", "", false)), &body); err != nil {
		t.Fatal(err)
	}
	body["sri_environment"] = "prod"
	body["SriEnvironment"] = "prod"
	raw, _ := json.Marshal(body)

	code, _, stored := putSriInfo(t, string(raw))
	if code != http.StatusOK {
		t.Fatalf("UpdateSriInfo = %d", code)
	}
	if stored.SriEnvironment != tenant_models.SriEnvironmentTest {
		t.Fatalf("sri_environment = %q after a clinic save, want test", stored.SriEnvironment)
	}
}
