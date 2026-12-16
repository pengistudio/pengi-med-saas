package routes

import (
	"net/http"
	"testing"

	"pengi-med-saas/core/auth"
)

// The SRI ambiente is switched only from the backoffice: a clinic user's token
// (whatever its role and plan) never reaches the endpoint (ADR 0006).
func TestSriEnvironmentSwitch_IsBackofficeOnly(t *testing.T) {
	router, _ := backofficeRouter(t)
	webToken, err := auth.GenerateToken("admin.clinica", 1)
	if err != nil {
		t.Fatal(err)
	}
	if w := call(router, http.MethodPut, "/backoffice/companies/1/sri-environment", webToken); w.Code != http.StatusUnauthorized {
		t.Fatalf("PUT /backoffice/companies/1/sri-environment with a clinic token = %d, want 401", w.Code)
	}
	if w := call(router, http.MethodPut, "/backoffice/companies/1/sri-environment", ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("PUT /backoffice/companies/1/sri-environment without a token = %d, want 401", w.Code)
	}
}
