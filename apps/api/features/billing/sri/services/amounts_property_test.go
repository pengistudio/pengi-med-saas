package services

import (
	"encoding/xml"
	"errors"
	"fmt"
	"math/big"
	"math/rand"
	"strings"
	"testing"

	billing_models "pengi-med-saas/features/billing/models"
)

// Property test of the emitted amounts (SRI error 52, "diferencias"): for
// random facturas, notas de crédito and notas de débito, the XML read back as
// text must add up the way the SRI recomputes it.

// Minimal views of the emitted XML, independent of the structs that wrote it.
type xmlTax struct {
	Code   string `xml:"codigo"`
	Pct    string `xml:"codigoPorcentaje"`
	Tariff string `xml:"tarifa"`
	Base   string `xml:"baseImponible"`
	Value  string `xml:"valor"`
}

type xmlDetail struct {
	Quantity string   `xml:"cantidad"`
	Price    string   `xml:"precioUnitario"`
	Discount string   `xml:"descuento"`
	Total    string   `xml:"precioTotalSinImpuesto"`
	Taxes    []xmlTax `xml:"impuestos>impuesto"`
}

type xmlFactura struct {
	TotalSinImpuestos string      `xml:"infoFactura>totalSinImpuestos"`
	TotalDescuento    string      `xml:"infoFactura>totalDescuento"`
	Groups            []xmlTax    `xml:"infoFactura>totalConImpuestos>totalImpuesto"`
	ImporteTotal      string      `xml:"infoFactura>importeTotal"`
	Pagos             []string    `xml:"infoFactura>pagos>pago>total"`
	Details           []xmlDetail `xml:"detalles>detalle"`
}

type xmlNotaCredito struct {
	TotalSinImpuestos string      `xml:"infoNotaCredito>totalSinImpuestos"`
	ValorModificacion string      `xml:"infoNotaCredito>valorModificacion"`
	Groups            []xmlTax    `xml:"infoNotaCredito>totalConImpuestos>totalImpuesto"`
	Details           []xmlDetail `xml:"detalles>detalle"`
}

type xmlNotaDebito struct {
	TotalSinImpuestos string   `xml:"infoNotaDebito>totalSinImpuestos"`
	Taxes             []xmlTax `xml:"infoNotaDebito>impuestos>impuesto"`
	ValorTotal        string   `xml:"infoNotaDebito>valorTotal"`
	Motivos           []string `xml:"motivos>motivo>valor"`
}

// parseFixed reads a decimal string as an integer at the given number of
// decimals, failing on more decimals than that.
func parseFixed(t *testing.T, s string, decimals int) int64 {
	t.Helper()
	intPart, frac, _ := strings.Cut(s, ".")
	if len(frac) > decimals {
		t.Fatalf("%q has more than %d decimals", s, decimals)
	}
	frac += strings.Repeat("0", decimals-len(frac))
	var v int64
	if _, err := fmt.Sscanf(intPart+frac, "%d", &v); err != nil {
		t.Fatalf("parse %q: %v", s, err)
	}
	return v
}

func cents(t *testing.T, s string) int64 {
	t.Helper()
	if i := strings.IndexByte(s, '.'); i < 0 || len(s)-i-1 != 2 {
		t.Fatalf("amount %q must have exactly 2 decimals", s)
	}
	return parseFixed(t, s, 2)
}

// roundHalfUp is n/d rounded half away from zero, on big integers.
func roundHalfUp(n, d *big.Int) int64 {
	abs := new(big.Int).Abs(n)
	abs.Add(abs, new(big.Int).Quo(d, big.NewInt(2)))
	abs.Quo(abs, d)
	if n.Sign() < 0 {
		abs.Neg(abs)
	}
	return abs.Int64()
}

