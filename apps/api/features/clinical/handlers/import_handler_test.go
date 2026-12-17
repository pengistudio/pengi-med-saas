package clinical_handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"pengi-med-saas/core/envelope"
	"pengi-med-saas/features/clinical/dataimport"
	clinical_dto "pengi-med-saas/features/clinical/dto"
	clinical_models "pengi-med-saas/features/clinical/models"
	company_models "pengi-med-saas/features/companies/models"
	doctor_models "pengi-med-saas/features/doctors/models"
	tenant_models "pengi-med-saas/features/tenants/models"
	i18n_messages "pengi-med-saas/i18n/messages"
	"pengi-med-saas/testutils"

	agenda_models "pengi-med-saas/features/agenda/models"
	ai_models "pengi-med-saas/features/ai/models"
	billing_models "pengi-med-saas/features/billing/models"
	portal_models "pengi-med-saas/features/portal/models"
	waitlist_models "pengi-med-saas/features/waitlist/models"
	whatsapp_models "pengi-med-saas/features/whatsapp/models"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
	"go.uber.org/zap"
	"golang.org/x/text/encoding/charmap"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// importUserID is the user who imports in these tests.
const importUserID = 7

type importFixture struct {
	t          *testing.T
	db         *gorm.DB
	h          *ImportHandler
	own, other tenant_models.Tenant
}

func newImportFixture(t *testing.T) *importFixture {
	t.Helper()
	db := testutils.SetupTestDB(t, &doctor_models.Doctor{}, &tenant_models.Tenant{}, &clinical_models.ImportBatch{},
		&clinical_models.Patient{}, &clinical_models.MedicalRecord{}, &clinical_models.SOAPRecord{}, &clinical_models.VitalSigns{},
		&clinical_models.Prescription{}, &clinical_models.Appointment{}, &clinical_models.PatientAttachment{},
		&clinical_models.ExamOrder{}, &clinical_models.MedicalReport{}, &clinical_models.MedicalCertificate{},
		&clinical_models.Cie10Code{}, &billing_models.Invoice{}, &clinical_models.MedicalRecordDraft{},
		&agenda_models.AppointmentType{}, &portal_models.AppointmentRequest{}, &portal_models.PortalLoginCode{}, &portal_models.PortalRefreshToken{},
		&waitlist_models.WaitlistEntry{}, &whatsapp_models.WhatsAppConversation{}, &whatsapp_models.WhatsAppMessage{}, &ai_models.AISummary{},
		&company_models.Company{}, &company_models.Plan{}, &company_models.Subscription{})
	f := &importFixture{t: t, db: db, h: NewImportHandler(db, zap.NewNop())}
	now := time.Now().UnixNano()
	for i, tenant := range []*tenant_models.Tenant{&f.own, &f.other} {
		*tenant = tenant_models.Tenant{Name: fmt.Sprintf("Clinic %d", i), Slug: fmt.Sprintf("imp-%d-%d", i, now), DisplayToken: fmt.Sprintf("tok-imp-%d-%d", i, now)}
		f.create(tenant)
	}
	return f
}

func (f *importFixture) create(v any) {
	f.t.Helper()
	if err := f.db.Create(v).Error; err != nil {
		f.t.Fatalf("create %T: %v", v, err)
	}
}

func (f *importFixture) patient(tenantID uint, document string) clinical_models.Patient {
	f.t.Helper()
	p := clinical_models.Patient{TenantID: tenantID, Document: document, FirstName: "Paciente", LastName: document, Institution: "H"}
	f.create(&p)
	return p
}

// ctx is a request of a member of tenantID with body.
func (f *importFixture) ctx(tenantID uint, method string, body *bytes.Buffer, contentType string) (*gin.Context, *httptest.ResponseRecorder) {
	c, w := testutils.NewGinContext(tenantID, importUserID)
	c.Set("user_id", int64(importUserID))
	c.Set("username", "Dra. Admin")
	if body == nil {
		body = &bytes.Buffer{}
	}
	c.Request = httptest.NewRequest(method, "/", body)
	if contentType != "" {
		c.Request.Header.Set("Content-Type", contentType)
	}
	return c, w
}

// form is a multipart import request.
type form struct {
	kind     string
	fileName string
	data     []byte
	mapping  map[string]int
	defaults map[string]any
}

func (f *importFixture) call(tenantID uint, handler func(*gin.Context) envelope.Response, req form) envelope.Response {
	f.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("kind", req.kind)
	if req.mapping != nil {
		raw, _ := json.Marshal(req.mapping)
		_ = mw.WriteField("mapping", string(raw))
	}
	if req.defaults != nil {
		raw, _ := json.Marshal(req.defaults)
		_ = mw.WriteField("defaults", string(raw))
	}
	part, _ := mw.CreateFormFile("file", req.fileName)
	_, _ = part.Write(req.data)
	_ = mw.Close()
	c, _ := f.ctx(tenantID, http.MethodPost, &body, mw.FormDataContentType())
	return handler(c)
}

