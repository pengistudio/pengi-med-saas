package billing_models

import (
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	clinical_models "pengi-med-saas/features/clinical/models"
	tenant_models "pengi-med-saas/features/tenants/models"
)

// FinalConsumerMaxTotal is the largest invoice total (USD) that may be issued to
// Consumidor Final; above it the buyer must be identified (ficha técnica SRI
// offline v2.26 §8.10) or the SRI rejects the invoice (ID 69).
const FinalConsumerMaxTotal = 50.0

type Invoice struct {
	gorm.Model
	TenantID     uint                     `gorm:"index" json:"tenant_id"` // Multi-tenant
	AccessKey    *string                  `gorm:"size:49" json:"access_key"`
	AuthorizedAt *time.Time               `json:"authorized_at"` // fechaAutorizacion del SRI; el número de autorización es el mismo AccessKey
	DocumentCode string                   `json:"document_code"` // Factura
	EmissionType string                   `json:"emission_type"` // "1" Emisión normal (offline)
	Sequential   string                   `json:"sequential"`    // "000000001"
	IssueDate    time.Time                `json:"issue_date"`
	PatientID    *uint                    `gorm:"index:idx_invoices_patient_id" json:"patient_id"` // FK a Patient — nil = Consumidor Final (sin paciente)
	Patient      *clinical_models.Patient `gorm:"foreignKey:PatientID" json:"patient"`
	// CustomerID is the third-party buyer (Customer), when it is not the
	// patient. nil: the buyer is the patient, or Consumidor Final.
	CustomerID *uint     `gorm:"index" json:"customer_id"`
	Customer   *Customer `gorm:"foreignKey:CustomerID" json:"customer,omitempty"`
	BuyerSnapshot
	Subtotal          float64       `json:"subtotal"`
	Discount          float64       `json:"discount"`
	TaxTotal          float64       `json:"tax_total"`
	Total             float64       `json:"total"`
	Currency          string        `json:"currency"`
	PaymentMethod     string        `json:"payment_method"`
	Term              string        `json:"term"`
	TimeUnit          string        `json:"time_unit"`
	Status            string        `gorm:"type:varchar(20);default:'draft'" json:"status"` // "draft", "pending", "processing", "signed", "validated", "authorized", "failed"
	ErrorCode         *string       `gorm:"size:100" json:"error_code"`                     // i18n key describing ErrorMessage for the UI
	ErrorMessage      *string       `json:"error_message"`
	Items             []InvoiceItem `gorm:"foreignKey:InvoiceID" json:"items"`
	CompanyID         uint          `json:"company_id"` // Optional if you need it, or can be replaced by Tenant logic
	EstablishmentCode string        `json:"establishment_code"`
	EmissionPointCode string        `json:"emission_point_code"`
	SriIssue
	EmailDelivery

	// Collection status, computed from the cash payments (cash_services.
	// ApplyPaymentStatus), not stored. Null for invoices issued before the
	// clinic's first cash session, which were never charged through the desk.
	PaidAmount    *float64 `gorm:"-" json:"paid_amount"`
	PaymentStatus *string  `gorm:"-" json:"payment_status"` // unpaid | partial | paid
}

// BuyerSnapshot is the buyer an invoice declares to the SRI (comprador), as
// of its last build: filled on create for display and rewritten right before
// each signing, so it is frozen once the SRI receives the invoice or may have
// (docs/adr/0001-clave-de-acceso-inmutable.md). Its credit and debit notes
// declare the same buyer. Empty on invoices created before it existed: their
// buyer is the patient, resolved live (sri_services.InvoiceBuyer).
type BuyerSnapshot struct {
	BuyerIdentification     string `gorm:"size:20;not null;default:''" json:"buyer_identification"`
	BuyerIdentificationType string `gorm:"size:2;not null;default:''" json:"buyer_identification_type"` // 04 RUC, 05 cédula, 06 pasaporte, 07 Consumidor Final
	BuyerName               string `gorm:"size:300;not null;default:''" json:"buyer_name"`
	BuyerAddress            string `gorm:"size:300;not null;default:''" json:"buyer_address"`
	BuyerEmail              string `gorm:"size:300;not null;default:''" json:"buyer_email"`
	BuyerPhone              string `gorm:"size:50;not null;default:''" json:"buyer_phone"`
}