// checkLine: precioTotalSinImpuesto = round(cantidad × precioUnitario − descuento),
// and each impuesto's valor = round(base × tarifa).
func checkLine(t *testing.T, d xmlDetail) {
	t.Helper()
	qty := parseFixed(t, d.Quantity, 6)
	price := parseFixed(t, d.Price, 6)
	discount := cents(t, d.Discount)
	exact := new(big.Int).Mul(big.NewInt(qty), big.NewInt(price))                        // scale 1e12
	exact.Sub(exact, new(big.Int).Mul(big.NewInt(discount), big.NewInt(10_000_000_000))) // − discount at 1e12
	want := roundHalfUp(exact, big.NewInt(10_000_000_000))
	if got := cents(t, d.Total); got != want {
		t.Fatalf("line %s × %s − %s = %s, want %s", d.Quantity, d.Price, d.Discount, d.Total, formatCents(want))
	}
	// ICE is levied on the line base and is part of the IVA base (LRTI art. 58).
	var ice int64
	for _, tax := range d.Taxes {
		checkTaxValue(t, tax, tax.Tariff)
		if tax.Code == TaxCodeICE {
			if cents(t, tax.Base) != want {
				t.Fatalf("ICE base %s != line base %s", tax.Base, d.Total)
			}
			ice += cents(t, tax.Value)
		}
	}
	for _, tax := range d.Taxes {
		if tax.Code == TaxCodeIVA && cents(t, tax.Base) != want+ice {
			t.Fatalf("IVA base %s != line base %s + ICE %s", tax.Base, d.Total, formatCents(ice))
		}
	}
}

// lineICE is Σ of the ICE valores of the detalles.
func lineICE(t *testing.T, details []xmlDetail) int64 {
	t.Helper()
	var ice int64
	for _, d := range details {
		for _, tax := range d.Taxes {
			if tax.Code == TaxCodeICE {
				ice += cents(t, tax.Value)
			}
		}
	}
	return ice
}

func checkTaxValue(t *testing.T, tax xmlTax, tariff string) {
	t.Helper()
	base := cents(t, tax.Base)
	rate := cents(t, tariff) // percentage with 2 decimals: 15.00 → 1500
	want := roundHalfUp(new(big.Int).Mul(big.NewInt(base), big.NewInt(rate)), big.NewInt(10_000))
	if got := cents(t, tax.Value); got != want {
		t.Fatalf("impuesto %s/%s: %s × %s%% = %s, want %s", tax.Code, tax.Pct, tax.Base, tariff, tax.Value, formatCents(want))
	}
}

func formatCents(c int64) string { return fmt.Sprintf("%d.%02d", c/100, c%100) }

// tariffOf is the tarifa of a group, from a line impuesto with the same codes
// (the nota de crédito totalImpuesto carries none).
func tariffOf(t *testing.T, group xmlTax, details []xmlDetail) string {
	t.Helper()
	for _, d := range details {
		for _, tax := range d.Taxes {
			if tax.Code == group.Code && tax.Pct == group.Pct {
				return tax.Tariff
			}
		}
	}
	t.Fatalf("group %s/%s has no line", group.Code, group.Pct)
	return ""
}

// checkGroups: each group's base = Σ of its lines' bases, Σ IVA bases =
// totalSinImpuestos + Σ line ICE (ICE is part of the IVA base), and returns
// Σ group valores.
func checkGroups(t *testing.T, groups []xmlTax, details []xmlDetail, totalSinImpuestos int64) int64 {
	t.Helper()
	lineBases := map[string]int64{}
	for _, d := range details {
		for _, tax := range d.Taxes {
			lineBases[tax.Code+"/"+tax.Pct] += cents(t, tax.Base)
		}
	}
	var ivaBases, values int64
	for _, g := range groups {
		if got, want := cents(t, g.Base), lineBases[g.Code+"/"+g.Pct]; got != want {
			t.Fatalf("group %s/%s base %s, lines add up to %s", g.Code, g.Pct, g.Base, formatCents(want))
		}
		tariff := g.Tariff
		if tariff == "" {
			tariff = tariffOf(t, g, details)
		}
		checkTaxValue(t, g, tariff)
		if g.Code == TaxCodeIVA {
			ivaBases += cents(t, g.Base)
		}
		values += cents(t, g.Value)
	}
	if ice := lineICE(t, details); ivaBases != totalSinImpuestos+ice {
		t.Fatalf("Σ IVA bases %s != totalSinImpuestos %s + ICE %s", formatCents(ivaBases), formatCents(totalSinImpuestos), formatCents(ice))
	}
	return values
}