func (f *importFixture) undo(tenantID, batchID uint) envelope.Response {
	c, _ := f.ctx(tenantID, http.MethodDelete, nil, "")
	c.Params = gin.Params{{Key: "id", Value: fmt.Sprint(batchID)}}
	return f.h.UndoImport(c)
}

func mustOK(t *testing.T, resp envelope.Response) {
	t.Helper()
	if resp.Code != http.StatusOK {
		t.Fatalf("code = %d (%s), want 200", resp.Code, resp.Message)
	}
}

// cedula completes 9 digits with the cédula check digit.
func cedula(first9 string) string {
	sum := 0
	for i := 0; i < 9; i++ {
		v := int(first9[i] - '0')
		if i%2 == 0 {
			if v *= 2; v > 9 {
				v -= 9
			}
		}
		sum += v
	}
	return fmt.Sprintf("%s%d", first9, (10-sum%10)%10)
}

// win1252CSV is text as Excel in Spanish saves "CSV": Windows-1252, ";".
func win1252CSV(t *testing.T, lines ...string) []byte {
	t.Helper()
	data, err := charmap.Windows1252.NewEncoder().Bytes([]byte(strings.Join(lines, "\r\n") + "\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func rowsByNumber(rows []clinical_dto.ImportRowResult) map[int]clinical_dto.ImportRowResult {
	out := map[int]clinical_dto.ImportRowResult{}
	for _, r := range rows {
		out[r.Row] = r
	}
	return out
}

func hasMessage(r clinical_dto.ImportRowResult, key string) bool {
	for _, m := range r.Messages {
		if m == key {
			return true
		}
	}
	return false
}

// ─── Patients ────────────────────────────────────────────────────────────────

func TestImportPatients_PreviewConfirmAndReupload(t *testing.T) {
	f := newImportFixture(t)
	guayas := cedula("091234567")
	existing := cedula("171234567")
	f.patient(f.own.ID, existing)
	file := win1252CSV(t,
		"Cédula;Nombres;Apellidos;Fecha de nacimiento;Sexo;Alergias;Ciudad",
		guayas[1:]+";María José;Peña Ñúñez;05/03/1990;F;penicilina, polen;Quito", // row 2: leading zero lost by Excel
		"AB123456;John;Smith;;x;;",                         // row 3: passport + unknown sex (warnings)
		guayas+";María;Duplicada;;;;",                      // row 4: repeats row 2
		"0102030405;Sin;;;;;",                              // row 5: no last name
		existing[:9]+"-"+existing[9:]+";Ya;Registrado;;;;", // row 6: already a patient
	)

	inspect := f.call(f.own.ID, f.h.Inspect, form{kind: "patients", fileName: "pacientes.csv", data: file})
	mustOK(t, inspect)
	ins := inspect.Data.(clinical_dto.ImportInspectResponse)
	if ins.TotalRows != 5 || ins.Headers[1] != "Nombres" || ins.Sample[0][2] != "Peña Ñúñez" {
		t.Fatalf("inspect = %+v", ins)
	}
	mapping := map[string]int(ins.Suggested)
	for k, v := range map[string]int{"document": 0, "first_name": 1, "last_name": 2, "birth_date": 3, "gender": 4, "allergies": 5} {
		if mapping[k] != v {
			t.Fatalf("suggested[%s] = %d, want %d (%v)", k, mapping[k], v, mapping)
		}
	}
	req := form{kind: "patients", fileName: "pacientes.csv", data: file, mapping: mapping, defaults: map[string]any{"institution": "Particular"}}

	preview := f.call(f.own.ID, f.h.Preview, req)
	mustOK(t, preview)
	p := preview.Data.(clinical_dto.ImportPreviewResponse)
	if p.Total != 5 || p.Valid != 2 || p.Duplicates != 2 || p.Errors != 1 {
		t.Fatalf("preview counts = %+v", p)
	}
	if p.Plan.Limit != -1 || p.Plan.Current != 1 || p.Plan.Incoming != 2 || p.Plan.Exceeded {
		t.Errorf("plan = %+v", p.Plan)
	}
	rows := rowsByNumber(p.Rows)
	if _, listed := rows[2]; listed {
		t.Errorf("a clean row was listed: %+v", rows[2])
	}
	if r := rows[3]; r.Status != "warning" || !hasMessage(r, "clinical.import.row.warning.not_cedula") || !hasMessage(r, "clinical.import.row.warning.gender") {
		t.Errorf("row 3 = %+v", r)
	}
	if r := rows[4]; r.Status != "duplicate" || !hasMessage(r, "clinical.import.row.duplicate.in_file") {
		t.Errorf("row 4 = %+v", r)
	}
	if r := rows[5]; r.Status != "error" || !hasMessage(r, "clinical.import.row.missing.last_name") {
		t.Errorf("row 5 = %+v", r)
	}
	if r := rows[6]; r.Status != "duplicate" || !hasMessage(r, "clinical.import.row.duplicate.existing") {
		t.Errorf("row 6 = %+v", r)
	}
	var count int64
	f.db.Model(&clinical_models.Patient{}).Where("tenant_id = ?", f.own.ID).Count(&count)
	if count != 1 {
		t.Fatalf("preview saved patients: %d", count)
	}

	confirm := f.call(f.own.ID, f.h.Confirm, req)
	mustOK(t, confirm)
	res := confirm.Data.(clinical_dto.ImportConfirmResponse)
	if res.Batch.ID == 0 || res.Batch.Imported != 2 || res.Batch.Skipped != 3 || res.Batch.UserID != importUserID || res.Batch.UserName != "Dra. Admin" || res.Batch.FileName != "pacientes.csv" {
		t.Errorf("batch = %+v", res.Batch)
	}
	if len(res.Rejected) != 3 {
		t.Errorf("rejected = %+v, want rows 4, 5, 6", res.Rejected)
	}

	var imported []clinical_models.Patient
	f.db.Where("import_id = ?", res.Batch.ID).Order("id").Find(&imported)
	if len(imported) != 2 {
		t.Fatalf("imported patients = %d, want 2", len(imported))
	}
	maria := imported[0]
	if maria.TenantID != f.own.ID || maria.Document != guayas || maria.FirstName != "María José" || maria.LastName != "Peña Ñúñez" ||
		maria.Institution != "Particular" || maria.Gender != "F" || maria.Allergies != `["penicilina","polen"]` {
		t.Errorf("patient = %+v", maria)
	}
	if maria.FullName == nil || *maria.FullName != "María José Peña Ñúñez" {
		t.Errorf("full name = %v", maria.FullName)
	}
	if dataimport.DayKey(maria.BirthDate) != "1990-03-05" || maria.BirthDate.UTC().Format(time.DateOnly) != "1990-03-05" {
		t.Errorf("birth date = %v, want 1990-03-05 with no day shift", maria.BirthDate)
	}
	if !strings.Contains(maria.Notes, "Ciudad: Quito") {
		t.Errorf("unmapped column not in notes: %q", maria.Notes)
	}
	for _, p := range imported {
		if p.WhatsAppOptIn || !p.FollowUpEnabled {
			t.Errorf("patient %s: whatsapp_opt_in=%v follow_up_enabled=%v", p.Document, p.WhatsAppOptIn, p.FollowUpEnabled)
		}
	}

	// The same file again: everything is already there.
	again := f.call(f.own.ID, f.h.Confirm, req)
	if again.Code != http.StatusBadRequest {
		t.Fatalf("re-upload code = %d, want 400 (nothing to import)", again.Code)
	}
	again = f.call(f.own.ID, f.h.Preview, req)
	mustOK(t, again)
	if p := again.Data.(clinical_dto.ImportPreviewResponse); p.Valid != 0 || p.Duplicates != 4 || p.Errors != 1 {
		t.Errorf("re-upload preview = %+v", p)
	}
	f.db.Model(&clinical_models.Patient{}).Where("tenant_id = ?", f.own.ID).Count(&count)
	if count != 3 {
		t.Errorf("patients = %d after re-upload, want 3", count)
	}
	var batches int64
	f.db.Model(&clinical_models.ImportBatch{}).Count(&batches)
	if batches != 1 {
		t.Errorf("batches = %d, want 1", batches)
	}
}

func TestImportPatients_OverPlanLimitSavesNothing(t *testing.T) {
	f := newImportFixture(t)
	plan := company_models.Plan{Name: "Small", Code: fmt.Sprintf("SMALL-%d", time.Now().UnixNano()), Properties: datatypes.JSONMap{"max_patients": 2}}
	f.create(&plan)
	company := company_models.Company{LegalName: "Clinic", TradeName: "Clinic", PlanCode: plan.Code, TenantID: f.own.ID}
	f.create(&company)
	f.create(&company_models.Subscription{CompanyID: company.ID, PlanCode: plan.Code, Status: "active", ExpiresAt: time.Now().AddDate(0, 1, 0)})
	f.patient(f.own.ID, "P-1")

	req := form{kind: "patients", fileName: "p.csv", data: []byte("documento,nombres,apellidos,institucion\nA1,Ana,Uno,H\nA2,Beto,Dos,H\n"),
		mapping: map[string]int{"document": 0, "first_name": 1, "last_name": 2, "institution": 3}}
	preview := f.call(f.own.ID, f.h.Preview, req)
	mustOK(t, preview)
	if p := preview.Data.(clinical_dto.ImportPreviewResponse).Plan; p.Limit != 2 || p.Current != 1 || p.Incoming != 2 || !p.Exceeded {
		t.Errorf("plan = %+v, want exceeded", p)
	}

	if resp := f.call(f.own.ID, f.h.Confirm, req); resp.Code != http.StatusForbidden {
		t.Fatalf("confirm code = %d, want 403", resp.Code)
	}
	var patients, batches int64
	f.db.Model(&clinical_models.Patient{}).Where("tenant_id = ?", f.own.ID).Count(&patients)
	f.db.Model(&clinical_models.ImportBatch{}).Count(&batches)
	if patients != 1 || batches != 0 {
		t.Errorf("patients = %d, batches = %d after a refused import, want 1 and 0", patients, batches)
	}
}

func TestImport_RequestValidation(t *testing.T) {
	f := newImportFixture(t)
	csv := []byte("documento,nombres,apellidos\nA1,Ana,Uno\n")
	cases := map[string]struct {
		req  form
		want int
	}{
		"bad kind":           {form{kind: "invoices", fileName: "p.csv", data: csv, mapping: map[string]int{}}, 400},
		"unsupported file":   {form{kind: "patients", fileName: "p.xls", data: csv, mapping: map[string]int{}}, 400},
		"column out of file": {form{kind: "patients", fileName: "p.csv", data: csv, mapping: map[string]int{"document": 0, "first_name": 1, "last_name": 9}}, 400},
		"unknown field":      {form{kind: "patients", fileName: "p.csv", data: csv, mapping: map[string]int{"document": 0, "first_name": 1, "last_name": 2, "salary": 2}}, 400},
		"required unmapped":  {form{kind: "patients", fileName: "p.csv", data: csv, mapping: map[string]int{"document": 0, "first_name": 1}}, 400},
		"no institution":     {form{kind: "patients", fileName: "p.csv", data: csv, mapping: map[string]int{"document": 0, "first_name": 1, "last_name": 2}}, 400},
		"column used twice":  {form{kind: "patients", fileName: "p.csv", data: csv, mapping: map[string]int{"document": 0, "first_name": 1, "last_name": 1}}, 400},
		"too large":          {form{kind: "patients", fileName: "p.csv", data: bytes.Repeat([]byte("a"), dataimport.MaxFileSize+1), mapping: map[string]int{}}, 413},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if resp := f.call(f.own.ID, f.h.Preview, tc.req); resp.Code != tc.want {
				t.Fatalf("code = %d (%s), want %d", resp.Code, resp.Message, tc.want)
			}
		})
	}
}

