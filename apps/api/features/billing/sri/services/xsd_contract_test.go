package services

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	billing_models "pengi-med-saas/features/billing/models"
	tenant "pengi-med-saas/features/tenants/models"
)

// Contract tests: the XML this package generates must validate against the
// official SRI XSDs in ../testdata/xsd (see its README). They need xmllint
// (libxml2-utils); without it they are skipped, unless REQUIRE_XMLLINT=1 (CI).

const xsdDir = "../testdata/xsd"

var (
	invoiceSchemas    = []string{"factura_V1.1.0.xsd", "factura_V2.1.0.xsd"}
	creditNoteSchemas = []string{"NotaCredito_V1.1.0.xsd"}
	debitNoteSchemas  = []string{"NotaDebito_V1.0.0.xsd"}
)

// assertValidAgainst validates xmlStr with `xmllint --noout --schema` against
// every schema and fails with xmllint's output (and the XML) when one rejects it.
func assertValidAgainst(t *testing.T, xmlStr string, schemas []string) {
	t.Helper()
	for _, schema := range schemas {
		if out, ok := validateXSD(t, xmlStr, schema); !ok {
			t.Errorf("XML does not validate against %s:\n%s\n--- XML ---\n%s", schema, out, xmlStr)
		}
	}
}

// validateXSD runs xmllint on xmlStr against schema; ok is false when it rejects it.
func validateXSD(t *testing.T, xmlStr string, schema string) (output string, ok bool) {
	t.Helper()
	xmllint, err := exec.LookPath("xmllint")
	if err != nil {
		if os.Getenv("REQUIRE_XMLLINT") == "1" {
			t.Fatalf("xmllint not found in PATH and REQUIRE_XMLLINT=1: install libxml2-utils")
		}
		t.Skip("xmllint not found in PATH (install libxml2-utils); skipping the XSD contract test")
	}
	file := filepath.Join(t.TempDir(), "comprobante.xml")
	if err := os.WriteFile(file, []byte(xmlStr), 0o600); err != nil {
		t.Fatalf("write xml: %v", err)
	}
	// Go's test cache only tracks files the test itself touches, not the ones
	// xmllint reads: without this, a changed XSD could reuse a cached pass.
	schemaPath := filepath.Join(xsdDir, schema)
	if _, err := os.Stat(schemaPath); err != nil {
		t.Fatalf("stat schema: %v", err)
	}
	out, err := exec.Command(xmllint, "--noout", "--schema", schemaPath, file).CombinedOutput()
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("run xmllint: %v", err)
		}
		return string(out), false
	}
	return string(out), true
}

// The harness itself must reject the defects it guards against, or a broken
// xmllint call would let every contract test pass.
func TestContract_HarnessRejectsKnownDefects(t *testing.T) {
	sriInvoice, err := GenerateInvoice(contractInvoice(iva15Item(1, 80)), contractProducts(), testTenant(), "001", "001", "Matriz", "1", contractAccessKey)
	if err != nil {
		t.Fatalf("GenerateInvoice: %v", err)
	}
	invoiceXML, _ := GenerateInvoiceXml(*sriInvoice)
	sriDebit, err := GenerateDebitNote(contractDebitNote(contractInvoice(), debitMotive("Interés", "4", 0.15, 10)), testTenant(), "001", "001", "Matriz", "1", contractAccessKey)
	if err != nil {
		t.Fatalf("GenerateDebitNote: %v", err)
	}
	debitXML, _ := GenerateDebitNoteXml(*sriDebit)

	defects := []struct{ name, xml, schema string }{
		{"empty nombreComercial", strings.Replace(invoiceXML, "<nombreComercial>Consultorio Demo</nombreComercial>", "<nombreComercial></nombreComercial>", 1), invoiceSchemas[0]},
		{"moneda in infoNotaDebito", strings.Replace(debitXML, "<valorTotal>", "<moneda>DOLAR</moneda><valorTotal>", 1), debitNoteSchemas[0]},
	}
	for _, d := range defects {
		if _, ok := validateXSD(t, d.xml, d.schema); ok {
			t.Errorf("%s: expected %s to reject it", d.name, d.schema)
		}
	}
}

var contractIssued = time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)

const contractAccessKey = "1512202601179000000000110010010000000011234567811"

func contractProducts() []CatalogItem {
	products := []CatalogItem{{SKU: "CONS-01"}, {SKU: "LAB-02"}, {SKU: "PROC-03"}}
	for i := range products {
		products[i].ID = uint(i + 1)
	}
	return products
}

