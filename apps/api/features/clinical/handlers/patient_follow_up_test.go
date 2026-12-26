package clinical_handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"pengi-med-saas/core/envelope"
	"pengi-med-saas/core/tenantdb"
	clinical_models "pengi-med-saas/features/clinical/models"
	doctor_models "pengi-med-saas/features/doctors/models"
	tenant_models "pengi-med-saas/features/tenants/models"
	"pengi-med-saas/testutils"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// followUpFixture: one clinic ("own") and another ("other"), patients created
// straight in the DB, the list read through the handler.
type followUpFixture struct {
	t          *testing.T
	db         *gorm.DB
	h          *PatientHandler
	own, other uint
	today      time.Time // local midnight, as UTC wall date
	seq        int
}

func newFollowUpFixture(t *testing.T) *followUpFixture {
	t.Helper()
	db := testutils.SetupTestDB(t, &doctor_models.Doctor{}, &tenant_models.Tenant{}, &clinical_models.Patient{},
		&clinical_models.MedicalRecord{}, &clinical_models.SOAPRecord{}, &clinical_models.Prescription{},
		&clinical_models.VitalSigns{}, &clinical_models.Appointment{})
	f := &followUpFixture{t: t, db: db, h: NewPatientHandler(db, zap.NewNop())}
	stamp := time.Now().UnixNano()
	for i, id := range []*uint{&f.own, &f.other} {
		tenant := tenant_models.Tenant{Name: fmt.Sprintf("Clinic %d", i), Slug: fmt.Sprintf("fu-%d-%d", i, stamp), DisplayToken: fmt.Sprintf("tok-fu-%d-%d", i, stamp)}
		if err := db.Create(&tenant).Error; err != nil {
			t.Fatalf("create tenant: %v", err)
		}
		*id = tenant.ID
	}
	loc, _ := time.LoadLocation(followUpTimeZone)
	y, m, d := time.Now().In(loc).Date()
	f.today = time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	return f
}

// day is today + n days as a date (UTC midnight).
func (f *followUpFixture) day(n int) time.Time { return f.today.AddDate(0, 0, n) }

// at is today + n days at local noon (a timestamp far from day boundaries).
func (f *followUpFixture) at(n int) time.Time { return f.day(n).Add(17 * time.Hour) } // 12:00 UTC-5

type patientOpts struct {
	months   *int
	disabled bool
	critical bool
	created  time.Time
}

func (f *followUpFixture) patient(name string, o patientOpts) clinical_models.Patient {
	f.t.Helper()
	f.seq++
	created := o.created
	if created.IsZero() {
		created = f.at(0).Add(time.Duration(f.seq) * time.Minute)
	}
	p := clinical_models.Patient{TenantID: f.own, FirstName: name, LastName: "Test", Document: fmt.Sprintf("FU-%d", f.seq),
		FollowUpMonths: o.months, Critical: o.critical}
	p.CreatedAt = created
	if err := f.db.Create(&p).Error; err != nil {
		f.t.Fatalf("create patient: %v", err)
	}
	if o.disabled { // default:true swallows false on Create
		if err := f.db.Model(&p).Update("follow_up_enabled", false).Error; err != nil {
			f.t.Fatal(err)
		}
	}
	return p
}

func (f *followUpFixture) record(p clinical_models.Patient, date time.Time, status string, next *time.Time) clinical_models.MedicalRecord {
	f.t.Helper()
	r := clinical_models.MedicalRecord{TenantID: p.TenantID, PatientID: p.ID, Date: date, Motive: "Control",
		NextAppointmentStatus: status, NextAppointmentDate: next, SOAPRecord: clinical_models.SOAPRecord{Subjective: "s"}}
	if err := f.db.Create(&r).Error; err != nil {
		f.t.Fatalf("create record: %v", err)
	}
	return r
}

func (f *followUpFixture) appointment(p clinical_models.Patient, date time.Time, status string) {
	f.t.Helper()
	a := clinical_models.Appointment{TenantID: p.TenantID, PatientID: p.ID, Title: "Control", Date: date, Status: status}
	if err := f.db.Create(&a).Error; err != nil {
		f.t.Fatalf("create appointment: %v", err)
	}
}