// ─── Consultations ───────────────────────────────────────────────────────────

func TestImportRecords_PreviewConfirmAndReupload(t *testing.T) {
	f := newImportFixture(t)
	f.create(&doctor_models.Doctor{TenantID: f.own.ID, FullName: "Dra. Única", Specialty: "general_medicine", Active: true})
	f.create(&clinical_models.Cie10Code{Code: "J45", Title: "Asma"})
	seen := f.patient(f.own.ID, "D1") // already has a consultation
	f.create(&clinical_models.MedicalRecord{TenantID: f.own.ID, PatientID: seen.ID, Date: time.Date(2024, 1, 10, 12, 0, 0, 0, dataimport.Location), Motive: "Control", NextAppointmentStatus: "pending"})
	fresh := f.patient(f.own.ID, "D2") // no consultation yet
	stranger := f.patient(f.other.ID, "D3")

	file := win1252CSV(t,
		"Cédula;Fecha;Motivo;Diagnóstico;Tratamiento;Receta;Peso;Presión arterial;Temperatura;Médico tratante",
		"D2;15/01/2024;Dolor de cabeza;\"J45.9 Asma; Cefalea tensional\";Reposo;Paracetamol 500 mg;70,5;120/80;abc;Dr. Pérez", // row 2
		"D2;2023-12-01;Control;;;;;;;",                 // row 3: oldest of D2 -> first visit
		"D1;10/01/2024;control;;;;;;;",                 // row 4: already saved
		"D2;15/01/2024;Dolor de cabeza ;;;;;;;",        // row 5: repeats row 2
		stranger.Document+";15/01/2024;Control;;;;;;;", // row 6: another clinic's patient
		"D2;01/01/2999;Control;;;;;;;",                 // row 7: future
		"D2;32/13/2024;Control;;;;;;;",                 // row 8: not a date
	)
	mapping := map[string]int{"document": 0, "date": 1, "motive": 2, "diagnosis": 3, "plan": 4, "prescription": 5, "weight": 6, "blood_pressure": 7, "temperature": 8}
	req := form{kind: "records", fileName: "consultas.csv", data: file, mapping: mapping}

	preview := f.call(f.own.ID, f.h.Preview, req)
	mustOK(t, preview)
	p := preview.Data.(clinical_dto.ImportPreviewResponse)
	if p.Total != 7 || p.Valid != 2 || p.Duplicates != 2 || p.Errors != 3 || p.Plan.Limit != -1 {
		t.Fatalf("preview = %+v", p)
	}
	rows := rowsByNumber(p.Rows)
	for n, key := range map[int]string{
		2: "clinical.import.row.warning.vital.temperature",
		4: "clinical.import.row.duplicate.existing",
		5: "clinical.import.row.duplicate.in_file",
		6: "clinical.import.row.patient_not_found",
		7: "clinical.import.row.invalid.future_date",
		8: "clinical.import.row.invalid.date",
	} {
		if !hasMessage(rows[n], key) {
			t.Errorf("row %d = %+v, want %s", n, rows[n], key)
		}
	}

	confirm := f.call(f.own.ID, f.h.Confirm, req)
	mustOK(t, confirm)
	batch := confirm.Data.(clinical_dto.ImportConfirmResponse).Batch

	var records []clinical_models.MedicalRecord
	f.db.Preload("SOAPRecord").Preload("VitalSigns").Where("import_id = ?", batch.ID).Order("date").Find(&records)
	if len(records) != 2 {
		t.Fatalf("imported records = %d, want 2", len(records))
	}
	first, headache := records[0], records[1]
	for _, r := range records {
		if r.PatientID != fresh.ID || r.TenantID != f.own.ID || r.NextAppointmentStatus != "" || r.NextAppointmentDate != nil || r.AppointmentID != nil {
			t.Errorf("record = %+v, want D2's, with no next-appointment state", r)
		}
		if r.CreatedByUserID == nil || *r.CreatedByUserID != importUserID || r.DoctorID == nil {
			t.Errorf("record created_by=%v doctor=%v", r.CreatedByUserID, r.DoctorID)
		}
	}
	if first.VisitType != "first" || headache.VisitType != "followup" {
		t.Errorf("visit types = %s, %s; want first, followup", first.VisitType, headache.VisitType)
	}
	if dataimport.DayKey(headache.Date) != "2024-01-15" || headache.Date.UTC().Format(time.DateOnly) != "2024-01-15" {
		t.Errorf("date = %v, want 2024-01-15 with no day shift", headache.Date)
	}
	var dx []clinical_models.DiagnosisItem
	_ = json.Unmarshal(headache.Diagnoses, &dx)
	if len(dx) != 1 || dx[0].Code != "J45" || dx[0].Title != "Asma" {
		t.Errorf("diagnoses = %s", headache.Diagnoses)
	}
	soap := headache.SOAPRecord
	if soap.Assessment != "Cefalea tensional" || !strings.Contains(soap.Plan, "Reposo") || !strings.Contains(soap.Plan, "Receta: Paracetamol 500 mg") {
		t.Errorf("soap = %+v", soap)
	}
	if !strings.Contains(headache.Observation, "Médico tratante: Dr. Pérez") {
		t.Errorf("unmapped column not in observation: %q", headache.Observation)
	}
	vs := headache.VitalSigns
	if vs == nil || vs.Weight == nil || *vs.Weight != 70.5 || vs.BloodPressure != "120/80" || vs.Temperature != nil {
		t.Errorf("vital signs = %+v", vs)
	}
	if first.VitalSigns != nil {
		t.Errorf("a row without vital signs got some: %+v", first.VitalSigns)
	}

	// An imported patient's follow-up stays off: no badge in the list.
	var patient clinical_models.Patient
	f.db.First(&patient, fresh.ID)
	list := []clinical_models.Patient{patient}
	if err := newFollowUpSQL(f.db, time.Now()).fill(f.db, list); err != nil {
		t.Fatal(err)
	}
	if list[0].FollowUpState != clinical_models.FollowUpStateOff {
		t.Errorf("follow-up state = %q, want off", list[0].FollowUpState)
	}

	// The same file again: nothing new.
	if resp := f.call(f.own.ID, f.h.Confirm, req); resp.Code != http.StatusBadRequest {
		t.Fatalf("re-upload code = %d, want 400", resp.Code)
	}
	var total int64
	f.db.Model(&clinical_models.MedicalRecord{}).Where("tenant_id = ?", f.own.ID).Count(&total)
	if total != 3 {
		t.Errorf("records = %d, want 3", total)
	}
	var appointments int64
	f.db.Model(&clinical_models.Appointment{}).Count(&appointments)
	if appointments != 0 {
		t.Errorf("the import created %d appointments", appointments)
	}
}