var propertyIVACodes = []string{"0", "2", "3", "4", "5", "6", "7", "10"} // 0/12/14/15/5/no objeto/exento/13

// randomPrice has up to 3 decimals, so prices like 33.333 come up often.
func randomPrice(r *rand.Rand) float64 {
	switch r.Intn(4) {
	case 0:
		return float64(r.Intn(50000)+1) / 100
	case 1:
		return float64(r.Intn(500000)+1) / 1000
	case 2:
		return 33.333
	default:
		return float64(r.Intn(300) + 1)
	}
}

func randomItem(r *rand.Rand, productID uint) billing_models.InvoiceItem {
	qty := float64(r.Intn(12) + 1)
	price := randomPrice(r)
	var discount float64
	if r.Intn(3) == 0 {
		discount = float64(r.Intn(int(qty*price*100)+1)) / 100
	}
	pct := propertyIVACodes[r.Intn(len(propertyIVACodes))]
	rate, _ := IVARate(pct)
	item := billing_models.InvoiceItem{
		ProductID: productID, Description: "Servicio", Quantity: qty, UnitPrice: price, Discount: discount,
		TaxCode: TaxCodeIVA, TaxPercentage: pct, TaxRate: rate,
	}
	switch r.Intn(8) {
	case 0:
		item.IceTaxCode, item.IceTaxPercentage, item.IceTax = TaxCodeICE, "3031", 0.75
	case 1:
		item.IceTaxCode, item.IceTaxPercentage, item.IceTax = TaxCodeICE, "3072", 0.05
	}
	if item.IceTaxCode == "" && r.Intn(2) == 0 {
		item.IceTaxCode, item.IceTaxPercentage = TaxCodeICE, "3000" // ICE off, as the form sends it
	}
	return item
}

func randomInvoice(r *rand.Rand) billing_models.Invoice {
	n := r.Intn(6) + 1
	items := make([]billing_models.InvoiceItem, n)
	for i := range items {
		items[i] = randomItem(r, uint(i%3+1))
	}
	return contractInvoice(items...)
}

const propertyCases = 1500

func TestAmountsProperty_Invoice(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewSource(20261215))
	for i := 0; i < propertyCases; i++ {
		inv := randomInvoice(r)
		if i == 0 { // the motivating case
			inv = contractInvoice(billing_models.InvoiceItem{ProductID: 1, Description: "Sesión", Quantity: 3, UnitPrice: 33.333, TaxCode: "2", TaxPercentage: "4", TaxRate: 0.15})
		}
		sri, err := GenerateInvoice(inv, contractProducts(), testTenant(), "001", "001", "Av. Amazonas", "1", contractAccessKey)
		if err != nil {
			t.Fatalf("case %d: %v", i, err)
		}
		xmlStr, err := GenerateInvoiceXml(*sri)
		if err != nil {
			t.Fatal(err)
		}
		var doc xmlFactura
		if err := xml.Unmarshal([]byte(xmlStr), &doc); err != nil {
			t.Fatal(err)
		}
		t.Run(fmt.Sprintf("case %d", i), func(t *testing.T) {
			t.Parallel() // each case draws the RIDE's barcode, the slow part
			var lines, discounts int64
			for _, d := range doc.Details {
				checkLine(t, d)
				lines += cents(t, d.Total)
				discounts += cents(t, d.Discount)
			}
			total := cents(t, doc.TotalSinImpuestos)
			if lines != total {
				t.Fatalf("Σ lines %s != totalSinImpuestos %s", formatCents(lines), doc.TotalSinImpuestos)
			}
			if discounts != cents(t, doc.TotalDescuento) {
				t.Fatalf("Σ descuentos %s != totalDescuento %s", formatCents(discounts), doc.TotalDescuento)
			}
			values := checkGroups(t, doc.Groups, doc.Details, total)
			if got := cents(t, doc.ImporteTotal); got != total+values {
				t.Fatalf("importeTotal %s != %s + %s", doc.ImporteTotal, doc.TotalSinImpuestos, formatCents(values))
			}
			if len(doc.Pagos) != 1 || doc.Pagos[0] != doc.ImporteTotal {
				t.Fatalf("pagos %v != importeTotal %s", doc.Pagos, doc.ImporteTotal)
			}
			// The RIDE prints the same amounts.
			key := "1"
			inv.AccessKey = &key
			ride, err := buildInvoiceRideData(inv, testTenant(), "Av. Amazonas")
			if err != nil {
				t.Fatal(err)
			}
			if ride.Total != doc.ImporteTotal || ride.Subtotal != doc.TotalSinImpuestos || len(ride.TaxSummary) != len(doc.Groups) {
				t.Fatalf("RIDE %s/%s/%d != XML %s/%s/%d", ride.Total, ride.Subtotal, len(ride.TaxSummary), doc.ImporteTotal, doc.TotalSinImpuestos, len(doc.Groups))
			}
			for j, item := range ride.Items {
				d := doc.Details[j]
				if item.Quantity != d.Quantity || item.UnitPrice != d.Price || item.Discount != d.Discount || item.Total != d.Total {
					t.Fatalf("RIDE line %d %+v != XML %+v", j, item, d)
				}
			}
		})
	}
}

