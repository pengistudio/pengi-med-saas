package tenant_handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"pengi-med-saas/core/envelope"
	core_errors "pengi-med-saas/core/errors"
	"pengi-med-saas/core/tenantfiles"
	tenant_dto "pengi-med-saas/features/tenants/dto"
	tenant_models "pengi-med-saas/features/tenants/models"
	"pengi-med-saas/testutils"

	"go.uber.org/zap"
)

// newContactFixture has two clinics, both with contact data already saved.
func newContactFixture(t *testing.T) (h *TenantHandler, own, other tenant_models.Tenant) {
	t.Helper()
	db := testutils.SetupTestDB(t, &tenant_models.Tenant{})
	h = NewTenantHandler(db, zap.NewNop(), tenantfiles.Disk(t.TempDir()))
	now := time.Now().UnixNano()
	for i, tenant := range []*tenant_models.Tenant{&own, &other} {
		*tenant = tenant_models.Tenant{Name: "Clinic", Slug: fmt.Sprintf("contact-%d-%d", i, now), DisplayToken: fmt.Sprintf("tok-contact-%d-%d", i, now),
			TradeName: "Nombre", TaxID: "RUC", Address: fmt.Sprintf("Matriz %d", i), OfficeAddress: fmt.Sprintf("Consultorio %d", i),
			City: fmt.Sprintf("Ciudad %d", i), ContactPhone: fmt.Sprintf("0%d", i), ContactEmail: fmt.Sprintf("c%d@clinic.ec", i)}
		if err := db.Create(tenant).Error; err != nil {
			t.Fatalf("create tenant: %v", err)
		}
	}
	return h, own, other
}

func putContact(t *testing.T, h *TenantHandler, tenantID uint, body string) envelope.Response {
	t.Helper()
	c, _ := testutils.NewGinContext(tenantID, 1)
	c.Request = httptest.NewRequest(http.MethodPut, "/tenants/contact", bytes.NewBufferString(body))
	c.Request.Header.Set("Content-Type", "application/json")
	return h.UpdateContact(c)
}

func getContact(t *testing.T, h *TenantHandler, tenantID uint) tenant_dto.ContactDTO {
	t.Helper()
	c, _ := testutils.NewGinContext(tenantID, 1)
	c.Request = httptest.NewRequest(http.MethodGet, "/tenants/contact", nil)
	resp := h.GetContact(c)
	if resp.Code != http.StatusOK {
		t.Fatalf("GetContact = %d %+v", resp.Code, resp.Data)
	}
	return resp.Data.(tenant_dto.ContactDTO)
}

func contactBody(address, city, phone, email string) string {
	raw, _ := json.Marshal(map[string]string{"office_address": address, "city": city, "contact_phone": phone, "contact_email": email})
	return string(raw)
}

func TestUpdateContact_TrimsAndTouchesOnlyItsColumnsAndTenant(t *testing.T) {
	h, own, other := newContactFixture(t)

	resp := putContact(t, h, own.ID, contactBody("  Av. Quito 123 ", " Guayaquil", "04 222 ", " hola@clinica.ec "))
	want := tenant_dto.ContactDTO{OfficeAddress: "Av. Quito 123", City: "Guayaquil", ContactPhone: "04 222", ContactEmail: "hola@clinica.ec", RegisteredAddress: "Matriz 0"}
	if resp.Code != http.StatusOK || resp.Data != want {
		t.Fatalf("UpdateContact = %d %+v, want %+v", resp.Code, resp.Data, want)
	}
	if got := getContact(t, h, own.ID); got != want {
		t.Fatalf("GetContact = %+v, want %+v", got, want)
	}

	var stored tenant_models.Tenant
	if err := h.db.First(&stored, own.ID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.Address != own.Address || stored.TradeName != own.TradeName || stored.TaxID != own.TaxID || stored.Slug != own.Slug {
		t.Fatalf("UpdateContact changed other columns: %+v", stored)
	}

	wantOther := tenant_dto.ContactDTO{OfficeAddress: other.OfficeAddress, City: other.City, ContactPhone: other.ContactPhone, ContactEmail: other.ContactEmail, RegisteredAddress: other.Address}
	if got := getContact(t, h, other.ID); got != wantOther {
		t.Fatalf("the other clinic's data = %+v, want %+v", got, wantOther)
	}
}

func TestUpdateContact_EveryFieldCanBeCleared(t *testing.T) {
	h, own, _ := newContactFixture(t)
	if resp := putContact(t, h, own.ID, contactBody("", "", "", "  ")); resp.Code != http.StatusOK {
		t.Fatalf("clear = %d %+v", resp.Code, resp.Data)
	}
	if got := getContact(t, h, own.ID); got != (tenant_dto.ContactDTO{RegisteredAddress: "Matriz 0"}) {
		t.Fatalf("after clearing = %+v", got)
	}
}

func TestUpdateContact_RejectsInvalidDataWithoutSaving(t *testing.T) {
	h, own, _ := newContactFixture(t)
	before := getContact(t, h, own.ID)
	cases := map[string]struct{ body, message string }{
		"not json":            {"x", "error.invalid_request"},
		"missing field":       {`{"city":"Quito"}`, "error.invalid_request"},
		"email without @":     {contactBody("", "", "", "clinica.ec"), "tenant.contact.email.invalid"},
		"email with a name":   {contactBody("", "", "", "Ana <ana@clinica.ec>"), "tenant.contact.email.invalid"},
		"two emails":          {contactBody("", "", "", "a@b.ec, c@d.ec"), "tenant.contact.email.invalid"},
		"address over limit":  {contactBody(strings.Repeat("ñ", 301), "", "", ""), "tenant.contact.too_long"},
		"city over the limit": {contactBody("", strings.Repeat("a", 101), "", ""), "tenant.contact.too_long"},
		"phone over limit":    {contactBody("", "", strings.Repeat("1", 51), ""), "tenant.contact.too_long"},
		"email over limit":    {contactBody("", "", "", strings.Repeat("a", 250)+"@b.ec"), "tenant.contact.too_long"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			resp := putContact(t, h, own.ID, tc.body)
			appErr, _ := resp.Data.(core_errors.AppError)
			if resp.Code != http.StatusBadRequest || resp.Message != tc.message || appErr.ErrorCode != core_errors.ErrInvalidRequest.ErrorCode {
				t.Fatalf("got %d %q %+v, want 400 %q", resp.Code, resp.Message, resp.Data, tc.message)
			}
			if got := getContact(t, h, own.ID); got != before {
				t.Fatalf("saved anyway: %+v", got)
			}
		})
	}
	// Limits count characters, not bytes.
	if resp := putContact(t, h, own.ID, contactBody(strings.Repeat("ñ", 300), "", "", "")); resp.Code != http.StatusOK {
		t.Fatalf("300 characters = %d %+v", resp.Code, resp.Data)
	}
}

func TestTenant_PrintedAddress(t *testing.T) {
	for _, tc := range []struct{ office, registered, want string }{
		{"Consultorio", "Matriz", "Consultorio"}, {"  ", " Matriz ", "Matriz"}, {"", "", ""},
	} {
		if got := (tenant_models.Tenant{OfficeAddress: tc.office, Address: tc.registered}).PrintedAddress(); got != tc.want {
			t.Errorf("PrintedAddress(%q, %q) = %q, want %q", tc.office, tc.registered, got, tc.want)
		}
	}
}
