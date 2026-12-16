package sri_document

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"pengi-med-saas/core/utils"
	billing_models "pengi-med-saas/features/billing/models"
	sri_services "pengi-med-saas/features/billing/sri/services"
	tenant_models "pengi-med-saas/features/tenants/models"
	"pengi-med-saas/i18n/catalog"
	i18n_messages "pengi-med-saas/i18n/messages"

	"gorm.io/gorm"
)

// Every error_code the lifecycle can persist is built from maps, so the
// catalog test (which reads literal keys) cannot see them: check them here.
func TestErrorCodes_AreCatalogKeysThatFitTheColumn(t *testing.T) {
	c, err := catalog.Load(i18n_messages.FS)
	if err != nil {
		t.Fatal(err)
	}
	codes := []string{ErrorCodeAuthorizationOverdue, ErrorCodeConnection, ErrorCodeReturned, ErrorCodeNotAuthorized, ErrorCodeInternal}
	for _, code := range sriErrorCodes {
		codes = append(codes, code)
	}
	for _, code := range signerErrorCodes {
		codes = append(codes, code)
	}
	for _, code := range buildErrorCodes {
		codes = append(codes, code)
	}
	for _, lang := range []string{"es", "en"} {
		keys := map[string]bool{}
		for _, k := range c.Keys(lang) {
			keys[k] = true
		}
		for _, code := range codes {
			if !keys[code] {
				t.Errorf("%s: %q is not in the message catalog", lang, code)
			}
			if len(code) > 100 {
				t.Errorf("%q is longer than error_code (size 100)", code)
			}
		}
	}
}

func TestSriErrorCode_FirstMappedIdentifierWins(t *testing.T) {
	cases := []struct {
		ids  []string
		want string
	}{
		{[]string{"52"}, "billing.sri_document.error.sri.52"},
		{[]string{"99", "65", "35"}, "billing.sri_document.error.sri.65"},
		{[]string{"99"}, ErrorCodeReturned},
		{nil, ErrorCodeReturned},
	}
	for _, c := range cases {
		if got := sriErrorCode(c.ids, ErrorCodeReturned); got != c.want {
			t.Errorf("sriErrorCode(%v) = %q, want %q", c.ids, got, c.want)
		}
	}
}

func TestHTTPGateway_ReadsEveryMensajeOfAVerdict(t *testing.T) {
	// The new signer relays every mensaje structured; the second one decides.
	g := signerStub(t, map[string]stubResponse{
		"/validate/test": {422, map[string]any{
			"message": "[SRI-ERROR] ARCHIVO NO CUMPLE (ID 35) - x\n[SRI-ERROR] CLAVE ACCESO REGISTRADA (ID 43) - y",
			"data": map[string]any{"status": "DEVUELTA", "mensajes": []map[string]any{
				{"identificador": "35", "mensaje": "ARCHIVO NO CUMPLE", "tipo": "ERROR"},
				{"identificador": "43", "mensaje": "CLAVE ACCESO REGISTRADA", "tipo": "ERROR"},
			}},
		}},
	})
	if err := g.SubmitForReception("<signed/>", "1"); err != nil {
		t.Fatalf("a 43 anywhere in the array means received, got %v", err)
	}

	// An older signer only relays text: identifiers are parsed out of it.
	g = signerStub(t, map[string]stubResponse{
		"/validate/test": {422, map[string]any{"message": "[SRI-ERROR] ERROR EN DIFERENCIAS (ID 52) - total"}},
	})
	var rejection *Rejection
	if err := g.SubmitForReception("<signed/>", "1"); !errors.As(err, &rejection) || fmt.Sprint(rejection.Identifiers) != "[52]" {
		t.Fatalf("err = %#v, want a Rejection with identifier 52", err)
	}

	g = signerStub(t, map[string]stubResponse{
		"/authorization/test": {422, map[string]any{
			"message": "[SRI-ERROR] FIRMA INVALIDA (ID 39) - a\n[SRI-ERROR] FECHA EXTEMPORANEA (ID 65) - b",
			"data":    map[string]any{"mensajes": []map[string]any{{"identificador": "39"}, {"identificador": "65"}}},
		}},
	})
	auth, err := g.QueryAuthorization("key", "1")
	if err != nil || auth.Status != NotAuthorized || fmt.Sprint(auth.Identifiers) != "[39 65]" {
		t.Fatalf("auth = %+v err = %v, want NotAuthorized with [39 65]", auth, err)
	}
}

func TestHTTPGateway_InProcessingAtReceptionIsReceived(t *testing.T) {
	g := signerStub(t, map[string]stubResponse{
		"/validate/test": {422, map[string]any{"message": "[SRI-ERROR] CLAVE DE ACCESO EN PROCESAMIENTO (ID 70) - x"}},
	})
	if err := g.SubmitForReception("<signed/>", "1"); err != nil {
		t.Fatalf("ID 70 means the SRI has it, got %v", err)
	}
}

