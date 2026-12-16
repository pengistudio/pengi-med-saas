package billing_handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"pengi-med-saas/core/envelope"
	core_errors "pengi-med-saas/core/errors"
	billing_dto "pengi-med-saas/features/billing/dto"
	billing_models "pengi-med-saas/features/billing/models"
	tenant_models "pengi-med-saas/features/tenants/models"
	"pengi-med-saas/testutils"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func getInvoiceDetail(t *testing.T, db *gorm.DB, tenantID, invoiceID uint) envelope.Response {
	t.Helper()
	c, _ := testutils.NewGinContext(tenantID, 1)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	c.Params = gin.Params{{Key: "id", Value: fmt.Sprint(invoiceID)}}
	return NewInvoiceHandler(db, zap.NewNop(), nil).GetInvoiceByID(c)
}

// addCreditNote stores a credit note of quantity units of productID worth
// subtotal before IVA 12 %, in status.
func addCreditNote(t *testing.T, db *gorm.DB, tenantID, invoiceID, productID uint, quantity, subtotal float64, status string) *billing_models.CreditNote {
	t.Helper()
	total := subtotal * 1.12
	note := &billing_models.CreditNote{
		TenantID: tenantID, InvoiceID: invoiceID, Status: status, Subtotal: subtotal, Total: total,
		Sequential: fmt.Sprintf("%09d", time.Now().UnixNano()%1e9), EstablishmentCode: "001", EmissionPointCode: "001",
		Items: []billing_models.CreditNoteItem{{ProductID: productID, Quantity: quantity, Subtotal: subtotal, Total: total}},
	}
	if err := db.Create(note).Error; err != nil {
		t.Fatalf("create credit note: %v", err)
	}
	return note
}

func invoiceDetail(t *testing.T, resp envelope.Response) billing_dto.InvoiceDetail {
	t.Helper()
	if resp.Code != http.StatusOK {
		t.Fatalf("code = %d %s, want 200", resp.Code, resp.Message)
	}
	return resp.Data.(billing_dto.InvoiceDetail)
}

func TestGetInvoiceByID_WithoutCreditNotes(t *testing.T) {
	db, tenant, product, invoice := setupCreditNoteTestData(t)

	detail := invoiceDetail(t, getInvoiceDetail(t, db, tenant.ID, invoice.ID))
	if detail.ID != invoice.ID || detail.Patient == nil || len(detail.Items) != 1 {
		t.Fatalf("detail = %+v, want the invoice with its patient and line", detail)
	}
	item := detail.Items[0]
	if item.ProductID != product.ID || item.CreditedQuantity != 0 || item.RemainingQuantity != 2 {
		t.Errorf("item = %+v, want 0 credited / 2 remaining", item)
	}
	if detail.CreditedTotal != 0 || detail.CreditedSubtotal != 0 || detail.RemainingSubtotal != 100 {
		t.Errorf("amounts = %+v, want 0 / 0 / 100", detail)
	}

	// The JSON the web reads: the invoice fields, items with the line and its
	// credit state (the outer items shadows the invoice's), the two totals.
	raw, _ := json.Marshal(detail)
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	items, _ := body["items"].([]any)
	if len(items) != 1 || body["sequential"] != "000000001" || body["credited_total"] != 0.0 || body["credited_subtotal"] != 0.0 || body["remaining_subtotal"] != 100.0 {
		t.Fatalf("json = %s", raw)
	}
	line := items[0].(map[string]any)
	for _, key := range []string{"product_id", "quantity", "unit_price", "credited_quantity", "remaining_quantity"} {
		if _, ok := line[key]; !ok {
			t.Errorf("items[0] has no %q: %s", key, raw)
		}
	}
}

// Another tenant's invoice does not exist here.
func TestGetInvoiceByID_OtherTenantIsNotFound(t *testing.T) {
	db, _, _, invoice := setupCreditNoteTestData(t)
	other := tenant_models.Tenant{Name: "Other", Slug: fmt.Sprintf("cn-o-%d", time.Now().UnixNano()), DisplayToken: fmt.Sprintf("tok-cn-o-%d", time.Now().UnixNano())}
	if err := db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	wantAppError(t, getInvoiceDetail(t, db, other.ID, invoice.ID), http.StatusNotFound, "billing.invoice.error.not_found", core_errors.ErrBillingInvoiceNotFound)
}

