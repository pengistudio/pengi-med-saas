package billing_handlers

// End-to-end path of a comprobante through the API with a fake SRI (research
// E5): create the invoice → send it → signed → received (validated) →
// authorized → authorized XML + RIDE stored → emailed to the buyer → credit
// note on it, sent and authorized. Also the NO AUTORIZADO → corrected → resent
// with the same key path (ADR 0001), and a pruebas document, never emailed.
// Everything but the SRI and the signer is real: handlers, lifecycle, kinds,
// XML generation, RIDE templates (to HTML) and the email composition.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"pengi-med-saas/core/envelope"
	"pengi-med-saas/core/mailer"
	"pengi-med-saas/core/pdfrender"
	"pengi-med-saas/core/tenantdb"
	"pengi-med-saas/core/tenantfiles"
	"pengi-med-saas/core/utils"
	billing_dto "pengi-med-saas/features/billing/dto"
	billing_models "pengi-med-saas/features/billing/models"
	sri_document "pengi-med-saas/features/billing/sri-document"
	billing_templates "pengi-med-saas/features/billing/templates"
	clinical_models "pengi-med-saas/features/clinical/models"
	tenant_models "pengi-med-saas/features/tenants/models"
	"pengi-med-saas/testutils"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// ─── Fakes: the SRI (and signer), the broker, Gotenberg and the mailer ───────

// flowGateway stands in for the sri-xml-signer service and the SRI web
// services. Its authorization answer is set by the test step by step.
type flowGateway struct {
	auth sri_document.Authorization
	// onReception runs when a comprobante reaches the SRI's reception, to
	// observe the document's state at that moment.
	onReception func(signedXML string)

	signed        []string // every unsigned XML sent to the signer
	receptionEnvs []string
	authEnvs      []string
}

func (g *flowGateway) Sign(_ []byte, _ string, xml string) (string, error) {
	g.signed = append(g.signed, xml)
	root := strings.LastIndex(xml, "</")
	return xml[:root] + `<ds:Signature Id="fake"/>` + xml[root:], nil
}

func (g *flowGateway) SubmitForReception(signedXML string, sriEnv string) error {
	g.receptionEnvs = append(g.receptionEnvs, sriEnv)
	if g.onReception != nil {
		g.onReception(signedXML)
	}
	return nil
}

func (g *flowGateway) QueryAuthorization(_ string, sriEnv string) (sri_document.Authorization, error) {
	g.authEnvs = append(g.authEnvs, sriEnv)
	return g.auth, nil
}

// capturingPublisher keeps the queued tasks for drain to consume.
type capturingPublisher struct {
	tasks []published
}

type published struct {
	queue string
	body  []byte
}

func (p *capturingPublisher) Publish(queue string, body []byte) error {
	p.tasks = append(p.tasks, published{queue, body})
	return nil
}

// htmlCapture renders "PDFs" as the HTML it was given, so the stored RIDE can
// be read back.
type htmlCapture struct{ htmls []string }

func (h *htmlCapture) GeneratePDFFromHTMLWithOptions(html string, _ utils.PDFOptions) ([]byte, error) {
	h.htmls = append(h.htmls, html)
	return []byte(html), nil
}

type flowMail struct {
	to    string
	email mailer.SriDocumentEmail
}

type flowMailer struct{ sent []flowMail }

func (m *flowMailer) SendSriDocument(to string, e mailer.SriDocumentEmail) error {
	m.sent = append(m.sent, flowMail{to, e})
	return nil
}

// ─── Fixture ─────────────────────────────────────────────────────────────────

type flow struct {
	t         *testing.T
	db        *gorm.DB
	tenant    tenant_models.Tenant
	patient   clinical_models.Patient
	product   billing_models.CatalogItem
	files     *tenantfiles.MemoryStore
	gateway   *flowGateway
	publisher *capturingPublisher
	mailer    *flowMailer
	sri       *sri_document.Lifecycle
	invoices  *InvoiceHandler
	credits   *CreditNoteHandler
}