// ─── Tenant isolation ────────────────────────────────────────────────────────

func TestImport_TenantIsolation(t *testing.T) {
	f := newImportFixture(t)
	shared := cedula("171234567")
	theirs := f.patient(f.other.ID, shared)

	// Another clinic's patient is neither a duplicate nor a link target.
	patients := form{kind: "patients", fileName: "p.csv", data: []byte("documento,nombres,apellidos\n" + shared + ",Ana,Mía\n"),
		mapping: map[string]int{"document": 0, "first_name": 1, "last_name": 2}, defaults: map[string]any{"institution": "H"}}
	resp := f.call(f.own.ID, f.h.Confirm, patients)
	mustOK(t, resp)
	ownBatch := resp.Data.(clinical_dto.ImportConfirmResponse).Batch
	var mine clinical_models.Patient
	f.db.Where("import_id = ?", ownBatch.ID).First(&mine)
	if mine.TenantID != f.own.ID {
		t.Fatalf("imported patient tenant = %d", mine.TenantID)
	}

	records := form{kind: "records", fileName: "r.csv", data: []byte("documento,fecha,motivo\n" + shared + ",15/01/2024,Control\n"),
		mapping: map[string]int{"document": 0, "date": 1, "motive": 2}}
	resp = f.call(f.own.ID, f.h.Confirm, records)
	mustOK(t, resp)
	var rec clinical_models.MedicalRecord
	f.db.Where("import_id = ?", resp.Data.(clinical_dto.ImportConfirmResponse).Batch.ID).First(&rec)
	if rec.PatientID != mine.ID || rec.TenantID != f.own.ID {
		t.Fatalf("record linked to patient %d (tenant %d), want own patient %d", rec.PatientID, rec.TenantID, mine.ID)
	}
	var theirRecords int64
	f.db.Model(&clinical_models.MedicalRecord{}).Where("patient_id = ?", theirs.ID).Count(&theirRecords)
	if theirRecords != 0 {
		t.Fatalf("another clinic's patient got %d records", theirRecords)
	}

	// The other clinic's history and undo don't reach the own clinic's batches.
	resp = f.call(f.other.ID, f.h.Confirm, form{kind: "patients", fileName: "o.csv", data: []byte("documento,nombres,apellidos\nOTHER-1,Otro,Paciente\n"),
		mapping: map[string]int{"document": 0, "first_name": 1, "last_name": 2}, defaults: map[string]any{"institution": "H"}})
	mustOK(t, resp)
	theirBatch := resp.Data.(clinical_dto.ImportConfirmResponse).Batch

	c, _ := f.ctx(f.own.ID, http.MethodGet, nil, "")
	list := f.h.ListImports(c)
	mustOK(t, list)
	for _, b := range list.Data.([]clinical_models.ImportBatch) {
		if b.TenantID != f.own.ID {
			t.Errorf("history lists another clinic's batch %+v", b)
		}
	}
	if got := len(list.Data.([]clinical_models.ImportBatch)); got != 2 {
		t.Errorf("history = %d batches, want 2", got)
	}
	if resp := f.undo(f.own.ID, theirBatch.ID); resp.Code != http.StatusNotFound {
		t.Fatalf("undo another clinic's batch: code = %d, want 404", resp.Code)
	}
	var still int64
	f.db.Model(&clinical_models.Patient{}).Where("import_id = ?", theirBatch.ID).Count(&still)
	if still != 1 {
		t.Fatalf("another clinic's import was undone")
	}
}

