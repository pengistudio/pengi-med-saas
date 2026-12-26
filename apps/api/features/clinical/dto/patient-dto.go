package dto

import (
	"encoding/json"
	"time"
)

type CreatePatientDTO struct {
	Document           string     `json:"document" binding:"required"`
	Phone              string     `json:"phone"`
	WhatsAppOptIn      bool       `json:"whatsapp_opt_in"`
	Email              string     `json:"email"`
	FirstName          string     `json:"first_name" binding:"required"`
	LastName           string     `json:"last_name" binding:"required"`
	BirthDate          *time.Time `json:"birth_date"`
	BirthDateEstimated *bool      `json:"birth_date_estimated"` // BirthDate derived from an age; ignored without BirthDate
	Institution        string     `json:"institution" binding:"required"`
	Gender             string     `json:"gender"`
	Notes              string     `json:"notes"`
	Insurance          string     `json:"insurance"`
	Medic              string     `json:"medic"`             // legacy free-text doctor name; superseded by doctor_id
	DoctorID           *uint      `json:"doctor_id"`         // médico de cabecera (optional)
	FollowUpMonths     *int       `json:"follow_up_months"`  // 1, 3, 6, 9 or 12; null or 0 = no frequency
	FollowUpEnabled    *bool      `json:"follow_up_enabled"` // absent = true
}

type UpdatePatientDTO struct {
	Document           *string     `json:"document"`
	Phone              *string     `json:"phone"`
	WhatsAppOptIn      *bool       `json:"whatsapp_opt_in"`
	Email              *string     `json:"email"`
	FirstName          *string     `json:"first_name"`
	LastName           *string     `json:"last_name"`
	BirthDate          *time.Time  `json:"birth_date"`
	BirthDateEstimated *bool       `json:"birth_date_estimated"` // BirthDate derived from an age; ignored without BirthDate
	Institution        *string     `json:"institution"`
	Gender             *string     `json:"gender"`
	Notes              *string     `json:"notes"`
	Insurance          *string     `json:"insurance"`
	Medic              *string     `json:"medic"`                     // legacy free-text doctor name; superseded by doctor_id
	DoctorID           *uint       `json:"doctor_id"`                 // médico de cabecera; 0 clears it
	FollowUpMonths     OptionalInt `json:"follow_up_months,omitzero"` // 1, 3, 6, 9 or 12; null or 0 clears it; absent leaves it
	FollowUpEnabled    *bool       `json:"follow_up_enabled"`
}

// OptionalInt is a JSON field that tells "absent" (Set false) from "null"
// (Set true, Value nil) and from a number.
type OptionalInt struct {
	Set   bool
	Value *int
}

func (o *OptionalInt) UnmarshalJSON(data []byte) error {
	o.Set = true
	if string(data) == "null" {
		o.Value = nil
		return nil
	}
	var v int
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	o.Value = &v
	return nil
}

// MarshalJSON writes the number or null (an unset field is left out by
// omitzero).
func (o OptionalInt) MarshalJSON() ([]byte, error) {
	return json.Marshal(o.Value)
}

// UpdatePatientFollowUpDTO sets follow-up tracking: on/off and the frequency
// (Months: 0 = none, else 1, 3, 6, 9 or 12). Both are required.
type UpdatePatientFollowUpDTO struct {
	Enabled *bool `json:"enabled" binding:"required"`
	Months  *int  `json:"months" binding:"required"`
}

type DeletePatientsDTO struct {
	IdList []uint `json:"id_list" binding:"required"`
}

// BulkWhatsAppOptInDTO sets (opt_in true) or clears WhatsApp consent on the
// patients in ids.
type BulkWhatsAppOptInDTO struct {
	IDs   []uint `json:"ids" binding:"required"`
	OptIn *bool  `json:"opt_in" binding:"required"`
}

// BulkWhatsAppOptInResponse is how many patients changed, and how many were
// left out because they opted out by replying STOP.
type BulkWhatsAppOptInResponse struct {
	Updated         int64 `json:"updated"`
	SkippedOptedOut int64 `json:"skipped_opted_out"`
}

// PendingFollowUpDTO is a patient of the agenda's "Pendientes de agendar"
// panel (GET /clinical/patients/follow-up?pending_follow_up=true): only what
// the panel and its new appointment form show, under the names of
// clinical_models.Patient so web bundles from before it keep working.
type PendingFollowUpDTO struct {
	ID             uint                       `json:"ID"`
	Document       string                     `json:"document"`
	FirstName      string                     `json:"first_name"`
	LastName       string                     `json:"last_name"`
	FullName       *string                    `json:"full_name"`
	DoctorID       *uint                      `json:"doctor_id"`       // preselected in the form
	MedicalRecords []PendingFollowUpRecordDTO `json:"medical_records"` // [latest]
}

// PendingFollowUpRecordDTO is the latest record of a PendingFollowUpDTO.
type PendingFollowUpRecordDTO struct {
	NextAppointmentDate time.Time `json:"next_appointment_date"`
}
