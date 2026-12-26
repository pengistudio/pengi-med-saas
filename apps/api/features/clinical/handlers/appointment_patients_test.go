package clinical_handlers

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"pengi-med-saas/core/tenantdb"
	clinical_models "pengi-med-saas/features/clinical/models"
	"pengi-med-saas/testutils"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// The calendar loads its patients with its own query: the response must be the
// one Preload("Patient") gives, and no statement may carry an id per patient.
func TestGetAppointments_SamePatientsAsPreload(t *testing.T) {
	s := newIsolation(t)
	at := time.Date(2026, time.March, 10, 12, 0, 0, 0, time.UTC)
	const many = maxPatientIDs + 10
	for i := range many {
		p := s.patient(s.own.ID, fmt.Sprintf("P%d", i))
		s.appointmentOn(s.own.ID, p.ID, at.Add(time.Duration(i%7)*time.Hour), "scheduled")
	}
	s.appointmentOn(s.own.ID, s.ownPatient.ID, at.Add(time.Minute), "scheduled")
	s.appointmentOn(s.own.ID, s.ownPatient.ID, at.Add(2*time.Minute), "cancelled")
	deleted := s.patient(s.own.ID, "DELETED")
	s.appointmentOn(s.own.ID, deleted.ID, at.Add(3*time.Minute), "scheduled")
	if err := s.db.Delete(&deleted).Error; err != nil {
		t.Fatal(err)
	}
	s.appointmentOn(s.own.ID, s.otherPatient.ID, at.Add(4*time.Minute), "scheduled")
	s.appointmentOn(s.own.ID, 0, at.Add(5*time.Minute), "scheduled")
	if err := s.db.Model(&clinical_models.Appointment{}).Where("patient_id = 0").Update("patient_id", nil).Error; err != nil {
		t.Fatal(err)
	}
	s.appointmentOn(s.other.ID, s.otherPatient.ID, at, "scheduled")
	outside := s.patient(s.own.ID, "OUTSIDE")
	s.appointmentOn(s.own.ID, outside.ID, at.AddDate(0, 0, 3), "scheduled")
	s.appointmentOn(s.own.ID, s.otherPatient.ID, at.AddDate(0, 0, 3).Add(time.Hour), "scheduled")

	params := 0
	if err := s.db.Callback().Query().After("gorm:query").Register("test:params", func(tx *gorm.DB) {
		params = max(params, len(tx.Statement.Vars))
	}); err != nil {
		t.Fatal(err)
	}
	h := NewAppointmentHandler(s.db, zap.NewNop())
	for _, tc := range []struct {
		day  string
		rows int
	}{{"2026-03-10", many + 5}, {"", many + 7}, {"2026-03-13", 2}} { // the last one is a short list
		query, rows := "", tc.rows
		if tc.day != "" {
			query = "?start=" + tc.day + "&end=" + tc.day
		}
		c, _ := testutils.NewGinContext(s.own.ID, 1)
		c.Request = httptest.NewRequest("GET", "/appointments"+query, nil)
		params = 0
		resp := h.GetAppointments(c)
		if params >= many {
			t.Errorf("%q: a statement has %d parameters", query, params)
		}
		got, _ := json.Marshal(resp.Data)

		db := tenantdb.ForTenant(s.db, s.own.ID)
		if query != "" {
			db = clinical_models.WhereDateBetween(db, tc.day, tc.day)
		}
		var preloaded []clinical_models.Appointment
		if err := db.Preload("Patient").Preload("Doctor").Order("date ASC, start_time ASC").Find(&preloaded).Error; err != nil {
			t.Fatal(err)
		}
		want, _ := json.Marshal(preloaded)
		if string(got) != string(want) || len(preloaded) != rows {
			t.Errorf("%q: %d rows, want %d; response differs from Preload:\n got %s\nwant %s", query, len(preloaded), rows, got, want)
		}
		if strings.Contains(string(got), s.otherPatient.Document) {
			t.Errorf("%q: another clinic's patient is in the response", query)
		}
	}
}

// An appointment moved out of the range after it was read keeps its patient.
func TestLoadAppointmentPatients_AppointmentLeftTheRange(t *testing.T) {
	s := newIsolation(t)
	db := tenantdb.ForTenant(s.db, s.own.ID)
	appointments := []clinical_models.Appointment{{PatientID: s.ownPatient.ID}, {PatientID: s.otherPatient.ID}}
	for i := range maxPatientIDs { // enough to load them through the range
		appointments = append(appointments, clinical_models.Appointment{PatientID: uint(1_000_000 + i)})
	}
	if err := loadAppointmentPatients(db, db.Where("1 = 0").Session(&gorm.Session{}), appointments); err != nil {
		t.Fatal(err)
	}
	if appointments[0].Patient.ID != s.ownPatient.ID || appointments[1].Patient.ID != 0 {
		t.Errorf("patients = %d, %d; want %d and none", appointments[0].Patient.ID, appointments[1].Patient.ID, s.ownPatient.ID)
	}
}
