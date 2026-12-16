package billing_dto

type CreateInvoiceItem struct {
	ProductID uint    `json:"product_id" binding:"required"`
	Quantity  uint    `json:"quantity" binding:"required"`
	Discount  float64 `json:"discount"`
}

type CreateInvoiceDTO struct {
	PatientID     *uint  `json:"patient_id,omitempty"`  // who was treated
	CustomerID    *uint  `json:"customer_id,omitempty"` // third-party buyer; nil: the patient, or Consumidor Final
	PaymentMethod string `json:"payment_method" binding:"required"`
	Term          uint   `json:"term" binding:"gte=0"`
	TimeUnit      string `json:"time_unit" binding:"required"`
	// Optional: empty takes the tenant's configured establecimiento / punto
	// de emisión (Tenant.SriEmissionCodes). When sent, three digits other
	// than "000", else 400 E-BILL-029.
	EstablishmentCode string              `json:"establishment_code"`
	EmissionPointCode string              `json:"emission_point_code"`
	Items             []CreateInvoiceItem `json:"items" binding:"required,min=1"`
}

type InvoiceDTO struct {
	InvoiceID uint64 `json:"invoice_id"`
}

type InvoiceIDListDTO struct {
	IDList []uint64 `json:"id_list"`
}

// Per-document outcome of POST /billing/invoices/sri/process-batch.
const (
	BatchQueued = "queued"
	BatchError  = "error"
)

// BatchQueueItem is one listed invoice: queued, or error with the i18n key
// (message) and error code (E-…) the single-document route would answer.
type BatchQueueItem struct {
	ID        uint64 `json:"id"`
	Status    string `json:"status"` // queued | error
	Message   string `json:"message,omitempty"`
	ErrorCode string `json:"error_code,omitempty"`
}

// BatchQueueResult is the data of a batch send answered with 200, in the
// order of id_list.
type BatchQueueResult struct {
	Queued  int              `json:"queued"`
	Failed  int              `json:"failed"`
	Results []BatchQueueItem `json:"results"`
}
