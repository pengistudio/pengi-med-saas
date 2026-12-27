package sri_document

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	billing_models "pengi-med-saas/features/billing/models"
)

// A submission the SRI did not answer (timeout, connection cut) is not sent
// again while the SRI may still be processing it (ADR 0001).

// submittedAgo backdates a document's last submission.
func (f *fixture) submittedAgo(id uint, ago time.Duration) {
	f.t.Helper()
	if err := f.db.Model(f.kind.newModel()).Where("id = ?", id).UpdateColumn("submitted_at", time.Now().Add(-ago)).Error; err != nil {
		f.t.Fatalf("backdate submission: %v", err)
	}
}

// eachKind runs fn with a pending document of each kind of comprobante.
func eachKind(t *testing.T, fn func(t *testing.T, f *fixture, id uint)) {
	issued := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	for _, kind := range Kinds {
		t.Run(kind.Name, func(t *testing.T) {
			f := newFixture(t)
			f.kind.Name, f.kind.Queue, f.kind.Folder = kind.Name, kind.Queue, kind.Folder
			f.kind.Model, f.kind.MessageIDField = kind.Model, kind.MessageIDField
			var id uint
			switch kind.Model.(type) {
			case *billing_models.CreditNote:
				if err := f.db.AutoMigrate(&billing_models.CreditNote{}, &billing_models.CreditNoteItem{}); err != nil {
					t.Fatal(err)
				}
				doc := billing_models.CreditNote{TenantID: f.tenant.ID, DocumentCode: "04", EmissionType: "1", Sequential: "000000123",
					IssueDate: issued, EstablishmentCode: "001", EmissionPointCode: "001", Status: billing_models.InvoiceStatusPending}
				if err := f.db.Omit("Invoice").Create(&doc).Error; err != nil {
					t.Fatal(err)
				}
				id = doc.ID
			case *billing_models.DebitNote:
				if err := f.db.AutoMigrate(&billing_models.DebitNote{}, &billing_models.DebitNoteMotive{}); err != nil {
					t.Fatal(err)
				}
				doc := billing_models.DebitNote{TenantID: f.tenant.ID, DocumentCode: "05", EmissionType: "1", Sequential: "000000123",
					IssueDate: issued, EstablishmentCode: "001", EmissionPointCode: "001", Status: billing_models.InvoiceStatusPending}
				if err := f.db.Omit("Invoice").Create(&doc).Error; err != nil {
					t.Fatal(err)
				}
				id = doc.ID
			default:
				id = f.invoice(billing_models.InvoiceStatusPending).ID
			}
			fn(t, f, id)
		})
	}
}

// expect checks a document's status and how many times it was sent, always as
// the same XML (its content is its access key).
func (f *fixture) expect(id uint, status string, sent int) {
	f.t.Helper()
	doc, err := f.docs.load(f.docs.db, f.kind, uint64(id))
	if err != nil {
		f.t.Fatal(err)
	}
	if doc.Status != status || len(f.gateway.submitted) != sent {
		f.t.Fatalf("status = %q after %d submissions, want %q after %d", doc.Status, len(f.gateway.submitted), status, sent)
	}
	for _, xml := range f.gateway.submitted {
		if want := "<signed><factura>" + *doc.AccessKey + "</factura></signed>"; xml != want {
			f.t.Fatalf("submitted %q, want %q", xml, want)
		}
	}
}

// unanswered leaves the document submitted once, without an answer.
func (f *fixture) unanswered(id uint) {
	f.t.Helper()
	f.gateway.unknownKey = true
	f.gateway.receptionErr = fmt.Errorf("timeout: %w", ErrUnreachable)
	if err := f.process(id); !IsRetryable(err) {
		f.t.Fatalf("err = %v, want retryable", err)
	}
	f.gateway.receptionErr = nil
}