func iva0Item(productID uint, subtotal float64) billing_models.InvoiceItem {
	return billing_models.InvoiceItem{ProductID: productID, Description: "Consulta médica general", Quantity: 1,
		UnitPrice: subtotal, TaxCode: "2", TaxPercentage: "0", TaxRate: 0, Subtotal: subtotal}
}

func iva15Item(productID uint, subtotal float64) billing_models.InvoiceItem {
	return billing_models.InvoiceItem{ProductID: productID, Description: "Certificado médico", Quantity: 1,
		UnitPrice: subtotal, TaxCode: "2", TaxPercentage: "4", TaxRate: 0.15, Subtotal: subtotal}
}

func contractInvoice(items ...billing_models.InvoiceItem) billing_models.Invoice {
	patient := testPatient()
	inv := billing_models.Invoice{
		DocumentCode:      "01",
		EmissionType:      "1",
		EstablishmentCode: "001",
		EmissionPointCode: "001",
		Sequential:        "000000001",
		IssueDate:         contractIssued,
		Patient:           &patient,
		PaymentMethod:     "01",
		Items:             items,
	}
	for _, item := range items {
		inv.Subtotal += item.Subtotal
		inv.Total += item.Subtotal * (1 + item.TaxRate)
	}
	return inv
}

// fullTenant sets every optional issuer field with a value the XSD accepts.
func fullTenant() tenant.Tenant {
	t := testTenant()
	t.AccountingObliged = true
	special := "12345"
	agent := "1"
	rimpe := "CONTRIBUYENTE RÉGIMEN RIMPE"
	t.SpecialContributorNumber = &special
	t.WithholdingAgent = &agent
	t.RimpeTaxpayer = &rimpe
	return t
}

// noTradeNameTenant is how 4 of 5 production tenants look: no nombre comercial,
// and blank optional fields.
func noTradeNameTenant() tenant.Tenant {
	t := testTenant()
	t.TradeName = ""
	blank := " "
	t.SpecialContributorNumber = &blank
	t.WithholdingAgent = &blank
	t.RimpeTaxpayer = &blank
	return t
}

func thirdPartyBuyerInvoice(items ...billing_models.InvoiceItem) billing_models.Invoice {
	inv := contractInvoice(items...)
	customer := testCustomer()
	customer.Name = "Pérez & Hijos <Cía. Ltda.>"
	customer.Address = "Av. 6 de Diciembre & Colón <Of. 3>"
	inv.CustomerID = &customer.ID
	inv.BuyerSnapshot = CustomerBuyer(customer).Snapshot()
	return inv
}

type invoiceCase struct {
	name    string
	invoice billing_models.Invoice
	tenant  tenant.Tenant
}

func invoiceContractCases() []invoiceCase {
	withTerm := contractInvoice(iva15Item(1, 80))
	withTerm.PaymentMethod, withTerm.Term, withTerm.TimeUnit = "20", "30", "dias"

	withDiscount := contractInvoice(iva15Item(1, 90), iva0Item(2, 40))
	withDiscount.Items[0].Quantity, withDiscount.Items[0].UnitPrice, withDiscount.Items[0].Discount = 2, 50, 10

	finalConsumer := contractInvoice(iva0Item(1, 25))
	finalConsumer.Patient = nil

	blankTradeName := testTenant()
	blankTradeName.TradeName = "   "

	return []invoiceCase{
		{"iva 0%", contractInvoice(iva0Item(1, 40)), testTenant()},
		{"iva 15%", contractInvoice(iva15Item(1, 80)), testTenant()},
		{"mixed 0% and 15%, several lines", contractInvoice(iva15Item(1, 80), iva0Item(2, 40), iva15Item(3, 12.5), iva0Item(1, 5)), testTenant()},
		{"third-party buyer with & and <", thirdPartyBuyerInvoice(iva15Item(1, 80), iva0Item(2, 40)), testTenant()},
		{"tenant without nombre comercial", contractInvoice(iva15Item(1, 80)), noTradeNameTenant()},
		{"tenant with blank nombre comercial", contractInvoice(iva0Item(1, 40)), blankTradeName},
		{"tenant with every optional field", contractInvoice(iva15Item(1, 80)), fullTenant()},
		{"with plazo and unidadTiempo", withTerm, testTenant()},
		{"discount", withDiscount, testTenant()},
		{"consumidor final", finalConsumer, testTenant()},
	}
}