// newFlow is a tenant issuing in env (tenant_models.SriEnvironment*), fully set
// up to sign (P12 + password, address), with a patient who has an email and a
// catalog item at IVA 15%.
func newFlow(t *testing.T, env string) *flow {
	t.Helper()
	db := testutils.SetupTestDB(t,
		&tenant_models.Tenant{}, &clinical_models.Patient{},
		&billing_models.Invoice{}, &billing_models.InvoiceItem{}, &billing_models.InvoiceCounter{},
		&billing_models.CatalogItem{},
		&billing_models.CreditNote{}, &billing_models.CreditNoteItem{},
		&billing_models.DebitNote{}, &billing_models.DebitNoteMotive{},
	)
	stamp := time.Now().UnixNano() % 1000000
	rimpe := tenant_models.RimpeEntrepreneurLegend
	tenant := tenant_models.Tenant{
		Name: "Flow", Slug: fmt.Sprintf("flow-%d", stamp), DisplayToken: fmt.Sprintf("tok-flow-%d", stamp),
		TaxID: "1790011223001", CorporateName: "Clínica Demo S.A.", TradeName: "Clínica Demo",
		Address: "Av. Amazonas N34-120, Quito", SriP12Path: "signature.p12", SriPassword: "secret",
		SriEnvironment: env, RimpeTaxpayer: &rimpe,
	}
	mustCreate(t, db, &tenant)
	patient := clinical_models.Patient{TenantID: tenant.ID, FirstName: "Ana", LastName: "Pérez",
		Document: "1710034065", Email: "ana@example.com"}
	mustCreate(t, db, &patient)
	product := billing_models.CatalogItem{TenantID: tenant.ID, Name: "Consulta", SKU: "CONS-01", UnitPrice: 40,
		Tax: 0.15, TaxCode: "2", TaxPercentageCode: "4"}
	mustCreate(t, db, &product)

	f := &flow{t: t, db: db, tenant: tenant, patient: patient, product: product,
		files: tenantfiles.Memory(), gateway: &flowGateway{}, publisher: &capturingPublisher{}, mailer: &flowMailer{}}
	_ = f.files.Write(tenant.ID, "signature.p12", []byte("p12"))
	renderer := pdfrender.New(f.files, &htmlCapture{},
		billing_templates.InvoiceRide, billing_templates.CreditNoteRide, billing_templates.DebitNoteRide)
	f.sri = sri_document.New(db, zap.NewNop(), f.gateway, f.publisher,
		sri_document.Documents{Files: f.files, Renderer: renderer}).WithMailer(f.mailer, nil)
	f.invoices = NewInvoiceHandler(db, zap.NewNop(), f.sri)
	f.credits = NewCreditNoteHandler(db, zap.NewNop(), f.sri)
	return f
}

func (f *flow) post(handler func(*gin.Context) envelope.Response, body any) envelope.Response {
	f.t.Helper()
	raw, _ := json.Marshal(body)
	c, _ := testutils.NewGinContext(f.tenant.ID, 1)
	c.Request = httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(raw))
	c.Request.Header.Set("Content-Type", "application/json")
	return handler(c)
}

func (f *flow) send(handler func(*gin.Context) envelope.Response, id uint) {
	f.t.Helper()
	c, _ := testutils.NewGinContext(f.tenant.ID, 1)
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	c.Params = gin.Params{{Key: "id", Value: fmt.Sprint(id)}}
	if resp := handler(c); resp.Code != http.StatusOK {
		f.t.Fatalf("send %d: %d %s %+v", id, resp.Code, resp.Message, resp.Data)
	}
}

// drain consumes every queued task as the RabbitMQ consumers would.
func (f *flow) drain() {
	f.t.Helper()
	tasks := f.publisher.tasks
	f.publisher.tasks = nil
	for _, task := range tasks {
		handled := false
		for _, kind := range sri_document.Kinds {
			if kind.Queue == task.queue {
				if err := f.sri.HandleTask(kind)(task.body); err != nil {
					f.t.Fatalf("%s task %s: %v", kind.Name, task.body, err)
				}
				handled = true
			}
		}
		if !handled {
			f.t.Fatalf("task on unknown queue %q", task.queue)
		}
	}
}

func (f *flow) createInvoice(quantity uint) billing_models.Invoice {
	f.t.Helper()
	resp := f.post(f.invoices.CreateInvoice, billing_dto.CreateInvoiceDTO{
		PatientID: &f.patient.ID, PaymentMethod: "19", TimeUnit: "dias",
		Items: []billing_dto.CreateInvoiceItem{{ProductID: f.product.ID, Quantity: quantity}},
	})
	if resp.Code != http.StatusOK {
		f.t.Fatalf("create invoice: %d %s %+v", resp.Code, resp.Message, resp.Data)
	}
	return *resp.Data.(*billing_models.Invoice)
}

func (f *flow) invoice(id uint) billing_models.Invoice {
	f.t.Helper()
	var inv billing_models.Invoice
	if err := tenantdb.System(f.db).First(&inv, id).Error; err != nil {
		f.t.Fatalf("reload invoice %d: %v", id, err)
	}
	return inv
}

