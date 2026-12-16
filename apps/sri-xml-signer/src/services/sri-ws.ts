import { DOMParser, XMLSerializer } from "@xmldom/xmldom";
import type { SRIEnv } from "osodreamer-sri-xml-signer";
import { createClientAsync } from "soap";

/**
 * The SRI's offline reception and authorization web services. Replaces the
 * library's validateXml/authorizeXml, which read only the first <mensaje> (and
 * at reception none at all when the SRI sends several, reporting
 * "SIN_IDENTIFICADOR"): here every mensaje reaches the API, structured and in
 * the error text. Same SOAP client and endpoints as the library.
 */

export const SRI_URLS: Record<
	SRIEnv,
	{ recepcion: string; autorizacion: string }
> = {
	test: {
		recepcion:
			"https://celcer.sri.gob.ec/comprobantes-electronicos-ws/RecepcionComprobantesOffline?wsdl",
		autorizacion:
			"https://celcer.sri.gob.ec/comprobantes-electronicos-ws/AutorizacionComprobantesOffline?wsdl",
	},
	prod: {
		recepcion:
			"https://cel.sri.gob.ec/comprobantes-electronicos-ws/RecepcionComprobantesOffline?wsdl",
		autorizacion:
			"https://cel.sri.gob.ec/comprobantes-electronicos-ws/AutorizacionComprobantesOffline?wsdl",
	},
};

/** One <mensaje> of an SRI answer. */
export interface SriMessage {
	identificador: string;
	mensaje: string;
	informacionAdicional: string;
	tipo: string;
}

/**
 * The SRI's verdict against a comprobante (DEVUELTA at reception, NO
 * AUTORIZADO / RECHAZADA at authorization). Its message lists every mensaje
 * as "[SRI-tipo] mensaje (ID nn) - informacionAdicional", one per line: the
 * API reads the identifiers from it.
 */
export class SriVerdictError extends Error {
	constructor(
		readonly estado: string,
		readonly mensajes: SriMessage[],
	) {
		super(mensajes.map(formatSriMessage).join("\n"));
		this.name = "SriVerdictError";
	}

	has(identificador: string): boolean {
		return this.mensajes.some((m) => m.identificador === identificador);
	}
}

export function formatSriMessage(m: SriMessage): string {
	return `[SRI-${m.tipo}] ${m.mensaje} (ID ${m.identificador}) - ${m.informacionAdicional}`;
}

// The SOAP client hands back one object or an array for repeated elements.
const asArray = <T>(value: T | T[] | null | undefined): T[] =>
	value == null ? [] : Array.isArray(value) ? value : [value];

const text = (value: unknown, fallback: string): string =>
	value == null || value === "" ? fallback : String(value);

/** Every <mensaje> under a <mensajes>, normalized. */
export function readMessages(mensajes: unknown): SriMessage[] {
	const container = mensajes as { mensaje?: unknown } | null | undefined;
	return asArray(
		container?.mensaje as Record<string, unknown> | Record<string, unknown>[],
	).map((m) => ({
		identificador: text(m?.identificador, "SIN_IDENTIFICADOR"),
		mensaje: text(m?.mensaje, "Mensaje no disponible"),
		informacionAdicional: text(
			m?.informacionAdicional,
			"Sin información adicional",
		),
		tipo: text(m?.tipo, "ERROR"),
	}));
}

export interface ReceptionResult {
	estado: string;
	mensaje: string;
}

/**
 * Reads validarComprobante's answer: RECIBIDA, or a SriVerdictError with the
 * mensajes of every comprobante in it.
 */
export function interpretReception(result: unknown): ReceptionResult {
	const respuesta = (
		result as { RespuestaRecepcionComprobante?: Record<string, unknown> }
	)?.RespuestaRecepcionComprobante;
	if (!respuesta) {
		throw new Error(
			"Respuesta inválida del SRI (sin 'respuestaRecepcionComprobante')",
		);
	}
	const comprobantes = asArray(
		(respuesta.comprobantes as { comprobante?: unknown } | undefined)
			?.comprobante as Record<string, unknown> | Record<string, unknown>[],
	);
	const mensajes = comprobantes.flatMap((c) => readMessages(c?.mensajes));
	const estado = text(respuesta.estado, "");
	if (estado !== "RECIBIDA") {
		if (mensajes.length > 0) throw new SriVerdictError(estado, mensajes);
		throw new Error(
			"Comprobante no recibido y sin mensaje explicativo del SRI",
		);
	}
	return {
		estado,
		mensaje: mensajes[0]?.mensaje ?? "Comprobante recibido correctamente",
	};
}