func TestHTTPGateway_SignerCausesBecomeSigningErrors(t *testing.T) {
	for code := range signerErrorCodes {
		g := signerStub(t, map[string]stubResponse{
			"/sign": {422, map[string]any{"code": code, "message": "cause " + code}},
		})
		_, err := g.Sign([]byte("p12"), "pw", "<factura/>")
		var signingErr *SigningError
		if !errors.As(err, &signingErr) || signingErr.Code != code || errors.Is(err, ErrUnreachable) {
			t.Errorf("%s: err = %#v, want a SigningError", code, err)
		}
	}
	// An unknown failure stays a plain (internal) error.
	g := signerStub(t, map[string]stubResponse{"/sign": {500, map[string]any{"message": "Internal server error"}}})
	_, err := g.Sign([]byte("p12"), "pw", "<factura/>")
	var signingErr *SigningError
	var signerErr *utils.SignerError
	if errors.As(err, &signingErr) || !errors.As(err, &signerErr) || signerErr.Status != 500 {
		t.Fatalf("err = %#v, want a plain SignerError", err)
	}
}

func TestProcess_MapsSigningAndSriCausesToErrorCodes(t *testing.T) {
	cases := map[string]struct {
		setup  func(g *fakeGateway)
		status string
		code   string
	}{
		"wrong password": {func(g *fakeGateway) { g.signErr = &SigningError{Code: "P12_PASSWORD", Message: "bad"} },
			billing_models.InvoiceStatusFailed, ErrorCodeSignatureWrongPassword},
		"expired P12": {func(g *fakeGateway) { g.signErr = &SigningError{Code: "P12_EXPIRED", Message: "expired"} },
			billing_models.InvoiceStatusFailed, ErrorCodeSignatureExpired},
		"returned 52": {func(g *fakeGateway) { g.receptionErr = &Rejection{Message: "(ID 52)", Identifiers: []string{"52"}} },
			billing_models.InvoiceStatusFailed, "billing.sri_document.error.sri.52"},
		"returned unmapped": {func(g *fakeGateway) { g.receptionErr = &Rejection{Message: "(ID 99)", Identifiers: []string{"99"}} },
			billing_models.InvoiceStatusFailed, ErrorCodeReturned},
		"not authorized 39": {func(g *fakeGateway) {
			g.auth = Authorization{Status: NotAuthorized, Message: "(ID 39)", Identifiers: []string{"39"}}
		}, billing_models.InvoiceStatusRejected, "billing.sri_document.error.sri.39"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			c.setup(f.gateway)
			inv := f.invoice(billing_models.InvoiceStatusPending)
			err := f.docs.Process(f.kind, uint64(inv.ID))
			if IsRetryable(err) {
				t.Fatalf("err = %v must not be retried automatically", err)
			}
			got := f.reload(inv.ID)
			if got.Status != c.status || got.ErrorCode == nil || *got.ErrorCode != c.code {
				t.Fatalf("status=%s code=%v, want %s %s", got.Status, got.ErrorCode, c.status, c.code)
			}
		})
	}
}

func TestProcess_BuildRefusalsHaveTheirOwnCodes(t *testing.T) {
	for sentinel, code := range buildErrorCodes {
		f := newFixture(t)
		buildErr := fmt.Errorf("load buyer: %w", sentinel)
		f.kind.BuildXML = func(*gorm.DB, uint, tenant_models.Tenant, string, string) (string, error) { return "", buildErr }
		inv := f.invoice(billing_models.InvoiceStatusPending)
		_ = f.docs.Process(f.kind, uint64(inv.ID))
		got := f.reload(inv.ID)
		if got.Status != billing_models.InvoiceStatusFailed || got.ErrorCode == nil || *got.ErrorCode != code {
			t.Errorf("%v: status=%s code=%v, want failed %s", sentinel, got.Status, got.ErrorCode, code)
		}
		if f.gateway.signCalls != 0 {
			t.Errorf("%v: a refused document reached the signer", sentinel)
		}
	}
}

func TestReception_RecordsReceivedAtAndResetsAutoRetries(t *testing.T) {
	f := newFixture(t)
	f.gateway.auth = Authorization{Status: AuthorizationPending}
	inv := f.invoice(billing_models.InvoiceStatusPending)
	f.db.Model(&inv).UpdateColumn("sri_auto_retries", 3)
	if err := f.docs.Process(f.kind, uint64(inv.ID)); err != nil {
		t.Fatal(err)
	}
	got := f.reload(inv.ID)
	if got.Status != billing_models.InvoiceStatusValidated || got.ReceivedAt == nil || got.SriAutoRetries != 0 {
		t.Fatalf("status=%s received_at=%v retries=%d", got.Status, got.ReceivedAt, got.SriAutoRetries)
	}
}

