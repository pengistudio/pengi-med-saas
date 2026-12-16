package services

import (
	"bytes"
	"html/template"
	"strings"
	"testing"
	"time"

	"pengi-med-saas/core/pdfrender"
	billing_models "pengi-med-saas/features/billing/models"
	billing_templates "pengi-med-saas/features/billing/templates"
	tenant "pengi-med-saas/features/tenants/models"
)

// rideInvoice is an authorized invoice in env, paid with tabla 24 code 19.
func rideInvoice(env string) billing_models.Invoice {
	key := "2607202601179000000000110010010000000011855268517"
	now := time.Date(2026, 7, 26, 15, 0, 0, 0, time.UTC)
	patient := testPatient()
	return billing_models.Invoice{
		EstablishmentCode: "001", EmissionPointCode: "001", Sequential: "000000001",
		IssueDate: now, AccessKey: &key, AuthorizedAt: &now, Patient: &patient,
		PaymentMethod: "19",
		SriIssue:      billing_models.SriIssue{SriEnvironment: env},
		Items: []billing_models.InvoiceItem{{Description: "Consulta", Quantity: 1, UnitPrice: 40,
			TaxCode: "2", TaxPercentage: "0", Subtotal: 40}},
	}
}

func renderDefaultInvoiceRide(t *testing.T, data billing_templates.InvoiceRideData) string {
	t.Helper()
	tmpl, err := template.ParseFS(billing_templates.FS, billing_templates.InvoiceRide.File)
	if err != nil {
		t.Fatalf("parse invoice RIDE: %v", err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		t.Fatalf("render invoice RIDE: %v", err)
	}
	return buf.String()
}

// The invoice RIDE has what the notas' RIDE already had (research §3.4):
// EMISIÓN, the issuer legends, the forma de pago by name and the document's
// own ambiente.
func TestInvoiceRide_SharesTheNotesHeader(t *testing.T) {
	issuer := legendTenant("", "00000042", tenant.RimpeEntrepreneurLegend)
	data, err := buildInvoiceRideData(rideInvoice(tenant.SriEnvironmentProd), issuer, "Matriz")
	if err != nil {
		t.Fatalf("buildInvoiceRideData: %v", err)
	}
	if data.EmissionType != "NORMAL" || data.Environment != "PRODUCCIÓN" || data.TestEnvironment {
		t.Errorf("header = %q %q test=%v, want NORMAL PRODUCCIÓN test=false", data.EmissionType, data.Environment, data.TestEnvironment)
	}
	if data.PaymentMethod != "TARJETA DE CRÉDITO" || len(data.Payments) != 1 ||
		data.Payments[0].Method != "TARJETA DE CRÉDITO" || data.Payments[0].Value != data.Total {
		t.Errorf("payments = %q %+v, want tabla 24 label for the total %s", data.PaymentMethod, data.Payments, data.Total)
	}

	if data.WithholdingAgent == "" || data.RimpeTaxpayer == "" {
		t.Fatalf("issuer legends missing: %q %q", data.WithholdingAgent, data.RimpeTaxpayer)
	}
	html := renderDefaultInvoiceRide(t, data)
	for _, want := range []string{"EMISIÓN: NORMAL", "AMBIENTE: PRODUCCIÓN", "TARJETA DE CRÉDITO",
		"Agente de retención, resolución N.º " + data.WithholdingAgent, data.RimpeTaxpayer} {
		if !strings.Contains(html, want) {
			t.Errorf("invoice RIDE lacks %q", want)
		}
	}
	if strings.Contains(html, "test-banner\">") {
		t.Error("a production invoice RIDE carries the test banner")
	}

	// The notas' header is the same builder: same issuer fields.
	noteKey := "2607202604179000000000110010010000000021855268511"
	note := billing_models.CreditNote{ID: 2, AccessKey: &noteKey, IssueDate: time.Now(),
		Invoice: rideInvoice(tenant.SriEnvironmentProd), SriIssue: billing_models.SriIssue{SriEnvironment: tenant.SriEnvironmentProd}}
	noteData, err := buildCreditNoteRideData(note, nil, issuer, "Matriz")
	if err != nil {
		t.Fatalf("buildCreditNoteRideData: %v", err)
	}
	if noteData.RimpeTaxpayer != data.RimpeTaxpayer || noteData.WithholdingAgent != data.WithholdingAgent ||
		noteData.EmissionType != data.EmissionType || noteData.BuyerName != data.BuyerName {
		t.Errorf("note header %+v differs from the invoice's %+v", noteData.RideHeader, data.RideHeader)
	}
}

// Every RIDE of a pruebas document says, in a banner, that it has no tax validity.
func TestRides_TestEnvironmentBanner(t *testing.T) {
	data, err := buildInvoiceRideData(rideInvoice(tenant.SriEnvironmentTest), testTenant(), "Matriz")
	if err != nil {
		t.Fatalf("buildInvoiceRideData: %v", err)
	}
	if !data.TestEnvironment || data.Environment != "PRUEBAS" {
		t.Fatalf("test invoice: TestEnvironment=%v Environment=%q", data.TestEnvironment, data.Environment)
	}
	if html := renderDefaultInvoiceRide(t, data); !strings.Contains(html, "AMBIENTE DE PRUEBAS") {
		t.Error("test invoice RIDE lacks the PRUEBAS banner")
	}

	for _, doc := range []pdfrender.Document{billing_templates.CreditNoteRide, billing_templates.DebitNoteRide} {
		tmpl, err := template.ParseFS(billing_templates.FS, doc.File)
		if err != nil {
			t.Fatalf("parse %s: %v", doc.File, err)
		}
		var buf bytes.Buffer
		if err := tmpl.Execute(&buf, doc.Sample); err != nil { // samples are pruebas documents
			t.Fatalf("render %s: %v", doc.File, err)
		}
		if !strings.Contains(buf.String(), "AMBIENTE DE PRUEBAS") {
			t.Errorf("%s lacks the PRUEBAS banner", doc.File)
		}
	}
}

// legacyInvoiceTemplate reads every field the flat InvoiceRideData had before
// it embedded RideHeader: a tenant template uploaded then must still validate.
const legacyInvoiceTemplate = `<html><body>
{{.TradeName}} {{.CorporateName}} {{.TaxID}} {{.MainAddress}} {{.EstablishmentAddress}}
{{.Establishment}} {{.EmissionPoint}} {{.SpecialContributor}} {{.AccountingObliged}}
{{.WithholdingAgent}} {{.RimpeTaxpayer}} {{if .LogoDataURI}}<img src="{{.LogoDataURI}}">{{end}}
{{.Environment}} {{.AccessKey}} {{.AuthorizationDate}} {{.IssueDate}} {{.Sequential}} {{.BarcodeBase64}}
{{.BuyerName}} {{.BuyerIdentification}}
{{range .AdditionalInfo}}{{.Name}} {{.Value}}{{end}}
{{range .Items}}{{.Description}} {{.Quantity}} {{.UnitPrice}} {{.Discount}} {{.Total}}{{end}}
{{.Subtotal}} {{.Discount}} {{range .TaxSummary}}{{.Label}} {{.Base}} {{.Value}}{{end}} {{.Total}}
Forma de pago: {{.PaymentMethod}}
</body></html>`

func TestInvoiceRide_LegacyTenantTemplateStillValidates(t *testing.T) {
	if err := pdfrender.Validate(billing_templates.InvoiceRide, []byte(legacyInvoiceTemplate)); err != nil {
		t.Fatalf("a template written against the flat InvoiceRideData no longer validates: %v", err)
	}
}
