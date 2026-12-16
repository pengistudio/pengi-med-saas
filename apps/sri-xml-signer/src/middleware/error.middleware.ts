import type { NextFunction, Request, Response } from "express";
import { CertificateError } from "../services/xades-signer/certificate-error";
import { logger } from "../utils/logger";

export const asyncHandler =
	(fn: (req: Request, res: Response, next: NextFunction) => Promise<void>) =>
	(req: Request, res: Response, next: NextFunction) =>
		fn(req, res, next).catch(next);

// eslint-disable-next-line @typescript-eslint/no-unused-vars
export const errorMiddleware = (
	err: Error,
	_req: Request,
	res: Response,
	_next: NextFunction,
) => {
	// A P12 that cannot sign: the API tells the user why (wrong password,
	// corrupt file, expired...) by its code, so it is not an internal error.
	if (err instanceof CertificateError) {
		logger.warn("Certificate refused", { code: err.code, message: err.message });
		res.status(422).json({
			status: "ERROR",
			code: err.code,
			message: err.message,
			statusCode: 422,
		});
		return;
	}
	logger.error("Unhandled error", { message: err.message, stack: err.stack });
	res.status(500).json({
		status: "ERROR",
		message: "Internal server error",
		error: err.message,
		statusCode: 500,
	});
};
