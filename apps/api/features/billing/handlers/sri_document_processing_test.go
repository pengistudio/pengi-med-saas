package billing_handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"pengi-med-saas/core/envelope"
	core_errors "pengi-med-saas/core/errors"
	"pengi-med-saas/core/tenantfiles"
	billing_dto "pengi-med-saas/features/billing/dto"
	billing_models "pengi-med-saas/features/billing/models"
	sri_document "pengi-med-saas/features/billing/sri-document"
	tenant_models "pengi-med-saas/features/tenants/models"
	"pengi-med-saas/testutils"
)

type recordingPublisher struct{ published int }

func (p *recordingPublisher) Publish(queue string, body []byte) error {
	p.published++
	return nil
}

// expiredSignatureSetup creates a tenant whose P12 has expired, one invoice per
// status, and an invoice handler over a lifecycle that records publications.
func expiredSignatureSetup(t *testing.T, statuses ...string) (*InvoiceHandler, *recordingPublisher, uint, []uint) {
	t.Helper()
	db := testutils.SetupTestDB(t, &tenant_models.Tenant{}, &billing_models.Invoice{})
	now := time.Now().UnixNano()
	expired := time.Now().Add(-time.Hour)
	tenant := tenant_models.Tenant{
		Name:              "Clinic",
		Slug:              fmt.Sprintf("sri-exp-%d", now),
		DisplayToken:      fmt.Sprintf("tok-sri-exp-%d", now),
		SriP12Path:        "signature.p12",
		Address:           "Av. Siempre Viva 123",
		SriPassword:       "secret",
		SriCertExpiration: &expired,
	}
	if err := db.Create(&tenant).Error; err != nil {
		t.Fatalf("create tenant: %v", err)
	}
	var ids []uint
	for i, status := range statuses {
		inv := billing_models.Invoice{TenantID: tenant.ID, Sequential: fmt.Sprintf("%09d", i+1), Status: status}
		if err := db.Create(&inv).Error; err != nil {
			t.Fatalf("create invoice: %v", err)
		}
		ids = append(ids, inv.ID)
	}

	publisher := &recordingPublisher{}
	docs := sri_document.New(db, zap.NewNop(), nil, publisher, sri_document.Documents{Files: tenantfiles.Memory()})
	return NewInvoiceHandler(db, zap.NewNop(), docs), publisher, tenant.ID, ids
}

func assertSignatureExpired(t *testing.T, resp envelope.Response) {
	t.Helper()
	if resp.Code != http.StatusBadRequest || resp.Message != "billing.sri.error.signature_expired" {
		t.Fatalf("code=%d message=%q, want 400 billing.sri.error.signature_expired", resp.Code, resp.Message)
	}
	if appErr, _ := resp.Data.(core_errors.AppError); appErr.ErrorCode != core_errors.ErrBillingSignatureExpired.ErrorCode {
		t.Fatalf("data = %#v, want %s", resp.Data, core_errors.ErrBillingSignatureExpired.ErrorCode)
	}
}

func TestSRIInvoiceProcessing_ExpiredSignatureIsRefused(t *testing.T) {
	h, publisher, tenantID, ids := expiredSignatureSetup(t, billing_models.InvoiceStatusFailed)

	c, _ := testutils.NewGinContext(tenantID, 1)
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	c.Params = gin.Params{{Key: "id", Value: fmt.Sprint(ids[0])}}

	assertSignatureExpired(t, h.SRIInvoiceProcessing(c))
	if publisher.published != 0 {
		t.Fatalf("an invoice was queued with an expired signature")
	}
}

func TestMultipleSRIInvoiceProcessing_ExpiredSignatureOnlyQueuesReceivedInvoices(t *testing.T) {
	h, publisher, tenantID, ids := expiredSignatureSetup(t, billing_models.InvoiceStatusDraft, billing_models.InvoiceStatusValidated)

	body, _ := json.Marshal(map[string]any{"id_list": ids})
	c, _ := testutils.NewGinContext(tenantID, 1)
	c.Request = httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")

	// The received invoice is queued (authorization query, no signing): a
	// partial success naming why the draft was not sent.
	resp := h.MultipleSRIInvoiceProcessing(c)
	if resp.Code != http.StatusOK || resp.Message != "billing.invoices.processing.partial" {
		t.Fatalf("code=%d message=%q, want 200 billing.invoices.processing.partial", resp.Code, resp.Message)
	}
	result := resp.Data.(billing_dto.BatchQueueResult)
	if result.Queued != 1 || result.Failed != 1 || result.Results[0].Message != "billing.sri.error.signature_expired" ||
		result.Results[0].ErrorCode != core_errors.ErrBillingSignatureExpired.ErrorCode || result.Results[1].Status != billing_dto.BatchQueued {
		t.Fatalf("result = %+v", result)
	}
	if publisher.published != 1 {
		t.Fatalf("published = %d, want only the received invoice queued", publisher.published)
	}

	// With only the draft, nothing is queued: the tenant-wide cause.
	body, _ = json.Marshal(map[string]any{"id_list": ids[:1]})
	c, _ = testutils.NewGinContext(tenantID, 1)
	c.Request = httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	assertSignatureExpired(t, h.MultipleSRIInvoiceProcessing(c))
}

