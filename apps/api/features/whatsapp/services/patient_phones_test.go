package whatsapp_services

import (
	"testing"
	"time"

	"pengi-med-saas/core/tenantdb"
	clinical_models "pengi-med-saas/features/clinical/models"
	"pengi-med-saas/testutils"
)

// The history import must link exactly the patients MatchPatientByPhone would,
// and see the ones added, edited or deleted during a long import.
func TestPatientPhones_SameAsMatchPatientByPhone(t *testing.T) {
	const own, other = 1, 2
	db := testutils.SetupTestDB(t, &clinical_models.Patient{})
	add := func(tenantID uint, phone string) clinical_models.Patient {
		p := clinical_models.Patient{TenantID: tenantID, Phone: phone}
		if err := db.Create(&p).Error; err != nil {
			t.Fatal(err)
		}
		return p
	}
	for _, phone := range []string{
		"0991110001", "+593 99 111 0002", "00593991110003", "991110004", "099-111-0005 (mamá)", "593991110006",
		"02 234 5678", "+1 (555) 010-0100", // landline, foreign
		"", "   ", "no tiene", "123", "0991110001234567", "0991110007 / 0991110008",
		"0991110010", "+593991110010", // shared by two
		"0991110011", "991110011", "593991110011", // by three
	} {
		add(own, phone)
	}
	add(other, "0991110012")
	add(other, "0991110001") // doesn't make the first one ambiguous
	deleted, twin := add(own, "0991110013"), add(own, "0991110014")
	add(own, "0991110014")
	db.Delete(&deleted)
	db.Delete(&twin) // the other one is the only match again

	asked := []string{"593991110001", "593991110002", "593991110003", "593991110004", "593991110005", "593991110006",
		"59322345678", "15550100100", "593991110007", "593991110008", "593991110010", "593991110011", "593991110012",
		"593991110013", "593991110014", "593991110020", "123", "0991110001", ""}
	bound := tenantdb.ForTenant(db, own)
	patients := NewPatientPhones(bound)
	now := time.Now()
	patients.now = func() time.Time { return now }
	compare := func(when string) {
		t.Helper()
		linked := 0
		for _, phone := range asked {
			want, err := MatchPatientByPhone(bound, phone)
			if err != nil {
				t.Fatal(err)
			}
			got, err := patients.Match(phone)
			if err != nil {
				t.Fatal(err)
			}
			if (got == nil) != (want == nil) || (got != nil && *got != *want) {
				t.Errorf("%s, %q: got %v, want %v", when, phone, got, want)
			}
			if got != nil {
				linked++
			}
		}
		if linked < 8 {
			t.Fatalf("%s: only %d phones matched, the comparison proves little", when, linked)
		}
	}
	compare("first read")

	add(own, "0991110020")
	add(own, "0991110002") // now shared
	db.Model(&clinical_models.Patient{}).Where("phone = ?", "991110004").Update("phone", "0991110012")
	now = now.Add(patientPhonesMaxAge + time.Millisecond)
	compare("after patients changed")
}
