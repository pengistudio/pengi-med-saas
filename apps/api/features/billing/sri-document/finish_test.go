package sri_document

import (
	"context"
	"errors"
	"net/url"
	"sync"
	"testing"
	"time"

	"pengi-med-saas/core/mailer"
	billing_models "pengi-med-saas/features/billing/models"
	tenant_models "pengi-med-saas/features/tenants/models"

	"gorm.io/gorm"
)

// A process that dies cannot be simulated in a test: it is left as the
// database and files it leaves behind (interrupted), which FinishAuthorized
// must complete without ever asking the SRI to receive anything.

const finishKey = emailKey // the fixture's access key

// timeout is what an unanswered send returns: it may have gone out.
var timeout = &url.Error{Op: "Post", URL: "https://mail.invalid", Err: errors.New("timeout")}

// newFinishFixture is the email fixture with a RIDE that is only stored when
// rendered: renders counts them and rideErr makes them fail.
type finishFixture struct {
	*fixture
	mail    *fakeMailer
	renders int
	rideErr error
}

func newFinishFixture(t *testing.T) *finishFixture {
	t.Helper()
	f, m := newEmailFixture(t)
	ff := &finishFixture{fixture: f, mail: m}
	f.kind.OnAuthorized = func(_ *gorm.DB, docs Documents, id uint, tenant tenant_models.Tenant) error {
		ff.renders++
		if ff.rideErr != nil {
			return ff.rideErr
		}
		return docs.Files.Write(tenant.ID, RideName(finishKey), []byte("%PDF-ride"))
	}
	invoiceEmail := Invoice.Email
	f.kind.Email = func(db *gorm.DB, docs Documents, id uint, tenant tenant_models.Tenant) (EmailContent, error) {
		content, err := invoiceEmail(db, docs, id, tenant)
		content.Ride = func() ([]byte, error) { return docs.Files.Read(tenant.ID, RideName(finishKey)) }
		return content, err
	}
	return ff
}

// interrupted is an invoice authorized `ago`, whose process died right after:
// no RIDE, no email. fields override its columns.
func (f *finishFixture) interrupted(ago time.Duration, fields map[string]any) billing_models.Invoice {
	f.t.Helper()
	inv := f.emailInvoice(ptr("ana@example.com"))
	_ = f.files.Remove(f.tenant.ID, RideName(finishKey))
	_ = f.files.Write(f.tenant.ID, signedXMLName(f.kind, finishKey), []byte("<factura/>"))
	at := time.Now().Add(-ago)
	columns := map[string]any{"status": billing_models.InvoiceStatusAuthorized, "authorized_at": at, "finishing_since": at, "updated_at": at}
	for k, v := range fields {
		columns[k] = v
	}
	if err := f.db.Model(&billing_models.Invoice{}).Where("id = ?", inv.ID).Updates(columns).Error; err != nil {
		f.t.Fatalf("interrupt invoice: %v", err)
	}
	return inv
}

// age makes the last attempt old enough for the next sweep to take it over.
func (f *finishFixture) age(id uint) {
	f.t.Helper()
	if err := f.db.Model(&billing_models.Invoice{}).Where("id = ?", id).
		Update("updated_at", time.Now().Add(-FinishAfter-time.Minute)).Error; err != nil {
		f.t.Fatalf("age invoice: %v", err)
	}
}

func (f *finishFixture) sweep() { f.docs.FinishAuthorized(context.Background(), f.kind) }