func TestSweep_RetriesConnectionErrorsWithBackoffUpToACap(t *testing.T) {
	f := newFixture(t)
	now := time.Now()
	docs := []struct {
		retries  int
		since    time.Duration
		requeued bool
	}{
		{0, ConnectionRetryBase + time.Minute, true},     // first retry due
		{0, ConnectionRetryBase - time.Minute, false},    // not yet
		{2, connectionRetryDelay(3) + time.Minute, true}, // third retry due (1 h)
		{2, connectionRetryDelay(2) + time.Minute, false},
		{MaxConnectionRetries, 48 * time.Hour, false}, // capped: waits for the user
	}
	var want []string
	for _, d := range docs {
		inv := f.invoice(billing_models.InvoiceStatusConnectionError)
		f.db.Model(&inv).UpdateColumns(map[string]any{"sri_auto_retries": d.retries, "updated_at": now.Add(-d.since)})
		if d.requeued {
			want = append(want, fmt.Sprintf(`{"invoice_id":%d}`, inv.ID))
		}
	}

	f.docs.Sweep(f.kind)
	f.docs.Sweep(f.kind) // a second sweep right after finds nothing new due

	var got []string
	for _, m := range f.publisher.messages {
		got = append(got, m.body)
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("published %v, want %v", got, want)
	}
	if r := f.reload(1); r.SriAutoRetries != 1 {
		t.Fatalf("retry not counted: %d", r.SriAutoRetries)
	}
}

func TestConnectionRetryDelay_DoublesUpToTheCap(t *testing.T) {
	want := []time.Duration{15 * time.Minute, 30 * time.Minute, time.Hour, 2 * time.Hour, 4 * time.Hour, 4 * time.Hour}
	for i, w := range want {
		if got := connectionRetryDelay(i + 1); got != w {
			t.Errorf("retry %d: %v, want %v", i+1, got, w)
		}
	}
}

func TestSweep_FlagsReceivedDocumentsUnansweredAfter24Hours(t *testing.T) {
	f := newFixture(t)
	now := time.Now()
	overdue := f.invoice(billing_models.InvoiceStatusValidated)
	f.db.Model(&overdue).UpdateColumns(map[string]any{"received_at": now.Add(-25 * time.Hour), "updated_at": now.Add(-2 * time.Hour)})
	recent := f.invoice(billing_models.InvoiceStatusValidated)
	f.db.Model(&recent).UpdateColumns(map[string]any{"received_at": now.Add(-time.Hour), "updated_at": now.Add(-time.Hour)})

	f.docs.Sweep(f.kind)

	got := f.reload(overdue.ID)
	if got.Status != billing_models.InvoiceStatusValidated || got.ErrorCode == nil || *got.ErrorCode != ErrorCodeAuthorizationOverdue {
		t.Fatalf("overdue: status=%s code=%v", got.Status, got.ErrorCode)
	}
	if r := f.reload(recent.ID); r.ErrorCode != nil {
		t.Fatalf("a recent receipt was flagged: %v", *r.ErrorCode)
	}
	want := fmt.Sprint([]published{
		{"invoice_tasks", fmt.Sprintf(`{"invoice_id":%d}`, recent.ID)},
		{"invoice_tasks", fmt.Sprintf(`{"invoice_id":%d}`, overdue.ID)},
	})
	if fmt.Sprint(f.publisher.messages) != want {
		t.Fatalf("published %v, want %v", f.publisher.messages, want)
	}

	// Within the hour it is not queried again.
	f.publisher.messages = nil
	f.docs.Sweep(f.kind)
	for _, m := range f.publisher.messages {
		if m.body == fmt.Sprintf(`{"invoice_id":%d}`, overdue.ID) {
			t.Fatalf("overdue document queried again within the hour")
		}
	}
}

func TestCheckInvoiceBuyer(t *testing.T) {
	fc := sri_services.FinalConsumerBuyer()
	named := sri_services.Buyer{Identification: "1710034065", IdentificationType: "05"}
	badCedula := sri_services.Buyer{Identification: "1710034066", IdentificationType: "05"}
	cases := []struct {
		buyer sri_services.Buyer
		total float64
		want  error
	}{
		{fc, 50, nil},
		{fc, 50.01, ErrFinalConsumerLimit},
		{named, 500, nil},
		{badCedula, 10, ErrInvalidBuyerID},
	}
	for _, c := range cases {
		if got := checkInvoiceBuyer(c.buyer, c.total); !errors.Is(got, c.want) && got != c.want {
			t.Errorf("checkInvoiceBuyer(%+v, %v) = %v, want %v", c.buyer, c.total, got, c.want)
		}
	}
}
