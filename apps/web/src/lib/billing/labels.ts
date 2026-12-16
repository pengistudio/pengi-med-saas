/**
 * Labels of SRI codes. Each key is written out (not built from the code) so
 * the @pengi/shared message-keys test checks that it exists.
 */
type TextGet = (key: string) => string;

/** IVA codigoPorcentaje (tabla 17). */
export function ivaLabel(textGet: TextGet, code: string): string {
	switch (code) {
		case "0":
			return textGet("billing.tax.iva.0");
		case "2":
			return textGet("billing.tax.iva.2");
		case "3":
			return textGet("billing.tax.iva.3");
		case "4":
			return textGet("billing.tax.iva.4");
		case "5":
			return textGet("billing.tax.iva.5");
		case "6":
			return textGet("billing.tax.iva.6");
		case "7":
			return textGet("billing.tax.iva.7");
		case "10":
			return textGet("billing.tax.iva.10");
		default:
			return code;
	}
}

/** Forma de pago (tabla 24). */
export function paymentMethodLabel(textGet: TextGet, code: string): string {
	switch (code) {
		case "01":
			return textGet("billing.payment_method.01");
		case "15":
			return textGet("billing.payment_method.15");
		case "16":
			return textGet("billing.payment_method.16");
		case "17":
			return textGet("billing.payment_method.17");
		case "18":
			return textGet("billing.payment_method.18");
		case "19":
			return textGet("billing.payment_method.19");
		case "20":
			return textGet("billing.payment_method.20");
		case "21":
			return textGet("billing.payment_method.21");
		default:
			return code;
	}
}