func TestAmountsProperty_CreditNote(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewSource(20261216))
	for i := 0; i < propertyCases; i++ {
		inv := randomInvoice(r)
		var items []billing_models.CreditNoteItem
		for _, it := range inv.Items {
			items = append(items, billing_models.CreditNoteItem{
				ProductID: it.ProductID, Description: it.Description, Quantity: it.Quantity, UnitPrice: it.UnitPrice, Discount: it.Discount,
				TaxCode: it.TaxCode, TaxPercentage: it.TaxPercentage, TaxRate: it.TaxRate,
				IceTaxCode: it.IceTaxCode, IceTaxPercentage: it.IceTaxPercentage, IceTax: it.IceTax,
			})
		}
		note := contractCreditNote(contractInvoice(), items...)
		sri, err := GenerateCreditNote(note, contractProducts(), testTenant(), "001", "001", "Av. Amazonas", "1", contractAccessKey)
		if err != nil {
			t.Fatalf("case %d: %v", i, err)
		}
		xmlStr, err := GenerateCreditNoteXml(*sri)
		if err != nil {
			t.Fatal(err)
		}
		var doc xmlNotaCredito
		if err := xml.Unmarshal([]byte(xmlStr), &doc); err != nil {
			t.Fatal(err)
		}
		var lines int64
		for _, d := range doc.Details {
			checkLine(t, d)
			lines += cents(t, d.Total)
		}
		total := cents(t, doc.TotalSinImpuestos)
		if lines != total {
			t.Fatalf("case %d: Σ lines %s != totalSinImpuestos %s", i, formatCents(lines), doc.TotalSinImpuestos)
		}
		values := checkGroups(t, doc.Groups, doc.Details, total)
		if got := cents(t, doc.ValorModificacion); got != total+values {
			t.Fatalf("case %d: valorModificacion %s != %s + %s", i, doc.ValorModificacion, doc.TotalSinImpuestos, formatCents(values))
		}
	}
}

func TestAmountsProperty_DebitNote(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewSource(20261217))
	for i := 0; i < propertyCases; i++ {
		var motives []billing_models.DebitNoteMotive
		for j := r.Intn(4) + 1; j > 0; j-- {
			pct := propertyIVACodes[r.Intn(len(propertyIVACodes))]
			rate, _ := IVARate(pct)
			motives = append(motives, debitMotive("Interés por mora", pct, rate, randomPrice(r)))
		}
		note := contractDebitNote(contractInvoice(), motives...)
		sri, err := GenerateDebitNote(note, testTenant(), "001", "001", "Av. Amazonas", "1", contractAccessKey)
		if err != nil {
			t.Fatalf("case %d: %v", i, err)
		}
		xmlStr, err := GenerateDebitNoteXml(*sri)
		if err != nil {
			t.Fatal(err)
		}
		var doc xmlNotaDebito
		if err := xml.Unmarshal([]byte(xmlStr), &doc); err != nil {
			t.Fatal(err)
		}
		total := cents(t, doc.TotalSinImpuestos)
		var motivesSum, ivaBases, values int64
		for _, v := range doc.Motivos {
			motivesSum += cents(t, v)
		}
		for _, tax := range doc.Taxes {
			checkTaxValue(t, tax, tax.Tariff)
			ivaBases += cents(t, tax.Base)
			values += cents(t, tax.Value)
		}
		if motivesSum != total || ivaBases != total {
			t.Fatalf("case %d: Σ motivos %s, Σ bases %s, totalSinImpuestos %s", i, formatCents(motivesSum), formatCents(ivaBases), doc.TotalSinImpuestos)
		}
		if got := cents(t, doc.ValorTotal); got != total+values {
			t.Fatalf("case %d: valorTotal %s != %s + %s", i, doc.ValorTotal, doc.TotalSinImpuestos, formatCents(values))
		}
	}
}

