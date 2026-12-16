import forge from "node-forge";
import { describe, expect, it } from "vitest";
import { extractCertificateData } from "./certificate";
import { CertificateError } from "./certificate-error";

const DAY = 24 * 60 * 60 * 1000;
const attrs = (cn: string) => [
	{ shortName: "C", value: "EC" },
	{ shortName: "O", value: "TEST" },
	{ shortName: "CN", value: cn },
];

// Small keys: these tests check pairing, not cryptographic strength.
function certFor(
	keys: forge.pki.rsa.KeyPair,
	serial: string,
	{
		from = new Date(Date.now() - DAY),
		to = new Date(Date.now() + 365 * DAY),
		extensions = 0,
	} = {},
) {
	const cert = forge.pki.createCertificate();
	cert.publicKey = keys.publicKey;
	cert.serialNumber = serial;
	cert.validity.notBefore = from;
	cert.validity.notAfter = to;
	cert.setSubject(attrs("SECURITY DATA TEST CA"));
	cert.setIssuer(attrs("SECURITY DATA TEST CA"));
	const all = [
		{ name: "basicConstraints", cA: false },
		{ name: "keyUsage", digitalSignature: true, nonRepudiation: true },
		{ name: "extKeyUsage", emailProtection: true },
	];
	if (extensions > 0) cert.setExtensions(all.slice(0, extensions));
	cert.sign(keys.privateKey, forge.md.sha1.create());
	return cert;
}

const der = (asn1: forge.asn1.Asn1) =>
	Buffer.from(forge.asn1.toDer(asn1).getBytes(), "binary");

type Asn1 = forge.asn1.Asn1;

/** The ContentInfos of a PFX's AuthenticatedSafe, and where they live. */
function authSafeOf(pfx: Asn1): { octet: Asn1; contents: Asn1[] } {
	const contentInfo = (pfx.value as Asn1[])[1];
	const explicit = (contentInfo.value as Asn1[])[1];
	const octet = (explicit.value as Asn1[])[0];
	return {
		octet,
		contents: forge.asn1.fromDer(octet.value as string).value as Asn1[],
	};
}

/**
 * A P12 with two identities, each key with its own localKeyId, merged from
 * two single-identity P12s (forge writes one key per file). Without MAC, so
 * the merge stays valid.
 */
function twoIdentityP12(
	identities: {
		keys: forge.pki.rsa.KeyPair;
		cert: forge.pki.Certificate;
		id: string;
	}[],
	password: string,
): Buffer {
	const pfxs = identities.map(({ keys, cert, id }) =>
		forge.pkcs12.toPkcs12Asn1(keys.privateKey, [cert], password, {
			algorithm: "3des",
			localKeyId: id,
			useMac: false,
		}),
	);
	const merged = pfxs.flatMap((pfx) => authSafeOf(pfx).contents);
	const base = pfxs[0];
	authSafeOf(base).octet.value = forge.asn1
		.toDer(
			forge.asn1.create(
				forge.asn1.Class.UNIVERSAL,
				forge.asn1.Type.SEQUENCE,
				true,
				merged,
			),
		)
		.getBytes();
	return der(base);
}

function p12(
	keys: forge.pki.rsa.KeyPair,
	certs: forge.pki.Certificate[],
	password: string,
	localKeyId?: string,
) {
	return der(
		forge.pkcs12.toPkcs12Asn1(keys.privateKey, certs, password, {
			algorithm: "3des",
			...(localKeyId ? { localKeyId } : {}),
		}),
	);
}

const modulusOf = (key: forge.pki.rsa.PrivateKey) => {
	const hex = key.n.toString(16);
	return Buffer.from(hex.length % 2 === 0 ? hex : `0${hex}`, "hex").toString(
		"base64",
	);
};

const codeOf = (fn: () => unknown): string | undefined => {
	try {
		fn();
	} catch (err) {
		return err instanceof CertificateError
			? err.code
			: `not a CertificateError: ${err}`;
	}
	return undefined;
};