func (f *flow) creditNote(id uint) billing_models.CreditNote {
	f.t.Helper()
	var cn billing_models.CreditNote
	if err := tenantdb.System(f.db).First(&cn, id).Error; err != nil {
		f.t.Fatalf("reload credit note %d: %v", id, err)
	}
	return cn
}

func (f *flow) stored(name string) string {
	f.t.Helper()
	b, err := f.files.Read(f.tenant.ID, name)
	if err != nil {
		f.t.Fatalf("tenant file %s: %v", name, err)
	}
	return string(b)
}

func authorizedAnswer() sri_document.Authorization {
	return sri_document.Authorization{Status: sri_document.Authorized, AuthorizedAt: time.Date(2026, 12, 16, 15, 4, 5, 0, time.UTC)}
}

// accessKeyParts are the clave de acceso's codDoc and ambiente digits.
func accessKeyParts(key string) (docCode, ambiente string) {
	return key[8:10], key[23:24]
}

func containsAll(t *testing.T, what, s string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(s, want) {
			t.Errorf("%s lacks %q", what, want)
		}
	}
}

// ─── Tests ───────────────────────────────────────────────────────────────────

func TestSriHappyPath_InvoiceThenCreditNote(t *testing.T) {
	f := newFlow(t, tenant_models.SriEnvironmentProd)

	// 1. Create: a draft with its sequential, in the tenant's ambiente.
	created := f.createInvoice(2)
	if created.Status != billing_models.InvoiceStatusDraft || created.Sequential == "" ||
		created.SriEnvironment != tenant_models.SriEnvironmentProd {
		t.Fatalf("created invoice: status %q sequential %q env %q", created.Status, created.Sequential, created.SriEnvironment)
	}

	// 2. Send: queued; the consumer signs it and the SRI receives it, but has
	// not decided yet.
	var statusAtReception string
	f.gateway.onReception = func(string) { statusAtReception = f.invoice(created.ID).Status }
	f.gateway.auth = sri_document.Authorization{Status: sri_document.AuthorizationPending}
	f.send(f.invoices.SRIInvoiceProcessing, created.ID)
	if inv := f.invoice(created.ID); inv.Status != billing_models.InvoiceStatusPending {
		t.Fatalf("after send: status %q, want pending", inv.Status)
	}
	f.drain()

	if statusAtReception != billing_models.InvoiceStatusSigned {
		t.Errorf("status when sent to the SRI = %q, want signed", statusAtReception)
	}
	received := f.invoice(created.ID)
	if received.Status != billing_models.InvoiceStatusValidated || received.ReceivedAt == nil || received.AccessKey == nil {
		t.Fatalf("after reception: status %q received_at %v key %v", received.Status, received.ReceivedAt, received.AccessKey)
	}
	key := *received.AccessKey
	if code, env := accessKeyParts(key); code != "01" || env != "2" {
		t.Errorf("access key %s: codDoc %s ambiente %s, want 01 and 2", key, code, env)
	}
	if len(f.gateway.signed) != 1 {
		t.Fatalf("signed %d times, want 1", len(f.gateway.signed))
	}
	containsAll(t, "invoice XML", f.gateway.signed[0], "<factura", "<ambiente>2</ambiente>",
		"<claveAcceso>"+key+"</claveAcceso>", "<secuencial>"+created.Sequential+"</secuencial>",
		"<identificacionComprador>1710034065</identificacionComprador>", "<formaPago>19</formaPago>",
		"<importeTotal>92.00</importeTotal>")
	containsAll(t, "stored signed XML", f.stored(sri_document.SignedXMLName(sri_document.Invoice, key)), "ds:Signature", key)
	if len(f.mailer.sent) != 0 {
		t.Fatalf("emailed before authorization")
	}

	// 3. The SRI authorizes it; the user asks again: only the authorization is
	// queried (no new signature or reception).
	f.gateway.auth = authorizedAnswer()
	f.send(f.invoices.SRIInvoiceProcessing, created.ID)
	f.drain()

	inv := f.invoice(created.ID)
	if inv.Status != billing_models.InvoiceStatusAuthorized || inv.AuthorizedAt == nil || *inv.AccessKey != key {
		t.Fatalf("after authorization: status %q authorized_at %v key %v", inv.Status, inv.AuthorizedAt, inv.AccessKey)
	}
	if len(f.gateway.signed) != 1 || len(f.gateway.receptionEnvs) != 1 {
		t.Errorf("a received invoice was signed %d / sent %d times, want 1 / 1", len(f.gateway.signed), len(f.gateway.receptionEnvs))
	}
	for _, env := range append(append([]string{}, f.gateway.receptionEnvs...), f.gateway.authEnvs...) {
		if env != "2" {
			t.Errorf("SRI called in ambiente %q, want 2 (producción)", env)
		}
	}

	// 4. Authorized XML and RIDE stored next to the signed XML.
	authorizedXML := f.stored(sri_document.AuthorizedXMLName(sri_document.Invoice, key))
	containsAll(t, "authorized XML", authorizedXML, "<estado>AUTORIZADO</estado>", "<![CDATA[", "<claveAcceso>"+key)
	ride := f.stored(sri_document.RideName(key))
	containsAll(t, "invoice RIDE", ride, "FACTURA", key, "001-001-"+created.Sequential,
		"AMBIENTE: PRODUCCIÓN", "EMISIÓN: NORMAL", "TARJETA DE CRÉDITO", tenant_models.RimpeEntrepreneurLegend,
		"Ana Pérez", "92.00")
	if strings.Contains(ride, "AMBIENTE DE PRUEBAS") {
		t.Error("a production RIDE carries the pruebas banner")
	}

	// The download serves the stored RIDE.
	c, w := testutils.NewGinContext(f.tenant.ID, 1)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	c.Params = gin.Params{{Key: "id", Value: fmt.Sprint(created.ID)}}
	f.invoices.DownloadInvoiceRide(c)
	if w.Code != http.StatusOK || w.Body.String() != ride {
		t.Errorf("RIDE download: %d, same as stored %v", w.Code, w.Body.String() == ride)
	}

	// 5. Emailed to the buyer with the RIDE and the authorized XML.
	if len(f.mailer.sent) != 1 {
		t.Fatalf("emails after authorization = %d, want 1", len(f.mailer.sent))
	}
	mail := f.mailer.sent[0]
	if mail.to != "ana@example.com" || len(mail.email.Attachments) != 2 ||
		string(mail.email.Attachments[0].Content) != ride || string(mail.email.Attachments[1].Content) != authorizedXML {
		t.Errorf("invoice email to %q with %d attachments, want the patient with RIDE + authorized XML", mail.to, len(mail.email.Attachments))
	}
	if inv.EmailedAt == nil || inv.EmailedTo == nil || *inv.EmailedTo != "ana@example.com" {
		t.Errorf("delivery not recorded: %v %v", inv.EmailedAt, inv.EmailedTo)
	}

	// 6. Credit note for one of the two units, sent and authorized at once.
	resp := f.post(f.credits.CreateCreditNote, billing_dto.CreateCreditNoteDTO{
		InvoiceID: created.ID, Reason: "Devolución de una consulta no prestada",
		Items: []billing_dto.CreateInvoiceItem{{ProductID: f.product.ID, Quantity: 1}},
	})
	if resp.Code != http.StatusOK {
		t.Fatalf("create credit note: %d %s %+v", resp.Code, resp.Message, resp.Data)
	}
	cn := *resp.Data.(*billing_models.CreditNote)
	f.send(f.credits.SRICreditNoteProcessing, cn.ID)
	f.drain()

	cn = f.creditNote(cn.ID)
	if cn.Status != billing_models.InvoiceStatusAuthorized || cn.AccessKey == nil {
		t.Fatalf("credit note: status %q key %v (%v %v)", cn.Status, cn.AccessKey, cn.ErrorCode, cn.ErrorMessage)
	}
	cnKey := *cn.AccessKey
	if code, env := accessKeyParts(cnKey); code != "04" || env != "2" {
		t.Errorf("credit note key %s: codDoc %s ambiente %s, want 04 and 2", cnKey, code, env)
	}
	containsAll(t, "credit note XML", f.gateway.signed[len(f.gateway.signed)-1], "<notaCredito",
		"<codDocModificado>01</codDocModificado>", "<numDocModificado>001-001-"+created.Sequential+"</numDocModificado>",
		"<valorModificacion>46.00</valorModificacion>", "<claveAcceso>"+cnKey)
	containsAll(t, "credit note authorized XML", f.stored(sri_document.AuthorizedXMLName(sri_document.CreditNote, cnKey)), "<estado>AUTORIZADO</estado>")
	containsAll(t, "credit note RIDE", f.stored(sri_document.RideFileName(sri_document.CreditNote, cnKey)),
		"NOTA DE CRÉDITO", cnKey, "EMISIÓN: NORMAL", "FACTURA 001-001-"+created.Sequential, "CONS-01", "46.00")
	if len(f.mailer.sent) != 2 || f.mailer.sent[1].to != "ana@example.com" {
		t.Errorf("credit note not emailed to the buyer (%d emails)", len(f.mailer.sent))
	}
}

