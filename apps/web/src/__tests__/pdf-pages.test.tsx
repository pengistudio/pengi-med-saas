import { useMessageStore } from "@pengi/shared";
import { act, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({ getDocument: vi.fn() }));
vi.mock("pdfjs-dist", () => ({
	GlobalWorkerOptions: {},
	getDocument: mocks.getDocument,
}));
vi.mock("pdfjs-dist/build/pdf.worker.min.mjs?url", () => ({
	default: "worker.js",
}));

import PdfPages from "@/components/features/patient-attachments/pdf-pages";

/** A page whose render stays pending until the test settles it. */
function fakePage(width: number, height: number) {
	const renders: {
		cancel: ReturnType<typeof vi.fn>;
		finish: () => void;
		fail: () => void;
	}[] = [];
	return {
		renders,
		cleanup: vi.fn(),
		getViewport: ({ scale }: { scale: number }) => ({
			width: width * scale,
			height: height * scale,
		}),
		render: vi.fn(() => {
			let finish = () => {};
			let fail = () => {};
			const promise = new Promise<void>((resolve, reject) => {
				finish = resolve;
				fail = () => reject(new Error("render"));
			});
			const cancel = vi.fn(() => fail());
			renders.push({ cancel, finish, fail });
			return { promise, cancel };
		}),
	};
}

type FakePage = ReturnType<typeof fakePage>;

/** Opens a document; a null page is one that pdf.js can't open. */
function openDocument(pages: (FakePage | null)[]) {
	const destroy = vi.fn(() => Promise.resolve());
	mocks.getDocument.mockReturnValueOnce({
		destroy,
		promise: Promise.resolve({
			numPages: pages.length,
			getPage: async (n: number) => {
				const page = pages[n - 1];
				if (!page) throw new Error("page");
				return page;
			},
		}),
	});
	return destroy;
}

const observers = new Map<Element, (near: boolean) => void>();
let observerOptions: IntersectionObserverInit | undefined;

class FakeIntersectionObserver {
	private target?: Element;
	constructor(
		private callback: IntersectionObserverCallback,
		options?: IntersectionObserverInit,
	) {
		observerOptions = options;
	}
	observe(target: Element) {
		this.target = target;
		observers.set(target, (isIntersecting) =>
			this.callback(
				[{ isIntersecting } as IntersectionObserverEntry],
				this as unknown as IntersectionObserver,
			),
		);
	}
	disconnect() {
		if (this.target) observers.delete(this.target);
	}
}

const slots = () => [...screen.getByTestId("pdf-pages").children];
const canvases = () => document.querySelectorAll("canvas").length;
const setNear = (index: number, near: boolean) =>
	act(async () => observers.get(slots()[index])?.(near));
const pdf = () => {
	const blob = new Blob(["x"], { type: "application/pdf" });
	// jsdom's Blob has no arrayBuffer.
	blob.arrayBuffer = async () => new ArrayBuffer(1);
	return blob;
};
/** Opens the viewer and, as page 1 is always visible, lets it draw. */
const open = async (firstPage?: FakePage) => {
	const utils = render(<PdfPages blob={pdf()} />);
	await act(async () => {});
	if (firstPage) {
		await setNear(0, true);
		await act(async () => firstPage.renders[0].finish());
	}
	return utils;
};

