import { fireEvent, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { FollowUpDialog } from "@/components/features/patients/follow-up-dialog";
import { renderWithProviders } from "@/test/test-wrapper";

const updatePatientFollowUp = vi.fn();
vi.mock("@/api/clinical-service", () => ({
	updatePatientFollowUp: (...args: unknown[]) => updatePatientFollowUp(...args),
}));

describe("FollowUpDialog", () => {
	beforeEach(() => {
		updatePatientFollowUp.mockReset();
		updatePatientFollowUp.mockResolvedValue({ success: true, data: { ID: 7 } });
	});

	it("sends enabled and months (none as 0) and reports the saved patient", async () => {
		const onSaved = vi.fn();
		const onOpenChange = vi.fn();
		renderWithProviders(
			<FollowUpDialog
				open
				onOpenChange={onOpenChange}
				patient={{ ID: 7, follow_up_months: null, follow_up_enabled: true }}
				onSaved={onSaved}
			/>,
		);
		fireEvent.click(
			screen.getByRole("button", { name: /dialog\.save|guardar/i }),
		);
		await waitFor(() =>
			expect(updatePatientFollowUp).toHaveBeenCalledWith(7, {
				enabled: true,
				months: 0,
			}),
		);
		await waitFor(() => expect(onSaved).toHaveBeenCalledWith({ ID: 7 }));
		expect(onOpenChange).toHaveBeenCalledWith(false);
	});

	it("sends the stored frequency and a disabled switch", async () => {
		renderWithProviders(
			<FollowUpDialog
				open
				onOpenChange={vi.fn()}
				patient={{ ID: 7, follow_up_months: 6, follow_up_enabled: false }}
			/>,
		);
		fireEvent.click(
			screen.getByRole("button", { name: /dialog\.save|guardar/i }),
		);
		await waitFor(() =>
			expect(updatePatientFollowUp).toHaveBeenCalledWith(7, {
				enabled: false,
				months: 6,
			}),
		);
	});
});
