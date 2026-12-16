package services

import (
	"encoding/xml"
	"fmt"
	"strings"
	"testing"
	"time"

	"pengi-med-saas/core/pdfrender"
	billing_models "pengi-med-saas/features/billing/models"
	invoiceSRI "pengi-med-saas/features/billing/sri"
	billing_templates "pengi-med-saas/features/billing/templates"
	tenant "pengi-med-saas/features/tenants/models"
)

// Issuer legends (ficha técnica v2.34, Anexos 21 and 22) and the "RUC
// Proveedor" campoAdicional (Anexo 26) in the XML and the RIDE.

const testProviderRUC = "1792345678001"

var providerRUCField = fmt.Sprintf(`<campoAdicional nombre="RUC Proveedor">%s</campoAdicional>`, testProviderRUC)

// contractXMLs generates the factura, nota de crédito and nota de débito of
// tenantObj for buyerInvoice and returns their XML by document kind.
func contractXMLs(t *testing.T, tenantObj tenant.Tenant, buyerInvoice billing_models.Invoice) map[string]string {
	t.Helper()
	inv := buyerInvoice
	inv.Items = []billing_models.InvoiceItem{iva15Item(1, 80)}
	sriInvoice, err := GenerateInvoice(inv, contractProducts(), tenantObj, "001", "001", "Matriz", "1", contractAccessKey)
	if err != nil {
		t.Fatalf("GenerateInvoice: %v", err)
	}
	sriCredit, err := GenerateCreditNote(contractCreditNote(buyerInvoice, creditItem(1, "4", 0.15, 80)), contractProducts(), tenantObj, "001", "001", "Matriz", "1", contractAccessKey)
	if err != nil {
		t.Fatalf("GenerateCreditNote: %v", err)
	}
	sriDebit, err := GenerateDebitNote(contractDebitNote(buyerInvoice, debitMotive("Interés por mora", "4", 0.15, 10)), tenantObj, "001", "001", "Matriz", "1", contractAccessKey)
	if err != nil {
		t.Fatalf("GenerateDebitNote: %v", err)
	}
	invoiceXML, _ := GenerateInvoiceXml(*sriInvoice)
	creditXML, _ := GenerateCreditNoteXml(*sriCredit)
	debitXML, _ := GenerateDebitNoteXml(*sriDebit)
	return map[string]string{"factura": invoiceXML, "nota de crédito": creditXML, "nota de débito": debitXML}
}

var schemasByKind = map[string][]string{
	"factura":         invoiceSchemas,
	"nota de crédito": creditNoteSchemas,
	"nota de débito":  debitNoteSchemas,
}

func TestContract_ProviderRUCValidatesAgainstXSD(t *testing.T) {
	t.Setenv("SRI_PROVIDER_RUC", testProviderRUC)
	for _, buyer := range []struct {
		name    string
		invoice billing_models.Invoice
	}{
		{"patient buyer (RUC Proveedor alone)", contractInvoice()},
		{"third-party buyer (Paciente + RUC Proveedor)", thirdPartyBuyerInvoice()},
	} {
		for kind, xmlStr := range contractXMLs(t, fullTenant(), buyer.invoice) {
			t.Run(buyer.name+"/"+kind, func(t *testing.T) {
				if !strings.Contains(xmlStr, providerRUCField) {
					t.Fatalf("missing %s in:\n%s", providerRUCField, xmlStr)
				}
				assertValidAgainst(t, xmlStr, schemasByKind[kind])
			})
		}
	}
}

func TestProviderRUC_UnsetOrInvalidIsNotSent(t *testing.T) {
	for _, value := range []string{"", "1790012345", "17923456780AB"} {
		t.Run(fmt.Sprintf("SRI_PROVIDER_RUC=%q", value), func(t *testing.T) {
			t.Setenv("SRI_PROVIDER_RUC", value)
			for kind, xmlStr := range contractXMLs(t, testTenant(), contractInvoice()) {
				if strings.Contains(xmlStr, "RUC Proveedor") || strings.Contains(xmlStr, "<infoAdicional>") {
					t.Errorf("%s: unexpected infoAdicional:\n%s", kind, xmlStr)
				}
			}
		})
	}
}

