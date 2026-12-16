import type { SRIEnv } from "osodreamer-sri-xml-signer";
import { queryAuthorization, receiveComprobante } from "./sri-ws";
import { signXades } from "./xades-signer/sign";

export type SignParams = {
	p12Buffer: Uint8Array;
	xmlBuffer: Uint8Array;
	password: string;
};

export type ValidateParams = {
	xmlBuffer: Uint8Array;
	env: SRIEnv;
};

export type AuthorizeParams = {
	accessKey: string;
	env: SRIEnv;
};

export const signerService = {
	sign: ({ p12Buffer, xmlBuffer, password }: SignParams) =>
		Promise.resolve(
			signXades(Buffer.from(xmlBuffer).toString("utf8"), Buffer.from(p12Buffer), password),
		),

	// Own SOAP readers (sri-ws.ts): every SRI mensaje, not only the first.
	validate: ({ xmlBuffer, env }: ValidateParams) => receiveComprobante(xmlBuffer, env),

	authorize: ({ accessKey, env }: AuthorizeParams) => queryAuthorization(accessKey, env),
};
