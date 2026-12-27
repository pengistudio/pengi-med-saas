package sri_document

import (
	"context"
	"testing"
	"time"

	tenant_models "pengi-med-saas/features/tenants/models"

	"gorm.io/gorm"
)

// Stopping in the middle of a document's RIDE finishes that document, RIDE and
// email, and leaves the next one for after the restart.
func TestRunSweeper_StopFinishesTheDocumentInProgress(t *testing.T) {
	f := newFinishFixture(t)
	first := f.interrupted(time.Hour, nil)
	second := f.interrupted(time.Hour, map[string]any{"access_key": finishKey[:48] + "9"})
	_ = f.files.Remove(f.tenant.ID, RideName(finishKey))
	started, release := make(chan struct{}), make(chan struct{})
	render := f.kind.OnAuthorized
	f.kind.OnAuthorized = func(db *gorm.DB, docs Documents, id uint, tenant tenant_models.Tenant) error {
		started <- struct{}{}
		<-release
		return render(db, docs, id, tenant)
	}

	ctx, stop := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() {
		f.docs.RunSweeper(ctx, 20*time.Millisecond, f.kind)
		close(stopped)
	}()
	<-started
	stop()
	select {
	case <-stopped:
		t.Fatal("stopped with a document half finished")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("did not stop: it took another document")
	}
	if got := f.reload(first.ID); got.FinishingSince != nil || got.EmailedAt == nil {
		t.Errorf("document in progress: finishing_since = %v emailed_at = %v, want finished", got.FinishingSince, got.EmailedAt)
	}
	if got := f.reload(second.ID); got.FinishingSince == nil || got.EmailedAt != nil {
		t.Errorf("next document: finishing_since = %v emailed_at = %v, want still pending", got.FinishingSince, got.EmailedAt)
	}
}

func TestRunSweeper_IdleStopsAtOnce(t *testing.T) {
	f := newFixture(t)
	ctx, stop := context.WithCancel(context.Background())
	stop()
	stopped := make(chan struct{})
	go func() {
		f.docs.RunSweeper(ctx, time.Hour, f.kind)
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("an idle sweeper did not stop")
	}
}
