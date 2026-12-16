package tenant_models

import (
	"strings"

	"pengi-med-saas/core/config"

	"gorm.io/gorm"
)

// SRI ambiente of a tenant and of each of its documents
// (docs/adr/0006-ambiente-sri-por-tenant.md). Stored as these words; the XML
// and the access key carry the SRI code (AmbienteCode).
const (
	SriEnvironmentTest = "test" // pruebas (celcer): no tax effect
	SriEnvironmentProd = "prod" // producción: documents with tax effect
)

// NormalizeSriEnvironment maps "prod", "production" or the SRI code "2"
// (case-insensitive) to SriEnvironmentProd and anything else to
// SriEnvironmentTest: an unknown value never issues with tax effect.
func NormalizeSriEnvironment(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case SriEnvironmentProd, "production", "2":
		return SriEnvironmentProd
	}
	return SriEnvironmentTest
}

// IsSriProduction reports whether env is producción.
func IsSriProduction(env string) bool {
	return NormalizeSriEnvironment(env) == SriEnvironmentProd
}

// AmbienteCode is the SRI ambiente code of env: "2" producción, "1" pruebas.
func AmbienteCode(env string) string {
	if IsSriProduction(env) {
		return "2"
	}
	return "1"
}

// DefaultSriEnvironment is the ambiente a new tenant starts in: SRI_ENV, read
// only for that. Existing tenants and documents keep their own.
func DefaultSriEnvironment() string {
	return NormalizeSriEnvironment(config.Get().SRIEnv)
}

// BeforeCreate starts a new tenant in DefaultSriEnvironment unless its
// creator chose one. Every creation path (signup, backoffice, seeds) goes
// through it.
func (t *Tenant) BeforeCreate(*gorm.DB) error {
	if strings.TrimSpace(t.SriEnvironment) == "" {
		t.SriEnvironment = DefaultSriEnvironment()
	} else {
		t.SriEnvironment = NormalizeSriEnvironment(t.SriEnvironment)
	}
	return nil
}
