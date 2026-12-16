package tenant_services

import (
	"strings"
	"testing"
	"time"

	"pengi-med-saas/core/pdfsign/pdfsigntest"
	"pengi-med-saas/core/secretbox"
	"pengi-med-saas/core/tenantfiles"
	tenant_models "pengi-med-saas/features/tenants/models"
)

const testRUC = "1790012345001"

var now = time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

// readyTenant is a clinic with everything in place: a company certificate of
// its RUC valid for a year, sealed password, issuer data and 001-001.
func readyTenant(t *testing.T, p12 []byte, password string) (tenant_models.Tenant, tenantfiles.Store) {
	t.Helper()
	tenant := tenant_models.Tenant{
		TaxID: testRUC, CorporateName: "Clínica S.A.", Address: "Av. Amazonas 123",
		SriEstablishmentCode: "001", SriEmissionPoint: "001", SriP12Path: "/storage/tenants/1/signature.p12",
	}
	tenant.ID = 1
	box, err := secretbox.FromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if err := tenant.SealSriPassword(box, password); err != nil {
		t.Fatal(err)
	}
	files := tenantfiles.Memory()
	if err := files.Write(tenant.ID, SignatureFileName, p12); err != nil {
		t.Fatal(err)
	}
	return tenant, files
}

func companyP12(t *testing.T, ruc string, notAfter time.Time) []byte {
	return pdfsigntest.P12With(t, pdfsigntest.Cert{CommonName: "CLINICA", Extensions: map[string]string{
		"1.3.6.1.4.1.37947.3.1":  "1710034065",
		"1.3.6.1.4.1.37947.3.11": ruc,
	}}, "ok", notAfter)
}

func checkByCode(r Readiness) map[string]Check {
	out := map[string]Check{}
	for _, c := range r.Checks {
		out[c.Code] = c
	}
	return out
}

func TestEvaluate_Ready(t *testing.T) {
	tenant, files := readyTenant(t, companyP12(t, testRUC, now.AddDate(1, 0, 0)), "ok")
	tenant.SriEnvironment = tenant_models.SriEnvironmentProd
	r := Evaluate(tenant, files, now)
	if !r.Ready || r.Environment != EnvironmentProd {
		t.Fatalf("ready=%v env=%s, want true production: %+v", r.Ready, r.Environment, r.Checks)
	}
	want := []string{CheckSignatureUploaded, CheckSignaturePassword, CheckSignatureReadable, CheckSignatureNotExpired,
		CheckSignatureNotExpiring, CheckSignatureRUC, CheckIssuerRUC, CheckIssuerCorporateName, CheckIssuerAddress,
		CheckEstablishmentCode, CheckEmissionPoint, CheckSriEnvironment}
	if len(r.Checks) != len(want) {
		t.Fatalf("checks = %+v", r.Checks)
	}
	for i, c := range r.Checks {
		if c.Code != want[i] || !c.OK {
			t.Errorf("check %d = %+v, want %s ok", i, c, want[i])
		}
		// Never the path, the password or the certificate holder.
		if strings.Contains(c.Detail, "/") || strings.Contains(c.Detail, "CLINICA") || c.Detail == "ok" {
			t.Errorf("check %s leaks %q", c.Code, c.Detail)
		}
	}
	if got := checkByCode(r)[CheckSignatureNotExpired].Detail; got != "2027-12-15" {
		t.Errorf("expiration detail = %q", got)
	}
}

func TestEvaluate_NoSignatureIsOneError(t *testing.T) {
	tenant := tenant_models.Tenant{TaxID: testRUC, CorporateName: "X", Address: "Y", SriEstablishmentCode: "001", SriEmissionPoint: "001"}
	r := Evaluate(tenant, tenantfiles.Memory(), now)
	checks := checkByCode(r)
	if r.Ready || checks[CheckSignatureUploaded].OK || checks[CheckSignatureUploaded].Detail != DetailMissing {
		t.Fatalf("readiness = %+v", r)
	}
	for _, code := range []string{CheckSignaturePassword, CheckSignatureReadable, CheckSignatureNotExpired, CheckSignatureRUC} {
		if _, ok := checks[code]; ok {
			t.Errorf("%s listed without a signature", code)
		}
	}
	if env := checks[CheckSriEnvironment]; !env.OK || env.Detail != EnvironmentTest || r.Environment != EnvironmentTest {
		t.Errorf("environment = %+v", env)
	}
}