func TestWithProviderRUC_HasPriorityWithin15Fields(t *testing.T) {
	var full []additionalField
	for i := 1; i <= maxAdditionalFields; i++ {
		full = append(full, additionalField{fmt.Sprintf("Campo %d", i), fmt.Sprintf("valor %d", i)})
	}
	original := append([]additionalField(nil), full...)

	got := withProviderRUC(full, testProviderRUC)
	if len(got) != maxAdditionalFields {
		t.Fatalf("len = %d, want %d", len(got), maxAdditionalFields)
	}
	if last := got[len(got)-1]; last.name != ProviderRUCFieldName || last.value != testProviderRUC {
		t.Fatalf("last field = %+v, want RUC Proveedor", last)
	}
	for i := 0; i < maxAdditionalFields-1; i++ {
		if got[i] != original[i] {
			t.Fatalf("field %d = %+v, want %+v (only the last one gives way)", i, got[i], original[i])
		}
	}
	for i := range full {
		if full[i] != original[i] {
			t.Fatalf("withProviderRUC modified the caller's slice at %d", i)
		}
	}
	if got := withProviderRUC(full[:3], ""); len(got) != 3 {
		t.Fatalf("without RUC: len = %d, want 3", len(got))
	}
	if got := withProviderRUC(nil, testProviderRUC); len(got) != 1 || got[0].name != ProviderRUCFieldName {
		t.Fatalf("empty list: %+v", got)
	}

	// The 15 fields validate against every XSD on the three documents; 16 don't
	// (so the cap is what keeps them valid).
	sixteen := append(append([]additionalField(nil), full...), additionalField{ProviderRUCFieldName, testProviderRUC})
	for _, tc := range []struct {
		fields []additionalField
		valid  bool
	}{{got, true}, {sixteen, false}} {
		info := toXMLAdditionalInfo(tc.fields)
		for kind, xmlStr := range contractXMLs(t, testTenant(), contractInvoice()) {
			withFields := replaceAdditionalInfo(t, kind, xmlStr, info)
			for _, schema := range schemasByKind[kind] {
				out, ok := validateXSD(t, withFields, schema)
				if ok != tc.valid {
					t.Errorf("%s with %d campoAdicional against %s: valid = %v, want %v\n%s", kind, len(tc.fields), schema, ok, tc.valid, out)
				}
			}
		}
	}
}

// replaceAdditionalInfo puts info as the infoAdicional of xmlStr, a
// comprobante generated without one (infoAdicional is its last element).
func replaceAdditionalInfo(t *testing.T, kind, xmlStr string, info *invoiceSRI.AdditionalInfo) string {
	t.Helper()
	if strings.Contains(xmlStr, "<infoAdicional>") {
		t.Fatalf("%s already has an infoAdicional", kind)
	}
	block, err := xml.MarshalIndent(struct {
		XMLName xml.Name `xml:"infoAdicional"`
		*invoiceSRI.AdditionalInfo
	}{AdditionalInfo: info}, "  ", "  ")
	if err != nil {
		t.Fatalf("marshal infoAdicional: %v", err)
	}
	closing := strings.LastIndex(xmlStr, "</")
	return xmlStr[:closing] + "  " + string(block) + "\n" + xmlStr[closing:]
}