type listedPatient struct {
	ID              uint    `json:"ID"`
	FirstName       string  `json:"first_name"`
	FollowUpDueDate *string `json:"follow_up_due_date"`
	FollowUpState   string  `json:"follow_up_state"`
	MedicalRecords  []struct {
		ID uint `json:"ID"`
	} `json:"medical_records"`
}

func (f *followUpFixture) list(query string) ([]listedPatient, int) {
	f.t.Helper()
	c, _ := testutils.NewGinContext(f.own, 1)
	c.Request = httptest.NewRequest("GET", "/patients/follow-up?"+query, nil)
	resp := f.h.GetAllPatientsWithLastFollowUp(c)
	if resp.Code != 200 {
		f.t.Fatalf("list: status %d (%s)", resp.Code, resp.Message)
	}
	raw, _ := json.Marshal(resp.Data)
	var page struct {
		Items []listedPatient `json:"items"`
		Total int             `json:"total"`
	}
	if err := json.Unmarshal(raw, &page); err != nil {
		f.t.Fatalf("decode list: %v", err)
	}
	return page.Items, page.Total
}

// statements are the queries run by fn.
func (f *followUpFixture) statements(fn func()) []string {
	f.t.Helper()
	var statements []string
	record := func(tx *gorm.DB) {
		if !tx.DryRun { // subqueries are built with DryRun
			statements = append(statements, tx.Statement.SQL.String())
		}
	}
	if err := errors.Join(
		f.db.Callback().Query().After("gorm:query").Register("test:query", record),
		f.db.Callback().Row().After("gorm:row").Register("test:row", record),
	); err != nil {
		f.t.Fatal(err)
	}
	fn()
	return statements
}

func byName(items []listedPatient) map[string]listedPatient {
	m := map[string]listedPatient{}
	for _, it := range items {
		m[it.FirstName] = it
	}
	return m
}

// Regression: the latest record was preloaded with one LIMIT 1 for the whole
// page, so only one patient got medical_records[0].
func TestPatientList_EachPatientGetsItsOwnLatestRecord(t *testing.T) {
	f := newFollowUpFixture(t)
	ana := f.patient("Ana", patientOpts{})
	beto := f.patient("Beto", patientOpts{})
	f.record(ana, f.at(-30), "scheduled", testutils.Ptr(f.day(20)))
	anaLatest := f.record(ana, f.at(-5), "pending", nil)
	f.record(beto, f.at(-40), "scheduled", testutils.Ptr(f.day(10)))
	betoLatest := f.record(beto, f.at(-2), "not_required", nil)
	// A deleted later record doesn't count.
	deleted := f.record(beto, f.at(-1), "scheduled", testutils.Ptr(f.day(3)))
	if err := f.db.Delete(&deleted).Error; err != nil {
		t.Fatal(err)
	}

	items, total := f.list("")
	if total != 2 || len(items) != 2 {
		t.Fatalf("got %d items (total %d), want 2", len(items), total)
	}
	got := byName(items)
	for name, want := range map[string]uint{"Ana": anaLatest.ID, "Beto": betoLatest.ID} {
		recs := got[name].MedicalRecords
		if len(recs) != 1 || recs[0].ID != want {
			t.Errorf("%s: medical_records = %+v, want only record %d", name, recs, want)
		}
	}
}

