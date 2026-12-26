import forge from "node-forge";
import { CertificateError } from "./certificate-error";
import "./native-kdf";
import { openWithPassword } from "./p12-password";

export interface CertificateData {
	privateKeyPem: string;
	certificateX509: string;
	certDigestSha1Base64: string;
	issuerName: string;
	serialNumber: string;
	modulus: string;
	exponent: string;
}

// hex → base64 of the raw bytes, with even-length padding (a hex string with
// an odd digit count is not a valid byte sequence — pad a leading zero).
function hexToBase64(hex: string): string {
	const padded = hex.length % 2 === 0 ? hex : `0${hex}`;
	return Buffer.from(padded, "hex").toString("base64");
}

function bigIntegerToBase64(value: forge.jsbn.BigInteger): string {
	return hexToBase64(value.toString(16));
}

interface CaStrategy {
	supports(friendlyName: string): boolean;
	getIssuerName(cert: forge.pki.Certificate): string;
}

function escapeRfc4514(value: string): string {
	let v = value
		.replace(/\\/g, "\\\\")
		.replace(/"/g, '\\"')
		.replace(/,/g, "\\,")
		.replace(/\+/g, "\\+")
		.replace(/;/g, "\\;")
		.replace(/</g, "\\<")
		.replace(/>/g, "\\>")
		.replace(/#/g, "\\#")
		.replace(/=/g, "\\=");
	if (v.startsWith(" ")) v = `\\${v}`;
	if (v.endsWith(" ")) v = `${v.slice(0, -1)}\\ `;
	return v;
}

const OID_TO_RFC4514: Record<string, string> = {
	"2.5.4.6": "C",
	"2.5.4.10": "O",
	"2.5.4.11": "OU",
	"2.5.4.3": "CN",
	"2.5.4.7": "L",
	"2.5.4.8": "ST",
	"2.5.4.9": "STREET",
	"2.5.4.5": "SERIALNUMBER",
	"1.2.840.113549.1.9.1": "E",
};

// A local shape for DN attributes instead of forge's own type name — the
// exact interface name for issuer.attributes[i] varies across
// @types/node-forge versions, but the fields used here (type/shortName/
// name/value) are stable across all of them.
interface DnAttribute {
	type?: string;
	shortName?: string;
	name?: string;
	value?: unknown;
}

function rfc4514AttrName(a: DnAttribute): string {
	return (
		OID_TO_RFC4514[a.type ?? ""] ??
		a.shortName?.toUpperCase() ??
		a.name?.toUpperCase() ??
		a.type ??
		""
	);
}

// ANFAC formats the issuer DN as RFC4514 (escaped, reversed attribute order).
const anfacStrategy: CaStrategy = {
	supports: (friendlyName) => /ANFAC/i.test(friendlyName),
	getIssuerName: (cert) =>
		cert.issuer.attributes
			.slice()
			.reverse()
			.map((a) => `${rfc4514AttrName(a)}=${escapeRfc4514(String(a.value))}`)
			.join(","),
};

// Banco Central and Security Data format the issuer DN as a simple reversed
// shortName=value join.
const shortNameJoinStrategy = (namePattern: RegExp): CaStrategy => ({
	supports: (friendlyName) => namePattern.test(friendlyName),
	getIssuerName: (cert) =>
		cert.issuer.attributes
			.slice()
			.reverse()
			.map((a) => `${a.shortName}=${a.value}`)
			.join(","),
});

const bancoCentralStrategy = shortNameJoinStrategy(/BANCO CENTRAL/i);
const securityDataStrategy = shortNameJoinStrategy(/SECURITY DATA/i);

// Uanataca: reversed join like the others, but attributes with no shortName
// (some OIDs Forge doesn't have a friendly name for) are hex-encoded as a
// DirectoryString (tag 0x0c = UTF8String) instead of dropped.
function hexEncodeUtf8DirectoryString(value: string): string {
	const utf8Bytes = forge.util.encodeUtf8(value);
	const hex = forge.util.bytesToHex(utf8Bytes);
	return `#0c${utf8Bytes.length.toString(16).padStart(2, "0")}${hex}`;
}

const uanatacaStrategy: CaStrategy = {
	supports: (friendlyName) => /UANATACA/i.test(friendlyName),
	getIssuerName: (cert) =>
		cert.issuer.attributes
			.slice()
			.reverse()
			.filter((a) => a.shortName || a.type)
			.map((a) =>
				a.shortName
					? `${a.shortName}=${a.value}`
					: `${a.type}=${hexEncodeUtf8DirectoryString(String(a.value))}`,
			)
			.join(","),
};

const CA_STRATEGIES: CaStrategy[] = [
	bancoCentralStrategy,
	securityDataStrategy,
	uanatacaStrategy,
	anfacStrategy,
];

function resolveIssuerName(cert: forge.pki.Certificate, friendlyName: string): string {
	const strategy = CA_STRATEGIES.find((s) => s.supports(friendlyName));
	if (!strategy) {
		// Fall back to the same simple reversed-join format used by the two
		// most common Ecuadorian CAs rather than throwing — every SRI cert
		// this service has seen resolves via bancoCentral/securityData; this
		// keeps a new/unrecognized CA working instead of hard-failing signing.
		return shortNameJoinStrategy(/.*/).getIssuerName(cert);
	}
	return strategy.getIssuerName(cert);
}

// node-forge's PKCS12 typings (@types/node-forge) are loosely/inconsistently
// typed across versions — using `any` for the raw ASN.1/PKCS12 bag structures
// is deliberate, not a shortcut; forge.pki.Certificate and
// forge.jsbn.BigInteger are the well-typed, stable parts of the surface and
// keep their real types.
// biome-ignore lint/suspicious/noExplicitAny: forge's PKCS12 bag types are unreliable across @types/node-forge versions
type Bag = any;

/** Opens the P12, telling a corrupt file from a wrong password. */
// biome-ignore lint/suspicious/noExplicitAny: forge's PKCS12 bag types are unreliable across @types/node-forge versions
function openP12(p12Buffer: Buffer, password: string): any {
	const parse = () =>
		forge.asn1.fromDer(forge.util.createBuffer(p12Buffer.toString("binary")));
	try {
		parse();
	} catch (err) {
		throw new CertificateError("P12_CORRUPT", "The file is not a readable P12 (PKCS#12)", err);
	}
	try {
		return openWithPassword(parse, password);
	} catch (err) {
		// forge: "PKCS#12 MAC could not be verified. Invalid password?"; a
		// file without MAC fails decrypting its bags with the wrong password.
		const message = err instanceof Error ? err.message : String(err);
		if (/MAC|password|decrypt/i.test(message)) {
			throw new CertificateError("P12_PASSWORD", "The password does not open the P12", err);
		}
		throw new CertificateError("P12_CORRUPT", "The P12 file is damaged", err);
	}
}

// localKeyId of a bag (binary string), "" if absent.
const localKeyId = (bag: Bag): string => bag?.attributes?.localKeyId?.[0] ?? "";

const sameModulus = (key: forge.pki.rsa.PrivateKey, cert: forge.pki.Certificate): boolean =>
	(cert.publicKey as forge.pki.rsa.PublicKey | undefined)?.n?.equals(key.n) ?? false;

/**
 * The private key and its own certificate. PKCS#12 pairs them by localKeyId;
 * the certificate's modulus must also be the key's (a P12 with several keys,
 * or an intermediate CA listed first, would otherwise sign with one key and
 * embed another's certificate: SRI error 39). Without a localKeyId match,
 * pairs are found by modulus. Among several pairs, the certificate with the
 * most extensions wins (the leaf over CA certificates, osodreamer's
 * heuristic).
 */
function pairKeyAndCertificate(
	keyBags: Bag[],
	certBags: Bag[],
): { key: forge.pki.rsa.PrivateKey; cert: forge.pki.Certificate } {
	const pairs: { key: forge.pki.rsa.PrivateKey; cert: forge.pki.Certificate }[] = [];
	for (const keyBag of keyBags) {
		const key = keyBag?.key as forge.pki.rsa.PrivateKey | undefined;
		if (!key?.n) continue;
		const id = localKeyId(keyBag);
		const matching = (bags: Bag[]) => bags.filter((c) => c.cert && sameModulus(key, c.cert));
		// A localKeyId on the wrong certificate (seen in files written by
		// some tools) falls back to every certificate of the file.
		const byId = id ? matching(certBags.filter((c) => localKeyId(c) === id)) : [];
		for (const certBag of byId.length > 0 ? byId : matching(certBags)) {
			pairs.push({ key, cert: certBag.cert });
		}
	}
	if (pairs.length === 0) {
		throw new CertificateError(
			"P12_KEY_MISMATCH",
			"The P12 has no private key matching one of its certificates",
		);
	}
	return pairs.reduce((prev, current) =>
		(current.cert.extensions?.length ?? 0) > (prev.cert.extensions?.length ?? 0) ? current : prev,
	);
}

export function extractCertificateData(
	p12Buffer: Buffer,
	password: string,
	now: Date = new Date(),
): CertificateData {
	const p12 = openP12(p12Buffer, password);

	const keyBags: Bag[] = [
		...(p12.getBags({ bagType: forge.pki.oids.pkcs8ShroudedKeyBag })[
			forge.pki.oids.pkcs8ShroudedKeyBag
		] ?? []),
		...(p12.getBags({ bagType: forge.pki.oids.keyBag })[forge.pki.oids.keyBag] ?? []),
	];
	const certBagList: Bag[] =
		p12.getBags({ bagType: forge.pki.oids.certBag })[forge.pki.oids.certBag] ?? [];
	if (keyBags.length === 0 || certBagList.length === 0) {
		throw new CertificateError(
			"P12_KEY_MISMATCH",
			"The P12 file is missing a private key or certificate",
		);
	}

	// Unchanged on purpose: it picks the issuer DN format (CA_STRATEGIES), and
	// a different DN breaks signatures that work today.
	const friendlyName =
		certBagList[1]?.attributes?.friendlyName?.[0] ??
		certBagList[0]?.cert?.issuer.attributes[2]?.value ??
		"";

	const { key: privateKey, cert: certificate } = pairKeyAndCertificate(keyBags, certBagList);

	if (now < certificate.validity.notBefore) {
		throw new CertificateError(
			"P12_NOT_YET_VALID",
			`The certificate is valid from ${certificate.validity.notBefore.toISOString()}`,
		);
	}
	if (now > certificate.validity.notAfter) {
		throw new CertificateError(
			"P12_EXPIRED",
			`The certificate expired on ${certificate.validity.notAfter.toISOString()}`,
		);
	}

	const certificateX509Der = forge.asn1.toDer(forge.pki.certificateToAsn1(certificate));
	const certificateX509 = forge.util.encode64(certificateX509Der.bytes());
	const certDigestSha1Base64 = forge.util.encode64(
		forge.md.sha1.create().update(certificateX509Der.bytes()).digest().bytes(),
	);
	const serialNumber = new forge.jsbn.BigInteger(
		Array.from(Buffer.from(certificate.serialNumber, "hex")),
	).toString();

	return {
		privateKeyPem: forge.pki.privateKeyToPem(privateKey),
		certificateX509,
		certDigestSha1Base64,
		issuerName: resolveIssuerName(certificate, friendlyName),
		serialNumber,
		modulus: bigIntegerToBase64(privateKey.n),
		exponent: bigIntegerToBase64(privateKey.e),
	};
}