// ─── Undo ────────────────────────────────────────────────────────────────────

func (f *importFixture) importPatients(docs ...string) (clinical_models.ImportBatch, []clinical_models.Patient) {
	f.t.Helper()
	lines := "documento,nombres,apellidos\n"
	for _, d := range docs {
		lines += d + ",Ana,Prueba\n"
	}
	resp := f.call(f.own.ID, f.h.Confirm, form{kind: "patients", fileName: "p.csv", data: []byte(lines),
		mapping: map[string]int{"document": 0, "first_name": 1, "last_name": 2}, defaults: map[string]any{"institution": "H"}})
	mustOK(f.t, resp)
	batch := resp.Data.(clinical_dto.ImportConfirmResponse).Batch
	var patients []clinical_models.Patient
	f.db.Where("import_id = ?", batch.ID).Find(&patients)
	return batch, patients
}

func TestImport_UndoPatients(t *testing.T) {
	f := newImportFixture(t)
	batch, _ := f.importPatients("U-1", "U-2")

	resp := f.undo(f.own.ID, batch.ID)
	mustOK(t, resp)
	var left int64
	f.db.Model(&clinical_models.Patient{}).Where("import_id = ?", batch.ID).Count(&left)
	if left != 0 {
		t.Errorf("%d patients left after undo", left)
	}
	var reloaded clinical_models.ImportBatch
	f.db.First(&reloaded, batch.ID)
	if reloaded.UndoneAt == nil {
		t.Errorf("batch not marked undone")
	}
	if resp := f.undo(f.own.ID, batch.ID); resp.Code != http.StatusConflict {
		t.Errorf("second undo code = %d, want 409", resp.Code)
	}
	// Undone patients no longer count as duplicates.
	again, patients := f.importPatients("U-1")
	if again.Imported != 1 || len(patients) != 1 {
		t.Errorf("re-import after undo = %+v", again)
	}
}