func TestPatientList_FollowUpStates(t *testing.T) {
	f := newFollowUpFixture(t)
	one, three := testutils.Ptr(1), testutils.Ptr(3)
	date := func(n int) string { return f.day(n).Format(time.DateOnly) }

	disabled := f.patient("Disabled", patientOpts{months: one, disabled: true})
	f.record(disabled, f.at(-3), "scheduled", testutils.Ptr(f.day(-2)))
	f.patient("NoData", patientOpts{})
	discharged := f.patient("Discharged", patientOpts{months: one})
	f.record(discharged, f.at(-60), "not_required", nil)
	scheduled := f.patient("Scheduled", patientOpts{months: one})
	f.record(scheduled, f.at(-60), "pending", nil)
	f.appointment(scheduled, f.at(5), "confirmed")
	cancelled := f.patient("Cancelled", patientOpts{months: one}) // a cancelled appointment doesn't count
	f.record(cancelled, f.at(-20), "scheduled", testutils.Ptr(f.day(-3)))
	f.appointment(cancelled, f.at(5), "cancelled")
	overdue := f.patient("Overdue", patientOpts{})
	f.record(overdue, f.at(-20), "scheduled", testutils.Ptr(f.day(-3)))
	dueSoon := f.patient("DueSoon", patientOpts{})
	f.record(dueSoon, f.at(-20), "scheduled", testutils.Ptr(f.day(7)))
	ok := f.patient("OK", patientOpts{})
	f.record(ok, f.at(-20), "scheduled", testutils.Ptr(f.day(8)))
	estimated := f.patient("Estimated", patientOpts{months: three}) // pending, no date: record date + 3 months
	f.record(estimated, f.at(-10), "pending", nil)
	f.patient("FromCreated", patientOpts{months: one, created: f.at(-70)}) // no record: created_at + 1 month

	want := map[string]struct {
		state string
		due   *string
	}{
		"Disabled":    {clinical_models.FollowUpStateOff, nil},
		"NoData":      {clinical_models.FollowUpStateOff, nil},
		"Discharged":  {clinical_models.FollowUpStateDischarged, testutils.Ptr(f.at(-60).AddDate(0, 1, 0).Format(time.DateOnly))},
		"Scheduled":   {clinical_models.FollowUpStateScheduled, testutils.Ptr(f.at(-60).AddDate(0, 1, 0).Format(time.DateOnly))},
		"Cancelled":   {clinical_models.FollowUpStateOverdue, testutils.Ptr(date(-3))},
		"Overdue":     {clinical_models.FollowUpStateOverdue, testutils.Ptr(date(-3))},
		"DueSoon":     {clinical_models.FollowUpStateDueSoon, testutils.Ptr(date(7))},
		"OK":          {clinical_models.FollowUpStateOK, testutils.Ptr(date(8))},
		"Estimated":   {clinical_models.FollowUpStateOK, nil}, // date checked loosely below (month ends differ per DB)
		"FromCreated": {clinical_models.FollowUpStateOverdue, nil},
	}
	items, _ := f.list("limit=100")
	got := byName(items)
	for name, w := range want {
		g, found := got[name]
		if !found {
			t.Errorf("%s: not listed", name)
			continue
		}
		if g.FollowUpState != w.state {
			t.Errorf("%s: follow_up_state = %q, want %q", name, g.FollowUpState, w.state)
		}
		switch name {
		case "Estimated", "FromCreated":
			if g.FollowUpDueDate == nil {
				t.Errorf("%s: follow_up_due_date = nil, want an estimated date", name)
			}
		case "Discharged", "Scheduled":
			// Month arithmetic: only check it is set (month ends differ per DB).
			if g.FollowUpDueDate == nil {
				t.Errorf("%s: follow_up_due_date = nil, want %s", name, *w.due)
			}
		default:
			if (w.due == nil) != (g.FollowUpDueDate == nil) || (w.due != nil && *w.due != *g.FollowUpDueDate) {
				t.Errorf("%s: follow_up_due_date = %v, want %v", name, deref(g.FollowUpDueDate), deref(w.due))
			}
		}
	}
}

