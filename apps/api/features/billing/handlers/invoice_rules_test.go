package billing_handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"pengi-med-saas/core/envelope"
	core_errors "pengi-med-saas/core/errors"
	billing_dto "pengi-med-saas/features/billing/dto"
	billing_models "pengi-med-saas/features/billing/models"
	cash_models "pengi-med-saas/features/cash/models"
	clinical_models "pengi-med-saas/features/clinical/models"
	tenant_models "pengi-med-saas/features/tenants/models"
	"pengi-med-saas/testutils"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// invoiceRulesDB is a tenant (with the given SRI codes, "" = column default)
// and one IVA 0 % catalog item.
func invoiceRulesDB(t *testing.T, establishment, emissionPoint string) (*gorm.DB, tenant_models.Tenant, billing_models.CatalogItem) {
	t.Helper()
	db := testutils.SetupTestDB(t, &tenant_models.Tenant{}, &clinical_models.Patient{}, &billing_models.Invoice{},
		&billing_models.InvoiceItem{}, &billing_models.InvoiceCounter{}, &billing_models.CatalogItem{}, &cash_models.Payment{})
	now := time.Now().UnixNano()
	tenant := tenant_models.Tenant{Name: "Rules", Slug: fmt.Sprintf("inv-rules-%d", now), DisplayToken: fmt.Sprintf("tok-inv-rules-%d", now),
		SriEstablishmentCode: establishment, SriEmissionPoint: emissionPoint}
	if err := db.Create(&tenant).Error; err != nil {
		t.Fatal(err)
	}
	product := billing_models.CatalogItem{TenantID: tenant.ID, Name: "Consulta", SKU: fmt.Sprintf("R-%d", now), UnitPrice: 20, TaxCode: "2", TaxPercentageCode: "0"}
	if err := db.Create(&product).Error; err != nil {
		t.Fatal(err)
	}
	return db, tenant, product
}

func postInvoiceCodes(t *testing.T, db *gorm.DB, tenantID, productID uint, establishment, emissionPoint string) envelope.Response {
	t.Helper()
	body, _ := json.Marshal(billing_dto.CreateInvoiceDTO{
		PaymentMethod: "01", TimeUnit: "dias", EstablishmentCode: establishment, EmissionPointCode: emissionPoint,
		Items: []billing_dto.CreateInvoiceItem{{ProductID: productID, Quantity: 1}},
	})
	c, _ := testutils.NewGinContext(tenantID, 1)
	c.Request = httptest.NewRequest(http.MethodPost, "/invoices", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	return NewInvoiceHandler(db, zap.NewNop(), nil).CreateInvoice(c)
}

func TestCreateInvoice_EmissionCodesFromTenant(t *testing.T) {
	cases := []struct {
		name                     string
		tenantEstab, tenantPoint string
		sentEstab, sentPoint     string
		wantEstab, wantPoint     string
	}{
		{"tenant default 001-001", "", "", "", "", "001", "001"},
		{"tenant configured", "002", "005", "", "", "002", "005"},
		{"request wins", "002", "005", "003", "004", "003", "004"},
		{"only one sent", "002", "005", "", "009", "002", "009"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, tenant, product := invoiceRulesDB(t, tc.tenantEstab, tc.tenantPoint)
			resp := postInvoiceCodes(t, db, tenant.ID, product.ID, tc.sentEstab, tc.sentPoint)
			if resp.Code != http.StatusOK {
				t.Fatalf("code = %d %s", resp.Code, resp.Message)
			}
			inv := resp.Data.(*billing_models.Invoice)
			if inv.EstablishmentCode != tc.wantEstab || inv.EmissionPointCode != tc.wantPoint {
				t.Errorf("codes = %s-%s, want %s-%s", inv.EstablishmentCode, inv.EmissionPointCode, tc.wantEstab, tc.wantPoint)
			}
		})
	}
}

func TestCreateInvoice_InvalidEmissionCodesAreRefused(t *testing.T) {
	for _, codes := range [][2]string{{"000", "001"}, {"001", "000"}, {"1", "001"}, {"001", "0001"}, {"abc", "001"}} {
		db, tenant, product := invoiceRulesDB(t, "", "")
		resp := postInvoiceCodes(t, db, tenant.ID, product.ID, codes[0], codes[1])
		wantAppError(t, resp, http.StatusBadRequest, "billing.invoice.error.invalid_emission_codes", core_errors.ErrBillingInvalidEmissionCodes)
	}
}

func deleteInvoice(t *testing.T, db *gorm.DB, tenantID, id uint) envelope.Response {
	t.Helper()
	c, _ := testutils.NewGinContext(tenantID, 1)
	c.Request = httptest.NewRequest(http.MethodDelete, "/", nil)
	c.Params = gin.Params{{Key: "id", Value: fmt.Sprint(id)}}
	return NewInvoiceHandler(db, zap.NewNop(), nil).DeleteInvoiceByID(c)
}