describe("extractCertificateData pairing", () => {
	it("pairs the key with its own certificate, not the one with most extensions", () => {
		const signer = forge.pki.rsa.generateKeyPair(1024);
		const ca = forge.pki.rsa.generateKeyPair(1024);
		// The chain lists a CA certificate with more extensions than the leaf.
		const leaf = certFor(signer, "01", { extensions: 1 });
		const caCert = certFor(ca, "02", { extensions: 3 });
		const data = extractCertificateData(
			p12(signer, [caCert, leaf], "pw"),
			"pw",
		);
		expect(data.serialNumber).toBe("1");
		expect(data.modulus).toBe(modulusOf(signer.privateKey));
	});

	it("keeps the single-identity output (the leaf with its key)", () => {
		const keys = forge.pki.rsa.generateKeyPair(1024);
		const leaf = certFor(keys, "05", { extensions: 2 });
		const data = extractCertificateData(p12(keys, [leaf], "pw", "leaf"), "pw");
		expect(data.serialNumber).toBe("5");
		expect(data.modulus).toBe(modulusOf(keys.privateKey));
		expect(data.issuerName).toContain("SECURITY DATA TEST CA");
	});

	it("refuses a P12 whose key matches none of its certificates", () => {
		const keys = forge.pki.rsa.generateKeyPair(1024);
		const other = forge.pki.rsa.generateKeyPair(1024);
		const buf = p12(keys, [certFor(other, "03")], "pw");
		expect(codeOf(() => extractCertificateData(buf, "pw"))).toBe(
			"P12_KEY_MISMATCH",
		);
	});

	it("signs with a key and the certificate of that same key in a multi-key P12", () => {
		const a = forge.pki.rsa.generateKeyPair(1024);
		const b = forge.pki.rsa.generateKeyPair(1024);
		// Key b comes first and cert a has the most extensions: the old code
		// took keyBags[0] (b) and embedded cert a, a signature the SRI refuses.
		const buf = twoIdentityP12(
			[
				{ keys: b, cert: certFor(b, "0b", { extensions: 1 }), id: "id-b" },
				{ keys: a, cert: certFor(a, "0a", { extensions: 3 }), id: "id-a" },
			],
			"pw",
		);
		const keyBags = forge.pkcs12
			.pkcs12FromAsn1(forge.asn1.fromDer(buf.toString("binary")), "pw")
			.getBags({ bagType: forge.pki.oids.pkcs8ShroudedKeyBag })[
			forge.pki.oids.pkcs8ShroudedKeyBag
		];
		expect(keyBags?.length).toBe(2);
		expect(
			keyBags?.[0]?.key &&
				modulusOf(keyBags[0].key as forge.pki.rsa.PrivateKey),
		).toBe(modulusOf(b.privateKey));

		const data = extractCertificateData(buf, "pw");
		expect(data.serialNumber).toBe("10"); // cert a (0x0a)
		expect(data.modulus).toBe(modulusOf(a.privateKey));
		const signingKey = forge.pki.privateKeyFromPem(
			data.privateKeyPem,
		) as forge.pki.rsa.PrivateKey;
		expect(modulusOf(signingKey)).toBe(modulusOf(a.privateKey));
	});
});

describe("extractCertificateData causes", () => {
	const keys = forge.pki.rsa.generateKeyPair(1024);

	it("tells a wrong password", () => {
		const buf = p12(keys, [certFor(keys, "01")], "right");
		expect(codeOf(() => extractCertificateData(buf, "wrong"))).toBe(
			"P12_PASSWORD",
		);
	});

	it("tells a file that is not a P12", () => {
		expect(
			codeOf(() =>
				extractCertificateData(Buffer.from("not a p12 at all"), "pw"),
			),
		).toBe("P12_CORRUPT");
	});

	it("tells an expired certificate", () => {
		const cert = certFor(keys, "01", {
			from: new Date(Date.now() - 400 * DAY),
			to: new Date(Date.now() - DAY),
		});
		expect(
			codeOf(() => extractCertificateData(p12(keys, [cert], "pw"), "pw")),
		).toBe("P12_EXPIRED");
	});

	it("tells a certificate not valid yet", () => {
		const cert = certFor(keys, "01", {
			from: new Date(Date.now() + 10 * DAY),
			to: new Date(Date.now() + 400 * DAY),
		});
		expect(
			codeOf(() => extractCertificateData(p12(keys, [cert], "pw"), "pw")),
		).toBe("P12_NOT_YET_VALID");
	});
});