func TestSRIInvoiceProcessing_MissingAddressIsRefused(t *testing.T) {
	h, publisher, tenantID, ids := expiredSignatureSetup(t, billing_models.InvoiceStatusDraft)
	if err := h.db.Model(&tenant_models.Tenant{}).Where("id = ?", tenantID).
		Updates(map[string]any{"address": "  ", "sri_cert_expiration": nil}).Error; err != nil {
		t.Fatalf("update tenant: %v", err)
	}

	c, _ := testutils.NewGinContext(tenantID, 1)
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	c.Params = gin.Params{{Key: "id", Value: fmt.Sprint(ids[0])}}

	resp := h.SRIInvoiceProcessing(c)
	assertMissingAddress(t, resp)
	if publisher.published != 0 {
		t.Fatalf("an invoice was queued without an address")
	}
}

func TestMultipleSRIInvoiceProcessing_MissingAddressIsRefused(t *testing.T) {
	h, publisher, tenantID, ids := expiredSignatureSetup(t, billing_models.InvoiceStatusDraft)
	if err := h.db.Model(&tenant_models.Tenant{}).Where("id = ?", tenantID).
		Updates(map[string]any{"address": "", "sri_cert_expiration": nil}).Error; err != nil {
		t.Fatalf("update tenant: %v", err)
	}

	body, _ := json.Marshal(map[string]any{"id_list": ids})
	c, _ := testutils.NewGinContext(tenantID, 1)
	c.Request = httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")

	assertMissingAddress(t, h.MultipleSRIInvoiceProcessing(c))
	if publisher.published != 0 {
		t.Fatalf("published = %d, want nothing queued", publisher.published)
	}
}

func assertMissingAddress(t *testing.T, resp envelope.Response) {
	t.Helper()
	if resp.Code != http.StatusBadRequest || resp.Message != "billing.sri.error.missing_address" {
		t.Fatalf("code=%d message=%q, want 400 billing.sri.error.missing_address", resp.Code, resp.Message)
	}
	if appErr, _ := resp.Data.(core_errors.AppError); appErr.ErrorCode != core_errors.ErrBillingMissingAddress.ErrorCode {
		t.Fatalf("data = %#v, want %s", resp.Data, core_errors.ErrBillingMissingAddress.ErrorCode)
	}
}

// postBatch runs a */sri/process-batch handler with id_list ids.
func postBatch(t *testing.T, tenantID uint, ids []uint, handle func(*gin.Context) envelope.Response) envelope.Response {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"id_list": ids})
	c, _ := testutils.NewGinContext(tenantID, 1)
	c.Request = httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	return handle(c)
}

