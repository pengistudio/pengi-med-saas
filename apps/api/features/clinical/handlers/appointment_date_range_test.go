package clinical_handlers

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"pengi-med-saas/core/tenantdb"
	clinical_models "pengi-med-saas/features/clinical/models"

	"go.uber.org/zap"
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
			if got := appointmentIDs(t, whereDateBetween(db, r[0], r[1])); got != old {
				t.Errorf("%s %v: got %s, want %s", zone, r, got, old)
			}
			if r[0] == r[1] && len(old) < 10 {
				t.Errorf("%s %v: no rows to compare", zone, r)
			}
		}
		old := appointmentIDs(t, db.Where("DATE(date) = ?", "2026-12-21"))
		if got := appointmentIDs(t, whereDateBetween(db, "2026-12-21", "2026-12-21")); got != old {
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
	if code, data = get(""); code != http.StatusOK || len(ids(data)) != 4 {
		t.Errorf("no range = %d %v, want all four", code, data)
	}
	resp := h.GetTodayAppointments(s.ctx(0, nil))
	if resp.Code != http.StatusOK || fmt.Sprint(ids(resp.Data)) != fmt.Sprint([]uint{today.ID}) {
		t.Errorf("today = %d %+v", resp.Code, resp.Data)
	}
	if s.db.Dialector.Name() == "postgres" {
		if code, _ := get("?start=nope&end=2026-12-21"); code != http.StatusInternalServerError {
			t.Errorf("invalid date = %d, want 500 as before", code)
		}
	}
}
