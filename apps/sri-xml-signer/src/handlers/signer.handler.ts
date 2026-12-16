import type { Request, Response } from "express";
import type { SRIEnv } from "osodreamer-sri-xml-signer";
import { signerService } from "../services/signer.service";
import { SriVerdictError } from "../services/sri-ws";
import { toBuffer } from "../utils/buffer";
import { logger } from "../utils/logger";

export const signHandler = async (req: Request, res: Response) => {
	const body = req.body as Record<string, unknown>;
	const { password } = body as { password: string };

	// The API sends JSON with base64 p12Buffer/xmlBuffer (SignXML).
	const p12Buf = toBuffer(body.p12Buffer);
	const xmlBuf = toBuffer(body.xmlBuffer);

	if (!password) {
		res.status(400).json({
			data: null,
			error: "Missing password",
			message: "Password is required",
			statusCode: 400,
		});
		return;
	}

	if (p12Buf.length === 0 || xmlBuf.length === 0) {
		res.status(400).json({
			data: "Missing or invalid p12Buffer/xmlBuffer",
			error: "Missing p12 or xml data",
			message: "Datos faltantes",
			statusCode: 400,
		});
		return;
	}

	const p12ForSign = new Uint8Array(p12Buf);
	const xmlForSign = new Uint8Array(xmlBuf);

	logger.info("Signing XML", {
		p12Bytes: p12ForSign.length,
		xmlBytes: xmlForSign.length,
	});

	const signedXml = await signerService.sign({
		p12Buffer: p12ForSign,
		xmlBuffer: xmlForSign,
		password,
	});

	logger.info("Signed XML", { signedBytes: signedXml.length });

	res.json({
		data: { xml: signedXml },
		message: "Operación exitosa",
		statusCode: 200,
	});
};

export const validateHandler = async (req: Request, res: Response) => {
	const sriEnv: SRIEnv = req.params.env === "prod" ? "prod" : "test";
	const { xml } = req.body as {
		xml: Uint8Array | string | number[] | undefined;
	};

	if (!xml) {
		res
			.status(400)
			.json({ status: "INVALID", message: "XML requerido", statusCode: 400 });
		return;
	}

	const xmlBuffer =
		xml instanceof Uint8Array
			? xml
			: typeof xml === "string"
				? new Uint8Array(Buffer.from(xml, "base64"))
				: new Uint8Array(xml);

	logger.info("Validating XML", { xmlBytes: xmlBuffer.length, env: sriEnv });

	try {
		const result = await signerService.validate({ xmlBuffer, env: sriEnv });
		const estado = result?.estado ?? "UNKNOWN";
		const isValid = estado.toUpperCase() === "RECIBIDA";
		const statusCode = isValid ? 200 : 422;

		logger.info("Validation result", { estado, statusCode });

		res
			.status(statusCode)
			.json({ data: { status: estado }, message: result?.mensaje, statusCode });
	} catch (err) {
		const message = err instanceof Error ? err.message : String(err);
		const verdict = err instanceof SriVerdictError ? err : null;

		// SRI already has this key in processing (ID 70, in any mensaje) —
		// treat as received (proceed to authorization)
		if (verdict?.has("70") || message.toUpperCase().includes("EN PROCESAMIENTO")) {
			logger.info("SRI key already in processing, treating as RECIBIDA", {
				env: sriEnv,
			});
			res
				.status(200)
				.json({ data: { status: "RECIBIDA" }, message, statusCode: 200 });
			return;
		}

		logger.warn("SRI validation error", { message, env: sriEnv });
		res.status(422).json({
			data: { status: verdict?.estado ?? "ERROR", mensajes: verdict?.mensajes ?? [] },
			message,
			statusCode: 422,
		});
	}
};

export const authorizeHandler = async (req: Request, res: Response) => {
	const sriEnv: SRIEnv = req.params.env === "prod" ? "prod" : "test";
	const { accessKey } = req.body as { accessKey?: string };

	if (!accessKey) {
		res.status(400).json({
			status: "INVALID",
			message: "Clave de acceso requerida",
			statusCode: 400,
		});
		return;
	}

	try {
		const authorization = await signerService.authorize({
			accessKey,
			env: sriEnv,
		});
		// SriAuthorizationResponse uses `estadoAutorizacion`, not `estado` — a
		// previous version of this handler read the wrong field and always
		// reported failure (422) even on a successful SRI authorization.
		const estado = authorization?.estadoAutorizacion ?? "UNKNOWN";
		const isAuthorized = estado.toUpperCase() === "AUTORIZADO";
		const statusCode = isAuthorized ? 200 : 422;

		res.status(statusCode).json({
			data: { ...authorization, status: estado },
			message: estado,
			statusCode,
		});
	} catch (err) {
		const message = err instanceof Error ? err.message : String(err);
		logger.warn("SRI authorization error", { message, accessKey, env: sriEnv });
		const mensajes = err instanceof SriVerdictError ? err.mensajes : [];
		res.status(422).json({ data: { mensajes }, message, statusCode: 422 });
	}
};
