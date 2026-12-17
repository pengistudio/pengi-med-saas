// Package tenant_services holds tenant logic shared across features: whether
// the clinic is ready to issue SRI comprobantes (the readiness checklist the
// billing screens show and GET /tenants/sri/status summarizes).
package tenant_services

import (
	"errors"
	"strings"
	"time"

	"pengi-med-saas/core/config"
	"pengi-med-saas/core/pdfsign"
	"pengi-med-saas/core/secretbox"
	"pengi-med-saas/core/tenantfiles"
	tenant_models "pengi-med-saas/features/tenants/models"
)

// SignatureFileName is the tenant file holding the SRI P12 certificate
// (the same name the upload writes and the lifecycle signs with).
const SignatureFileName = "signature.p12"

// ExpiringSoon is how long before the certificate expires the checklist
// warns: enough to renew it with the Banco Central or a private entity.
const ExpiringSoon = 30 * 24 * time.Hour

// Severity of a failed check: an error blocks issuing, a warning does not.
const (
	SeverityError   = "error"
	SeverityWarning = "warning"
)

// Check codes. Stable: the web translates billing.readiness.<code>.
const (
	CheckSignatureUploaded    = "signature_uploaded"     // a P12 was uploaded
	CheckSignaturePassword    = "signature_password"     // its sealed password opens
	CheckSignatureReadable    = "signature_readable"     // the stored P12 opens with it
	CheckSignatureNotExpired  = "signature_not_expired"  // detail: expiration date (YYYY-MM-DD)
	CheckSignatureNotExpiring = "signature_not_expiring" // warning ≤ 30 days; detail: expiration date
	CheckSignatureRUC         = "signature_ruc"          // the certificate belongs to the issuer's RUC
	CheckIssuerRUC            = "issuer_ruc"             // 13 digits ending in 001
	CheckIssuerCorporateName  = "issuer_corporate_name"  // razón social
	CheckIssuerAddress        = "issuer_address"         // dirección matriz
	CheckEstablishmentCode    = "establishment_code"     // detail: the configured code
	CheckEmissionPoint        = "emission_point"         // detail: the configured code
	CheckSriEnvironment       = "sri_environment"        // informative; detail: test | production
)

// Details of the signature checks: why they failed, never the path, the
// password or the certificate subject.
const (
	DetailMissing        = "missing"
	DetailKeyUnavailable = "key_unavailable"
	DetailInvalid        = "invalid"
	DetailUnverified     = "unverified" // the RUC could not be compared (no RUC or an unknown certificate layout)
	EnvironmentTest      = "test"
	EnvironmentProd      = "production"
)

// Check is one item of the readiness checklist.
type Check struct {
	Code     string `json:"code"`
	OK       bool   `json:"ok"`
	Severity string `json:"severity"`
	Detail   string `json:"detail,omitempty"`
}

// Readiness says whether the clinic can issue comprobantes: Ready when no
// error-severity check fails (warnings never block).
type Readiness struct {
	Ready       bool    `json:"ready"`
	Environment string  `json:"environment"`
	Checks      []Check `json:"checks"`
	// Production: whether the clinic may move itself to production, set by
	// the readiness endpoint only while the tenant is in test.
	Production *ProductionEligibility `json:"production,omitempty"`
}

// SignatureConfigured reports whether the tenant has a P12 and its password
// stored and the certificate has not expired: what GetSriStatus calls
// is_configured. It does not open the file (see Evaluate for that).
func SignatureConfigured(t tenant_models.Tenant, now time.Time) bool {
	return signatureUploaded(t) && !expired(t.SriCertExpiration, now)
}

func signatureUploaded(t tenant_models.Tenant) bool {
	return t.SriP12Path != "" && t.HasSriPassword()
}

func expired(notAfter *time.Time, now time.Time) bool {
	return notAfter != nil && !now.Before(*notAfter)
}

// EnvironmentName names a tenant ambiente (tenant_models.SriEnvironment*) as
// the readiness API does: "test" or "production".
func EnvironmentName(sriEnvironment string) string {
	if tenant_models.IsSriProduction(sriEnvironment) {
		return EnvironmentProd
	}
	return EnvironmentTest
}