func deref(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

func TestPatientList_OrderCriticalThenAttentionThenSort(t *testing.T) {
	f := newFollowUpFixture(t)
	// Created in this order; the requested sort is created_at desc.
	plain1 := f.patient("Plain1", patientOpts{})
	f.record(plain1, f.at(-5), "scheduled", testutils.Ptr(f.day(30)))
	soon := f.patient("Soon", patientOpts{})
	f.record(soon, f.at(-5), "scheduled", testutils.Ptr(f.day(2)))
	critical := f.patient("Critical", patientOpts{critical: true})
	f.record(critical, f.at(-5), "scheduled", testutils.Ptr(f.day(40)))
	late := f.patient("Late", patientOpts{})
	f.record(late, f.at(-5), "scheduled", testutils.Ptr(f.day(-4)))
	f.patient("Plain2", patientOpts{})

	items, _ := f.list("sort_by=created_at&sort_order=desc")
	var got []string
	for _, it := range items {
		got = append(got, it.FirstName)
	}
	want := []string{"Critical", "Late", "Soon", "Plain2", "Plain1"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("order = %v, want %v", got, want)
	}

	// Pagination keeps the same order and the full total.
	page2, total := f.list("sort_by=created_at&sort_order=desc&limit=2&page=2")
	if total != 5 || len(page2) != 2 || page2[0].FirstName != "Soon" || page2[1].FirstName != "Plain2" {
		t.Errorf("page 2 = %+v (total %d), want Soon, Plain2 of 5", page2, total)
	}
}

func TestPatientList_PendingFollowUpMode(t *testing.T) {
	f := newFollowUpFixture(t)
	later := f.patient("Later", patientOpts{})
	f.record(later, f.at(-5), "scheduled", testutils.Ptr(f.day(20)))
	sooner := f.patient("Sooner", patientOpts{})
	f.record(sooner, f.at(-5), "scheduled", testutils.Ptr(f.day(3)))
	booked := f.patient("Booked", patientOpts{})
	f.record(booked, f.at(-5), "scheduled", testutils.Ptr(f.day(3)))
	f.appointment(booked, f.at(3), "scheduled")
	off := f.patient("Off", patientOpts{disabled: true})
	f.record(off, f.at(-5), "scheduled", testutils.Ptr(f.day(3)))
	oldDate := f.patient("OldDate", patientOpts{}) // the dated record is not the latest
	f.record(oldDate, f.at(-30), "scheduled", testutils.Ptr(f.day(3)))
	f.record(oldDate, f.at(-2), "pending", nil)
	f.patient("Estimated", patientOpts{months: testutils.Ptr(1), created: f.at(-70)}) // no doctor date

	items, total := f.list("pending_follow_up=true")
	var got []string
	for _, it := range items {
		got = append(got, it.FirstName)
	}
	if total != 2 || fmt.Sprint(got) != fmt.Sprint([]string{"Sooner", "Later"}) {
		t.Errorf("pending follow-up = %v (total %d), want [Sooner Later]", got, total)
	}
}

// The agenda panel and its appointment form (old web bundles included) read
// exactly these fields; whole patients made this response 2.5 MB.
func TestPendingFollowUps_OnlyThePanelsFieldsInOneQuery(t *testing.T) {
	f := newFollowUpFixture(t)
	doctor := doctor_models.Doctor{TenantID: f.own, FullName: "Dra. Vera"}
	if err := f.db.Create(&doctor).Error; err != nil {
		t.Fatal(err)
	}
	p := f.patient("Ana", patientOpts{})
	if err := f.db.Model(&p).Updates(map[string]any{"full_name": "Ana Test", "doctor_id": doctor.ID}).Error; err != nil {
		t.Fatal(err)
	}
	f.record(p, f.at(-5), "scheduled", testutils.Ptr(f.day(3)))

	var resp envelope.Response
	statements := f.statements(func() {
		c, _ := testutils.NewGinContext(f.own, 1)
		c.Request = httptest.NewRequest("GET", "/patients/follow-up?pending_follow_up=true", nil)
		resp = f.h.GetAllPatientsWithLastFollowUp(c)
	})
	if len(statements) != 1 {
		t.Errorf("%d queries, want 1:\n%s", len(statements), strings.Join(statements, "\n"))
	}
	got, _ := json.Marshal(resp.Data)
	want := fmt.Sprintf(`{"items":[{"ID":%d,"document":%q,"first_name":"Ana","last_name":"Test","full_name":"Ana Test","doctor_id":%d,`+
		`"medical_records":[{"next_appointment_date":"%sT00:00:00Z"}]}],"total":1,"page":1,"limit":1000,"total_pages":1}`,
		p.ID, p.Document, doctor.ID, f.day(3).Format(time.DateOnly))
	if string(got) != want {
		t.Errorf("response = %s\nwant       %s", got, want)
	}
}

// Above the cap the list is cut but the total isn't.
func TestPendingFollowUps_TotalAboveTheCap(t *testing.T) {
	f := newFollowUpFixture(t)
	patients := make([]clinical_models.Patient, maxPendingFollowUps+2)
	for i := range patients {
		patients[i] = clinical_models.Patient{TenantID: f.own, FirstName: "P", Document: fmt.Sprintf("CAP-%d", i)}
	}
	if err := f.db.CreateInBatches(&patients, 200).Error; err != nil {
		t.Fatal(err)
	}
	records := make([]clinical_models.MedicalRecord, len(patients))
	for i, p := range patients {
		records[i] = clinical_models.MedicalRecord{TenantID: f.own, PatientID: p.ID, Date: f.at(-5), Motive: "Control",
			NextAppointmentStatus: "scheduled", NextAppointmentDate: testutils.Ptr(f.day(3))}
	}
	if err := f.db.Omit("SOAPRecord").CreateInBatches(&records, 200).Error; err != nil {
		t.Fatal(err)
	}

	items, total := f.list("pending_follow_up=true")
	if len(items) != maxPendingFollowUps || total != len(patients) {
		t.Errorf("%d patients of %d, want %d of %d", len(items), total, maxPendingFollowUps, len(patients))
	}
}

// A row of another clinic that points at one of our patients must not change
// the patient's follow-up: not its appointment, not its (later) record.
func TestPatientFollowUp_IgnoresAnotherClinicsRows(t *testing.T) {
	f := newFollowUpFixture(t)
	p := f.patient("Ana", patientOpts{})
	own := f.record(p, f.at(-5), "scheduled", testutils.Ptr(f.day(3)))
	foreign := p
	foreign.TenantID = f.other
	f.appointment(foreign, f.at(2), "scheduled")
	f.record(foreign, f.at(-1), "not_required", nil)

	single := p
	if err := f.h.fillPatientFollowUp(tenantdb.ForTenant(f.db, f.own), &single); err != nil {
		t.Fatal(err)
	}
	if single.FollowUpState != clinical_models.FollowUpStateDueSoon {
		t.Errorf("patient: follow_up_state = %q, want due_soon", single.FollowUpState)
	}
	items, _ := f.list("")
	if len(items) != 1 {
		t.Fatalf("list: %d patients, want 1", len(items))
	}
	got := items[0]
	if got.FollowUpState != clinical_models.FollowUpStateDueSoon || deref(got.FollowUpDueDate) != f.day(3).Format(time.DateOnly) {
		t.Errorf("list: state %q due %s, want due_soon %s", got.FollowUpState, deref(got.FollowUpDueDate), f.day(3).Format(time.DateOnly))
	}
	if len(got.MedicalRecords) != 1 || got.MedicalRecords[0].ID != own.ID {
		t.Errorf("list: medical_records = %+v, want only %d", got.MedicalRecords, own.ID)
	}
	if pending, _ := f.list("pending_follow_up=true"); len(pending) != 1 {
		t.Errorf("pending follow-ups: %d patients, want 1", len(pending))
	}
}

// The list must sort ids, not whole patients, and take a fixed number of
// queries: sorting every row spilled to disk in a large clinic.
func TestPatientList_SortsIDsInAFixedNumberOfQueries(t *testing.T) {
	f := newFollowUpFixture(t)
	for i := range 5 {
		p := f.patient(fmt.Sprintf("P%d", i), patientOpts{})
		f.record(p, f.at(-5), "scheduled", testutils.Ptr(f.day(i)))
	}
	statements := f.statements(func() { f.list("") })
	if len(statements) != 6 { // total, page ids, patients, records, SOAP, appointments
		t.Errorf("%d queries, want 6:\n%s", len(statements), strings.Join(statements, "\n"))
	}
	for _, sql := range statements {
		if strings.Contains(sql, "ORDER BY patients.critical") && !strings.HasPrefix(sql, "SELECT patients.id AS id,") {
			t.Errorf("the sorted query reads whole patients: %s", sql)
		}
	}
}

func TestPatientFollowUpToggle(t *testing.T) {
	f := newFollowUpFixture(t)
	own := f.patient("Own", patientOpts{months: testutils.Ptr(1)})
	foreign := clinical_models.Patient{TenantID: f.other, FirstName: "Foreign", Document: "FU-X"}
	if err := f.db.Create(&foreign).Error; err != nil {
		t.Fatal(err)
	}

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("tenant_id", f.own); c.Next() })
	router.PUT("/patients/:id/follow-up", envelope.Handle(f.h.UpdatePatientFollowUp))
	put := func(id uint, body string) int {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", fmt.Sprintf("/patients/%d/follow-up", id), bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(w, req)
		return w.Code
	}
	stored := func(id uint) clinical_models.Patient {
		var p clinical_models.Patient
		if err := f.db.First(&p, id).Error; err != nil {
			t.Fatal(err)
		}
		return p
	}

	if code := put(own.ID, `{"enabled": false, "months": 1}`); code != 200 || stored(own.ID).FollowUpEnabled {
		t.Errorf("disable: status %d; want 200, disabled", code)
	}
	if code := put(own.ID, `{"enabled": true, "months": 6}`); code != 200 {
		t.Errorf("enable: status %d, want 200", code)
	} else if p := stored(own.ID); !p.FollowUpEnabled || p.FollowUpMonths == nil || *p.FollowUpMonths != 6 {
		t.Errorf("after enable: enabled %v months %v, want true 6", p.FollowUpEnabled, p.FollowUpMonths)
	}
	if code := put(own.ID, `{"enabled": true, "months": 0}`); code != 200 || stored(own.ID).FollowUpMonths != nil {
		t.Errorf("months 0: status %d, months %v; want 200, NULL", code, stored(own.ID).FollowUpMonths)
	}
	for _, body := range []string{`{}`, `{"enabled": true}`, `{"months": 3}`, `{"enabled": true, "months": 5}`, `{"enabled": true, "months": -1}`} {
		if code := put(own.ID, body); code != 400 {
			t.Errorf("%s: status %d, want 400", body, code)
		}
	}
	if code := put(foreign.ID, `{"enabled": false, "months": 0}`); code != 404 || !stored(foreign.ID).FollowUpEnabled {
		t.Errorf("other clinic's patient: status %d; want 404, untouched", code)
	}
}

