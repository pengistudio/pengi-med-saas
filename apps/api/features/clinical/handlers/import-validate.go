package clinical_handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"pengi-med-saas/core/ecid"
	"pengi-med-saas/core/envelope"
	core_errors "pengi-med-saas/core/errors"
	"pengi-med-saas/features/clinical/dataimport"
	clinical_dto "pengi-med-saas/features/clinical/dto"
	clinical_models "pengi-med-saas/features/clinical/models"
	subscription_middleware "pengi-med-saas/features/companies/middleware"
	company_models "pengi-med-saas/features/companies/models"
	doctor_services "pengi-med-saas/features/doctors/services"
	auth_middleware "pengi-med-saas/features/users/middleware"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// Row messages (i18n keys) of an import preview. ImportRowMessageKeys lists
// them all for the catalog test.
const (
	importMsgMissingPrefix   = "clinical.import.row.missing." // + field key
	importMsgDuplicateDB     = "clinical.import.row.duplicate.existing"
	importMsgDuplicateFile   = "clinical.import.row.duplicate.in_file"
	importMsgPatientNotFound = "clinical.import.row.patient_not_found"
	importMsgInvalidDate     = "clinical.import.row.invalid.date"
	importMsgFutureDate      = "clinical.import.row.invalid.future_date"
	importMsgNotCedula       = "clinical.import.row.warning.not_cedula"
	importMsgBirthDate       = "clinical.import.row.warning.birth_date"
	importMsgGender          = "clinical.import.row.warning.gender"
	importMsgEmail           = "clinical.import.row.warning.email"
	importMsgVitalPrefix     = "clinical.import.row.warning.vital." // + field key
)

// ImportRowMessageKeys are every message key a preview row can carry.
func ImportRowMessageKeys() []string {
	keys := []string{importMsgDuplicateDB, importMsgDuplicateFile, importMsgPatientNotFound, importMsgInvalidDate,
		importMsgFutureDate, importMsgNotCedula, importMsgBirthDate, importMsgGender, importMsgEmail}
	for _, f := range []string{dataimport.FieldDocument, dataimport.FieldFirstName, dataimport.FieldLastName,
		dataimport.FieldInstitution, dataimport.FieldDate, dataimport.FieldMotive} {
		keys = append(keys, importMsgMissingPrefix+f)
	}
	for _, f := range vitalFields {
		keys = append(keys, importMsgVitalPrefix+f)
	}
	return keys
}

var vitalFields = []string{dataimport.FieldWeight, dataimport.FieldHeight, dataimport.FieldBloodPressure,
	dataimport.FieldTemperature, dataimport.FieldHeartRate, dataimport.FieldO2Saturation}

// importValidation is the outcome of validating a file: what each row
// becomes and the rows to report.
type importValidation struct {
	total    int
	rows     []clinical_dto.ImportRowResult // rows with errors, duplicates or warnings, in file order
	patients []clinical_models.Patient      // to create (kind patients)
	records  []clinical_models.MedicalRecord
	plan     clinical_dto.ImportPlan
}

func (v *importValidation) count(status string) int {
	n := 0
	for _, r := range v.rows {
		if r.Status == status {
			n++
		}
	}
	return n
}

func (v *importValidation) valid() int { return len(v.patients) + len(v.records) }

// rejected are the rows that are not imported: errors and duplicates.
func (v *importValidation) rejected() []clinical_dto.ImportRowResult {
	out := []clinical_dto.ImportRowResult{}
	for _, r := range v.rows {
		if r.Status != clinical_dto.ImportRowWarning {
			out = append(out, r)
		}
	}
	return out
}

func (v *importValidation) preview() clinical_dto.ImportPreviewResponse {
	rows := v.rows
	if rows == nil {
		rows = []clinical_dto.ImportRowResult{}
	}
	return clinical_dto.ImportPreviewResponse{
		Total:      v.total,
		Valid:      v.valid(),
		Duplicates: v.count(clinical_dto.ImportRowDuplicate),
		Errors:     v.count(clinical_dto.ImportRowError),
		Rows:       rows,
		Plan:       v.plan,
	}
}

// rowCheck collects one row's messages; the worst status wins.
type rowCheck struct {
	errors, duplicates, warnings []string
}

