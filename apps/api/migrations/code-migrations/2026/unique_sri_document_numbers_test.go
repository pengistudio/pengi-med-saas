package y2026

import (
	"strings"
	"testing"

	"pengi-med-saas/core/database"
	billing_models "pengi-med-saas/features/billing/models"
	"pengi-med-saas/testutils"
)

func TestUniqueSriDocumentNumbers(t *testing.T) {
	db := testutils.SetupTestDB(t, &billing_models.Invoice{}, &billing_models.CreditNote{},
		&billing_models.DebitNote{}, &billing_models.InvoiceCounter{})
	migration, ok := database.GlobalDBMap[uniqueSriDocumentNumbersID]
	if !ok {
		t.Fatalf("migration %s not registered", uniqueSriDocumentNumbersID)
	}

	key := strings.Repeat("1", 49)
	invoice := func(seq, status string, accessKey *string) billing_models.Invoice {
		return billing_models.Invoice{TenantID: 1, EstablishmentCode: "001", EmissionPointCode: "001", Sequential: seq,
			Status: status, AccessKey: accessKey, SriIssue: billing_models.SriIssue{SriEnvironment: "test"}}
	}
	docs := []billing_models.Invoice{
		invoice("000000005", billing_models.InvoiceStatusDraft, nil),       // older draft...
		invoice("000000005", billing_models.InvoiceStatusAuthorized, &key), // ...but the sent one keeps 5
		invoice("000000007", billing_models.InvoiceStatusDraft, nil),       // unique
		invoice("000000007", billing_models.InvoiceStatusDraft, nil),       // later draft: renumbered
		{TenantID: 2, EstablishmentCode: "001", EmissionPointCode: "001", Sequential: "000000005", // another tenant: no clash
			Status: billing_models.InvoiceStatusDraft, SriIssue: billing_models.SriIssue{SriEnvironment: "test"}},
	}
	for i := range docs {
		if err := db.Create(&docs[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Create(&billing_models.InvoiceCounter{TenantID: 1, DocumentType: "01", Establishment: "001",
		EmissionPoint: "001", SriEnvironment: "test", CurrentNumber: 7}).Error; err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 2; i++ { // idempotent
		if err := migration.Execute(db); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}

	seqOf := func(id uint) string {
		var inv billing_models.Invoice
		db.Unscoped().First(&inv, id)
		return inv.Sequential
	}
	// The draft that shared 5 with a sent invoice and the second draft on 7
	// take 8 and 9, past the counter; the rest keep their numbers.
	for i, want := range []string{"000000008", "000000005", "000000007", "000000009", "000000005"} {
		if got := seqOf(docs[i].ID); got != want {
			t.Errorf("invoice %d: sequential %s, want %s", i, got, want)
		}
	}
	var counter billing_models.InvoiceCounter
	db.Where("tenant_id = 1 AND document_type = '01'").First(&counter)
	if counter.CurrentNumber != 9 {
		t.Errorf("counter = %d, want 9 (the next invoice must not reuse a renumbered sequential)", counter.CurrentNumber)
	}

	// The indexes now refuse a second live document with the same number or key.
	dup := invoice("000000005", billing_models.InvoiceStatusDraft, nil)
	if err := db.Create(&dup).Error; err == nil {
		t.Fatal("duplicate number accepted")
	}
	other := invoice("000000010", billing_models.InvoiceStatusDraft, &key)
	if err := db.Create(&other).Error; err == nil {
		t.Fatal("duplicate access key accepted")
	}
	// A soft-deleted document does not hold its number.
	if err := db.Delete(&billing_models.Invoice{}, docs[2].ID).Error; err != nil {
		t.Fatal(err)
	}
	again := invoice("000000007", billing_models.InvoiceStatusDraft, nil)
	if err := db.Create(&again).Error; err != nil {
		t.Fatalf("number of a deleted document refused: %v", err)
	}
}

// Sent documents are never renumbered: their duplicates leave that index
// uncreated instead of failing startup.
func TestUniqueSriDocumentNumbers_SkipsIndexOnSentDuplicates(t *testing.T) {
	db := testutils.SetupTestDB(t, &billing_models.Invoice{}, &billing_models.CreditNote{},
		&billing_models.DebitNote{}, &billing_models.InvoiceCounter{})
	k1, k2 := strings.Repeat("1", 49), strings.Repeat("2", 49)
	for _, k := range []*string{&k1, &k2} {
		inv := billing_models.Invoice{TenantID: 1, EstablishmentCode: "001", EmissionPointCode: "001", Sequential: "000000003",
			Status: billing_models.InvoiceStatusRejected, AccessKey: k, SriIssue: billing_models.SriIssue{SriEnvironment: "test"}}
		if err := db.Create(&inv).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := database.GlobalDBMap[uniqueSriDocumentNumbersID].Execute(db); err != nil {
		t.Fatalf("migration failed: %v", err)
	}
	var seqs []string
	db.Model(&billing_models.Invoice{}).Order("id").Pluck("sequential", &seqs)
	if strings.Join(seqs, ",") != "000000003,000000003" {
		t.Fatalf("sent documents were renumbered: %v", seqs)
	}
}