// Credit and debit notes are sent in batch with the invoices' contract: the
// draft is queued (and goes pending), another tenant's note and a missing id
// are reported per document, and the answer is a partial success.
func TestNoteBatches_PartialResult(t *testing.T) {
	db := testutils.SetupTestDB(t, &tenant_models.Tenant{}, &billing_models.Invoice{},
		&billing_models.CreditNote{}, &billing_models.CreditNoteItem{}, &billing_models.DebitNote{}, &billing_models.DebitNoteMotive{})
	now := time.Now().UnixNano()
	tenant := tenant_models.Tenant{Name: "Clinic", Slug: fmt.Sprintf("nb-%d", now), DisplayToken: fmt.Sprintf("tok-nb-%d", now), SriP12Path: "signature.p12", SriPassword: "secret", Address: "Av. Amazonas 100"}
	other := tenant_models.Tenant{Name: "Other", Slug: fmt.Sprintf("nb-o-%d", now), DisplayToken: fmt.Sprintf("tok-nb-o-%d", now), Address: "Calle 2"}
	for _, tn := range []*tenant_models.Tenant{&tenant, &other} {
		if err := db.Create(tn).Error; err != nil {
			t.Fatal(err)
		}
	}
	publisher := &recordingPublisher{}
	docs := sri_document.New(db, zap.NewNop(), nil, publisher, sri_document.Documents{Files: tenantfiles.Memory()})

	t.Run("credit notes", func(t *testing.T) {
		mine := billing_models.CreditNote{TenantID: tenant.ID, Sequential: "000000001", EstablishmentCode: "001", EmissionPointCode: "001"}
		theirs := billing_models.CreditNote{TenantID: other.ID, Sequential: "000000001", EstablishmentCode: "001", EmissionPointCode: "001"}
		for _, n := range []*billing_models.CreditNote{&mine, &theirs} {
			if err := db.Create(n).Error; err != nil {
				t.Fatal(err)
			}
		}
		if mine.Status != billing_models.InvoiceStatusDraft {
			t.Fatalf("column default = %q, want draft", mine.Status)
		}
		before := publisher.published
		resp := postBatch(t, tenant.ID, []uint{mine.ID, theirs.ID, 999999}, NewCreditNoteHandler(db, zap.NewNop(), docs).MultipleSRICreditNoteProcessing)
		assertPartialBatch(t, resp, mine.ID)
		var stored billing_models.CreditNote
		db.First(&stored, mine.ID)
		if stored.Status != billing_models.InvoiceStatusPending || publisher.published != before+1 {
			t.Errorf("status = %q, published %d, want pending and one publication", stored.Status, publisher.published-before)
		}
	})

	t.Run("debit notes", func(t *testing.T) {
		mine := billing_models.DebitNote{TenantID: tenant.ID, Sequential: "000000001", EstablishmentCode: "001", EmissionPointCode: "001"}
		theirs := billing_models.DebitNote{TenantID: other.ID, Sequential: "000000001", EstablishmentCode: "001", EmissionPointCode: "001"}
		for _, n := range []*billing_models.DebitNote{&mine, &theirs} {
			if err := db.Create(n).Error; err != nil {
				t.Fatal(err)
			}
		}
		if mine.Status != billing_models.InvoiceStatusDraft {
			t.Fatalf("column default = %q, want draft", mine.Status)
		}
		before := publisher.published
		resp := postBatch(t, tenant.ID, []uint{mine.ID, theirs.ID, 999999}, NewDebitNoteHandler(db, zap.NewNop(), docs).MultipleSRIDebitNoteProcessing)
		assertPartialBatch(t, resp, mine.ID)
		var stored billing_models.DebitNote
		db.First(&stored, mine.ID)
		if stored.Status != billing_models.InvoiceStatusPending || publisher.published != before+1 {
			t.Errorf("status = %q, published %d, want pending and one publication", stored.Status, publisher.published-before)
		}
	})

	t.Run("none queued", func(t *testing.T) {
		resp := postBatch(t, tenant.ID, []uint{999999}, NewDebitNoteHandler(db, zap.NewNop(), docs).MultipleSRIDebitNoteProcessing)
		wantAppError(t, resp, http.StatusConflict, "billing.invoices.processing.none_queued", core_errors.ErrBillingNothingQueued)
		resp = postBatch(t, tenant.ID, nil, NewCreditNoteHandler(db, zap.NewNop(), docs).MultipleSRICreditNoteProcessing)
		wantAppError(t, resp, http.StatusBadRequest, "billing.invoice.error.invalid_payload", core_errors.ErrBillingInvalidRequest)
	})
}

func assertPartialBatch(t *testing.T, resp envelope.Response, queuedID uint) {
	t.Helper()
	if resp.Code != http.StatusOK || resp.Message != "billing.invoices.processing.partial" {
		t.Fatalf("code=%d message=%q, want 200 billing.invoices.processing.partial", resp.Code, resp.Message)
	}
	result := resp.Data.(billing_dto.BatchQueueResult)
	if result.Queued != 1 || result.Failed != 2 || len(result.Results) != 3 {
		t.Fatalf("result = %+v, want 1 queued / 2 failed", result)
	}
	if r := result.Results[0]; r.ID != uint64(queuedID) || r.Status != billing_dto.BatchQueued {
		t.Errorf("results[0] = %+v, want queued", r)
	}
	for _, r := range result.Results[1:] {
		if r.Status != billing_dto.BatchError || r.Message != "billing.invoice.error.not_found" || r.ErrorCode != core_errors.ErrBillingInvoiceNotFound.ErrorCode {
			t.Errorf("result = %+v, want error not_found", r)
		}
	}
}