// IsEmpty reports whether no buyer was ever recorded (legacy invoices).
func (s BuyerSnapshot) IsEmpty() bool { return s.BuyerIdentification == "" }

// Columns is the snapshot as column values, zero values included, for Updates.
func (s BuyerSnapshot) Columns() map[string]any {
	return map[string]any{
		"buyer_identification":      s.BuyerIdentification,
		"buyer_identification_type": s.BuyerIdentificationType,
		"buyer_name":                s.BuyerName,
		"buyer_address":             s.BuyerAddress,
		"buyer_email":               s.BuyerEmail,
		"buyer_phone":               s.BuyerPhone,
	}
}

// Invoice collection status (Invoice.PaymentStatus), independent of the SRI status.
const (
	PaymentStatusUnpaid  = "unpaid"
	PaymentStatusPartial = "partial"
	PaymentStatusPaid    = "paid"
)

type InvoiceItem struct {
	gorm.Model
	ProductID   uint    `json:"product_id"`
	InvoiceID   uint    `gorm:"index:idx_invoice_items_invoice_id" json:"invoice_id"`
	Description string  `json:"description"`
	Quantity    float64 `json:"quantity"`   // whole units (the DTO takes an integer)
	UnitPrice   float64 `json:"unit_price"` // up to 6 decimals, emitted as is (precioUnitario)
	Discount    float64 `json:"discount"`   // dollars, rounded to 2 decimals and clamped to the line's gross amount
	// Tax frozen from the catalog item at creation, resolved against tabla 17
	// (sri_services.ResolveItemTax): always set on new lines.
	TaxPercentage    string  `json:"tax_percentage"`          // IVA codigoPorcentaje, e.g. "4" for 15%, "0" for 0%
	TaxCode          string  `json:"tax_code"`                // "2" = IVA
	TaxRate          float64 `json:"tax_rate"`                // fraction derived from TaxPercentage: 0.15 for 15%
	IceTax           float64 `json:"ice_tax"`                 // ICE ad valorem rate as a fraction; 0 without ICE
	IceTaxCode       string  `json:"ice_tax_code"`            // "3" when the line carries ICE, else ""
	IceTaxPercentage string  `json:"ice_tax_percentage_code"` // ICE codigoPorcentaje (tabla 18), else ""
	// Amounts from sri_services.ComputeAmounts, rounded half-up to cents.
	Subtotal  float64 `json:"subtotal"`   // round(Quantity × UnitPrice − Discount)
	TaxAmount float64 `json:"tax_amount"` // sum of the line's rounded IVA and ICE values
	Total     float64 `json:"total"`      // Subtotal + TaxAmount
}

// InvoiceCounter is the last sequential issued for one tenant, document type,
// establecimiento, punto de emisión and ambiente: pruebas and producción
// number independently, so testing never consumes producción numbers. The
// unique index idx_invoice_counters_scope (migration DB20261215_3) keeps one
// row per scope.
type InvoiceCounter struct {
	gorm.Model
	TenantID       uint
	DocumentType   string // Ej: "01" = Factura
	Establishment  string // Ej: "001"
	EmissionPoint  string // Ej: "001"
	SriEnvironment string `gorm:"size:4;not null;default:'test'"` // tenant_models.SriEnvironmentTest | SriEnvironmentProd
	CurrentNumber  int
}

