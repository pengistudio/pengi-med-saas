import { screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { describe, expect, it, vi } from "vitest";
import { RecentInvoicesCard } from "@/sections/dashboard/recent-invoices-card";
import { renderWithProviders } from "@/test/test-wrapper";

const api = vi.hoisted(() => ({
	getAllInvoices: vi.fn(),
	processInvoiceSRI: vi.fn(),
}));
vi.mock("@/api/billing-service", () => api);

const invoice = (ID: number, over: Record<string, unknown>) => ({
	ID,
	CreatedAt: "2026-12-01T10:00:00Z",
	establishment_code: "001",
	emission_point_code: "001",
	sequential: `00000000${ID}`,
	status: "authorized",
	total: 10,
	buyer_name: "",
	buyer_identification: "",
	patient: null,
	customer: null,
	...over,
});

// Messages are not loaded in tests: useText renders each key as *key*.
describe("RecentInvoicesCard", () => {
	it("names the customer of an invoice without patient; Consumidor Final only when it is one", async () => {
		api.getAllInvoices.mockResolvedValue({
			success: true,
			data: {
				items: [
					invoice(1, {
						buyer_name: "Laboratorios Andinos S.A.",
						buyer_identification: "1790012345001",
					}),
					invoice(2, { customer: { name: "Clínica Norte" } }),
					invoice(3, {
						buyer_name: "CONSUMIDOR FINAL",
						buyer_identification: "9999999999999",
					}),
				],
				total_pages: 1,
			},
		});
		renderWithProviders(
			<MemoryRouter>
				<RecentInvoicesCard canRetry={false} />
			</MemoryRouter>,
		);
		expect(await screen.findByText("Laboratorios Andinos S.A.")).toBeDefined();
		expect(screen.getByText("Clínica Norte")).toBeDefined();
		expect(
			screen.getAllByText("*billing.invoice.final_consumer*"),
		).toHaveLength(1);
	});
});
