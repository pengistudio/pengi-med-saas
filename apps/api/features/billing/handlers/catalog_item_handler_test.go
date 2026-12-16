package billing_handlers

import (
	"bytes"
	"fmt"
	"net/http/httptest"
	"testing"
	"time"

	"pengi-med-saas/core/envelope"
	billing_models "pengi-med-saas/features/billing/models"
	tenant_models "pengi-med-saas/features/tenants/models"
	"pengi-med-saas/testutils"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func catalogFixture(t *testing.T) (*gorm.DB, uint) {
	t.Helper()
	db := testutils.SetupTestDB(t, &tenant_models.Tenant{}, &billing_models.CatalogItem{})
	now := time.Now().UnixNano() % 1000000
	tenant := &tenant_models.Tenant{Name: "Cat", Slug: fmt.Sprintf("cat-%d", now), DisplayToken: fmt.Sprintf("tok-cat-%d", now)}
	if err := db.Create(tenant).Error; err != nil {
		t.Fatalf("create tenant: %v", err)
	}
	return db, tenant.ID
}

func catalogRequest(db *gorm.DB, tenantID uint, method, body string, id uint) envelope.Response {
	c, _ := testutils.NewGinContext(tenantID, 1)
	c.Request = httptest.NewRequest(method, "/billing/catalog-items", bytes.NewReader([]byte(body)))
	c.Request.Header.Set("Content-Type", "application/json")
	handler := NewCatalogItemHandler(db, zap.NewNop())
	if method == "PUT" {
		c.Params = gin.Params{{Key: "id", Value: fmt.Sprint(id)}}
		return handler.UpdateCatalogItem(c)
	}
	return handler.CreateCatalogItem(c)
}

func storedCatalogItem(t *testing.T, db *gorm.DB, tenantID uint, sku string) billing_models.CatalogItem {
	t.Helper()
	var item billing_models.CatalogItem
	if err := db.Where("tenant_id = ? AND sku = ?", tenantID, sku).First(&item).Error; err != nil {
		t.Fatalf("load %s: %v", sku, err)
	}
	return item
}

func TestCatalogItem_TaxIsDerivedFromTabla17(t *testing.T) {
	db, tenantID := catalogFixture(t)

	// No tax at all: IVA 0%, the rate of health services.
	if r := catalogRequest(db, tenantID, "POST", `{"name":"Consulta","sku":"A","unit_price":30}`, 0); r.Code != 200 {
		t.Fatalf("create default: %d %q", r.Code, r.Message)
	}
	if item := storedCatalogItem(t, db, tenantID, "A"); item.TaxCode != "2" || item.TaxPercentageCode != "0" || item.Tax != 0 {
		t.Errorf("default tax = %q/%q/%v, want 2/0/0", item.TaxCode, item.TaxPercentageCode, item.Tax)
	}

	// The form's payload: an incoherent rate is replaced by the code's tarifa,
	// and ICE off ("3"/"3000") is cleared.
	body := `{"name":"Certificado","sku":"B","unit_price":10,"tax":0.12,"tax_code":"2","tax_percentage_code":"4","ice_tax_code":"3","ice_tax_percentage_code":"3000"}`
	if r := catalogRequest(db, tenantID, "POST", body, 0); r.Code != 200 {
		t.Fatalf("create 15%%: %d %q", r.Code, r.Message)
	}
	item := storedCatalogItem(t, db, tenantID, "B")
	if item.Tax != 0.15 || item.IceTaxCode != "" || item.IceTaxPercentageCode != "" {
		t.Errorf("15%% item = %+v", item)
	}

	// Update re-derives from the new code.
	if r := catalogRequest(db, tenantID, "PUT", `{"tax_percentage_code":"5"}`, item.ID); r.Code != 200 {
		t.Fatalf("update: %d %q", r.Code, r.Message)
	}
	if item := storedCatalogItem(t, db, tenantID, "B"); item.Tax != 0.05 || item.TaxPercentageCode != "5" {
		t.Errorf("updated tax = %q/%v, want 5/0.05", item.TaxPercentageCode, item.Tax)
	}
	// An update without tax fields leaves the tax alone.
	if r := catalogRequest(db, tenantID, "PUT", `{"name":"Certificado médico"}`, item.ID); r.Code != 200 {
		t.Fatalf("rename: %d %q", r.Code, r.Message)
	}
}

func TestCatalogItem_InvalidTaxIsRefused(t *testing.T) {
	db, tenantID := catalogFixture(t)
	for i, body := range []string{
		`"tax_code":"2","tax_percentage_code":"9"`, // unknown percentage
		`"tax_code":"2","tax_percentage_code":"8"`, // IVA diferenciado: no fixed tarifa
		`"tax_code":"3","tax_percentage_code":"0"`, // ICE is not the main tax
		`"tax":0.15`, // a rate without its code
		`"tax_code":"2","tax_percentage_code":"4","ice_tax_code":"3","ice_tax_percentage_code":"30A1","ice_tax":0.1`,
	} {
		r := catalogRequest(db, tenantID, "POST", fmt.Sprintf(`{"name":"X","sku":"S%d","unit_price":10,%s}`, i, body), 0)
		if r.Code != 400 || r.Message != "billing.catalog-item.error.invalid_tax" {
			t.Errorf("%s: code=%d message=%q, want 400 billing.catalog-item.error.invalid_tax", body, r.Code, r.Message)
		}
	}
}

// codigoPrincipal / codigoInterno take at most 25 characters.
func TestCatalogItem_LongSKUIsRefused(t *testing.T) {
	db, tenantID := catalogFixture(t)
	long := `{"name":"X","sku":"ABCDEFGHIJKLMNOPQRSTUVWXYZ","unit_price":10}` // 26
	if r := catalogRequest(db, tenantID, "POST", long, 0); r.Code != 400 || r.Message != "billing.catalog-item.error.sku_too_long" {
		t.Fatalf("create: code=%d message=%q", r.Code, r.Message)
	}
	if r := catalogRequest(db, tenantID, "POST", `{"name":"X","sku":"ÑÑÑÑÑÑÑÑÑÑÑÑÑÑÑÑÑÑÑÑÑÑÑÑÑ","unit_price":10}`, 0); r.Code != 200 {
		t.Fatalf("25 runes: code=%d message=%q", r.Code, r.Message)
	}
	item := storedCatalogItem(t, db, tenantID, "ÑÑÑÑÑÑÑÑÑÑÑÑÑÑÑÑÑÑÑÑÑÑÑÑÑ")
	if r := catalogRequest(db, tenantID, "PUT", `{"sku":"ABCDEFGHIJKLMNOPQRSTUVWXYZ"}`, item.ID); r.Code != 400 || r.Message != "billing.catalog-item.error.sku_too_long" {
		t.Fatalf("update: code=%d message=%q", r.Code, r.Message)
	}
}