// SriIssue is how a comprobante was issued, frozen on it so a later change
// of the tenant or of the server never alters a document already numbered or
// sent (docs/adr/0006-ambiente-sri-por-tenant.md). Embedded in Invoice,
// CreditNote and DebitNote.
type SriIssue struct {
	// SriEnvironment is the ambiente the document is numbered and sent in,
	// the tenant's when it was created. Its XML, access key, SRI endpoint and
	// RIDE all follow it.
	SriEnvironment string `gorm:"size:4;not null;default:'test'" json:"sri_environment"`
	// ProviderRUC is the "RUC Proveedor" (Anexo 26) its XML declared ("" =
	// none), recorded at each signing so a re-rendered RIDE prints what the
	// SRI authorized. nil: signed before it was recorded (or never signed);
	// the current SRI_PROVIDER_RUC applies (sri_services.IssueProviderRUC).
	ProviderRUC *string `gorm:"size:13" json:"provider_ruc"`
	// ReceivedAt is when the SRI received it (status validated), so a sweep
	// can flag one still unanswered after 24 h. nil: not received yet, or
	// received before it was recorded.
	ReceivedAt *time.Time `json:"received_at"`
	// SubmittedAt is when its signed XML was last sent to the SRI's reception,
	// recorded before sending: a retry of a submission left unanswered asks
	// the SRI about it before sending it again. nil: never sent, or sent
	// before it was recorded.
	SubmittedAt *time.Time `json:"-"`
	// SriAutoRetries counts the sweep's automatic retries of a
	// connection_error, for its backoff and cap; reset by a user's retry and
	// on reception.
	SriAutoRetries int `gorm:"not null;default:0" json:"-"`
	// FinishingSince is set with the SRI's authorization and cleared once the
	// RIDE is stored and the buyer's automatic email settled, so a sweep can
	// finish a document whose process died in between. nil: nothing pending,
	// or authorized before it was recorded, which is never emailed late.
	FinishingSince *time.Time `json:"-"`
}

// IsTest reports whether the document was issued in the SRI test ambiente.
func (s SriIssue) IsTest() bool {
	return !tenant_models.IsSriProduction(s.SriEnvironment)
}

// nextSequential takes the next sequential of a counter scope, creating the
// counter on first use. Call it inside the transaction that creates the
// document: the counter row is locked until it commits.
func nextSequential(db *gorm.DB, tenantID uint, documentType, establishment, emissionPoint, environment string) (string, error) {
	environment = tenant_models.NormalizeSriEnvironment(environment)
	var counter InvoiceCounter
	err := db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("tenant_id = ? AND document_type = ? AND establishment = ? AND emission_point = ? AND sri_environment = ?",
			tenantID, documentType, establishment, emissionPoint, environment).
		First(&counter).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		// First use of the scope. Two requests may race here: the unique index
		// idx_invoice_counters_scope lets only one insert land, and DO NOTHING
		// keeps the loser's transaction usable (a failed INSERT would abort it
		// on Postgres), so both then lock and read the same row.
		err = db.Clauses(clause.OnConflict{DoNothing: true}).Create(&InvoiceCounter{
			TenantID:       tenantID,
			DocumentType:   documentType,
			Establishment:  establishment,
			EmissionPoint:  emissionPoint,
			SriEnvironment: environment,
		}).Error
		if err == nil {
			err = db.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("tenant_id = ? AND document_type = ? AND establishment = ? AND emission_point = ? AND sri_environment = ?",
					tenantID, documentType, establishment, emissionPoint, environment).
				First(&counter).Error
		}
	}
	if err != nil {
		return "", err
	}
	counter.CurrentNumber++
	if err := db.Save(&counter).Error; err != nil {
		return "", err
	}
	return fmt.Sprintf("%09d", counter.CurrentNumber), nil
}

func (invoice *Invoice) Save(db *gorm.DB) error {
	err := db.Save(&invoice).Error
	return err
}

func (invoice *Invoice) Delete(db *gorm.DB) error {
	err := db.Delete(&invoice).Error
	return err
}

func (invoice *Invoice) Update(db *gorm.DB, dataToUpdate map[string]any) error {
	return db.Model(&invoice).Updates(dataToUpdate).Error
}

// GenerateSequential numbers the invoice from the counter of its
// establecimiento, punto de emisión and SriEnvironment.
func (invoice *Invoice) GenerateSequential(db *gorm.DB) (string, error) {
	seq, err := nextSequential(db, invoice.TenantID, "01",
		invoice.EstablishmentCode, invoice.EmissionPointCode, invoice.SriEnvironment)
	if err != nil {
		return "", err
	}
	invoice.Sequential = seq
	return seq, nil
}
