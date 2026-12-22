package company_handlers

import (
	"fmt"
	"net/http"
	"pengi-med-saas/core/tenantdb"
	"strings"
	"time"

	"pengi-med-saas/core/envelope"
	core_errors "pengi-med-saas/core/errors"
	billing_models "pengi-med-saas/features/billing/models"
	clinical_models "pengi-med-saas/features/clinical/models"
	subscription_middleware "pengi-med-saas/features/companies/middleware"
	company_models "pengi-med-saas/features/companies/models"
	company_services "pengi-med-saas/features/companies/services"
	kanban_models "pengi-med-saas/features/kanban/models"
	auth_middleware "pengi-med-saas/features/users/middleware"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

type DashboardHandler struct {
	db     *gorm.DB
	logger *zap.Logger
}

func NewDashboardHandler(db *gorm.DB, logger *zap.Logger) *DashboardHandler {
	return &DashboardHandler{db: db, logger: logger}
}

// ─── Response DTOs ───────────────────────────────────────────────────────────

// WeekDayStat is one calendar day of the week grid. Date is a bare
// YYYY-MM-DD; the frontend formats the weekday in the interface language.
type WeekDayStat struct {
	Date  string `json:"date"`
	Count int64  `json:"count"`
}

type UpcomingAppointment struct {
	ID          uint   `json:"id"`
	Title       string `json:"title"`
	StartTime   string `json:"start_time"`
	EndTime     string `json:"end_time"`
	PatientName string `json:"patient_name"`
	PatientID   uint   `json:"patient_id"`
	Status      string `json:"status"`
}

// Permissions that open each dashboard section (plan + role, as on the
// section's own screen).
const (
	dashboardPermPatients     = "READ_PATIENT"        // counts, critical patients (as in the patient list)
	dashboardPermRecords      = "READ_MEDICAL_RECORD" // the caller's unfinished medical records
	dashboardPermAppointments = "READ_APPOINTMENT"    // counts, week grid, today's agenda
	dashboardPermBilling      = "READ_BILLING"
	dashboardPermKanban       = "READ_KANBAN"
)

// dashboardListLimit caps every "needs attention" list; the counts next to
// them say how many there are in total.
const dashboardListLimit = 5

type DashboardPatientRef struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
}

