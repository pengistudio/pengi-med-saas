package clinical_models

import (
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"

	doctor_models "pengi-med-saas/features/doctors/models"
)

type DiagnosisItem struct {
	Code  string `json:"code"`
	Title string `json:"title"`
}

type MedicalRecord struct {
	gorm.Model
	TenantID    uint      `json:"tenant_id" gorm:"index:idx_medical_records_tenant_date,priority:1,where:deleted_at IS NULL"`
	Date        time.Time `json:"date" gorm:"index:idx_medical_records_tenant_date,priority:2;index:idx_medical_records_patient_latest,priority:2,sort:desc"`
	Motive      string    `json:"motive"`
	Observation string    `json:"observation"`
	// idx_medical_records_patient_latest is (patient_id, date DESC, id DESC): the
	// patient's latest record (latestRecordIDSQL). id is in gorm.Model and can't
	// be tagged, so it is added here as an expression.
	PatientID             uint                  `json:"patient_id" gorm:"index:idx_medical_records_patient_latest,priority:1,where:deleted_at IS NULL;index:idx_medical_records_patient_latest,priority:3,expression:id,sort:desc"`
	Patient               *Patient              `json:"patient,omitempty" gorm:"foreignKey:PatientID"`
	AppointmentID         *uint                 `json:"appointment_id,omitempty" gorm:"index:idx_medical_records_appointment_id"`
	Appointment           *Appointment          `json:"appointment,omitempty" gorm:"foreignKey:AppointmentID"`
	DoctorID              *uint                 `json:"doctor_id" gorm:"index"` // who attended
	Doctor                *doctor_models.Doctor `json:"doctor,omitempty" gorm:"foreignKey:DoctorID"`
	CreatedByUserID       *uint                 `json:"created_by_user_id"` // who wrote it
	SOAPRecordID          uint                  `json:"soap_record_id"`
	SOAPRecord            SOAPRecord            `json:"soap_record" gorm:"foreignKey:SOAPRecordID"`
	PrescriptionID        *uint                 `json:"prescription_id"`
	Prescription          *Prescription         `json:"prescription,omitempty" gorm:"foreignKey:PrescriptionID;constraint:OnDelete:SET NULL;"`
	VitalSigns            *VitalSigns           `json:"vital_signs,omitempty" gorm:"foreignKey:MedicalRecordID"`
	Diagnoses             datatypes.JSON        `json:"diagnoses" gorm:"type:jsonb;default:'[]'"`
	NextAppointmentDate   *time.Time            `json:"next_appointment_date,omitempty" gorm:"type:date"`
	NextAppointmentStatus string                `json:"next_appointment_status" gorm:"default:'pending'"` // "scheduled" | "pending" | "not_required"
	VisitType             string                `json:"visit_type" gorm:"default:'followup'"`             // "first" | "followup"
	APP                   string                `json:"app"`
	APF                   string                `json:"apf"`
	APQX                  string                `json:"apqx"`
	Allergies             string                `json:"allergies"`
	// ImportID is the ImportBatch that created the record (a past
	// consultation brought from a file); nil when written in the app.
	// Imported records stay out of reports.
	ImportID *uint `json:"import_id" gorm:"index"`
	// Deletion is soft, with who and why; a deleted record can be restored.
	DeletedByID  *uint  `json:"deleted_by_id,omitempty"`
	DeleteReason string `json:"delete_reason,omitempty"`
}

type SOAPRecord struct {
	gorm.Model
	Subjective string `json:"subjective"`
	Objective  string `json:"objective"`
	Assessment string `json:"assessment"`
	Plan       string `json:"plan"`
}

func (MedicalRecord) IsAuditable() bool { return true }
func (SOAPRecord) IsAuditable() bool    { return true }