func TestContract_InvoiceValidatesAgainstXSD(t *testing.T) {
	for _, tc := range invoiceContractCases() {
		t.Run(tc.name, func(t *testing.T) {
			sriInvoice, err := GenerateInvoice(tc.invoice, contractProducts(), tc.tenant, "001", "001", "Av. Amazonas y Naciones Unidas", "1", contractAccessKey)
			if err != nil {
				t.Fatalf("GenerateInvoice: %v", err)
			}
			xmlStr, err := GenerateInvoiceXml(*sriInvoice)
			if err != nil {
				t.Fatalf("GenerateInvoiceXml: %v", err)
			}
			assertValidAgainst(t, xmlStr, invoiceSchemas)
		})
	}
}

func contractCreditNote(tenantInvoice billing_models.Invoice, items ...billing_models.CreditNoteItem) billing_models.CreditNote {
	cn := billing_models.CreditNote{
		DocumentCode: billing_models.CreditNoteDocumentCode,
		EmissionType: "1",
		Sequential:   "000000001",
		IssueDate:    contractIssued,
		Reason:       "Devolución & anulación <parcial>",
		Invoice:      tenantInvoice,
		Items:        items,
	}
	for _, item := range items {
		cn.Subtotal += item.Subtotal
		cn.Total += item.Subtotal * (1 + item.TaxRate)
	}
	return cn
}

func creditItem(productID uint, percentage string, rate, subtotal float64) billing_models.CreditNoteItem {
	return billing_models.CreditNoteItem{ProductID: productID, Description: "Consulta médica", Quantity: 1,
		UnitPrice: subtotal, TaxCode: "2", TaxPercentage: percentage, TaxRate: rate, Subtotal: subtotal}
}

func TestContract_CreditNoteValidatesAgainstXSD(t *testing.T) {
	cases := []struct {
		name   string
		note   billing_models.CreditNote
		tenant tenant.Tenant
	}{
		{"iva 0%", contractCreditNote(contractInvoice(), creditItem(1, "0", 0, 40)), testTenant()},
		{"iva 15%", contractCreditNote(contractInvoice(), creditItem(1, "4", 0.15, 80)), testTenant()},
		{"mixed, several lines", contractCreditNote(contractInvoice(), creditItem(1, "4", 0.15, 80), creditItem(2, "0", 0, 40), creditItem(3, "4", 0.15, 10)), testTenant()},
		{"third-party buyer, no nombre comercial", contractCreditNote(thirdPartyBuyerInvoice(), creditItem(1, "4", 0.15, 80)), noTradeNameTenant()},
		{"tenant with every optional field", contractCreditNote(contractInvoice(), creditItem(1, "0", 0, 40)), fullTenant()},
		{"invoice fixture of the RIDE tests", contractCreditNote(testModifiedInvoice(), creditItem(1, "4", 0.15, 80)), testTenant()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sriNote, err := GenerateCreditNote(tc.note, contractProducts(), tc.tenant, "001", "001", "Av. Amazonas y Naciones Unidas", "1", contractAccessKey)
			if err != nil {
				t.Fatalf("GenerateCreditNote: %v", err)
			}
			xmlStr, err := GenerateCreditNoteXml(*sriNote)
			if err != nil {
				t.Fatalf("GenerateCreditNoteXml: %v", err)
			}
			assertValidAgainst(t, xmlStr, creditNoteSchemas)
		})
	}
}

func contractDebitNote(tenantInvoice billing_models.Invoice, motives ...billing_models.DebitNoteMotive) billing_models.DebitNote {
	dn := billing_models.DebitNote{
		DocumentCode: billing_models.DebitNoteDocumentCode,
		EmissionType: "1",
		Sequential:   "000000001",
		IssueDate:    contractIssued,
		Invoice:      tenantInvoice,
		Motives:      motives,
	}
	for _, m := range motives {
		dn.Subtotal += m.Value
		dn.Total += m.Value * (1 + m.TaxRate)
	}
	return dn
}

func debitMotive(reason, percentage string, rate, value float64) billing_models.DebitNoteMotive {
	return billing_models.DebitNoteMotive{Reason: reason, Value: value, TaxCode: "2", TaxPercentageCode: percentage, TaxRate: rate}
}