func TestPatientFollowUp_ResponseAndGetByIDCarryComputedFields(t *testing.T) {
	f := newFollowUpFixture(t)
	p := f.patient("Ana", patientOpts{})
	f.record(p, f.at(-5), "scheduled", testutils.Ptr(f.day(3)))

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("tenant_id", f.own); c.Next() })
	router.PUT("/patients/:id/follow-up", envelope.Handle(f.h.UpdatePatientFollowUp))
	router.GET("/patients/:id", envelope.Handle(f.h.GetPatientByID))
	call := func(method, body string) listedPatient {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, fmt.Sprintf("/patients/%d", p.ID), bytes.NewBufferString(body))
		if method == "PUT" {
			req = httptest.NewRequest(method, fmt.Sprintf("/patients/%d/follow-up", p.ID), bytes.NewBufferString(body))
		}
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(w, req)
		var env struct {
			Data listedPatient `json:"data"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &env)
		return env.Data
	}
	want := f.day(3).Format(time.DateOnly)
	for name, got := range map[string]listedPatient{"GET": call("GET", ""), "PUT": call("PUT", `{"enabled": true, "months": 3}`)} {
		if got.FollowUpState != clinical_models.FollowUpStateDueSoon || got.FollowUpDueDate == nil || *got.FollowUpDueDate != want {
			t.Errorf("%s: state %q due %v, want due_soon %s", name, got.FollowUpState, deref(got.FollowUpDueDate), want)
		}
	}
	if got := call("PUT", `{"enabled": false, "months": 3}`); got.FollowUpState != clinical_models.FollowUpStateOff || got.FollowUpDueDate != nil {
		t.Errorf("disabled: state %q due %v, want off nil", got.FollowUpState, deref(got.FollowUpDueDate))
	}
}

func TestPatientFollowUpMonths_CreateAndUpdate(t *testing.T) {
	f := newFollowUpFixture(t)
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("tenant_id", f.own); c.Next() })
	router.POST("/patients", envelope.Handle(f.h.CreatePatient))
	router.PUT("/patients/:id", envelope.Handle(f.h.UpdatePatient))
	send := func(method, path, body string) (int, clinical_models.Patient) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(w, req)
		var env struct {
			Data clinical_models.Patient `json:"data"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &env)
		return w.Code, env.Data
	}
	stored := func(id uint) clinical_models.Patient {
		var p clinical_models.Patient
		if err := f.db.First(&p, id).Error; err != nil {
			t.Fatal(err)
		}
		return p
	}
	base := `"document": "%s", "first_name": "A", "last_name": "B", "institution": "X"`

	if code, _ := send("POST", "/patients", fmt.Sprintf("{"+base+`, "follow_up_months": 5}`, "M-1")); code != 400 {
		t.Errorf("create with 5 months: status %d, want 400", code)
	}
	code, created := send("POST", "/patients", fmt.Sprintf("{"+base+`, "follow_up_months": 3, "follow_up_enabled": false}`, "M-2"))
	if code != 200 {
		t.Fatalf("create: status %d", code)
	}
	if p := stored(created.ID); p.FollowUpMonths == nil || *p.FollowUpMonths != 3 || p.FollowUpEnabled {
		t.Errorf("created: months %v enabled %v, want 3 false", p.FollowUpMonths, p.FollowUpEnabled)
	}
	_, plain := send("POST", "/patients", fmt.Sprintf("{"+base+`}`, "M-3"))
	if p := stored(plain.ID); p.FollowUpMonths != nil || !p.FollowUpEnabled {
		t.Errorf("created without follow-up: months %v enabled %v, want NULL true", p.FollowUpMonths, p.FollowUpEnabled)
	}

	path := fmt.Sprintf("/patients/%d", created.ID)
	if code, _ := send("PUT", path, `{"follow_up_months": 7}`); code != 400 {
		t.Errorf("update with 7 months: status %d, want 400", code)
	}
	if code, _ := send("PUT", path, `{"notes": "x"}`); code != 200 || stored(created.ID).FollowUpMonths == nil {
		t.Errorf("update without months: status %d, months %v; want 200, unchanged", code, stored(created.ID).FollowUpMonths)
	}
	if code, _ := send("PUT", path, `{"follow_up_months": 12, "follow_up_enabled": true}`); code != 200 {
		t.Errorf("update to 12: status %d", code)
	}
	if p := stored(created.ID); p.FollowUpMonths == nil || *p.FollowUpMonths != 12 || !p.FollowUpEnabled {
		t.Errorf("after update: months %v enabled %v, want 12 true", p.FollowUpMonths, p.FollowUpEnabled)
	}
	for _, clear := range []string{`{"follow_up_months": null}`, `{"follow_up_months": 0}`} {
		send("PUT", path, `{"follow_up_months": 6}`)
		if code, _ := send("PUT", path, clear); code != 200 || stored(created.ID).FollowUpMonths != nil {
			t.Errorf("%s: status %d, months %v; want 200, NULL", clear, code, stored(created.ID).FollowUpMonths)
		}
	}
}

