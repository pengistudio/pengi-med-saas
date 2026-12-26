package clinical_handlers

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"pengi-med-saas/core/envelope"
	core_errors "pengi-med-saas/core/errors"
	"pengi-med-saas/core/tenantdb"
	clinical_dto "pengi-med-saas/features/clinical/dto"
	clinical_models "pengi-med-saas/features/clinical/models"
	company_models "pengi-med-saas/features/companies/models"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Patient follow-up: when a patient should be seen next and whether that needs
// attention. Everything is SQL built here, so the list can filter and sort by
// it; production is PostgreSQL, SQLite only runs the tests.

// latestRecordAlias is the alias of the patient's latest record joined by
// followUpSQL.join.
const latestRecordAlias = "lr"

// followUpSoonDays: a visit due within this many days needs attention.
const followUpSoonDays = 7

// followUpTimeZone is the clinic-local zone dates are taken in.
const followUpTimeZone = "America/Guayaquil"

// upcomingAppointmentStatuses are the appointments that count as "already
// booked" (with a date from now on).
var upcomingAppointmentStatuses = []string{"scheduled", "confirmed"}

// latestRecord is the one definition of a patient's latest medical record:
// the non-deleted record with the latest date (latest id on a tie), for the
// patient id in patientIDCol, reading its columns.
//
// It is a subquery to use as a (?) argument. db must be bound to a tenant
// (tenantdb), which filters the subquery too: never another clinic's record.
func latestRecord(db *gorm.DB, patientIDCol string, columns ...string) *gorm.DB {
	return db.Model(&clinical_models.MedicalRecord{}).Table("medical_records AS mr_latest").
		Select(columns).
		Where("mr_latest.patient_id = " + patientIDCol).
		Order("mr_latest.date DESC, mr_latest.id DESC").
		Limit(1)
}

// followUpSQL holds the due date and state expressions for one request, over
// patients LEFT JOIN its latest record (lr).
//
//	due_date = latest record's next_appointment_date (unless not_required),
//	           else latest record's date + follow_up_months,
//	           else patient's created_at + follow_up_months.
//	state    = off | discharged | scheduled | overdue | due_soon | ok
//	           (clinical_models.FollowUpState*, first match wins).
type followUpSQL struct {
	db        *gorm.DB // tenant-bound: its subqueries are filtered by tenant
	now       time.Time
	due       string // SQL date (no placeholders)
	dueText   string // due as YYYY-MM-DD text
	state     string // SQL with placeholders stateVars
	stateVars []any
	upcoming  *gorm.DB // subquery: patient ids with an upcoming appointment
}

func newFollowUpSQL(db *gorm.DB, now time.Time) followUpSQL {
	loc, err := time.LoadLocation(followUpTimeZone)
	if err != nil {
		loc = company_models.SubscriptionLocation
	}
	localNow := now.In(loc)
	today := localNow.Format(time.DateOnly)
	soon := localNow.AddDate(0, 0, followUpSoonDays).Format(time.DateOnly)

	lr := latestRecordAlias
	var localDate func(col string) string
	var addMonths func(date string) string
	var nextDate, dueText string
	var dateLit func(s string) string
	if db.Dialector.Name() == "sqlite" {
		localDate = func(col string) string { return "date(" + col + ", '-5 hours')" } // Ecuador: UTC-5, no DST
		addMonths = func(d string) string { return "date(" + d + ", '+' || patients.follow_up_months || ' months')" }
		nextDate = "date(" + lr + ".next_appointment_date)"
		dateLit = func(s string) string { return "'" + s + "'" }
	} else {
		localDate = func(col string) string { return fmt.Sprintf("(%s AT TIME ZONE '%s')::date", col, followUpTimeZone) }
		addMonths = func(d string) string {
			return "(" + d + " + make_interval(months => patients.follow_up_months::int))::date"
		}
		nextDate = lr + ".next_appointment_date"
		dateLit = func(s string) string { return "DATE '" + s + "'" }
	}

	due := fmt.Sprintf("COALESCE(CASE WHEN COALESCE(%s.next_appointment_status, '') <> 'not_required' THEN %s END, %s, %s)",
		lr, nextDate, addMonths(localDate(lr+".date")), addMonths(localDate("patients.created_at")))
	if db.Dialector.Name() == "sqlite" {
		dueText = due
	} else {
		dueText = "to_char(" + due + ", 'YYYY-MM-DD')"
	}

	// Built on the tenant-bound handle on purpose: without the tenant, Postgres
	// may read every clinic's appointments.
	upcoming := db.Model(&clinical_models.Appointment{}).Select("appointments.patient_id").
		Where("appointments.status IN ? AND appointments.date >= ?", upcomingAppointmentStatuses, now).
		Session(&gorm.Session{}) // reusable: each caller narrows its own copy
	state := fmt.Sprintf(`CASE
		WHEN patients.follow_up_enabled = ? OR (%[1]s) IS NULL THEN '%[2]s'
		WHEN %[3]s.next_appointment_status = 'not_required' THEN '%[4]s'
		WHEN patients.id IN (?) THEN '%[5]s'
		WHEN (%[1]s) < %[6]s THEN '%[7]s'
		WHEN (%[1]s) <= %[8]s THEN '%[9]s'
		ELSE '%[10]s' END`,
		due, clinical_models.FollowUpStateOff,
		lr, clinical_models.FollowUpStateDischarged,
		clinical_models.FollowUpStateScheduled,
		dateLit(today), clinical_models.FollowUpStateOverdue,
		dateLit(soon), clinical_models.FollowUpStateDueSoon,
		clinical_models.FollowUpStateOK)

	return followUpSQL{
		db:        db,
		now:       now,
		due:       due,
		dueText:   dueText,
		state:     state,
		stateVars: []any{false, upcoming},
		upcoming:  upcoming,
	}
}

