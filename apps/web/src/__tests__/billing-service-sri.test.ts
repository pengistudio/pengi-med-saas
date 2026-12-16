import { beforeEach, describe, expect, it, vi } from "vitest";

const client = vi.hoisted(() => {
	const ok = (data: unknown = null) =>
		Promise.resolve({ status: 200, data: { code: 200, message: "ok", data } });
	return {
		get: vi.fn(() => ok()),
		post: vi.fn(() =>
			ok({
				queued: 1,
				failed: 1,
				results: [
					{ id: 4, status: "queued" },
					{ id: 5, status: "error", message: "billing.x" },
				],
			}),
		),
		put: vi.fn(() => ok()),
		patch: vi.fn(() => ok()),
		delete: vi.fn(() => ok()),
	};
});
vi.mock("@/api", () => ({
	apiWithTenant: client,
	api: client,
	noAuthApi: client,
}));
vi.mock("sonner", () => ({
	toast: { success: vi.fn(), error: vi.fn(), warning: vi.fn() },
}));

import {
	getInvoiceById,
	processMultipleInvoicesSRI,
	processSriDocumentsBatch,
} from "@/api/billing-service";

describe("billing-service SRI batch and detail", () => {
	beforeEach(() => {
		for (const fn of Object.values(client)) fn.mockClear();
	});

	it.each(["credit-notes", "debit-notes"] as const)(
		"sends %s in one batch request",
		async (path) => {
			const res = await processSriDocumentsBatch(path, [4, 5]);
			expect(client.post).toHaveBeenCalledTimes(1);
			expect(client.post).toHaveBeenCalledWith(
				`/billing/${path}/sri/process-batch`,
				{ id_list: [4, 5] },
				expect.anything(),
			);
			expect(res.success && res.data.failed).toBe(1);
		},
	);

	it("keeps the invoice batch on its route", async () => {
		await processMultipleInvoicesSRI([1]);
		expect(client.post).toHaveBeenCalledWith(
			"/billing/invoices/sri/process-batch",
			{ id_list: [1] },
			expect.anything(),
		);
	});

	it("loads the invoice detail by id", async () => {
		await getInvoiceById(12);
		expect(client.get).toHaveBeenCalledWith(
			"/billing/invoices/12",
			expect.anything(),
		);
	});
});