func TestImport_UndoBlockedOnceUsed(t *testing.T) {
	cases := map[string]func(f *importFixture, p clinical_models.Patient){
		"edited": func(f *importFixture, p clinical_models.Patient) {
			time.Sleep(10 * time.Millisecond)
			f.db.Model(&p).Update("phone", "0999999999")
		},
		"consultation": func(f *importFixture, p clinical_models.Patient) {
			f.create(&clinical_models.MedicalRecord{TenantID: f.own.ID, PatientID: p.ID, Date: time.Now(), Motive: "Nueva"})
		},
		"appointment": func(f *importFixture, p clinical_models.Patient) {
			f.create(&clinical_models.Appointment{TenantID: f.own.ID, PatientID: p.ID, Title: "Control", Date: time.Now(), StartTime: "09:00", EndTime: "09:30", Status: "scheduled"})
		},
		"invoice": func(f *importFixture, p clinical_models.Patient) {
			f.create(&billing_models.Invoice{TenantID: f.own.ID, PatientID: &p.ID, Sequential: "000000001"})
		},
		"record draft": func(f *importFixture, p clinical_models.Patient) {
			f.create(&clinical_models.MedicalRecordDraft{TenantID: f.own.ID, UserID: 1, PatientID: p.ID})
		},
		"waitlist entry": func(f *importFixture, p clinical_models.Patient) {
			f.create(&waitlist_models.WaitlistEntry{TenantID: f.own.ID, PatientID: p.ID, Status: "waiting", ExpiresAt: time.Now().AddDate(0, 1, 0)})
		},
		"portal login code": func(f *importFixture, p clinical_models.Patient) {
			f.create(&portal_models.PortalLoginCode{TenantID: f.own.ID, PatientID: p.ID, Channel: "whatsapp", CodeHash: "x", ExpiresAt: time.Now()})
		},
		"whatsapp conversation": func(f *importFixture, p clinical_models.Patient) {
			f.create(&whatsapp_models.WhatsAppConversation{TenantID: f.own.ID, Phone: "593999999999", PatientID: &p.ID})
		},
		"ai summary": func(f *importFixture, p clinical_models.Patient) {
			f.create(&ai_models.AISummary{TenantID: f.own.ID, PatientID: p.ID, SourceFingerprint: "x", Content: datatypes.JSON(`{}`), AIModel: "m"})
		},
	}
	for name, use := range cases {
		t.Run(name, func(t *testing.T) {
			f := newImportFixture(t)
			batch, patients := f.importPatients("B-1")
			use(f, patients[0])
			if resp := f.undo(f.own.ID, batch.ID); resp.Code != http.StatusConflict {
				t.Fatalf("undo code = %d, want 409", resp.Code)
			}
			var left int64
			f.db.Model(&clinical_models.Patient{}).Where("import_id = ?", batch.ID).Count(&left)
			if left != 1 {
				t.Fatalf("a blocked undo deleted patients")
			}
		})
	}
}

