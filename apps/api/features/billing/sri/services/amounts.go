package services

import (
	"fmt"
	"sort"

	"pengi-med-saas/core/money"
	billing_models "pengi-med-saas/features/billing/models"
	invoiceSRI "pengi-med-saas/features/billing/sri"
)

// AmountLine is one billable line before rounding: a factura or nota de
// crédito item, or a nota de débito motive (quantity 1, the value as price).
type AmountLine struct {
	Quantity          float64
	UnitPrice         float64
	Discount          float64
	TaxCode           string
	TaxPercentageCode string
	TaxRate           float64 // fraction; IVA uses the tabla 17 tarifa when the code is known
	IceTaxCode        string
	IcePercentageCode string
	IceRate           float64
}

// TaxAmount is one tax on a base: a line's <impuesto> or a document's
// totalImpuesto. Amounts are cents; the rate is in basis points.
type TaxAmount struct {
	Code           string
	PercentageCode string
	RateBP         int64
	Base           int64
	Value          int64
}

// LineAmounts is a line as emitted. Subtotal is precioTotalSinImpuesto =
// round(quantity × unitPrice − discount).
type LineAmounts struct {
	QuantityMicros  int64
	UnitPriceMicros int64
	Discount        int64
	Subtotal        int64
	Taxes           []TaxAmount // ICE first (when any), then IVA, as in the ficha's example
	TaxTotal        int64       // sum of the line's tax values (informative)
}

// DocumentAmounts are a comprobante's amounts, all derived from its lines:
// Subtotal (totalSinImpuestos) is the sum of line subtotals, each tax group's
// base is the sum of its lines' bases and its value is round(base × tarifa),
// and Total (importeTotal) is Subtotal plus the group values.
type DocumentAmounts struct {
	Lines    []LineAmounts
	Subtotal int64
	Discount int64
	Groups   []TaxAmount // sorted by codigo, then codigoPorcentaje
	TaxTotal int64
	Total    int64
}

// ComputeAmounts is the single calculation of a comprobante's amounts. The
// handlers store it, the XML emits it and the RIDE prints it, so the three
// always agree. Two lines of the same (codigo, codigoPorcentaje) with
// different tarifas are an error (ErrInvalidLineTax): a group has one tarifa.
func ComputeAmounts(lines []AmountLine) (DocumentAmounts, error) {
	var doc DocumentAmounts
	type key struct{ code, percentageCode string }
	index := map[key]int{}
	for n, line := range lines {
		la := computeLine(line)
		doc.Lines = append(doc.Lines, la)
		doc.Subtotal += la.Subtotal
		doc.Discount += la.Discount
		for _, tax := range la.Taxes {
			k := key{tax.Code, tax.PercentageCode}
			i, ok := index[k]
			if !ok {
				i = len(doc.Groups)
				index[k] = i
				doc.Groups = append(doc.Groups, TaxAmount{Code: tax.Code, PercentageCode: tax.PercentageCode, RateBP: tax.RateBP})
			}
			if doc.Groups[i].RateBP != tax.RateBP {
				return DocumentAmounts{}, fmt.Errorf("%w: line %d has tax %s/%s at %s%%, another line at %s%%", ErrInvalidLineTax,
					n+1, tax.Code, tax.PercentageCode, money.FormatRate(tax.RateBP), money.FormatRate(doc.Groups[i].RateBP))
			}
			doc.Groups[i].Base += tax.Base
		}
	}
	sort.SliceStable(doc.Groups, func(a, b int) bool {
		if doc.Groups[a].Code != doc.Groups[b].Code {
			return doc.Groups[a].Code < doc.Groups[b].Code
		}
		return doc.Groups[a].PercentageCode < doc.Groups[b].PercentageCode
	})
	for i := range doc.Groups {
		doc.Groups[i].Value = money.ApplyRate(doc.Groups[i].Base, doc.Groups[i].RateBP)
		doc.TaxTotal += doc.Groups[i].Value
	}
	doc.Total = doc.Subtotal + doc.TaxTotal
	return doc, nil
}

