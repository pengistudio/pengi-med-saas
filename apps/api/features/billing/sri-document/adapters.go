package sri_document

import (
	"errors"
	"sync"

	"pengi-med-saas/core/brokers/rabbitmq"
	"pengi-med-saas/core/mailer"
	"pengi-med-saas/core/pdfrender"
	"pengi-med-saas/core/tenantfiles"
	sri_services "pengi-med-saas/features/billing/sri/services"
	billing_templates "pengi-med-saas/features/billing/templates"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// NewDefault wires the lifecycle to its production adapters: the sri-xml-signer
// service, tenant files on local disk, Gotenberg, RabbitMQ and Resend (buyer
// emails, texts in the catalog's default language).
func NewDefault(db *gorm.DB, logger *zap.Logger) *Lifecycle {
	warnMissingProviderRUC(logger)
	files := tenantfiles.Disk(tenantfiles.DefaultRoot)
	docs := Documents{
		Files: files,
		Renderer: pdfrender.New(files, pdfrender.Gotenberg(),
			billing_templates.InvoiceRide, billing_templates.CreditNoteRide, billing_templates.DebitNoteRide),
	}
	return New(db, logger, NewHTTPGateway(), RabbitPublisher{}, docs).
		WithMailer(mailer.NewMailer(), nil)
}

var providerRUCWarning sync.Once

// warnMissingProviderRUC logs, once per process, that SRI_PROVIDER_RUC is
// unset. Anexo 26 (Res. NAC-DGERCGC26-00000027) makes "RUC Proveedor"
// mandatory for issuers that use a third-party invoicing system.
func warnMissingProviderRUC(logger *zap.Logger) {
	if logger == nil || sri_services.ProviderRUC() != "" {
		return
	}
	providerRUCWarning.Do(func() {
		logger.Warn("SRI_PROVIDER_RUC is not set: comprobantes and RIDEs go out without \"RUC Proveedor\" (SRI Anexo 26)")
	})
}

// RabbitPublisher publishes on the process-wide RabbitMQ publish channel.
type RabbitPublisher struct{}

var errBrokerDisconnected = errors.New("rabbitmq disconnected")

func (RabbitPublisher) Publish(queue string, body []byte) error {
	ch := rabbitmq.PublishChannel()
	if ch == nil {
		return errBrokerDisconnected
	}
	return rabbitmq.PublishMessage(ch, queue, body)
}
