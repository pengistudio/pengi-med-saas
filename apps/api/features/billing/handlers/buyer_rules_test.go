package billing_handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	billing_dto "pengi-med-saas/features/billing/dto"
	billing_models "pengi-med-saas/features/billing/models"
	sri_services "pengi-med-saas/features/billing/sri/services"
	clinical_models "pengi-med-saas/features/clinical/models"
	"pengi-med-saas/testutils"

	"go.uber.org/zap"
)

// The SRI accepts no credit or debit note to Consumidor Final.
func TestCreateNotes_RefuseConsumidorFinalInvoices(t *testing.T) {
	db, tenant, product, invoice := setupCreditNoteTestData(t)
	// The invoice was issued to Consumidor Final (snapshot), whatever its patient.
	if err := db.Model(invoice).Updates(sri_services.FinalConsumerBuyer().Snapshot().Columns()).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&billing_models.DebitNote{}, &billing_models.DebitNoteMotive{}); err != nil {
		t.Fatal(err)
	}

	creditBody, _ := json.Marshal(billing_dto.CreateCreditNoteDTO{InvoiceID: invoice.ID, Reason: "Devolución",
		Items: []billing_dto.CreateInvoiceItem{{ProductID: product.ID, Quantity: 1}}})
	c, _ := testutils.NewGinContext(tenant.ID, 1)
	c.Request = httptest.NewRequest(http.MethodPost, "/credit-notes", bytes.NewReader(creditBody))
	c.Request.Header.Set("Content-Type", "application/json")
	if resp := NewCreditNoteHandler(db, zap.NewNop(), nil).CreateCreditNote(c); resp.Code != http.StatusBadRequest || resp.Message != "billing.note.error.final_consumer" {
		t.Fatalf("credit note: %d %s, want 400 billing.note.error.final_consumer", resp.Code, resp.Message)
	}

	debitBody, _ := json.Marshal(map[string]any{"invoice_id": invoice.ID,
		"motives": []map[string]any{{"reason": "Interés", "value": 5, "tax_code": "2", "tax_percentage_code": "0"}}})
	c, _ = testutils.NewGinContext(tenant.ID, 1)
	c.Request = httptest.NewRequest(http.MethodPost, "/debit-notes", bytes.NewReader(debitBody))
	c.Request.Header.Set("Content-Type", "application/json")
	if resp := NewDebitNoteHandler(db, zap.NewNop(), nil).CreateDebitNote(c); resp.Code != http.StatusBadRequest || resp.Message != "billing.note.error.final_consumer" {
		t.Fatalf("debit note: %d %s, want 400 billing.note.error.final_consumer", resp.Code, resp.Message)
	}
}

// A patient whose 10-digit document fails the cédula check cannot be
// declared as cédula: the invoice is refused until the patient is fixed.
func TestCreateInvoice_RefusesAPatientWithAnInvalidCedula(t *testing.T) {
	db, tenant, product := invoiceRulesDB(t, "001", "001")
	for _, tc := range []struct {
		document string
		wantCode int
	}{
		{"1710034066", http.StatusBadRequest}, // bad check digit
		{"1710034065", http.StatusOK},
		{" 171003406-5 ", http.StatusOK}, // spaces and dashes are not part of it
		{"AB123456", http.StatusOK},      // passport
	} {
		patient := clinical_models.Patient{TenantID: tenant.ID, FirstName: "Ana", LastName: "Pérez", Document: tc.document}
		if err := db.Create(&patient).Error; err != nil {
			t.Fatal(err)
		}
		body, _ := json.Marshal(billing_dto.CreateInvoiceDTO{PaymentMethod: "01", TimeUnit: "dias", PatientID: &patient.ID,
			Items: []billing_dto.CreateInvoiceItem{{ProductID: product.ID, Quantity: 1}}})
		c, _ := testutils.NewGinContext(tenant.ID, 1)
		c.Request = httptest.NewRequest(http.MethodPost, "/invoices", bytes.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		resp := NewInvoiceHandler(db, zap.NewNop(), nil).CreateInvoice(c)
		if resp.Code != tc.wantCode {
			t.Errorf("document %q: %d %s, want %d", tc.document, resp.Code, resp.Message, tc.wantCode)
		}
		if tc.wantCode == http.StatusOK {
			var inv billing_models.Invoice
			b, _ := json.Marshal(resp.Data)
			_ = json.Unmarshal(b, &inv)
			if want := sri_services.NormalizeDocument(tc.document); inv.BuyerIdentification != want {
				t.Errorf("document %q declared as %q, want %q", tc.document, inv.BuyerIdentification, want)
			}
		}
	}
}
