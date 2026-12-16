package billing_handlers

import (
	"errors"
	"math"

	"pengi-med-saas/core/money"
	billing_dto "pengi-med-saas/features/billing/dto"
	billing_models "pengi-med-saas/features/billing/models"
	sri_services "pengi-med-saas/features/billing/sri/services"

	"gorm.io/gorm"
)

// Refusals of a credit note (409: valid on its own, but more than what is
// left to credit on the invoice).
var (
	errCreditQuantityExceeded = errors.New("credited quantity exceeds what is left on the invoice")
	errCreditTotalExceeded    = errors.New("credit note amount exceeds what is left on the invoice")
	errCreditInvalidTax       = errors.New("credit note lines of one tax group have different rates")
)

// billedProduct is one product of an invoice: every line of it summed (a
// product may appear on several lines) and the first line, whose frozen
// description, price and tax a credit note line copies.
type billedProduct struct {
	line          billing_models.InvoiceItem
	quantity      float64
	discountCents int64
	subtotalCents int64 // sum of its lines' precioTotalSinImpuesto
}

func billedProducts(lines []billing_models.InvoiceItem) map[uint]*billedProduct {
	out := map[uint]*billedProduct{}
	for _, line := range lines {
		p, ok := out[line.ProductID]
		if !ok {
			p = &billedProduct{line: line}
			out[line.ProductID] = p
		}
		p.quantity += line.Quantity
		p.discountCents += money.Cents(line.Discount)
		p.subtotalCents += lineSubtotalCents(line)
	}
	return out
}

// lineSubtotalCents is a line's precioTotalSinImpuesto, with the same
// calculation the XML uses.
func lineSubtotalCents(line billing_models.InvoiceItem) int64 {
	amounts, _ := sri_services.ComputeAmounts([]sri_services.AmountLine{sri_services.InvoiceItemAmountLine(line)})
	return amounts.Lines[0].Subtotal
}

// subtotalUpTo is the product's precioTotalSinImpuesto share of its first
// units credited units, rounded: all of it once every unit is credited.
func (p *billedProduct) subtotalUpTo(units float64) int64 {
	if p.quantity <= 0 || units >= p.quantity-1e-9 {
		return p.subtotalCents
	}
	return int64(math.Round(float64(p.subtotalCents) * units / p.quantity))
}

// creditedAmounts is what an invoice's credit notes already credit. Every
// note counts except the rejected ones (NO AUTORIZADO) and the deleted ones
// (soft delete, excluded by GORM).
type creditedAmounts struct {
	quantity      map[uint]float64 // units per product
	subtotalCents map[uint]int64   // precioTotalSinImpuesto per product
	subtotal      int64            // totalSinImpuestos of the notes, cents
	total         int64            // valorModificacion of the notes, cents
}

func creditedSoFar(db *gorm.DB, invoiceID uint) (creditedAmounts, error) {
	var earlier []billing_models.CreditNote
	if err := db.Preload("Items").
		Where("invoice_id = ? AND status <> ?", invoiceID, billing_models.InvoiceStatusRejected).
		Find(&earlier).Error; err != nil {
		return creditedAmounts{}, err
	}
	done := creditedAmounts{quantity: map[uint]float64{}, subtotalCents: map[uint]int64{}}
	for _, note := range earlier {
		done.subtotal += money.Cents(note.Subtotal)
		done.total += money.Cents(note.Total)
		for _, item := range note.Items {
			done.quantity[item.ProductID] += item.Quantity
			done.subtotalCents[item.ProductID] += money.Cents(item.Subtotal)
		}
	}
	return done, nil
}

