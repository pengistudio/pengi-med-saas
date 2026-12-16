import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Invoice, InvoiceDetail } from "@/api/billing-service";
import InvoiceListPage from "@/pages/billing/invoice-list";
import { SriNoteListPage } from "@/pages/billing/sri-note-list";
import { CREDIT_NOTE_KIND } from "@/sections/columns/billing/sri-note-columns";
import { CreditNoteForm } from "@/sections/forms/billing/credit-note-form";
import { useRowStore } from "@/store/row-store";
import { useSessionStore } from "@/store/session-store";
import { renderWithProviders } from "@/test/test-wrapper";
import type { EnvironmentWithCompany } from "@/types/user-type";

const api = vi.hoisted(() => ({
	getAllInvoices: vi.fn(),
	getInvoiceById: vi.fn(),
	createCreditNote: vi.fn(),
	processCreditNoteSRI: vi.fn(),
	processInvoiceSRI: vi.fn(),
	deleteInvoice: vi.fn(),
	processMultipleInvoicesSRI: vi.fn(),
	getAllCreditNotes: vi.fn(),
	processSriDocument: vi.fn(),
	processSriDocumentsBatch: vi.fn(),
}));
vi.mock("@/api/billing-service", async (importOriginal) => ({
	...(await importOriginal<typeof import("@/api/billing-service")>()),
	...api,
}));
vi.mock("@/hooks/use-billing-readiness", () => ({
	useBillingReadiness: () => ({
		readiness: { ready: true, environment: "production", checks: [] },
		reload: vi.fn(),
	}),
}));
vi.mock("@/components/features/cash/payment-dialog", () => ({
	PaymentDialog: () => null,
}));

const grant = (permissions: string[]) =>
	useSessionStore.getState().setEnvironment({
		ID: 1,
		name: "Admin",
		role_id: 1,
		company_id: 1,
		enabled_features: JSON.stringify({ cash: false }),
		role: { role: "admin", permissions: permissions.map((ID) => ({ ID })) },
		company: {
			legal_name: "L",
			trade_name: "T",
			plan_code: "basic",
			tenant_id: 1,
			tenant: { name: "t", slug: "t", enabled_features: "{}" },
		},
	} as unknown as EnvironmentWithCompany);

const invoice = (ID: number, status = "authorized") =>
	({
		ID,
		CreatedAt: "2026-12-01T10:00:00Z",
		establishment_code: "001",
		emission_point_code: "001",
		sequential: `00000000${ID}`,
		status,
		total: 30,
		buyer_name: `Cliente ${ID}`,
		buyer_identification: "1710034065",
		patient: null,
		customer: null,
		items: null,
	}) as unknown as Invoice;

const page = <T,>(items: T[]) => ({
	success: true,
	data: { items, total_pages: 1, total: items.length, page: 1 },
});

beforeEach(() => {
	vi.clearAllMocks();
	api.getAllInvoices.mockResolvedValue(page([]));
});
afterEach(() => {
	useSessionStore.getState().clean();
	useRowStore.getState().setRows([]);
});

// Messages are not loaded in tests: useText renders each key as *key*.
describe("CreditNoteForm", () => {
	// One product: 3 billed at $10 without tax, 1 already credited.
	const detail = (remaining_subtotal: number) =>
		({
			...invoice(5),
			items: [
				{
					product_id: 9,
					description: "Consulta",
					quantity: 3,
					unit_price: 10,
					discount: 0,
					tax_percentage: "0",
					tax_code: "2",
					tax_rate: 0,
					ice_tax: 0,
					subtotal: 30,
					tax_amount: 0,
					total: 30,
					credited_quantity: 1,
					remaining_quantity: 2,
				},
			],
			credited_total: 10,
			credited_subtotal: 10,
			remaining_subtotal,
		}) as unknown as InvoiceDetail;

	const renderForm = async (remaining = 20) => {
		grant(["CREATE_BILLING", "SEND_SRI_DOCUMENT"]);
		api.getInvoiceById.mockResolvedValue({
			success: true,
			data: detail(remaining),
		});
		renderWithProviders(
			<MemoryRouter
				initialEntries={[
					{
						pathname: "/billing/credit-notes/create",
						state: { invoice: invoice(5) },
					},
				]}
			>
				<Routes>
					<Route
						path="/billing/credit-notes/create"
						element={<CreditNoteForm />}
					/>
					<Route path="/billing/credit-notes" element={<p>LIST</p>} />
				</Routes>
			</MemoryRouter>,
		);
		// The preselected invoice loads its detail: one line, 2 units left.
		await waitFor(() => expect(api.getInvoiceById).toHaveBeenCalledWith(5));
		const quantity = (await screen.findByRole(
			"spinbutton",
		)) as HTMLInputElement;
		fireEvent.change(
			screen.getByPlaceholderText("*billing.credit_note.reason.placeholder*"),
			{ target: { value: "Devolución" } },
		);
		return quantity;
	};

	const saveAndSend = () =>
		screen.getByRole("button", { name: "*billing.document.save_and_send*" });

	it("creates, sends and returns to the list", async () => {
		api.createCreditNote.mockResolvedValue({ success: true, data: { ID: 77 } });
		api.processCreditNoteSRI.mockResolvedValue({ success: true, data: null });
		const quantity = await renderForm();
		fireEvent.change(quantity, { target: { value: "1" } });
		fireEvent.click(saveAndSend());

		expect(await screen.findByText("LIST")).toBeDefined();
		expect(api.createCreditNote).toHaveBeenCalledWith({
			invoice_id: 5,
			reason: "Devolución",
			items: [{ product_id: 9, quantity: 1 }],
		});
		expect(api.processCreditNoteSRI).toHaveBeenCalledWith(77);
	});

	it("keeps the saved draft and still goes to the list when the send fails", async () => {
		api.createCreditNote.mockResolvedValue({ success: true, data: { ID: 78 } });
		api.processCreditNoteSRI.mockResolvedValue({ success: false, data: null });
		const quantity = await renderForm();
		fireEvent.change(quantity, { target: { value: "2" } });
		fireEvent.click(saveAndSend());

		expect(await screen.findByText("LIST")).toBeDefined();
		expect(api.processCreditNoteSRI).toHaveBeenCalledWith(78);
		expect(api.createCreditNote).toHaveBeenCalledTimes(1);
	});

	it("does not create a note for more units than are left", async () => {
		const quantity = await renderForm();
		fireEvent.change(quantity, { target: { value: "3" } });
		// Submit the form itself: the input's own max check would stop a click first.
		fireEvent.submit(quantity.closest("form") as HTMLFormElement);

		// FieldError shows the key itself when the catalog lacks it (as in tests).
		expect(
			await screen.findByText("billing.credit_note.quantity.over_max"),
		).toBeDefined();
		expect(api.createCreditNote).not.toHaveBeenCalled();
	});

	it("disables saving when the total goes over what is left to credit", async () => {
		const quantity = await renderForm(5);
		fireEvent.change(quantity, { target: { value: "1" } });

		expect(
			await screen.findByText("*billing.credit_note.subtotal.over_remaining*"),
		).toBeDefined();
		expect((saveAndSend() as HTMLButtonElement).disabled).toBe(true);
		expect(
			(
				screen.getByRole("button", {
					name: "*billing.credit_note.save*",
				}) as HTMLButtonElement
			).disabled,
		).toBe(true);
	});
});