func TestRides_ShowProviderRUCWhenSet(t *testing.T) {
	inv := customerInvoice()
	key := testAccessKey(t, "1")
	authorizedAt := time.Date(2026, 9, 15, 11, 0, 0, 0, time.UTC)
	inv.AccessKey, inv.AuthorizedAt = &key, &authorizedAt
	creditKey, debitKey := testCreditNoteKey, testDebitNoteKey
	creditNote := billing_models.CreditNote{AccessKey: &creditKey, AuthorizedAt: &authorizedAt, IssueDate: authorizedAt,
		EstablishmentCode: "001", EmissionPointCode: "002", Sequential: "000000005", Invoice: inv}
	debitNote := billing_models.DebitNote{AccessKey: &debitKey, AuthorizedAt: &authorizedAt, IssueDate: authorizedAt,
		EstablishmentCode: "001", EmissionPointCode: "002", Sequential: "000000007", Invoice: inv,
		Motives: []billing_models.DebitNoteMotive{{Reason: "Interés", Value: 4, TaxCode: "2", TaxPercentageCode: "4", TaxRate: 0.15}}}

	type ride struct {
		name string
		doc  pdfrender.Document
		data any
		rows []billing_templates.RideAdditionalField
	}
	rides := func(t *testing.T) []ride {
		invoiceData, err := buildInvoiceRideData(inv, testTenant(), "Matriz")
		if err != nil {
			t.Fatalf("buildInvoiceRideData: %v", err)
		}
		creditData, err := buildCreditNoteRideData(creditNote, nil, testTenant(), "Matriz")
		if err != nil {
			t.Fatalf("buildCreditNoteRideData: %v", err)
		}
		debitData, err := buildDebitNoteRideData(debitNote, testTenant(), "Matriz")
		if err != nil {
			t.Fatalf("buildDebitNoteRideData: %v", err)
		}
		return []ride{
			{"factura", billing_templates.InvoiceRide, invoiceData, invoiceData.AdditionalInfo},
			{"nota de crédito", billing_templates.CreditNoteRide, creditData, creditData.AdditionalInfo},
			{"nota de débito", billing_templates.DebitNoteRide, debitData, debitData.AdditionalInfo},
		}
	}

	t.Run("set", func(t *testing.T) {
		t.Setenv("SRI_PROVIDER_RUC", testProviderRUC)
		for _, r := range rides(t) {
			want := billing_templates.RideAdditionalField{Name: "RUC Proveedor", Value: testProviderRUC}
			if len(r.rows) != 5 || r.rows[len(r.rows)-1] != want || r.rows[3].Name != PatientFieldName {
				t.Errorf("%s: additional info = %+v, want the buyer rows, Paciente, then %+v", r.name, r.rows, want)
			}
			assertContains(t, renderedHTML(t, r.doc, r.data), "Información adicional", "RUC Proveedor", testProviderRUC)
		}
	})
	t.Run("unset", func(t *testing.T) {
		t.Setenv("SRI_PROVIDER_RUC", "")
		for _, r := range rides(t) {
			for _, row := range r.rows {
				if row.Name == ProviderRUCFieldName {
					t.Errorf("%s: unexpected %+v", r.name, row)
				}
			}
			if out := renderedHTML(t, r.doc, r.data); strings.Contains(out, "RUC Proveedor") {
				t.Errorf("%s: RIDE shows RUC Proveedor without SRI_PROVIDER_RUC", r.name)
			}
		}
	})
}

// legendTenant is testTenant with the given raw (stored) legend values.
func legendTenant(micro, agent, rimpe string) tenant.Tenant {
	t := testTenant()
	t.MicroenterpriseRegime, t.WithholdingAgent, t.RimpeTaxpayer = &micro, &agent, &rimpe
	return t
}

func TestTaxInfo_NeverEmitsMicroenterpriseRegime(t *testing.T) {
	for kind, xmlStr := range contractXMLs(t, legendTenant("SI", "1", tenant.RimpeEntrepreneurLegend), contractInvoice()) {
		if strings.Contains(xmlStr, "regimenMicroempresas") {
			t.Errorf("%s emits regimenMicroempresas:\n%s", kind, xmlStr)
		}
		if !strings.Contains(xmlStr, "<agenteRetencion>1</agenteRetencion>\n    <contribuyenteRimpe>CONTRIBUYENTE RÉGIMEN RIMPE</contribuyenteRimpe>\n  </infoTributaria>") {
			t.Errorf("%s: agenteRetencion and contribuyenteRimpe missing or out of order:\n%s", kind, xmlStr)
		}
		assertValidAgainst(t, xmlStr, schemasByKind[kind])
	}
}

// A stored value that is not valid (older than migration DB20261215_1) is
// normalized or left out; it never breaks the XML.
func TestTaxInfo_NormalizesOrOmitsStoredLegends(t *testing.T) {
	for _, tc := range []struct {
		name, agent, rimpe   string
		wantAgent, wantRimpe string
	}{
		{"leading zeros, lowercase legend", "00000042", "contribuyente regimen rimpe", "<agenteRetencion>42</agenteRetencion>", "<contribuyenteRimpe>CONTRIBUYENTE RÉGIMEN RIMPE</contribuyenteRimpe>"},
		{"invalid values", "NAC-DNCRASC20-00000001", "SI", "", ""},
		{"too long agent", "123456789", "  ", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for kind, xmlStr := range contractXMLs(t, legendTenant("SI", tc.agent, tc.rimpe), contractInvoice()) {
				for tag, want := range map[string]string{"agenteRetencion": tc.wantAgent, "contribuyenteRimpe": tc.wantRimpe} {
					if want == "" && strings.Contains(xmlStr, "<"+tag+">") {
						t.Errorf("%s: unexpected <%s>:\n%s", kind, tag, xmlStr)
					}
					if want != "" && !strings.Contains(xmlStr, want) {
						t.Errorf("%s: missing %s:\n%s", kind, want, xmlStr)
					}
				}
				assertValidAgainst(t, xmlStr, schemasByKind[kind])
			}
		})
	}
}

