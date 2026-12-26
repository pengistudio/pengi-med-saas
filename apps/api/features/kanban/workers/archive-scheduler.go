package kanban_workers

import (
	"encoding/json"
	"pengi-med-saas/core/tenantdb"
	"time"

	kanban_models "pengi-med-saas/features/kanban/models"
	tenant_models "pengi-med-saas/features/tenants/models"

	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ArchiveScheduler struct {
	db     *gorm.DB
	logger *zap.Logger
}

func NewArchiveScheduler(db *gorm.DB, logger *zap.Logger) *ArchiveScheduler {
	return &ArchiveScheduler{
		db:     tenantdb.System(db), // archives across every tenant
		logger: logger,
	}
}

// Start begins the scheduler loop that runs every 5 minutes
func (s *ArchiveScheduler) Start() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		s.archiveExpiredTasks()
	}
}

// archiveExpiredTasks archives the "done" tasks past their clinic's archive
// delay: one query for the clinics' settings and one UPDATE per distinct delay,
// however many clinics and tasks there are.
func (s *ArchiveScheduler) archiveExpiredTasks() {
	var tenants []tenant_models.Tenant
	if err := s.db.Select("id", "ui_settings").Find(&tenants).Error; err != nil {
		s.logger.Error("failed to fetch tenants for task archival", zap.Error(err))
		return
	}

	tenantsByDelay := map[time.Duration][]uint{}
	for _, tenant := range tenants {
		if delay := s.autoArchiveDelay(tenant); delay != "never" {
			d := s.GetDelayDuration(delay)
			tenantsByDelay[d] = append(tenantsByDelay[d], tenant.ID)
		}
	}

	now := time.Now()
	var archivedCount int64

	for delay, tenantIDs := range tenantsByDelay {
		// SKIP LOCKED: a multi-row UPDATE that waited on a board move, which
		// also locks many tasks, could deadlock with it. A task being edited
		// right now is looked at again on the next tick.
		expired := s.db.Model(&kanban_models.Task{}).Select("id").
			Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where("tenant_id IN ? AND status = ? AND archived_at IS NULL AND updated_at < ?", tenantIDs, "done", now.Add(-delay))
		result := s.db.Model(&kanban_models.Task{}).Where("id IN (?)", expired).Update("archived_at", now)
		if result.Error != nil {
			s.logger.Error("failed to archive tasks", zap.Duration("delay", delay), zap.Error(result.Error))
			continue
		}
		archivedCount += result.RowsAffected
	}

	if archivedCount > 0 {
		s.logger.Info("archived expired tasks", zap.Int64("count", archivedCount))
	}
}

// autoArchiveDelay reads the clinic's delay. It doesn't use ParseUISettings:
// settings saved without the key mean no delay here, not the "never" default.
func (s *ArchiveScheduler) autoArchiveDelay(tenant tenant_models.Tenant) string {
	if tenant.UISettings == "" || tenant.UISettings == "{}" {
		return tenant_models.DefaultUISettings().Kanban.AutoArchiveDelay
	}
	var settings tenant_models.UISettings
	if err := json.Unmarshal([]byte(tenant.UISettings), &settings); err != nil {
		s.logger.Warn("failed to parse UISettings", zap.Uint("tenant_id", tenant.ID), zap.Error(err))
		return tenant_models.DefaultUISettings().Kanban.AutoArchiveDelay
	}
	return settings.Kanban.AutoArchiveDelay
}

// GetDelayDuration converts delay string to duration
func (s *ArchiveScheduler) GetDelayDuration(delay string) time.Duration {
	switch delay {
	case "1_day":
		return 24 * time.Hour
	case "1_week":
		return 7 * 24 * time.Hour
	case "2_weeks":
		return 14 * 24 * time.Hour
	case "1_month":
		return 30 * 24 * time.Hour
	default:
		return 0
	}
}
