import { fireEvent, screen, waitFor } from "@testing-library/react";
import { Route, Routes } from "react-router";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/test-wrapper";

const mocks = vi.hoisted(() => ({ updateCompanyUser: vi.fn() }));
vi.mock("@/api/company-service", async (importOriginal) => ({
	...(await importOriginal<typeof import("@/api/company-service")>()),
	companies: {
		get: async () => ({ success: true, data: { trade_name: "Norte" } }),
	},
	getRoles: async () => ({ success: true, data: [{ ID: 2, role: "admin" }] }),
	getCompanyUsers: async () => ({
		success: true,
		data: [
			{
				user_id: 9,
				user_name: "ana",
				email: "ana@x.com",
				role_id: 2,
				role_name: "admin",
				owned_companies: 1,
				max_owned_companies: 1,
			},
		],
	}),
	updateCompanyUser: mocks.updateCompanyUser,
}));

import CompanyUsers from "./company-users";

async function saveMaxCompanies(value: string) {
	renderWithProviders(
		<Routes>
			<Route path="/companies/:id/users" element={<CompanyUsers />} />
		</Routes>,
		{ initialEntries: ["/companies/5/users"] },
	);
	await screen.findByText("ana");
	fireEvent.click(
		document.querySelector(".lucide-pencil")?.closest("button") as Element,
	);
	fireEvent.change(await screen.findByRole("spinbutton"), {
		target: { value },
	});
	fireEvent.click(
		screen.getByRole("button", { name: /backoffice\.company_users\.save/ }),
	);
}

describe("CompanyUsers", () => {
	beforeEach(() => {
		vi.clearAllMocks();
		mocks.updateCompanyUser.mockResolvedValue({ success: true, data: {} });
	});

	it("saves a new maximum of owned companies", async () => {
		await saveMaxCompanies("2");
		await waitFor(() =>
			expect(mocks.updateCompanyUser).toHaveBeenCalledWith("5", 9, {
				max_owned_companies: 2,
			}),
		);
	});

	it.each(["", "-1", "1.5"])("rejects %j", async (value) => {
		await saveMaxCompanies(value);
		await waitFor(() =>
			expect(screen.getByRole("spinbutton").getAttribute("aria-invalid")).toBe(
				"true",
			),
		);
		expect(mocks.updateCompanyUser).not.toHaveBeenCalled();
	});
});
