import { isValidCedula, isValidPassport } from "@pengi/shared";

/**
 * The kind of identity document typed in the patient form. UI only: the
 * patient stores just `document`; the SRI infers cédula vs passport from it.
 */
export const PATIENT_DOCUMENT_TYPES = ["cedula", "passport"] as const;
export type PatientDocumentType = (typeof PATIENT_DOCUMENT_TYPES)[number];

/** The document as stored: no spaces or dashes, a passport uppercased. */
export const normalizePatientDocument = (
	type: PatientDocumentType,
	value: string,
) => {
	const compact = value.replace(/[\s-]/g, "");
	return type === "passport" ? compact.toUpperCase() : compact;
};

/** A cédula with its check digit, or a 5–20 character passport. */
export const isValidPatientDocument = (
	type: PatientDocumentType,
	value: string,
) => {
	const normalized = normalizePatientDocument(type, value);
	return type === "cedula"
		? isValidCedula(normalized)
		: isValidPassport(normalized);
};

/** The type to preselect when editing: 10 digits is a cédula, anything else a passport. */
export const inferPatientDocumentType = (
	document: string | null | undefined,
): PatientDocumentType =>
	/^\d{10}$/.test((document ?? "").replace(/[\s-]/g, ""))
		? "cedula"
		: "passport";