func TestImport_UndoRecords(t *testing.T) {
	f := newImportFixture(t)
	f.patient(f.own.ID, "R-1")
	req := form{kind: "records", fileName: "r.csv", data: []byte("documento,fecha,motivo,peso\nR-1,15/01/2024,Control,70\nR-1,16/01/2024,Control,71\n"),
		mapping: map[string]int{"document": 0, "date": 1, "motive": 2, "weight": 3}}

	resp := f.call(f.own.ID, f.h.Confirm, req)
	mustOK(t, resp)
	edited := resp.Data.(clinical_dto.ImportConfirmResponse).Batch
	var rec clinical_models.MedicalRecord
	f.db.Where("import_id = ?", edited.ID).First(&rec)
	time.Sleep(10 * time.Millisecond)
	if rec.SOAPRecordID == 0 {
		t.Fatalf("imported record has no SOAP: %+v", rec)
	}
	if err := f.db.Model(&clinical_models.SOAPRecord{}).Where("id = ?", rec.SOAPRecordID).Update("plan", "Cambiado").Error; err != nil {
		t.Fatal(err)
	}
	if resp := f.undo(f.own.ID, edited.ID); resp.Code != http.StatusConflict {
		t.Fatalf("undo after editing a SOAP: code = %d, want 409", resp.Code)
	}

	// Another file, left untouched: undo removes its consultations.
	req.data = []byte("documento,fecha,motivo,peso\nR-1,17/01/2024,Control,72\n")
	resp = f.call(f.own.ID, f.h.Confirm, req)
	mustOK(t, resp)
	clean := resp.Data.(clinical_dto.ImportConfirmResponse).Batch
	mustOK(t, f.undo(f.own.ID, clean.ID))
	var left int64
	f.db.Model(&clinical_models.MedicalRecord{}).Where("import_id = ?", clean.ID).Count(&left)
	if left != 0 {
		t.Errorf("%d records left after undo", left)
	}
}

// ─── Template and messages ───────────────────────────────────────────────────