// The motivating case, through the XSD: 3 × 33.333 emits precioUnitario 33.333
// and precioTotalSinImpuesto 100.00, and validates.
func TestContract_SixDecimalUnitPrice(t *testing.T) {
	inv := contractInvoice(billing_models.InvoiceItem{ProductID: 1, Description: "Sesión", Quantity: 3, UnitPrice: 33.333, TaxCode: "2", TaxPercentage: "4", TaxRate: 0.15},
		billing_models.InvoiceItem{ProductID: 2, Description: "Insumo", Quantity: 7, UnitPrice: 1.428571, Discount: 0.5, TaxCode: "2", TaxPercentage: "0"})
	sri, err := GenerateInvoice(inv, contractProducts(), testTenant(), "001", "001", "Av. Amazonas", "1", contractAccessKey)
	if err != nil {
		t.Fatal(err)
	}
	xmlStr, err := GenerateInvoiceXml(*sri)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<precioUnitario>33.333</precioUnitario>", "<precioTotalSinImpuesto>100.00</precioTotalSinImpuesto>",
		"<precioUnitario>1.428571</precioUnitario>", "<precioTotalSinImpuesto>9.50</precioTotalSinImpuesto>",
		"<totalSinImpuestos>109.50</totalSinImpuestos>", "<importeTotal>124.50</importeTotal>"} {
		if !strings.Contains(xmlStr, want) {
			t.Errorf("XML lacks %s", want)
		}
	}
	assertValidAgainst(t, xmlStr, invoiceSchemas)

	cn := contractCreditNote(contractInvoice(), billing_models.CreditNoteItem{ProductID: 1, Description: "Sesión", Quantity: 3, UnitPrice: 33.333, TaxCode: "2", TaxPercentage: "4", TaxRate: 0.15})
	sriNote, err := GenerateCreditNote(cn, contractProducts(), testTenant(), "001", "001", "Av. Amazonas", "1", contractAccessKey)
	if err != nil {
		t.Fatal(err)
	}
	noteXML, err := GenerateCreditNoteXml(*sriNote)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(noteXML, "<precioUnitario>33.333</precioUnitario>") || !strings.Contains(noteXML, "<valorModificacion>115.00</valorModificacion>") {
		t.Errorf("NC 3 × 33.333 not emitted as expected:\n%s", noteXML)
	}
	assertValidAgainst(t, noteXML, creditNoteSchemas)
}