// NO AUTORIZADO: the user corrects the cause and resends; the same access key
// and sequential go out again (ADR 0001, ficha técnica §5.10).
func TestSriHappyPath_RejectedIsResentWithTheSameKey(t *testing.T) {
	f := newFlow(t, tenant_models.SriEnvironmentProd)
	created := f.createInvoice(1)

	f.gateway.auth = sri_document.Authorization{Status: sri_document.NotAuthorized,
		Message: "ERROR EN LA ESTRUCTURA DE LA CLAVE DE ACCESO", Identifiers: []string{"39"}}
	f.send(f.invoices.SRIInvoiceProcessing, created.ID)
	f.drain()

	rejected := f.invoice(created.ID)
	if rejected.Status != billing_models.InvoiceStatusRejected || rejected.AccessKey == nil || rejected.ErrorCode == nil {
		t.Fatalf("after NO AUTORIZADO: status %q key %v error %v", rejected.Status, rejected.AccessKey, rejected.ErrorCode)
	}
	key := *rejected.AccessKey
	if f.files.Exists(f.tenant.ID, sri_document.SignedXMLName(sri_document.Invoice, key)) {
		t.Error("the signed XML of a rejected invoice is kept")
	}
	if len(f.mailer.sent) != 0 {
		t.Error("a rejected invoice was emailed")
	}

	f.gateway.auth = authorizedAnswer()
	f.send(f.invoices.SRIInvoiceProcessing, created.ID)
	f.drain()

	got := f.invoice(created.ID)
	if got.Status != billing_models.InvoiceStatusAuthorized {
		t.Fatalf("after resend: status %q (%v)", got.Status, got.ErrorMessage)
	}
	if *got.AccessKey != key || got.Sequential != created.Sequential {
		t.Errorf("resent with key %s / sequential %s, want %s / %s", *got.AccessKey, got.Sequential, key, created.Sequential)
	}
	if len(f.gateway.signed) != 2 || len(f.gateway.receptionEnvs) != 2 {
		t.Fatalf("signed %d / sent %d times, want 2 / 2", len(f.gateway.signed), len(f.gateway.receptionEnvs))
	}
	for i, xml := range f.gateway.signed {
		if !strings.Contains(xml, "<claveAcceso>"+key+"</claveAcceso>") {
			t.Errorf("attempt %d signed another access key", i+1)
		}
	}
	if len(f.mailer.sent) != 1 {
		t.Errorf("emails = %d, want 1 once authorized", len(f.mailer.sent))
	}
}