func (r *rowCheck) err(key string)  { r.errors = append(r.errors, key) }
func (r *rowCheck) dup(key string)  { r.duplicates = append(r.duplicates, key) }
func (r *rowCheck) warn(key string) { r.warnings = append(r.warnings, key) }
func (r *rowCheck) skipped() bool   { return len(r.errors) > 0 || len(r.duplicates) > 0 }

// result is the row to report, if any.
func (r *rowCheck) result(number int) (clinical_dto.ImportRowResult, bool) {
	switch {
	case len(r.errors) > 0:
		return clinical_dto.ImportRowResult{Row: number, Status: clinical_dto.ImportRowError, Messages: append(r.errors, r.warnings...)}, true
	case len(r.duplicates) > 0:
		return clinical_dto.ImportRowResult{Row: number, Status: clinical_dto.ImportRowDuplicate, Messages: r.duplicates}, true
	case len(r.warnings) > 0:
		return clinical_dto.ImportRowResult{Row: number, Status: clinical_dto.ImportRowWarning, Messages: r.warnings}, true
	}
	return clinical_dto.ImportRowResult{}, false
}

// rowReader reads a row's cells through the mapping.
type rowReader struct {
	req    *importRequest
	mapped map[int]bool
}

func newRowReader(req *importRequest) rowReader {
	mapped := map[int]bool{}
	for _, col := range req.mapping {
		mapped[col] = true
	}
	return rowReader{req: req, mapped: mapped}
}

// get is the row's cell for field key ("" when the field is not mapped).
func (rr rowReader) get(row dataimport.Row, key string) string {
	col, ok := rr.req.mapping[key]
	if !ok {
		return ""
	}
	return row.Cells[col]
}

// header is the file's name of the column mapped to key.
func (rr rowReader) header(key string) string {
	if col, ok := rr.req.mapping[key]; ok {
		return rr.req.table.Headers[col]
	}
	return ""
}

// extras are the row's values in columns mapped to no field, as
// "Header: value" lines (they go to the patient's notes or the
// consultation's observation instead of being lost).
func (rr rowReader) extras(row dataimport.Row) []string {
	var lines []string
	for i, v := range row.Cells {
		if rr.mapped[i] || v == "" {
			continue
		}
		if h := rr.req.table.Headers[i]; h != "" {
			lines = append(lines, h+": "+v)
		} else {
			lines = append(lines, v)
		}
	}
	return lines
}

func joinText(parts ...string) string {
	var kept []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, "\n")
}

// validate runs the kind's validation. A non-nil response is a request-level
// error (bad mapping, doctor, database).
func (h *ImportHandler) validate(c *gin.Context, db *gorm.DB, req *importRequest) (*importValidation, *envelope.Response) {
	if req.kind == clinical_models.ImportKindPatients {
		return h.validatePatients(c, db, req)
	}
	return h.validateRecords(c, db, req)
}

func internalImportError(h *ImportHandler, msg string, err error) (*importValidation, *envelope.Response) {
	h.logger.Error(msg, zap.Error(err))
	resp := envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
	return nil, &resp
}

// patientQuota is the plan's max_patients against incoming new patients. db
// may be a transaction: every query goes through it (plans and subscriptions
// have no tenant, so the tenant-bound handle reads them as they are).
func (h *ImportHandler) patientQuota(db *gorm.DB, incoming int64) (clinical_dto.ImportPlan, error) {
	plan := clinical_dto.ImportPlan{Limit: -1, Incoming: incoming}
	if err := db.Model(&clinical_models.Patient{}).Count(&plan.Current).Error; err != nil {
		return plan, err
	}
	var company company_models.Company
	switch err := db.Select("id").First(&company).Error; {
	case err == nil:
		plan.Limit = subscription_middleware.GetPlanLimitForCompany(db, company.ID, "max_patients")
	case !errors.Is(err, gorm.ErrRecordNotFound):
		return plan, err
	}
	plan.Exceeded = plan.Limit != -1 && plan.Current+plan.Incoming > plan.Limit
	return plan, nil
}

