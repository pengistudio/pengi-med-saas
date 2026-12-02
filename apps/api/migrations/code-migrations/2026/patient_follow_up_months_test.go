package y2026

import (
	"testing"
	"time"

	"pengi-med-saas/core/database"
	"pengi-med-saas/core/tenantdb"
	clinical_models "pengi-med-saas/features/clinical/models"
	doctor_models "pengi-med-saas/features/doctors/models"
	tenant_models "pengi-med-saas/features/tenants/models"
	"pengi-med-saas/testutils"
)

func TestPatientFollowUpMonths_MonthlyForPatientsWithVisitsUnlessDischarged(t *testing.T) {
	db := testutils.SetupTestDB(t, &doctor_models.Doctor{}, &tenant_models.Tenant{}, &clinical_models.Patient{},
		&clinical_models.MedicalRecord{}, &clinical_models.SOAPRecord{}, &clinical_models.Prescription{},
		&clinical_models.VitalSigns{}, &clinical_models.Appointment{})
	sys := tenantdb.System(db)
	now := time.Now()
	old := now.AddDate(0, -3, 0)

	recentVisit := clinical_models.Patient{TenantID: 1, FirstName: "RecentVisit"}
	oldVisit := clinical_models.Patient{TenantID: 1, FirstName: "OldVisit"}
	discharged := clinical_models.Patient{TenantID: 1, FirstName: "Discharged"}
	dischargedThenSeen := clinical_models.Patient{TenantID: 1, FirstName: "DischargedThenSeen"}
	alreadySet := clinical_models.Patient{TenantID: 2, FirstName: "AlreadySet", FollowUpMonths: testutils.Ptr(3)}
	noVisit := clinical_models.Patient{TenantID: 2, FirstName: "NoVisit"}
	deleted := clinical_models.Patient{TenantID: 2, FirstName: "Deleted"}
	for _, p := range []*clinical_models.Patient{&recentVisit, &oldVisit, &discharged, &dischargedThenSeen, &alreadySet, &noVisit, &deleted} {
		if err := sys.Create(p).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, r := range []clinical_models.MedicalRecord{
		{TenantID: 1, PatientID: recentVisit.ID, Date: now.AddDate(0, 0, -10), NextAppointmentStatus: "pending"},
		{TenantID: 1, PatientID: oldVisit.ID, Date: old, NextAppointmentStatus: "pending"},
		{TenantID: 1, PatientID: discharged.ID, Date: old.AddDate(0, -1, 0), NextAppointmentStatus: "pending"},
		{TenantID: 1, PatientID: discharged.ID, Date: old, NextAppointmentStatus: "not_required"},
		{TenantID: 1, PatientID: dischargedThenSeen.ID, Date: old, NextAppointmentStatus: "not_required"},
		{TenantID: 1, PatientID: dischargedThenSeen.ID, Date: now.AddDate(0, 0, -40), NextAppointmentStatus: "pending"},
		{TenantID: 2, PatientID: alreadySet.ID, Date: old, NextAppointmentStatus: "pending"},
		{TenantID: 2, PatientID: deleted.ID, Date: old, NextAppointmentStatus: "pending"},
	} {
		if err := sys.Create(&r).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := sys.Delete(&deleted).Error; err != nil {
		t.Fatal(err)
	}

	m, ok := database.GlobalDBMap["DB20261202_1"]
	if !ok {
		t.Fatal("migration DB20261202_1 not registered")
	}
	if err := m.Execute(db); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name       string
		id         uint
		wantMonths *int
	}{
		{"last visit 10 days ago", recentVisit.ID, testutils.Ptr(1)},
		{"last visit months ago", oldVisit.ID, testutils.Ptr(1)},
		{"discharged on the last visit", discharged.ID, nil},
		{"discharged, then seen again", dischargedThenSeen.ID, testutils.Ptr(1)},
		{"frequency already set", alreadySet.ID, testutils.Ptr(3)},
		{"no visit", noVisit.ID, nil},
		{"deleted", deleted.ID, nil},
	} {
		var p clinical_models.Patient
		if err := sys.Unscoped().First(&p, tc.id).Error; err != nil {
			t.Fatal(err)
		}
		switch {
		case tc.wantMonths == nil && p.FollowUpMonths != nil:
			t.Errorf("%s: follow_up_months = %d, want NULL", tc.name, *p.FollowUpMonths)
		case tc.wantMonths != nil && (p.FollowUpMonths == nil || *p.FollowUpMonths != *tc.wantMonths):
			t.Errorf("%s: follow_up_months = %v, want %d", tc.name, p.FollowUpMonths, *tc.wantMonths)
		}
		if !p.FollowUpEnabled {
			t.Errorf("%s: follow_up_enabled = false, want it untouched (true)", tc.name)
		}
	}
}