func TestUpdateMedicalRecord_PendingOrDischargedClearsNextDate(t *testing.T) {
	f := newFollowUpFixture(t)
	p := f.patient("Ana", patientOpts{})
	h := NewMedicalRecordHandler(f.db, zap.NewNop())
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("tenant_id", f.own); c.Next() })
	router.PUT("/records/:id", envelope.Handle(h.UpdateMedicalRecord))

	for _, tc := range []struct{ body, stored string }{
		{`{"next_appointment_status": "pending"}`, "scheduled"},
		{`{"next_appointment_status": "not_required"}`, "scheduled"},
		{`{"next_appointment_date": "2030-01-10"}`, "pending"}, // date sent alone on a pending record
	} {
		r := f.record(p, f.at(-1), tc.stored, testutils.Ptr(f.day(10)))
		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", fmt.Sprintf("/records/%d", r.ID), bytes.NewBufferString(tc.body))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(w, req)
		var got clinical_models.MedicalRecord
		if err := f.db.First(&got, r.ID).Error; err != nil {
			t.Fatal(err)
		}
		if w.Code != 200 || got.NextAppointmentDate != nil {
			t.Errorf("%s on a %s record: status %d, next date %v; want 200, NULL", tc.body, tc.stored, w.Code, got.NextAppointmentDate)
		}
	}
}
