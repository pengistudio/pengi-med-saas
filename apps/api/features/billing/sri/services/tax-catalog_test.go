package services

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// Tabla 17 of the ficha técnica: codigoPorcentaje → tarifa.
func TestIVARate_Tabla17(t *testing.T) {
	want := map[string]float64{"0": 0, "2": 0.12, "3": 0.14, "4": 0.15, "5": 0.05, "6": 0, "7": 0, "10": 0.13}
	for code, rate := range want {
		got, ok := IVARate(code)
		if !ok || got != rate {
			t.Errorf("IVARate(%q) = %v, %v; want %v", code, got, ok, rate)
		}
	}
	for _, code := range []string{"8", "1", "9", "", "15"} {
		if _, ok := IVARate(code); ok {
			t.Errorf("IVARate(%q) accepted; want refused", code)
		}
	}
}

func TestResolveItemTax(t *testing.T) {
	// The tarifa is derived from the code; ICE off ("3"/"3000") is cleared.
	tax, err := ResolveItemTax("2", "4", "3", "3000", 0)
	if err != nil || tax.TaxRate != 0.15 || tax.TaxCode != "2" || tax.TaxPercentageCode != "4" || tax.IceTaxCode != "" || tax.IcePercentageCode != "" {
		t.Fatalf("15%% without ICE: %+v, %v", tax, err)
	}
	tax, err = ResolveItemTax(" 2 ", "0", "", "", 0)
	if err != nil || tax.TaxRate != 0 || tax.TaxCode != "2" {
		t.Fatalf("0%%: %+v, %v", tax, err)
	}
	// ICE applies with a real percentage code and keeps the caller's rate.
	tax, err = ResolveItemTax("2", "4", "3", "3031", 0.75)
	if err != nil || tax.IceTaxCode != "3" || tax.IcePercentageCode != "3031" || tax.IceRate != 0.75 {
		t.Fatalf("ICE: %+v, %v", tax, err)
	}
	// Legacy rows carry "3000" as the ICE code: no ICE.
	if tax, err = ResolveItemTax("2", "0", "3000", "", 0); err != nil || tax.IceTaxCode != "" {
		t.Fatalf("legacy ICE sentinel: %+v, %v", tax, err)
	}

	refused := []struct {
		name                       string
		code, pct, iceCode, icePct string
		iceRate                    float64
		want                       error
	}{
		{"empty tax code", "", "0", "", "", 0, ErrTaxCodeMissing},
		{"ICE as main tax", "3", "0", "", "", 0, ErrTaxCodeUnsupported},
		{"no objeto as code", "0", "0", "", "", 0, ErrTaxCodeUnsupported},
		{"unknown percentage", "2", "9", "", "", 0, ErrTaxPercentageCode},
		{"diferenciado", "2", "8", "", "", 0, ErrTaxPercentageCode},
		{"empty percentage", "2", "", "", "", 0, ErrTaxPercentageCode},
		{"ICE code not numeric", "2", "4", "3", "30A1", 0.1, ErrIcePercentageCode},
		{"ICE negative rate", "2", "4", "3", "3031", -1, ErrIcePercentageCode},
		{"unknown ICE code", "2", "4", "5", "5001", 0.1, ErrIcePercentageCode},
	}
	for _, tc := range refused {
		if _, err := ResolveItemTax(tc.code, tc.pct, tc.iceCode, tc.icePct, tc.iceRate); !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", tc.name, err, tc.want)
		}
	}
}

func TestSRIText(t *testing.T) {
	if got := SRIText("  Juan \t  Pérez\n López  "); got != "Juan Pérez López" {
		t.Errorf("collapse: %q", got)
	}
	long := strings.Repeat("ñ", 301)
	if got := SRIText(long); len([]rune(got)) != 300 {
		t.Errorf("cap by runes: %d runes", len([]rune(got)))
	}
	if got := SRIText("   "); got != "" {
		t.Errorf("blank: %q", got)
	}
}

func TestPaymentMethods_Tabla24(t *testing.T) {
	for _, code := range []string{"01", "15", "16", "17", "18", "19", "20", "21"} {
		if !IsPaymentMethod(code) {
			t.Errorf("%q refused", code)
		}
	}
	for _, code := range []string{"", "1", "02", "10", "22", "efectivo"} {
		if IsPaymentMethod(code) {
			t.Errorf("%q accepted", code)
		}
	}
}

