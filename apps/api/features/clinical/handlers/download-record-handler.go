package clinical_handlers

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"pengi-med-saas/core/pdfrender"
	"pengi-med-saas/core/tenantdb"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/datatypes"
	"gorm.io/gorm"

	"pengi-med-saas/core/audit"
	"pengi-med-saas/core/envelope"
	core_errors "pengi-med-saas/core/errors"
	"pengi-med-saas/core/pdfsign"
	"pengi-med-saas/core/tenantfiles"
	clinical_models "pengi-med-saas/features/clinical/models"
	clinical_templates "pengi-med-saas/features/clinical/templates"
	company_models "pengi-med-saas/features/companies/models"
	doctor_services "pengi-med-saas/features/doctors/services"
	signature_services "pengi-med-saas/features/signatures/services"
	tenant_models "pengi-med-saas/features/tenants/models"
	auth_middleware "pengi-med-saas/features/users/middleware"
)

type DownloadRecordHandler struct {
	db       *gorm.DB
	logger   *zap.Logger
	renderer *pdfrender.Renderer
	signer   *signature_services.Signer
	files    tenantfiles.Store
}

func NewDownloadRecordHandler(db *gorm.DB, logger *zap.Logger, renderer *pdfrender.Renderer, signer *signature_services.Signer, files tenantfiles.Store) *DownloadRecordHandler {
	return &DownloadRecordHandler{db: db, logger: logger, renderer: renderer, signer: signer, files: files}
}

// ─── PRESCRIPTION DOWNLOAD VIA GOTENBERG ──────────────────────────────────────

// DownloadPrescription generates and downloads a prescription PDF using Gotenberg
func (h *DownloadRecordHandler) DownloadPrescription(c *gin.Context) {
	idParam := c.Param("id")
	recordID, err := strconv.ParseUint(idParam, 10, 32)
	if err != nil {
		envelope.Write(c, envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrClinicalInvalidRequest))
		return
	}

	// 1. Fetch Medical Record
	var record clinical_models.MedicalRecord
	err = tenantdb.For(c, h.db).
		Preload("Prescription.Items").
		First(&record, recordID).Error

	if err != nil {
		envelope.Write(c, envelope.ErrorResponse(http.StatusNotFound, "error.not_found", core_errors.ErrClinicalRecordNotFound))
		return
	}

	if record.Prescription == nil || (record.Prescription.Content == "" && record.Prescription.Indications == "") {
		envelope.Write(c, envelope.ErrorResponse(http.StatusNotFound, "clinical.prescription.error.not_found", core_errors.ErrClinicalPrescriptionNotFound))
		return
	}

	// 2. Fetch Patient Data
	var patient clinical_models.Patient
	err = tenantdb.For(c, h.db).First(&patient, record.PatientID).Error
	if err != nil {
		envelope.Write(c, envelope.ErrorResponse(http.StatusNotFound, "error.not_found", core_errors.ErrClinicalPatientNotFound))
		return
	}

	audit.RecordAccess(h.db, c, "medical_records", record.ID, &record.PatientID)

	// 3. Generate PDF
	pdfBytes, err := storedOrRendered(c, h.files, record.Prescription.DocumentSignature, func() ([]byte, error) {
		return generatePrescriptionPDF(h.db, h.renderer, c, &record, &patient, nil)
	})
	if err != nil {
		envelope.Write(c, envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrClinicalReportGenerateError))
		return
	}

	// 4. Set Headers
	lastName := strings.ReplaceAll(strings.ToLower(patient.LastName), " ", "_")
	firstName := strings.ReplaceAll(strings.ToLower(patient.FirstName), " ", "_")
	dateStr := record.Date.Format("20060102")
	fileName := fmt.Sprintf("receta_%s_%s_%s.pdf", lastName, firstName, dateStr)

	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", fileName))
	c.Data(http.StatusOK, "application/pdf", pdfBytes)
}

func generatePrescriptionPDF(db *gorm.DB, renderer *pdfrender.Renderer, c *gin.Context, record *clinical_models.MedicalRecord, patient *clinical_models.Patient, stamp *pdfsign.Stamp) ([]byte, error) {
	// Attempt to find company information (for header & footer)
	var company company_models.Company
	tenantdb.For(c, db).First(&company)

	tradeName := "Consultorio Médico"
	if company.TradeName != "" {
		tradeName = company.TradeName
	}

	doctorName, doctorRegistry := documentDoctor(tenantdb.For(c, db), patient, prescriptionDoctorID(record), record.DoctorID)

	fullName := "No especificado"
	if patient.FullName != nil && *patient.FullName != "" {
		fullName = *patient.FullName
	} else {
		fullName = strings.TrimSpace(patient.FirstName + " " + patient.LastName)
	}

	// The consultation's own diagnoses; the patient's is only a fallback.
	diagnosis := diagnosesText(record.Diagnoses)
	if diagnosis == "" {
		diagnosis = patient.Diagnosis
	}
	if diagnosis == "" {
		diagnosis = "___________________________"
	}

	// The office contact data; the template hides what is empty.
	var tenant tenant_models.Tenant
	if err := db.Select("id", "address").Limit(1).Find(&tenant, tenantdb.TenantID(c)).Error; err != nil {
		return nil, err
	}
	doctorPhone := ""
	if d := doctor_services.First(tenantdb.For(c, db), prescriptionDoctorID(record), record.DoctorID, patient.DoctorID); d != nil {
		doctorPhone = strings.TrimSpace(d.Phone)
	}

	// Calculate age
	age := calculateAge(patient.BirthDate)
	if patient.BirthDate.IsZero() {
		age = 0
	}

	data := clinical_templates.PrescriptionData{
		DoctorName:          doctorName,
		DoctorRegistry:      doctorRegistry,
		Date:                record.Date.Format("02/01/2006"),
		PatientName:         fullName,
		PatientDocument:     patient.Document,
		PatientAge:          age,
		MedicalRecordID:     record.ID,
		Diagnosis:           diagnosis,
		PrescriptionContent: record.Prescription.Content,
		Indications:         prescriptionIndications(record.Prescription),
		Phone:               patient.Phone,
		DoctorPhone:         doctorPhone,
		TradeName:           tradeName,
		Address:             strings.TrimSpace(tenant.Address),
		Signature:           stamp,
	}

	return renderer.Render(tenantdb.TenantID(c), clinical_templates.Prescription, data)
}