// join adds the patient's latest record as lr (at most one row per patient).
// LATERAL keeps Postgres on one index lookup per patient; joining by id lets it
// hash every clinic's records. SQLite has no LATERAL.
func (f followUpSQL) join(q *gorm.DB) *gorm.DB {
	if f.db.Dialector.Name() == "sqlite" {
		return q.Joins("LEFT JOIN medical_records "+latestRecordAlias+" ON "+latestRecordAlias+".id = (?)",
			latestRecord(f.db, "patients.id", "mr_latest.id"))
	}
	return q.Joins("LEFT JOIN LATERAL (?) "+latestRecordAlias+" ON true",
		latestRecord(f.db, "patients.id", "mr_latest.date", "mr_latest.next_appointment_date", "mr_latest.next_appointment_status"))
}

// notUpcoming: the patient has no upcoming scheduled/confirmed appointment.
func (f followUpSQL) notUpcoming() clause.Expr {
	return clause.Expr{SQL: "NOT EXISTS (?)", Vars: []any{f.upcoming.Where("appointments.patient_id = patients.id")}}
}

// listOrder: critical first, then patients needing attention (overdue or due
// soon, earliest due first), then then (a trusted "column dir" string). Only
// patients needing attention have the second key, and theirs is never NULL.
func (f followUpSQL) listOrder(then string) clause.Expr {
	return clause.Expr{
		SQL: "patients.critical DESC, " +
			"CASE WHEN (" + f.state + ") IN ('" + clinical_models.FollowUpStateOverdue + "', '" + clinical_models.FollowUpStateDueSoon + "')" +
			" THEN " + f.due + " END ASC NULLS LAST, " +
			then + ", patients.id DESC",
		Vars: f.stateVars,
	}
}

// followUpRow is a patient id with its computed follow-up.
type followUpRow struct {
	ID              uint
	FollowUpDueDate *string // nil when follow-up is off
	FollowUpState   string
}

// rows runs q (patients with f.join) reading only each patient's follow-up.
func (f followUpSQL) rows(q *gorm.DB) ([]followUpRow, error) {
	var rows []followUpRow
	err := q.Select("patients.id AS id, "+
		"CASE WHEN patients.follow_up_enabled THEN "+f.dueText+" END AS follow_up_due_date, "+
		"("+f.state+") AS follow_up_state", f.stateVars...).
		Scan(&rows).Error
	return rows, err
}

// fill sets FollowUpDueDate and FollowUpState on patients.
func (f followUpSQL) fill(patients []clinical_models.Patient) error {
	if len(patients) == 0 {
		return nil
	}
	ids := make([]uint, len(patients))
	for i, p := range patients {
		ids[i] = p.ID
	}
	// A few patients: look up their appointments, not the whole clinic's.
	f.stateVars = []any{false, f.upcoming.Where("appointments.patient_id IN ?", ids)}
	rows, err := f.rows(f.join(f.db.Model(&clinical_models.Patient{})).Where("patients.id IN ?", ids))
	if err != nil {
		return err
	}
	byID := make(map[uint]followUpRow, len(rows))
	for _, r := range rows {
		byID[r.ID] = r
	}
	for i := range patients {
		if r, ok := byID[patients[i].ID]; ok {
			patients[i].FollowUpDueDate = r.FollowUpDueDate
			patients[i].FollowUpState = r.FollowUpState
		}
	}
	return nil
}

