package sri_document

import (
	"errors"
	"fmt"
)

// ErrUnreachable marks a failure to reach the signer or the SRI (timeout,
// connection refused, SOAP fault) as opposed to a verdict on the document.
var ErrUnreachable = errors.New("sri gateway unreachable")

// ErrNotSent is an ErrUnreachable where the connection was never opened, so the
// SRI cannot have received the document.
var ErrNotSent = fmt.Errorf("%w: not sent", ErrUnreachable)

// errTransient marks infrastructure failures on our side (e.g. the database)
// worth retrying.
var errTransient = errors.New("transient lifecycle error")

// IsRetryable reports whether a Process error should be retried automatically.
// Retrying is always safe: the access key never changes (ADR 0001) and the SRI
// answers "already registered" for a comprobante it already received. Process
// itself holds back a resend while an earlier one may be in process (ResendAfter).
func IsRetryable(err error) bool {
	return errors.Is(err, ErrUnreachable) || errors.Is(err, errTransient)
}

// Error codes are i18n keys persisted in a document's error_code so the UI can
// explain a failure in the viewer's language; error_message keeps the raw detail.
const (
	ErrorCodeConnection       = "billing.sri_document.error.connection"
	ErrorCodeReturned         = "billing.sri_document.error.returned"
	ErrorCodeNotAuthorized    = "billing.sri_document.error.not_authorized"
	ErrorCodeMissingSignature = "billing.sri_document.error.missing_signature"
	// ErrorCodeSignatureExpired reuses the key the */sri/process handlers answer
	// with when refusing to queue a document for the same reason.
	ErrorCodeSignatureExpired = "billing.sri.error.signature_expired"
	// ErrorCodeSignaturePassword: the tenant's sealed P12 password does not
	// open (another key, corrupt value); the signature must be uploaded again.
	ErrorCodeSignaturePassword = "billing.sri_document.error.signature_password"
	// ErrorCodeSignatureUnavailable: SIGNATURE_ENCRYPTION_KEY is not set on this
	// server, so the sealed password cannot be opened. Same key the upload
	// handlers answer with.
	ErrorCodeSignatureUnavailable = "signature.error.unavailable"
	ErrorCodeMissingAddress       = "billing.sri.error.missing_address"
	// ErrorCodeInvalidLineTax: a line has no valid tax (sri_services.ErrInvalidLineTax).
	ErrorCodeInvalidLineTax = "billing.sri_document.error.invalid_line_tax"
	ErrorCodeInternal       = "billing.sri_document.error.internal"

	// Signing refused by the signer for a reason the user can fix by uploading
	// the right P12 (signer codes in signerErrorCodes).
	ErrorCodeSignatureWrongPassword = "billing.sri_document.error.signature_wrong_password"
	ErrorCodeSignatureCorrupt       = "billing.sri_document.error.signature_corrupt"
	ErrorCodeSignatureKeyMismatch   = "billing.sri_document.error.signature_key_mismatch"
	ErrorCodeSignatureNotYetValid   = "billing.sri_document.error.signature_not_yet_valid"

	// ErrorCodeFinalConsumerLimit: the buyer resolved right before signing is
	// Consumidor Final and the total exceeds FinalConsumerMaxTotal (SRI error 69).
	ErrorCodeFinalConsumerLimit = "billing.sri_document.error.final_consumer_limit"
	// ErrorCodeFinalConsumerNote: a credit or debit note whose invoice was
	// issued to Consumidor Final.
	ErrorCodeFinalConsumerNote = "billing.sri_document.error.final_consumer_note"
	// ErrorCodeInvalidBuyerID: the buyer's document is 10 digits but not a
	// valid cédula, so it cannot be declared as one.
	ErrorCodeInvalidBuyerID = "billing.sri_document.error.invalid_buyer_id"
	// ErrorCodeAuthorizationOverdue: received by the SRI more than
	// AuthorizationOverdueAfter ago and still without an answer. The document
	// stays validated (ADR 0001: never resent while the SRI holds it).
	ErrorCodeAuthorizationOverdue = "billing.sri_document.error.authorization_overdue"
)

