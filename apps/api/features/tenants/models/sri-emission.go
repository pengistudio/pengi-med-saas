package tenant_models

import "strings"

// DefaultSriEmissionCode is the establecimiento and punto de emisión of a
// clinic that never configured them: the SRI gives every RUC its 001-001.
const DefaultSriEmissionCode = "001"

// ValidSriEmissionCode reports whether code is a valid establecimiento or
// punto de emisión (ficha técnica: estab and ptoEmi are three digits; "000"
// does not exist). A wrong code silently starts a new sequential counter.
func ValidSriEmissionCode(code string) bool {
	if len(code) != 3 || code == "000" {
		return false
	}
	return strings.Trim(code, "0123456789") == ""
}

// SriEmissionCodes returns the tenant's establecimiento and punto de emisión,
// falling back to the default for a value that is empty or invalid (never
// stored by current code).
func (t Tenant) SriEmissionCodes() (establishment, emissionPoint string) {
	establishment, emissionPoint = strings.TrimSpace(t.SriEstablishmentCode), strings.TrimSpace(t.SriEmissionPoint)
	if !ValidSriEmissionCode(establishment) {
		establishment = DefaultSriEmissionCode
	}
	if !ValidSriEmissionCode(emissionPoint) {
		emissionPoint = DefaultSriEmissionCode
	}
	return establishment, emissionPoint
}
