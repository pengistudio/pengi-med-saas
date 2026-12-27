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
//
// An authorized document still needs its RIDE stored and its buyer emailed.
// finishing_since marks it until both are settled, and FinishAuthorized takes
// over when the process died in between or a service was down (finish.go).
package sri_document

import (
	"errors"
	"fmt"
	"pengi-med-saas/core/secretbox"
	"pengi-med-saas/core/tenantdb"
	"sync/atomic"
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

// attemptLease is how long after its claim an attempt may still submit its
// document or record a failure. Half of StuckThreshold, so even with the
// signer's 30 s timeout it is over well before another attempt can claim it.
const attemptLease = StuckThreshold / 2

// ResendAfter is how long after an unanswered submission the same XML is sent
// again when the SRI, asked first, does not say it has it: it may still be
// processing it (ADR 0001). Below StuckThreshold and the broker's retry ladder,
// so the last of a task's retries already resends a document that was lost.
const ResendAfter = 5 * time.Minute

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

	finishPace  time.Duration // FinishPace; shorter in tests
	quotaPaused atomic.Int64  // unix nanoseconds until which FinishAuthorized emails nothing (QuotaRetryEvery)
}

func New(db *gorm.DB, logger *zap.Logger, gateway Gateway, publisher Publisher, docs Documents) *Lifecycle {
	// Processing and sweeping span every tenant (docs/adr/0002); Enqueue gets a
	// tenant-bound handle from its caller instead.
	return &Lifecycle{db: tenantdb.System(db), logger: logger, gateway: gateway, publisher: publisher, docs: docs, finishPace: FinishPace}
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
	ReceivedAt     *time.Time
	SubmittedAt    *time.Time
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
	// Claimed before it is loaded: a document read earlier may be stale by the
	// time it is claimed (another attempt already gave it its access key).
	claimedAt := time.Now()
	claimed, err := l.claim(kind, id)
	if err != nil {
		return err
	}
	doc, err := l.load(l.db.Unscoped(), kind, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		l.logger.Warn("SRI document not found, skipping", zap.String("kind", kind.Name), zap.Uint64("id", id))
		return nil
	}
	if err != nil {
		if claimed {
			l.unclaim(kind, id)
		}
		return fmt.Errorf("%w: %w", errTransient, err)
	}
	if claimed {
		return l.attempt(kind, doc, claimedAt)
	}

	if doc.Status == billing_models.InvoiceStatusValidated {
		// A received document was sent with its access key, so it always has
		// one. Without it there is nothing to query the SRI with: record it as
		// failed (a retry signs it from scratch) instead of dereferencing nil.
		if doc.AccessKey == nil || *doc.AccessKey == "" {
			l.logger.Error("received SRI document has no access key", zap.String("kind", kind.Name), zap.Uint("id", doc.ID))
			l.fail(kind, doc, "", fmt.Errorf("received %s %d has no access key", kind.Name, doc.ID), ErrorCodeInternal)
			return nil
		}
		tenant, err := l.tenant(doc.TenantID)
		if err != nil {
			return err
		}
		l.authorize(kind, doc, tenant, *doc.AccessKey)
		return nil
	}

	l.logger.Info("SRI document not claimable, skipping", zap.String("kind", kind.Name), zap.Uint("id", doc.ID), zap.String("status", doc.Status))
	return nil
}

