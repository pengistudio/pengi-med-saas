import { fireEvent, screen, waitFor } from "@testing-library/react";
import type React from "react";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import CatalogItemList from "@/pages/billing/catalog-item-list";
import CustomerList from "@/pages/billing/customer-list";
import { useRowStore } from "@/store/row-store";
import { useSessionStore } from "@/store/session-store";
import { renderWithProviders } from "@/test/test-wrapper";
import type { EnvironmentWithCompany } from "@/types/user-type";

const api = vi.hoisted(() => ({
	getAllCatalogItems: vi.fn(),
	deleteCatalogItem: vi.fn(),
	getCustomers: vi.fn(),
	deleteCustomer: vi.fn(),
}));
vi.mock("@/api/billing-service", async (importOriginal) => ({
	...(await importOriginal<typeof import("@/api/billing-service")>()),
	...api,
}));

const page = {
	success: true,
	data: { items: [{ ID: 11 }, { ID: 22 }], total_pages: 1, total: 2, page: 1 },
};

beforeEach(() => {
	vi.clearAllMocks();
	api.getAllCatalogItems.mockResolvedValue(page);
	api.getCustomers.mockResolvedValue(page);
	api.deleteCatalogItem.mockResolvedValue({ success: true });
	api.deleteCustomer.mockResolvedValue({ success: true });
	useSessionStore.getState().setEnvironment({
		enabled_features: "{}",
		role: { role: "admin", permissions: [{ ID: "DELETE_BILLING" }] },
		company: { tenant: { enabled_features: "{}" } },
	} as unknown as EnvironmentWithCompany);
});
afterEach(() => {
	useSessionStore.getState().clean();
	useRowStore.getState().setRows([]);
});

describe("bulk delete", () => {
	it.each<[string, () => React.ReactNode, ReturnType<typeof vi.fn>]>([
		["catalog items", CatalogItemList, api.deleteCatalogItem],
		["customers", CustomerList, api.deleteCustomer],
	])("deletes the selected %s by ID", async (_name, List, remove) => {
		renderWithProviders(
			<MemoryRouter>
				<List />
			</MemoryRouter>,
		);
		await waitFor(() =>
			expect(screen.getAllByRole("checkbox").length).toBeGreaterThan(2),
		);
		fireEvent.click(screen.getAllByRole("checkbox")[0]); // select all
		fireEvent.click(
			await screen.findByRole("button", {
				name: /table\.button\.delete\.all\.selected/,
			}),
		);
		fireEvent.click(
			await screen.findByRole("button", { name: /form\.continue/ }),
		);

		await waitFor(() => expect(remove).toHaveBeenCalledTimes(2));
		expect(remove.mock.calls).toEqual([[11], [22]]);
	});
});
