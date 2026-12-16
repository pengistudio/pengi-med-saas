package billing_dto

type CreateDebitNoteMotive struct {
	Reason            string  `json:"reason" binding:"required"`
	Value             float64 `json:"value" binding:"required,gt=0"`
	TaxCode           string  `json:"tax_code" binding:"required"`
	TaxPercentageCode string  `json:"tax_percentage_code" binding:"required"`
	// Optional: the server derives the tarifa from tax_percentage_code (tabla
	// 17). When sent (as a fraction, 0.15 for 15 %) it must match it, else
	// 400 E-BILL-035.
	TaxRate *float64 `json:"tax_rate"`
}

type CreateDebitNoteDTO struct {
	InvoiceID uint                    `json:"invoice_id" binding:"required"`
	Motives   []CreateDebitNoteMotive `json:"motives" binding:"required,min=1"`
}

type DebitNoteDTO struct {
	DebitNoteID uint64 `json:"debit_note_id"`
}
