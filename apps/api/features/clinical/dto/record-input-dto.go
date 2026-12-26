package dto

import clinical_models "pengi-med-saas/features/clinical/models"

// What a client may send for a consultation's SOAP note and prescription.
// Their tables have no tenant_id, so tenantdb can't filter them: binding the
// models would let the client send an ID and reach another clinic's rows.

type SOAPInput struct {
	Subjective string `json:"subjective"`
	Objective  string `json:"objective"`
	Assessment string `json:"assessment"`
	Plan       string `json:"plan"`
}

func (s SOAPInput) Model() clinical_models.SOAPRecord {
	return clinical_models.SOAPRecord{
		Subjective: s.Subjective,
		Objective:  s.Objective,
		Assessment: s.Assessment,
		Plan:       s.Plan,
	}
}

type PrescriptionInput struct {
	Content     string                  `json:"content"`
	Indications string                  `json:"indications"`
	Items       []PrescriptionItemInput `json:"items"`
}

type PrescriptionItemInput struct {
	Medication string `json:"medication"`
	Dose       string `json:"dose"`
	Frequency  string `json:"frequency"`
	Duration   string `json:"duration"`
	Notes      string `json:"notes"`
}

// Model returns a new prescription for the record's doctor.
func (p PrescriptionInput) Model(doctorID *uint) clinical_models.Prescription {
	prescription := clinical_models.Prescription{
		Content:     p.Content,
		Indications: p.Indications,
		DoctorID:    doctorID,
	}
	for _, item := range p.Items {
		prescription.Items = append(prescription.Items, clinical_models.PrescriptionItem{
			Medication: item.Medication,
			Dose:       item.Dose,
			Frequency:  item.Frequency,
			Duration:   item.Duration,
			Notes:      item.Notes,
		})
	}
	return prescription
}