// messages are the catalog's messages of one language.
func messages(t *testing.T, lang string) map[string]string {
	t.Helper()
	raw, err := i18n_messages.FS.ReadFile("messages_" + lang + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var entries []struct{ Key, Value string }
	if err := json.Unmarshal(raw, &entries); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, e := range entries {
		out[e.Key] = e.Value
	}
	return out
}

// The keys an import sends as data (field labels, row messages, template
// name) are not literals passed to envelope, so the catalog test can't see
// them: they are checked here.
func TestImport_MessageKeysExist(t *testing.T) {
	keys := ImportRowMessageKeys()
	for _, kind := range []string{"patients", "records"} {
		keys = append(keys, "clinical.import.template.file_name."+kind)
		for _, fl := range dataimport.Fields(kind) {
			keys = append(keys, fl.LabelKey)
		}
	}
	for _, lang := range []string{"es", "en"} {
		catalog := messages(t, lang)
		for _, key := range keys {
			if catalog[key] == "" {
				t.Errorf("messages_%s.json has no %q", lang, key)
			}
		}
	}
}

// The template, filled and uploaded back, maps itself: its headers (the field
// names in the user's language) are suggestion synonyms.
func TestImport_TemplateMapsItself(t *testing.T) {
	f := newImportFixture(t)
	for _, lang := range []string{"es", "en"} {
		catalog := messages(t, lang)
		for _, kind := range []string{"patients", "records"} {
			c, w := f.ctx(f.own.ID, http.MethodGet, nil, "")
			c.Request = httptest.NewRequest(http.MethodGet, "/?kind="+kind, nil)
			c.Set("translator", func(key string) string { return catalog[key] })
			f.h.DownloadTemplate(c)
			if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Content-Disposition"), catalog["clinical.import.template.file_name."+kind]+".xlsx") {
				t.Fatalf("%s/%s: code %d, disposition %q", lang, kind, w.Code, w.Header().Get("Content-Disposition"))
			}
			book, err := excelize.OpenReader(w.Body)
			if err != nil {
				t.Fatalf("%s/%s: template is not an xlsx: %v", lang, kind, err)
			}
			sheetRows, err := book.GetRows(book.GetSheetName(0))
			if err != nil || len(sheetRows) != 1 {
				t.Fatalf("%s/%s: template rows = %v (%v), want the header only", lang, kind, sheetRows, err)
			}
			headers := sheetRows[0]
			fields := dataimport.Fields(kind)
			if len(headers) != len(fields) {
				t.Fatalf("%s/%s: headers = %q", lang, kind, headers)
			}
			suggested := dataimport.Suggest(kind, headers)
			for i, fl := range fields {
				if got, ok := suggested[fl.Key]; !ok || got != i {
					t.Errorf("%s/%s: header %q suggests %v for %s, want column %d", lang, kind, headers[i], suggested, fl.Key, i)
				}
			}
		}
	}

	c, w := f.ctx(f.own.ID, http.MethodGet, nil, "")
	c.Request = httptest.NewRequest(http.MethodGet, "/?kind=invoices", nil)
	f.h.DownloadTemplate(c)
	if w.Code != http.StatusBadRequest {
		t.Errorf("bad kind: code = %d, want 400", w.Code)
	}
}

// Another clinic's rows never block an undo, even pointing at the same id.
func TestImport_UndoIgnoresOtherClinicsRows(t *testing.T) {
	f := newImportFixture(t)
	batch, patients := f.importPatients("X-1")
	f.create(&clinical_models.Appointment{TenantID: f.other.ID, PatientID: patients[0].ID, Title: "x", Date: time.Now(), StartTime: "09:00", EndTime: "09:30", Status: "scheduled"})
	f.create(&waitlist_models.WaitlistEntry{TenantID: f.other.ID, PatientID: patients[0].ID, Status: "waiting", ExpiresAt: time.Now()})
	mustOK(t, f.undo(f.own.ID, batch.ID))
}

// Vital signs added to an imported consultation after the import (triage,
// the doctor) block its undo; the ones the import wrote don't.
func TestImport_UndoRecordsBlockedByLaterVitalSigns(t *testing.T) {
	f := newImportFixture(t)
	f.patient(f.own.ID, "V-1")
	resp := f.call(f.own.ID, f.h.Confirm, form{kind: "records", fileName: "r.csv",
		data:    []byte("documento,fecha,motivo,peso\nV-1,15/01/2024,Control,70\nV-1,16/01/2024,Control,\n"),
		mapping: map[string]int{"document": 0, "date": 1, "motive": 2, "weight": 3}})
	mustOK(t, resp)
	batch := resp.Data.(clinical_dto.ImportConfirmResponse).Batch
	var noVitals clinical_models.MedicalRecord
	f.db.Where("import_id = ? AND motive = ?", batch.ID, "Control").Order("date DESC").First(&noVitals)
	time.Sleep(10 * time.Millisecond)
	weight := 71.0
	f.create(&clinical_models.VitalSigns{MedicalRecordID: &noVitals.ID, Weight: &weight})
	if resp := f.undo(f.own.ID, batch.ID); resp.Code != http.StatusConflict {
		t.Fatalf("undo code = %d, want 409", resp.Code)
	}
}

// Two confirms of the same file at once (a double click) import it once.
func TestImport_ConcurrentConfirmsImportOnce(t *testing.T) {
	f := newImportFixture(t)
	req := form{kind: "patients", fileName: "p.csv", data: []byte("documento,nombres,apellidos\nC-1,Ana,Uno\nC-2,Beto,Dos\n"),
		mapping: map[string]int{"document": 0, "first_name": 1, "last_name": 2}, defaults: map[string]any{"institution": "H"}}
	codes := make(chan int, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes <- f.call(f.own.ID, f.h.Confirm, req).Code
		}()
	}
	wg.Wait()
	close(codes)
	ok := 0
	for code := range codes {
		if code == http.StatusOK {
			ok++
		}
	}
	var patients, batches int64
	f.db.Model(&clinical_models.Patient{}).Where("tenant_id = ?", f.own.ID).Count(&patients)
	f.db.Model(&clinical_models.ImportBatch{}).Count(&batches)
	if ok != 1 || patients != 2 || batches != 1 {
		t.Fatalf("ok = %d, patients = %d, batches = %d; want 1, 2, 1", ok, patients, batches)
	}
}
