package company_handlers

import (
	"testing"
	"time"

	"pengi-med-saas/core/tenantdb"
	billing_models "pengi-med-saas/features/billing/models"
	clinical_models "pengi-med-saas/features/clinical/models"
	kanban_models "pengi-med-saas/features/kanban/models"
	"pengi-med-saas/testutils"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// A tenant id unlikely to hold data in a shared local test database.
const dashboardTestTenant uint = 9301

func dashboardTestDB(t *testing.T) *gorm.DB {
	models := append([]any{
		&clinical_models.Patient{}, &clinical_models.Appointment{}, &clinical_models.MedicalRecordDraft{},
		&billing_models.Invoice{}, &kanban_models.Task{},
	}, accessModels...)
	return testutils.SetupTestDB(t, models...)
}

// seedDashboardData creates, for tenant, one critical patient with an
// appointment today and a draft by userID, a failed invoice and an open task.
func seedDashboardData(t *testing.T, db *gorm.DB, tenant uint, userID uint) {
	t.Helper()
	tdb := tenantdb.ForTenant(db, tenant)
	ana := clinical_models.Patient{FirstName: "Ana", LastName: "Mora", Critical: true}
	for _, v := range []any{&ana} {
		if err := tdb.Create(v).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, v := range []any{
		&clinical_models.Appointment{PatientID: ana.ID, Title: "Control", Date: time.Now(), StartTime: "08:00", EndTime: "08:30", Status: "scheduled"},
		&clinical_models.MedicalRecordDraft{UserID: userID, PatientID: ana.ID},
		&billing_models.Invoice{Status: "failed"},
		&kanban_models.Task{Title: "Llamar", Status: "todo"},
	} {
		if err := tdb.Create(v).Error; err != nil {
			t.Fatal(err)
		}
	}
}

// A role sees only the sections its own permissions (and the plan) open: a
// receptionist gets patients, the agenda and billing, but not clinical
// drafts; tasks are not in this role.
func TestGetDashboardStats_SectionsFollowRolePermissions(t *testing.T) {
	db := dashboardTestDB(t)
	const tenant, me uint = 9302, 51
	seedDashboardData(t, db, tenant, me)
	all := []string{"READ_PATIENT", "READ_MEDICAL_RECORD", "READ_APPOINTMENT", "READ_BILLING", "READ_KANBAN"}
	fx := newAccessFixture(t, db, tenant, me, all, []string{"READ_PATIENT", "READ_APPOINTMENT", "READ_BILLING"}, time.Now().AddDate(0, 1, 0))

	c, _ := testutils.NewGinContext(tenant, int64(me))
	fx.signIn(c, me)
	stats := NewDashboardHandler(db, zap.NewNop()).GetDashboardStats(c).Data.(DashboardStats)

	if stats.TotalPatients != 1 || len(stats.CriticalPatientList) != 1 || len(stats.TodayAgenda) != 1 || stats.FailedInvoices != 1 {
		t.Errorf("allowed sections missing: patients=%d critical=%+v agenda=%+v failed=%d", stats.TotalPatients, stats.CriticalPatientList, stats.TodayAgenda, stats.FailedInvoices)
	}
	if stats.PendingDraftsCount != 0 || len(stats.PendingDrafts) != 0 {
		t.Errorf("drafts leaked: %d %+v", stats.PendingDraftsCount, stats.PendingDrafts)
	}
	if stats.OpenTasksCount != 0 || len(stats.OpenTasks) != 0 {
		t.Errorf("tasks leaked: %d %+v", stats.OpenTasksCount, stats.OpenTasks)
	}
}

// With the subscription expired (past the grace period) the dashboard still
// answers, so the app can send the user to pay, but with no clinic data.
func TestGetDashboardStats_ExpiredSubscriptionOnlyReturnsSubscription(t *testing.T) {
	db := dashboardTestDB(t)
	const tenant, me uint = 9303, 52
	seedDashboardData(t, db, tenant, me)
	all := []string{"READ_PATIENT", "READ_MEDICAL_RECORD", "READ_APPOINTMENT", "READ_BILLING", "READ_KANBAN"}
	fx := newAccessFixture(t, db, tenant, me, all, all, time.Now().AddDate(0, 0, -30))

	c, _ := testutils.NewGinContext(tenant, int64(me))
	fx.signIn(c, me)
	res := NewDashboardHandler(db, zap.NewNop()).GetDashboardStats(c)
	stats, ok := res.Data.(DashboardStats)
	if !ok {
		t.Fatalf("unexpected response: %+v", res)
	}
	if stats.TotalPatients != 0 || len(stats.TodayAgenda) != 0 || len(stats.CriticalPatientList) != 0 ||
		len(stats.PendingDrafts) != 0 || stats.FailedInvoices != 0 || len(stats.OpenTasks) != 0 {
		t.Errorf("expired subscription leaked data: %+v", stats)
	}
	if stats.Subscription == nil || stats.Subscription.PlanCode != fx.sub.PlanCode {
		t.Errorf("subscription block = %+v, want the expired plan so the app can offer renewal", stats.Subscription)
	}
}

func TestGetDashboardStats_TodayAndNeedsAttention(t *testing.T) {
	db := dashboardTestDB(t)
	tdb := tenantdb.ForTenant(db, dashboardTestTenant)
	mustCreate := func(v any) {
		t.Helper()
		if err := tdb.Create(v).Error; err != nil {
			t.Fatal(err)
		}
	}

	ana := clinical_models.Patient{FirstName: "Ana", LastName: "Mora", Critical: true}
	luis := clinical_models.Patient{FirstName: "Luis", LastName: "Paz"}
	mustCreate(&ana)
	mustCreate(&luis)

	today := time.Now()
	mustCreate(&clinical_models.Appointment{PatientID: luis.ID, Title: "Control", Date: today, StartTime: "11:00", EndTime: "11:30", Status: "scheduled"})
	mustCreate(&clinical_models.Appointment{PatientID: ana.ID, Title: "Primera vez", Date: today, StartTime: "08:00", EndTime: "08:30", Status: "completed"})
	mustCreate(&clinical_models.Appointment{PatientID: ana.ID, Title: "Anulada", Date: today, StartTime: "09:00", EndTime: "09:30", Status: "cancelled"})

	const me, colleague = 41, 42
	mustCreate(&clinical_models.MedicalRecordDraft{UserID: me, PatientID: ana.ID})
	mustCreate(&clinical_models.MedicalRecordDraft{UserID: colleague, PatientID: luis.ID})

	mustCreate(&billing_models.Invoice{Status: "rejected"})
	mustCreate(&billing_models.Invoice{Status: "failed"})
	mustCreate(&billing_models.Invoice{Status: "authorized"})

	due := today.AddDate(0, 0, 1)
	archived := today
	mustCreate(&kanban_models.Task{Title: "Sin fecha", Status: "todo"})
	mustCreate(&kanban_models.Task{Title: "Llamar laboratorio", Status: "in_progress", DueDate: &due})
	mustCreate(&kanban_models.Task{Title: "Hecha", Status: "done"})
	mustCreate(&kanban_models.Task{Title: "Archivada", Status: "todo", ArchivedAt: &archived})

	all := []string{"READ_PATIENT", "READ_MEDICAL_RECORD", "READ_APPOINTMENT", "READ_BILLING", "READ_KANBAN"}
	fx := newAccessFixture(t, db, dashboardTestTenant, me, all, all, today.AddDate(0, 1, 0))

	c, _ := testutils.NewGinContext(dashboardTestTenant, me)
	fx.signIn(c, me)

	res := NewDashboardHandler(db, zap.NewNop()).GetDashboardStats(c)
	stats, ok := res.Data.(DashboardStats)
	if !ok {
		t.Fatalf("unexpected response: %+v", res)
	}

	if len(stats.TodayAgenda) != 2 || stats.TodayAgenda[0].StartTime != "08:00" || stats.TodayAgenda[1].PatientName != "Luis Paz" {
		t.Errorf("today agenda = %+v, want 08:00 then 11:00 without the cancelled one", stats.TodayAgenda)
	}
	if len(stats.CriticalPatientList) != 1 || stats.CriticalPatientList[0].Name != "Ana Mora" {
		t.Errorf("critical patients = %+v", stats.CriticalPatientList)
	}
	if stats.PendingDraftsCount != 1 || len(stats.PendingDrafts) != 1 || stats.PendingDrafts[0].PatientID != ana.ID {
		t.Errorf("pending drafts = %d %+v, want only my draft", stats.PendingDraftsCount, stats.PendingDrafts)
	}
	if stats.FailedInvoices != 2 {
		t.Errorf("failed invoices = %d, want 2", stats.FailedInvoices)
	}
	if stats.OpenTasksCount != 2 || len(stats.OpenTasks) != 2 || stats.OpenTasks[0].Title != "Llamar laboratorio" {
		t.Errorf("open tasks = %d %+v, want the dated one first", stats.OpenTasksCount, stats.OpenTasks)
	}
}
