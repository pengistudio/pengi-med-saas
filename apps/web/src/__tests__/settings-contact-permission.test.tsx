import { screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { PERMISSIONS } from "@/lib/constants";
import SettingsPage from "@/pages/settings/settings-page";
import { useSessionStore } from "@/store/session-store";
import { renderWithProviders } from "@/test/test-wrapper";

const mocks = vi.hoisted(() => ({
	getClinicContact: vi.fn(),
	updateClinicContact: vi.fn(),
	uploadLogo: vi.fn(),
	getLogo: vi.fn(),
}));
vi.mock("@/api/tenant-service", () => mocks);

const render = (permissions: string[]) => {
	useSessionStore.setState({
		environment: {
			id: 1,
			name: "Admin",
			role: "admin",
			role_id: 1,
			company_id: 1,
			legal_name: "Clinic",
			trade_name: "Clinic",
			plan_code: "pro",
			tenant_id: 1,
			tenant_name: "Clinic",
			tenant_slug: "clinic",
			permissions,
		},
	});
	renderWithProviders(
		<MemoryRouter>
			<SettingsPage />
		</MemoryRouter>,
	);
};

// Messages are not loaded in tests: useText renders each key as *key*.
describe("Settings: clinic contact section", () => {
	beforeEach(() => {
		vi.resetAllMocks();
		mocks.getLogo.mockResolvedValue({ success: false });
		mocks.getClinicContact.mockReturnValue(new Promise(() => {}));
	});

	it("is shown and loaded with the branding permission", () => {
		render([PERMISSIONS.SETTINGS.PERMISSION_MANAGE_CLINIC_BRANDING]);
		expect(screen.getByText("*settings.contact.title*")).toBeInTheDocument();
		expect(mocks.getClinicContact).toHaveBeenCalled();
	});

	it("is neither rendered nor requested without it", () => {
		render([]);
		expect(
			screen.queryByText("*settings.contact.title*"),
		).not.toBeInTheDocument();
		expect(mocks.getClinicContact).not.toHaveBeenCalled();
	});
});
