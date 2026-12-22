package company_handlers

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"pengi-med-saas/core/tenantdb"
	clinical_models "pengi-med-saas/features/clinical/models"
	"pengi-med-saas/testutils"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

var guayaquil = time.FixedZone("America/Guayaquil", -5*60*60)

func createFor(t *testing.T, db *gorm.DB, tenant uint, v any) {
	t.Helper()
	if err := tenantdb.ForTenant(db, tenant).Create(v).Error; err != nil {
		t.Fatal(err)
	}
}

func TestCountAppointments_DayAndMonthEdges(t *testing.T) {
	const tenant, other uint = 9311, 9312
	at := func(month time.Month, day, hour, min, sec int) time.Time {
		return time.Date(2026, month, day, hour, min, sec, 0, guayaquil)
	}
	type row struct {
		date   time.Time
		status string
	}
	tests := []struct {
		name string
		now  time.Time
		rows []row
		want appointmentCounts
	}{
		{
			name: "mid-month",
			now:  at(time.June, 17, 20, 0, 0), // already the 18th in UTC
			rows: []row{
				{at(time.June, 17, 0, 0, 0), "scheduled"},
				{at(time.June, 17, 23, 59, 59), "cancelled"}, // any status counts
				{at(time.June, 18, 0, 0, 0), "scheduled"},    // tomorrow
				{at(time.June, 16, 0, 0, 0), "scheduled"},
				{at(time.June, 16, 23, 59, 59), "scheduled"},
				{at(time.June, 15, 23, 59, 59), "scheduled"}, // before yesterday
				{at(time.June, 1, 0, 0, 0), "completed"},
				{at(time.July, 2, 0, 0, 0), "completed"}, // this month has no upper limit
				{at(time.May, 31, 23, 59, 59), "completed"},
				{at(time.May, 1, 0, 0, 0), "completed"},
				{at(time.May, 10, 0, 0, 0), "scheduled"},
				{at(time.April, 30, 23, 59, 59), "completed"},
			},
			want: appointmentCounts{Today: 2, Yesterday: 2, MonthCompleted: 2, PrevMonthCompleted: 2},
		},
		{
			name: "first of the month: yesterday is in the previous one",
			now:  at(time.January, 1, 9, 0, 0),
			rows: []row{
				{at(time.January, 1, 0, 0, 0), "completed"},
				{time.Date(2025, time.December, 31, 23, 59, 59, 0, guayaquil), "completed"},
				{time.Date(2025, time.December, 1, 0, 0, 0, 0, guayaquil), "completed"},
				{time.Date(2025, time.November, 30, 23, 59, 59, 0, guayaquil), "completed"},
			},
			want: appointmentCounts{Today: 1, Yesterday: 1, MonthCompleted: 1, PrevMonthCompleted: 2},
		},
		{name: "no appointments", now: at(time.June, 17, 9, 0, 0)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := testutils.SetupTestDB(t, &clinical_models.Appointment{})
			for _, r := range tt.rows {
				createFor(t, db, tenant, &clinical_models.Appointment{Date: r.date, Status: r.status})
			}
			createFor(t, db, other, &clinical_models.Appointment{Date: tt.now, Status: "completed"})
			deleted := clinical_models.Appointment{Date: tt.now, Status: "completed"}
			createFor(t, db, tenant, &deleted)
			if err := tenantdb.ForTenant(db, tenant).Delete(&deleted).Error; err != nil {
				t.Fatal(err)
			}

			got, err := countAppointments(tenantdb.ForTenant(db, tenant), tt.now)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("counts = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestCountWeekAppointments_Edges(t *testing.T) {
	db := testutils.SetupTestDB(t, &clinical_models.Appointment{})
	const tenant, other uint = 9313, 9314
	// Week of Monday 29 June to Sunday 5 July 2026.
	at := func(day, hour, min, sec int) time.Time {
		return time.Date(2026, time.June, day, hour, min, sec, 0, guayaquil)
	}
	for _, date := range []time.Time{
		at(28, 23, 59, 59), // Sunday before
		at(29, 0, 0, 0), at(29, 23, 59, 59),
		at(30, 0, 0, 0),
		at(33, 21, 0, 0),                    // Friday night, Saturday in UTC
		at(35, 0, 0, 0), at(35, 23, 59, 59), // Sunday
		at(36, 0, 0, 0), // Monday after
	} {
		createFor(t, db, tenant, &clinical_models.Appointment{Date: date, Status: "scheduled"})
	}
	createFor(t, db, other, &clinical_models.Appointment{Date: at(30, 10, 0, 0), Status: "scheduled"})

	want := []WeekDayStat{
		{"2026-06-29", 2}, {"2026-06-30", 1}, {"2026-07-01", 0}, {"2026-07-02", 0},
		{"2026-07-03", 1}, {"2026-07-04", 0}, {"2026-07-05", 2},
	}
	// The same week seen from its first and its last instant.
	for _, now := range []time.Time{at(29, 0, 0, 0), at(35, 23, 59, 59)} {
		week := currentWeek(now)
		if err := countWeekAppointments(tenantdb.ForTenant(db, tenant), now, week); err != nil {
			t.Fatal(err)
		}
		if fmt.Sprint(week) != fmt.Sprint(want) {
			t.Errorf("week at %s = %v, want %v", now, week, want)
		}
	}
}

func TestCountPatients(t *testing.T) {
	db := testutils.SetupTestDB(t, &clinical_models.Patient{})
	const tenant, other uint = 9315, 9316
	monthStart := time.Date(2026, time.June, 1, 0, 0, 0, 0, guayaquil)

	if got, err := countPatients(tenantdb.ForTenant(db, tenant), monthStart); err != nil || got != (patientCounts{}) {
		t.Fatalf("no patients: %+v, %v", got, err)
	}

	create := func(tenant uint, createdAt time.Time, critical bool, importID *uint) *clinical_models.Patient {
		p := &clinical_models.Patient{FirstName: "Ana", LastName: "Mora", Critical: critical, ImportID: importID}
		p.CreatedAt = createdAt
		createFor(t, db, tenant, p)
		return p
	}
	create(tenant, monthStart, true, nil)
	create(tenant, monthStart.Add(-time.Second), true, nil)
	create(tenant, monthStart.AddDate(0, 0, 3), false, testutils.Ptr(uint(7))) // imported: not new
	create(other, monthStart, true, nil)
	if err := tenantdb.ForTenant(db, tenant).Delete(create(tenant, monthStart, true, nil)).Error; err != nil {
		t.Fatal(err)
	}

	got, err := countPatients(tenantdb.ForTenant(db, tenant), monthStart)
	if err != nil {
		t.Fatal(err)
	}
	if want := (patientCounts{Total: 3, NewThisMonth: 1, Critical: 2}); got != want {
		t.Errorf("counts = %+v, want %+v", got, want)
	}
}

// Drafts keep their order (latest first) and skip patients that are deleted,
// missing or of another tenant, all with one patient query.
func TestGetDashboardStats_DraftPatientsInOneQuery(t *testing.T) {
	db := dashboardTestDB(t)
	const tenant, other, me uint = 9317, 9318, 53
	patient := func(tenant uint, name string) uint {
		p := clinical_models.Patient{FirstName: name, LastName: "Mora"}
		createFor(t, db, tenant, &p)
		return p.ID
	}
	first, second, deleted, foreign := patient(tenant, "Ana"), patient(tenant, "Luis"), patient(tenant, "Eva"), patient(other, "Zoe")
	if err := tenantdb.ForTenant(db, tenant).Delete(&clinical_models.Patient{}, deleted).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for i, id := range []uint{second, deleted, first, foreign, 999999} { // latest first
		d := clinical_models.MedicalRecordDraft{UserID: me, PatientID: id}
		d.UpdatedAt = now.Add(-time.Duration(i) * time.Minute)
		createFor(t, db, tenant, &d)
	}
	perms := []string{"READ_MEDICAL_RECORD"}
	fx := newAccessFixture(t, db, tenant, me, perms, perms, now.AddDate(0, 1, 0))

	patientQueries := 0
	if err := db.Callback().Query().After("gorm:query").Register("test:count_patient_queries", func(tx *gorm.DB) {
		if strings.Contains(tx.Statement.SQL.String(), `patients`) {
			patientQueries++
		}
	}); err != nil {
		t.Fatal(err)
	}

	c, _ := testutils.NewGinContext(tenant, int64(me))
	fx.signIn(c, me)
	stats := NewDashboardHandler(db, zap.NewNop()).GetDashboardStats(c).Data.(DashboardStats)

	if len(stats.PendingDrafts) != 2 || stats.PendingDrafts[0].PatientName != "Luis Mora" || stats.PendingDrafts[1].PatientName != "Ana Mora" {
		t.Errorf("drafts = %+v, want Luis then Ana", stats.PendingDrafts)
	}
	if stats.PendingDraftsCount != 5 {
		t.Errorf("drafts count = %d, want 5", stats.PendingDraftsCount)
	}
	if patientQueries != 1 {
		t.Errorf("patient queries = %d, want 1", patientQueries)
	}
}
