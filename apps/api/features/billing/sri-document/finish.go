package sri_document

import (
	"context"
	"fmt"
	"runtime/debug"
	"time"

	billing_models "pengi-med-saas/features/billing/models"
	tenant_models "pengi-med-saas/features/tenants/models"

	"go.uber.org/zap"
)

// FinishAfter is how long an authorized document's RIDE and email may take
// before FinishAuthorized assumes the process died and does them again, and
// the wait between its attempts. Well above the timeouts of one attempt.
const FinishAfter = 10 * time.Minute

// FinishWindow is how long after its authorization a document keeps being
// finished; the attempt after it is the last. It is below the 24 h the email
// provider remembers an idempotency key, so no email is repeated without it.
const FinishWindow = 23 * time.Hour

// FinishPace is the wait between two documents FinishAuthorized finishes, so
// that catching up on many never exceeds the email provider's requests per
// second by itself, whatever else is being emailed.
const FinishPace = time.Second

// QuotaRetryEvery is how long FinishAuthorized emails nothing after the
// provider answered that the account's quota is used up: then one email finds
// out whether it is back.
const QuotaRetryEvery = time.Hour

// finish stores an authorized document's RIDE and emails it to its buyer, and
// settles finishing_since when nothing is left to do, or this was the last
// attempt. It never touches the document's status, access key or XML, and
// never fails the authorization: a RIDE still missing is rendered on download
// and an email failure stays in email_error for a manual resend. holdEmail
// leaves the email for a later attempt.
func (l *Lifecycle) finish(kind Kind, id uint, tenant tenant_models.Tenant, accessKey string, last, holdEmail bool) {
	log := l.logger.With(zap.String("kind", kind.Name), zap.Uint("id", id))
	rideStored := func() bool {
		return kind.OnAuthorized == nil || l.docs.Files.Exists(tenant.ID, RideFileName(kind, accessKey))
	}
	// A stored RIDE is kept: the email may already have gone out with it.
	if kind.OnAuthorized != nil && !rideStored() {
		if err := kind.OnAuthorized(l.db, l.docs, id, tenant); err != nil {
			log.Error("post-authorization step failed", zap.Error(err))
		}
	}
	// After OnAuthorized so the RIDE is stored.
	settled := !holdEmail && l.emailOnAuthorized(kind, id, tenant) && rideStored()
	if !settled && !last {
		return
	}
	if !settled {
		log.Error("authorized SRI document left unfinished")
	}
	if err := l.update(kind, id, map[string]any{"finishing_since": nil}); err != nil {
		log.Error("failed to settle authorized SRI document", zap.Error(err))
	}
}

// FinishAuthorized finishes the authorized documents whose RIDE or email was
// left pending, one at a time and FinishPace apart. Documents authorized before
// finishing_since existed don't have it and are never picked up. The SRI is
// only asked again for the authorization of a document whose authorized XML was
// not stored. Once ctx is done it takes no other document.
func (l *Lifecycle) FinishAuthorized(ctx context.Context, kinds ...Kind) {
	first := true
	for _, kind := range kinds {
		var ids []uint
		if err := l.db.Model(kind.newModel()).
			Where("status = ? AND finishing_since IS NOT NULL AND updated_at < ?",
				billing_models.InvoiceStatusAuthorized, time.Now().Add(-FinishAfter)).
			Order("id").Pluck("id", &ids).Error; err != nil {
			l.logger.Error("failed to fetch SRI documents to finish", zap.String("kind", kind.Name), zap.Error(err))
			continue
		}
		for _, id := range ids {
			if !first {
				select {
				case <-ctx.Done():
				case <-time.After(l.finishPace):
				}
			}
			first = false
			if ctx.Err() != nil {
				return
			}
			if err := l.finishPending(kind, id); err != nil {
				l.logger.Error("failed to finish SRI document", zap.String("kind", kind.Name), zap.Uint("id", id), zap.Error(err))
			}
		}
	}
}

// finishPending claims one document and finishes it. updated_at is the claim:
// a concurrent sweep or another instance finds it recent and skips it.
func (l *Lifecycle) finishPending(kind Kind, id uint) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v\n%s", r, debug.Stack())
		}
	}()
	now := time.Now()
	res := l.db.Model(kind.newModel()).
		Where("id = ? AND status = ? AND finishing_since IS NOT NULL AND updated_at < ?",
			id, billing_models.InvoiceStatusAuthorized, now.Add(-FinishAfter)).
		Update("updated_at", now)
	if res.Error != nil || res.RowsAffected == 0 {
		return res.Error
	}
	var doc struct {
		TenantID       uint
		AccessKey      string
		FinishingSince time.Time
	}
	if err := l.db.Model(kind.newModel()).Where("id = ?", id).Take(&doc).Error; err != nil {
		return err
	}
	tenant, err := l.tenant(doc.TenantID)
	if err != nil {
		return err
	}
	last := now.Sub(doc.FinishingSince) >= FinishWindow
	quotaUsedUp := now.UnixNano() < l.quotaPaused.Load()
	l.finish(kind, id, tenant, doc.AccessKey, last, quotaUsedUp && !last)
	return nil
}
