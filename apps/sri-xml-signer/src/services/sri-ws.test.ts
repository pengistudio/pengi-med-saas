import { describe, expect, it } from "vitest";
import {
	interpretAuthorization,
	interpretReception,
	SriVerdictError,
} from "./sri-ws";

const mensaje = (identificador: string, texto: string) => ({
	identificador,
	mensaje: texto,
	informacionAdicional: `detalle ${identificador}`,
	tipo: "ERROR",
});

const verdictOf = (fn: () => unknown): SriVerdictError => {
	try {
		fn();
	} catch (err) {
		if (err instanceof SriVerdictError) return err;
		throw err;
	}
	throw new Error("no verdict thrown");
};

describe("interpretReception", () => {
	it("accepts RECIBIDA", () => {
		expect(
			interpretReception({
				RespuestaRecepcionComprobante: { estado: "RECIBIDA" },
			}),
		).toEqual({
			estado: "RECIBIDA",
			mensaje: "Comprobante recibido correctamente",
		});
	});

	it("reads a single mensaje", () => {
		const err = verdictOf(() =>
			interpretReception({
				RespuestaRecepcionComprobante: {
					estado: "DEVUELTA",
					comprobantes: {
						comprobante: {
							mensajes: { mensaje: mensaje("35", "ARCHIVO NO CUMPLE") },
						},
					},
				},
			}),
		);
		expect(err.estado).toBe("DEVUELTA");
		expect(err.message).toBe(
			"[SRI-ERROR] ARCHIVO NO CUMPLE (ID 35) - detalle 35",
		);
	});

	it("reads every mensaje of an array, one per line (was SIN_IDENTIFICADOR)", () => {
		const err = verdictOf(() =>
			interpretReception({
				RespuestaRecepcionComprobante: {
					estado: "DEVUELTA",
					comprobantes: {
						comprobante: [
							{
								mensajes: {
									mensaje: [
										mensaje("52", "ERROR EN DIFERENCIAS"),
										mensaje("43", "CLAVE ACCESO REGISTRADA"),
									],
								},
							},
						],
					},
				},
			}),
		);
		expect(err.mensajes.map((m) => m.identificador)).toEqual(["52", "43"]);
		expect(err.has("43")).toBe(true);
		expect(err.message.split("\n")).toEqual([
			"[SRI-ERROR] ERROR EN DIFERENCIAS (ID 52) - detalle 52",
			"[SRI-ERROR] CLAVE ACCESO REGISTRADA (ID 43) - detalle 43",
		]);
	});

	it("fills missing fields and fails without mensajes", () => {
		const err = verdictOf(() =>
			interpretReception({
				RespuestaRecepcionComprobante: {
					estado: "DEVUELTA",
					comprobantes: {
						comprobante: { mensajes: { mensaje: { mensaje: "X" } } },
					},
				},
			}),
		);
		expect(err.message).toBe(
			"[SRI-ERROR] X (ID SIN_IDENTIFICADOR) - Sin información adicional",
		);
		expect(() =>
			interpretReception({
				RespuestaRecepcionComprobante: { estado: "DEVUELTA" },
			}),
		).toThrow("sin mensaje explicativo");
		expect(() => interpretReception({})).toThrow("Respuesta inválida");
	});
});

const raw = (estados: string[]) =>
	`<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><ns2:autorizacionComprobanteResponse xmlns:ns2="http://ec.gob.sri.ws.autorizacion"><RespuestaAutorizacionComprobante><autorizaciones>${estados
		.map(
			(e) =>
				`<autorizacion><estado>${e}</estado><numeroAutorizacion>123</numeroAutorizacion><comprobante>&lt;factura id="comprobante"&gt;&lt;x&gt;${e}&lt;/x&gt;&lt;/factura&gt;</comprobante></autorizacion>`,
		)
		.join(
			"",
		)}</autorizaciones></RespuestaAutorizacionComprobante></ns2:autorizacionComprobanteResponse></soap:Body></soap:Envelope>`;

describe("interpretAuthorization", () => {
	it("returns the AUTORIZADO attempt even when an earlier one was not", () => {
		const result = interpretAuthorization(
			{
				RespuestaAutorizacionComprobante: {
					autorizaciones: {
						autorizacion: [
							{
								estado: "NO AUTORIZADO",
								mensajes: { mensaje: mensaje("39", "FIRMA INVALIDA") },
							},
							{
								estado: "AUTORIZADO",
								numeroAutorizacion: "123",
								ambiente: "PRUEBAS",
								fechaAutorizacion: "2026-12-16T10:00:00-05:00",
							},
						],
					},
				},
			},
			raw(["NO AUTORIZADO", "AUTORIZADO"]),
			"123",
		);
		expect(result.estadoAutorizacion).toBe("AUTORIZADO");
		expect(result.rucEmisor).toBe("123");
		expect(result.comprobanteCrudo).toContain("<estado>AUTORIZADO</estado>");
		expect(result.comprobanteCrudo).toContain('<factura id="comprobante">');
		expect(result.mensajes).toBeNull();
	});

	it("throws every mensaje of a NO AUTORIZADO", () => {
		const err = verdictOf(() =>
			interpretAuthorization(
				{
					RespuestaAutorizacionComprobante: {
						autorizaciones: {
							autorizacion: {
								estado: "NO AUTORIZADO",
								mensajes: {
									mensaje: [
										mensaje("39", "FIRMA INVALIDA"),
										mensaje("65", "FECHA EXTEMPORANEA"),
									],
								},
							},
						},
					},
				},
				raw(["NO AUTORIZADO"]),
				"123",
			),
		);
		expect(err.mensajes.map((m) => m.identificador)).toEqual(["39", "65"]);
	});

	it("reports an undecided or empty answer as such", () => {
		expect(() =>
			interpretAuthorization(
				{
					RespuestaAutorizacionComprobante: {
						autorizaciones: { autorizacion: { estado: "EN PROCESAMIENTO" } },
					},
				},
				raw(["EN PROCESAMIENTO"]),
				"123",
			),
		).toThrow("Estado del comprobante: EN PROCESAMIENTO");
		expect(() =>
			interpretAuthorization(
				{ RespuestaAutorizacionComprobante: {} },
				"",
				"123",
			),
		).toThrow("No se recibió información de autorización");
	});
});
