// @vitest-environment node
import { readFile } from "node:fs/promises";
import { createRequire } from "node:module";
import path from "node:path";
import { getDocument } from "pdfjs-dist/legacy/build/pdf.mjs";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
	hasMissingImage,
	isMissingImageWarning,
} from "@/components/features/patient-attachments/pdf-missing-image";

// Runs the real pdf.js: the viewer relies on how it reports an image it can't
// read, which isn't documented. If an update changes that, this must fail.

const wasmDir = path.join(
	path.dirname(
		createRequire(import.meta.url).resolve("pdfjs-dist/package.json"),
	),
	"wasm",
);
class Decoders {
	async fetch({ filename }: { filename: string }) {
		return new Uint8Array(await readFile(path.join(wasmDir, filename)));
	}
}
class NoDecoders {
	async fetch() {
		throw new Error("offline");
	}
}

// Made-up images: an 8x8 JPEG 2000 and a 16x16 JBIG2, both black.
const JPX = Buffer.from(
	"/0//UQApAAAAAAAIAAAACAAAAAAAAAAAAAAACAAAAAgAAAAAAAAAAAABBwEB/1IADAAAAAEAAAQEAAH/XAAEQED/ZAAlAAFDcmVhdGVkIGJ5IE9wZW5KUEVHIHZlcnNpb24gMi41LjT/kAAKAAAAAAAWAAH/k9+AKBFQVKNv/9k=",
	"base64",
);
const JBIG2 = Buffer.from(
	"AAAAADAAAQAAABMAAAAQAAAAEAAAAAAAAAAAAQAAAAAAASYAAQAAACIAAAAQAAAAEAAAAAAAAAAAAAAD//3/Av7+/v8eOIrED/+s",
	"base64",
);
const JPX_IMAGE =
	"/Width 8/Height 8/Filter/JPXDecode/ColorSpace/DeviceGray/BitsPerComponent 8";
const JBIG2_SIZE = "/Width 16/Height 16/Filter/JBIG2Decode/BitsPerComponent 1";
const JBIG2_IMAGE = `${JBIG2_SIZE}/ColorSpace/DeviceGray`;
const JBIG2_MASK = `${JBIG2_SIZE}/ImageMask true`;

/** A one-page PDF that draws the image, or an empty page without one. */
function pdf(dict?: string, image: Buffer = Buffer.alloc(0)) {
	const content = dict ? "q 100 0 0 100 0 0 cm /I Do Q" : "";
	const parts = [
		"%PDF-1.7\n1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n",
		"2 0 obj<</Type/Pages/Count 1/Kids[3 0 R]>>endobj\n",
		"3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 100 100]/Contents 4 0 R/Resources<</XObject<</I 5 0 R>>>>>>endobj\n",
		`4 0 obj<</Length ${content.length}>>stream\n${content}\nendstream endobj\n`,
		`5 0 obj<</Type/XObject/Subtype/Image${dict ?? ""}/Length ${image.length}>>stream\n`,
		image,
		"\nendstream endobj\ntrailer<</Root 1 0 R>>\n%%EOF",
	];
	return new Uint8Array(Buffer.concat(parts.map((part) => Buffer.from(part))));
}

/** What the viewer would find out about the page. */
async function inspect(data: Uint8Array, BinaryDataFactory: object = Decoders) {
	const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
	const log = vi.spyOn(console, "log").mockImplementation(() => {});
	const task = getDocument({ data, BinaryDataFactory });
	const page = await (await task.promise).getPage(1);
	const { argsArray } = await page.getOperatorList();
	for (const id of argsArray.flat()) {
		if (typeof id === "string" && id.startsWith("img_"))
			await new Promise((resolve) => page.objs.get(id, resolve));
	}
	const result = {
		page: hasMissingImage(page),
		file: [...warn.mock.calls, ...log.mock.calls].some(([message]) =>
			isMissingImageWarning(message),
		),
	};
	await task.destroy();
	return result;
}

describe("images pdf.js can't read", () => {
	afterEach(() => vi.restoreAllMocks());

	// First: without a real worker, a decoder stays loaded for the next tests.
	it("reports the image when its decoder doesn't load", async () => {
		expect(await inspect(pdf(JPX_IMAGE, JPX), NoDecoders)).toEqual({
			page: true,
			file: true,
		});
	});

	it.each([
		["JPEG 2000", pdf(JPX_IMAGE, JPX)],
		["JBIG2", pdf(JBIG2_IMAGE, JBIG2)],
		["JBIG2 mask", pdf(JBIG2_MASK, JBIG2)],
		["blank page", pdf()],
	])("doesn't warn about a readable file: %s", async (_name, data) => {
		expect(await inspect(data)).toEqual({ page: false, file: false });
	});

	it.each([
		["JPEG 2000", pdf(JPX_IMAGE, JPX.subarray(0, 60))],
		["JBIG2", pdf(JBIG2_IMAGE, JBIG2.subarray(0, 20))],
	])("reports a damaged image on its page: %s", async (_name, data) => {
		expect(await inspect(data)).toEqual({ page: true, file: true });
	});

	it("reports a damaged mask, which leaves no trace on the page", async () => {
		const data = pdf(JBIG2_MASK, JBIG2.subarray(0, 20));
		expect(await inspect(data)).toEqual({ page: false, file: true });
	});
});
