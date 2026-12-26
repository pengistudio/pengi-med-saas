package sri_document

import (
	"reflect"

	tenant_models "pengi-med-saas/features/tenants/models"

	"gorm.io/gorm"
)

// Kind adapts one type of comprobante electrónico (factura, nota de crédito, nota
// de débito) to the lifecycle. The lifecycle owns every status transition; a kind
// only says where the document lives and how its XML is built.
//
// Model's table must have the shared lifecycle columns: tenant_id, status,
// access_key, authorized_at, error_code, error_message, document_code,
// emission_type, sequential, issue_date, establishment_code, emission_point_code,
// sri_environment and provider_ruc (billing_models.SriIssue);
// a kind with Email also needs emailed_at, emailed_to and email_error
// (billing_models.EmailDelivery).
type Kind struct {
	Name   string // for logs, e.g. "invoice"
	Queue  string // RabbitMQ queue its tasks go through
	Folder string // tenant storage folder for its signed XML
	Model  any    // pointer to a zero value of its GORM model
	// MessageIDField is the JSON field carrying the document ID in a task.
	MessageIDField string
	// BuildXML renders the unsigned comprobante XML with the given access key in
	// sriEnv, the document's own ambiente code, and records on the document
	// the RUC Proveedor it declares (recordProviderRUC).
	// Runs only on a claimed attempt, before signing; the invoice kind also
	// rewrites the invoice's buyer snapshot here (refreshBuyerSnapshot).
	BuildXML func(db *gorm.DB, id uint, tenant tenant_models.Tenant, accessKey string, sriEnv string) (string, error)
	// OnAuthorized runs side effects (e.g. rendering the RIDE) once the SRI has
	// authorized the document. Optional; its errors never fail the authorized
	// document.
	OnAuthorized func(db *gorm.DB, docs Documents, id uint, tenant tenant_models.Tenant) error
	// EmailTitle is the i18n key of the document's name in the buyer's email
	// (e.g. "Factura").
	EmailTitle string
	// Email loads what the email delivering an authorized document to its
	// buyer carries (see Lifecycle.SendEmail). Optional: a kind without it is
	// never emailed. db is bound to the document's tenant.
	Email func(db *gorm.DB, docs Documents, id uint, tenant tenant_models.Tenant) (EmailContent, error)
}

// newModel is a fresh value of Model for one statement: GORM writes the updated
// columns into the model it is given, so sharing Model across goroutines races.
func (k Kind) newModel() any {
	return reflect.New(reflect.TypeOf(k.Model).Elem()).Interface()
}
