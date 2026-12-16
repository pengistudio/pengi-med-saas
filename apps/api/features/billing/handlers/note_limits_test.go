package billing_handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"pengi-med-saas/core/envelope"
	core_errors "pengi-med-saas/core/errors"
	billing_dto "pengi-med-saas/features/billing/dto"
	billing_models "pengi-med-saas/features/billing/models"
	"pengi-med-saas/testutils"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

func f64(v float64) *float64 { return &v }

func createCreditNote(t *testing.T, db *gorm.DB, tenantID uint, payload billing_dto.CreateCreditNoteDTO) envelope.Response {
	t.Helper()
	body, _ := json.Marshal(payload)
	c, _ := testutils.NewGinContext(tenantID, 1)
	c.Request = httptest.NewRequest(http.MethodPost, "/credit-notes", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	return NewCreditNoteHandler(db, zap.NewNop(), nil).CreateCreditNote(c)
}

func wantAppError(t *testing.T, resp envelope.Response, code int, message string, appErr core_errors.AppError) {
	t.Helper()
	got, _ := resp.Data.(core_errors.AppError)
	if resp.Code != code || resp.Message != message || got.ErrorCode != appErr.ErrorCode {
		t.Fatalf("got %d %q %q, want %d %q %q", resp.Code, resp.Message, got.ErrorCode, code, message, appErr.ErrorCode)
	}
}

// The credit note line copies the invoice line's price and tax, not the
// catalog item's current ones.
func TestCreateCreditNote_FreezesInvoiceLine(t *testing.T) {
	db, tenant, product, invoice := setupCreditNoteTestData(t)
	// The catalog changed after the invoice: new price and IVA 15 %.
	if err := db.Model(product).Updates(map[string]any{"unit_price": 80.0, "tax": 0.15, "tax_percentage_code": "4", "name": "Consulta nueva"}).Error; err != nil {
		t.Fatal(err)
	}

	resp := createCreditNote(t, db, tenant.ID, billing_dto.CreateCreditNoteDTO{
		InvoiceID: invoice.ID, Reason: "Devolución",
		Items: []billing_dto.CreateInvoiceItem{{ProductID: product.ID, Quantity: 1}},
	})
	if resp.Code != http.StatusOK {
		t.Fatalf("code = %d %s", resp.Code, resp.Message)
	}
	note := resp.Data.(*billing_models.CreditNote)
	item := note.Items[0]
	if item.UnitPrice != 50 || item.TaxPercentage != "2" || item.TaxRate != 0.12 || item.Description != "Consulta" {
		t.Errorf("line = %v %q %v %q, want the invoice's 50 / 2 / 0.12 / Consulta", item.UnitPrice, item.TaxPercentage, item.TaxRate, item.Description)
	}
	if note.Total != 56 {
		t.Errorf("total = %v, want 56", note.Total)
	}
}

func TestCreateCreditNote_RefusesProductNotOnInvoice(t *testing.T) {
	db, tenant, product, invoice := setupCreditNoteTestData(t)
	other := billing_models.CatalogItem{TenantID: tenant.ID, Name: "Otro", UnitPrice: 5, TaxCode: "2", TaxPercentageCode: "0"}
	if err := db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	resp := createCreditNote(t, db, tenant.ID, billing_dto.CreateCreditNoteDTO{
		InvoiceID: invoice.ID, Reason: "Devolución",
		Items: []billing_dto.CreateInvoiceItem{{ProductID: product.ID, Quantity: 1}, {ProductID: other.ID, Quantity: 1}},
	})
	wantAppError(t, resp, http.StatusBadRequest, "billing.credit_note.error.item_not_in_invoice", core_errors.ErrBillingCreditNoteItemNotInvoiced)
}

// Quantity: billed 2; a first note credits 1, a second asking 2 is refused,
// one asking the remaining 1 passes, and nothing is left after it. A rejected
// note does not count.
func TestCreateCreditNote_CapsQuantityByEarlierNotes(t *testing.T) {
	db, tenant, product, invoice := setupCreditNoteTestData(t)
	one := billing_dto.CreateCreditNoteDTO{InvoiceID: invoice.ID, Reason: "Devolución", Items: []billing_dto.CreateInvoiceItem{{ProductID: product.ID, Quantity: 1}}}
	two := billing_dto.CreateCreditNoteDTO{InvoiceID: invoice.ID, Reason: "Devolución", Items: []billing_dto.CreateInvoiceItem{{ProductID: product.ID, Quantity: 2}}}

	// Above what was billed, in one note (split in two lines).
	split := billing_dto.CreateCreditNoteDTO{InvoiceID: invoice.ID, Reason: "Devolución", Items: []billing_dto.CreateInvoiceItem{{ProductID: product.ID, Quantity: 2}, {ProductID: product.ID, Quantity: 1}}}
	wantAppError(t, createCreditNote(t, db, tenant.ID, split), http.StatusConflict, "billing.credit_note.error.quantity_exceeded", core_errors.ErrBillingCreditNoteQuantityExceeded)

	first := createCreditNote(t, db, tenant.ID, one)
	if first.Code != http.StatusOK {
		t.Fatalf("first note = %d %s", first.Code, first.Message)
	}
	wantAppError(t, createCreditNote(t, db, tenant.ID, two), http.StatusConflict, "billing.credit_note.error.quantity_exceeded", core_errors.ErrBillingCreditNoteQuantityExceeded)

	// A rejected note frees what it credited.
	if err := db.Model(first.Data.(*billing_models.CreditNote)).Update("status", billing_models.InvoiceStatusRejected).Error; err != nil {
		t.Fatal(err)
	}
	if resp := createCreditNote(t, db, tenant.ID, two); resp.Code != http.StatusOK {
		t.Fatalf("after rejection = %d %s", resp.Code, resp.Message)
	}
	wantAppError(t, createCreditNote(t, db, tenant.ID, one), http.StatusConflict, "billing.credit_note.error.quantity_exceeded", core_errors.ErrBillingCreditNoteQuantityExceeded)
}

// Amount: the invoice's subtotal is 100.00; earlier notes worth 90.00 before
// IVA leave 10.00, so a note of 50.00 is refused even if the units are still
// there. The cap is before taxes (checkCreditAmount).
func TestCreateCreditNote_CapsTotalByEarlierNotes(t *testing.T) {
	db, tenant, product, invoice := setupCreditNoteTestData(t)
	earlier := billing_models.CreditNote{TenantID: tenant.ID, InvoiceID: invoice.ID, Status: billing_models.InvoiceStatusAuthorized, Subtotal: 90, Total: 100.8, Sequential: "000000009", EstablishmentCode: "001", EmissionPointCode: "001"}
	if err := db.Create(&earlier).Error; err != nil {
		t.Fatal(err)
	}
	resp := createCreditNote(t, db, tenant.ID, billing_dto.CreateCreditNoteDTO{
		InvoiceID: invoice.ID, Reason: "Devolución",
		Items: []billing_dto.CreateInvoiceItem{{ProductID: product.ID, Quantity: 1}},
	})
	wantAppError(t, resp, http.StatusConflict, "billing.credit_note.error.total_exceeded", core_errors.ErrBillingCreditNoteTotalExceeded)
}

// A discounted invoice line: a credited unit carries at least its share of
// the invoice discount, so it is never credited above what was charged.
func TestCreateCreditNote_KeepsInvoiceDiscountShare(t *testing.T) {
	db, tenant, product, invoice := setupCreditNoteTestData(t)
	if err := db.Model(&billing_models.InvoiceItem{}).Where("invoice_id = ?", invoice.ID).Update("discount", 10.0).Error; err != nil {
		t.Fatal(err)
	}
	resp := createCreditNote(t, db, tenant.ID, billing_dto.CreateCreditNoteDTO{
		InvoiceID: invoice.ID, Reason: "Devolución",
		Items: []billing_dto.CreateInvoiceItem{{ProductID: product.ID, Quantity: 1}},
	})
	if resp.Code != http.StatusOK {
		t.Fatalf("code = %d %s", resp.Code, resp.Message)
	}
	item := resp.Data.(*billing_models.CreditNote).Items[0]
	if item.Discount != 5 || item.Subtotal != 45 {
		t.Errorf("discount/subtotal = %v/%v, want 5/45", item.Discount, item.Subtotal)
	}
}

func TestCreateDebitNote_TaxRateMustMatchCode(t *testing.T) {
	cases := []struct {
		name string
		rate *float64
		code int
	}{
		{"omitted", nil, http.StatusOK},
		{"matching", f64(0.12), http.StatusOK},
		{"incoherent", f64(0.15), http.StatusBadRequest},
		{"zero for 12%", f64(0), http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, tenant, invoice := setupDebitNoteTestData(t)
			body, _ := json.Marshal(billing_dto.CreateDebitNoteDTO{
				InvoiceID: invoice.ID,
				Motives:   []billing_dto.CreateDebitNoteMotive{{Reason: "Interés por mora", Value: 10, TaxCode: "2", TaxPercentageCode: "2", TaxRate: tc.rate}},
			})
			c, _ := testutils.NewGinContext(tenant.ID, 1)
			c.Request = httptest.NewRequest(http.MethodPost, "/debit-notes", bytes.NewReader(body))
			c.Request.Header.Set("Content-Type", "application/json")
			resp := NewDebitNoteHandler(db, zap.NewNop(), nil).CreateDebitNote(c)
			if resp.Code != tc.code {
				t.Fatalf("code = %d (%s), want %d", resp.Code, resp.Message, tc.code)
			}
			if tc.code == http.StatusBadRequest {
				wantAppError(t, resp, http.StatusBadRequest, "billing.debit_note.error.tax_rate_mismatch", core_errors.ErrBillingDebitNoteTaxRateMismatch)
			}
		})
	}
}
