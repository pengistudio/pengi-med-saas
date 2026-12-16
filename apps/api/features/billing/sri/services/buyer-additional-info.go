package services

import (
	billing_models "pengi-med-saas/features/billing/models"
	invoiceSRI "pengi-med-saas/features/billing/sri"
	billing_templates "pengi-med-saas/features/billing/templates"
)

// SRI limits of infoAdicional (ficha técnica offline v2.26): up to 15
// campoAdicional, each value up to MaxTextLength characters.
const maxAdditionalFields = 15

// PatientFieldName is the campoAdicional naming the treated patient when the
// buyer is a third party.
const PatientFieldName = "Paciente"

// ProviderRUCFieldName is the campoAdicional with the RUC of the
// invoicing-system provider (ficha técnica v2.34, Anexo 26). Exact text.
const ProviderRUCFieldName = "RUC Proveedor"

// additionalField is a row of infoAdicional / Información adicional.
type additionalField struct{ name, value string }

// buyerFields is the buyer's contact data plus, for a third-party buyer, the
// patient. Email and phone first, as the RIDEs always showed them.
func buyerFields(invoice billing_models.Invoice, buyer Buyer) []additionalField {
	var fields []additionalField
	add := func(name, value string) {
		if value != "" {
			fields = append(fields, additionalField{name, value})
		}
	}
	add("Email", buyer.Email)
	add("Teléfono", buyer.Phone)
	add("Dirección", buyer.Address)
	add(PatientFieldName, PatientName(invoice, buyer))
	return fields
}

// withProviderRUC appends the "RUC Proveedor" field (Anexo 26) when
// SRI_PROVIDER_RUC is set. It is mandatory, so it has priority within the
// SRI limit of 15 campoAdicional: when the list is already full, the last
// fields of the list (the least important ones) are dropped to make room.
func withProviderRUC(fields []additionalField, ruc string) []additionalField {
	if ruc == "" {
		return fields
	}
	n := min(len(fields), maxAdditionalFields-1)
	// Full slice expression: append copies instead of writing into the caller's array.
	return append(fields[:n:n], additionalField{ProviderRUCFieldName, ruc})
}

// xmlAdditionalFields is the comprobante's infoAdicional: the patient of a
// third-party buyer (the buyer's own data is in infoFactura / infoNota) and
// the provider's RUC (Anexo 26).
func xmlAdditionalFields(invoice billing_models.Invoice, buyer Buyer, providerRUC string) []additionalField {
	var fields []additionalField
	if name := PatientName(invoice, buyer); name != "" {
		fields = append(fields, additionalField{PatientFieldName, name})
	}
	return withProviderRUC(fields, providerRUC)
}

// toXMLAdditionalInfo is fields as infoAdicional; nil when empty, since an
// empty infoAdicional fails the XSD.
func toXMLAdditionalInfo(fields []additionalField) *invoiceSRI.AdditionalInfo {
	if len(fields) == 0 {
		return nil
	}
	out := make([]invoiceSRI.AdditionalField, 0, len(fields))
	for _, f := range fields {
		out = append(out, invoiceSRI.AdditionalField{Name: f.name, Value: SRIText(f.value)})
	}
	return &invoiceSRI.AdditionalInfo{AdditionalField: out}
}

// xmlAdditionalInfo is the infoAdicional of a factura, nota de crédito or
// nota de débito (the notas use the modified invoice's buyer and patient).
func xmlAdditionalInfo(invoice billing_models.Invoice, buyer Buyer, providerRUC string) *invoiceSRI.AdditionalInfo {
	return toXMLAdditionalInfo(xmlAdditionalFields(invoice, buyer, providerRUC))
}

// rideAdditionalInfo is the RIDE's Información adicional, with the same
// "RUC Proveedor" row as the XML; nil when empty.
func rideAdditionalInfo(invoice billing_models.Invoice, buyer Buyer, providerRUC string) []billing_templates.RideAdditionalField {
	var rows []billing_templates.RideAdditionalField
	for _, f := range withProviderRUC(buyerFields(invoice, buyer), providerRUC) {
		if len(rows) == maxAdditionalFields {
			break
		}
		rows = append(rows, billing_templates.RideAdditionalField{Name: f.name, Value: SRIText(f.value)})
	}
	return rows
}

// buyerAddress is direccionComprador: "S/N" when the buyer has none on file.
func buyerAddress(buyer Buyer) string {
	if address := SRIText(buyer.Address); address != "" {
		return address
	}
	return "S/N"
}
