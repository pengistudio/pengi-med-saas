package clinical_templates

import (
	"html/template"
	"strings"
	"unicode"
	"unicode/utf8"

	"pengi-med-saas/core/pdfsign"
	clinical_models "pengi-med-saas/features/clinical/models"
)

// Clinics upload their own templates written against these structs: add
// fields, but never rename, remove or change the meaning of one.

// Letterhead is the clinic's data at the top of every clinical document. Only
// TradeName is always set; a template hides what is empty.
type Letterhead struct {
	Logo      template.URL // data: URI (Gotenberg loads nothing from the network)
	TradeName string
	Address   string // where patients are seen, else the registered address
	City      string
	Phone     string // the clinic's, not the doctor's
	Email     string
}

// AddressLine is the address and the city in one line, without repeating the
// city when the address already ends with it.
func (l Letterhead) AddressLine() string {
	if l.Address == "" || l.City == "" {
		return l.Address + l.City
	}
	address := strings.TrimRight(l.Address, " .,")
	if before, ok := strings.CutSuffix(strings.ToLower(address), strings.ToLower(l.City)); ok {
		// Only as a whole word: "Av. Iñaquito" does not end with "Quito".
		if last, _ := utf8.DecodeLastRuneInString(before); before == "" || unicode.IsSpace(last) || unicode.IsPunct(last) {
			return l.Address
		}
	}
	return address + ", " + l.City
}

// PrescriptionData is the model passed to prescription_template.html.
type PrescriptionData struct {
	Letterhead          Letterhead
	DoctorName          string
	DoctorRegistry      string // professional registry (Senescyt/MSP); printed when set
	DoctorSpecialty     string // in Spanish; printed when set
	DoctorIDNumber      string // cédula; printed when set
	Date                string
	PatientName         string
	PatientDocument     string
	PatientAge          int
	MedicalRecordID     uint
	Diagnosis           string
	PrescriptionContent string
	Indications         string
	Phone               string // the patient's
	DoctorPhone         string // the prescriber's; printed when set
	TradeName           string
	Address             string         // the office's; printed when set
	Signature           *pdfsign.Stamp // nil until the prescription is signed
}

// ReportData is the model passed to medical_report_template.html.
type ReportData struct {
	Letterhead      Letterhead
	TradeName       string
	DoctorName      string
	DoctorRegistry  string // professional registry (Senescyt/MSP); printed when set
	DoctorSpecialty string // in Spanish; printed when set
	DoctorIDNumber  string // cédula; printed when set
	Date            string
	PatientName     string
	PatientDocument string
	PatientAge      int
	PatientPhone    string
	Consultations   []ReportConsultation
	Plan            string
	Signature       *pdfsign.Stamp // nil until the report is signed
}

// ReportConsultation is one consultation inside a medical report.
type ReportConsultation struct {
	Date         string
	Motive       string
	VisitType    string
	Observation  string
	Subjective   string
	Objective    string
	Assessment   string
	Plan         string
	APP          string
	APF          string
	APQX         string
	Allergies    string
	Diagnoses    []clinical_models.DiagnosisItem
	VitalSigns   []ReportVitalSign
	Prescription *clinical_models.MedicalReportPrescription
	Summary      string // only on reports created before the full snapshot
}

// ReportVitalSign is one measured vital sign, already formatted ("72 lpm").
type ReportVitalSign struct {
	Label string
	Value string
}

// CertificateData is the model passed to medical_certificate_template.html.
type CertificateData struct {
	Letterhead           Letterhead
	TradeName            string
	DoctorName           string
	DoctorRegistry       string // professional registry (Senescyt/MSP); printed when set
	DoctorSpecialty      string // in Spanish; printed when set
	DoctorIDNumber       string // cédula; printed when set
	Date                 string
	PatientName          string
	PatientDocument      string
	PatientAge           int
	PatientPhone         string
	MedicalHistoryNumber string // the patient's document
	Diagnosis            string
	Observations         string
	RestText             string         // days and dates, in digits and in words
	Signature            *pdfsign.Stamp // nil until the certificate is signed
}

// ExamOrderData is the model passed to exam_order_template.html.
type ExamOrderData struct {
	Letterhead      Letterhead
	TradeName       string
	DoctorName      string
	DoctorRegistry  string // professional registry (Senescyt/MSP); printed when set
	DoctorSpecialty string // in Spanish; printed when set
	DoctorIDNumber  string // cédula; printed when set
	Date            string
	Code            string // ORD-000123
	PatientName     string
	PatientDocument string
	PatientAge      int
	PatientPhone    string
	Urgent          bool
	Priority        string // "Rutina" | "Urgente"
	Diagnoses       []clinical_models.DiagnosisItem
	DestinationLab  string
	Notes           string
	Groups          []ExamOrderGroup
	Signature       *pdfsign.Stamp // nil until the order is signed
}

// ExamOrderGroup is the requested exams of one category ("Laboratorio").
type ExamOrderGroup struct {
	Category  string
	Subgroups []ExamOrderSubgroup
}

// ExamOrderSubgroup is the requested exams of one subgroup ("Hematología");
// Name is empty for exams without a subgroup.
type ExamOrderSubgroup struct {
	Name  string
	Exams []ExamOrderExam
}

// ExamOrderExam is one requested exam with its indications for the patient.
type ExamOrderExam struct {
	Name        string
	Indications string
}