// attempt signs, submits and authorizes a document claimed at claimedAt and
// loaded after that.
func (l *Lifecycle) attempt(kind Kind, doc document, claimedAt time.Time) (err error) {
	accessKey := ""
	if doc.AccessKey != nil {
		accessKey = *doc.AccessKey
	}
	leaseExpired := func() bool { return time.Since(claimedAt) >= attemptLease }
	fail := func(err error, code string) error {
		if leaseExpired() {
			// Another attempt may own the document by now: not ours to change.
			l.logger.Error("SRI attempt failed after its lease expired", zap.String("kind", kind.Name), zap.Uint("id", doc.ID), zap.Error(err))
			return err
		}
		return l.fail(kind, doc, "", err, code)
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
	// Checked before storing the XML (another attempt may have stored and sent
	// its own under this name) and again before the SRI sees it: an attempt that
	// may no longer own the document stops. Sweep retries it if it still needs to.
	abandoned := fmt.Errorf("%w: attempt on %s %d lost its claim, not submitted", errTransient, kind.Name, doc.ID)

	// A signed XML still stored is one an earlier attempt may have delivered:
	// the SRI did not answer, or the worker died before recording its answer.
	// If the SRI has it, that is the comprobante it will authorize, so exactly
	// that one is sent again: rebuilding it could store and print a buyer the
	// SRI never saw (ADR 0001). Once the SRI refuses it the file is removed and
	// the next attempt builds a corrected one.
	// Only this attempt touches the file while it holds the claim.
	var signed string
	alreadyReceived := false
	if l.docs.Files.Exists(tenant.ID, signedXMLName(kind, accessKey)) {
		stored, err := l.docs.Files.Read(tenant.ID, signedXMLName(kind, accessKey))
		if err != nil {
			return fail(fmt.Errorf("read signed XML of an unanswered attempt: %w", err), ErrorCodeInternal)
		}
		signed = string(stored)
		if doc.SubmittedAt != nil {
			alreadyReceived = l.receivedUnanswered(kind, doc, accessKey)
			if !alreadyReceived && time.Since(*doc.SubmittedAt) < ResendAfter {
				return fail(fmt.Errorf("%w: no answer to the submission of %s, not resent before %s", ErrUnreachable,
					doc.SubmittedAt.Format(time.RFC3339), doc.SubmittedAt.Add(ResendAfter).Format(time.RFC3339)), ErrorCodeConnection)
			}
		}
	} else {
		var code string
		if signed, code, err = l.sign(kind, doc, tenant, password, accessKey); err != nil {
			return fail(err, code)
		}
		if leaseExpired() {
			return abandoned
		}
		if err := l.docs.Files.Write(tenant.ID, signedXMLName(kind, accessKey), []byte(signed)); err != nil {
			return fail(fmt.Errorf("store signed XML: %w", err), ErrorCodeInternal)
		}
	}
	if !alreadyReceived {
		ours, err := l.updateFrom(l.db, kind, doc.ID, stuckStatuses, map[string]any{
			"status":       billing_models.InvoiceStatusSigned,
			"submitted_at": time.Now(), // before sending: this process may die mid-send
		})
		if err != nil {
			return fail(err, ErrorCodeInternal)
		}
		if !ours || leaseExpired() {
			return abandoned
		}
		if err := l.gateway.SubmitForReception(signed, doc.ambiente()); err != nil {
			var rejection *Rejection
			if errors.As(err, &rejection) {
				// Refused: the only failure that removes the signed XML.
				return l.fail(kind, doc, accessKey, fmt.Errorf("SRI returned the comprobante: %w", err), sriErrorCode(rejection.Identifiers, ErrorCodeReturned))
			}
			return fail(fmt.Errorf("submit to SRI reception: %w", err), ErrorCodeInternal)
		}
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

// receivedUnanswered asks the SRI whether it has a document whose submission it
// did not answer. false is not proof that it does not: it may still be
// processing it, or could not be asked.
func (l *Lifecycle) receivedUnanswered(kind Kind, doc document, accessKey string) bool {
	auth, err := l.gateway.QueryAuthorization(accessKey, doc.ambiente())
	if err != nil {
		l.logger.Warn("SRI query of an unanswered submission failed", zap.String("kind", kind.Name), zap.Uint("id", doc.ID), zap.Error(err))
		return false
	}
	switch auth.Status {
	case Authorized:
		return true
	case NotAuthorized:
		// On a document received before (rejected, corrected and resent) it may
		// be the decision on the earlier XML.
		return doc.ReceivedAt == nil
	default:
		return auth.InProcess
	}
}

// sign builds the document's XML from its current data and signs it.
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
	return signed, "", nil
}

// authorize queries the SRI's decision for a received document. Anything short
// of a decision leaves it validated for the next sweep to query again. Two
// deliveries may query the same document at once: only the first to record the
// decision acts on it. A late one must not reject a document that was already
// corrected and is being sent again.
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
		if err := l.discard(kind, doc, received, accessKey, map[string]any{
			"status":        billing_models.InvoiceStatusRejected,
			"error_code":    sriErrorCode(auth.Identifiers, ErrorCodeNotAuthorized),
			"error_message": auth.Message,
		}); err != nil {
			log.Error("failed to persist SRI rejection", zap.Error(err))
		}

	case Authorized:
		first, err := l.updateFrom(l.db, kind, doc.ID, received, map[string]any{
			"status":          billing_models.InvoiceStatusAuthorized,
			"authorized_at":   auth.AuthorizedAt,
			"error_code":      nil,
			"error_message":   nil,
			"finishing_since": time.Now(), // same write: this process may die right after it
		})
		if err != nil {
			log.Error("failed to persist SRI authorization", zap.Error(err))
			return
		}
		if !first {
			log.Info("SRI authorization already recorded by another task")
			return
		}
		// Like finish, never fails the authorized document: a missing
		// file is rebuilt on download (AuthorizedXML).
		if err := l.storeAuthorizedXML(kind, doc.TenantID, accessKey, auth, sriEnv); err != nil {
			log.Error("failed to store authorized XML", zap.Error(err))
		}
		l.finish(kind, doc.ID, tenant, accessKey, false, false)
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

// received is the only status an SRI authorization decision applies to.
var received = []string{billing_models.InvoiceStatusValidated}

// claim atomically moves a document to "processing" so two deliveries of the
// same task never run concurrently.
func (l *Lifecycle) claim(kind Kind, id uint64) (bool, error) {
	res := l.db.Unscoped().Model(kind.newModel()).
		Where("id = ? AND (status IN ? OR (status IN ? AND updated_at < ?))",
			id, claimableStatuses, stuckStatuses, time.Now().Add(-StuckThreshold)).
		Update("status", billing_models.InvoiceStatusProcessing)
	if res.Error != nil {
		return false, fmt.Errorf("%w: %w", errTransient, res.Error)
	}
	return res.RowsAffected == 1, nil
}

// unclaim puts back a claimed document its attempt could not even load, so the
// task's retry (or Sweep) claims it again without waiting StuckThreshold.
func (l *Lifecycle) unclaim(kind Kind, id uint64) {
	if _, err := l.updateFrom(l.db, kind, uint(id), []string{billing_models.InvoiceStatusProcessing},
		map[string]any{"status": billing_models.InvoiceStatusPending}); err != nil {
		l.logger.Error("failed to release SRI document", zap.String("kind", kind.Name), zap.Uint64("id", id), zap.Error(err))
	}
}

// ensureAccessKey returns the document's access key, generating and persisting it
// on the first attempt only (ADR 0001). The write is conditional, so a key
// already in the database is never replaced whatever doc says.
func (l *Lifecycle) ensureAccessKey(kind Kind, doc document, tenant tenant_models.Tenant) (string, error) {
	if doc.AccessKey != nil && *doc.AccessKey != "" {
		return *doc.AccessKey, nil
	}
	accessKey, err := sri_services.GenerateAccessKey(doc.IssueDate, doc.DocumentCode, tenant.TaxID,
		doc.EstablishmentCode, doc.EmissionPointCode, doc.Sequential, doc.EmissionType, doc.ambiente())
	if err != nil {
		return "", err
	}
	res := l.db.Unscoped().Model(kind.newModel()).Where("id = ? AND (access_key IS NULL OR access_key = '')", doc.ID).
		Updates(map[string]any{"access_key": accessKey})
	if res.Error != nil {
		return "", res.Error
	}
	if res.RowsAffected == 0 {
		return "", fmt.Errorf("%s %d already has an access key", kind.Name, doc.ID)
	}
	return accessKey, nil
}

// fail records a failed attempt before reception and returns err for the caller.
// Unreachable errors become connection_error regardless of code. The access key
// is kept, and so is a signed XML the SRI may have received (see attempt):
// refusedKey is the access key of a comprobante the SRI refused, whose signed
// XML is removed so the next attempt builds a corrected one, "" otherwise.
func (l *Lifecycle) fail(kind Kind, doc document, refusedKey string, err error, code string) error {
	status := billing_models.InvoiceStatusFailed
	if errors.Is(err, ErrUnreachable) {
		status, code = billing_models.InvoiceStatusConnectionError, ErrorCodeConnection
	}
	from := stuckStatuses
	if doc.Status == billing_models.InvoiceStatusValidated {
		from = received
	}
	fields := map[string]any{
		"status":        status,
		"error_code":    code,
		"error_message": err.Error(),
	}
	if errors.Is(err, ErrNotSent) {
		fields["submitted_at"] = doc.SubmittedAt // this attempt sent nothing
	}
	if updErr := l.discard(kind, doc, from, refusedKey, fields); updErr != nil {
		l.logger.Error("failed to persist SRI document failure", zap.String("kind", kind.Name), zap.Uint("id", doc.ID), zap.Error(updErr))
	}
	return err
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
	err := db.Model(kind.newModel()).Where("id = ?", id).Take(&doc).Error
	if err != nil {
		return document{}, fmt.Errorf("load %s %d: %w", kind.Name, id, err)
	}
	return doc, nil
}

// discard ends an attempt without an authorization: it records fields if the
// document is still in one of the from statuses and, if the SRI refused it
// (refusedKey), removes its signed XML. Both in one transaction, so a new
// attempt cannot start before the refused file is gone: it would send it again,
// or lose its own, stored under the same name.
func (l *Lifecycle) discard(kind Kind, doc document, from []string, refusedKey string, fields map[string]any) error {
	return l.db.Transaction(func(tx *gorm.DB) error {
		ours, err := l.updateFrom(tx, kind, doc.ID, from, fields)
		if err != nil || !ours || refusedKey == "" {
			return err
		}
		if err := l.docs.Files.Remove(doc.TenantID, signedXMLName(kind, refusedKey)); err != nil {
			l.logger.Error("failed to remove signed XML refused by the SRI", zap.String("kind", kind.Name), zap.Uint("id", doc.ID), zap.Error(err))
		}
		return nil
	})
}

// updateFrom updates a document only while its status is one of from, and
// reports whether it did.
func (l *Lifecycle) updateFrom(db *gorm.DB, kind Kind, id uint, from []string, fields map[string]any) (bool, error) {
	res := db.Unscoped().Model(kind.newModel()).Where("id = ? AND status IN ?", id, from).Updates(fields)
	return res.RowsAffected == 1, res.Error
}

func (l *Lifecycle) update(kind Kind, id uint, fields map[string]any) error {
	return l.db.Unscoped().Model(kind.newModel()).Where("id = ?", id).Updates(fields).Error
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