// 20:30 in Guayaquil is 01:30 UTC of the next day: with the process in UTC,
// fechaEmision and the clave de acceso still carry Ecuador's day.
func TestSRIDate_GuayaquilWhateverTheProcessTZ(t *testing.T) {
	saved := time.Local
	time.Local = time.UTC
	defer func() { time.Local = saved }()

	instant := time.Date(2026, 12, 16, 1, 30, 0, 0, time.UTC)
	if got := SRIDate(instant); got != "15/12/2026" {
		t.Fatalf("SRIDate = %q, want 15/12/2026", got)
	}
	key, err := GenerateAccessKey(instant, "01", "1790012345001", "001", "001", "000000001", "1", "1")
	if err != nil {
		t.Fatal(err)
	}
	if key[:8] != "15122026" {
		t.Fatalf("access key date = %q, want 15122026", key[:8])
	}

	inv := contractInvoice(iva0Item(1, 40))
	inv.IssueDate = instant
	sriInvoice, err := GenerateInvoice(inv, contractProducts(), testTenant(), "001", "001", "Av. Amazonas", "1", contractAccessKey)
	if err != nil {
		t.Fatal(err)
	}
	if sriInvoice.InvoiceInfo.IssueDate != "15/12/2026" {
		t.Fatalf("fechaEmision = %q", sriInvoice.InvoiceInfo.IssueDate)
	}
	note := contractCreditNote(inv, creditItem(1, "0", 0, 40))
	note.IssueDate = instant
	sriNote, err := GenerateCreditNote(note, contractProducts(), testTenant(), "001", "001", "Av. Amazonas", "1", contractAccessKey)
	if err != nil {
		t.Fatal(err)
	}
	if sriNote.CreditNoteInfo.IssueDate != "15/12/2026" || sriNote.CreditNoteInfo.ModifiedDocIssueDate != "15/12/2026" {
		t.Fatalf("NC dates = %q / %q", sriNote.CreditNoteInfo.IssueDate, sriNote.CreditNoteInfo.ModifiedDocIssueDate)
	}
}

// A line without its IVA code is an error, never <codigo></codigo>.
func TestGenerate_LineWithoutTaxCodeIsAnError(t *testing.T) {
	item := iva0Item(1, 40)
	item.TaxCode, item.TaxPercentage = "", ""
	if _, err := GenerateInvoice(contractInvoice(item), contractProducts(), testTenant(), "001", "001", "Av. Amazonas", "1", contractAccessKey); err == nil {
		t.Error("factura: want an error")
	}
	cn := contractCreditNote(contractInvoice(), creditItem(1, "", 0, 40))
	if _, err := GenerateCreditNote(cn, contractProducts(), testTenant(), "001", "001", "Av. Amazonas", "1", contractAccessKey); err == nil {
		t.Error("nota de crédito: want an error")
	}
	dn := contractDebitNote(contractInvoice(), debitMotive("Interés", "", 0, 10))
	if _, err := GenerateDebitNote(dn, testTenant(), "001", "001", "Av. Amazonas", "1", contractAccessKey); err == nil {
		t.Error("nota de débito: want an error")
	}
}

// Free text is trimmed, collapsed and capped at 300 characters in the XML.
func TestGenerate_FreeTextIsCapped(t *testing.T) {
	tenantObj := testTenant()
	tenantObj.CorporateName = "  " + strings.Repeat("Á", 320)
	special := " 12345 "
	tenantObj.SpecialContributorNumber = &special
	item := iva0Item(1, 40)
	item.Description = strings.Repeat("d", 400)
	sri, err := GenerateInvoice(contractInvoice(item), contractProducts(), tenantObj, "001", "001", "Av.   Amazonas\n y NNUU", "1", contractAccessKey)
	if err != nil {
		t.Fatal(err)
	}
	if n := len([]rune(sri.TaxInfo.CorporateName)); n != 300 {
		t.Errorf("razonSocial has %d runes", n)
	}
	if n := len([]rune(sri.Details.Details[0].Description)); n != 300 {
		t.Errorf("descripcion has %d runes", n)
	}
	if sri.InvoiceInfo.EstablishmentAddress != "Av. Amazonas y NNUU" {
		t.Errorf("dirEstablecimiento = %q", sri.InvoiceInfo.EstablishmentAddress)
	}
	if sri.InvoiceInfo.SpecialContributor == nil || *sri.InvoiceInfo.SpecialContributor != "12345" {
		t.Errorf("contribuyenteEspecial = %v", sri.InvoiceInfo.SpecialContributor)
	}
	xmlStr, err := GenerateInvoiceXml(*sri)
	if err != nil {
		t.Fatal(err)
	}
	assertValidAgainst(t, xmlStr, invoiceSchemas)
}
