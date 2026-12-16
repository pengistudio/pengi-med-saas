package billing_templates

import "html/template"

// RideHeader is what every RIDE shares (ficha técnica offline, Anexo 2): the
// issuer, the comprobante's own box, the buyer and Información Adicional.
// Embedded in each document's data, so templates read its fields directly
// ({{.AccessKey}}); tenant templates written against the older flat structs
// keep working.
type RideHeader struct {
	// Emisor
	TradeName            string
	CorporateName        string
	TaxID                string
	MainAddress          string
	EstablishmentAddress string
	SpecialContributor   string       // Nº resolución contribuyente especial; empty if not one
	AccountingObliged    string       // "SI" | "NO"
	WithholdingAgent     string       // agenteRetencion (Anexo 21); empty if not one
	RimpeTaxpayer        string       // contribuyenteRimpe legend (Anexo 22); empty if not RIMPE
	LogoDataURI          template.URL // e.g. "data:image/png;base64,..." — empty if the tenant has no logo. template.URL (built from the tenant's own file, not user text) so html/template keeps the data: URI instead of replacing it with #ZgotmplZ

	// Comprobante
	Establishment     string
	EmissionPoint     string
	Sequential        string
	AccessKey         string // also the número de autorización
	AuthorizationDate string
	Environment       string // "PRUEBAS" | "PRODUCCIÓN": the document's own ambiente
	// TestEnvironment: the document was issued in the SRI test ambiente and
	// has no tax validity; the RIDE says so in a banner.
	TestEnvironment bool
	EmissionType    string // "NORMAL"
	BarcodeBase64   string

	// Receptor
	BuyerName           string
	BuyerIdentification string
	IssueDate           string

	// Información adicional: buyer contact data and, when the buyer is a third
	// party, the patient. Empty when there is none.
	AdditionalInfo []RideAdditionalField
}

// InvoiceRideData is the model passed to invoice_ride_template.html.
type InvoiceRideData struct {
	RideHeader

	// Detalle
	Items []InvoiceRideItem

	// Totales
	Subtotal   string
	Discount   string
	TaxSummary []InvoiceRideTaxSummary
	Total      string
	// PaymentMethod is the forma de pago's tabla 24 label (e.g. "SIN
	// UTILIZACIÓN DEL SISTEMA FINANCIERO"), kept for templates that print it
	// on its own; Payments is the "Forma de pago | Valor" table.
	PaymentMethod string
	Payments      []RidePayment
}

type InvoiceRideItem struct {
	Description string
	Quantity    string
	UnitPrice   string
	Discount    string
	Total       string
}

type InvoiceRideTaxSummary struct {
	Label string // e.g. "IVA 12%"
	Base  string
	Value string
}

// NoteRideHeader is the RIDE header of a nota de crédito and a nota de débito:
// the shared RideHeader plus the invoice the nota modifies.
type NoteRideHeader struct {
	RideHeader

	ModifiedDocType      string // "FACTURA"
	ModifiedDocNumber    string // estab-ptoEmi-secuencial
	ModifiedDocIssueDate string
}

// RideAdditionalField is a row of Información Adicional.
type RideAdditionalField struct {
	Name  string
	Value string
}

// CreditNoteRideData is the model passed to credit_note_ride_template.html.
type CreditNoteRideData struct {
	NoteRideHeader
	Reason     string // razón de modificación
	Items      []CreditNoteRideItem
	Subtotal   string
	Discount   string
	TaxSummary []InvoiceRideTaxSummary
	Total      string
}

type CreditNoteRideItem struct {
	Code        string
	Quantity    string
	Description string
	UnitPrice   string
	Discount    string
	Total       string
}

// DebitNoteRideData is the model passed to debit_note_ride_template.html.
type DebitNoteRideData struct {
	NoteRideHeader
	Motives    []DebitNoteRideMotive
	Payments   []RidePayment
	Subtotal   string
	TaxSummary []InvoiceRideTaxSummary
	Total      string
}

type DebitNoteRideMotive struct {
	Reason string
	Value  string
}

// RidePayment is a row of the "Forma de pago | Valor" table.
type RidePayment struct {
	Method string
	Value  string
}
