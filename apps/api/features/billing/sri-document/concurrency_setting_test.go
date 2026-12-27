package sri_document

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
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

func TestConsumers_OnePerKindByDefaultAndNPerKind(t *testing.T) {
	l := &Lifecycle{}
	for n, want := range map[int]int{1: 3, 5: 15} {
		if got := len(l.Consumers(n, Kinds...)); got != want {
			t.Errorf("Consumers(%d) = %d consumers, want %d", n, got, want)
		}
	}
}

// memoryQueue stands in for RabbitMQ: consumers take one task at a time and a
// retryable failure goes back to the queue, up to three times.
type memoryQueue struct {
	tasks   chan queuedTask
	pending atomic.Int64
}

type queuedTask struct {
	body    []byte
	attempt int
}

func (q *memoryQueue) Publish(_ string, body []byte) error {
	q.push(queuedTask{body: body})
	return nil
}

func (q *memoryQueue) push(task queuedTask) {
	q.pending.Add(1)
	q.tasks <- task
}

func (q *memoryQueue) consume(handle func([]byte) error) {
	for task := range q.tasks {
		if err := handle(task.body); err != nil && IsRetryable(err) && task.attempt < 3 {
			q.push(queuedTask{task.body, task.attempt + 1})
		}
		q.pending.Add(-1)
	}
}

// strictSRI fails the test's rules instead of tolerating them: it counts a
// document sent while it is being received or after it was, a second access key
// for one document and a certificate or tenant that is not the document's.
type strictSRI struct {
	mu          sync.Mutex
	failFirst   error             // answer to each document's first submission
	inFlight    map[string]bool   // by signed XML
	received    map[string]string // access key → signed XML
	tries       map[string]int
	violations  []string
	busy, peak  int
	certificate map[string]string // certificate → password
}

func (s *strictSRI) violation(format string, args ...any) {
	s.violations = append(s.violations, fmt.Sprintf(format, args...))
}

func (s *strictSRI) Sign(p12 []byte, password, xml string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.certificate[string(p12)] != password || !strings.Contains(xml, "<ruc>"+string(p12)+"</ruc>") {
		s.violation("signed %s with the certificate %s", xml, p12)
	}
	return xml, nil
}

func (s *strictSRI) SubmitForReception(xml, _ string) error {
	s.mu.Lock()
	s.tries[xml]++
	first := s.tries[xml] == 1
	if s.inFlight[xml] {
		s.violation("sent while the SRI was receiving it: %s", xml)
	}
	if _, ok := s.received[xml]; ok {
		s.violation("sent again after reception: %s", xml)
	}
	s.inFlight[xml] = true
	s.busy++
	s.peak = max(s.peak, s.busy)
	s.mu.Unlock()
	time.Sleep(5 * time.Millisecond)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.inFlight[xml] = false
	s.busy--
	if first && s.failFirst != nil {
		return s.failFirst
	}
	s.received[xml] = xml
	return nil
}

func (s *strictSRI) QueryAuthorization(string, string) (Authorization, error) {
	return Authorization{Status: Authorized, AuthorizedAt: time.Now()}, nil
}