describe("PdfPages", () => {
	beforeEach(() => {
		mocks.getDocument.mockReset();
		observers.clear();
		vi.stubGlobal("IntersectionObserver", FakeIntersectionObserver);
		useMessageStore.setState({
			messages: {
				"clinical.attachment.viewer.page_error": "Falló la página {page}",
				"clinical.attachment.viewer.error": "Falló el archivo",
				"clinical.attachment.viewer.incomplete": "Faltan páginas",
			},
		} as never);
	});

	it("draws the first page, then reserves the real space of the others without drawing them", async () => {
		const first = fakePage(595, 842);
		const second = fakePage(842, 595);
		openDocument([first, second, fakePage(300, 300)]);
		const { container } = await open();
		await setNear(0, true);
		expect(slots()).toHaveLength(1);
		// Still incomplete, and it says so.
		expect(screen.getAllByLabelText(/viewer.loading/).length).toBe(2);
		await act(async () => first.renders[0].finish());
		expect(
			slots().map((slot) => (slot as HTMLElement).style.aspectRatio),
		).toEqual(["595 / 842", "842 / 595", "300 / 300"]);
		expect(canvases()).toBe(1);
		expect(second.render).not.toHaveBeenCalled();
		expect(screen.queryByLabelText(/viewer.loading/)).toBeNull();
		// The viewer itself scrolls: margins only count against that element.
		expect(observerOptions?.root).toBe(
			container.querySelector(".overflow-auto"),
		);
		expect(screen.queryByRole("alert")).toBeNull();
	});

	it("draws a page when it gets near, frees it when it leaves and draws it again", async () => {
		const page = fakePage(595, 842);
		openDocument([page, fakePage(595, 842)]);
		await open(page);
		expect(canvases()).toBe(1);
		const canvas = document.querySelector("canvas");

		await setNear(0, false);
		expect(canvases()).toBe(0);
		expect(canvas?.width).toBe(0);
		expect(page.cleanup).toHaveBeenCalledTimes(1);

		await setNear(0, true);
		expect(canvases()).toBe(1);
		expect(page.render).toHaveBeenCalledTimes(2);
	});

	it("cancels a page that leaves while drawing, without showing an error", async () => {
		const page = fakePage(595, 842);
		openDocument([page]);
		await open();
		await setNear(0, true);
		await setNear(0, false);
		expect(page.renders[0].cancel).toHaveBeenCalled();
		expect(screen.queryByRole("alert")).toBeNull();
	});

	it("shows the error on a page that can't be opened or drawn and keeps the others", async () => {
		const good = fakePage(595, 842);
		const failing = fakePage(595, 842);
		openDocument([good, null, failing]);
		await open(good);
		for (const index of [1, 2]) await setNear(index, true);
		await act(async () => failing.renders[0].fail());
		expect(slots().map((slot) => slot.textContent)).toEqual([
			"",
			"Falló la página 2",
			"Falló la página 3",
		]);
		expect(slots().map((s) => s.querySelectorAll("canvas").length)).toEqual([
			1, 0, 0,
		]);
		// pdf.js may have dropped pages after the one it couldn't open.
		expect(screen.getAllByRole("alert")[0]).toHaveTextContent("Faltan páginas");
	});

	it("lists the other pages even when the first one can't be drawn", async () => {
		const failing = fakePage(595, 842);
		openDocument([failing, fakePage(595, 842)]);
		await open();
		await setNear(0, true);
		await act(async () => failing.renders[0].fail());
		expect(slots()).toHaveLength(2);
		expect(slots()[0]).toHaveTextContent("Falló la página 1");
	});

	it("marks a page as loading until it is drawn", async () => {
		const page = fakePage(595, 842);
		openDocument([page]);
		await open();
		await setNear(0, true);
		expect(slots()[0].querySelector("svg")).not.toBeNull();
		await act(async () => page.renders[0].finish());
		expect(slots()[0].querySelector("svg")).toBeNull();
	});

	it("shows the file error when the document is damaged", async () => {
		mocks.getDocument.mockReturnValueOnce({
			destroy: vi.fn(),
			promise: Promise.reject(new Error("damaged")),
		});
		await open();
		expect(screen.getByRole("alert")).toHaveTextContent("Falló el archivo");
		expect(slots()).toHaveLength(0);
	});

	it("drops the previous document when another one opens or the viewer closes", async () => {
		const page = fakePage(595, 842);
		const destroyFirst = openDocument([page, fakePage(595, 842)]);
		const { rerender, unmount } = await open();
		await setNear(0, true);

		const destroySecond = openDocument([fakePage(300, 300)]);
		rerender(<PdfPages blob={pdf()} />);
		await act(async () => {});
		expect(page.renders[0].cancel).toHaveBeenCalled();
		expect(destroyFirst).toHaveBeenCalled();
		expect(slots()).toHaveLength(1);
		expect(canvases()).toBe(1);

		unmount();
		expect(destroySecond).toHaveBeenCalled();
	});
});
