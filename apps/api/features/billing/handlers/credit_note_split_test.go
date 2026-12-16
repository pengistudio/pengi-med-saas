package billing_handlers

import (
	"fmt"
	"math/rand"
	"net/http"
	"testing"

	core_errors "pengi-med-saas/core/errors"
	"pengi-med-saas/core/money"
	billing_dto "pengi-med-saas/features/billing/dto"
	billing_models "pengi-med-saas/features/billing/models"
	sri_services "pengi-med-saas/features/billing/sri/services"

	"gorm.io/gorm"
)

// splitInvoice stores an authorized invoice of lines, priced like
// CreateInvoice does.
func splitInvoice(t *testing.T, db *gorm.DB, tenantID uint, seq int, items []billing_models.InvoiceItem) billing_models.Invoice {
	t.Helper()
	lines := make([]sri_services.AmountLine, len(items))
	for i, item := range items {
		lines[i] = sri_services.InvoiceItemAmountLine(item)
	}
	amounts, err := sri_services.ComputeAmounts(lines)
	if err != nil {
		t.Fatal(err)
	}
	for i := range items {
		applyLineAmounts(&items[i].Discount, &items[i].Subtotal, &items[i].TaxAmount, &items[i].Total, amounts.Lines[i])
	}
	invoice := billing_models.Invoice{
		TenantID: tenantID, Sequential: fmt.Sprintf("%09d", 1000+seq), EstablishmentCode: "001", EmissionPointCode: "001",
		Status: billing_models.InvoiceStatusAuthorized, Items: items,
		Subtotal: money.Float(amounts.Subtotal), Discount: money.Float(amounts.Discount),
		TaxTotal: money.Float(amounts.TaxTotal), Total: money.Float(amounts.Total),
		// A named buyer: notes to Consumidor Final are refused.
		BuyerSnapshot: billing_models.BuyerSnapshot{BuyerIdentification: "1710034065", BuyerIdentificationType: "05", BuyerName: "Ana Pérez"},
	}
	if err := db.Create(&invoice).Error; err != nil {
		t.Fatal(err)
	}
	return invoice
}

func ivaLine(productID uint, quantity, unitPrice, discount float64, percentageCode string) billing_models.InvoiceItem {
	rate := map[string]float64{"0": 0, "2": 0.12, "4": 0.15}[percentageCode]
	return billing_models.InvoiceItem{ProductID: productID, Description: fmt.Sprint("P", productID), Quantity: quantity, UnitPrice: unitPrice,
		Discount: discount, TaxCode: "2", TaxPercentage: percentageCode, TaxRate: rate}
}

// creditOneByOne credits the invoice one unit per note, in order, until
// nothing is left; every note must pass. It returns the notes' subtotal and
// total in cents, and their subtotal per product.
func creditOneByOne(t *testing.T, db *gorm.DB, tenantID uint, invoice billing_models.Invoice, order []uint) (int64, int64, map[uint]int64) {
	t.Helper()
	var subtotal, total int64
	perProduct := map[uint]int64{}
	for n, productID := range order {
		resp := createCreditNote(t, db, tenantID, billing_dto.CreateCreditNoteDTO{
			InvoiceID: invoice.ID, Reason: "Devolución",
			Items: []billing_dto.CreateInvoiceItem{{ProductID: productID, Quantity: 1}},
		})
		if resp.Code != http.StatusOK {
			t.Fatalf("note %d of %d (product %d) = %d %s", n+1, len(order), productID, resp.Code, resp.Message)
		}
		note := resp.Data.(*billing_models.CreditNote)
		subtotal += money.Cents(note.Subtotal)
		total += money.Cents(note.Total)
		perProduct[productID] += money.Cents(note.Items[0].Subtotal)
	}
	return subtotal, total, perProduct
}

// The case that failed: 3 × $10.00 with a $1.00 discount (subtotal $29.00).
// Proportional shares are 0.33 + 0.33; the third note takes the 0.34 left,
// so the notes add up to $29.00 and the third is not refused.
func TestCreateCreditNote_LastUnitTakesTheDiscountLeft(t *testing.T) {
	db, tenant, _, _ := setupCreditNoteTestData(t)
	invoice := splitInvoice(t, db, tenant.ID, 1, []billing_models.InvoiceItem{ivaLine(7, 3, 10, 1, "0")})

	subtotal, total, _ := creditOneByOne(t, db, tenant.ID, invoice, []uint{7, 7, 7})
	if subtotal != 2900 || total != 2900 {
		t.Errorf("notes = %d / %d cents, want 2900 / 2900", subtotal, total)
	}
	wantAppError(t, createCreditNote(t, db, tenant.ID, billing_dto.CreateCreditNoteDTO{
		InvoiceID: invoice.ID, Reason: "Devolución", Items: []billing_dto.CreateInvoiceItem{{ProductID: 7, Quantity: 1}},
	}), http.StatusConflict, "billing.credit_note.error.quantity_exceeded", core_errors.ErrBillingCreditNoteQuantityExceeded)
}

