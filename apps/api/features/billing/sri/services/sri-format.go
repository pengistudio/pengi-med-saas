package services

import (
	"strings"
	"time"
	_ "time/tzdata" // the production image (alpine) ships no zoneinfo
)

// MaxTextLength is the XSD maxLength of the comprobantes' free-text fields
// (razonSocial, direcciones, descripcion, motivo, razon, campoAdicional).
const MaxTextLength = 300

// SRIText is how every free text goes into a comprobante: trimmed, internal
// whitespace (spaces, tabs, newlines) collapsed to one space, and capped at
// MaxTextLength characters (runes, not bytes).
func SRIText(s string) string {
	return truncateRunes(strings.Join(strings.Fields(s), " "), MaxTextLength)
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

// sriLocation is Ecuador's time zone: fechaEmision and the clave de acceso's
// date are the issuer's calendar day, whatever TZ the process runs in.
var sriLocation = mustLoadLocation("America/Guayaquil")

func mustLoadLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

// SRIDate is t as dd/mm/aaaa in America/Guayaquil (fechaEmision,
// fechaEmisionDocSustento, RIDE dates).
func SRIDate(t time.Time) string {
	return t.In(sriLocation).Format("02/01/2006")
}

// SRIDateTime is t as dd/mm/aaaa hh:mm:ss in America/Guayaquil.
func SRIDateTime(t time.Time) string {
	return t.In(sriLocation).Format("02/01/2006 15:04:05")
}

// PaymentMethods are the SRI formas de pago (ficha técnica, tabla 24) with
// their RIDE labels.
var PaymentMethods = map[string]string{
	"01": "SIN UTILIZACIÓN DEL SISTEMA FINANCIERO",
	"15": "COMPENSACIÓN DE DEUDAS",
	"16": "TARJETA DE DÉBITO",
	"17": "DINERO ELECTRÓNICO",
	"18": "TARJETA PREPAGO",
	"19": "TARJETA DE CRÉDITO",
	"20": "OTROS CON UTILIZACIÓN DEL SISTEMA FINANCIERO",
	"21": "ENDOSO DE TÍTULOS",
}

// DefaultPaymentMethod is the formaPago emitted when a stored invoice has none
// (rows from before validation): "01", sin utilización del sistema financiero.
const DefaultPaymentMethod = "01"

// IsPaymentMethod reports whether code is a tabla 24 forma de pago.
func IsPaymentMethod(code string) bool {
	_, ok := PaymentMethods[code]
	return ok
}

// PaymentMethodLabel is the RIDE label of a forma de pago: its tabla 24 name,
// the default's when code is blank, or code itself when it is not in the table.
func PaymentMethodLabel(code string) string {
	code = paymentMethodOrDefault(code)
	if label, ok := PaymentMethods[code]; ok {
		return label
	}
	return code
}

// paymentMethodOrDefault is the formaPago to emit for a stored invoice.
func paymentMethodOrDefault(code string) string {
	code = strings.TrimSpace(code)
	if code == "" {
		return DefaultPaymentMethod
	}
	return code
}

// SRICode is a product code as codigoPrincipal / codigoInterno: trimmed and
// cut to MaxCodeLength characters. Cutting (not refusing) keeps documents of
// older catalog items with longer SKUs issuable; the catalog refuses new ones.
func SRICode(s string) string {
	return truncateRunes(strings.TrimSpace(s), MaxCodeLength)
}
