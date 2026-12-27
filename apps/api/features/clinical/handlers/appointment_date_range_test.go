package clinical_handlers

import (
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"pengi-med-saas/core/envelope"
	"pengi-med-saas/core/tenantdb"
	agenda_services "pengi-med-saas/features/agenda/services"
	clinical_models "pengi-med-saas/features/clinical/models"
	doctor_models "pengi-med-saas/features/doctors/models"

	"go.uber.org/zap"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func appointmentIDs(t *testing.T, q *gorm.DB) string {
	t.Helper()
	var ids []uint
	if err := q.Model(&clinical_models.Appointment{}).Order("id").Pluck("id", &ids).Error; err != nil {
		t.Fatal(err)
	}
	return fmt.Sprint(ids)
}

// The range on the bare column returns the same rows as DATE(date), whatever
// the timezone of the database session.
func TestWhereDateBetween_SameAsDATE(t *testing.T) {
	s := newIsolation(t)
	if s.db.Dialector.Name() != "postgres" {
		t.Skip("the range is only used on Postgres")
	}
	sqlDB, err := s.db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1) // SET TIME ZONE is per connection

	// Every hour of 20-23 December in UTC, and one second before each.
	from := time.Date(2026, time.December, 20, 0, 0, 0, 0, time.UTC)
	for h := 0; h <= 96; h++ {
		at := from.Add(time.Duration(h) * time.Hour)
		s.appointmentOn(s.own.ID, s.ownPatient.ID, at, "scheduled")
		s.appointmentOn(s.own.ID, s.ownPatient.ID, at.Add(-time.Second), "scheduled")
	}
	s.appointmentOn(s.other.ID, s.otherPatient.ID, from.Add(30*time.Hour), "scheduled")

	db := tenantdb.ForTenant(s.db, s.own.ID)
	for _, zone := range []string{"UTC", "America/Guayaquil", "Asia/Tokyo"} {
		if err := s.db.Exec("SET TIME ZONE '" + zone + "'").Error; err != nil {
			t.Fatal(err)
		}
		for _, r := range [][2]string{
			{"2026-12-21", "2026-12-21"},
			{"2026-12-21", "2026-12-22"},
			{"2026-12-22", "2026-12-21"}, // reversed: nothing
			{"2026-12-21T23:30:00.000Z", "2026-12-22T01:00:00-05:00"},
			{"20261221", "Dec 22 2026"},
		} {
			old := appointmentIDs(t, db.Where("DATE(date) >= DATE(?) AND DATE(date) <= DATE(?)", r[0], r[1]))
			if got := appointmentIDs(t, clinical_models.WhereDateBetween(db, r[0], r[1])); got != old {
				t.Errorf("%s %v: got %s, want %s", zone, r, got, old)
			}
			if r[0] == r[1] && len(old) < 10 {
				t.Errorf("%s %v: no rows to compare", zone, r)
			}
		}
		for _, at := range []time.Time{from.Add(24 * time.Hour), from.Add(29*time.Hour - time.Second), from.Add(48*time.Hour - time.Second)} {
			old := appointmentIDs(t, db.Where("DATE(date) = DATE(?)", at))
			if got := appointmentIDs(t, clinical_models.WhereDateBetween(db, at, at)); got != old || len(old) < 10 {
				t.Errorf("%s day of %s: got %s, want %s", zone, at, got, old)
			}
		}
		old := appointmentIDs(t, db.Where("DATE(date) = ?", "2026-12-21"))
		if got := appointmentIDs(t, clinical_models.WhereDateBetween(db, "2026-12-21", "2026-12-21")); got != old {
			t.Errorf("%s today: got %s, want %s", zone, got, old)
		}
	}
}