// check asserts what every case shares: the authorization is untouched and
// nothing was signed or sent to the SRI.
func (f *finishFixture) check(id uint, emails int, emailError string, pending bool) billing_models.Invoice {
	f.t.Helper()
	got := f.reload(id)
	if got.Status != billing_models.InvoiceStatusAuthorized || got.AccessKey == nil || *got.AccessKey != finishKey {
		f.t.Errorf("status = %q key = %v, want authorized with its key", got.Status, got.AccessKey)
	}
	if xml, _ := f.files.Read(f.tenant.ID, signedXMLName(f.kind, finishKey)); string(xml) != "<factura/>" {
		f.t.Errorf("signed XML = %q, want it untouched", xml)
	}
	if len(f.gateway.signedInputs) != 0 || len(f.gateway.submitted) != 0 {
		f.t.Errorf("signed %d, submitted %d: want nothing sent to the SRI", len(f.gateway.signedInputs), len(f.gateway.submitted))
	}
	if len(f.mail.sent) != emails {
		f.t.Errorf("emails = %d, want %d", len(f.mail.sent), emails)
	}
	if code := deref(got.EmailError); code != emailError {
		f.t.Errorf("email_error = %q, want %q", code, emailError)
	}
	if (got.FinishingSince != nil) != pending {
		f.t.Errorf("finishing_since = %v, want pending %v", got.FinishingSince, pending)
	}
	return got
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func TestFinish_NormalRunLeavesNothingPending(t *testing.T) {
	f := newFinishFixture(t)
	inv := f.emailInvoice(ptr("ana@example.com"))
	if err := f.process(inv.ID); err != nil {
		t.Fatalf("process: %v", err)
	}
	if got := f.reload(inv.ID); got.FinishingSince != nil || got.EmailedAt == nil {
		t.Errorf("finishing_since = %v emailed_at = %v, want settled and emailed", got.FinishingSince, got.EmailedAt)
	}
	f.age(inv.ID)
	f.sweep()
	if len(f.mail.sent) != 1 {
		t.Errorf("emails = %d, want 1", len(f.mail.sent))
	}
}

func TestFinish_DiedBeforeTheRide(t *testing.T) {
	f := newFinishFixture(t)
	inv := f.interrupted(FinishAfter-time.Minute, nil)
	f.sweep() // may still be running
	f.check(inv.ID, 0, "", true)

	f.age(inv.ID)
	f.sweep()
	f.sweep()
	if got := f.check(inv.ID, 1, "", false); got.EmailedAt == nil {
		t.Error("emailed_at not recorded")
	}
	if f.renders != 1 || !f.files.Exists(f.tenant.ID, RideName(finishKey)) {
		t.Errorf("renders = %d, want the RIDE stored once", f.renders)
	}
}

// The process died with the email claimed: nobody knows whether it went out.
func TestFinish_DiedWhileEmailing(t *testing.T) {
	claimed := func(ago time.Duration) map[string]any {
		return map[string]any{"emailed_at": time.Now().Add(-ago), "emailed_to": "ana@example.com"}
	}
	t.Run("repeated with the same key and content", func(t *testing.T) {
		f := newFinishFixture(t)
		f.mail.err = timeout
		inv := f.interrupted(time.Hour, nil)
		f.sweep()
		f.db.Model(&billing_models.Invoice{}).Where("id = ?", inv.ID).Updates(claimed(time.Hour))
		f.age(inv.ID)
		f.mail.err = nil
		f.sweep()
		f.check(inv.ID, 2, "", false)
		first, second := f.mail.sent[0].email, f.mail.sent[1].email
		if first.IdempotencyKey == "" || first.IdempotencyKey != second.IdempotencyKey {
			t.Errorf("keys = %q, %q, want the same", first.IdempotencyKey, second.IdempotencyKey)
		}
		if f.renders != 1 {
			t.Errorf("renders = %d: a different PDF would be a different email", f.renders)
		}
	})
	t.Run("not repeated once the provider forgot the key", func(t *testing.T) {
		f := newFinishFixture(t)
		inv := f.interrupted(FinishWindow+time.Minute, claimed(FinishWindow))
		f.sweep()
		if got := f.check(inv.ID, 0, EmailErrorUnconfirmed, false); got.EmailedAt != nil {
			t.Error("emailed_at kept for an unconfirmed email")
		}
	})
	t.Run("never tried, however late, is sent", func(t *testing.T) {
		f := newFinishFixture(t)
		inv := f.interrupted(3*FinishWindow, nil)
		f.sweep()
		f.check(inv.ID, 1, "", false)
	})
}

func TestFinish_GotenbergDown(t *testing.T) {
	f := newFinishFixture(t)
	f.rideErr = errors.New("gotenberg down")
	inv := f.interrupted(time.Hour, nil)
	f.sweep()
	f.check(inv.ID, 0, EmailErrorAttachments, true)

	f.rideErr = nil
	f.age(inv.ID)
	f.sweep()
	f.check(inv.ID, 1, "", false)
}

func TestFinish_GivesUpAfterTheWindow(t *testing.T) {
	f := newFinishFixture(t)
	f.rideErr = errors.New("broken template")
	inv := f.interrupted(FinishWindow+time.Minute, nil)
	f.sweep()
	f.check(inv.ID, 0, EmailErrorAttachments, false)
}

func TestFinish_EmailFailures(t *testing.T) {
	for name, tc := range map[string]struct {
		err     error
		pending bool
		code    string
	}{
		"unanswered":            {timeout, true, EmailErrorSendFailed},
		"provider down":         {&mailer.SendError{Status: 503}, true, EmailErrorSendFailed},
		"rate limit":            {errRateLimit, true, EmailErrorDelayed},
		"quota":                 {errQuota, true, EmailErrorDelayed},
		"refused":               {&mailer.SendError{Status: 422}, false, EmailErrorSendFailed},
		"same key, other email": {&mailer.SendError{Status: 409, Name: "invalid_idempotent_request"}, false, EmailErrorUnconfirmed},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFinishFixture(t)
			f.mail.err = tc.err
			inv := f.interrupted(time.Hour, nil)
			f.sweep()
			f.check(inv.ID, 1, tc.code, tc.pending)
		})
	}
}

