import { useText } from "@pengi/shared";
import { Loader2 } from "lucide-react";
import type {
	PDFDocumentLoadingTask,
	PDFPageProxy,
	PDFWorker,
} from "pdfjs-dist";
import jbig2Url from "pdfjs-dist/wasm/jbig2.wasm?url";
import openjpegUrl from "pdfjs-dist/wasm/openjpeg.wasm?url";
import React from "react";
import { hasMissingImage, MISSING_IMAGE } from "./pdf-missing-image";
import workerUrl from "./pdf-worker?worker&url";

interface PdfPagesProps {
	blob: Blob;
}

/** A page with its own size; `proxy` is null when pdf.js could not open it. */
interface PageSlot {
	proxy: PDFPageProxy | null;
	width: number;
	height: number;
	/** Called when a draw of the page ends, well or not. */
	onSettled?: () => void;
}

const A4 = { width: 595, height: 842 };

/** Scanned images pdf.js decodes with WebAssembly: JBIG2 and fax, JPEG 2000. */
const DECODERS: Record<string, string> = {
	"jbig2.wasm": jbig2Url,
	"openjpeg.wasm": openjpegUrl,
};

/** Hands pdf.js a decoder from our own origin, only when a PDF needs it. */
class DecoderFactory {
	async fetch({ filename }: { filename: string }) {
		const url = DECODERS[filename];
		const res = url ? await fetch(url) : null;
		if (!res?.ok) throw new Error(`No decoder: ${filename}`);
		return new Uint8Array(await res.arrayBuffer());
	}
}

/** Pages this far from the visible area (in viewer heights) stay drawn. */
const NEARBY_MARGIN = "100% 0px";

/**
 * Shows every page of a PDF, scaled to the container width. Each page reserves
 * its real space from the start, but only the ones near the visible area hold a
 * canvas: a long scan would otherwise take gigabytes of memory.
 * No scripts, annotations or text layers: pdf.js only draws the pages.
 * Loaded lazily (see attachment-viewer) so pdf.js stays out of the main bundle.
 */
export default function PdfPages({ blob }: PdfPagesProps) {
	const { textGet } = useText();
	const scrollerRef = React.useRef<HTMLDivElement>(null);
	const [slots, setSlots] = React.useState<PageSlot[]>([]);
	const [status, setStatus] = React.useState<"loading" | "ready" | "error">(
		"loading",
	);
	const [missingImage, setMissingImage] = React.useState(false);

	React.useEffect(() => {
		let cancelled = false;
		let task: PDFDocumentLoadingTask | null = null;
		let worker: PDFWorker | null = null;
		setSlots([]);
		setMissingImage(false);
		setStatus("loading");

		(async () => {
			try {
				const pdfjs = await import("pdfjs-dist");
				pdfjs.GlobalWorkerOptions.workerSrc = workerUrl;
				const data = await blob.arrayBuffer();
				if (cancelled) return;
				worker = new pdfjs.PDFWorker();
				await worker.promise;
				if (cancelled) return;
				worker.port.addEventListener("message", (event: MessageEvent) => {
					if (!cancelled && event.data === MISSING_IMAGE) setMissingImage(true);
				});
				task = pdfjs.getDocument({
					data,
					worker,
					BinaryDataFactory: DecoderFactory,
				});
				const doc = await task.promise;
				const openPage = async (n: number): Promise<PageSlot> => {
					try {
						const proxy = await doc.getPage(n);
						const { width, height } = proxy.getViewport({ scale: 1 });
						return { proxy, width, height };
					} catch {
						return { proxy: null, ...A4 };
					}
				};
				// The first page is drawn before asking for the others, which would
				// slow it down. They are only added below it, so nothing moves.
				const first = await openPage(1);
				if (cancelled) return;
				await new Promise<void>((resolve) => {
					if (first.proxy) first.onSettled = resolve;
					else resolve();
					setSlots([first]);
				});
				if (cancelled) return;
				const rest = await Promise.all(
					Array.from({ length: doc.numPages - 1 }, (_, i) => openPage(i + 2)),
				);
				if (cancelled) return;
				setSlots([first, ...rest]);
				setStatus("ready");
			} catch {
				if (!cancelled) setStatus("error");
			}
		})();

		return () => {
			cancelled = true;
			// pdf.js only stops the workers it creates itself. It needs this one to
			// free the document first.
			void Promise.resolve(task?.destroy()).finally(() => worker?.destroy());
		};
	}, [blob]);

	return (
		<div className="flex h-full w-full flex-col">
			{/* pdf.js drops the pages after one it can't open: say so at all times. */}
			{slots.some((slot) => !slot.proxy) && (
				<p role="alert" className="border-b p-2 text-center text-sm">
					{textGet("clinical.attachment.viewer.incomplete")}
				</p>
			)}
			{missingImage && (
				<p role="alert" className="border-b p-2 text-center text-sm">
					{textGet("clinical.attachment.viewer.missing_image")}
				</p>
			)}
			<div ref={scrollerRef} className="min-h-0 flex-1 overflow-auto p-2">
				{status === "error" && (
					<p
						role="alert"
						className="py-8 text-center text-sm text-muted-foreground"
					>
						{textGet("clinical.attachment.viewer.error")}
					</p>
				)}
				<div data-testid="pdf-pages">
					{slots.map((slot, index) => (
						<PdfPage
							key={index}
							slot={slot}
							number={index + 1}
							scrollerRef={scrollerRef}
						/>
					))}
				</div>
				{status === "loading" && (
					<div className="flex justify-center py-8">
						<Loader2
							className="h-6 w-6 animate-spin text-muted-foreground"
							aria-label={textGet("clinical.attachment.viewer.loading")}
						/>
					</div>
				)}
			</div>
		</div>
	);
}