// creditLines prices the requested lines of a credit note at the invoice's
// frozen price and tax, refusing more units of a product than the invoice
// billed minus the earlier notes (done). A line's discount makes the
// product's credited precioTotalSinImpuesto reach its proportional share of
// the invoice's for the units credited so far (subtotalUpTo), so shares
// that round never add up to more than was billed, and the line crediting
// the last units takes exactly what is left: $1.00 off 3 × $10.00 is
// 0.33 + 0.33 + 0.34, and the notes add up to the invoice's $29.00. The
// client may ask a larger discount, never a smaller one. With a price of
// more than 2 decimals a unit's own rounding (round(qty × price)) can leave a
// cent or two uncredited, never over-credited. Must run with the invoice row
// locked, as done is read there.
func creditLines(billed map[uint]*billedProduct, done creditedAmounts, requests []billing_dto.CreateInvoiceItem) ([]billing_models.CreditNoteItem, []sri_services.AmountLine, error) {
	quantity := map[uint]float64{}
	subtotal := map[uint]int64{}
	for id, q := range done.quantity {
		quantity[id] = q
	}
	for id, s := range done.subtotalCents {
		subtotal[id] = s
	}
	var items []billing_models.CreditNoteItem
	var lines []sri_services.AmountLine
	for _, request := range requests {
		product := billed[request.ProductID]
		units := float64(request.Quantity)
		quantity[request.ProductID] += units
		if quantity[request.ProductID] > product.quantity+1e-9 {
			return nil, nil, errCreditQuantityExceeded
		}
		line := product.line
		line.Quantity = units
		gross := money.GrossCents(money.Micros(units), money.Micros(line.UnitPrice))
		share := product.subtotalUpTo(quantity[request.ProductID]) - subtotal[request.ProductID]
		line.Discount = math.Max(money.Float(min(max(gross-share, 0), gross)), request.Discount)
		subtotal[request.ProductID] += lineSubtotalCents(line)
		items = append(items, billing_models.CreditNoteItem{
			ProductID:        line.ProductID,
			Quantity:         line.Quantity,
			Description:      line.Description,
			UnitPrice:        line.UnitPrice,
			Discount:         line.Discount,
			TaxCode:          line.TaxCode,
			TaxPercentage:    line.TaxPercentage,
			TaxRate:          line.TaxRate,
			IceTaxCode:       line.IceTaxCode,
			IceTaxPercentage: line.IceTaxPercentage,
			IceTax:           line.IceTax,
		})
		lines = append(lines, sri_services.InvoiceItemAmountLine(line))
	}
	return items, lines, nil
}

// checkCreditAmount refuses a credit note whose totalSinImpuestos, with the
// earlier notes', exceeds the invoice's. The cap is on the amount before
// taxes, which the remainder rule above makes exact to the cent: IVA is
// round(base × tarifa) per document, so notes that split a base may add up
// a cent or two more IVA than the invoice, and a cap on the total would
// refuse the last units with nothing left to over-credit.
func checkCreditAmount(invoice billing_models.Invoice, done creditedAmounts, subtotalCents int64) error {
	if subtotalCents+done.subtotal > money.Cents(invoice.Subtotal) {
		return errCreditTotalExceeded
	}
	return nil
}

// invoiceCreditState spreads what each product already credited over its
// invoice lines, in line order: a line takes up to its own quantity and
// passes the rest to the product's next line. Summed by product_id, the
// lines give exactly the per-product rule creditLines applies. The amounts
// left are on checkCreditAmount's basis (before taxes).
func invoiceCreditState(invoice billing_models.Invoice, done creditedAmounts) billing_dto.InvoiceDetail {
	left := make(map[uint]float64, len(done.quantity))
	for productID, quantity := range done.quantity {
		left[productID] = quantity
	}
	items := make([]billing_dto.InvoiceDetailItem, 0, len(invoice.Items))
	for _, line := range invoice.Items {
		taken := math.Max(0, math.Min(line.Quantity, left[line.ProductID]))
		left[line.ProductID] -= taken
		items = append(items, billing_dto.InvoiceDetailItem{
			InvoiceItem:       line,
			CreditedQuantity:  taken,
			RemainingQuantity: line.Quantity - taken,
		})
	}
	return billing_dto.InvoiceDetail{
		Invoice:           invoice,
		Items:             items,
		CreditedTotal:     money.Float(done.total),
		CreditedSubtotal:  money.Float(done.subtotal),
		RemainingSubtotal: money.Float(max(money.Cents(invoice.Subtotal)-done.subtotal, 0)),
	}
}
