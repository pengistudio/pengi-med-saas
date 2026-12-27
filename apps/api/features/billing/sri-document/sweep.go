package sri_document

import (
	"context"
	"sync"
	"time"

	billing_models "pengi-med-saas/features/billing/models"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// AuthorizationRecheckAfter is how long a received document waits before a sweep
// asks the SRI for its authorization again.
const AuthorizationRecheckAfter = 2 * time.Minute

// PendingRequeueAfter is how long a document may sit in "pending" before a
// sweep publishes it again: its task was lost (publish failed after the status
// changed, or the broker dropped it). A duplicate task is harmless (claim).
const PendingRequeueAfter = 10 * time.Minute

// Automatic retries of a connection_error once the broker's own retry ladder
// is exhausted: retry n waits ConnectionRetryBase·2ⁿ⁻¹ since the last failure,
// at most ConnectionRetryMaxDelay, and after MaxConnectionRetries the document
// waits for the user's retry (it keeps its connection_error message).
const (
	ConnectionRetryBase     = 15 * time.Minute
	ConnectionRetryMaxDelay = 4 * time.Hour
	MaxConnectionRetries    = 6
)

// AuthorizationOverdueAfter is how long the SRI may hold a received
// comprobante without answering before the user is told (ficha técnica: the
// offline authorization takes at most 24 h; ADR 0001 nota 2). The document
// stays validated, never resent, and is still queried at most every
// OverdueRecheckEvery.
const (
	AuthorizationOverdueAfter = 24 * time.Hour
	OverdueRecheckEvery       = time.Hour
)

// connectionRetryDelay is the wait before automatic retry number n (1-based).
func connectionRetryDelay(n int) time.Duration {
	d := ConnectionRetryBase
	for i := 1; i < n && d < ConnectionRetryMaxDelay; i++ {
		d *= 2
	}
	return min(d, ConnectionRetryMaxDelay)
}

// Sweep re-enqueues documents a consumer should look at again: attempts stuck in
// "processing"/"signed" (worker died mid-run), "pending" ones whose task was
// lost, connection errors due for an automatic retry, and received documents
// still awaiting the SRI's authorization (flagged for the user after
// AuthorizationOverdueAfter). It only publishes and records; Process decides
// what to do, so a late or duplicate task is harmless.
func (l *Lifecycle) Sweep(kinds ...Kind) {
	now := time.Now()
	for _, kind := range kinds {
		log := l.logger.With(zap.String("kind", kind.Name))
		var ids []uint64
		// No TenantScope: runs outside any request, across every tenant.
		if err := l.db.Model(kind.newModel()).
			Where(`(status IN ? AND updated_at < ?)
				OR (status = ? AND updated_at < ?)
				OR (status = ? AND updated_at < ? AND (received_at IS NULL OR received_at >= ?))`,
				stuckStatuses, now.Add(-StuckThreshold),
				billing_models.InvoiceStatusPending, now.Add(-PendingRequeueAfter),
				billing_models.InvoiceStatusValidated, now.Add(-AuthorizationRecheckAfter), now.Add(-AuthorizationOverdueAfter)).
			Order("id").
			Pluck("id", &ids).Error; err != nil {
			log.Error("failed to fetch SRI documents to sweep", zap.Error(err))
			continue
		}
		ids = append(ids, l.dueConnectionRetries(kind, now)...)
		ids = append(ids, l.overdueAuthorizations(kind, now)...)
		for _, id := range ids {
			if err := l.publish(kind, id); err != nil {
				log.Error("failed to requeue SRI document", zap.Uint64("id", id), zap.Error(err))
			}
		}
	}
}

// dueConnectionRetries claims the connection errors whose backoff elapsed,
// counting the retry. The conditional update makes a concurrent sweep skip it.
func (l *Lifecycle) dueConnectionRetries(kind Kind, now time.Time) []uint64 {
	var docs []struct {
		ID             uint64
		SriAutoRetries int
	}
	if err := l.db.Model(kind.newModel()).
		Where("status = ? AND sri_auto_retries < ? AND updated_at < ?",
			billing_models.InvoiceStatusConnectionError, MaxConnectionRetries, now.Add(-ConnectionRetryBase)).
		Order("id").Select("id", "sri_auto_retries").Find(&docs).Error; err != nil {
		l.logger.Error("failed to fetch SRI connection errors to retry", zap.String("kind", kind.Name), zap.Error(err))
		return nil
	}
	var due []uint64
	for _, d := range docs {
		res := l.db.Model(kind.newModel()).
			Where("id = ? AND status = ? AND sri_auto_retries = ? AND updated_at < ?",
				d.ID, billing_models.InvoiceStatusConnectionError, d.SriAutoRetries, now.Add(-connectionRetryDelay(d.SriAutoRetries+1))).
			Updates(map[string]any{"sri_auto_retries": gorm.Expr("sri_auto_retries + 1"), "updated_at": now})
		if res.Error != nil {
			l.logger.Error("failed to count SRI connection retry", zap.String("kind", kind.Name), zap.Uint64("id", d.ID), zap.Error(res.Error))
			continue
		}
		if res.RowsAffected == 1 {
			due = append(due, d.ID)
		}
	}
	return due
}

// overdueAuthorizations flags received documents the SRI has not answered in
// AuthorizationOverdueAfter (error_code; the status stays validated) and
// returns those due for another query, at most every OverdueRecheckEvery:
// updated_at marks the last one, since a pending answer writes nothing.
func (l *Lifecycle) overdueAuthorizations(kind Kind, now time.Time) []uint64 {
	var ids []uint64
	if err := l.db.Model(kind.newModel()).
		Where("status = ? AND received_at < ? AND updated_at < ?",
			billing_models.InvoiceStatusValidated, now.Add(-AuthorizationOverdueAfter), now.Add(-OverdueRecheckEvery)).
		Order("id").Pluck("id", &ids).Error; err != nil {
		l.logger.Error("failed to fetch overdue SRI authorizations", zap.String("kind", kind.Name), zap.Error(err))
		return nil
	}
	if len(ids) == 0 {
		return nil
	}
	if err := l.db.Model(kind.newModel()).Where("id IN ? AND status = ?", ids, billing_models.InvoiceStatusValidated).
		Updates(map[string]any{"error_code": ErrorCodeAuthorizationOverdue, "updated_at": now}).Error; err != nil {
		l.logger.Error("failed to flag overdue SRI authorizations", zap.String("kind", kind.Name), zap.Error(err))
		return nil
	}
	return ids
}

// RunSweeper sweeps every interval until ctx is done, and returns once the
// sweep in progress has ended. Run it in a goroutine.
// Finishing authorized documents has its own loop: it renders and emails, so a
// slow Gotenberg or email provider must not delay the SRI's documents.
func (l *Lifecycle) RunSweeper(ctx context.Context, interval time.Duration, kinds ...Kind) {
	every := func(sweep func()) {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				sweep()
			}
		}
	}
	var loops sync.WaitGroup
	loops.Go(func() { every(func() { l.FinishAuthorized(ctx, kinds...) }) })
	loops.Go(func() { every(func() { l.Sweep(kinds...) }) })
	loops.Wait()
}