func TestDeleteInvoice_OnlyDraftsWithoutPayments(t *testing.T) {
	db, tenant, _ := invoiceRulesDB(t, "", "")
	mk := func(seq, status string) billing_models.Invoice {
		inv := billing_models.Invoice{TenantID: tenant.ID, Sequential: seq, Status: status, Total: 20}
		if err := db.Create(&inv).Error; err != nil {
			t.Fatal(err)
		}
		return inv
	}
	pay := func(inv billing_models.Invoice, status string) {
		p := cash_models.Payment{TenantID: tenant.ID, InvoiceID: inv.ID, CashSessionID: 1, Method: "cash", Amount: 20, Status: status}
		if err := db.Create(&p).Error; err != nil {
			t.Fatal(err)
		}
	}

	for _, status := range []string{billing_models.InvoiceStatusAuthorized, billing_models.InvoiceStatusValidated, billing_models.InvoiceStatusPending, billing_models.InvoiceStatusRejected, billing_models.InvoiceStatusFailed} {
		inv := mk("S-"+status, status)
		wantAppError(t, deleteInvoice(t, db, tenant.ID, inv.ID), http.StatusConflict, "billing.invoice.error.delete_not_draft", core_errors.ErrBillingInvoiceNotDraft)
	}

	charged := mk("000000101", billing_models.InvoiceStatusDraft)
	pay(charged, cash_models.PaymentValid)
	wantAppError(t, deleteInvoice(t, db, tenant.ID, charged.ID), http.StatusConflict, "billing.invoice.error.delete_has_payments", core_errors.ErrBillingInvoiceHasPayments)

	voided := mk("000000102", billing_models.InvoiceStatusDraft)
	pay(voided, cash_models.PaymentVoided)
	if resp := deleteInvoice(t, db, tenant.ID, voided.ID); resp.Code != http.StatusOK {
		t.Errorf("draft with a voided payment = %d %s, want 200", resp.Code, resp.Message)
	}
	draft := mk("000000103", billing_models.InvoiceStatusDraft)
	if resp := deleteInvoice(t, db, tenant.ID, draft.ID); resp.Code != http.StatusOK {
		t.Errorf("draft = %d %s, want 200", resp.Code, resp.Message)
	}
	var left int64
	db.Model(&billing_models.Invoice{}).Where("id IN ?", []uint{charged.ID, voided.ID, draft.ID}).Count(&left)
	if left != 1 {
		t.Errorf("invoices left = %d, want only the charged one", left)
	}
}

// The credit/debit note pickers ask for authorized invoices, searching the
// buyer on the server, page by page.
func TestGetAllInvoices_SearchesBuyerAndFiltersStatus(t *testing.T) {
	db, tenant, _ := invoiceRulesDB(t, "", "")
	for i, inv := range []billing_models.Invoice{
		{Status: billing_models.InvoiceStatusAuthorized, BuyerSnapshot: billing_models.BuyerSnapshot{BuyerName: "María Pérez", BuyerIdentification: "1710034065"}},
		{Status: billing_models.InvoiceStatusAuthorized, BuyerSnapshot: billing_models.BuyerSnapshot{BuyerName: "MARIA Lopez", BuyerIdentification: "0912345678"}},
		{Status: billing_models.InvoiceStatusDraft, BuyerSnapshot: billing_models.BuyerSnapshot{BuyerName: "María Draft", BuyerIdentification: "1700000001"}},
		{Status: billing_models.InvoiceStatusAuthorized, BuyerSnapshot: billing_models.BuyerSnapshot{BuyerName: "Juan", BuyerIdentification: "1790000000001"}},
	} {
		inv.TenantID, inv.Sequential = tenant.ID, fmt.Sprintf("%09d", i+1)
		if err := db.Create(&inv).Error; err != nil {
			t.Fatal(err)
		}
	}
	list := func(query string) envelope.PagedData {
		t.Helper()
		c, _ := testutils.NewGinContext(tenant.ID, 1)
		c.Request = httptest.NewRequest(http.MethodGet, "/invoices?"+query, nil)
		resp := NewInvoiceHandler(db, zap.NewNop(), nil).GetAllInvoices(c)
		if resp.Code != http.StatusOK {
			t.Fatalf("%s = %d %s", query, resp.Code, resp.Message)
		}
		return resp.Data.(envelope.PagedData)
	}
	if got := list("status=authorized&search=maria"); got.Total != 1 {
		t.Errorf("authorized maria = %d, want 1 (accents are not folded)", got.Total)
	}
	if got := list("status=authorized&search=MARÍA"); got.Total != 1 {
		t.Errorf("authorized MARÍA = %d, want 1", got.Total)
	}
	if got := list("status=authorized&search=1790000000001"); got.Total != 1 {
		t.Errorf("by RUC = %d, want 1", got.Total)
	}
	if got := list("search=000000002"); got.Total != 1 {
		t.Errorf("by sequential = %d, want 1", got.Total)
	}
	if got := list("status=authorized&limit=2&page=2"); got.Total != 3 || got.TotalPages != 2 || len(got.Items.([]billing_models.Invoice)) != 1 {
		t.Errorf("page 2 = total %d pages %d items %d, want 3/2/1", got.Total, got.TotalPages, len(got.Items.([]billing_models.Invoice)))
	}
}