// IVA is rounded per document: 3 × $0.10 at 15 % is IVA 0.05 on the invoice
// but 0.02 on each one-unit note. The cap is before taxes, so the third note
// passes (its units are there) though the notes' IVA adds up to 0.06.
func TestCreateCreditNote_TaxRoundingDoesNotBlockTheLastUnit(t *testing.T) {
	db, tenant, _, _ := setupCreditNoteTestData(t)
	invoice := splitInvoice(t, db, tenant.ID, 1, []billing_models.InvoiceItem{ivaLine(7, 3, 0.10, 0, "4")})

	subtotal, _, _ := creditOneByOne(t, db, tenant.ID, invoice, []uint{7, 7, 7})
	if subtotal != money.Cents(invoice.Subtotal) {
		t.Errorf("notes subtotal = %d, want %d", subtotal, money.Cents(invoice.Subtotal))
	}
}

// Property: random discounted invoices (several products, one of them on two
// lines, prices with up to 6 decimals, IVA 0/12/15 %), credited one unit per
// note in a random order. No note is refused before the units run out, each
// product's notes add up to its invoice subtotal to the cent (6-decimal
// prices: never above, at most a cent per unit below), and the totals differ
// from the invoice's only by that and IVA rounding.
func TestCreateCreditNote_SplittingAnInvoiceNeverOverOrUnderCredits(t *testing.T) {
	db, tenant, _, _ := setupCreditNoteTestData(t)
	rng := rand.New(rand.NewSource(1))
	codes := []string{"0", "2", "4"}
	for round := range 40 {
		var items []billing_models.InvoiceItem
		sixDecimals := false
		products := 1 + rng.Intn(3)
		for p := range products {
			productID := uint(100 + p)
			code := codes[rng.Intn(len(codes))]
			copies := 1
			if p == 0 && rng.Intn(2) == 0 {
				copies = 2 // the same product on two lines
			}
			// A product's lines share the catalog price and tax (CreateInvoice).
			price := float64(1+rng.Intn(5000)) / 100
			if rng.Intn(3) == 0 {
				price = float64(1+rng.Intn(9_999_999)) / 1e6
				sixDecimals = true
			}
			for range copies {
				quantity := float64(1 + rng.Intn(6))
				gross := money.GrossCents(money.Micros(quantity), money.Micros(price))
				discount := 0.0
				if gross > 0 && rng.Intn(4) != 0 {
					discount = money.Float(rng.Int63n(gross + 1))
				}
				items = append(items, ivaLine(productID, quantity, price, discount, code))
			}
		}
		invoice := splitInvoice(t, db, tenant.ID, round+10, items)

		billed := billedProducts(invoice.Items)
		var order []uint
		for _, line := range invoice.Items {
			for range int(line.Quantity) {
				order = append(order, line.ProductID)
			}
		}
		rng.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })

		// With 2-decimal prices the notes add up exactly; with 6 decimals each
		// unit's round(price) may leave up to a cent uncredited, never more.
		slack := int64(0)
		if sixDecimals {
			slack = int64(len(order))
		}
		subtotal, total, perProduct := creditOneByOne(t, db, tenant.ID, invoice, order)
		for productID, product := range billed {
			if short := product.subtotalCents - perProduct[productID]; short < 0 || short > slack {
				t.Errorf("round %d product %d: notes %d cents, invoice %d", round, productID, perProduct[productID], product.subtotalCents)
			}
		}
		if short := money.Cents(invoice.Subtotal) - subtotal; short < 0 || short > slack {
			t.Errorf("round %d: notes subtotal %d, invoice %d", round, subtotal, money.Cents(invoice.Subtotal))
		}
		if diff := total - money.Cents(invoice.Total); diff < -2*int64(len(order)) || diff > int64(len(order)) {
			t.Errorf("round %d: notes total %d, invoice %d", round, total, money.Cents(invoice.Total))
		}
	}
}
