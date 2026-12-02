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

// latestRecordIDSQL is the one definition of a patient's latest medical record:
// the id of the non-deleted record with the latest date (latest id on a tie),
// for the patient id in patientIDCol.
func latestRecordIDSQL(patientIDCol string) string {
	return "(SELECT mr_latest.id FROM medical_records mr_latest WHERE mr_latest.patient_id = " + patientIDCol +
		" AND mr_latest.deleted_at IS NULL ORDER BY mr_latest.date DESC, mr_latest.id DESC LIMIT 1)"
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
	now       time.Time
	due       string // SQL date (no placeholders)
	dueText   string // due as YYYY-MM-DD text
	state     string // SQL with placeholders stateVars
	stateVars []any
	upcoming  string // EXISTS body, placeholders: statuses, now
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

	upcoming := "SELECT 1 FROM appointments a WHERE a.patient_id = patients.id AND a.deleted_at IS NULL AND a.status IN ? AND a.date >= ?"
	state := fmt.Sprintf(`CASE
		WHEN patients.follow_up_enabled = ? OR (%[1]s) IS NULL THEN '%[2]s'
		WHEN %[3]s.next_appointment_status = 'not_required' THEN '%[4]s'
		WHEN EXISTS (%[5]s) THEN '%[6]s'
		WHEN (%[1]s) < %[7]s THEN '%[8]s'
		WHEN (%[1]s) <= %[9]s THEN '%[10]s'
		ELSE '%[11]s' END`,
		due, clinical_models.FollowUpStateOff,
		lr, clinical_models.FollowUpStateDischarged,
		upcoming, clinical_models.FollowUpStateScheduled,
		dateLit(today), clinical_models.FollowUpStateOverdue,
		dateLit(soon), clinical_models.FollowUpStateDueSoon,
		clinical_models.FollowUpStateOK)

	return followUpSQL{
		now:       now,
		due:       due,
		dueText:   dueText,
		state:     state,
		stateVars: []any{false, upcomingAppointmentStatuses, now},
		upcoming:  upcoming,
	}
}

// join adds the patient's latest record as lr (at most one row per patient).
func (f followUpSQL) join(q *gorm.DB) *gorm.DB {
	return q.Joins("LEFT JOIN medical_records " + latestRecordAlias + " ON " + latestRecordAlias + ".id = " + latestRecordIDSQL("patients.id"))
}

// notUpcoming: the patient has no upcoming scheduled/confirmed appointment.
func (f followUpSQL) notUpcoming() clause.Expr {
	return clause.Expr{SQL: "NOT EXISTS (" + f.upcoming + ")", Vars: []any{upcomingAppointmentStatuses, f.now}}
}

// listOrder: critical first, then patients needing attention (overdue or due
// soon, earliest due first), then then (a trusted "column dir" string).
func (f followUpSQL) listOrder(then string) clause.Expr {
	attention := "(" + f.state + ") IN ('" + clinical_models.FollowUpStateOverdue + "', '" + clinical_models.FollowUpStateDueSoon + "')"
	sql := "patients.critical DESC, " +
		"CASE WHEN " + attention + " THEN 1 ELSE 0 END DESC, " +
		"CASE WHEN " + attention + " THEN " + f.due + " END ASC NULLS LAST, " +
		then + ", patients.id DESC"
	vars := append(append([]any{}, f.stateVars...), f.stateVars...)
	return clause.Expr{SQL: sql, Vars: vars}
}

// fill sets FollowUpDueDate and FollowUpState on patients (due date nil when
// follow-up is off).
func (f followUpSQL) fill(db *gorm.DB, patients []clinical_models.Patient) error {
	if len(patients) == 0 {
		return nil
	}
	ids := make([]uint, len(patients))
	for i, p := range patients {
		ids[i] = p.ID
	}
	var rows []struct {
		ID              uint
		FollowUpDueDate *string
		FollowUpState   string
	}
	vars := append(append([]any{}, f.stateVars...), f.stateVars...) // state is used twice below
	sel := "patients.id AS id, " +
		"CASE WHEN (" + f.state + ") = '" + clinical_models.FollowUpStateOff + "' THEN NULL ELSE " + f.dueText + " END AS follow_up_due_date, " +
		"(" + f.state + ") AS follow_up_state"
	if err := f.join(db.Model(&clinical_models.Patient{})).
		Select(sel, vars...).
		Where("patients.id IN ?", ids).
		Scan(&rows).Error; err != nil {
		return err
	}
	byID := make(map[uint]int, len(rows))
	for i, r := range rows {
		byID[r.ID] = i
	}
	for i := range patients {
		if j, ok := byID[patients[i].ID]; ok {
			patients[i].FollowUpDueDate = rows[j].FollowUpDueDate
			patients[i].FollowUpState = rows[j].FollowUpState
		}
	}
	return nil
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
	if err := newFollowUpSQL(db, time.Now()).fill(db, list); err != nil {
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