// page is one page of q's patients (q has f.join) in that order, with their
// follow-up and preloads. It sorts ids only, then loads the page's rows:
// sorting whole patients spills to disk in a large clinic.
func (f followUpSQL) page(q *gorm.DB, order clause.Expr, limit, offset int, preload func(*gorm.DB) *gorm.DB) ([]clinical_models.Patient, error) {
	rows, err := f.rows(q.Order(clause.OrderBy{Expression: order}).Limit(limit).Offset(offset))
	if err != nil || len(rows) == 0 {
		return []clinical_models.Patient{}, err
	}
	ids := make([]uint, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	var found []clinical_models.Patient
	if err := preload(f.db).Where("patients.id IN ?", ids).Find(&found).Error; err != nil {
		return nil, err
	}
	byID := make(map[uint]*clinical_models.Patient, len(found))
	for i := range found {
		byID[found[i].ID] = &found[i]
	}
	patients := make([]clinical_models.Patient, 0, len(rows))
	for _, r := range rows {
		if p, ok := byID[r.ID]; ok { // missing: deleted since the ids were read
			p.FollowUpDueDate, p.FollowUpState = r.FollowUpDueDate, r.FollowUpState
			patients = append(patients, *p)
		}
	}
	return patients, nil
}

// maxPendingFollowUps caps the pending follow-ups of one response.
const maxPendingFollowUps = 1000

// pendingFollowUps lists q's patients whose latest record has a
// doctor-suggested date and who have no upcoming appointment (same rule as the
// next appointment column), by that date, with how many there are in all. It
// reads only what the agenda panel shows, in one query.
func (f followUpSQL) pendingFollowUps(q *gorm.DB) ([]clinical_dto.PendingFollowUpDTO, int64, error) {
	q = f.join(q).
		Where("patients.follow_up_enabled = ?", true).
		Where(latestRecordAlias+".next_appointment_date IS NOT NULL").
		Where("COALESCE("+latestRecordAlias+".next_appointment_status, '') <> ?", "not_required").
		Where(f.notUpcoming())

	var rows []struct {
		ID                  uint
		Document            string
		FirstName, LastName string
		FullName            *string
		DoctorID            *uint
		NextAppointmentDate time.Time
		Total               int64
	}
	if err := q.Select("patients.id, patients.document, patients.first_name, patients.last_name, patients.full_name, patients.doctor_id, " +
		latestRecordAlias + ".next_appointment_date, COUNT(*) OVER () AS total").
		Order(latestRecordAlias + ".next_appointment_date ASC, patients.id DESC").
		Limit(maxPendingFollowUps).Scan(&rows).Error; err != nil {
		return nil, 0, err
	}

	var total int64
	if len(rows) > 0 {
		total = rows[0].Total
	}
	patients := make([]clinical_dto.PendingFollowUpDTO, len(rows))
	for i, r := range rows {
		patients[i] = clinical_dto.PendingFollowUpDTO{
			ID: r.ID, Document: r.Document, FirstName: r.FirstName, LastName: r.LastName, FullName: r.FullName, DoctorID: r.DoctorID,
			MedicalRecords: []clinical_dto.PendingFollowUpRecordDTO{{NextAppointmentDate: r.NextAppointmentDate}},
		}
	}
	return patients, total, nil
}

// normalizeFollowUpMonths validates a requested frequency: nil or 0 = none
// (nil), one of FollowUpMonthOptions = itself, anything else = not ok.
func normalizeFollowUpMonths(m *int) (*int, bool) {
	if m == nil || *m == 0 {
		return nil, true
	}
	if !clinical_models.ValidFollowUpMonths(*m) {
		return nil, false
	}
	v := *m
	return &v, true
}

// fillPatientFollowUp sets the computed follow-up fields on one patient with
// the shared definition the list uses.
func (h *PatientHandler) fillPatientFollowUp(db *gorm.DB, patient *clinical_models.Patient) error {
	list := []clinical_models.Patient{*patient}
	if err := newFollowUpSQL(db, time.Now()).fill(list); err != nil {
		return err
	}
	patient.FollowUpDueDate = list[0].FollowUpDueDate
	patient.FollowUpState = list[0].FollowUpState
	return nil
}

// UpdatePatientFollowUp sets a patient's follow-up (PUT
// /clinical/patients/:id/follow-up {"enabled": bool, "months": 0|1|3|6|9|12},
// 0 = no frequency); returns the patient with its computed follow-up fields.
func (h *PatientHandler) UpdatePatientFollowUp(c *gin.Context) envelope.Response {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrClinicalInvalidRequest)
	}
	var req clinical_dto.UpdatePatientFollowUpDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrClinicalInvalidRequest)
	}
	months, ok := normalizeFollowUpMonths(req.Months)
	if !ok {
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrClinicalInvalidRequest)
	}

	db := tenantdb.For(c, h.db)
	var patient clinical_models.Patient
	if err := db.First(&patient, id).Error; err != nil {
		return envelope.ErrorResponse(http.StatusNotFound, "error.not_found", core_errors.ErrClinicalPatientNotFound)
	}
	var monthsValue any // nil stores NULL
	if months != nil {
		monthsValue = *months
	}
	if err := db.Model(&patient).Updates(map[string]any{
		"follow_up_enabled": *req.Enabled,
		"follow_up_months":  monthsValue,
	}).Error; err != nil {
		h.logger.Error("Failed to update patient follow-up", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrClinicalPatientUpdateError)
	}
	if err := db.First(&patient, id).Error; err != nil {
		h.logger.Error("Failed to fetch updated patient", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrClinicalPatientNotFound)
	}
	if err := h.fillPatientFollowUp(db, &patient); err != nil {
		h.logger.Error("Failed to compute patient follow-up", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrClinicalPatientNotFound)
	}
	return envelope.SuccessResponse(patient, "clinical.patient.follow_up.update.success")
}
