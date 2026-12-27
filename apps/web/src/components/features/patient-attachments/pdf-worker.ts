// The pdf.js worker, plus a message when an image can't be read. pdf.js leaves
// a gap in the page and only says so in the worker's console: an image used as
// a mask, common in black and white scans, leaves no other trace.
import "pdfjs-dist/build/pdf.worker.min.mjs";
import { isMissingImageWarning, MISSING_IMAGE } from "./pdf-missing-image";

const warn = console.warn;
console.warn = (...args: unknown[]) => {
	warn(...args);
	// pdf.js ignores messages that aren't in its own format.
	if (isMissingImageWarning(args[0])) self.postMessage(MISSING_IMAGE);
};