// Documents of several tenants, each queued twice, while Sweep keeps queueing
// them again, with n consumers: every one is authorized once, with one key and
// its own tenant's certificate. The access key carries the RUC, and BuildXML
// puts the document's ID next to it.
func TestConcurrency_ManyTenantsDuplicatesAndSweep(t *testing.T) {
	for _, n := range []int{1, 5} {
		for name, failFirst := range map[string]error{
			"SRI answers":              nil,
			"SRI unreachable at first": fmt.Errorf("timeout: %w", ErrUnreachable),
		} {
			t.Run(fmt.Sprintf("%d at once, %s", n, name), func(t *testing.T) {
				const tenants, perTenant = 3, 6
				f := newFixture(t)
				sri := &strictSRI{failFirst: failFirst, inFlight: map[string]bool{}, received: map[string]string{}, tries: map[string]int{}, certificate: map[string]string{}}
				files := tenantfiles.Disk(filepath.Join(t.TempDir(), "tenants"))
				f.kind.OnAuthorized = nil
				builds := map[uint]string{}
				var buildsMu sync.Mutex
				f.kind.BuildXML = func(_ *gorm.DB, id uint, tenant tenant_models.Tenant, key, _ string) (string, error) {
					buildsMu.Lock()
					defer buildsMu.Unlock()
					if old, ok := builds[id]; ok && old != key {
						t.Errorf("document %d has two access keys: %s and %s", id, old, key)
					}
					builds[id] = key
					return fmt.Sprintf("<factura><ruc>%s</ruc>%s #%d</factura>", tenant.TaxID, key, id), nil
				}
				queue := &memoryQueue{tasks: make(chan queuedTask, 10000)}
				l := New(f.db, zap.NewNop(), sri, queue, Documents{Files: files})

				var ids []uint
				owner := map[uint]string{}
				for i := range tenants {
					tenant := f.tenant
					if i > 0 {
						tenant.ID = 0
						tenant.TaxID = fmt.Sprintf("179001122%d001", i)
						tenant.Slug += fmt.Sprint(i)
						tenant.DisplayToken += fmt.Sprint(i)
						tenant.SriPassword = fmt.Sprintf("secret-%d", i)
						if err := f.db.Create(&tenant).Error; err != nil {
							t.Fatal(err)
						}
					}
					sri.certificate[tenant.TaxID] = tenant.SriPassword
					if err := files.Write(tenant.ID, certificateName, []byte(tenant.TaxID)); err != nil {
						t.Fatal(err)
					}
					for seq := range perTenant {
						inv := f.invoice(billing_models.InvoiceStatusDraft)
						if err := f.db.Model(&inv).Updates(map[string]any{"tenant_id": tenant.ID, "sequential": fmt.Sprintf("%09d", seq+1)}).Error; err != nil {
							t.Fatal(err)
						}
						ids = append(ids, inv.ID)
						owner[inv.ID] = tenant.TaxID
					}
				}

				var consumers sync.WaitGroup
				for range n {
					consumers.Go(func() { queue.consume(l.HandleTask(f.kind)) })
				}
				for range 2 {
					for _, id := range ids {
						if err := l.Enqueue(l.db, f.kind, uint64(id)); err != nil && !errors.Is(err, ErrAlreadyAuthorized) {
							t.Fatal(err)
						}
					}
				}
				// Sweep sees every waiting document as due, all along.
				for start := time.Now(); queue.pending.Load() > 0 && time.Since(start) < 30*time.Second; time.Sleep(5 * time.Millisecond) {
					if time.Since(start) < 200*time.Millisecond {
						f.db.Model(&billing_models.Invoice{}).
							Where("status IN ?", []string{billing_models.InvoiceStatusPending, billing_models.InvoiceStatusValidated}).
							UpdateColumn("updated_at", time.Now().Add(-PendingRequeueAfter-time.Minute))
						l.Sweep(f.kind)
					}
				}
				close(queue.tasks)
				consumers.Wait()

				for _, v := range sri.violations {
					t.Error(v)
				}
				if sri.peak > n {
					t.Errorf("%d submissions at once with %d consumers", sri.peak, n)
				}
				if n > 1 && sri.peak < 2 {
					t.Error("documents were not processed at the same time")
				}
				if len(sri.received) != len(ids) {
					t.Errorf("%d comprobantes received for %d documents", len(sri.received), len(ids))
				}
				for _, id := range ids {
					inv := f.reload(id)
					if inv.Status != billing_models.InvoiceStatusAuthorized {
						t.Errorf("invoice %d = %q, want authorized", id, inv.Status)
					}
					if inv.AccessKey == nil || *inv.AccessKey != builds[id] || (*inv.AccessKey)[10:23] != owner[id] {
						t.Errorf("invoice %d of %s has the access key %v", id, owner[id], inv.AccessKey)
					}
				}
			})
		}
	}
}
