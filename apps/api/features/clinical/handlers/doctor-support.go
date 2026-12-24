package clinical_handlers

import (
	"net/http"
	"strings"
	"sync"

	"go.uber.org/zap"
	"gorm.io/gorm"

	"pengi-med-saas/core/envelope"
	core_errors "pengi-med-saas/core/errors"
	agenda_services "pengi-med-saas/features/agenda/services"
	clinical_models "pengi-med-saas/features/clinical/models"
	doctor_data "pengi-med-saas/features/doctors/data"
	doctor_models "pengi-med-saas/features/doctors/models"
	doctor_services "pengi-med-saas/features/doctors/services"
	"pengi-med-saas/i18n/catalog"
	i18n_messages "pengi-med-saas/i18n/messages"
)

// defaultDoctorName is printed when a document has no doctor at all.
const defaultDoctorName = "Médico Tratante"

// doctorErrorResponse answers an error from doctor_services (resolution,
// validation, signing), or a 500 for anything else.
func doctorErrorResponse(logger *zap.Logger, err error) envelope.Response {
	if resp, ok := doctor_services.ErrorResponse(err); ok {
		return resp
	}
	logger.Error("failed to resolve doctor", zap.Error(err))
	return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
}

// appointmentTypeErrorResponse answers an error from validating an
// appointment's type, or a 500 for anything else.
func appointmentTypeErrorResponse(logger *zap.Logger, err error) envelope.Response {
	if resp, ok := agenda_services.ErrorResponse(err); ok {
		return resp
	}
	logger.Error("failed to validate appointment type", zap.Error(err))
	return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
}

// printedDoctor is what a document prints about its doctor. Documents without
// a doctor profile (from before doctors existed) only have a Name.
type printedDoctor struct {
	Name, Registry, Specialty, IDNumber, Phone string
}

func newPrintedDoctor(d *doctor_models.Doctor) printedDoctor {
	return printedDoctor{
		Name: d.FullName, Registry: d.ProfessionalRegistry, Specialty: specialtyText(d),
		IDNumber: strings.TrimSpace(d.IDNumber), Phone: strings.TrimSpace(d.Phone),
	}
}

// specialtyText is the doctor's specialty in Spanish, the documents' language;
// "" when unknown. The data migration gave DefaultSpecialty to every existing
// doctor: until someone reviews the profile it is a guess, so it is not
// printed on a medical document.
func specialtyText(d *doctor_models.Doctor) string {
	switch {
	case d.Specialty == doctor_data.SpecialtyOther:
		return strings.TrimSpace(d.SpecialtyOther)
	case !doctor_data.IsValidSpecialty(d.Specialty), d.NeedsReview && d.Specialty == doctor_data.DefaultSpecialty:
		return ""
	}
	messages := spanishMessages()
	if messages == nil {
		return ""
	}
	return messages.Translate(catalog.DefaultLanguage, doctor_data.SpecialtyLabelKey(d.Specialty))
}

// spanishMessages is the message catalog embedded in the binary; its default
// language is Spanish. Nil if it cannot be read (main fails to start then).
var spanishMessages = sync.OnceValue(func() *catalog.Catalog {
	c, err := catalog.Load(i18n_messages.FS)
	if err != nil {
		return nil
	}
	return c
})

// documentDoctor is the doctor a document prints: the first doctor of ids (the
// document's, then e.g. its record's), then the patient's cabecera, then the
// legacy patient.Medic text, then defaultDoctorName. db must be bound to the
// tenant.
func documentDoctor(db *gorm.DB, patient *clinical_models.Patient, ids ...*uint) printedDoctor {
	if patient != nil {
		ids = append(ids, patient.DoctorID)
	}
	if d := doctor_services.First(db, ids...); d != nil {
		return newPrintedDoctor(d)
	}
	if patient != nil && strings.TrimSpace(patient.Medic) != "" {
		return printedDoctor{Name: strings.TrimSpace(patient.Medic)}
	}
	return printedDoctor{Name: defaultDoctorName}
}

// recordDoctorID is the doctor of medical record id (tenant-bound db), or nil.
func recordDoctorID(db *gorm.DB, id *uint) *uint {
	if id == nil {
		return nil
	}
	var record clinical_models.MedicalRecord
	if err := db.Select("id", "doctor_id").Limit(1).Find(&record, *id).Error; err != nil || record.ID == 0 {
		return nil
	}
	return record.DoctorID
}

// patientDoctorID is the cabecera of patient id (tenant-bound db), or nil.
func patientDoctorID(db *gorm.DB, id uint) *uint {
	var patient clinical_models.Patient
	if err := db.Select("id", "doctor_id").Limit(1).Find(&patient, id).Error; err != nil || patient.ID == 0 {
		return nil
	}
	return patient.DoctorID
}
