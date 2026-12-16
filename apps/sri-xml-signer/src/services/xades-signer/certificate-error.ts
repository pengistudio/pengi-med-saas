/**
 * Why a P12 cannot sign. The API maps each code to what the user must do
 * (apps/api sri_document signerErrorCodes), so keep them in sync.
 */
export type CertificateErrorCode =
	| "P12_PASSWORD" // the password does not open the P12
	| "P12_CORRUPT" // not a readable PKCS#12 file
	| "P12_KEY_MISMATCH" // no private key matching a certificate in the file
	| "P12_EXPIRED" // the signing certificate's notAfter has passed
	| "P12_NOT_YET_VALID"; // its notBefore is still ahead

export class CertificateError extends Error {
	constructor(
		readonly code: CertificateErrorCode,
		message: string,
		readonly cause?: unknown,
	) {
		super(message);
		this.name = "CertificateError";
	}
}