// SignPrescription signs the record's prescription with the current user's certificate.
func (h *DownloadRecordHandler) SignPrescription(c *gin.Context) envelope.Response {
	recordID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrClinicalInvalidRequest)
	}
	var record clinical_models.MedicalRecord
	if err := tenantdb.For(c, h.db).Preload("Prescription.Items").First(&record, recordID).Error; err != nil {
		return envelope.ErrorResponse(http.StatusNotFound, "error.not_found", core_errors.ErrClinicalRecordNotFound)
	}
	if record.Prescription == nil || (record.Prescription.Content == "" && record.Prescription.Indications == "") {
		return envelope.ErrorResponse(http.StatusNotFound, "clinical.prescription.error.not_found", core_errors.ErrClinicalPrescriptionNotFound)
	}
	if record.Prescription.IsSigned() {
		return signature_services.AlreadySignedResponse()
	}
	uid, _, _ := auth_middleware.GetUserFromContext(c)
	if err := doctor_services.CanSign(tenantdb.For(c, h.db), uint(uid), prescriptionDoctorID(&record), record.DoctorID); err != nil {
		return doctorErrorResponse(h.logger, err)
	}
	var patient clinical_models.Patient
	if err := tenantdb.For(c, h.db).First(&patient, record.PatientID).Error; err != nil {
		return envelope.ErrorResponse(http.StatusNotFound, "error.not_found", core_errors.ErrClinicalPatientNotFound)
	}

	sig, err := signDocument(c, h.db, h.signer, h.files, &clinical_models.Prescription{}, "prescription", record.Prescription.ID, "Receta médica",
		func(stamp *pdfsign.Stamp) ([]byte, error) {
			return generatePrescriptionPDF(h.db, h.renderer, c, &record, &patient, stamp)
		})
	if err != nil {
		if errors.Is(err, errAlreadySigned) {
			return signature_services.AlreadySignedResponse()
		}
		h.logger.Error("Failed to sign prescription", zap.Error(err))
		return signature_services.ErrorResponse(err)
	}
	record.Prescription.DocumentSignature = sig
	return envelope.SuccessResponse(record.Prescription, "signature.document.sign.success")
}

// prescriptionIndications is the indications text a prescription prints.
// Structured prescriptions saved before the form named each medication stored
// only "dose — frequency — …" lines, so the patient couldn't tell which line
// was for which medication: those get the name added. The items are used only
// while the stored text is still what the form built from them, because
// editing a prescription changes its text and not its items.
func prescriptionIndications(p *clinical_models.Prescription) string {
	if len(p.Items) == 0 {
		return p.Indications
	}
	items := slices.Clone(p.Items) // in the order they were written
	slices.SortFunc(items, func(a, b clinical_models.PrescriptionItem) int { return cmp.Compare(a.ID, b.ID) })
	var content, legacy, named []string
	for _, item := range items {
		var parts []string
		for _, part := range []string{item.Dose, item.Frequency, item.Duration, item.Notes} {
			if part != "" {
				parts = append(parts, part)
			}
		}
		line := strings.Join(parts, " — ")
		content = append(content, item.Medication)
		legacy = append(legacy, line)
		if line == "" {
			named = append(named, item.Medication)
		} else {
			named = append(named, item.Medication+": "+line)
		}
	}
	if p.Content != strings.Join(content, "\n") || p.Indications != strings.Join(legacy, "\n") {
		return p.Indications
	}
	return strings.Join(named, "\n")
}

// diagnosesText is a record's diagnoses as one line ("J02.9 Faringitis; …"),
// or "" when it has none.
func diagnosesText(raw datatypes.JSON) string {
	var items []clinical_models.DiagnosisItem
	if len(raw) == 0 || json.Unmarshal(raw, &items) != nil {
		return ""
	}
	var out []string
	for _, d := range items {
		if text := strings.TrimSpace(d.Code + " " + d.Title); text != "" {
			out = append(out, text)
		}
	}
	return strings.Join(out, "; ")
}

// prescriptionDoctorID is the doctor stored on the record's prescription, or nil.
func prescriptionDoctorID(record *clinical_models.MedicalRecord) *uint {
	if record.Prescription == nil {
		return nil
	}
	return record.Prescription.DoctorID
}

func calculateAge(birthDate time.Time) int {
	now := time.Now()
	age := now.Year() - birthDate.Year()
	if now.Month() < birthDate.Month() ||
		(now.Month() == birthDate.Month() && now.Day() < birthDate.Day()) {
		age--
	}
	return age
}