// validatePatients: document, names and institution (column or the file's
// default) are required. A document already in the clinic or earlier in the
// file is a duplicate, skipped; existing patients are never updated. A
// document that is not a valid cédula only warns (it may be a passport).
func (h *ImportHandler) validatePatients(c *gin.Context, db *gorm.DB, req *importRequest) (*importValidation, *envelope.Response) {
	defaultInstitution := strings.TrimSpace(req.defaults.Institution)
	if _, ok := req.mapping[dataimport.FieldInstitution]; !ok && defaultInstitution == "" {
		resp := envelope.ErrorResponse(http.StatusBadRequest, "clinical.import.mapping.institution_missing", core_errors.ErrClinicalImportInvalidMapping)
		return nil, &resp
	}

	var documents []string
	if err := db.Model(&clinical_models.Patient{}).Pluck("document", &documents).Error; err != nil {
		return internalImportError(h, "Failed to load patient documents", err)
	}
	existing := make(map[string]bool, len(documents))
	for _, d := range documents {
		existing[dataimport.NormalizeDocument(d)] = true
	}

	rr := newRowReader(req)
	today := dataimport.DayKey(time.Now())
	v := &importValidation{total: len(req.table.Rows)}
	inFile := map[string]bool{}
	for _, row := range req.table.Rows {
		var check rowCheck
		document := dataimport.NormalizeDocument(rr.get(row, dataimport.FieldDocument))
		firstName := rr.get(row, dataimport.FieldFirstName)
		lastName := rr.get(row, dataimport.FieldLastName)
		institution := rr.get(row, dataimport.FieldInstitution)
		if institution == "" {
			institution = defaultInstitution
		}
		for key, value := range map[string]string{
			dataimport.FieldDocument: document, dataimport.FieldFirstName: firstName,
			dataimport.FieldLastName: lastName, dataimport.FieldInstitution: institution,
		} {
			if value == "" {
				check.err(importMsgMissingPrefix + key)
			}
		}
		sort.Strings(check.errors) // map order is random
		if document != "" {
			switch {
			case existing[document]:
				check.dup(importMsgDuplicateDB)
			case inFile[document]:
				check.dup(importMsgDuplicateFile)
			}
			if !ecid.ValidCedula(document) {
				check.warn(importMsgNotCedula)
			}
		}

		patient := clinical_models.Patient{
			Document:    document,
			FirstName:   firstName,
			LastName:    lastName,
			Institution: institution,
			Phone:       dataimport.NormalizePhone(rr.get(row, dataimport.FieldPhone)),
			Insurance:   rr.get(row, dataimport.FieldInsurance),
			APP:         rr.get(row, dataimport.FieldAPP),
			APF:         rr.get(row, dataimport.FieldAPF),
			APQX:        rr.get(row, dataimport.FieldAPQX),
			Notes:       joinText(append([]string{rr.get(row, dataimport.FieldNotes)}, rr.extras(row)...)...),
		}
		fullName := firstName + " " + lastName
		patient.FullName = &fullName
		if raw := rr.get(row, dataimport.FieldBirthDate); raw != "" {
			if t, ok := dataimport.ParseDate(raw); ok && dataimport.DayKey(t) <= today {
				patient.BirthDate = t
			} else {
				check.warn(importMsgBirthDate)
			}
		}
		if raw := rr.get(row, dataimport.FieldGender); raw != "" {
			if g, ok := dataimport.ParseGender(raw); ok {
				patient.Gender = g
			} else {
				check.warn(importMsgGender)
			}
		}
		if raw := rr.get(row, dataimport.FieldEmail); raw != "" {
			if strings.Contains(raw, "@") && !strings.ContainsAny(raw, " ,;") {
				patient.Email = raw
			} else {
				check.warn(importMsgEmail)
			}
		}
		if items := dataimport.SplitList(rr.get(row, dataimport.FieldAllergies)); len(items) > 0 {
			raw, _ := json.Marshal(items)
			patient.Allergies = string(raw)
		}

		if result, ok := check.result(row.Number); ok {
			v.rows = append(v.rows, result)
		}
		if check.skipped() {
			continue
		}
		inFile[document] = true
		v.patients = append(v.patients, patient)
	}

	plan, err := h.patientQuota(db, int64(len(v.patients)))
	if err != nil {
		return internalImportError(h, "Failed to check the patient quota", err)
	}
	v.plan = plan
	return v, nil
}

