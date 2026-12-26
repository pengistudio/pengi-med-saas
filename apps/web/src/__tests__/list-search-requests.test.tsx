import { act, fireEvent, screen } from "@testing-library/react";
import type * as React from "react";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import CatalogItemList from "@/pages/billing/catalog-item-list";
import CreditNoteListPage from "@/pages/billing/credit-note-list";
import CustomerList from "@/pages/billing/customer-list";
import DebitNoteListPage from "@/pages/billing/debit-note-list";
import InvoiceListPage from "@/pages/billing/invoice-list";
import Clinical from "@/pages/clincal/patient/patient-list";
import { useClinicalListStore } from "@/store/clinical-list-store";
import { renderWithProviders } from "@/test/test-wrapper";

const api = vi.hoisted(() => ({
	getAllInvoices: vi.fn(),
	getAllCreditNotes: vi.fn(),
	getAllDebitNotes: vi.fn(),
	getCustomers: vi.fn(),
	getAllCatalogItems: vi.fn(),
	getAllPatientsWithLastFollowUp: vi.fn(),
}));
vi.mock("@/api/billing-service", async (importOriginal) => ({
	...(await importOriginal<typeof import("@/api/billing-service")>()),
	...api,
}));
vi.mock("@/api/clinical-service", async (importOriginal) => ({
	...(await importOriginal<typeof import("@/api/clinical-service")>()),
	getAllPatientsWithLastFollowUp: api.getAllPatientsWithLastFollowUp,
}));
vi.mock("@/hooks/use-billing-readiness", () => ({
	useBillingReadiness: () => ({ readiness: null, reload: vi.fn() }),
}));
vi.mock("@/components/features/doctors/doctor-notices", () => ({
	RegisterDoctorNotice: () => null,
}));

const wait = (ms: number) =>
	act(async () => {
		await vi.advanceTimersByTimeAsync(ms);
	});

const page = (total_pages: number) => ({
	success: true,
	data: { items: [], total: 0, total_pages },
});

const screens: [string, React.ComponentType, ReturnType<typeof vi.fn>][] = [
	["patients", Clinical, api.getAllPatientsWithLastFollowUp],
	["invoices", InvoiceListPage, api.getAllInvoices],
	["credit notes", CreditNoteListPage, api.getAllCreditNotes],
	["debit notes", DebitNoteListPage, api.getAllDebitNotes],
	["customers", CustomerList, api.getCustomers],
	["catalog items", CatalogItemList, api.getAllCatalogItems],
];

describe.each(screens)("%s search", (_, Page, list) => {
	beforeEach(() => {
		vi.useFakeTimers();
		vi.clearAllMocks();
		useClinicalListStore.setState({ patientSearch: "", patientPage: 1 });
	});
	afterEach(() => vi.useRealTimers());

	const type = (value: string) =>
		fireEvent.change(screen.getByRole("textbox"), { target: { value } });
	const renderPage = () =>
		renderWithProviders(
			<MemoryRouter>
				<Page />
			</MemoryRouter>,
		);

	it("sends one request per word, 400 ms after the last key", async () => {
		list.mockResolvedValue(page(1));
		renderPage();
		await wait(1000);
		expect(list).toHaveBeenCalledOnce();

		for (let i = 1; i <= 10; i++) {
			type("consultora".slice(0, i));
			await wait(100);
		}
		await wait(299);
		expect(list).toHaveBeenCalledOnce();
		await wait(1);
		expect(list).toHaveBeenCalledTimes(2);
		expect(list.mock.lastCall?.[0]).toMatchObject({
			search: "consultora",
			page: 1,
		});
		await wait(2000);
		expect(list).toHaveBeenCalledTimes(2);
	});

	it("ignores a slow answer to an earlier search", async () => {
		list.mockResolvedValueOnce(page(1));
		renderPage();
		await wait(0);

		// "a" answers with 7 pages after "ab" has answered with 3.
		const later = (pages: number, ms: number) => () =>
			new Promise((resolve) => setTimeout(() => resolve(page(pages)), ms));
		list.mockImplementationOnce(later(7, 3000));
		list.mockImplementationOnce(later(3, 100));
		type("a");
		await wait(400);
		type("ab");
		await wait(400);
		await wait(100);
		const shown = document.body.textContent;
		expect(shown).toContain("*table.pagination.of*3");
		await wait(5000);
		expect(list).toHaveBeenCalledTimes(3);
		expect(document.body.textContent).toBe(shown);
	});
});