func TestContract_DebitNoteValidatesAgainstXSD(t *testing.T) {
	cases := []struct {
		name   string
		note   billing_models.DebitNote
		tenant tenant.Tenant
	}{
		{"iva 0%", contractDebitNote(contractInvoice(), debitMotive("Interés por mora", "0", 0, 10)), testTenant()},
		{"iva 15%", contractDebitNote(contractInvoice(), debitMotive("Gastos de cobranza", "4", 0.15, 20)), testTenant()},
		{"mixed, several motives", contractDebitNote(contractInvoice(), debitMotive("Interés & mora <30 días>", "4", 0.15, 20), debitMotive("Recargo", "0", 0, 5)), testTenant()},
		{"third-party buyer, no nombre comercial", contractDebitNote(thirdPartyBuyerInvoice(), debitMotive("Interés por mora", "4", 0.15, 10)), noTradeNameTenant()},
		{"tenant with every optional field", contractDebitNote(contractInvoice(), debitMotive("Interés por mora", "0", 0, 10)), fullTenant()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sriNote, err := GenerateDebitNote(tc.note, tc.tenant, "001", "001", "Av. Amazonas y Naciones Unidas", "1", contractAccessKey)
			if err != nil {
				t.Fatalf("GenerateDebitNote: %v", err)
			}
			xmlStr, err := GenerateDebitNoteXml(*sriNote)
			if err != nil {
				t.Fatalf("GenerateDebitNoteXml: %v", err)
			}
			assertValidAgainst(t, xmlStr, debitNoteSchemas)
		})
	}
}

// The XML of a comprobante is resent as-is on retries (same access key), so
// generating it twice must give the same bytes: no random codes, no map order.
func TestGeneratedXMLIsDeterministic(t *testing.T) {
	iceItem := iva15Item(3, 30)
	iceItem.IceTaxCode, iceItem.IceTaxPercentage, iceItem.IceTax = "3", "3011", 0.1
	inv := contractInvoice(iva15Item(1, 80), iva0Item(2, 40), iceItem, iva15Item(2, 7))
	cn := contractCreditNote(contractInvoice(), creditItem(1, "4", 0.15, 80), creditItem(2, "0", 0, 40), creditItem(3, "2", 0.12, 9))
	dn := contractDebitNote(contractInvoice(), debitMotive("Interés", "4", 0.15, 20), debitMotive("Recargo", "0", 0, 5), debitMotive("Otro", "2", 0.12, 3))

	generate := func() string {
		sriInvoice, err := GenerateInvoice(inv, contractProducts(), testTenant(), "001", "001", "Matriz", "1", contractAccessKey)
		if err != nil {
			t.Fatalf("GenerateInvoice: %v", err)
		}
		sriCredit, err := GenerateCreditNote(cn, contractProducts(), testTenant(), "001", "001", "Matriz", "1", contractAccessKey)
		if err != nil {
			t.Fatalf("GenerateCreditNote: %v", err)
		}
		sriDebit, err := GenerateDebitNote(dn, testTenant(), "001", "001", "Matriz", "1", contractAccessKey)
		if err != nil {
			t.Fatalf("GenerateDebitNote: %v", err)
		}
		invoiceXML, _ := GenerateInvoiceXml(*sriInvoice)
		creditXML, _ := GenerateCreditNoteXml(*sriCredit)
		debitXML, _ := GenerateDebitNoteXml(*sriDebit)
		return strings.Join([]string{invoiceXML, creditXML, debitXML}, "\n")
	}

	first := generate()
	// Map iteration order is random per range, so one equal pair could be luck.
	for i := 0; i < 20; i++ {
		if again := generate(); again != first {
			t.Fatalf("generation %d differs from the first one:\n--- first ---\n%s\n--- again ---\n%s", i+2, first, again)
		}
	}
	// totalConImpuestos is sorted by codigo, then codigoPorcentaje.
	if a, b, c := strings.Index(first, "<codigoPorcentaje>0</codigoPorcentaje>\n        <descuentoAdicional>"),
		strings.Index(first, "<codigoPorcentaje>4</codigoPorcentaje>\n        <descuentoAdicional>"),
		strings.Index(first, "<codigoPorcentaje>3011</codigoPorcentaje>\n        <descuentoAdicional>"); a < 0 || b < a || c < b {
		t.Errorf("invoice totalConImpuestos not sorted by codigo/codigoPorcentaje (positions %d, %d, %d)", a, b, c)
	}
}

func TestGenerate_MissingProductIsAnError(t *testing.T) {
	inv := contractInvoice(iva15Item(99, 80))
	if _, err := GenerateInvoice(inv, contractProducts(), testTenant(), "001", "001", "Matriz", "1", contractAccessKey); err == nil {
		t.Error("GenerateInvoice: expected an error for an item whose product does not exist")
	}
	cn := contractCreditNote(contractInvoice(), creditItem(99, "4", 0.15, 80))
	if _, err := GenerateCreditNote(cn, contractProducts(), testTenant(), "001", "001", "Matriz", "1", contractAccessKey); err == nil {
		t.Error("GenerateCreditNote: expected an error for an item whose product does not exist")
	}
}