type DashboardDraft struct {
	PatientID   uint      `json:"patient_id"`
	PatientName string    `json:"patient_name"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type DashboardTask struct {
	ID      uint       `json:"id"`
	Title   string     `json:"title"`
	Status  string     `json:"status"`
	DueDate *time.Time `json:"due_date"`
}

type DashboardSubscriptionInfo struct {
	PlanName          string          `json:"plan_name"`
	PlanCode          string          `json:"plan_code"`
	Status            string          `json:"status"`
	ExpiresAt         time.Time       `json:"expires_at"`
	DaysLeft          int             `json:"days_left"`
	Amount            float64         `json:"amount"`
	LastPaymentAmount float64         `json:"last_payment_amount"`
	LastPaymentMonths int             `json:"last_payment_months"`
	LastPaymentDate   *string         `json:"last_payment_date"`
	EnabledFeatures   map[string]bool `json:"enabled_features"`
}

type DashboardStats struct {
	TotalPatients         int64                      `json:"total_patients"`
	NewPatientsThisMonth  int64                      `json:"new_patients_this_month"`
	CriticalPatients      int64                      `json:"critical_patients"`
	TodayAppointments     int64                      `json:"today_appointments"`
	YesterdayAppointments int64                      `json:"yesterday_appointments"`
	MonthlyCompleted      int64                      `json:"monthly_completed"`
	PrevMonthCompleted    int64                      `json:"prev_month_completed"`
	WeeklyAppointments    []WeekDayStat              `json:"weekly_appointments"`
	TodayAgenda           []UpcomingAppointment      `json:"today_agenda"`
	CriticalPatientList   []DashboardPatientRef      `json:"critical_patient_list"`
	PendingDrafts         []DashboardDraft           `json:"pending_drafts"`
	PendingDraftsCount    int64                      `json:"pending_drafts_count"`
	FailedInvoices        int64                      `json:"failed_invoices"`
	OpenTasks             []DashboardTask            `json:"open_tasks"`
	OpenTasksCount        int64                      `json:"open_tasks_count"`
	Subscription          *DashboardSubscriptionInfo `json:"subscription"`
}

func patientDisplayName(p clinical_models.Patient) string {
	if p.FullName != nil && *p.FullName != "" {
		return *p.FullName
	}
	return p.FirstName + " " + p.LastName
}

type patientCounts struct {
	Total        int64
	NewThisMonth int64
	Critical     int64
}

// countPatients counts the tenant's patients in one query. Patients imported
// from a file are not new to the clinic.
func countPatients(db *gorm.DB, monthStart time.Time) (patientCounts, error) {
	var counts patientCounts
	err := db.Model(&clinical_models.Patient{}).
		Select("COUNT(*) AS total, "+
			"COUNT(CASE WHEN created_at >= ? AND import_id IS NULL THEN 1 END) AS new_this_month, "+
			"COUNT(CASE WHEN critical = ? THEN 1 END) AS critical", monthStart, true).
		Scan(&counts).Error
	return counts, err
}

type appointmentCounts struct {
	Today              int64
	Yesterday          int64
	MonthCompleted     int64
	PrevMonthCompleted int64
}

// countAppointments counts, in one query, the appointments of today and
// yesterday (any status) and the completed ones of this and last month, with
// days and months in now's location. Yesterday is never before last month.
func countAppointments(db *gorm.DB, now time.Time) (appointmentCounts, error) {
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	prevMonthStart := monthStart.AddDate(0, -1, 0)

	var counts appointmentCounts
	err := db.Model(&clinical_models.Appointment{}).
		Select("COUNT(CASE WHEN date >= ? AND date < ? THEN 1 END) AS today, "+
			"COUNT(CASE WHEN date >= ? AND date < ? THEN 1 END) AS yesterday, "+
			"COUNT(CASE WHEN status = 'completed' AND date >= ? THEN 1 END) AS month_completed, "+
			"COUNT(CASE WHEN status = 'completed' AND date < ? THEN 1 END) AS prev_month_completed",
			todayStart, todayStart.Add(24*time.Hour),
			todayStart.AddDate(0, 0, -1), todayStart,
			monthStart, monthStart).
		Where("date >= ?", prevMonthStart).
		Scan(&counts).Error
	return counts, err
}

// weekStart is the Monday 00:00 of now's week.
func weekStart(now time.Time) time.Time {
	offset := (int(now.Weekday()) + 6) % 7 // Monday = 0
	return time.Date(now.Year(), now.Month(), now.Day()-offset, 0, 0, 0, 0, now.Location())
}

// currentWeek returns the seven days (Mon-Sun) of now's week, with no counts.
func currentWeek(now time.Time) []WeekDayStat {
	start := weekStart(now)
	week := make([]WeekDayStat, 7)
	for i := range week {
		week[i].Date = start.AddDate(0, 0, i).Format("2006-01-02")
	}
	return week
}

// countWeekAppointments fills week (from currentWeek) in one query. The day
// limits are bound as instants because DATE(date) would use the database
// session's timezone instead of now's.
func countWeekAppointments(db *gorm.DB, now time.Time, week []WeekDayStat) error {
	start := weekStart(now)
	var dayCase strings.Builder
	dayCase.WriteString("CASE")
	dayEnds := make([]any, len(week))
	for i := range week {
		fmt.Fprintf(&dayCase, " WHEN date < ? THEN %d", i)
		dayEnds[i] = start.AddDate(0, 0, i+1)
	}
	dayCase.WriteString(" END AS week_day, COUNT(*) AS total")

	var rows []struct {
		WeekDay int
		Total   int64
	}
	if err := db.Model(&clinical_models.Appointment{}).
		Select(dayCase.String(), dayEnds...).
		Where("date >= ? AND date < ?", start, start.AddDate(0, 0, len(week))).
		Group("week_day").
		Scan(&rows).Error; err != nil {
		return err
	}
	for _, r := range rows {
		week[r.WeekDay].Count = r.Total
	}
	return nil
}

// patientNames returns the display name of each draft's patient by ID.
// Deleted patients are absent; so is everyone if the query fails.
func patientNames(db *gorm.DB, drafts []clinical_models.MedicalRecordDraft) map[uint]string {
	if len(drafts) == 0 {
		return nil
	}
	ids := make([]uint, len(drafts))
	for i, d := range drafts {
		ids[i] = d.PatientID
	}
	var patients []clinical_models.Patient
	db.Where("id IN ?", ids).Find(&patients)
	names := make(map[uint]string, len(patients))
	for _, p := range patients {
		names[p.ID] = patientDisplayName(p)
	}
	return names
}

// GetDashboardStats returns aggregated statistics for the dashboard.
func (h *DashboardHandler) GetDashboardStats(c *gin.Context) envelope.Response {
	db := tenantdb.For(c, h.db)

	now := time.Now()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	todayEnd := todayStart.Add(24 * time.Hour)
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())

	// Each section is filled only when the caller could read that data on its
	// own screen: the permission must be in both the active plan and the role
	// (an expired subscription gets the subscription block only).
	perms := subscription_middleware.EffectivePermissions(c, h.db)
	canPatients := perms[dashboardPermPatients]
	canRecords := perms[dashboardPermRecords]
	canAppointments := perms[dashboardPermAppointments]
	canBilling := perms[dashboardPermBilling]
	canKanban := perms[dashboardPermKanban]

	// 1. Patients. The patient list already shows the critical flag to
	// READ_PATIENT, so the same permission opens it here.
	var patients patientCounts
	if canPatients {
		var err error
		if patients, err = countPatients(db, monthStart); err != nil {
			h.logger.Error("Dashboard: failed to count patients", zap.Error(err))
			return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
		}
	}

	// 2. Appointments: today, yesterday, and completed this and last month
	var appointments appointmentCounts
	if canAppointments {
		var err error
		if appointments, err = countAppointments(db, now); err != nil {
			h.logger.Error("Dashboard: failed to count appointments", zap.Error(err))
			return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
		}
	}

	// 3. Weekly appointments (current week Mon-Sun), best-effort: the days
	// stay at zero if the query fails.
	weeklyStats := currentWeek(now)
	if canAppointments {
		if err := countWeekAppointments(db, now, weeklyStats); err != nil {
			h.logger.Warn("Dashboard: failed to count weekly appointments", zap.Error(err))
		}
	}

	// 4. Today's agenda: every appointment of the day but cancelled ones, so
	// the timeline shows who already came and who is next.
	var agendaRaw []clinical_models.Appointment
	if canAppointments {
		db.
			Where("date >= ? AND date < ? AND status <> ?", todayStart, todayEnd, "cancelled").
			Preload("Patient").
			Order("start_time ASC").
			Find(&agendaRaw)
	}

	agenda := make([]UpcomingAppointment, 0, len(agendaRaw))
	for _, a := range agendaRaw {
		agenda = append(agenda, UpcomingAppointment{
			ID:          a.ID,
			Title:       a.Title,
			StartTime:   a.StartTime,
			EndTime:     a.EndTime,
			PatientName: patientDisplayName(a.Patient),
			PatientID:   a.PatientID,
			Status:      a.Status,
		})
	}

	// 5. Needs attention (best-effort).
	var criticalRaw []clinical_models.Patient
	if canPatients {
		db.Where("critical = ?", true).Order("updated_at DESC").Limit(dashboardListLimit).Find(&criticalRaw)
	}
	criticalList := make([]DashboardPatientRef, 0, len(criticalRaw))
	for _, p := range criticalRaw {
		criticalList = append(criticalList, DashboardPatientRef{ID: p.ID, Name: patientDisplayName(p)})
	}

	// Unfinished medical records of the current user (drafts are per user).
	pendingDrafts := make([]DashboardDraft, 0)
	var pendingDraftsCount int64
	if userID, _, ok := auth_middleware.GetUserFromContext(c); ok && canRecords {
		draftQuery := db.Model(&clinical_models.MedicalRecordDraft{}).Where("user_id = ?", userID)
		draftQuery.Count(&pendingDraftsCount)

		var draftsRaw []clinical_models.MedicalRecordDraft
		db.Where("user_id = ?", userID).Order("updated_at DESC").Limit(dashboardListLimit).Find(&draftsRaw)
		names := patientNames(db, draftsRaw)
		for _, d := range draftsRaw {
			name, ok := names[d.PatientID]
			if !ok { // the patient was deleted
				continue
			}
			pendingDrafts = append(pendingDrafts, DashboardDraft{
				PatientID:   d.PatientID,
				PatientName: name,
				UpdatedAt:   d.UpdatedAt,
			})
		}
	}

	// Invoices the SRI refused or that failed: they need someone to act.
	var failedInvoices int64
	if canBilling {
		db.Model(&billing_models.Invoice{}).Where("status IN ?", []string{"failed", "rejected"}).Count(&failedInvoices)
	}

	// Open kanban tasks, the ones with the nearest due date first.
	var openTasksCount int64
	var tasksRaw []kanban_models.Task
	if canKanban {
		db.Model(&kanban_models.Task{}).Where("status <> ? AND archived_at IS NULL", "done").Count(&openTasksCount)
		db.Where("status <> ? AND archived_at IS NULL", "done").
			Order("due_date IS NULL, due_date ASC, position ASC").
			Limit(dashboardListLimit).
			Find(&tasksRaw)
	}
	openTasks := make([]DashboardTask, 0, len(tasksRaw))
	for _, t := range tasksRaw {
		openTasks = append(openTasks, DashboardTask{ID: t.ID, Title: t.Title, Status: t.Status, DueDate: t.DueDate})
	}

	// 6. Subscription + enabled features for this tenant's company
	var subscriptionInfo *DashboardSubscriptionInfo
	var company company_models.Company
	if err := tenantdb.For(c, h.db).First(&company).Error; err == nil {
		var sub company_models.Subscription
		if err := h.db.Preload("Plan").
			Where("company_id = ?", company.ID).
			Order("expires_at DESC").
			First(&sub).Error; err == nil {
			daysLeft := int(time.Until(sub.ExpiresAt).Hours() / 24)
			if daysLeft < 0 {
				daysLeft = 0
			}
			if checkAndApplyPendingPlanChange(h.db, h.logger, &sub, &company) {
				h.db.Preload("Plan").First(&sub, sub.ID)
			}

			subscriptionInfo = &DashboardSubscriptionInfo{
				PlanName:  sub.Plan.Name,
				PlanCode:  sub.PlanCode,
				Status:    sub.Status,
				ExpiresAt: sub.ExpiresAt,
				DaysLeft:  daysLeft,
				Amount:    sub.Plan.Price,
			}

			var lastPayment company_models.SubscriptionPayment
			if err := h.db.Where("company_id = ? AND status = ?", company.ID, "paid").
				Order("created_at DESC").First(&lastPayment).Error; err == nil {
				subscriptionInfo.LastPaymentAmount = lastPayment.Amount
				subscriptionInfo.LastPaymentMonths = lastPayment.Months
				paidDate := lastPayment.CreatedAt.Format("2006-01-02")
				subscriptionInfo.LastPaymentDate = &paidDate
			}

			if ef, err := company_services.EnabledFeaturesForPlanCode(h.db, sub.PlanCode); err == nil {
				subscriptionInfo.EnabledFeatures = map[string]bool{
					"clinical": ef.Clinical,
					"billing":  ef.Billing,
					"team":     ef.Team,
					"kanban":   ef.Kanban,
					"cash":     ef.Cash,
					"reports":  ef.Reports,
				}
			}
		}
	}

	stats := DashboardStats{
		TotalPatients:         patients.Total,
		NewPatientsThisMonth:  patients.NewThisMonth,
		CriticalPatients:      patients.Critical,
		TodayAppointments:     appointments.Today,
		YesterdayAppointments: appointments.Yesterday,
		MonthlyCompleted:      appointments.MonthCompleted,
		PrevMonthCompleted:    appointments.PrevMonthCompleted,
		WeeklyAppointments:    weeklyStats,
		TodayAgenda:           agenda,
		CriticalPatientList:   criticalList,
		PendingDrafts:         pendingDrafts,
		PendingDraftsCount:    pendingDraftsCount,
		FailedInvoices:        failedInvoices,
		OpenTasks:             openTasks,
		OpenTasksCount:        openTasksCount,
		Subscription:          subscriptionInfo,
	}

	return envelope.SuccessResponse(stats, "dashboard.stats.success")
}