func TestUnanswered_FoundAtTheSriIsNotResent(t *testing.T) {
	eachKind(t, func(t *testing.T, f *fixture, id uint) {
		f.unanswered(id)
		// Still processing: the query knows nothing of the key.
		if err := f.process(id); !IsRetryable(err) {
			t.Fatalf("err = %v, want retryable", err)
		}
		f.expect(id, billing_models.InvoiceStatusConnectionError, 1)

		f.gateway.unknownKey = false // processed
		if err := f.process(id); err != nil {
			t.Fatal(err)
		}
		f.expect(id, billing_models.InvoiceStatusAuthorized, 1)
	})
}

func TestUnanswered_LostSubmissionIsResentAfterTheWait(t *testing.T) {
	eachKind(t, func(t *testing.T, f *fixture, id uint) {
		f.unanswered(id)
		f.submittedAgo(id, ResendAfter-time.Minute)
		_ = f.process(id)
		f.expect(id, billing_models.InvoiceStatusConnectionError, 1)

		f.submittedAgo(id, ResendAfter)
		if err := f.process(id); err != nil {
			t.Fatal(err)
		}
		f.expect(id, billing_models.InvoiceStatusAuthorized, 2)
	})
}

// The authorization service being down must not strand a lost document.
func TestUnanswered_IsResentAfterTheWaitEvenIfTheSriCannotBeAsked(t *testing.T) {
	f := newFixture(t)
	inv := f.invoice(billing_models.InvoiceStatusPending)
	f.unanswered(inv.ID)
	f.gateway.unknownKey, f.gateway.authErr = false, ErrUnreachable
	_ = f.process(inv.ID)
	f.expect(inv.ID, billing_models.InvoiceStatusConnectionError, 1)
	f.submittedAgo(inv.ID, ResendAfter)
	if err := f.process(inv.ID); err != nil {
		t.Fatal(err)
	}
	f.expect(inv.ID, billing_models.InvoiceStatusValidated, 2)
}

func TestUnanswered_InProcessAtTheSriCountsAsReceived(t *testing.T) {
	f := newFixture(t)
	inv := f.invoice(billing_models.InvoiceStatusPending)
	f.unanswered(inv.ID)
	f.gateway.unknownKey, f.gateway.auth = false, Authorization{Status: AuthorizationPending, InProcess: true}
	if err := f.process(inv.ID); err != nil {
		t.Fatal(err)
	}
	f.expect(inv.ID, billing_models.InvoiceStatusValidated, 1)
	if f.reload(inv.ID).ReceivedAt == nil {
		t.Fatal("received_at not recorded")
	}
}

// Neither the user's retry nor a sweep skips the wait.
func TestUnanswered_UserRetryAndSweepDoNotResend(t *testing.T) {
	eachKind(t, func(t *testing.T, f *fixture, id uint) {
		f.unanswered(id)
		if err := f.docs.Enqueue(f.tenantDB(f.tenant.ID), f.kind, uint64(id)); err != nil {
			t.Fatal(err)
		}
		f.docs.Sweep(f.kind)
		for _, m := range f.publisher.messages {
			_ = f.docs.HandleTask(f.kind)([]byte(m.body))
		}
		if len(f.publisher.messages) == 0 {
			t.Fatal("the user's retry was not queued")
		}
		f.expect(id, billing_models.InvoiceStatusConnectionError, 1)
	})
}

// The API died mid-send: the submission was recorded before it started.
func TestUnanswered_WorkerDiedWhileSending(t *testing.T) {
	eachKind(t, func(t *testing.T, f *fixture, id uint) {
		f.unanswered(id)
		stuck := time.Now().Add(-StuckThreshold - time.Minute)
		f.db.Model(f.kind.newModel()).Where("id = ?", id).UpdateColumns(map[string]any{
			"status": billing_models.InvoiceStatusSigned, "updated_at": stuck, "submitted_at": stuck})
		f.gateway.unknownKey = false // the SRI did receive it
		f.docs.Sweep(f.kind)
		if len(f.publisher.messages) != 1 {
			t.Fatalf("swept %d documents, want 1", len(f.publisher.messages))
		}
		if err := f.docs.HandleTask(f.kind)([]byte(f.publisher.messages[0].body)); err != nil {
			t.Fatal(err)
		}
		f.expect(id, billing_models.InvoiceStatusAuthorized, 1)
	})
}