func TestEvaluate_SignatureProblems(t *testing.T) {
	cases := []struct {
		name      string
		setup     func(t *testing.T) (tenant_models.Tenant, tenantfiles.Store)
		code      string
		severity  string
		detail    string
		wantReady bool
	}{
		{"expiring in 10 days warns only", func(t *testing.T) (tenant_models.Tenant, tenantfiles.Store) {
			return readyTenant(t, companyP12(t, testRUC, now.AddDate(0, 0, 10)), "ok")
		}, CheckSignatureNotExpiring, SeverityWarning, "2026-12-25", true},
		{"expired", func(t *testing.T) (tenant_models.Tenant, tenantfiles.Store) {
			return readyTenant(t, companyP12(t, testRUC, now.AddDate(0, 0, -1)), "ok")
		}, CheckSignatureNotExpired, SeverityError, "2026-12-14", false},
		{"another taxpayer's certificate", func(t *testing.T) (tenant_models.Tenant, tenantfiles.Store) {
			return readyTenant(t, companyP12(t, "0990012345001", now.AddDate(1, 0, 0)), "ok")
		}, CheckSignatureRUC, SeverityError, "", false},
		{"password does not open the P12", func(t *testing.T) (tenant_models.Tenant, tenantfiles.Store) {
			return readyTenant(t, companyP12(t, testRUC, now.AddDate(1, 0, 0)), "wrong")
		}, CheckSignatureReadable, SeverityError, DetailInvalid, false},
		{"file gone", func(t *testing.T) (tenant_models.Tenant, tenantfiles.Store) {
			tenant, _ := readyTenant(t, companyP12(t, testRUC, now.AddDate(1, 0, 0)), "ok")
			return tenant, tenantfiles.Memory()
		}, CheckSignatureReadable, SeverityError, DetailMissing, false},
		{"sealed password does not open", func(t *testing.T) (tenant_models.Tenant, tenantfiles.Store) {
			tenant, files := readyTenant(t, companyP12(t, testRUC, now.AddDate(1, 0, 0)), "ok")
			tenant.SriPasswordEncrypted = "not-a-sealed-value"
			return tenant, files
		}, CheckSignaturePassword, SeverityError, DetailInvalid, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tenant, files := tc.setup(t)
			r := Evaluate(tenant, files, now)
			c, ok := checkByCode(r)[tc.code]
			if !ok || c.OK || c.Severity != tc.severity || c.Detail != tc.detail {
				t.Fatalf("%s = %+v (listed %v), want failed %s %q", tc.code, c, ok, tc.severity, tc.detail)
			}
			if r.Ready != tc.wantReady {
				t.Errorf("ready = %v, want %v: %+v", r.Ready, tc.wantReady, r.Checks)
			}
		})
	}
}

// A tenant without RUC (or a certificate layout without one) is not refused
// for the RUC match, as on upload; the RUC check itself fails.
func TestEvaluate_RUCUnverified(t *testing.T) {
	tenant, files := readyTenant(t, companyP12(t, testRUC, now.AddDate(1, 0, 0)), "ok")
	tenant.TaxID = ""
	checks := checkByCode(Evaluate(tenant, files, now))
	if c := checks[CheckSignatureRUC]; !c.OK || c.Detail != DetailUnverified {
		t.Errorf("signature_ruc = %+v, want ok unverified", c)
	}
	if checks[CheckIssuerRUC].OK {
		t.Errorf("issuer_ruc ok without RUC")
	}
}

func TestEvaluate_IssuerData(t *testing.T) {
	tenant, files := readyTenant(t, companyP12(t, testRUC, now.AddDate(1, 0, 0)), "ok")
	tenant.TaxID, tenant.CorporateName, tenant.Address = "1790012345", " ", ""
	tenant.SriEstablishmentCode, tenant.SriEmissionPoint = "000", "12"
	r := Evaluate(tenant, files, now)
	checks := checkByCode(r)
	for _, code := range []string{CheckIssuerRUC, CheckIssuerCorporateName, CheckIssuerAddress, CheckEstablishmentCode, CheckEmissionPoint} {
		if c := checks[code]; c.OK || c.Severity != SeverityError {
			t.Errorf("%s = %+v, want failed error", code, c)
		}
	}
	if r.Ready {
		t.Error("ready with invalid issuer data")
	}
	if checks[CheckEstablishmentCode].Detail != "000" {
		t.Errorf("establishment detail = %q", checks[CheckEstablishmentCode].Detail)
	}
}

func TestSignatureConfigured(t *testing.T) {
	expired := now.Add(-time.Hour)
	later := now.Add(time.Hour)
	base := tenant_models.Tenant{SriP12Path: "x", SriPasswordEncrypted: "sealed"}
	for _, tc := range []struct {
		name   string
		tenant tenant_models.Tenant
		want   bool
	}{
		{"configured", base, true},
		{"valid until later", func() tenant_models.Tenant { t := base; t.SriCertExpiration = &later; return t }(), true},
		{"expired", func() tenant_models.Tenant { t := base; t.SriCertExpiration = &expired; return t }(), false},
		{"no password", tenant_models.Tenant{SriP12Path: "x"}, false},
		{"no file", tenant_models.Tenant{SriPasswordEncrypted: "sealed"}, false},
	} {
		if got := SignatureConfigured(tc.tenant, now); got != tc.want {
			t.Errorf("%s = %v, want %v", tc.name, got, tc.want)
		}
	}
}
