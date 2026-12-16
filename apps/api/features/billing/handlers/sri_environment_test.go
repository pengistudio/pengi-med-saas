package billing_handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.uber.org/zap"

	core_errors "pengi-med-saas/core/errors"
	billing_dto "pengi-med-saas/features/billing/dto"
	billing_models "pengi-med-saas/features/billing/models"
	clinical_models "pengi-med-saas/features/clinical/models"
	tenant_models "pengi-med-saas/features/tenants/models"
	"pengi-med-saas/testutils"
)

// New documents take the tenant's current ambiente, and pruebas and
// producción number independently: testing never consumes producción numbers
// (docs/adr/0006-ambiente-sri-por-tenant.md).
func TestCreateInvoice_NumbersPerEnvironment(t *testing.T) {
	db := testutils.SetupTestDB(t, &tenant_models.Tenant{}, &clinical_models.Patient{}, &billing_models.Invoice{},
		&billing_models.InvoiceItem{}, &billing_models.InvoiceCounter{}, &billing_models.CatalogItem{})
	now := time.Now().UnixNano() % 1000000
	tenant := &tenant_models.Tenant{Name: "Env", Slug: fmt.Sprintf("inv-env-%d", now), DisplayToken: fmt.Sprintf("tok-inv-env-%d", now)}
	if err := db.Create(tenant).Error; err != nil {
		t.Fatal(err)
	}
	product := &billing_models.CatalogItem{TenantID: tenant.ID, Name: "Consulta", SKU: fmt.Sprintf("ENV-%d", now), UnitPrice: 10,
		TaxCode: "2", TaxPercentageCode: "0"}
	if err := db.Create(product).Error; err != nil {
		t.Fatal(err)
	}
	h := NewInvoiceHandler(db, zap.NewNop(), nil)
	create := func(env string) billing_models.Invoice {
		t.Helper()
		if err := db.Model(tenant).Update("sri_environment", env).Error; err != nil {
			t.Fatal(err)
		}
		body, _ := json.Marshal(billing_dto.CreateInvoiceDTO{PaymentMethod: "01", TimeUnit: "dias",
			Items: []billing_dto.CreateInvoiceItem{{ProductID: product.ID, Quantity: 1}}})
		c, _ := testutils.NewGinContext(tenant.ID, 1)
		c.Request = httptest.NewRequest(http.MethodPost, "/invoices", bytes.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		resp := h.CreateInvoice(c)
		if resp.Code != http.StatusOK {
			t.Fatalf("CreateInvoice = %d %+v", resp.Code, resp.Data)
		}
		return *resp.Data.(*billing_models.Invoice)
	}

	for _, step := range []struct{ env, wantSeq string }{
		{"test", "000000001"},
		{"test", "000000002"},
		{"prod", "000000001"}, // producción starts at 1 despite two test invoices
		{"test", "000000003"},
		{"prod", "000000002"},
	} {
		inv := create(step.env)
		if inv.SriEnvironment != step.env || inv.Sequential != step.wantSeq {
			t.Errorf("tenant in %s: invoice %s in %s, want %s in %s", step.env, inv.Sequential, inv.SriEnvironment, step.wantSeq, step.env)
		}
		var stored billing_models.Invoice
		db.First(&stored, inv.ID)
		if stored.SriEnvironment != step.env {
			t.Errorf("stored sri_environment = %q, want %q", stored.SriEnvironment, step.env)
		}
	}
	var counters int64
	db.Model(&billing_models.InvoiceCounter{}).Where("tenant_id = ?", tenant.ID).Count(&counters)
	if counters != 2 {
		t.Errorf("counters = %d, want one per ambiente", counters)
	}
}

// A nota must be issued in its invoice's ambiente; once the tenant moved, a
// nota on an invoice of the other ambiente is refused.
func TestCreateNotes_RefuseAnInvoiceOfAnotherEnvironment(t *testing.T) {
	db, tenant, invoice := setupDebitNoteTestData(t) // tenant and invoice in pruebas
	if err := db.Model(tenant).Update("sri_environment", tenant_models.SriEnvironmentProd).Error; err != nil {
		t.Fatal(err)
	}
	post := func() (int, any) {
		body, _ := json.Marshal(billing_dto.CreateDebitNoteDTO{InvoiceID: invoice.ID,
			Motives: []billing_dto.CreateDebitNoteMotive{{Reason: "Interés", Value: 10, TaxCode: "2", TaxPercentageCode: "2"}}})
		c, _ := testutils.NewGinContext(tenant.ID, 1)
		c.Request = httptest.NewRequest(http.MethodPost, "/debit-notes", bytes.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		resp := NewDebitNoteHandler(db, zap.NewNop(), nil).CreateDebitNote(c)
		return resp.Code, resp.Data
	}

	code, data := post()
	raw, _ := json.Marshal(data)
	if code != http.StatusConflict || !bytes.Contains(raw, []byte(core_errors.ErrBillingEnvironmentMismatch.ErrorCode)) {
		t.Fatalf("debit note on a test invoice, tenant in prod = %d %s, want 409 %s", code, raw, core_errors.ErrBillingEnvironmentMismatch.ErrorCode)
	}

	// The credit note goes through the same check.
	creditDB, creditTenant, product, creditInvoice := setupCreditNoteTestData(t)
	if err := creditDB.Model(creditTenant).Update("sri_environment", tenant_models.SriEnvironmentProd).Error; err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(billing_dto.CreateCreditNoteDTO{InvoiceID: creditInvoice.ID, Reason: "Devolución",
		Items: []billing_dto.CreateInvoiceItem{{ProductID: product.ID, Quantity: 1}}})
	c, _ := testutils.NewGinContext(creditTenant.ID, 1)
	c.Request = httptest.NewRequest(http.MethodPost, "/credit-notes", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	if resp := NewCreditNoteHandler(creditDB, zap.NewNop(), nil).CreateCreditNote(c); resp.Code != http.StatusConflict {
		t.Fatalf("credit note on a test invoice, tenant in prod = %d, want 409", resp.Code)
	}

	// Same ambiente again: the nota is created in it.
	if err := db.Model(tenant).Update("sri_environment", tenant_models.SriEnvironmentTest).Error; err != nil {
		t.Fatal(err)
	}
	if code, data := post(); code != http.StatusOK {
		t.Fatalf("debit note in the invoice's ambiente = %d %+v", code, data)
	}
}
