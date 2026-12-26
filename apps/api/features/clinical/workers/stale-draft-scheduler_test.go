package clinical_workers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	clinical_models "pengi-med-saas/features/clinical/models"
	notifications_models "pengi-med-saas/features/notifications/models"
	"pengi-med-saas/testutils"

	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestSchedulerNotifiesStaleDraft(t *testing.T) {
	db := testutils.SetupTestDB(t,
		&clinical_models.Patient{},
		&clinical_models.MedicalRecordDraft{},
		&notifications_models.Notification{},
	)
	logger := zap.NewNop()

	patient := clinical_models.Patient{TenantID: 1, FirstName: "Juan", LastName: "Perez", Document: "DOC-1", Phone: "555"}
	if err := db.Create(&patient).Error; err != nil {
		t.Fatalf("failed to create patient: %v", err)
	}

	draft := clinical_models.MedicalRecordDraft{TenantID: 1, UserID: 1, PatientID: patient.ID}
	if err := db.Create(&draft).Error; err != nil {
		t.Fatalf("failed to create draft: %v", err)
	}
	// Backdate updated_at past the threshold — bypassing GORM's auto-touch.
	staleTime := time.Now().Add(-90 * time.Minute)
	if err := db.Model(&draft).UpdateColumn("updated_at", staleTime).Error; err != nil {
		t.Fatalf("failed to backdate draft: %v", err)
	}

	scheduler := NewStaleDraftScheduler(db, logger)
	scheduler.checkStaleDrafts()

	var notifications []notifications_models.Notification
	if err := db.Find(&notifications).Error; err != nil {
		t.Fatalf("failed to fetch notifications: %v", err)
	}
	if len(notifications) != 1 {
		t.Fatalf("expected 1 notification, got %d", len(notifications))
	}
	if notifications[0].Type != "clinical.draft.stale" {
		t.Fatalf("expected type clinical.draft.stale, got %s", notifications[0].Type)
	}
	if notifications[0].UserID != draft.UserID || notifications[0].TenantID != draft.TenantID {
		t.Fatalf("notification not scoped to the draft's tenant/user")
	}
}

func TestSchedulerSkipsFreshDraft(t *testing.T) {
	db := testutils.SetupTestDB(t,
		&clinical_models.Patient{},
		&clinical_models.MedicalRecordDraft{},
		&notifications_models.Notification{},
	)
	logger := zap.NewNop()

	patient := clinical_models.Patient{TenantID: 1, FirstName: "Juan", LastName: "Perez", Document: "DOC-2", Phone: "555"}
	if err := db.Create(&patient).Error; err != nil {
		t.Fatalf("failed to create patient: %v", err)
	}

	draft := clinical_models.MedicalRecordDraft{TenantID: 1, UserID: 1, PatientID: patient.ID}
	if err := db.Create(&draft).Error; err != nil {
		t.Fatalf("failed to create draft: %v", err)
	}
	// updated_at defaults to "now" on create — well within the threshold.

	scheduler := NewStaleDraftScheduler(db, logger)
	scheduler.checkStaleDrafts()

	var count int64
	db.Model(&notifications_models.Notification{}).Count(&count)
	if count != 0 {
		t.Fatalf("expected 0 notifications for a fresh draft, got %d", count)
	}
}

func TestSchedulerSkipsAlreadyNotifiedDraft(t *testing.T) {
	db := testutils.SetupTestDB(t,
		&clinical_models.Patient{},
		&clinical_models.MedicalRecordDraft{},
		&notifications_models.Notification{},
	)
	logger := zap.NewNop()

	patient := clinical_models.Patient{TenantID: 1, FirstName: "Juan", LastName: "Perez", Document: "DOC-3", Phone: "555"}
	if err := db.Create(&patient).Error; err != nil {
		t.Fatalf("failed to create patient: %v", err)
	}

	draft := clinical_models.MedicalRecordDraft{TenantID: 1, UserID: 1, PatientID: patient.ID}
	if err := db.Create(&draft).Error; err != nil {
		t.Fatalf("failed to create draft: %v", err)
	}
	staleTime := time.Now().Add(-90 * time.Minute)
	if err := db.Model(&draft).UpdateColumn("updated_at", staleTime).Error; err != nil {
		t.Fatalf("failed to backdate draft: %v", err)
	}

	scheduler := NewStaleDraftScheduler(db, logger)
	scheduler.checkStaleDrafts()
	scheduler.checkStaleDrafts() // second tick, draft still unread and still stale

	var count int64
	db.Model(&notifications_models.Notification{}).Count(&count)
	if count != 1 {
		t.Fatalf("expected 1 notification (deduped across ticks), got %d", count)
	}
}

