package clinical_handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"pengi-med-saas/core/envelope"
	clinical_models "pengi-med-saas/features/clinical/models"
	doctor_models "pengi-med-saas/features/doctors/models"

	"go.uber.org/zap"
)

// soap_records, prescriptions and prescription_items have no tenant_id, so
// tenantdb can't filter them: an ID sent by the client would attach another
// clinic's row to the caller's record.
type recordIsolation struct {
	*recordDeletion
	foreign clinical_models.Prescription // the other clinic's
	doctor  doctor_models.Doctor
}

func newRecordIsolation(t *testing.T) *recordIsolation {
	t.Helper()
	s := &recordIsolation{recordDeletion: newRecordDeletion(t)}
	if err := s.db.AutoMigrate(&clinical_models.PrescriptionItem{}); err != nil {
		t.Fatal(err)
	}
	s.foreign = clinical_models.Prescription{Content: "foreign content", Items: []clinical_models.PrescriptionItem{{Medication: "foreign med"}}}
	if err := s.db.Create(&s.foreign).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.db.Model(&s.otherRecord).Update("prescription_id", s.foreign.ID).Error; err != nil {
		t.Fatal(err)
	}
	s.doctor = doctor_models.Doctor{TenantID: s.ownPatient.TenantID, FullName: "Ana Paz", Active: true}
	if err := s.db.Create(&s.doctor).Error; err != nil {
		t.Fatal(err)
	}
	h := NewMedicalRecordHandler(s.db, zap.NewNop())
	s.router.POST("/records", envelope.Handle(h.CreateMedicalRecord))
	s.router.PUT("/records/:id", envelope.Handle(h.UpdateMedicalRecord))
	return s
}

// foreignPrescription is a body that points at the other clinic's prescription and item.
func (s *recordIsolation) foreignPrescription() string {
	return fmt.Sprintf(`{"ID":%d,"content":"mine","items":[{"ID":%d,"medication":"mine 1"},{"medication":"mine 2"}]}`,
		s.foreign.ID, s.foreign.Items[0].ID)
}

// assertIsolated checks that the record got its own prescription and that the
// other clinic's rows are as they were.
func (s *recordIsolation) assertIsolated(recordID uint) {
	s.t.Helper()
	var own clinical_models.MedicalRecord
	if err := s.db.Preload("Prescription.Items").First(&own, recordID).Error; err != nil {
		s.t.Fatal(err)
	}
	if own.Prescription == nil || own.Prescription.ID == s.foreign.ID || own.Prescription.Content != "mine" {
		s.t.Errorf("prescription = %+v, want an own one with the content sent", own.Prescription)
	} else if items := own.Prescription.Items; len(items) != 2 || items[0].Medication != "mine 1" || items[1].Medication != "mine 2" {
		s.t.Errorf("items = %+v, want the two sent", items)
	}

	var foreign clinical_models.Prescription
	if err := s.db.Preload("Items").First(&foreign, s.foreign.ID).Error; err != nil {
		s.t.Fatal(err)
	}
	if foreign.Content != "foreign content" || len(foreign.Items) != 1 || foreign.Items[0].Medication != "foreign med" {
		s.t.Errorf("the other clinic's prescription changed: %+v", foreign)
	}
}

func TestRecordCreate_IgnoresIDsOfAnotherClinicsRows(t *testing.T) {
	s := newRecordIsolation(t)
	w := s.do(http.MethodPost, "/records", fmt.Sprintf(
		`{"date":"2026-01-02","motive":"m","observation":"o","visit_type":"followup","patient_id":%d,"doctor_id":%d,"soap_record":{"ID":%d,"subjective":"mine","plan":"p"},"prescription":%s}`,
		s.ownPatient.ID, s.doctor.ID, s.otherRecord.SOAPRecordID, s.foreignPrescription()))
	if w.Code != http.StatusOK {
		t.Fatalf("create: status %d (%s)", w.Code, w.Body)
	}
	var body struct {
		Data clinical_models.MedicalRecord `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}

	var own clinical_models.MedicalRecord
	if err := s.db.Preload("SOAPRecord").First(&own, body.Data.ID).Error; err != nil {
		t.Fatal(err)
	}
	if own.SOAPRecordID == s.otherRecord.SOAPRecordID || own.SOAPRecord.Subjective != "mine" || own.SOAPRecord.Plan != "p" {
		t.Errorf("soap = %+v, want an own one with the text sent", own.SOAPRecord)
	}
	s.assertIsolated(own.ID)
}

func TestRecordUpdate_IgnoresIDsOfAnotherClinicsRows(t *testing.T) {
	s := newRecordIsolation(t)
	w := s.do(http.MethodPut, fmt.Sprintf("/records/%d", s.ownRecord.ID), fmt.Sprintf(`{"prescription":%s}`, s.foreignPrescription()))
	if w.Code != http.StatusOK {
		t.Fatalf("update: status %d (%s)", w.Code, w.Body)
	}
	s.assertIsolated(s.ownRecord.ID)
}
