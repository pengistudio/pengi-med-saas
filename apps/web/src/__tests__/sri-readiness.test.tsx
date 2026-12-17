import { fireEvent, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { BillingReadiness } from "@/api/billing-service";
import { SaveAndSendActions } from "@/components/features/billing/save-and-send-actions";
import { SriReadinessBanner } from "@/components/features/billing/sri-readiness-banner";
import { useSessionStore } from "@/store/session-store";
import { renderWithProviders } from "@/test/test-wrapper";
import type { EnvironmentWithCompany } from "@/types/user-type";

const grant = (permissions: string[]) =>
	useSessionStore.getState().setEnvironment({
		ID: 1,
		name: "Admin",
		role_id: 1,
		company_id: 1,
		role: { role: "admin", permissions: permissions.map((ID) => ({ ID })) },
		company: {
			legal_name: "L",
			trade_name: "T",
			plan_code: "basic",
			tenant_id: 1,
			tenant: { name: "t", slug: "t", enabled_features: "{}" },
		},
	} as unknown as EnvironmentWithCompany);

const notReady: BillingReadiness = {
	ready: false,
	environment: "test",
	checks: [
		{
			code: "signature_uploaded",
			ok: false,
			severity: "error",
			detail: "missing",
		},
		{ code: "issuer_ruc", ok: true, severity: "error" },
		{ code: "sri_environment", ok: true, severity: "warning", detail: "test" },
	],
};

const expiringOnly: BillingReadiness = {
	ready: true,
	environment: "production",
	checks: [
		{
			code: "signature_not_expiring",
			ok: false,
			severity: "warning",
			detail: "2027-01-10",
		},
	],
};

const render = (ui: React.ReactElement) =>
	renderWithProviders(<MemoryRouter>{ui}</MemoryRouter>);

afterEach(() => useSessionStore.getState().clean());

// Messages are not loaded in tests: useText renders each key as *key*.
describe("SriReadinessBanner", () => {
	it("lists the failed checks, the test environment and links to the settings", () => {
		grant(["READ_BILLING", "MANAGE_SRI_SETTINGS"]);
		render(<SriReadinessBanner readiness={notReady} />);
		expect(
			screen.getByText("*billing.readiness.signature_uploaded*"),
		).toBeDefined();
		expect(screen.queryByText("*billing.readiness.issuer_ruc*")).toBeNull();
		expect(
			screen.getByText("*billing.readiness.environment.test*"),
		).toBeDefined();
		expect(
			screen
				.getByRole("link", { name: "*billing.readiness.action.settings*" })
				.getAttribute("href"),
		).toBe("/billing/settings");
	});

	it("shows missing data as pending steps, not as an error", () => {
		grant(["READ_BILLING"]);
		render(<SriReadinessBanner readiness={notReady} />);
		expect(screen.queryByRole("alert")).toBeNull();
		expect(screen.getByText("*billing.readiness.setup.title*")).toBeDefined();
	});

	it("keeps a failure of something already loaded as an error", () => {
		grant(["READ_BILLING"]);
		render(
			<SriReadinessBanner
				readiness={{
					...notReady,
					checks: [
						...notReady.checks,
						{ code: "signature_not_expired", ok: false, severity: "error" },
					],
				}}
			/>,
		);
		expect(screen.getByRole("alert")).toBeDefined();
		expect(screen.getByText("*billing.readiness.blocked.title*")).toBeDefined();
	});

	it("asks for the administrator without MANAGE_SRI_SETTINGS", () => {
		grant(["READ_BILLING", "SEND_SRI_DOCUMENT"]);
		render(<SriReadinessBanner readiness={notReady} />);
		expect(screen.queryByRole("link")).toBeNull();
		expect(
			screen.getByText("*billing.readiness.action.ask_admin*"),
		).toBeDefined();
	});

	it("points the administrator to the production button", () => {
		grant(["READ_BILLING", "MANAGE_SRI_SETTINGS", "PROMOTE_SRI_PRODUCTION"]);
		const { container } = render(<SriReadinessBanner readiness={notReady} />);
		expect(container.textContent).toContain(
			"*billing.readiness.environment.test.switch*",
		);
		expect(container.textContent).not.toContain("switch.ask_admin");
	});

	it("sends everyone else, contador included, to their administrator", () => {
		grant(["READ_BILLING", "MANAGE_SRI_SETTINGS"]);
		const { container } = render(<SriReadinessBanner readiness={notReady} />);
		expect(container.textContent).toContain(
			"*billing.readiness.environment.test.switch.ask_admin*",
		);
	});

	it("warns about an expiring signature without blocking", () => {
		grant(["READ_BILLING"]);
		render(<SriReadinessBanner readiness={expiringOnly} />);
		expect(screen.getByRole("status")).toBeDefined();
		expect(screen.getByText("*billing.readiness.warning.title*")).toBeDefined();
	});

	it("renders nothing when ready in production or unknown", () => {
		grant(["READ_BILLING"]);
		const { container } = render(
			<SriReadinessBanner
				readiness={{ ready: true, environment: "production", checks: [] }}
			/>,
		);
		expect(container.textContent).toBe("");
		const unknown = render(<SriReadinessBanner readiness={null} />);
		expect(unknown.container.textContent).toBe("");
	});
});

describe("SaveAndSendActions", () => {
	it("hides Guardar y enviar without SEND_SRI_DOCUMENT", () => {
		grant(["CREATE_BILLING"]);
		render(
			<SaveAndSendActions
				loading={false}
				readiness={null}
				saveLabel="*billing.invoice.save*"
				onIntent={vi.fn()}
			/>,
		);
		expect(screen.getByText("*billing.invoice.save*")).toBeDefined();
		expect(screen.queryByText("*billing.document.save_and_send*")).toBeNull();
	});

	it("disables sending with the reason while the clinic is not ready", () => {
		grant(["CREATE_BILLING", "SEND_SRI_DOCUMENT"]);
		render(
			<SaveAndSendActions
				loading={false}
				readiness={notReady}
				saveLabel="*billing.invoice.save*"
				onIntent={vi.fn()}
			/>,
		);
		const send = screen.getByRole("button", {
			name: "*billing.document.save_and_send*",
		}) as HTMLButtonElement;
		expect(send.disabled).toBe(true);
		expect(screen.getByText("*billing.send.blocked.not_ready*")).toBeDefined();
	});

	it("tells the form which button was pressed", () => {
		grant(["CREATE_BILLING", "SEND_SRI_DOCUMENT"]);
		const onIntent = vi.fn();
		render(
			<form onSubmit={(e) => e.preventDefault()}>
				<SaveAndSendActions
					loading={false}
					readiness={{ ready: true, environment: "production", checks: [] }}
					saveLabel="*billing.invoice.save*"
					onIntent={onIntent}
				/>
			</form>,
		);
		fireEvent.click(
			screen.getByRole("button", { name: "*billing.document.save_and_send*" }),
		);
		expect(onIntent).toHaveBeenLastCalledWith(true);
		fireEvent.click(
			screen.getByRole("button", { name: "*billing.invoice.save*" }),
		);
		expect(onIntent).toHaveBeenLastCalledWith(false);
	});
});
