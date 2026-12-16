import type { Server } from "node:http";
import type { AddressInfo } from "node:net";
import forge from "node-forge";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import app from "../app";

// The HTTP contract the API's Go client (core/utils/sri-client.go) relies on.
let server: Server;
let baseURL: string;

beforeAll(async () => {
	server = await new Promise<Server>((resolve) => {
		const s = app.listen(0, () => resolve(s));
	});
	baseURL = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
});

afterAll(() => new Promise<void>((resolve) => server.close(() => resolve())));

function buildTestP12(): { buffer: Buffer; password: string } {
	const keys = forge.pki.rsa.generateKeyPair(1024);
	const cert = forge.pki.createCertificate();
	cert.publicKey = keys.publicKey;
	cert.serialNumber = "01";
	cert.validity.notBefore = new Date();
	cert.validity.notAfter = new Date(Date.now() + 24 * 60 * 60 * 1000);
	const attrs = [{ shortName: "CN", value: "ROUTES TEST" }];
	cert.setSubject(attrs);
	cert.setIssuer(attrs);
	cert.sign(keys.privateKey, forge.md.sha256.create());
	const password = "test-password";
	const asn1 = forge.pkcs12.toPkcs12Asn1(keys.privateKey, [cert], password, {
		algorithm: "3des",
	});
	return {
		buffer: Buffer.from(forge.asn1.toDer(asn1).getBytes(), "binary"),
		password,
	};
}

const xml =
	'<factura id="comprobante" version="1.1.0"><infoTributaria><ambiente>1</ambiente></infoTributaria></factura>';

const postJson = (path: string, body: unknown) =>
	fetch(`${baseURL}${path}`, {
		method: "POST",
		headers: { "Content-Type": "application/json" },
		body: JSON.stringify(body),
	});

describe("routes", () => {
	it("no longer exposes /generate (the API builds the XML)", async () => {
		const res = await postJson("/generate", { factura: {} });
		expect(res.status).toBe(404);
		expect(await res.json()).toMatchObject({ status: "NOT_FOUND" });
	});

	it("answers /health", async () => {
		const res = await fetch(`${baseURL}/health`);
		expect(res.status).toBe(200);
	});
});

describe("POST /sign", () => {
	it("signs the Go client's JSON shape (base64 buffers)", async () => {
		const p12 = buildTestP12();
		// encoding/json marshals []byte as base64, which is what SignXML sends.
		const res = await postJson("/sign", {
			p12Buffer: p12.buffer.toString("base64"),
			password: p12.password,
			xmlBuffer: Buffer.from(xml).toString("base64"),
		});
		expect(res.status).toBe(200);
		const body = (await res.json()) as { data: { xml: string } };
		expect(body.data.xml).toContain("<ds:Signature");
		expect(body.data.xml).toContain('id="comprobante"');
	});

	it("rejects a request without password", async () => {
		const res = await postJson("/sign", {
			p12Buffer: Buffer.from("p12").toString("base64"),
			xmlBuffer: Buffer.from(xml).toString("base64"),
		});
		expect(res.status).toBe(400);
		expect(await res.json()).toMatchObject({ error: "Missing password" });
	});

	it("rejects a request without the files", async () => {
		const res = await postJson("/sign", { password: "x" });
		expect(res.status).toBe(400);
	});
});
