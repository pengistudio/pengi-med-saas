import type { PDFPageProxy } from "pdfjs-dist";

/** Sent by the worker (see pdf-worker.ts) when it can't read an image. */
export const MISSING_IMAGE = "pengi-missing-image";

/** Whether a pdf.js warning means that an image was left out of a page. */
export function isMissingImageWarning(message: unknown) {
	return /Unable to decode (inline )?image|ignoring XObject/.test(
		String(message),
	);
}

/** Whether a page already drawn has an image that pdf.js could not read. */
export function hasMissingImage(page: PDFPageProxy) {
	for (const [id, data] of page.objs) {
		if (data === null && id.startsWith("img_")) return true;
	}
	return false;
}
