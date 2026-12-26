import forge from "node-forge";
import { describe, expect, it } from "vitest";
import { extractCertificateData } from "./certificate";

const internals = forge as unknown as {
	options: { usePureJavaScript: boolean };
	pkcs5: { pbkdf2: (...args: unknown[]) => string };
	pkcs12: { generateKey: (...args: unknown[]) => forge.util.ByteBuffer };
	pki: {
		pbe: { generatePkcs12Key: (...args: unknown[]) => forge.util.ByteBuffer };
	};
};

/** Runs `fn` with forge's JavaScript derivation, the reference. */
function inForge<T>(fn: () => T): T {
	internals.options.usePureJavaScript = true;
	try {
		return fn();
	} finally {
		internals.options.usePureJavaScript = false;
	}
}

type DigestName = "sha1" | "sha256" | "sha384" | "sha512";
const DIGESTS: DigestName[] = ["sha1", "sha256", "sha384", "sha512"];
// Longer than a hash block, a byte above 0x7f, and a character above 0xff
// (which forge does not encode, so it must stay in forge).
const PASSWORDS = ["secret", "x".repeat(150), "contraseña", "clave€", ""];

describe.each(DIGESTS)("native key derivation (%s)", (name) => {
	it.each(PASSWORDS)("derives the same bytes as forge for %j", (password) => {
		const salt = forge.util.hexToBytes("00ff80017f0a0d20");
		for (const iterations of [1, 2, 50]) {
			// 70 bytes: more than one block of every digest.
			for (const length of [5, 24, 70]) {
				const pbkdf2 = () =>
					internals.pkcs5.pbkdf2(
						password,
						salt,
						iterations,
						length,
						forge.md[name].create(),
					);
				expect(pbkdf2()).toBe(inForge(pbkdf2));

				for (const kdf of [
					internals.pkcs12.generateKey,
					internals.pki.pbe.generatePkcs12Key,
				]) {
					const derive = () =>
						kdf(
							password,
							forge.util.createBuffer(salt),
							3,
							iterations,
							length,
							forge.md[name].create(),
						).toHex();
					expect(derive()).toBe(inForge(derive));
				}
			}
		}
	});
});

function p12(algorithm: "3des" | "aes256", password: string): Buffer {
	const keys = forge.pki.rsa.generateKeyPair(1024);
	const cert = forge.pki.createCertificate();
	cert.publicKey = keys.publicKey;
	cert.serialNumber = "01";
	cert.validity.notBefore = new Date(Date.now() - 60_000);
	cert.validity.notAfter = new Date(Date.now() + 3_600_000);
	const attrs = [{ shortName: "CN", value: "TEST" }];
	cert.setSubject(attrs);
	cert.setIssuer(attrs);
	cert.sign(keys.privateKey, forge.md.sha1.create());
	const asn1 = forge.pkcs12.toPkcs12Asn1(keys.privateKey, [cert], password, {
		algorithm,
		count: 2048,
	});
	return Buffer.from(forge.asn1.toDer(asn1).getBytes(), "binary");
}

/** Hashes computed by forge's JavaScript SHA-1 while `fn` runs. */
function forgeHashes(fn: () => unknown): number {
	const { create } = forge.md.sha1;
	let count = 0;
	forge.md.sha1.create = () => {
		const md = create();
		const { digest } = md;
		md.digest = () => {
			count++;
			return digest();
		};
		return md;
	};
	try {
		fn();
	} finally {
		forge.md.sha1.create = create;
	}
	return count;
}

describe.each(["3des", "aes256"] as const)("opening a %s P12", (algorithm) => {
	it("gives the same certificate as forge without its JavaScript hashes", () => {
		const file = inForge(() => p12(algorithm, "secret"));
		const open = () => extractCertificateData(file, "secret");
		expect(open()).toEqual(inForge(open));
		expect(forgeHashes(() => inForge(open))).toBeGreaterThan(2048);
		// A few remain (the MAC itself, certificate fingerprints), none per iteration.
		expect(forgeHashes(open)).toBeLessThan(50);
	});
});