/** What the API reads from an AUTORIZADO answer (utils.SriAuthorizationResponse). */
export interface AuthorizationResult {
	claveAcceso: string;
	estadoAutorizacion: string;
	comprobante: unknown;
	comprobanteCrudo: string;
	/** The library's name for numeroAutorizacion; kept for the API's decoder. */
	rucEmisor: string;
	fechaAutorizacion: unknown;
	ambiente: unknown;
	mensajes: SriMessage[] | null;
}

/**
 * Reads autorizacionComprobante's answer. The SRI lists every attempt made
 * with the key; an AUTORIZADO one wins, else the first decides. rawResponse is
 * the SOAP body, from which the authorized <autorizacion> is taken verbatim
 * (comprobante parsed into child nodes, as the library did).
 */
export function interpretAuthorization(
	result: unknown,
	rawResponse: string,
	claveAcceso: string,
): AuthorizationResult {
	const respuesta = (
		result as { RespuestaAutorizacionComprobante?: Record<string, unknown> }
	)?.RespuestaAutorizacionComprobante;
	const autorizaciones = asArray(
		(respuesta?.autorizaciones as { autorizacion?: unknown } | undefined)
			?.autorizacion as Record<string, unknown> | Record<string, unknown>[],
	);
	if (autorizaciones.length === 0) {
		throw new Error("No se recibió información de autorización del SRI");
	}
	const authorizedIndex = autorizaciones.findIndex(
		(a) => a?.estado === "AUTORIZADO",
	);
	const index = Math.max(authorizedIndex, 0); // none authorized: the first decides
	const autorizacion = autorizaciones[index];
	const estado = text(autorizacion.estado, "");
	const mensajes = readMessages(autorizacion.mensajes);
	if (estado === "AUTORIZADO") {
		return {
			claveAcceso: text(autorizacion.claveAcceso, claveAcceso),
			estadoAutorizacion: estado,
			comprobante: autorizacion.comprobante,
			comprobanteCrudo: extractAutorizacionXml(rawResponse, index),
			rucEmisor: text(autorizacion.numeroAutorizacion, ""),
			fechaAutorizacion: autorizacion.fechaAutorizacion,
			ambiente: autorizacion.ambiente,
			mensajes: mensajes.length > 0 ? mensajes : null,
		};
	}
	if (
		(estado === "NO AUTORIZADO" || estado === "RECHAZADA") &&
		mensajes.length > 0
	) {
		throw new SriVerdictError(estado, mensajes);
	}
	// "EN PROCESAMIENTO", or a decision without mensajes.
	throw new Error(`Estado del comprobante: ${estado}`);
}

const unescapeXml = (s: string) =>
	s
		.replace(/&lt;/g, "<")
		.replace(/&gt;/g, ">")
		.replace(/&amp;/g, "&")
		.replace(/&quot;/g, '"')
		.replace(/&apos;/g, "'");

/** The index-th <autorizacion> of the SOAP body, its comprobante parsed. */
export function extractAutorizacionXml(rawResponse: string, index = 0): string {
	const dom = new DOMParser().parseFromString(rawResponse, "text/xml");
	const autorizacion = dom.getElementsByTagName("autorizacion")[index];
	if (!autorizacion) {
		throw new Error("No se encontró <autorizacion> en la respuesta SOAP.");
	}
	const comprobanteNode = autorizacion.getElementsByTagName("comprobante")[0];
	if (comprobanteNode?.textContent) {
		const comprobanteXml = unescapeXml(comprobanteNode.textContent);
		comprobanteNode.textContent = "";
		const parsed = new DOMParser().parseFromString(
			comprobanteXml,
			"text/xml",
		).documentElement;
		if (parsed) comprobanteNode.appendChild(parsed);
	}
	return new XMLSerializer().serializeToString(autorizacion);
}

export async function receiveComprobante(
	xml: Uint8Array,
	env: SRIEnv,
): Promise<ReceptionResult> {
	const client = await createClientAsync(SRI_URLS[env].recepcion);
	let result: unknown;
	try {
		[result] = await client.validarComprobanteAsync({
			xml: Buffer.from(xml).toString("base64"),
		});
	} catch (error) {
		throw new Error(
			`Error SOAP al validar comprobante: ${(error as Error).message}`,
		);
	}
	return interpretReception(result);
}

export async function queryAuthorization(
	claveAcceso: string,
	env: SRIEnv,
): Promise<AuthorizationResult> {
	const client = await createClientAsync(SRI_URLS[env].autorizacion);
	const [result, rawResponse] = await client.autorizacionComprobanteAsync({
		claveAccesoComprobante: claveAcceso,
	});
	return interpretAuthorization(result, rawResponse, claveAcceso);
}