// The ficha técnica's own example (v2.34, factura with ICE; its cantidad 10 does
// not match its own precioTotalSinImpuesto, so 1 × 300000.00 − 5000.00 =
// 295000.00 here); ICE 3072 at 5% = 14750.00 on that base; IVA 12% on 295000.00 + 14750.00 = 309750.00 → 37170.00. totalSinImpuestos stays 295000.00.
func TestAmounts_FichaICEExample(t *testing.T) {
	inv := contractInvoice(billing_models.InvoiceItem{ProductID: 1, Description: "CAMIONETA 4X4 DIESEL 3.7", Quantity: 1, UnitPrice: 300000, Discount: 5000,
		TaxCode: "2", TaxPercentage: "2", TaxRate: 0.12, IceTaxCode: "3", IceTaxPercentage: "3072", IceTax: 0.05})
	sri, err := GenerateInvoice(inv, contractProducts(), testTenant(), "001", "001", "Av. Amazonas", "1", contractAccessKey)
	if err != nil {
		t.Fatal(err)
	}
	xmlStr, err := GenerateInvoiceXml(*sri)
	if err != nil {
		t.Fatal(err)
	}
	var doc xmlFactura
	if err := xml.Unmarshal([]byte(xmlStr), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.TotalSinImpuestos != "295000.00" || doc.ImporteTotal != "346920.00" {
		t.Fatalf("totalSinImpuestos %s, importeTotal %s; want 295000.00, 346920.00", doc.TotalSinImpuestos, doc.ImporteTotal)
	}
	want := map[string][2]string{"3/3072": {"295000.00", "14750.00"}, "2/2": {"309750.00", "37170.00"}}
	for _, g := range doc.Groups {
		if w := want[g.Code+"/"+g.Pct]; g.Base != w[0] || g.Value != w[1] {
			t.Errorf("group %s/%s = %s/%s, want %s/%s", g.Code, g.Pct, g.Base, g.Value, w[0], w[1])
		}
	}
	for _, tax := range doc.Details[0].Taxes {
		if w := want[tax.Code+"/"+tax.Pct]; tax.Base != w[0] || tax.Value != w[1] {
			t.Errorf("line %s/%s = %s/%s, want %s/%s", tax.Code, tax.Pct, tax.Base, tax.Value, w[0], w[1])
		}
	}
	assertValidAgainst(t, xmlStr, invoiceSchemas)

	key := contractAccessKey
	inv.AccessKey = &key
	ride, err := buildInvoiceRideData(inv, testTenant(), "Av. Amazonas")
	if err != nil {
		t.Fatal(err)
	}
	if ride.Total != "346920.00" || ride.Subtotal != "295000.00" {
		t.Errorf("RIDE total %s subtotal %s", ride.Total, ride.Subtotal)
	}
}

// Two lines of one (codigo, codigoPorcentaje) group with different tarifas
// cannot share a totalImpuesto: an error, not a silent first-wins.
func TestComputeAmounts_RateMismatchInGroupIsAnError(t *testing.T) {
	_, err := ComputeAmounts([]AmountLine{
		{Quantity: 1, UnitPrice: 10, TaxCode: "2", TaxPercentageCode: "0", IceTaxCode: "3", IcePercentageCode: "3031", IceRate: 0.75},
		{Quantity: 1, UnitPrice: 10, TaxCode: "2", TaxPercentageCode: "0", IceTaxCode: "3", IcePercentageCode: "3031", IceRate: 0.5},
	})
	if !errors.Is(err, ErrInvalidLineTax) {
		t.Fatalf("err = %v, want ErrInvalidLineTax", err)
	}
}

// codigoPrincipal / codigoInterno are at most 25 characters: a longer SKU is
// cut, so the comprobante still validates.
func TestContract_LongSKUIsCut(t *testing.T) {
	products := contractProducts()
	products[0].SKU = strings.Repeat("Ñ", 40)
	sri, err := GenerateInvoice(contractInvoice(iva0Item(1, 40)), products, testTenant(), "001", "001", "Av. Amazonas", "1", contractAccessKey)
	if err != nil {
		t.Fatal(err)
	}
	if got := sri.Details.Details[0].MainCode; got != strings.Repeat("Ñ", 25) {
		t.Errorf("codigoPrincipal = %q", got)
	}
	xmlStr, err := GenerateInvoiceXml(*sri)
	if err != nil {
		t.Fatal(err)
	}
	assertValidAgainst(t, xmlStr, invoiceSchemas)

	sriNote, err := GenerateCreditNote(contractCreditNote(contractInvoice(), creditItem(1, "0", 0, 40)), products, testTenant(), "001", "001", "Av. Amazonas", "1", contractAccessKey)
	if err != nil {
		t.Fatal(err)
	}
	noteXML, err := GenerateCreditNoteXml(*sriNote)
	if err != nil {
		t.Fatal(err)
	}
	assertValidAgainst(t, noteXML, creditNoteSchemas)
}
