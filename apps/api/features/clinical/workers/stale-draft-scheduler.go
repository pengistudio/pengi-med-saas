package clinical_workers

import (
	"fmt"
	"pengi-med-saas/core/tenantdb"
	"time"

	clinical_models "pengi-med-saas/features/clinical/models"
	notifications_service "pengi-med-saas/features/notifications/services"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// StaleDraftThreshold is how long a medical record draft can go untouched
// before we remind the doctor about it. Fixed for v1 — a per-tenant
// configurable threshold (mirroring kanban's UISettings.AutoArchiveDelay)
// is a natural follow-up if needed.
const StaleDraftThreshold = 60 * time.Minute

type StaleDraftScheduler struct {
	db     *gorm.DB
	logger *zap.Logger
}

func NewStaleDraftScheduler(db *gorm.DB, logger *zap.Logger) *StaleDraftScheduler {
	return &StaleDraftScheduler{db: tenantdb.System(db), logger: logger} // spans every tenant
}

// Start begins the scheduler loop that runs every 10 minutes.
func (s *StaleDraftScheduler) Start() {
	ticker := time.NewTicker(10 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		s.checkStaleDrafts()
	}
}

// staleDraftBatch is how many drafts are read, and at most notified, per
// round of queries.
const staleDraftBatch = 500

// checkStaleDrafts finds drafts whose last save is older than
// StaleDraftThreshold and notifies the owning doctor, deduped by
// notifications_service.CreateMissing so repeated ticks don't spam.
func (s *StaleDraftScheduler) checkStaleDrafts() {
	var drafts []clinical_models.MedicalRecordDraft
	notifiedCount := 0

	// s.db spans every tenant: this runs outside any gin.Context. A batch that
	// fails is logged and retried on the next tick; the others still go out.
	cutoff := time.Now().Add(-StaleDraftThreshold)
	err := s.db.Select("id", "tenant_id", "user_id", "patient_id", "updated_at").
		Where("updated_at < ?", cutoff).
		FindInBatches(&drafts, staleDraftBatch, func(*gorm.DB, int) error {
			created, err := s.notify(drafts)
			if err != nil {
				s.logger.Error("failed to notify stale medical record drafts", zap.Uint("first_draft_id", drafts[0].ID), zap.Int("drafts", len(drafts)), zap.Error(err))
			}
			notifiedCount += created
			return nil
		}).Error
	if err != nil {
		s.logger.Error("failed to fetch stale medical record drafts", zap.Error(err))
	}

	if notifiedCount > 0 {
		s.logger.Info("notified stale medical record drafts", zap.Int("count", notifiedCount))
	}
}

// notify creates the missing reminders of one batch of drafts and returns how
// many it created.
func (s *StaleDraftScheduler) notify(drafts []clinical_models.MedicalRecordDraft) (int, error) {
	patientIDs := make([]uint, 0, len(drafts))
	for _, draft := range drafts {
		patientIDs = append(patientIDs, draft.PatientID)
	}
	var patients []clinical_models.Patient
	if err := s.db.Select("id", "first_name", "last_name").Where("id IN ?", patientIDs).Find(&patients).Error; err != nil {
		return 0, err
	}
	patientByID := make(map[uint]clinical_models.Patient, len(patients))
	for _, patient := range patients {
		patientByID[patient.ID] = patient
	}

	inputs := make([]notifications_service.CreateNotificationInput, 0, len(drafts))
	for _, draft := range drafts {
		patient, ok := patientByID[draft.PatientID]
		if !ok {
			s.logger.Warn("patient not found for stale draft", zap.Uint("draft_id", draft.ID))
			continue
		}
		inputs = append(inputs, notifications_service.CreateNotificationInput{
			TenantID:     draft.TenantID,
			UserID:       draft.UserID,
			Type:         "clinical.draft.stale",
			ResourceType: "medical_record_draft",
			ResourceID:   draft.ID,
			MessageKey:   "notification.clinical.draft.stale",
			Params: map[string]string{
				"patient_name":     fmt.Sprintf("%s %s", patient.FirstName, patient.LastName),
				"draft_updated_at": draft.UpdatedAt.Format(time.RFC3339),
			},
			ActionURL: fmt.Sprintf("/clinical/medical-records/%d", draft.PatientID),
		})
	}
	return notifications_service.CreateMissing(s.db, inputs)
}
