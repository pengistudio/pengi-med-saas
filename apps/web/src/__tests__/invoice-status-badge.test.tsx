import { fireEvent, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { InvoiceStatusBadge } from "@/components/custom/billing/invoice-status-badge";
import { renderWithProviders } from "@/test/test-wrapper";

// Messages are not loaded in tests: useText renders each key as *key*.
describe("InvoiceStatusBadge", () => {
	it("shows the action mapped from the SRI error and the SRI's own text", async () => {
		renderWithProviders(
			<InvoiceStatusBadge
				status="failed"
				errorCode="billing.sri_document.error.sri.52"
				errorMessage={
					"[SRI-ERROR] ERROR EN DIFERENCIAS (ID 52) - a\n[SRI-ERROR] OTRO (ID 99) - b"
				}
			/>,
		);
		fireEvent.click(screen.getByText("*billing.status.failed*"));
		expect(
			await screen.findByText("*billing.sri_document.error.sri.52*"),
		).toBeDefined();
		expect(screen.getByText(/ERROR EN DIFERENCIAS \(ID 52\)/)).toBeDefined();
	});

	it("explains a received document the SRI has not answered and lets the user query it again", async () => {
		const onRetry = vi.fn();
		renderWithProviders(
			<InvoiceStatusBadge
				status="validated"
				errorCode="billing.sri_document.error.authorization_overdue"
				onRetry={onRetry}
			/>,
		);
		fireEvent.click(screen.getByText("*billing.status.validated*"));
		expect(
			await screen.findByText(
				"*billing.sri_document.error.authorization_overdue*",
			),
		).toBeDefined();
		fireEvent.click(screen.getByTitle("*billing.status.retry*"));
		expect(onRetry).toHaveBeenCalledOnce();
	});

	it("keeps a plain badge for a received document without a problem", () => {
		renderWithProviders(<InvoiceStatusBadge status="validated" />);
		expect(screen.getByText("*billing.status.validated*")).toBeDefined();
		expect(screen.queryByTitle("*billing.status.retry*")).toBeNull();
	});
});
