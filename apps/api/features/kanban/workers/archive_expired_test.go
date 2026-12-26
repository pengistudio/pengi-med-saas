package kanban_workers

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	kanban_models "pengi-med-saas/features/kanban/models"
	tenant_models "pengi-med-saas/features/tenants/models"
	"pengi-med-saas/testutils"

	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// sqlCounter counts the statements GORM really sends.
type sqlCounter struct {
	logger.Interface
	n int
}

func (c *sqlCounter) LogMode(logger.LogLevel) logger.Interface                        { return c }
func (c *sqlCounter) Trace(context.Context, time.Time, func() (string, int64), error) { c.n++ }

const day = 24 * time.Hour

// Each clinic's setting decides which of its tasks are archived, in one query
// for the settings and one UPDATE per distinct delay.
func TestArchiveExpiredTasks_FollowsEachClinicsSetting(t *testing.T) {
	db := testutils.SetupTestDB(t, &tenant_models.Tenant{}, &kanban_models.Task{})
	const edge = time.Minute // each age is just past a delay, or just short of the next
	ages := []time.Duration{edge, day - edge, day + edge, 7*day - edge, 7*day + edge, 14*day - edge, 14*day + edge, 30*day - edge, 30*day + edge}

	clinics := []struct {
		name, settings string
		deleted        bool
		archivedAfter  time.Duration // -1: never
	}{
		{name: "never", settings: `{"kanban":{"auto_archive_delay":"never"}}`, archivedAfter: -1},
		{name: "1_day", settings: `{"kanban":{"auto_archive_delay":"1_day"}}`, archivedAfter: day},
		{name: "1_week", settings: `{"kanban":{"auto_archive_delay":"1_week"}}`, archivedAfter: 7 * day},
		{name: "1_week again", settings: `{"kanban":{"auto_archive_delay":"1_week"}}`, archivedAfter: 7 * day},
		{name: "2_weeks", settings: `{"kanban":{"auto_archive_delay":"2_weeks"}}`, archivedAfter: 14 * day},
		{name: "1_month", settings: `{"kanban":{"auto_archive_delay":"1_month"}}`, archivedAfter: 30 * day},
		{name: "unknown delay", settings: `{"kanban":{"auto_archive_delay":"3_days"}}`, archivedAfter: 0},
		{name: "key missing", settings: `{"clinical":{"show_medic":true}}`, archivedAfter: 0},
		{name: "no settings", settings: `{}`, archivedAfter: -1},
		{name: "invalid JSON", settings: `{"kanban":`, archivedAfter: -1},
		{name: "deleted clinic", settings: `{"kanban":{"auto_archive_delay":"1_day"}}`, deleted: true, archivedAfter: -1},
	}

	now := time.Now()
	var want []string
	for i, c := range clinics {
		tenant := tenant_models.Tenant{Name: c.name, Slug: fmt.Sprint("clinic-", i), DisplayToken: fmt.Sprint(i), UISettings: c.settings}
		mustCreate(t, db, &tenant)
		if c.deleted {
			db.Delete(&tenant)
		}
		for _, age := range ages {
			title := fmt.Sprint(c.name, " / ", age)
			mustCreate(t, db, &kanban_models.Task{Model: gorm.Model{UpdatedAt: now.Add(-age)}, TenantID: tenant.ID, Title: title, Status: "done"})
			mustCreate(t, db, &kanban_models.Task{Model: gorm.Model{UpdatedAt: now.Add(-age)}, TenantID: tenant.ID, Title: title + " todo", Status: "todo"})
			if c.archivedAfter >= 0 && age > c.archivedAfter {
				want = append(want, title)
			}
		}
	}

	counter := &sqlCounter{Interface: logger.Discard}
	NewArchiveScheduler(db.Session(&gorm.Session{Logger: counter}), zap.NewNop()).archiveExpiredTasks()

	var got []string
	db.Model(&kanban_models.Task{}).Where("archived_at IS NOT NULL").Pluck("title", &got)
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("archived:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if counter.n != 6 { // settings + the 5 delays in use (0, 1, 7, 14 and 30 days)
		t.Errorf("tick used %d statements, want 6", counter.n)
	}
}

// A failed UPDATE leaves its clinics for the next tick and doesn't stop the others.
func TestArchiveExpiredTasks_ErrorMidTick(t *testing.T) {
	db := testutils.SetupTestDB(t, &tenant_models.Tenant{}, &kanban_models.Task{})
	for i, delay := range []string{"1_day", "1_week"} {
		tenant := tenant_models.Tenant{Name: delay, Slug: delay, DisplayToken: fmt.Sprint(i), UISettings: `{"kanban":{"auto_archive_delay":"` + delay + `"}}`}
		mustCreate(t, db, &tenant)
		mustCreate(t, db, &kanban_models.Task{Model: gorm.Model{UpdatedAt: time.Now().Add(-10 * day)}, TenantID: tenant.ID, Title: delay, Status: "done"})
	}
	updates := 0
	if err := db.Callback().Update().Before("gorm:update").Register("test:fail_first", func(tx *gorm.DB) {
		if updates++; updates == 1 {
			_ = tx.AddError(errors.New("connection lost"))
		}
	}); err != nil {
		t.Fatal(err)
	}

	s := NewArchiveScheduler(db, zap.NewNop())
	for tick, want := range []int64{1, 2} {
		s.archiveExpiredTasks()
		var archived int64
		db.Model(&kanban_models.Task{}).Where("archived_at IS NOT NULL").Count(&archived)
		if archived != want {
			t.Fatalf("after tick %d: %d tasks archived, want %d", tick+1, archived, want)
		}
	}
}

func mustCreate(t *testing.T, db *gorm.DB, row any) {
	t.Helper()
	if err := db.Create(row).Error; err != nil {
		t.Fatalf("seed: %v", err)
	}
}
