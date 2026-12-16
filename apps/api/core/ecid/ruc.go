package ecid

// ValidIssuerRUC checks the RUC an issuer (tenant) declares in its
// comprobantes, beyond the XSD shape (13 digits ending in 001):
//
//   - province (digits 1-2) 01-24 or 30;
//   - third digit 0-5 (natural person), 6 (public entity) or 9 (sociedad);
//   - a natural person's RUC is their cédula plus 001, so its first ten
//     digits must pass ValidCedula.
//
// The módulo-11 check digit of public entities and sociedades is not
// verified, by choice: whether every RUC the SRI issues passes it was not
// confirmed, and refusing a valid RUC would block a clinic from invoicing.
// Mirrored by isValidIssuerRuc in @pengi/shared.
func ValidIssuerRUC(ruc string) bool {
	if len(ruc) != 13 || ruc[10:] != "001" {
		return false
	}
	for i := 0; i < len(ruc); i++ {
		if ruc[i] < '0' || ruc[i] > '9' {
			return false
		}
	}
	province := int(ruc[0]-'0')*10 + int(ruc[1]-'0')
	if (province < 1 || province > 24) && province != 30 {
		return false
	}
	switch third := ruc[2]; {
	case third < '6':
		return ValidCedula(ruc[:10])
	case third == '6', third == '9':
		return true
	default:
		return false
	}
}