func TestGetInvoiceByID_InvalidID(t *testing.T) {
	db, tenant, _, _ := setupCreditNoteTestData(t)
	c, _ := testutils.NewGinContext(tenant.ID, 1)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	c.Params = gin.Params{{Key: "id", Value: "abc"}}
	resp := NewInvoiceHandler(db, zap.NewNop(), nil).GetInvoiceByID(c)
	wantAppError(t, resp, http.StatusBadRequest, "billing.invoice.error.invalid_id", core_errors.ErrBillingInvalidRequest)
}

// A partial credit note counts whatever its SRI status; a rejected one and a
// deleted one do not (the rule checkCreditLimits applies).
func TestGetInvoiceByID_CountsCreditNotesLikeTheLimits(t *testing.T) {
	db, tenant, product, invoice := setupCreditNoteTestData(t)
	addCreditNote(t, db, tenant.ID, invoice.ID, product.ID, 1, 50, billing_models.InvoiceStatusDraft)
	addCreditNote(t, db, tenant.ID, invoice.ID, product.ID, 1, 50, billing_models.InvoiceStatusRejected)
	deleted := addCreditNote(t, db, tenant.ID, invoice.ID, product.ID, 1, 50, billing_models.InvoiceStatusAuthorized)
	if err := db.Delete(deleted).Error; err != nil {
		t.Fatal(err)
	}

	detail := invoiceDetail(t, getInvoiceDetail(t, db, tenant.ID, invoice.ID))
	item := detail.Items[0]
	if item.CreditedQuantity != 1 || item.RemainingQuantity != 1 {
		t.Errorf("item = %v credited / %v remaining, want 1 / 1", item.CreditedQuantity, item.RemainingQuantity)
	}
	if detail.CreditedTotal != 56 || detail.CreditedSubtotal != 50 || detail.RemainingSubtotal != 50 {
		t.Errorf("amounts = %v / %v / %v, want 56 / 50 / 50", detail.CreditedTotal, detail.CreditedSubtotal, detail.RemainingSubtotal)
	}

	// What the detail says is left is what the create accepts: 1 more, not 2.
	two := billing_dto.CreateCreditNoteDTO{InvoiceID: invoice.ID, Reason: "Devolución", Items: []billing_dto.CreateInvoiceItem{{ProductID: product.ID, Quantity: 2}}}
	wantAppError(t, createCreditNote(t, db, tenant.ID, two), http.StatusConflict, "billing.credit_note.error.quantity_exceeded", core_errors.ErrBillingCreditNoteQuantityExceeded)
}

// One product on two lines: what it credited fills the lines in order, so
// the lines summed by product_id give the per-product rule.
func TestGetInvoiceByID_SpreadsProductCreditOverItsLines(t *testing.T) {
	db, tenant, product, _ := setupCreditNoteTestData(t)
	invoice := &billing_models.Invoice{
		TenantID: tenant.ID, Sequential: "000000002", EstablishmentCode: "001", EmissionPointCode: "001",
		Status: billing_models.InvoiceStatusAuthorized, Subtotal: 250, Total: 250,
		Items: []billing_models.InvoiceItem{
			{ProductID: product.ID, Description: "Consulta", Quantity: 2, UnitPrice: 50, Total: 100},
			{ProductID: product.ID, Description: "Consulta", Quantity: 3, UnitPrice: 50, Total: 150},
		},
	}
	if err := db.Create(invoice).Error; err != nil {
		t.Fatal(err)
	}
	addCreditNote(t, db, tenant.ID, invoice.ID, product.ID, 3, 150, billing_models.InvoiceStatusAuthorized)

	detail := invoiceDetail(t, getInvoiceDetail(t, db, tenant.ID, invoice.ID))
	if len(detail.Items) != 2 {
		t.Fatalf("items = %d, want 2", len(detail.Items))
	}
	first, second := detail.Items[0], detail.Items[1]
	if first.CreditedQuantity != 2 || first.RemainingQuantity != 0 || second.CreditedQuantity != 1 || second.RemainingQuantity != 2 {
		t.Errorf("lines = %v/%v and %v/%v, want 2/0 and 1/2", first.CreditedQuantity, first.RemainingQuantity, second.CreditedQuantity, second.RemainingQuantity)
	}
	if detail.CreditedSubtotal != 150 || detail.RemainingSubtotal != 100 {
		t.Errorf("amounts = %v / %v, want 150 / 100", detail.CreditedSubtotal, detail.RemainingSubtotal)
	}
}