// computeLine rounds one line. The discount is clamped to [0, gross], where
// gross is round(quantity × unitPrice).
func computeLine(line AmountLine) LineAmounts {
	qty := money.Micros(line.Quantity)
	price := money.Micros(line.UnitPrice)
	gross := money.GrossCents(qty, price)
	discount := money.Cents(line.Discount)
	if discount < 0 {
		discount = 0
	}
	if discount > gross {
		discount = gross
	}
	subtotal := money.LineTotal(qty, price, discount)
	if subtotal < 0 {
		subtotal = 0
	}
	la := LineAmounts{QuantityMicros: qty, UnitPriceMicros: price, Discount: discount, Subtotal: subtotal}
	// ICE is levied on the line's base, and "el valor del ICE formará parte de
	// la base imponible del IVA" (LRTI art. 58; ficha técnica v2.34, example
	// 295000.00 + ICE 14750.00 → IVA base 309750.00). totalSinImpuestos keeps
	// the line base without ICE.
	ivaBase := subtotal
	if iceApplies(line.IceTaxCode, line.IcePercentageCode) {
		bp := money.RateBasisPoints(line.IceRate)
		ice := money.ApplyRate(subtotal, bp)
		la.Taxes = append(la.Taxes, TaxAmount{Code: line.IceTaxCode, PercentageCode: line.IcePercentageCode, RateBP: bp, Base: subtotal, Value: ice})
		ivaBase += ice
	}
	if line.TaxCode != "" && line.TaxPercentageCode != "" {
		bp := ivaBasisPoints(line.TaxPercentageCode, line.TaxRate)
		la.Taxes = append(la.Taxes, TaxAmount{Code: line.TaxCode, PercentageCode: line.TaxPercentageCode, RateBP: bp, Base: ivaBase, Value: money.ApplyRate(ivaBase, bp)})
	}
	for _, tax := range la.Taxes {
		la.TaxTotal += tax.Value
	}
	return la
}

// InvoiceItemAmountLine is the AmountLine of a stored factura item.
func InvoiceItemAmountLine(item billing_models.InvoiceItem) AmountLine {
	return AmountLine{
		Quantity: item.Quantity, UnitPrice: item.UnitPrice, Discount: item.Discount,
		TaxCode: item.TaxCode, TaxPercentageCode: item.TaxPercentage, TaxRate: item.TaxRate,
		IceTaxCode: item.IceTaxCode, IcePercentageCode: item.IceTaxPercentage, IceRate: item.IceTax,
	}
}

// CreditNoteItemAmountLine is the AmountLine of a stored nota de crédito item.
func CreditNoteItemAmountLine(item billing_models.CreditNoteItem) AmountLine {
	return AmountLine{
		Quantity: item.Quantity, UnitPrice: item.UnitPrice, Discount: item.Discount,
		TaxCode: item.TaxCode, TaxPercentageCode: item.TaxPercentage, TaxRate: item.TaxRate,
		IceTaxCode: item.IceTaxCode, IcePercentageCode: item.IceTaxPercentage, IceRate: item.IceTax,
	}
}

// DebitNoteMotiveAmountLine is the AmountLine of a nota de débito motive.
func DebitNoteMotiveAmountLine(motive billing_models.DebitNoteMotive) AmountLine {
	return AmountLine{
		Quantity: 1, UnitPrice: motive.Value,
		TaxCode: motive.TaxCode, TaxPercentageCode: motive.TaxPercentageCode, TaxRate: motive.TaxRate,
	}
}

// InvoiceAmounts computes a factura's amounts from its items.
func InvoiceAmounts(invoice billing_models.Invoice) (DocumentAmounts, error) {
	lines := make([]AmountLine, 0, len(invoice.Items))
	for _, item := range invoice.Items {
		lines = append(lines, InvoiceItemAmountLine(item))
	}
	return ComputeAmounts(lines)
}

// CreditNoteAmounts computes a nota de crédito's amounts from its items.
func CreditNoteAmounts(creditNote billing_models.CreditNote) (DocumentAmounts, error) {
	lines := make([]AmountLine, 0, len(creditNote.Items))
	for _, item := range creditNote.Items {
		lines = append(lines, CreditNoteItemAmountLine(item))
	}
	return ComputeAmounts(lines)
}

// DebitNoteAmounts computes a nota de débito's amounts from its motives.
func DebitNoteAmounts(debitNote billing_models.DebitNote) (DocumentAmounts, error) {
	lines := make([]AmountLine, 0, len(debitNote.Motives))
	for _, motive := range debitNote.Motives {
		lines = append(lines, DebitNoteMotiveAmountLine(motive))
	}
	return ComputeAmounts(lines)
}

// lineTaxesXML renders taxes as XSD <impuesto> elements (factura/NC detalle, ND
// impuestos).
func lineTaxesXML(taxes []TaxAmount) []invoiceSRI.Tax {
	out := make([]invoiceSRI.Tax, 0, len(taxes))
	for _, tax := range taxes {
		out = append(out, invoiceSRI.Tax{
			Code:           tax.Code,
			CodePercentage: tax.PercentageCode,
			Tariff:         money.FormatRate(tax.RateBP),
			TaxableBase:    money.Format(tax.Base),
			Value:          money.Format(tax.Value),
		})
	}
	return out
}