// sqlCounter counts the statements GORM really sends.
type sqlCounter struct {
	logger.Interface
	n int
}

func (c *sqlCounter) LogMode(logger.LogLevel) logger.Interface                        { return c }
func (c *sqlCounter) Trace(context.Context, time.Time, func() (string, int64), error) { c.n++ }

// seedStaleDrafts creates n stale drafts over three clinics, each with its own
// patient and doctor.
func seedStaleDrafts(t *testing.T, db *gorm.DB, n int) []clinical_models.MedicalRecordDraft {
	t.Helper()
	patients := make([]clinical_models.Patient, n)
	for i := range patients {
		patients[i] = clinical_models.Patient{TenantID: uint(i%3 + 1), FirstName: fmt.Sprint("Ana", i), LastName: "Paz"}
	}
	if err := db.CreateInBatches(&patients, 200).Error; err != nil {
		t.Fatalf("seed patients: %v", err)
	}
	drafts := make([]clinical_models.MedicalRecordDraft, n)
	for i, p := range patients {
		drafts[i] = clinical_models.MedicalRecordDraft{TenantID: p.TenantID, UserID: uint(100 + i%7), PatientID: p.ID}
		drafts[i].UpdatedAt = time.Now().Add(-2 * time.Hour)
	}
	if err := db.CreateInBatches(&drafts, 200).Error; err != nil {
		t.Fatalf("seed drafts: %v", err)
	}
	return drafts
}

// Every draft gets its own reminder, whatever its clinic, with a number of
// statements that depends on the batches and not on the drafts.
func TestSchedulerNotifiesEachDraftInBatches(t *testing.T) {
	db := testutils.SetupTestDB(t, &clinical_models.Patient{}, &clinical_models.MedicalRecordDraft{}, &notifications_models.Notification{})
	drafts := seedStaleDrafts(t, db, staleDraftBatch+20)
	db.Delete(&clinical_models.Patient{}, drafts[0].PatientID) // no patient, no reminder
	// Same resource ID in another clinic: not this draft's reminder.
	db.Create(&notifications_models.Notification{TenantID: drafts[1].TenantID + 1, UserID: 1, Type: "clinical.draft.stale", ResourceType: "medical_record_draft", ResourceID: drafts[1].ID, MessageKey: "x"})

	counter := &sqlCounter{Interface: logger.Discard}
	s := NewStaleDraftScheduler(db.Session(&gorm.Session{Logger: counter}), zap.NewNop())
	s.checkStaleDrafts()
	if counter.n > 8 { // 2 batches x (drafts, patients, unread, insert)
		t.Errorf("tick used %d statements for %d drafts, want at most 8", counter.n, len(drafts))
	}

	var rows []notifications_models.Notification
	db.Where("message_key <> ?", "x").Order("created_at").Find(&rows)
	if len(rows) != len(drafts)-1 {
		t.Fatalf("got %d notifications, want %d", len(rows), len(drafts)-1)
	}
	for i, n := range rows {
		d := drafts[i+1]
		var params map[string]string
		if err := json.Unmarshal(n.Params, &params); err != nil {
			t.Fatal(err)
		}
		if n.ResourceID != d.ID || n.TenantID != d.TenantID || n.UserID != d.UserID || n.Level != "info" ||
			n.MessageKey != "notification.clinical.draft.stale" ||
			n.ActionURL != fmt.Sprintf("/clinical/medical-records/%d", d.PatientID) ||
			params["patient_name"] != fmt.Sprintf("Ana%d Paz", i+1) ||
			params["draft_updated_at"] != d.UpdatedAt.Format(time.RFC3339) {
			t.Fatalf("notification %d = %+v (params %v), want the one of draft %+v", i, n, params, d)
		}
	}
}

// A batch whose INSERT fails is retried on the next tick; the others go out.
func TestSchedulerRetriesFailedBatch(t *testing.T) {
	db := testutils.SetupTestDB(t, &clinical_models.Patient{}, &clinical_models.MedicalRecordDraft{}, &notifications_models.Notification{})
	seedStaleDrafts(t, db, staleDraftBatch+20)
	inserts := 0
	if err := db.Callback().Create().Before("gorm:create").Register("test:fail_first", func(tx *gorm.DB) {
		if inserts++; inserts == 1 {
			_ = tx.AddError(errors.New("connection lost"))
		}
	}); err != nil {
		t.Fatal(err)
	}

	s := NewStaleDraftScheduler(db, zap.NewNop())
	for tick, want := range []int64{20, staleDraftBatch + 20} {
		s.checkStaleDrafts()
		var count int64
		db.Model(&notifications_models.Notification{}).Count(&count)
		if count != want {
			t.Fatalf("after tick %d: %d notifications, want %d", tick+1, count, want)
		}
	}
}