func batchSend(t *testing.T, h *InvoiceHandler, tenantID uint, ids []uint) envelope.Response {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"id_list": ids})
	c, _ := testutils.NewGinContext(tenantID, 1)
	c.Request = httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	return h.MultipleSRIInvoiceProcessing(c)
}

// A valid signature: drafts are queued, the authorized and unknown ones come
// back with their reason, and the request is a partial success.
func TestMultipleSRIInvoiceProcessing_ReportsEachInvoice(t *testing.T) {
	h, publisher, tenantID, ids := expiredSignatureSetup(t, billing_models.InvoiceStatusDraft, billing_models.InvoiceStatusAuthorized)
	if err := h.db.Model(&tenant_models.Tenant{}).Where("id = ?", tenantID).Update("sri_cert_expiration", nil).Error; err != nil {
		t.Fatal(err)
	}
	missing := ids[1] + 1000

	resp := batchSend(t, h, tenantID, append(ids, missing))
	if resp.Code != http.StatusOK || resp.Message != "billing.invoices.processing.partial" {
		t.Fatalf("code=%d message=%q, want 200 partial", resp.Code, resp.Message)
	}
	got := resp.Data.(billing_dto.BatchQueueResult)
	want := []billing_dto.BatchQueueItem{
		{ID: uint64(ids[0]), Status: billing_dto.BatchQueued},
		{ID: uint64(ids[1]), Status: billing_dto.BatchError, Message: "billing.invoice.error.already_authorized", ErrorCode: core_errors.ErrBillingAlreadyAuthorized.ErrorCode},
		{ID: uint64(missing), Status: billing_dto.BatchError, Message: "billing.invoice.error.not_found", ErrorCode: core_errors.ErrBillingInvoiceNotFound.ErrorCode},
	}
	if got.Queued != 1 || got.Failed != 2 || len(got.Results) != len(want) {
		t.Fatalf("result = %+v", got)
	}
	for i := range want {
		if got.Results[i] != want[i] {
			t.Errorf("result %d = %+v, want %+v", i, got.Results[i], want[i])
		}
	}
	if publisher.published != 1 {
		t.Errorf("published = %d, want 1", publisher.published)
	}

	// All queued: the plain "queued" message.
	if err := h.db.Model(&billing_models.Invoice{}).Where("id = ?", ids[0]).Update("status", billing_models.InvoiceStatusDraft).Error; err != nil {
		t.Fatal(err)
	}
	if resp := batchSend(t, h, tenantID, ids[:1]); resp.Code != http.StatusOK || resp.Message != "billing.invoices.processing.queued" {
		t.Errorf("all queued = %d %q", resp.Code, resp.Message)
	}

	// Nothing queued, no tenant-wide cause, one not found: an error, not a
	// success toast.
	none := batchSend(t, h, tenantID, []uint{ids[1], missing})
	wantAppError(t, none, http.StatusConflict, "billing.invoices.processing.none_queued", core_errors.ErrBillingNothingQueued)

	// Nothing queued because every one is already authorized: nothing to fix,
	// a 200 with each one reported (E-BILL-037), nothing published.
	before := publisher.published
	authorized := batchSend(t, h, tenantID, []uint{ids[1], ids[1]})
	if authorized.Code != http.StatusOK || authorized.Message != "billing.invoices.processing.all_authorized" {
		t.Fatalf("all authorized = %d %q, want 200 all_authorized", authorized.Code, authorized.Message)
	}
	result := authorized.Data.(billing_dto.BatchQueueResult)
	if result.Queued != 0 || result.Failed != 2 || len(result.Results) != 2 {
		t.Fatalf("all authorized result = %+v", result)
	}
	for _, r := range result.Results {
		if r.Status != billing_dto.BatchError || r.ErrorCode != core_errors.ErrBillingAlreadyAuthorized.ErrorCode {
			t.Errorf("result = %+v, want error E-BILL-037", r)
		}
	}
	if publisher.published != before {
		t.Errorf("published %d, want none", publisher.published-before)
	}
}
