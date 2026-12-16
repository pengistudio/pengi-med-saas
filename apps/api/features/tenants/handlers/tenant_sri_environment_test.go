package tenant_handlers

import (
	"encoding/json"
	"net/http"
	"testing"

	tenant_models "pengi-med-saas/features/tenants/models"
)

// A clinic (even its admin, with MANAGE_SRI_SETTINGS) can never move itself to
// producción: the SRI settings it saves have no ambiente, and one smuggled into
// the body is ignored. Only the backoffice changes it (ADR 0006).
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
