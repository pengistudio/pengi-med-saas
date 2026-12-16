package cash_models

import (
	"testing"

	sri_services "pengi-med-saas/features/billing/sri/services"
)

// Every cash method maps to a tabla 24 forma de pago, or invoices charged at the
// desk would carry a formaPago the SRI rejects.
func TestMethodSRICodesAreTabla24(t *testing.T) {
	for _, method := range Methods {
		code, ok := MethodSRICodes[method]
		if !ok {
			t.Errorf("method %q has no SRI code", method)
			continue
		}
		if !sri_services.IsPaymentMethod(code) {
			t.Errorf("method %q maps to %q, not a tabla 24 forma de pago", method, code)
		}
	}
}