// recordKey identifies a consultation for duplicates: same patient, same day,
// same motive.
func recordKey(patientID uint, date time.Time, motive string) string {
	return strings.Join([]string{strconv.FormatUint(uint64(patientID), 10), dataimport.DayKey(date), dataimport.NormalizeText(motive)}, "|")
}

// validateRecords: document, date and motive are required, and the document
// must be a patient of the clinic (any patient, not only imported ones). The
// same patient, day and motive already saved or earlier in the file is a
// duplicate. Each row becomes a consultation with its SOAP; vital signs that
// don't parse are left out with a warning.
func (h *ImportHandler) validateRecords(c *gin.Context, db *gorm.DB, req *importRequest) (*importValidation, *envelope.Response) {
	doctorID, err := doctor_services.Resolve(c, db, doctor_services.Choice{Requested: req.defaults.DoctorID, Policy: doctor_services.Optional})
	if err != nil {
		resp := doctorErrorResponse(h.logger, err)
		return nil, &resp
	}
	var createdBy *uint
	if uid, _, ok := auth_middleware.GetUserFromContext(c); ok {
		id := uint(uid)
		createdBy = &id
	}

	var patients []clinical_models.Patient
	if err := db.Select("id", "document").Order("id").Find(&patients).Error; err != nil {
		return internalImportError(h, "Failed to load patients", err)
	}
	patientByDocument := make(map[string]uint, len(patients))
	for _, p := range patients {
		if d := dataimport.NormalizeDocument(p.Document); d != "" {
			if _, seen := patientByDocument[d]; !seen {
				patientByDocument[d] = p.ID
			}
		}
	}

	// The file's patients and diagnosis codes, to load what they need at once.
	rr := newRowReader(req)
	patientIDs := map[uint]bool{}
	var codes []string
	for _, row := range req.table.Rows {
		if id, ok := patientByDocument[dataimport.NormalizeDocument(rr.get(row, dataimport.FieldDocument))]; ok {
			patientIDs[id] = true
		}
		for _, part := range strings.Split(rr.get(row, dataimport.FieldDiagnosis), ";") {
			if code := dataimport.ICD10Category(part); code != "" {
				codes = append(codes, code)
			}
		}
	}
	existing := map[string]bool{}
	hasRecords := map[uint]bool{}
	if len(patientIDs) > 0 {
		ids := make([]uint, 0, len(patientIDs))
		for id := range patientIDs {
			ids = append(ids, id)
		}
		var saved []clinical_models.MedicalRecord
		if err := db.Select("patient_id", "date", "motive").Where("patient_id IN ?", ids).Find(&saved).Error; err != nil {
			return internalImportError(h, "Failed to load medical records", err)
		}
		for _, r := range saved {
			existing[recordKey(r.PatientID, r.Date, r.Motive)] = true
			hasRecords[r.PatientID] = true
		}
	}
	titles := map[string]string{}
	if len(codes) > 0 {
		var catalog []clinical_models.Cie10Code
		if err := db.Where("code IN ?", codes).Find(&catalog).Error; err != nil {
			return internalImportError(h, "Failed to load CIE-10 codes", err)
		}
		for _, cie := range catalog {
			titles[cie.Code] = cie.Title
		}
	}

	today := dataimport.DayKey(time.Now())
	v := &importValidation{total: len(req.table.Rows), plan: clinical_dto.ImportPlan{Limit: -1}}
	inFile := map[string]bool{}
	for _, row := range req.table.Rows {
		var check rowCheck
		document := dataimport.NormalizeDocument(rr.get(row, dataimport.FieldDocument))
		rawDate := rr.get(row, dataimport.FieldDate)
		motive := rr.get(row, dataimport.FieldMotive)
		if document == "" {
			check.err(importMsgMissingPrefix + dataimport.FieldDocument)
		}
		if rawDate == "" {
			check.err(importMsgMissingPrefix + dataimport.FieldDate)
		}
		if motive == "" {
			check.err(importMsgMissingPrefix + dataimport.FieldMotive)
		}
		patientID, found := patientByDocument[document]
		if document != "" && !found {
			check.err(importMsgPatientNotFound)
		}
		date, dateOK := dataimport.ParseDate(rawDate)
		switch {
		case rawDate != "" && !dateOK:
			check.err(importMsgInvalidDate)
		case dateOK && dataimport.DayKey(date) > today:
			check.err(importMsgFutureDate)
		}
		var key string
		if !check.skipped() {
			key = recordKey(patientID, date, motive)
			switch {
			case existing[key]:
				check.dup(importMsgDuplicateDB)
			case inFile[key]:
				check.dup(importMsgDuplicateFile)
			}
		}

		diagnoses := []clinical_models.DiagnosisItem{}
		var assessment []string
		for _, part := range strings.Split(rr.get(row, dataimport.FieldDiagnosis), ";") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			code := dataimport.ICD10Category(part)
			if title, ok := titles[code]; ok {
				diagnoses = append(diagnoses, clinical_models.DiagnosisItem{Code: code, Title: title})
			} else {
				assessment = append(assessment, part)
			}
		}
		diagnosesJSON, _ := json.Marshal(diagnoses)

		plan := rr.get(row, dataimport.FieldPlan)
		if p := rr.get(row, dataimport.FieldPrescription); p != "" {
			if hd := rr.header(dataimport.FieldPrescription); hd != "" {
				p = hd + ": " + p
			}
			plan = joinText(plan, p)
		}

		record := clinical_models.MedicalRecord{
			Date:            date,
			Motive:          motive,
			Observation:     joinText(append([]string{rr.get(row, dataimport.FieldObservation)}, rr.extras(row)...)...),
			PatientID:       patientID,
			DoctorID:        doctorID,
			CreatedByUserID: createdBy,
			SOAPRecord: clinical_models.SOAPRecord{
				Subjective: rr.get(row, dataimport.FieldSubjective),
				Objective:  rr.get(row, dataimport.FieldObjective),
				Assessment: strings.Join(assessment, "\n"),
				Plan:       plan,
			},
			Diagnoses: diagnosesJSON,
			VisitType: "followup",
		}
		record.VitalSigns = readVitalSigns(rr, row, &check)

		if result, ok := check.result(row.Number); ok {
			v.rows = append(v.rows, result)
		}
		if check.skipped() {
			continue
		}
		inFile[key] = true
		v.records = append(v.records, record)
	}

	// The oldest imported consultation of a patient with none saved is the
	// first visit; the rest are follow-ups.
	first := map[uint]int{}
	for i, r := range v.records {
		if hasRecords[r.PatientID] {
			continue
		}
		if j, ok := first[r.PatientID]; !ok || r.Date.Before(v.records[j].Date) {
			first[r.PatientID] = i
		}
	}
	for _, i := range first {
		v.records[i].VisitType = "first"
	}
	v.plan.Incoming = int64(len(v.records))
	return v, nil
}

