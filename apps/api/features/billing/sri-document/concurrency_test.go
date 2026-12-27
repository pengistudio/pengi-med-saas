package sri_document

import (
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"pengi-med-saas/core/tenantfiles"
	billing_models "pengi-med-saas/features/billing/models"
	tenant_models "pengi-med-saas/features/tenants/models"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// Two tasks for one document can run at once (a task redelivered after a broker
// reconnection, a second API instance), and so can a task and a user's request.
// These tests force the orders that break ADR 0001:
// one access key per document, never resent while the SRI holds it.

// beforeNextUpdate runs fn right before the next UPDATE any code sends to f.db:
// after whatever that code read, before it writes.
func (f *fixture) beforeNextUpdate(fn func()) {
	f.t.Helper()
	var done atomic.Bool // not sync.Once: fn updates too
	if err := f.db.Callback().Update().Before("gorm:begin_transaction").Register("test:interleave", func(*gorm.DB) {
		if done.CompareAndSwap(false, true) {
			fn()
		}
	}); err != nil {
		f.t.Fatal(err)
	}
}

func TestInterleaved_SecondTaskKeepsTheFirstOnesAccessKey(t *testing.T) {
	f := newFixture(t)
	f.gateway.receptionErr = fmt.Errorf("timeout: %w", ErrUnreachable)
	f.gateway.unknownKey = true
	inv := f.invoice(billing_models.InvoiceStatusPending)

	// Every build differs, as when the customer is edited between attempts.
	builds := 0
	f.kind.BuildXML = func(_ *gorm.DB, _ uint, _ tenant_models.Tenant, accessKey, _ string) (string, error) {
		builds++
		return fmt.Sprintf("<factura>%s build %d</factura>", accessKey, builds), nil
	}

	// Task B is about to claim when task A runs a whole attempt: the document
	// is sent (the SRI may have it) and ends in connection_error, claimable.
	var first string
	f.beforeNextUpdate(func() {
		_ = f.process(inv.ID)
		first = *f.reload(inv.ID).AccessKey
		f.submittedAgo(inv.ID, ResendAfter)
	})
	_ = f.process(inv.ID)

	if f.gateway.receptionCalls != 2 {
		t.Fatalf("submissions = %d, want 2 (one per task)", f.gateway.receptionCalls)
	}
	if got := *f.reload(inv.ID).AccessKey; got != first {
		t.Fatalf("second access key for one sequential: %s, then %s", first, got)
	}
	if sent := f.gateway.submitted; sent[0] != sent[1] {
		t.Fatalf("the unanswered comprobante was not resent as it was: %v", sent)
	}
}

// slowAnswer runs beforeAnswer between the SRI's first decision and its return.
type slowAnswer struct {
	*fakeGateway
	answered     bool
	beforeAnswer func()
}

func (g *slowAnswer) QueryAuthorization(key, env string) (Authorization, error) {
	if !g.answered {
		g.answered = true
		g.beforeAnswer()
	}
	return g.fakeGateway.QueryAuthorization(key, env)
}

func TestInterleaved_LateRejectionDoesNotTouchTheResentDocument(t *testing.T) {
	f := newFixture(t)
	inv := f.invoice(billing_models.InvoiceStatusValidated)
	key := "0109202601179001122300110010010000001231234567810"
	xml := signedXMLName(f.kind, key)
	f.db.Model(&inv).Update("access_key", key)
	f.gateway.auth = Authorization{Status: NotAuthorized, Message: "NO AUTORIZADO"}

	// B's answer is on its way back when A records its own, the user retries and
	// the document is being sent again.
	gw := &slowAnswer{fakeGateway: f.gateway}
	f.docs.gateway = gw
	gw.beforeAnswer = func() {
		_ = f.process(inv.ID)
		_ = f.files.Write(f.tenant.ID, xml, []byte("<signed>corrected</signed>"))
		f.db.Model(&inv).UpdateColumn("status", billing_models.InvoiceStatusSigned)
	}
	if err := f.process(inv.ID); err != nil {
		t.Fatal(err)
	}

	if got := f.reload(inv.ID).Status; got != billing_models.InvoiceStatusSigned {
		t.Fatalf("status = %q: a retry would now send a document the SRI is receiving", got)
	}
	if !f.files.Exists(f.tenant.ID, xml) {
		t.Fatal("removed the signed XML being sent")
	}
}

func TestInterleaved_DoubleClickDoesNotRestartARunningAttempt(t *testing.T) {
	f := newFixture(t)
	inv := f.invoice(billing_models.InvoiceStatusFailed)

	// The second request read "failed"; before it writes, the first one's task
	// is already sending the document.
	f.beforeNextUpdate(func() {
		f.db.Model(&inv).UpdateColumn("status", billing_models.InvoiceStatusSigned)
	})
	if err := f.docs.Enqueue(f.db, f.kind, uint64(inv.ID)); err != nil {
		t.Fatal(err)
	}
	if got := f.reload(inv.ID).Status; got != billing_models.InvoiceStatusSigned {
		t.Fatalf("status = %q: a second attempt can start while the first one is sending", got)
	}
}

func TestAttempt_PastItsLeaseNeverSubmitsNorRecordsAFailure(t *testing.T) {
	for _, signErr := range []error{nil, fmt.Errorf("sign: %w", ErrUnreachable)} {
		f := newFixture(t)
		f.gateway.signErr = signErr
		inv := f.invoice(billing_models.InvoiceStatusProcessing)
		doc, err := f.docs.load(f.docs.db, f.kind, uint64(inv.ID))
		if err != nil {
			t.Fatal(err)
		}
		if err := f.docs.attempt(f.kind, doc, time.Now().Add(-attemptLease)); !IsRetryable(err) {
			t.Fatalf("err = %v, want retryable", err)
		}
		if f.gateway.receptionCalls != 0 {
			t.Fatal("submitted a document another attempt may own")
		}
		if f.signedXML(f.reload(inv.ID)) != "" {
			t.Fatal("stored its XML over the one another attempt may have sent")
		}
		if got := f.reload(inv.ID).Status; got == billing_models.InvoiceStatusConnectionError {
			t.Fatal("a late failure made the document claimable while another attempt may own it")
		}
	}
}

// overlapGateway counts, per comprobante, submissions that overlap another one
// or follow a reception.
type overlapGateway struct {
	mu       sync.Mutex
	inFlight map[string]bool
	received map[string]bool
	attempts map[string]int
	resent   int
}

func (g *overlapGateway) Sign(_ []byte, _ string, xml string) (string, error) { return xml, nil }

// SubmitForReception fails the first try of each document, so duplicates find
// it claimable again.
func (g *overlapGateway) SubmitForReception(xml string, _ string) error {
	g.mu.Lock()
	if g.inFlight[xml] || g.received[xml] {
		g.resent++
	}
	g.inFlight[xml] = true
	g.attempts[xml]++
	ok := g.attempts[xml] > 1
	g.mu.Unlock()
	time.Sleep(2 * time.Millisecond)
	g.mu.Lock()
	defer g.mu.Unlock()
	g.inFlight[xml] = false
	g.received[xml] = ok
	if !ok {
		return ErrUnreachable
	}
	return nil
}

func (g *overlapGateway) QueryAuthorization(string, string) (Authorization, error) {
	return Authorization{Status: Authorized, AuthorizedAt: time.Now()}, nil
}

// Every document's task delivered several times to 10 goroutines at once.
func TestConcurrentDuplicateTasks_OneKeyPerDocumentAndNoResend(t *testing.T) {
	const docs, copies, workers = 12, 6, 10
	f := newFixture(t)
	gw := &overlapGateway{inFlight: map[string]bool{}, received: map[string]bool{}, attempts: map[string]int{}}
	files := tenantfiles.Disk(filepath.Join(t.TempDir(), "tenants"))
	if err := files.Write(f.tenant.ID, certificateName, []byte("p12")); err != nil {
		t.Fatal(err)
	}
	f.kind.OnAuthorized = nil
	l := New(f.db, zap.NewNop(), gw, f.publisher, Documents{Files: files})

	var ids []uint
	for range docs {
		inv := f.invoice(billing_models.InvoiceStatusPending)
		ids = append(ids, inv.ID)
	}
	tasks := make(chan uint, docs*copies)
	for range copies {
		for _, id := range ids {
			tasks <- id
		}
	}
	close(tasks)
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for id := range tasks {
				_ = l.Process(f.kind, uint64(id))
			}
		})
	}
	wg.Wait()

	// The queue's own retry of a document whose other copies were all skipped
	// while its first try was running.
	for _, id := range ids {
		_ = l.Process(f.kind, uint64(id))
	}

	if gw.resent != 0 {
		t.Errorf("%d submissions of a document the SRI was receiving or had received", gw.resent)
	}
	if len(gw.attempts) != docs {
		t.Errorf("%d access keys submitted for %d documents", len(gw.attempts), docs)
	}
	for _, id := range ids {
		if got := f.reload(id).Status; got != billing_models.InvoiceStatusAuthorized {
			t.Errorf("invoice %d = %q, want authorized", id, got)
		}
	}
}

// A refused comprobante's XML is gone by the time another task can claim the
// document, so that task builds the corrected one instead of resending it.
func TestInterleaved_TaskAfterARefusalBuildsAgain(t *testing.T) {
	f := newFixture(t)
	f.gateway.receptionErr = &Rejection{Message: "[SRI-ERROR] FIRMA INVALIDA (ID 39)", Identifiers: []string{"39"}}
	inv := f.invoice(billing_models.InvoiceStatusPending)
	f.beforeNextUpdate(func() { _ = f.process(inv.ID) })
	_ = f.process(inv.ID)

	if f.gateway.receptionCalls != 2 || f.gateway.signCalls != 2 {
		t.Fatalf("submissions %d, signatures %d, want 2 and 2", f.gateway.receptionCalls, f.gateway.signCalls)
	}
	if got := f.reload(inv.ID); f.signedXML(got) != "" {
		t.Fatal("kept a refused signed XML")
	}
}