const renderPage = (ui: React.ReactElement) =>
	renderWithProviders(<MemoryRouter>{ui}</MemoryRouter>);

const selectAll = async () => {
	const boxes = await screen.findAllByRole("checkbox");
	fireEvent.click(boxes[0]);
};

describe("InvoiceListPage bulk delete", () => {
	it("deletes each draft and lists the ones the API refused (409)", async () => {
		grant(["READ_BILLING", "DELETE_BILLING"]);
		api.getAllInvoices.mockResolvedValue(
			page([invoice(1, "draft"), invoice(2, "draft")]),
		);
		api.deleteInvoice.mockImplementation(async (id: number) =>
			id === 2
				? { success: false, message: "La factura tiene pagos registrados." }
				: { success: true, data: null },
		);
		renderPage(<InvoiceListPage />);
		await screen.findByText("Cliente 1");
		await selectAll();

		fireEvent.click(
			screen.getByRole("button", {
				name: "*table.button.delete.all.selected*",
			}),
		);
		fireEvent.click(
			await screen.findByRole("button", { name: "*form.continue*" }),
		);

		await waitFor(() => expect(api.deleteInvoice).toHaveBeenCalledTimes(2));
		// The confirm dialog may still be closing (modal: the page is aria-hidden).
		const title = await screen.findByText(
			"*billing.invoice.delete.batch.summary*",
		);
		const summary = title.closest('[role="alert"]') as HTMLElement;
		expect(summary).not.toBeNull();
		expect(api.deleteInvoice).toHaveBeenCalledWith(1, {
			notifySuccess: false,
			notifyError: false,
		});
		const refused = summary.querySelectorAll("li");
		expect(refused).toHaveLength(1);
		expect(refused[0].textContent).toBe(
			"001-001-000000002: La factura tiene pagos registrados.",
		);
	});
});

describe("SriNoteListPage batch send", () => {
	const note = (ID: number) => ({
		...invoice(ID, "draft"),
		invoice_id: 1,
		reason: "Devolución",
	});

	const sendSelected = async () => {
		grant(["READ_BILLING", "SEND_SRI_DOCUMENT"]);
		api.getAllCreditNotes.mockResolvedValue(page([note(1), note(2)]));
		renderPage(<SriNoteListPage kind={CREDIT_NOTE_KIND} />);
		await screen.findByText("001-001-000000001");
		await selectAll();
		fireEvent.click(
			screen.getByRole("button", {
				name: "*billing.credit_note.process.selected*",
			}),
		);
		await waitFor(() =>
			expect(api.processSriDocumentsBatch).toHaveBeenCalledWith(
				"credit-notes",
				[1, 2],
			),
		);
	};

	it("lists the notes the batch did not queue, with their reason", async () => {
		api.processSriDocumentsBatch.mockResolvedValue({
			success: true,
			data: {
				queued: 1,
				failed: 1,
				results: [
					{ id: 1, status: "queued" },
					{
						id: 2,
						status: "error",
						message: "billing.sri.error.signature_expired",
						error_code: "E-BILL-010",
					},
				],
			},
		});
		await sendSelected();
		const summary = await screen.findByRole("alert");
		expect(
			within(summary).getByText("*billing.document.batch.send.summary*"),
		).toBeDefined();
		expect(within(summary).getByRole("listitem").textContent).toBe(
			"001-001-000000002: *billing.sri.error.signature_expired*",
		);
	});

	it("says the notes were already authorized when that is all the batch refused", async () => {
		api.processSriDocumentsBatch.mockResolvedValue({
			success: true,
			data: {
				queued: 0,
				failed: 2,
				results: [1, 2].map((id) => ({
					id,
					status: "error",
					message: "billing.invoice.error.already_authorized",
					error_code: "E-BILL-037",
				})),
			},
		});
		await sendSelected();
		expect(
			await screen.findByText(
				"*billing.document.batch.send.already_authorized*",
			),
		).toBeDefined();
		expect(screen.queryByRole("alert")).toBeNull();
	});
});
