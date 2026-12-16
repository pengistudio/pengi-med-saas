package y2026

import (
	"strings"
	"testing"

	"pengi-med-saas/core/database"
	billing_models "pengi-med-saas/features/billing/models"
	tenant_models "pengi-med-saas/features/tenants/models"
	"pengi-med-saas/testutils"
)

func TestSplitSriEnvironment(t *testing.T) {
	db := testutils.SetupTestDB(t, &tenant_models.Tenant{}, &billing_models.Invoice{}, &billing_models.CreditNote{},
		&billing_models.DebitNote{}, &billing_models.InvoiceCounter{})
	migration, ok := database.GlobalDBMap[splitSriEnvironmentID]
	if !ok {
		t.Fatalf("migration %s not registered", splitSriEnvironmentID)
	}

	issued := &tenant_models.Tenant{Name: "Emite", Slug: "emite", DisplayToken: "tok-emite", SriEnvironment: "test"}
	trial := &tenant_models.Tenant{Name: "Prueba", Slug: "prueba", DisplayToken: "tok-prueba", SriEnvironment: "test"}
	for _, tn := range []*tenant_models.Tenant{issued, trial} {
		if err := db.Create(tn).Error; err != nil {
			t.Fatal(err)
		}
	}
	// 49-digit keys: digit 24 is the ambiente.
	prodKey := strings.Repeat("1", 23) + "2" + strings.Repeat("1", 25)
	testKey := strings.Repeat("1", 23) + "1" + strings.Repeat("1", 25)
	docs := []billing_models.Invoice{
		{TenantID: issued.ID, AccessKey: &prodKey, EstablishmentCode: "001", EmissionPointCode: "001", Sequential: "000000007"},
		{TenantID: trial.ID, AccessKey: &testKey, EstablishmentCode: "001", EmissionPointCode: "001", Sequential: "000000003"},
		{TenantID: trial.ID, EstablishmentCode: "001", EmissionPointCode: "001", Sequential: "000000004"}, // never sent
	}
	for i := range docs {
		if err := db.Create(&docs[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	counters := []billing_models.InvoiceCounter{
		// A duplicate scope, the lower number first: the highest must win.
		{TenantID: issued.ID, DocumentType: "01", Establishment: "001", EmissionPoint: "001", CurrentNumber: 5},
		{TenantID: issued.ID, DocumentType: "01", Establishment: "001", EmissionPoint: "001", CurrentNumber: 7},
		{TenantID: trial.ID, DocumentType: "01", Establishment: "001", EmissionPoint: "001", CurrentNumber: 4},
	}
	for i := range counters {
		if err := db.Create(&counters[i]).Error; err != nil {
			t.Fatal(err)
		}
	}

	for i := 0; i < 2; i++ { // idempotent
		if err := migration.Execute(db); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}

	envOf := func(id uint) string {
		var inv billing_models.Invoice
		db.First(&inv, id)
		return inv.SriEnvironment
	}
	if got := envOf(docs[0].ID); got != "prod" {
		t.Errorf("invoice with a producción key: sri_environment = %q, want prod", got)
	}
	if envOf(docs[1].ID) != "test" || envOf(docs[2].ID) != "test" {
		t.Errorf("test-key and keyless invoices must stay in test")
	}

	var gotIssued, gotTrial tenant_models.Tenant
	db.First(&gotIssued, issued.ID)
	db.First(&gotTrial, trial.ID)
	if gotIssued.SriEnvironment != "prod" || gotTrial.SriEnvironment != "test" {
		t.Errorf("tenants = %q / %q, want prod (has producción documents) / test", gotIssued.SriEnvironment, gotTrial.SriEnvironment)
	}

	number := func(tenantID uint, env string) []int {
		var rows []billing_models.InvoiceCounter
		db.Where("tenant_id = ? AND sri_environment = ?", tenantID, env).Find(&rows)
		out := []int{}
		for _, r := range rows {
			out = append(out, r.CurrentNumber)
		}
		return out
	}
	if got := number(issued.ID, "test"); len(got) != 1 || got[0] != 7 {
		t.Errorf("issued tenant test counters = %v, want one at 7 (duplicate removed, highest kept)", got)
	}
	if got := number(issued.ID, "prod"); len(got) != 1 || got[0] != 7 {
		t.Errorf("issued tenant prod counters = %v, want one at 7 (never reuses a number issued before the split)", got)
	}
	if got := number(trial.ID, "prod"); len(got) != 0 {
		t.Errorf("trial tenant prod counters = %v, want none: producción starts clean", got)
	}

	// The unique index refuses a second counter for one scope and ambiente.
	dup := billing_models.InvoiceCounter{TenantID: trial.ID, DocumentType: "01", Establishment: "001", EmissionPoint: "001", SriEnvironment: "test"}
	if err := db.Create(&dup).Error; err == nil {
		t.Error("a duplicate counter was accepted: idx_invoice_counters_scope missing")
	}
	other := billing_models.InvoiceCounter{TenantID: trial.ID, DocumentType: "01", Establishment: "001", EmissionPoint: "001", SriEnvironment: "prod"}
	if err := db.Create(&other).Error; err != nil {
		t.Errorf("the producción counter of the same scope was refused: %v", err)
	}
}
