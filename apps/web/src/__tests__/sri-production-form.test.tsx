import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { promoteSriProduction } from "@/api/tenant-service";
import { SriProductionForm } from "@/sections/forms/billing/sri-production-form";
import { renderWithProviders } from "@/test/test-wrapper";

vi.mock("@/api/tenant-service", async (importOriginal) => {
	const actual = await importOriginal<typeof import("@/api/tenant-service")>();
	return {
		...actual,
		promoteSriProduction: vi.fn(async () => ({
			success: true,
			data: { environment: "production" },
		})),
	};
});

const promoteMock = vi.mocked(promoteSriProduction);
const RUC = "1790012345001";
const ACTION = "*billing.readiness.production.action*";

// Messages are not loaded in tests: useText renders each key as *key*.
describe("SriProductionForm", () => {
	beforeEach(() => promoteMock.mockClear());

	it("is disabled and lists what is missing until the clinic is eligible", () => {
		renderWithProviders(
			<SriProductionForm
				eligibility={{
					eligible: false,
					missing: ["signature", "authorized_test_document"],
				}}
				taxId={RUC}
				onPromoted={vi.fn()}
			/>,
		);
		expect(
			screen.getByRole("button", { name: ACTION }).hasAttribute("disabled"),
		).toBe(true);
		expect(
			screen.getByText("*billing.readiness.production.missing.signature*"),
		).toBeDefined();
		expect(
			screen.getByText(
				"*billing.readiness.production.missing.authorized_test_document*",
			),
		).toBeDefined();
	});

	it("asks for the RUC typed exactly before moving to production", async () => {
		const user = userEvent.setup();
		const onPromoted = vi.fn();
		renderWithProviders(
			<SriProductionForm
				eligibility={{ eligible: true, missing: [] }}
				taxId={RUC}
				onPromoted={onPromoted}
			/>,
		);
		await user.click(screen.getByRole("button", { name: ACTION }));
		const dialog = await screen.findByRole("dialog");
		expect(
			within(dialog).getByText(
				"*billing.readiness.production.dialog.irreversible*",
			),
		).toBeDefined();

		const input = within(dialog).getByRole("textbox");
		await user.type(input, "1790012345");
		await user.click(within(dialog).getByRole("button", { name: ACTION }));
		await waitFor(() =>
			expect(
				screen.getAllByText(
					/billing\.readiness\.production\.dialog\.confirm_mismatch/,
				).length,
			).toBeGreaterThan(0),
		);
		expect(promoteMock).not.toHaveBeenCalled();

		await user.clear(input);
		await user.type(input, RUC);
		await user.click(within(dialog).getByRole("button", { name: ACTION }));
		await waitFor(() => expect(promoteMock).toHaveBeenCalledWith(RUC));
		await waitFor(() => expect(onPromoted).toHaveBeenCalled());
	});
});