// The connection was never opened: nothing to wait for.
func TestNotSent_IsRetriedWithoutWaiting(t *testing.T) {
	eachKind(t, func(t *testing.T, f *fixture, id uint) {
		f.gateway.unknownKey = true
		f.gateway.receptionErr = fmt.Errorf("refused: %w", ErrNotSent)
		if err := f.process(id); !IsRetryable(err) {
			t.Fatalf("err = %v, want retryable", err)
		}
		f.gateway.receptionErr = nil
		if err := f.process(id); err != nil {
			t.Fatal(err)
		}
		f.expect(id, billing_models.InvoiceStatusAuthorized, 2)
	})
}

// A resend that never left keeps the doubt about the submission before it.
func TestNotSent_KeepsTheEarlierUnansweredSubmission(t *testing.T) {
	f := newFixture(t)
	inv := f.invoice(billing_models.InvoiceStatusPending)
	f.unanswered(inv.ID)
	f.submittedAgo(inv.ID, ResendAfter)
	before := f.reload(inv.ID).SubmittedAt
	f.gateway.receptionErr = ErrNotSent
	_ = f.process(inv.ID)
	if got := f.reload(inv.ID).SubmittedAt; got == nil || !got.Equal(*before) {
		t.Fatalf("submitted_at = %v, want the unanswered submission's %v", got, before)
	}
}

// A NO AUTORIZADO is this XML's decision only if no earlier one was decided.
func TestUnanswered_NotAuthorized(t *testing.T) {
	f := newFixture(t)
	first := f.invoice(billing_models.InvoiceStatusPending)
	f.unanswered(first.ID)
	f.gateway.unknownKey, f.gateway.auth = false, Authorization{Status: NotAuthorized, Message: "FIRMA INVALIDA"}
	if err := f.process(first.ID); err != nil {
		t.Fatal(err)
	}
	f.expect(first.ID, billing_models.InvoiceStatusRejected, 1)

	// Corrected and resent by the user, unanswered: the SRI still lists the old
	// decision, which must not reject the new XML.
	if err := f.docs.Enqueue(f.tenantDB(f.tenant.ID), f.kind, uint64(first.ID)); err != nil {
		t.Fatal(err)
	}
	f.unanswered(first.ID)
	f.gateway.unknownKey = false
	_ = f.process(first.ID)
	f.expect(first.ID, billing_models.InvoiceStatusConnectionError, 2)
}

func TestHTTPGateway_TellsNotSentFromUnanswered(t *testing.T) {
	reception := func(message string) error {
		g := signerStub(t, map[string]stubResponse{"/validate/test": {422, map[string]any{"message": message}}})
		return g.SubmitForReception("<signed/>", "1")
	}
	for message, notSent := range map[string]bool{
		"Error SOAP al validar comprobante: connect ECONNREFUSED 127.0.0.1:443":  true,
		"connect ETIMEDOUT 127.0.0.1:443":                                        true,
		"getaddrinfo ENOTFOUND sri.invalid":                                      true,
		"Error SOAP al validar comprobante: socket hang up":                      false,
		"Error SOAP al validar comprobante: read ECONNRESET":                     false,
		"Error SOAP al validar comprobante: Request failed with status code 504": false,
		"Respuesta inválida del SRI (sin 'respuestaRecepcionComprobante')":       false,
	} {
		err := reception(message)
		if !IsRetryable(err) || errors.Is(err, ErrNotSent) != notSent {
			t.Errorf("%q: err = %v, want not sent = %v", message, err, notSent)
		}
	}
	if err := unreachableGateway(t).SubmitForReception("<signed/>", "1"); !errors.Is(err, ErrNotSent) {
		t.Errorf("signer refused the connection: %v, want not sent", err)
	}
	cut := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }))
	defer cut.Close()
	t.Setenv("SRI_SIGNER_SERVICE_URL", cut.URL)
	if err := NewHTTPGateway().SubmitForReception("<signed/>", "1"); !IsRetryable(err) || errors.Is(err, ErrNotSent) {
		t.Errorf("signer cut the connection: %v, want unanswered", err)
	}
}
