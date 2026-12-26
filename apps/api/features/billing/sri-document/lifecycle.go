// Package sri_document owns the lifecycle of a comprobante electrónico: from the
// moment it is queued until the SRI authorizes (or definitively rejects) it.
//
// Status progression, persisted in each document's own table:
//
//	pending → processing → signed → validated (= recibido) → authorized
//	                                         ↘ rejected (NO AUTORIZADO)
//	failed / connection_error: before reception, retried automatically when transient
//	rejected: resent only when a user retries after correcting the cause
//
// Invariant (docs/adr/0001-clave-de-acceso-inmutable.md): a document's access key
// is generated once and never changes. While the SRI holds it (received, awaiting
// authorization) it is never signed or sent again — only its authorization is
// queried. After a NO AUTORIZADO it is corrected and resent with the same key
// (ficha técnica SRI offline v2.26 §5.10, §5.12).
package sri_document

import (
	"errors"
	"fmt"
	"pengi-med-saas/core/secretbox"
	"pengi-med-saas/core/tenantdb"
	"time"

	billing_models "pengi-med-saas/features/billing/models"
	sri_services "pengi-med-saas/features/billing/sri/services"
	tenant_models "pengi-med-saas/features/tenants/models"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// StuckThreshold is how long a document may sit in "processing" or "signed"
// before we assume its worker died mid-run and let another attempt claim it.
// Re-running is safe even if the SRI already received it (ADR 0001).
const StuckThreshold = 15 * time.Minute

type Lifecycle struct {
	db        *gorm.DB
	logger    *zap.Logger
	gateway   Gateway
	docs      Documents
	publisher Publisher

	// Emailing authorized documents to their buyer (email.go); nil mailer:
	// nothing is emailed automatically and SendEmail fails.
	mailer    Mailer
	translate Translator
}

func New(db *gorm.DB, logger *zap.Logger, gateway Gateway, publisher Publisher, docs Documents) *Lifecycle {
	// Processing and sweeping span every tenant (docs/adr/0002); Enqueue gets a
	// tenant-bound handle from its caller instead.
	return &Lifecycle{db: tenantdb.System(db), logger: logger, gateway: gateway, publisher: publisher, docs: docs}
}

// document is the slice of a comprobante the lifecycle reads, common to every kind.
type document struct {
	ID                uint
	TenantID          uint
	Status            string
	AccessKey         *string
	DocumentCode      string
	EmissionType      string
	Sequential        string
	IssueDate         time.Time
	EstablishmentCode string
	EmissionPointCode string
	// SriEnvironment is the ambiente the document was created in: its XML,
	// access key and SRI endpoint all follow it, never the tenant's current one.
	SriEnvironment string
}

// ambiente is the document's SRI ambiente code ("1" pruebas, "2" producción).
// Once it has an access key, the key's own digit 24 rules (they agree: the key
// is generated from SriEnvironment), so a signed key is never sent elsewhere.
func (d document) ambiente() string {
	code := tenant_models.AmbienteCode(d.SriEnvironment)
	if d.AccessKey != nil {
		return accessKeyEnv(*d.AccessKey, code)
	}
	return code
}

// Process runs one processing attempt for a document. A received document only
// has its authorization queried; one already being processed, authorized or
// rejected is left alone. Errors for which IsRetryable is true should be retried.
func (l *Lifecycle) Process(kind Kind, id uint64) error {
	doc, err := l.load(l.db.Unscoped(), kind, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		l.logger.Warn("SRI document not found, skipping", zap.String("kind", kind.Name), zap.Uint64("id", id))
		return nil
	}
	if err != nil {
		return fmt.Errorf("%w: %w", errTransient, err)
	}

	if doc.Status == billing_models.InvoiceStatusValidated {
		// A received document was sent with its access key, so it always has
		// one. Without it there is nothing to query the SRI with: record it as
		// failed (a retry signs it from scratch) instead of dereferencing nil.
		if doc.AccessKey == nil || *doc.AccessKey == "" {
			l.logger.Error("received SRI document has no access key", zap.String("kind", kind.Name), zap.Uint("id", doc.ID))
			l.fail(kind, doc, fmt.Errorf("received %s %d has no access key", kind.Name, doc.ID), ErrorCodeInternal)
			return nil
		}
		tenant, err := l.tenant(doc.TenantID)
		if err != nil {
			return err
		}
		l.authorize(kind, doc, tenant, *doc.AccessKey)
		return nil
	}

	claimed, err := l.claim(kind, doc.ID)
	if err != nil {
		return err
	}
	if !claimed {
		l.logger.Info("SRI document not claimable, skipping", zap.String("kind", kind.Name), zap.Uint("id", doc.ID), zap.String("status", doc.Status))
		return nil
	}
	return l.attempt(kind, doc)
}

// attempt signs, submits and authorizes a claimed document.
func (l *Lifecycle) attempt(kind Kind, doc document) (err error) {
	accessKey := ""
	if doc.AccessKey != nil {
		accessKey = *doc.AccessKey
	}
	fail := func(err error, code string) error {
		return l.fail(kind, doc, err, code)
	}
	defer func() {
		if r := recover(); r != nil {
			fail(fmt.Errorf("panic: %v", r), ErrorCodeInternal)
			panic(r)
		}
	}()

	tenant, err := l.tenant(doc.TenantID)
	if err != nil {
		return fail(err, ErrorCodeInternal)
	}
	if tenant.SriP12Path == "" || !tenant.HasSriPassword() {
		return fail(fmt.Errorf("missing SRI signature setup for tenant %d", tenant.ID), ErrorCodeMissingSignature)
	}
	// Checked before the access key is generated or anything is signed: a
	// document queued while the certificate was valid (or requeued by Sweep)
	// fails here, not retried automatically, and is resent with the same key
	// once the user uploads a valid certificate and retries.
	if signatureExpired(tenant, time.Now()) {
		return fail(fmt.Errorf("SRI signature certificate of tenant %d expired on %s", tenant.ID, tenant.SriCertExpiration.Format(time.RFC3339)), ErrorCodeSignatureExpired)
	}

	// Opened before anything else happens to the document: one that cannot be
	// signed with the right password must never reach the signer or the SRI.
	password, err := tenant.OpenSriPassword()
	if err != nil {
		code := ErrorCodeSignaturePassword
		if errors.Is(err, secretbox.ErrNoKey) {
			code = ErrorCodeSignatureUnavailable
		}
		return fail(fmt.Errorf("open SRI signature password of tenant %d: %w", tenant.ID, err), code)
	}

	if accessKey, err = l.ensureAccessKey(kind, doc, tenant); err != nil {
		return fail(err, ErrorCodeInternal)
	}
	// A signed XML still stored is one an earlier attempt may have delivered:
	// the SRI did not answer, or the worker died before recording its answer.
	// If the SRI has it, that is the comprobante it will authorize, so exactly
	// that one is sent again: rebuilding it could store and print a buyer the
	// SRI never saw (ADR 0001). Once the SRI refuses it the file is removed and
	// the next attempt builds a corrected one.
	var signed string
	if l.docs.Files.Exists(tenant.ID, signedXMLName(kind, accessKey)) {
		stored, err := l.docs.Files.Read(tenant.ID, signedXMLName(kind, accessKey))
		if err != nil {
			return fail(fmt.Errorf("read signed XML of an unanswered attempt: %w", err), ErrorCodeInternal)
		}
		signed = string(stored)
	} else {
		var code string
		if signed, code, err = l.sign(kind, doc, tenant, password, accessKey); err != nil {
			return fail(err, code)
		}
	}
	if err := l.update(kind, doc.ID, map[string]any{"status": billing_models.InvoiceStatusSigned}); err != nil {
		return fail(err, ErrorCodeInternal)
	}

	if err := l.gateway.SubmitForReception(signed, doc.ambiente()); err != nil {
		var rejection *Rejection
		if errors.As(err, &rejection) {
			l.removeSignedXML(kind, doc, accessKey)
			return fail(fmt.Errorf("SRI returned the comprobante: %w", err), sriErrorCode(rejection.Identifiers, ErrorCodeReturned))
		}
		return fail(fmt.Errorf("submit to SRI reception: %w", err), ErrorCodeInternal)
	}
	if err := l.update(kind, doc.ID, map[string]any{
		"status":           billing_models.InvoiceStatusValidated,
		"received_at":      time.Now(),
		"sri_auto_retries": 0,
		"error_code":       nil,
		"error_message":    nil,
	}); err != nil {
		// Received but not recorded: leave it signed; a stuck-sweep retry resends
		// the same key and the SRI answers "already registered".
		return fmt.Errorf("%w: %w", errTransient, err)
	}

	l.authorize(kind, doc, tenant, accessKey)
	return nil
}

// sign builds the document's XML from its current data, signs it and stores it.
// On failure it also returns the error_code to record.
func (l *Lifecycle) sign(kind Kind, doc document, tenant tenant_models.Tenant, password, accessKey string) (signed, code string, err error) {
	xml, err := kind.BuildXML(l.db, doc.ID, tenant, accessKey, doc.ambiente())
	if errors.Is(err, ErrMissingAddress) {
		return "", ErrorCodeMissingAddress, fmt.Errorf("build XML: %w", err)
	}
	if errors.Is(err, sri_services.ErrInvalidLineTax) {
		return "", ErrorCodeInvalidLineTax, fmt.Errorf("build XML: %w", err)
	}
	for sentinel, code := range buildErrorCodes {
		if errors.Is(err, sentinel) {
			return "", code, fmt.Errorf("build XML: %w", err)
		}
	}
	if err != nil {
		return "", ErrorCodeInternal, fmt.Errorf("build XML: %w", err)
	}
	p12, err := l.docs.Files.Read(tenant.ID, certificateName)
	if err != nil {
		return "", ErrorCodeMissingSignature, fmt.Errorf("read P12 certificate: %w", err)
	}
	signed, err = l.gateway.Sign(p12, password, xml)
	if err != nil {
		code := ErrorCodeInternal
		var signingErr *SigningError
		if errors.As(err, &signingErr) {
			code = signerErrorCodes[signingErr.Code]
		}
		return "", code, fmt.Errorf("sign XML: %w", err)
	}
	if err := l.docs.Files.Write(tenant.ID, signedXMLName(kind, accessKey), []byte(signed)); err != nil {
		return "", ErrorCodeInternal, fmt.Errorf("store signed XML: %w", err)
	}
	return signed, "", nil
}

// authorize queries the SRI's decision for a received document. Anything short
// of a decision leaves it validated for the next sweep to query again.
func (l *Lifecycle) authorize(kind Kind, doc document, tenant tenant_models.Tenant, accessKey string) {
	log := l.logger.With(zap.String("kind", kind.Name), zap.Uint("id", doc.ID), zap.String("access_key", accessKey))

	// The key carries the ambiente it was generated in (digit 24).
	sriEnv := accessKeyEnv(accessKey, doc.ambiente())
	auth, err := l.gateway.QueryAuthorization(accessKey, sriEnv)
	if err != nil {
		log.Warn("SRI authorization query failed, document left as received", zap.Error(err))
		return
	}

	switch auth.Status {
	case AuthorizationPending:
		log.Info("SRI authorization pending, document left as received")

	case NotAuthorized:
		if err := l.update(kind, doc.ID, map[string]any{
			"status":        billing_models.InvoiceStatusRejected,
			"error_code":    sriErrorCode(auth.Identifiers, ErrorCodeNotAuthorized),
			"error_message": auth.Message,
		}); err != nil {
			log.Error("failed to persist SRI rejection", zap.Error(err))
			return
		}
		l.removeSignedXML(kind, doc, accessKey)

	case Authorized:
		if err := l.update(kind, doc.ID, map[string]any{
			"status":        billing_models.InvoiceStatusAuthorized,
			"authorized_at": auth.AuthorizedAt,
			"error_code":    nil,
			"error_message": nil,
		}); err != nil {
			log.Error("failed to persist SRI authorization", zap.Error(err))
			return
		}
		// Like OnAuthorized, never fails the authorized document: a missing
		// file is rebuilt on download (AuthorizedXML).
		if err := l.storeAuthorizedXML(kind, doc.TenantID, accessKey, auth, sriEnv); err != nil {
			log.Error("failed to store authorized XML", zap.Error(err))
		}
		if kind.OnAuthorized != nil {
			if err := kind.OnAuthorized(l.db, l.docs, doc.ID, tenant); err != nil {
				log.Error("post-authorization step failed", zap.Error(err))
			}
		}
		// After OnAuthorized so the RIDE is stored. Never fails or reverts the
		// authorization; a failure is recorded in email_error for a manual resend.
		l.emailOnAuthorized(kind, doc.ID, tenant)
	}
}

// buildErrorCodes are the BuildXML errors a user fixes on the document itself
// (buyer, total), with the error_code that tells them how.
var buildErrorCodes = map[error]string{
	ErrFinalConsumerLimit: ErrorCodeFinalConsumerLimit,
	ErrFinalConsumerNote:  ErrorCodeFinalConsumerNote,
	ErrInvalidBuyerID:     ErrorCodeInvalidBuyerID,
}

// claimableStatuses can start a processing attempt. "processing" and "signed"
// are claimable only once stale (their worker died mid-run).
var claimableStatuses = []string{
	billing_models.InvoiceStatusPending,
	billing_models.InvoiceStatusFailed,
	billing_models.InvoiceStatusConnectionError,
}

var stuckStatuses = []string{
	billing_models.InvoiceStatusProcessing,
	billing_models.InvoiceStatusSigned,
}

// claim atomically moves a document to "processing" so two deliveries of the
// same task never run concurrently.
func (l *Lifecycle) claim(kind Kind, id uint) (bool, error) {
	res := l.db.Unscoped().Model(kind.Model).
		Where("id = ? AND (status IN ? OR (status IN ? AND updated_at < ?))",
			id, claimableStatuses, stuckStatuses, time.Now().Add(-StuckThreshold)).
		Update("status", billing_models.InvoiceStatusProcessing)
	if res.Error != nil {
		return false, fmt.Errorf("%w: %w", errTransient, res.Error)
	}
	return res.RowsAffected == 1, nil
}

// ensureAccessKey returns the document's access key, generating and persisting it
// on the first attempt only (ADR 0001).
func (l *Lifecycle) ensureAccessKey(kind Kind, doc document, tenant tenant_models.Tenant) (string, error) {
	if doc.AccessKey != nil && *doc.AccessKey != "" {
		return *doc.AccessKey, nil
	}
	accessKey, err := sri_services.GenerateAccessKey(doc.IssueDate, doc.DocumentCode, tenant.TaxID,
		doc.EstablishmentCode, doc.EmissionPointCode, doc.Sequential, doc.EmissionType, doc.ambiente())
	if err != nil {
		return "", err
	}
	if err := l.update(kind, doc.ID, map[string]any{"access_key": accessKey}); err != nil {
		return "", err
	}
	return accessKey, nil
}

// fail records a failed attempt before reception and returns err for the caller.
// Unreachable errors become connection_error regardless of code. The access key
// is kept, and so is a signed XML the SRI may have received (see attempt).
func (l *Lifecycle) fail(kind Kind, doc document, err error, code string) error {
	status := billing_models.InvoiceStatusFailed
	if errors.Is(err, ErrUnreachable) {
		status, code = billing_models.InvoiceStatusConnectionError, ErrorCodeConnection
	}
	if updErr := l.update(kind, doc.ID, map[string]any{
		"status":        status,
		"error_code":    code,
		"error_message": err.Error(),
	}); updErr != nil {
		l.logger.Error("failed to persist SRI document failure", zap.String("kind", kind.Name), zap.Uint("id", doc.ID), zap.Error(updErr))
	}
	return err
}

// removeSignedXML discards a comprobante the SRI refused, so the next attempt
// builds and signs a corrected one.
func (l *Lifecycle) removeSignedXML(kind Kind, doc document, accessKey string) {
	if err := l.docs.Files.Remove(doc.TenantID, signedXMLName(kind, accessKey)); err != nil {
		l.logger.Error("failed to remove signed XML refused by the SRI", zap.String("kind", kind.Name), zap.Uint("id", doc.ID), zap.Error(err))
	}
}

// signatureExpired reports whether the tenant's P12 certificate is past its
// NotAfter. An unknown expiration (signatures uploaded before it was recorded)
// is not treated as expired; the signer will still reject a truly expired one.
func signatureExpired(tenant tenant_models.Tenant, now time.Time) bool {
	return tenant.SriCertExpiration != nil && !now.Before(*tenant.SriCertExpiration)
}

func (l *Lifecycle) tenant(id uint) (tenant_models.Tenant, error) {
	var tenant tenant_models.Tenant
	if err := l.db.Unscoped().First(&tenant, id).Error; err != nil {
		return tenant, fmt.Errorf("load tenant %d: %w", id, err)
	}
	return tenant, nil
}

func (l *Lifecycle) load(db *gorm.DB, kind Kind, id uint64) (document, error) {
	var doc document
	err := db.Model(kind.Model).Where("id = ?", id).Take(&doc).Error
	if err != nil {
		return document{}, fmt.Errorf("load %s %d: %w", kind.Name, id, err)
	}
	return doc, nil
}

func (l *Lifecycle) update(kind Kind, id uint, fields map[string]any) error {
	return l.db.Unscoped().Model(kind.Model).Where("id = ?", id).Updates(fields).Error
}

// certificateName is the tenant file holding their P12 signature certificate.
const certificateName = "signature.p12"

// signedXMLName is the tenant file holding a document's signed XML.
func signedXMLName(kind Kind, accessKey string) string {
	return kind.Folder + "/" + accessKey + ".xml"
}

// Documents exposes the tenant files and renderer the lifecycle uses, for
// handlers serving the same documents (e.g. downloading a RIDE).
func (l *Lifecycle) Documents() Documents { return l.docs }