// "CONTRIBUYENTE NEGOCIO POPULAR - RÉGIMEN RIMPE" is valid per ficha v2.34
// (Anexo 22), but the published XSDs (Feb. 2022) only have the emprendedor
// legend in their pattern. The test pins exactly that: the only thing the XSD
// rejects is contribuyenteRimpe, and the same XML with the other legend is
// fully valid. Any other error still fails. See testdata/xsd/README.md.
func TestContract_NegocioPopularOnlyDiffersFromXSDInTheLegend(t *testing.T) {
	const popular = "<contribuyenteRimpe>CONTRIBUYENTE NEGOCIO POPULAR - RÉGIMEN RIMPE</contribuyenteRimpe>"
	const entrepreneur = "<contribuyenteRimpe>CONTRIBUYENTE RÉGIMEN RIMPE</contribuyenteRimpe>"
	t.Setenv("SRI_PROVIDER_RUC", testProviderRUC)
	for kind, xmlStr := range contractXMLs(t, legendTenant("", "1", "Negocio popular"), thirdPartyBuyerInvoice()) {
		t.Run(kind, func(t *testing.T) {
			if !strings.Contains(xmlStr, popular) {
				t.Fatalf("missing %s in:\n%s", popular, xmlStr)
			}
			for _, schema := range schemasByKind[kind] {
				out, ok := validateXSD(t, xmlStr, schema)
				if ok {
					// The SRI updated the XSD: drop this exception and the README note.
					t.Errorf("%s now accepts the Negocio Popular legend; validate it like the other cases", schema)
					continue
				}
				var validityErrors []string
				for _, line := range strings.Split(out, "\n") {
					if strings.Contains(line, "validity error") {
						validityErrors = append(validityErrors, line)
					}
				}
				if len(validityErrors) == 0 {
					t.Errorf("%s rejected the XML without a validity error:\n%s", schema, out)
				}
				for _, line := range validityErrors {
					if !strings.Contains(line, "contribuyenteRimpe") {
						t.Errorf("%s: error outside contribuyenteRimpe:\n%s", schema, line)
					}
				}
			}
			assertValidAgainst(t, strings.Replace(xmlStr, popular, entrepreneur, 1), schemasByKind[kind])
		})
	}
}

// Anexos 21 and 22 show the legends on the RIDE too: the invoice RIDE prints
// them like the notas, normalized like the XML.
func TestInvoiceRide_ShowsIssuerLegends(t *testing.T) {
	inv := contractInvoice(iva15Item(1, 80))
	key := testAccessKey(t, "1")
	inv.AccessKey = &key

	data, err := buildInvoiceRideData(inv, legendTenant("SI", "00000042", "negocio popular"), "Matriz")
	if err != nil {
		t.Fatalf("buildInvoiceRideData: %v", err)
	}
	if data.WithholdingAgent != "42" || data.RimpeTaxpayer != tenant.RimpePopularBusinessLegend {
		t.Fatalf("legends = %q / %q", data.WithholdingAgent, data.RimpeTaxpayer)
	}
	assertContains(t, renderedHTML(t, billing_templates.InvoiceRide, data),
		"Agente de retención, resolución N.º 42", tenant.RimpePopularBusinessLegend)

	plain, err := buildInvoiceRideData(inv, legendTenant("", "NAC-1", "SI"), "Matriz")
	if err != nil {
		t.Fatalf("buildInvoiceRideData: %v", err)
	}
	if out := renderedHTML(t, billing_templates.InvoiceRide, plain); strings.Contains(out, "Agente de retención") || strings.Contains(out, "RIMPE") {
		t.Error("invoice RIDE prints legends whose stored value is not valid")
	}
}
