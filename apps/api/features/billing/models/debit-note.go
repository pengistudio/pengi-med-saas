package billing_models

import (
	"time"

	"gorm.io/gorm"
)

// DebitNoteDocumentCode is the SRI document code for "Nota de Débito" (05).
const DebitNoteDocumentCode = "05"

type DebitNote struct {
	gorm.Model
	TenantID          uint              `gorm:"index" json:"tenant_id"` // Multi-tenant
	InvoiceID         uint              `json:"invoice_id"`             // Factura sobre la que se cobra el cargo adicional
	Invoice           Invoice           `gorm:"foreignKey:InvoiceID" json:"invoice"`
	AccessKey         *string           `gorm:"size:49" json:"access_key"`
	AuthorizedAt      *time.Time        `json:"authorized_at"` // fechaAutorizacion del SRI; el número de autorización es el mismo AccessKey
	DocumentCode      string            `json:"document_code"` // "05"
	EmissionType      string            `json:"emission_type"` // "1" Emisión normal (offline)
	Sequential        string            `json:"sequential"`    // "000000001"
	IssueDate         time.Time         `json:"issue_date"`
	Subtotal          float64           `json:"subtotal"`
	TaxTotal          float64           `json:"tax_total"`
	Total             float64           `json:"total"`
	Currency          string            `json:"currency"`
	Status            string            `gorm:"type:varchar(20);default:'draft'" json:"status"`
	ErrorCode         *string           `gorm:"size:100" json:"error_code"` // i18n key describing ErrorMessage for the UI
	ErrorMessage      *string           `json:"error_message"`
	Motives           []DebitNoteMotive `gorm:"foreignKey:DebitNoteID" json:"motives"`
	EstablishmentCode string            `json:"establishment_code"`
	EmissionPointCode string            `json:"emission_point_code"`
	SriIssue
	EmailDelivery
}

type DebitNoteMotive struct {
	gorm.Model
	DebitNoteID       uint    `gorm:"index:idx_debit_note_motives_debit_note_id" json:"debit_note_id"`
	Reason            string  `json:"reason"` // Ej: "Interés por mora"
	Value             float64 `json:"value"`
	TaxCode           string  `json:"tax_code"`
	TaxPercentageCode string  `json:"tax_percentage_code"`
	TaxRate           float64 `json:"tax_rate"` // e.g. 0.12 for 12%
}

func (debitNote *DebitNote) GenerateSequential(db *gorm.DB) (string, error) {
	seq, err := nextSequential(db, debitNote.TenantID, DebitNoteDocumentCode,
		debitNote.EstablishmentCode, debitNote.EmissionPointCode, debitNote.SriEnvironment)
	if err != nil {
		return "", err
	}
	debitNote.Sequential = seq
	return seq, nil
}
