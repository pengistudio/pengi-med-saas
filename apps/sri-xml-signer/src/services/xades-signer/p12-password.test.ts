import forge from "node-forge";
import { describe, expect, it } from "vitest";
import { extractCertificateData } from "./certificate";

const keys = forge.pki.rsa.generateKeyPair(1024);
const cert = forge.pki.createCertificate();
cert.publicKey = keys.publicKey;
cert.serialNumber = "01";
cert.validity.notBefore = new Date(Date.now() - 60_000);
cert.validity.notAfter = new Date(Date.now() + 3_600_000);
cert.setSubject([{ shortName: "CN", value: "TEST" }]);
cert.setIssuer([{ shortName: "CN", value: "TEST" }]);
cert.sign(keys.privateKey, forge.md.sha1.create());

/** An AES P12 with the MAC of `password` and its key encrypted with `aesPassword`. */
function aesP12(password: string, aesPassword: string): Buffer {
	const { encryptPrivateKeyInfo } = forge.pki;
	forge.pki.encryptPrivateKeyInfo = (key, _password, options) =>
		encryptPrivateKeyInfo(key, aesPassword, options);
	try {
		const p12 = forge.pkcs12.toPkcs12Asn1(keys.privateKey, [cert], password, {
			algorithm: "aes256",
		});
		return Buffer.from(forge.asn1.toDer(p12).getBytes(), "binary");
	} finally {
		forge.pki.encryptPrivateKeyInfo = encryptPrivateKeyInfo;
	}
}

const open = (file: Buffer, password: string) =>
	extractCertificateData(file, password).serialNumber;

describe("AES P12 with a non-ASCII password", () => {
	it.each(["contraseña", "Áéíóü", "clave€", "clave😀"])(
		"opens a file written in UTF-8, typed in either Unicode form: %s",
		(password) => {
			for (const written of [
				password.normalize("NFC"),
				password.normalize("NFD"),
			]) {
				const file = aesP12(written, forge.util.encodeUtf8(written));
				expect(open(file, password.normalize("NFC"))).toBe("1");
				expect(open(file, password.normalize("NFD"))).toBe("1");
			}
		},
	);

	it("still opens a file written in Latin-1", () => {
		expect(open(aesP12("contraseña", "contraseña"), "contraseña")).toBe("1");
	});

	it("tells a wrong password", () => {
		const file = aesP12("contraseña", forge.util.encodeUtf8("contraseña"));
		for (const wrong of ["mañana", "contrasena"]) {
			expect(() => open(file, wrong)).toThrow(
				expect.objectContaining({ code: "P12_PASSWORD" }),
			);
		}
		// The rejected attempts leave nothing behind for the next file.
		expect(open(aesP12("secret", "secret"), "secret")).toBe("1");
	});
});
