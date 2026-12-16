/**
 * Ecuadorian identification numbers, validated exactly as the API does
 * (apps/api/core/ecid and billing/sri/services/buyer-identification.go):
 * stricter here would refuse what the API accepts, looser would let the API
 * refuse it after the user filled the whole form.
 */

/**
 * An Ecuadorian cédula: 10 digits, province 01–24 or 30, third digit below 6,
 * and the modulo-10 check digit (ecid.ValidCedula).
 */
export function isValidCedula(id: string): boolean {
	if (!/^\d{10}$/.test(id)) return false;
	const province = Number(id.slice(0, 2));
	if ((province < 1 || province > 24) && province !== 30) return false;
	if (Number(id[2]) >= 6) return false;
	let sum = 0;
	for (let i = 0; i < 9; i++) {
		let digit = Number(id[i]);
		if (i % 2 === 0) {
			digit *= 2;
			if (digit > 9) digit -= 9;
		}
		sum += digit;
	}
	return (10 - (sum % 10)) % 10 === Number(id[9]);
}

/**
 * A RUC as the SRI XSD defines numeroRuc: 10 digits followed by 001. The API
 * (config.ValidRUC) does not verify its check digit, so neither does this.
 */
export const isValidRuc = (id: string): boolean => /^\d{10}001$/.test(id);

/**
 * The RUC a company declares as issuer, as the API checks it when it changes
 * (ecid.ValidIssuerRUC): the RUC shape, province 01–24 or 30, third digit
 * 0–5 (natural person), 6 (public entity) or 9 (sociedad), and for a natural
 * person a valid cédula in its first ten digits. The módulo-11 digit of
 * sociedades and public entities is not verified, like the API.
 */
export function isValidIssuerRuc(id: string): boolean {
	if (!isValidRuc(id)) return false;
	const province = Number(id.slice(0, 2));
	if ((province < 1 || province > 24) && province !== 30) return false;
	const third = Number(id[2]);
	if (third < 6) return isValidCedula(id.slice(0, 10));
	return third === 6 || third === 9;
}

/** A passport number: 5–20 letters or digits, already uppercased. */
export const isValidPassport = (value: string): boolean =>
	/^[A-Z0-9]{5,20}$/.test(value);

/** The identification of Consumidor Final: never a real buyer's. */
export const FINAL_CONSUMER_IDENTIFICATION = "9999999999999";

/** Longest identification a billing customer may have. */
export const CUSTOMER_IDENTIFICATION_MAX_LENGTH = 20;

/**
 * A billing customer's (trimmed) identification
 * (ValidateCustomerIdentification): never Consumidor Final's; 10 digits must
 * be a valid cédula; 13 digits must end in 001 (RUC); anything else is a
 * passport or foreign id of up to 20 characters without spaces.
 */
export function isValidCustomerIdentification(id: string): boolean {
	if (
		id === "" ||
		id === FINAL_CONSUMER_IDENTIFICATION ||
		id.length > CUSTOMER_IDENTIFICATION_MAX_LENGTH ||
		/\s/.test(id)
	)
		return false;
	if (/^\d{10}$/.test(id)) return isValidCedula(id);
	if (/^\d{13}$/.test(id)) return id.endsWith("001");
	return true;
}