func TestGetAppointments_DateRangeAndToday(t *testing.T) {
	s := newIsolation(t)
	h := NewAppointmentHandler(s.db, zap.NewNop())
	now := time.Now()
	noon := time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, time.UTC)
	s.appointmentOn(s.own.ID, s.ownPatient.ID, noon.AddDate(0, 0, -1), "scheduled")
	today := s.appointmentOn(s.own.ID, s.ownPatient.ID, noon, "scheduled")
	tomorrow := s.appointmentOn(s.own.ID, s.ownPatient.ID, noon.AddDate(0, 0, 1), "scheduled")
	s.appointmentOn(s.own.ID, s.ownPatient.ID, noon.AddDate(0, 0, 2), "scheduled")
	s.appointmentOn(s.other.ID, s.otherPatient.ID, noon, "scheduled")

	ids := func(data any) []uint {
		var out []uint
		for _, a := range data.([]clinical_models.Appointment) {
			out = append(out, a.ID)
		}
		return out
	}
	get := func(query string) (int, any) {
		c := s.ctx(0, nil)
		c.Request = httptest.NewRequest("GET", "/clinical/appointments"+query, nil)
		resp := h.GetAppointments(c)
		return resp.Code, resp.Data
	}

	day := func(d time.Time) string { return d.Format("2006-01-02") }
	code, data := get("?start=" + day(noon) + "&end=" + day(noon.AddDate(0, 0, 1)))
	if code != http.StatusOK || fmt.Sprint(ids(data)) != fmt.Sprint([]uint{today.ID, tomorrow.ID}) {
		t.Errorf("range = %d %v, want today and tomorrow", code, data)
	}
	resp := h.GetTodayAppointments(s.ctx(0, nil))
	if resp.Code != http.StatusOK || fmt.Sprint(ids(resp.Data)) != fmt.Sprint([]uint{today.ID}) {
		t.Errorf("today = %d %+v", resp.Code, resp.Data)
	}
}

// The range is required and limited, and a refused request reads nothing.
func TestGetAppointments_RequiresBoundedRange(t *testing.T) {
	s := newIsolation(t)
	first := time.Date(2026, time.March, 2, 12, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 0, agenda_services.MaxRangeDays-1)
	s.appointmentOn(s.own.ID, s.ownPatient.ID, first, "scheduled")
	s.appointmentOn(s.own.ID, s.ownPatient.ID, last, "scheduled")
	queries := 0
	if err := s.db.Callback().Query().After("gorm:query").Register("test:queries", func(*gorm.DB) { queries++ }); err != nil {
		t.Fatal(err)
	}
	h := NewAppointmentHandler(s.db, zap.NewNop())
	get := func(query string) envelope.Response {
		c := s.ctx(0, nil)
		c.Request = httptest.NewRequest("GET", "/clinical/appointments"+query, nil)
		queries = 0
		return h.GetAppointments(c)
	}
	day := func(d time.Time) string { return d.Format("2006-01-02") }

	const invalid, tooLong = "agenda.error.invalid_date_range", "agenda.error.range_too_long"
	for query, message := range map[string]string{
		"":                                 invalid,
		"?start=2026-03-02":                invalid,
		"?end=2026-03-02":                  invalid,
		"?start=nope&end=2026-03-02":       invalid,
		"?start=2026-03-03&end=2026-03-02": invalid, // reversed
		"?start=" + day(first) + "&end=" + day(last.AddDate(0, 0, 1)): tooLong,
	} {
		if resp := get(query); resp.Code != http.StatusBadRequest || resp.Message != message || queries != 0 {
			t.Errorf("%q = %d %q with %d queries, want 400 %q with none", query, resp.Code, resp.Message, queries, message)
		}
	}
	resp := get("?start=" + day(first) + "&end=" + day(last))
	if rows, _ := resp.Data.([]clinical_models.Appointment); resp.Code != http.StatusOK || len(rows) != 2 {
		t.Errorf("longest range = %d with %d rows, want 200 with the first and last day", resp.Code, len(rows))
	}
}