// readVitalSigns reads the row's vital signs; each one that doesn't parse or
// is out of range is left out with a warning. nil when there are none.
func readVitalSigns(rr rowReader, row dataimport.Row, check *rowCheck) *clinical_models.VitalSigns {
	var vs clinical_models.VitalSigns
	found := false
	number := func(key string, min, max float64) *float64 {
		raw := rr.get(row, key)
		if raw == "" {
			return nil
		}
		n, ok := dataimport.ParseNumber(raw)
		if ok && key == dataimport.FieldHeight && n > 0 && n < 3 {
			n *= 100 // meters
		}
		if !ok || n < min || n > max {
			check.warn(importMsgVitalPrefix + key)
			return nil
		}
		found = true
		return &n
	}
	whole := func(key string, min, max float64) *uint {
		n := number(key, min, max)
		if n == nil {
			return nil
		}
		u := uint(*n + 0.5)
		return &u
	}
	vs.Weight = number(dataimport.FieldWeight, 0.2, 400)
	vs.Height = number(dataimport.FieldHeight, 20, 260)
	vs.Temperature = number(dataimport.FieldTemperature, 25, 45)
	vs.HeartRate = whole(dataimport.FieldHeartRate, 20, 300)
	vs.O2Saturation = whole(dataimport.FieldO2Saturation, 40, 100)
	if raw := rr.get(row, dataimport.FieldBloodPressure); raw != "" {
		if bp, ok := dataimport.ParseBloodPressure(raw); ok {
			vs.BloodPressure = bp
			found = true
		} else {
			check.warn(importMsgVitalPrefix + dataimport.FieldBloodPressure)
		}
	}
	if !found {
		return nil
	}
	return &vs
}