// A pruebas document goes to the test SRI, prints the pruebas banner and is
// never emailed to the patient.
func TestSriHappyPath_TestEnvironmentIsNotEmailed(t *testing.T) {
	f := newFlow(t, tenant_models.SriEnvironmentTest)
	created := f.createInvoice(1)

	f.gateway.auth = authorizedAnswer()
	f.send(f.invoices.SRIInvoiceProcessing, created.ID)
	f.drain()

	inv := f.invoice(created.ID)
	if inv.Status != billing_models.InvoiceStatusAuthorized || inv.SriEnvironment != tenant_models.SriEnvironmentTest {
		t.Fatalf("status %q env %q", inv.Status, inv.SriEnvironment)
	}
	if _, env := accessKeyParts(*inv.AccessKey); env != "1" {
		t.Errorf("access key ambiente %s, want 1 (pruebas)", env)
	}
	containsAll(t, "invoice XML", f.gateway.signed[0], "<ambiente>1</ambiente>")
	for _, env := range append(append([]string{}, f.gateway.receptionEnvs...), f.gateway.authEnvs...) {
		if env != "1" {
			t.Errorf("SRI called in ambiente %q, want 1 (pruebas)", env)
		}
	}
	containsAll(t, "pruebas RIDE", f.stored(sri_document.RideName(*inv.AccessKey)), "AMBIENTE: PRUEBAS", "AMBIENTE DE PRUEBAS")
	if len(f.mailer.sent) != 0 {
		t.Errorf("a pruebas invoice was emailed %d times", len(f.mailer.sent))
	}
	if inv.EmailedAt != nil || inv.EmailError != nil {
		t.Errorf("delivery recorded for a pruebas invoice: %v %v", inv.EmailedAt, inv.EmailError)
	}
}