// The day limits, exclusions and self-reschedule the overlap check decides on.
func TestAppointmentOverlap_DayLimits(t *testing.T) {
	s := newIsolation(t)
	h := NewAppointmentHandler(s.db, zap.NewNop())
	var doctor doctor_models.Doctor
	if err := s.db.Where("tenant_id = ?", s.own.ID).First(&doctor).Error; err != nil {
		t.Fatal(err)
	}
	zones := []string{""} // the connection's own zone, only on SQLite
	if s.db.Dialector.Name() == "postgres" {
		sqlDB, err := s.db.DB()
		if err != nil {
			t.Fatal(err)
		}
		sqlDB.SetMaxOpenConns(1) // SET TIME ZONE is per connection
		zones = []string{"UTC", "America/Guayaquil"}
	}

	for i, zone := range zones {
		// Midnight of a day in the session's timezone.
		day := time.Date(2026, time.December, 7*(i+1), 0, 0, 0, 0, time.UTC)
		if zone != "" {
			if err := s.db.Exec("SET TIME ZONE '" + zone + "'").Error; err != nil {
				t.Fatal(err)
			}
		}
		if zone == "America/Guayaquil" {
			day = day.Add(5 * time.Hour)
		}
		last := day.Add(24*time.Hour - time.Second)
		// All from 09:00 to 09:30 with the same doctor.
		add := func(tenantID, patientID uint, date time.Time, status string) clinical_models.Appointment {
			a := s.appointmentOn(tenantID, patientID, date, status)
			if err := s.db.Model(&a).Update("doctor_id", doctor.ID).Error; err != nil {
				t.Fatal(err)
			}
			return a
		}
		create := func(date time.Time) int {
			return h.CreateAppointment(s.ctx(0, map[string]any{"patient_id": s.ownPatient.ID, "title": "Control", "date": date, "start_time": "09:15", "end_time": "09:45", "doctor_id": doctor.ID})).Code
		}
		move := func(id uint, date time.Time) int {
			return h.UpdateAppointment(s.ctx(id, map[string]any{"date": date})).Code
		}
		want := func(name string, got, code int) {
			t.Helper()
			if got != code {
				t.Errorf("%s %s = %d, want %d", zone, name, got, code)
			}
		}

		add(s.own.ID, s.ownPatient.ID, day, "cancelled")
		add(s.other.ID, s.otherPatient.ID, day, "scheduled")
		deleted := add(s.own.ID, s.ownPatient.ID, day, "scheduled")
		if err := s.db.Delete(&deleted).Error; err != nil {
			t.Fatal(err)
		}
		before := add(s.own.ID, s.ownPatient.ID, day.Add(-time.Second), "scheduled")
		after := add(s.own.ID, s.ownPatient.ID, last.Add(time.Second), "scheduled")
		want("move within its own day", move(before.ID, day.Add(-time.Hour)), http.StatusOK)
		want("create on a free day", create(last), http.StatusOK)
		want("create at midnight of a taken day", create(day), http.StatusConflict)
		want("create at 23:59:59 of a taken day", create(last), http.StatusConflict)
		want("move to midnight of a taken day", move(before.ID, day), http.StatusConflict)
		want("move to 23:59:59 of a taken day", move(after.ID, last), http.StatusConflict)
	}
}

// Comparing DATE(date) keeps PostgreSQL from using idx_appointments_tenant_date.
// Built without a connection, so CI (SQLite) checks the Postgres statement too.
func TestOverlapQuery_ComparesBareDate(t *testing.T) {
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: &sql.DB{}}), &gorm.Config{DryRun: true, DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	var count int64
	stmt := overlapQuery(db, nil, time.Now(), "09:00", "09:30").Count(&count).Statement.SQL.String()
	if !strings.Contains(stmt, "date >= DATE($1) AND date < DATE($2) + 1") {
		t.Errorf("overlap check doesn't read the day as a range on the bare date column: %s", stmt)
	}
}
