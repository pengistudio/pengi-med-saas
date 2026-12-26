import forge from "node-forge";

// A P12 uses its password in two ways: as characters (the MAC and 3DES/RC2) and
// as bytes (AES, PBES2). forge takes the same string for both and sends one
// byte per character, so an AES file whose password has "ñ" or accents did not
// open with the right password: the standard and OpenSSL use UTF-8 bytes.
// Files written with Latin-1 bytes (OpenSSL in a Latin-1 terminal) exist too.

// The password forge must use for AES while openWithPassword runs (it is
// synchronous); undefined = the one it was given.
let aesPassword: string | undefined;

// @types/node-forge leaves out this internal.
const { pbe } = forge.pki as unknown as {
	pbe: { getCipher(oid: string, params: unknown, password: string): unknown };
};
const forgeGetCipher = pbe.getCipher;
pbe.getCipher = (oid, params, password) =>
	forgeGetCipher(
		oid,
		params,
		oid === forge.pki.oids.pkcs5PBES2 ? (aesPassword ?? password) : password,
	);

function open(
	p12: forge.asn1.Asn1,
	password: string,
	aes?: string,
): forge.pkcs12.Pkcs12Pfx {
	aesPassword = aes;
	try {
		return forge.pkcs12.pkcs12FromAsn1(p12, password);
	} finally {
		aesPassword = undefined;
	}
}

/**
 * Opens a P12 trying the encodings its password may have been written with. An
 * ASCII password has only one. If none opens it, throws the error of the
 * password as given with forge's own encoding.
 */
export function openWithPassword(
	parse: () => forge.asn1.Asn1,
	password: string,
): forge.pkcs12.Pkcs12Pfx {
	// biome-ignore lint/suspicious/noControlCharactersInRegex: the ASCII range
	if (/^[\x00-\x7f]*$/.test(password)) return open(parse(), password);

	// "ñ" can be one character or "n" + "~" (macOS), in the file or as typed.
	const forms = new Set([
		password,
		password.normalize("NFC"),
		password.normalize("NFD"),
	]);
	for (const form of forms) {
		for (const aes of [forge.util.encodeUtf8(form), form]) {
			try {
				return open(parse(), form, aes);
			} catch {
				// Try the next encoding.
			}
		}
	}
	return open(parse(), password);
}