interface PdfPageProps {
	slot: PageSlot;
	number: number;
	scrollerRef: React.RefObject<HTMLDivElement | null>;
}

/** Draws its page while it is near the visible area and frees it when it isn't. */
const PdfPage = React.memo(function PdfPage({
	slot,
	number,
	scrollerRef,
}: PdfPageProps) {
	const { textGet } = useText();
	const { proxy, width, height, onSettled } = slot;
	const slotRef = React.useRef<HTMLDivElement>(null);
	// A document opens at its first page: draw it without waiting for the observer.
	const [near, setNear] = React.useState(number === 1);
	const [status, setStatus] = React.useState<"loading" | "ready" | "error">(
		proxy ? "loading" : "error",
	);
	const [missingImage, setMissingImage] = React.useState(false);

	React.useEffect(() => {
		const element = slotRef.current;
		if (!element) return;
		const observer = new IntersectionObserver(
			(entries) => setNear(entries[entries.length - 1].isIntersecting),
			{ root: scrollerRef.current, rootMargin: NEARBY_MARGIN },
		);
		observer.observe(element);
		return () => observer.disconnect();
	}, [scrollerRef]);

	React.useEffect(() => {
		const element = slotRef.current;
		if (!element || !proxy || !near) return;
		let cancelled = false;
		setStatus("loading");
		const pixelRatio = window.devicePixelRatio || 1;
		const viewport = proxy.getViewport({
			scale: ((element.clientWidth || 800) / width) * pixelRatio,
		});
		const canvas = document.createElement("canvas");
		canvas.width = viewport.width;
		canvas.height = viewport.height;
		canvas.className = "h-full w-full";
		element.appendChild(canvas);
		const task = proxy.render({ canvas, viewport });
		task.promise
			.then(
				() => {
					if (cancelled) return;
					setMissingImage(hasMissingImage(proxy));
					setStatus("ready");
				},
				() => {
					if (cancelled) return;
					// A half-drawn page must not pass for a complete one.
					canvas.remove();
					setStatus("error");
				},
			)
			.then(onSettled);

		return () => {
			cancelled = true;
			task.cancel();
			canvas.remove();
			// Safari keeps the memory of a detached canvas until it is emptied.
			canvas.width = 0;
			canvas.height = 0;
			// Decoded images of the page; pdf.js waits for the render to stop.
			proxy.cleanup();
		};
	}, [near, proxy, width, onSettled]);

	return (
		<>
			{/* Above the page, so it doesn't cover what could be drawn. */}
			{missingImage && (
				<p role="alert" className="p-2 text-center text-sm">
					{textGet("clinical.attachment.viewer.page_missing_image", {
						page: number,
					})}
				</p>
			)}
			<div
				ref={slotRef}
				className="relative mb-3 w-full bg-white shadow"
				style={{ aspectRatio: `${width} / ${height}` }}
			>
				{near && status === "loading" && (
					<div className="absolute inset-0 flex items-center justify-center">
						<Loader2
							className="h-6 w-6 animate-spin text-muted-foreground"
							aria-label={textGet("clinical.attachment.viewer.loading")}
						/>
					</div>
				)}
				{status === "error" && (
					<p
						role="alert"
						className="absolute inset-0 flex items-center justify-center p-4 text-center text-sm text-muted-foreground"
					>
						{textGet("clinical.attachment.viewer.page_error", { page: number })}
					</p>
				)}
			</div>
		</>
	);
});