// Evaluate builds the checklist for tenant. files holds the tenant's P12
// (read only when one was uploaded); the ambiente is the tenant's own
// SriEnvironment, the one its new documents are issued in. The signature
// checks after signature_uploaded are listed only when the one before them
// could run: a missing P12 is one failed check, not five.
func Evaluate(t tenant_models.Tenant, files tenantfiles.Store, now time.Time) Readiness {
	var checks []Check
	add := func(code, severity string, ok bool, detail string) {
		checks = append(checks, Check{Code: code, OK: ok, Severity: severity, Detail: detail})
	}

	checks = append(checks, signatureChecks(t, files, now)...)

	ruc := strings.TrimSpace(t.TaxID)
	add(CheckIssuerRUC, SeverityError, config.ValidRUC(ruc), "")
	add(CheckIssuerCorporateName, SeverityError, strings.TrimSpace(t.CorporateName) != "", "")
	add(CheckIssuerAddress, SeverityError, strings.TrimSpace(t.Address) != "", "")
	add(CheckEstablishmentCode, SeverityError, tenant_models.ValidSriEmissionCode(t.SriEstablishmentCode), t.SriEstablishmentCode)
	add(CheckEmissionPoint, SeverityError, tenant_models.ValidSriEmissionCode(t.SriEmissionPoint), t.SriEmissionPoint)
	env := EnvironmentName(t.SriEnvironment)
	add(CheckSriEnvironment, SeverityWarning, true, env)

	ready := true
	for _, c := range checks {
		if !c.OK && c.Severity == SeverityError {
			ready = false
		}
	}
	return Readiness{Ready: ready, Environment: env, Checks: checks}
}

func signatureChecks(t tenant_models.Tenant, files tenantfiles.Store, now time.Time) []Check {
	if !signatureUploaded(t) {
		return []Check{{Code: CheckSignatureUploaded, OK: false, Severity: SeverityError, Detail: DetailMissing}}
	}
	checks := []Check{{Code: CheckSignatureUploaded, OK: true, Severity: SeverityError}}

	notAfter := t.SriCertExpiration
	cert, failed := openCertificate(t, files)
	checks = append(checks, failed...)
	if cert != nil {
		na := cert.NotAfter()
		notAfter = &na
	}

	if notAfter != nil {
		date := notAfter.Format(time.DateOnly)
		isExpired := expired(notAfter, now)
		checks = append(checks, Check{Code: CheckSignatureNotExpired, OK: !isExpired, Severity: SeverityError, Detail: date})
		if !isExpired {
			soon := notAfter.Sub(now) <= ExpiringSoon
			checks = append(checks, Check{Code: CheckSignatureNotExpiring, OK: !soon, Severity: SeverityWarning, Detail: date})
		}
	}

	if cert != nil {
		// Same rule as the upload: only a clear mismatch fails. PUT /sri/info
		// may change the RUC after the certificate was uploaded.
		ids, ruc := cert.TaxIDs(), strings.TrimSpace(t.TaxID)
		switch {
		case ruc == "" || len(ids) == 0:
			checks = append(checks, Check{Code: CheckSignatureRUC, OK: true, Severity: SeverityError, Detail: DetailUnverified})
		default:
			checks = append(checks, Check{Code: CheckSignatureRUC, OK: pdfsign.MatchesTaxID(ids, ruc), Severity: SeverityError})
		}
	}
	return checks
}

// openCertificate opens the stored P12 with the stored password. On failure
// it returns the failed check (password or file) and a nil certificate.
func openCertificate(t tenant_models.Tenant, files tenantfiles.Store) (*pdfsign.Certificate, []Check) {
	password, err := t.OpenSriPassword()
	if err != nil {
		detail := DetailInvalid
		if errors.Is(err, secretbox.ErrNoKey) {
			detail = DetailKeyUnavailable
		}
		return nil, []Check{{Code: CheckSignaturePassword, OK: false, Severity: SeverityError, Detail: detail}}
	}
	checks := []Check{{Code: CheckSignaturePassword, OK: true, Severity: SeverityError}}
	if files == nil {
		return nil, checks
	}
	data, err := files.Read(t.ID, SignatureFileName)
	if err != nil {
		return nil, append(checks, Check{Code: CheckSignatureReadable, OK: false, Severity: SeverityError, Detail: DetailMissing})
	}
	cert, err := pdfsign.Load(data, password)
	if err != nil {
		return nil, append(checks, Check{Code: CheckSignatureReadable, OK: false, Severity: SeverityError, Detail: DetailInvalid})
	}
	return cert, append(checks, Check{Code: CheckSignatureReadable, OK: true, Severity: SeverityError})
}
