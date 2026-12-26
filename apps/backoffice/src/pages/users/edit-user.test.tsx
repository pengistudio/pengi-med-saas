import { fireEvent, screen, waitFor } from "@testing-library/react";
import { Route, Routes } from "react-router";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/test-wrapper";

const mocks = vi.hoisted(() => ({ get: vi.fn(), update: vi.fn() }));
vi.mock("@/api/user-service", () => ({ users: mocks }));
vi.mock("@/components/features/security/user-second-factor-card", () => ({
	UserSecondFactorCard: () => null,
}));

import EditUser from "./edit-user";

async function renderAndSave(password: string) {
	renderWithProviders(
		<Routes>
			<Route path="/users/edit/:id" element={<EditUser />} />
			<Route path="*" element={null} />
		</Routes>,
		{ initialEntries: ["/users/edit/1"] },
	);
	fireEvent.change(
		await screen.findByLabelText(/backoffice\.users\.col\.name/),
		{ target: { value: "Ana María" } },
	);
	fireEvent.change(screen.getByLabelText(/password_new/), {
		target: { value: password },
	});
	fireEvent.click(
		screen.getByRole("button", { name: /backoffice\.common\.save/ }),
	);
}

describe("EditUser", () => {
	beforeEach(() => {
		vi.clearAllMocks();
		mocks.get.mockResolvedValue({
			success: true,
			data: { ID: 1, name: "Ana", user_name: "ana" },
		});
		mocks.update.mockResolvedValue({ success: true, data: {} });
	});

	it("saves with a blank password, leaving it unchanged", async () => {
		await renderAndSave("");
		await waitFor(() => expect(mocks.update).toHaveBeenCalledTimes(1));
		expect(mocks.update.mock.calls[0][1]).toEqual({
			name: "Ana María",
			user_name: "ana",
		});
	});

	it("rejects a new password with spaces", async () => {
		await renderAndSave("una clave larga");
		await waitFor(() =>
			expect(document.querySelectorAll('[aria-invalid="true"]').length).toBe(1),
		);
		expect(mocks.update).not.toHaveBeenCalled();
	});
});