// A credit or debit note is born a draft, like an invoice: nothing sends it
// until the user does.
func TestCreateCreditNote_IsBornDraft(t *testing.T) {
	db, tenant, product, invoice := setupCreditNoteTestData(t)
	resp := createCreditNote(t, db, tenant.ID, billing_dto.CreateCreditNoteDTO{
		InvoiceID: invoice.ID, Reason: "Devolución",
		Items: []billing_dto.CreateInvoiceItem{{ProductID: product.ID, Quantity: 1}},
	})
	if resp.Code != http.StatusOK {
		t.Fatalf("code = %d %s", resp.Code, resp.Message)
	}
	var stored billing_models.CreditNote
	if err := db.First(&stored, resp.Data.(*billing_models.CreditNote).ID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.Status != billing_models.InvoiceStatusDraft {
		t.Errorf("status = %q, want draft", stored.Status)
	}
}

// The number matches as printed (estab-pto-secuencial), whole or in part,
// besides the sequential alone; LIKE wildcards typed by the user are literal.
func TestGetAllInvoices_SearchByFullNumber(t *testing.T) {
	db, tenant, _, _ := setupCreditNoteTestData(t) // 001-001-000000001
	target := billing_models.Invoice{TenantID: tenant.ID, Sequential: "000000123", EstablishmentCode: "002", EmissionPointCode: "003"}
	if err := db.Create(&target).Error; err != nil {
		t.Fatal(err)
	}
	named := billing_models.Invoice{TenantID: tenant.ID, Sequential: "000000124", EstablishmentCode: "002", EmissionPointCode: "003",
		BuyerSnapshot: billing_models.BuyerSnapshot{BuyerName: `Seguros 100% Vida_Plus\Sur`}}
	if err := db.Create(&named).Error; err != nil {
		t.Fatal(err)
	}
	h := NewInvoiceHandler(db, zap.NewNop(), nil)
	for search, want := range map[string]int{
		// Wildcards are literal: alone they match no number or name but the
		// one that contains them.
		"%":                 1,
		"_":                 1,
		`\`:                 1,
		"100%":              1,
		"vida_plus":         1,
		"vida%plus":         0,
		"0%1":               0,
		"002-003-000000123": 1,
		"002-003-00000012":  2,
		"002-003-0000001":   2, // partial sequential
		"003-000000123":     1,
		"12":                2,
		"000000123":         1,
		"123":               1,
		"001-001-":          1,
		"002-001-000000123": 0,
		"00000":             3,
	} {
		c, _ := testutils.NewGinContext(tenant.ID, 1)
		c.Request = httptest.NewRequest(http.MethodGet, "/?search="+url.QueryEscape(search), nil)
		resp := h.GetAllInvoices(c)
		if resp.Code != http.StatusOK {
			t.Fatalf("search %q: code %d", search, resp.Code)
		}
		raw, _ := json.Marshal(resp.Data)
		var got struct {
			Items []map[string]any `json:"items"`
		}
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatalf("search %q: %v (%s)", search, err, raw)
		}
		if len(got.Items) != want {
			t.Errorf("search %q = %d invoices, want %d", search, len(got.Items), want)
		}
	}
}

// An Enqueue landing between the draft check and the delete (simulated by a
// callback that queues the invoice inside the same transaction, just before
// the DELETE): the conditional delete removes nothing and answers 409.
func TestDeleteInvoice_QueuedMeanwhileIsNotDeleted(t *testing.T) {
	db, tenant, _ := invoiceRulesDB(t, "", "")
	inv := billing_models.Invoice{TenantID: tenant.ID, Sequential: "000000201", Status: billing_models.InvoiceStatusDraft}
	if err := db.Create(&inv).Error; err != nil {
		t.Fatal(err)
	}
	var inTransaction bool
	if err := db.Callback().Delete().Before("gorm:delete").Register("test:enqueue_meanwhile", func(tx *gorm.DB) {
		_, inTransaction = tx.Statement.ConnPool.(gorm.TxCommitter)
		tx.Session(&gorm.Session{NewDB: true}).Exec("UPDATE invoices SET status = ? WHERE id = ?", billing_models.InvoiceStatusPending, inv.ID)
	}); err != nil {
		t.Fatal(err)
	}

	wantAppError(t, deleteInvoice(t, db, tenant.ID, inv.ID), http.StatusConflict, "billing.invoice.error.delete_not_draft", core_errors.ErrBillingInvoiceNotDraft)
	if !inTransaction {
		t.Error("the delete ran outside the transaction of the checks")
	}
	// Kept (the refused transaction rolls back, the simulated update too).
	var left int64
	db.Model(&billing_models.Invoice{}).Where("id = ?", inv.ID).Count(&left)
	if left != 1 {
		t.Error("the invoice queued meanwhile was deleted")
	}
}