// sriErrorCodes maps an SRI mensaje identificador (ficha técnica, tabla de
// errores) to the i18n key telling the user what to do. Identifiers not listed
// keep the generic returned / not authorized key. 43 and 45 (already
// registered) and 70 (in processing) never reach a document as errors: the
// gateway treats them as received.
var sriErrorCodes = map[string]string{
	"35": "billing.sri_document.error.sri.35", // archivo no cumple estructura XML
	"39": "billing.sri_document.error.sri.39", // firma inválida
	"43": "billing.sri_document.error.sri.43", // clave de acceso registrada
	"45": "billing.sri_document.error.sri.45", // secuencial registrado
	"52": "billing.sri_document.error.sri.52", // error en diferencias
	"56": "billing.sri_document.error.sri.56", // establecimiento cerrado
	"63": "billing.sri_document.error.sri.63", // RUC clausurado
	"65": "billing.sri_document.error.sri.65", // fecha de emisión extemporánea
	"69": "billing.sri_document.error.sri.69", // identificación del receptor (Consumidor Final sobre el límite)
	"70": "billing.sri_document.error.sri.70", // clave de acceso en procesamiento
}

// sriErrorCode is the error_code for an SRI verdict carrying identifiers: the
// key of the first identifier with a mapped action, else fallback.
func sriErrorCode(identifiers []string, fallback string) string {
	for _, id := range identifiers {
		if code, ok := sriErrorCodes[id]; ok {
			return code
		}
	}
	return fallback
}

// signerErrorCodes maps the sri-xml-signer's signing failure codes to the
// error_code shown to the user.
var signerErrorCodes = map[string]string{
	"P12_PASSWORD":      ErrorCodeSignatureWrongPassword,
	"P12_CORRUPT":       ErrorCodeSignatureCorrupt,
	"P12_EXPIRED":       ErrorCodeSignatureExpired,
	"P12_NOT_YET_VALID": ErrorCodeSignatureNotYetValid,
	"P12_KEY_MISMATCH":  ErrorCodeSignatureKeyMismatch,
}

// SigningError is the signer refusing to sign for a cause the user must fix
// (Code: one of signerErrorCodes' keys). Never retried automatically.
type SigningError struct {
	Code    string
	Message string
}

func (e *SigningError) Error() string { return e.Message }

// Errors a kind's BuildXML returns for a document that cannot be issued as is.
var (
	// ErrFinalConsumerLimit: Consumidor Final above FinalConsumerMaxTotal.
	ErrFinalConsumerLimit = errors.New("consumidor final total above the SRI limit")
	// ErrFinalConsumerNote: a credit or debit note to Consumidor Final.
	ErrFinalConsumerNote = errors.New("credit or debit note to consumidor final")
	// ErrInvalidBuyerID: a 10-digit buyer document that is not a valid cédula.
	ErrInvalidBuyerID = errors.New("buyer document is not a valid cédula")
)

// Rejection is the SRI's verdict against a comprobante: DEVUELTA at reception or
// NO AUTORIZADO at authorization. Message carries the SRI's reason (every
// mensaje); Identifiers their identificadores, in order.
type Rejection struct {
	Message     string
	Identifiers []string
}

func (r *Rejection) Error() string { return r.Message }

// Enqueue refusals.
var (
	ErrNotFound          = errors.New("sri document not found")
	ErrAlreadyAuthorized = errors.New("sri document already authorized")
	// ErrSignatureExpired: the tenant's P12 certificate has expired, so the
	// document cannot be signed until a valid one is uploaded.
	ErrSignatureExpired = errors.New("sri signature certificate expired")
	// ErrMissingAddress: the tenant has no dirección matriz, which the SRI
	// requires in every comprobante.
	ErrMissingAddress = errors.New("tenant has no address")
)