var (
	errRateLimit = &mailer.SendError{Status: 429, Name: "rate_limit_exceeded"}
	errQuota     = &mailer.SendError{Status: 429, Name: "daily_quota_exceeded"}
)

func TestFinish_RateLimitIsRetriedUntilAccepted(t *testing.T) {
	f := newFinishFixture(t)
	f.mail.err = errRateLimit
	inv := f.emailInvoice(ptr("ana@example.com"))
	if err := f.process(inv.ID); err != nil {
		t.Fatalf("process: %v", err)
	}
	submitted := len(f.gateway.submitted)
	for range 3 {
		f.age(inv.ID)
		f.sweep()
	}
	if got := f.reload(inv.ID); deref(got.EmailError) != EmailErrorDelayed || got.EmailedAt != nil || got.FinishingSince == nil {
		t.Fatalf("email_error = %q emailed_at = %v, want it delayed", deref(got.EmailError), got.EmailedAt)
	}
	f.mail.err = nil
	f.age(inv.ID)
	f.sweep()
	if got := f.reload(inv.ID); got.EmailError != nil || got.EmailedAt == nil || got.FinishingSince != nil {
		t.Errorf("email_error = %q emailed_at = %v, want it sent and settled", deref(got.EmailError), got.EmailedAt)
	}
	if len(f.mail.sent) != 5 || len(f.gateway.submitted) != submitted {
		t.Errorf("emails = %d submitted = %d, want 5 attempts and nothing resent to the SRI", len(f.mail.sent), len(f.gateway.submitted))
	}
}

func TestFinish_LimitAfterTheWindow(t *testing.T) {
	t.Run("surely not sent", func(t *testing.T) {
		f := newFinishFixture(t)
		f.mail.err = errRateLimit
		inv := f.interrupted(FinishWindow+time.Minute, map[string]any{"email_error": EmailErrorDelayed})
		f.sweep()
		f.check(inv.ID, 1, EmailErrorSendFailed, false)
	})
	t.Run("an unanswered attempt before it stays unconfirmed", func(t *testing.T) {
		f := newFinishFixture(t)
		f.mail.err = timeout
		inv := f.interrupted(time.Hour, nil)
		f.sweep()
		f.mail.err = errRateLimit
		f.age(inv.ID)
		f.sweep()
		f.check(inv.ID, 2, EmailErrorSendFailed, true)

		f.db.Model(&billing_models.Invoice{}).Where("id = ?", inv.ID).Update("finishing_since", time.Now().Add(-FinishWindow))
		f.age(inv.ID)
		f.sweep()
		f.check(inv.ID, 2, EmailErrorUnconfirmed, false)
	})
}

func TestFinish_QuotaIsAskedOncePerHour(t *testing.T) {
	f := newFinishFixture(t)
	f.mail.err = errQuota
	inv := f.interrupted(time.Hour, nil)
	for range 3 {
		f.age(inv.ID)
		f.sweep()
	}
	f.check(inv.ID, 1, EmailErrorDelayed, true)

	f.mail.err = nil
	f.docs.quotaPaused.Store(time.Now().UnixNano()) // an hour later
	f.age(inv.ID)
	f.sweep()
	f.check(inv.ID, 2, "", false)
}

func TestFinish_QuotaDoesNotHoldTheRideNorTheLastAttempt(t *testing.T) {
	f := newFinishFixture(t)
	f.docs.quotaPaused.Store(time.Now().Add(QuotaRetryEvery).UnixNano())
	inv := f.interrupted(time.Hour, nil)
	f.sweep()
	f.check(inv.ID, 0, "", true)
	if !f.files.Exists(f.tenant.ID, RideName(finishKey)) {
		t.Error("RIDE not stored")
	}
	f.db.Model(&billing_models.Invoice{}).Where("id = ?", inv.ID).Update("finishing_since", time.Now().Add(-FinishWindow))
	f.age(inv.ID)
	f.sweep()
	f.check(inv.ID, 1, "", false)
}

func TestFinish_SweepIsPaced(t *testing.T) {
	f := newFinishFixture(t)
	f.docs.finishPace = 30 * time.Millisecond
	for i := range 4 {
		inv := f.interrupted(time.Hour, nil)
		f.db.Model(&inv).UpdateColumn("access_key", finishKey[:48]+string(rune('0'+i)))
	}
	start := time.Now()
	f.sweep()
	if took := time.Since(start); took < 3*f.docs.finishPace {
		t.Errorf("4 documents finished in %v, want them %v apart", took, f.docs.finishPace)
	}
}

func TestFinish_ManualSendOverTheLimitFailsAtOnce(t *testing.T) {
	f := newFinishFixture(t)
	f.mail.err = errRateLimit
	inv := f.interrupted(time.Hour, nil)
	_ = f.files.Write(f.tenant.ID, RideName(finishKey), []byte("%PDF-ride"))
	if _, err := f.docs.SendEmail(f.kind, f.tenant.ID, inv.ID, ""); !errors.Is(err, ErrEmailSendFailed) {
		t.Fatalf("err = %v, want ErrEmailSendFailed", err)
	}
	f.check(inv.ID, 1, EmailErrorSendFailed, false)
}

func TestFinish_NothingToEmail(t *testing.T) {
	for name, fields := range map[string]map[string]any{
		"buyer without email": {"patient_id": nil},
		"test environment":    {"sri_environment": tenant_models.SriEnvironmentTest},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFinishFixture(t)
			inv := f.interrupted(time.Hour, fields)
			f.sweep()
			f.check(inv.ID, 0, "", false)
			if !f.files.Exists(f.tenant.ID, RideName(finishKey)) {
				t.Error("RIDE not stored")
			}
		})
	}
}

// Documents authorized before finishing_since existed look the same but for it.
func TestFinish_OldDocumentsAreLeftAlone(t *testing.T) {
	f := newFinishFixture(t)
	inv := f.interrupted(time.Hour, map[string]any{"finishing_since": nil})
	f.sweep()
	f.check(inv.ID, 0, "", false)
	if f.renders != 0 {
		t.Errorf("renders = %d, want 0", f.renders)
	}
}

func TestFinish_ManualSendReplacesTheAutomaticOne(t *testing.T) {
	f := newFinishFixture(t)
	inv := f.interrupted(time.Hour, nil)
	_ = f.files.Write(f.tenant.ID, RideName(finishKey), []byte("%PDF-ride"))
	if _, err := f.docs.SendEmail(f.kind, f.tenant.ID, inv.ID, "otro@example.com"); err != nil {
		t.Fatalf("SendEmail: %v", err)
	}
	if key := f.mail.sent[0].email.IdempotencyKey; key != "" {
		t.Errorf("key = %q: a user's resend must always go out", key)
	}
	f.age(inv.ID)
	f.sweep()
	f.check(inv.ID, 1, "", false)
}

type lockedMailer struct {
	mu   sync.Mutex
	sent int
}

func (m *lockedMailer) SendSriDocument(string, mailer.SriDocumentEmail) error {
	time.Sleep(20 * time.Millisecond)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent++
	return nil
}

func TestFinish_ConcurrentSweepsEmailOnce(t *testing.T) {
	f := newFinishFixture(t)
	m := &lockedMailer{}
	f.docs.WithMailer(m, nil)
	inv := f.interrupted(time.Hour, nil)
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(f.sweep)
	}
	wg.Wait()
	f.check(inv.ID, 0, "", false)
	if m.sent != 1 || f.renders != 1 {
		t.Errorf("emails = %d renders = %d, want 1 and 1", m.sent, f.renders)
	}
}
