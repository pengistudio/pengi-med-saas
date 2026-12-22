import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/test-wrapper";

const mocks = vi.hoisted(() => ({
	getPasskeys: vi.fn(),
	beginPasskeyRegistration: vi.fn(),
	finishPasskeyRegistration: vi.fn(),
	getTwoFactorStatus: vi.fn(),
	startRegistration: vi.fn(),
	browserSupportsWebAuthn: vi.fn(),
	platformAuthenticatorIsAvailable: vi.fn(),
	errorToast: vi.fn(),
}));

vi.mock("@/api/passkey-service", () => ({
	PASSKEY_REAUTH_REQUIRED: "E-AUTH-027",
	getPasskeys: mocks.getPasskeys,
	beginPasskeyRegistration: mocks.beginPasskeyRegistration,
	finishPasskeyRegistration: mocks.finishPasskeyRegistration,
}));
vi.mock("@/api/two-factor-service", () => ({
	getTwoFactorStatus: mocks.getTwoFactorStatus,
}));
vi.mock("@simplewebauthn/browser", () => ({
	startRegistration: mocks.startRegistration,
	browserSupportsWebAuthn: mocks.browserSupportsWebAuthn,
	platformAuthenticatorIsAvailable: mocks.platformAuthenticatorIsAvailable,
}));
vi.mock("@pengi/ui", async (importOriginal) => ({
	...(await importOriginal<typeof import("@pengi/ui")>()),
	useToast: () => ({ errorToast: mocks.errorToast }),
}));

import { PasskeyOffer } from "@/components/features/passkeys/passkey-offer";
import { deviceLabel } from "@/lib/device-label";
import {
	markPasskeyOfferPending,
	takePasskeyOfferPending,
} from "@/lib/passkey-offer-storage";
import { useSessionStore } from "@/store/session-store";

const ok = <T,>(data: T) => ({ success: true, code: 200, message: "", data });
const reauthError = {
	success: false,
	code: 422,
	message: "auth.passkey.reauth_required",
	data: { error_code: "E-AUTH-027", error_message: "" },
};
const TITLE = "*auth.passkey_offer.title*";
const CREATE = { name: "*auth.passkey_offer.create*" };
const DONT_ASK = { name: "*auth.passkey_offer.dont_ask*" };
const TWO_FACTOR_NOTE = /\*auth\.passkey_offer\.two_factor_note\*/;
const USER_ID = 7;

/** The user said "not now" once and the snooze is over. */
function snoozedBefore() {
	localStorage.setItem(
		`passkey-offer:snooze:${USER_ID}`,
		JSON.stringify({ count: 1, until: Date.now() - 1 }),
	);
}

describe("PasskeyOffer", () => {
	beforeEach(() => {
		vi.clearAllMocks();
		localStorage.clear();
		sessionStorage.clear();
		useSessionStore.setState({ mfaRequired: false });
		markPasskeyOfferPending(USER_ID);
		mocks.browserSupportsWebAuthn.mockReturnValue(true);
		mocks.platformAuthenticatorIsAvailable.mockResolvedValue(true);
		mocks.getPasskeys.mockResolvedValue(ok([]));
		mocks.getTwoFactorStatus.mockResolvedValue(
			ok({ enabled: false, recovery_codes_remaining: 0 }),
		);
		mocks.beginPasskeyRegistration.mockResolvedValue(
			ok({ challenge_id: "c1", options: { challenge: "abc" } }),
		);
		mocks.startRegistration.mockResolvedValue({ id: "cred" });
		mocks.finishPasskeyRegistration.mockResolvedValue(ok({ id: 1 }));
	});

	it("shows after a password login when eligible", async () => {
		renderWithProviders(<PasskeyOffer />);

		expect(await screen.findByText(TITLE)).toBeInTheDocument();
		expect(takePasskeyOfferPending()).toBeNull();
	});

	it("stays hidden without the password-login mark (passkey login)", async () => {
		sessionStorage.clear();
		renderWithProviders(<PasskeyOffer />);

		await new Promise((r) => setTimeout(r, 20));
		expect(mocks.getPasskeys).not.toHaveBeenCalled();
		expect(screen.queryByText(TITLE)).toBeNull();
	});

	it("stays hidden when WebAuthn is unsupported", async () => {
		mocks.browserSupportsWebAuthn.mockReturnValue(false);
		renderWithProviders(<PasskeyOffer />);

		await new Promise((r) => setTimeout(r, 20));
		expect(mocks.getPasskeys).not.toHaveBeenCalled();
		expect(screen.queryByText(TITLE)).toBeNull();
	});

	it.each([
		["has none", () => Promise.resolve(false)],
		["can't tell", () => Promise.reject(new Error("boom"))],
	])(
		"stays hidden when the device %s as platform authenticator",
		async (_, answer) => {
			mocks.platformAuthenticatorIsAvailable.mockImplementation(answer);
			renderWithProviders(<PasskeyOffer />);

			await new Promise((r) => setTimeout(r, 20));
			expect(mocks.getPasskeys).not.toHaveBeenCalled();
			expect(screen.queryByText(TITLE)).toBeNull();
		},
	);

	it("the first time offers only 'create' and 'not now', with no fields", async () => {
		renderWithProviders(<PasskeyOffer />);
		await screen.findByText(TITLE);

		expect(screen.getByRole("button", CREATE)).toHaveFocus();
		expect(
			screen.getByRole("button", { name: "*auth.passkey_offer.not_now*" }),
		).toBeInTheDocument();
		expect(screen.queryByRole("button", DONT_ASK)).toBeNull();
		expect(screen.queryByRole("textbox")).toBeNull();
		expect(
			screen.getByText("*auth.passkey_offer.own_device_note*"),
		).toBeInTheDocument();
	});

	it("offers 'don't ask again' from the second time on", async () => {
		snoozedBefore();
		renderWithProviders(<PasskeyOffer />);

		expect(await screen.findByRole("button", DONT_ASK)).toBeInTheDocument();
	});

	it("mentions the verification code only after a login that asked for it", async () => {
		const plain = renderWithProviders(<PasskeyOffer />);
		await screen.findByText(TITLE);
		expect(screen.queryByText(TWO_FACTOR_NOTE)).toBeNull();
		plain.unmount();

		markPasskeyOfferPending(USER_ID, true);
		renderWithProviders(<PasskeyOffer />);
		expect(await screen.findByText(TWO_FACTOR_NOTE)).toBeInTheDocument();
	});

	it("stays hidden when the user already has passkeys", async () => {
		mocks.getPasskeys.mockResolvedValue(ok([{ id: 1 }]));
		renderWithProviders(<PasskeyOffer />);

		await waitFor(() => expect(mocks.getPasskeys).toHaveBeenCalled());
		await new Promise((r) => setTimeout(r, 20));
		expect(screen.queryByText(TITLE)).toBeNull();
	});

	it("stays hidden while the MFA-required redirect is active", async () => {
		useSessionStore.setState({ mfaRequired: true });
		renderWithProviders(<PasskeyOffer />);

		await waitFor(() => expect(mocks.getPasskeys).toHaveBeenCalled());
		await new Promise((r) => setTimeout(r, 20));
		expect(screen.queryByText(TITLE)).toBeNull();
	});

	it("stays hidden after choosing don't ask again, and the choice persists", async () => {
		snoozedBefore();
		const user = userEvent.setup();
		const first = renderWithProviders(<PasskeyOffer />);
		await screen.findByText(TITLE);

		await user.click(screen.getByRole("button", DONT_ASK));
		expect(screen.queryByText(TITLE)).toBeNull();
		first.unmount();

		markPasskeyOfferPending(USER_ID);
		mocks.getPasskeys.mockClear();
		renderWithProviders(<PasskeyOffer />);
		await new Promise((r) => setTimeout(r, 20));
		expect(mocks.getPasskeys).not.toHaveBeenCalled();
		expect(screen.queryByText(TITLE)).toBeNull();
	});

	it("'Not now' closes and snoozes the offer, without dismissing it for good", async () => {
		const user = userEvent.setup();
		renderWithProviders(<PasskeyOffer />);
		await screen.findByText(TITLE);

		await user.click(
			screen.getByRole("button", { name: "*auth.passkey_offer.not_now*" }),
		);

		expect(screen.queryByText(TITLE)).toBeNull();
		expect(
			localStorage.getItem(`passkey-offer:dismissed:${USER_ID}`),
		).toBeNull();
		expect(
			localStorage.getItem(`passkey-offer:snooze:${USER_ID}`),
		).not.toBeNull();
	});

	it("creates the passkey with an empty begin body and closes", async () => {
		const user = userEvent.setup();
		renderWithProviders(<PasskeyOffer />);
		await screen.findByText(TITLE);

		await user.click(screen.getByRole("button", CREATE));

		await waitFor(() =>
			expect(mocks.finishPasskeyRegistration).toHaveBeenCalledWith(
				"c1",
				deviceLabel() ?? "*auth.passkey_offer.default_name*",
				{ id: "cred" },
			),
		);
		expect(mocks.beginPasskeyRegistration).toHaveBeenCalledWith(
			undefined,
			undefined,
		);
		await waitFor(() => expect(screen.queryByText(TITLE)).toBeNull());
	});

	it("asks for the password on E-AUTH-027 and then succeeds", async () => {
		mocks.beginPasskeyRegistration.mockResolvedValueOnce(reauthError);
		const user = userEvent.setup();
		renderWithProviders(<PasskeyOffer />);
		await screen.findByText(TITLE);

		await user.click(screen.getByRole("button", CREATE));
		await user.type(
			await screen.findByLabelText("*profile.security.current_password*"),
			"password123",
		);
		expect(screen.getByText(TITLE)).toBeInTheDocument();
		expect(
			screen.queryByLabelText("*profile.two_factor.proof.code_label*"),
		).toBeNull();
		await user.click(screen.getByRole("button", CREATE));

		await waitFor(() =>
			expect(mocks.beginPasskeyRegistration).toHaveBeenLastCalledWith(
				"password123",
				undefined,
			),
		);
		await waitFor(() =>
			expect(mocks.finishPasskeyRegistration).toHaveBeenCalled(),
		);
		await waitFor(() => expect(screen.queryByText(TITLE)).toBeNull());
	});

	it("asks for the 2FA code only when 2FA is on", async () => {
		mocks.beginPasskeyRegistration.mockResolvedValueOnce(reauthError);
		mocks.getTwoFactorStatus.mockResolvedValue(
			ok({ enabled: true, recovery_codes_remaining: 8 }),
		);
		const user = userEvent.setup();
		renderWithProviders(<PasskeyOffer />);
		await screen.findByText(TITLE);

		await user.click(screen.getByRole("button", CREATE));
		await user.type(
			await screen.findByLabelText("*profile.security.current_password*"),
			"password123",
		);
		await user.type(
			await screen.findByLabelText("*profile.two_factor.proof.code_label*"),
			"123456",
		);
		await user.click(screen.getByRole("button", CREATE));

		await waitFor(() =>
			expect(mocks.beginPasskeyRegistration).toHaveBeenLastCalledWith(
				"password123",
				"123456",
			),
		);
	});

	it("a cancelled prompt is silent and keeps the dialog open", async () => {
		mocks.startRegistration.mockRejectedValue(
			Object.assign(new Error("cancelled"), { name: "NotAllowedError" }),
		);
		const user = userEvent.setup();
		renderWithProviders(<PasskeyOffer />);
		await screen.findByText(TITLE);

		await user.click(screen.getByRole("button", CREATE));

		await waitFor(() => expect(mocks.startRegistration).toHaveBeenCalled());
		expect(mocks.finishPasskeyRegistration).not.toHaveBeenCalled();
		expect(mocks.errorToast).not.toHaveBeenCalled();
		expect(screen.getByText(TITLE)).toBeInTheDocument();
	});

	it("other browser errors use the browser_error toast", async () => {
		mocks.startRegistration.mockRejectedValue(new Error("boom"));
		const user = userEvent.setup();
		renderWithProviders(<PasskeyOffer />);
		await screen.findByText(TITLE);

		await user.click(screen.getByRole("button", CREATE));

		await waitFor(() =>
			expect(mocks.errorToast).toHaveBeenCalledWith(
				null,
				"*auth.passkey.browser_error*",
			),
		);
	});

	it("works when storage throws", async () => {
		snoozedBefore();
		const user = userEvent.setup();
		renderWithProviders(<PasskeyOffer />);
		await screen.findByText(TITLE);
		const boom = () => {
			throw new Error("denied");
		};
		vi.spyOn(Storage.prototype, "getItem").mockImplementation(boom);
		vi.spyOn(Storage.prototype, "setItem").mockImplementation(boom);
		vi.spyOn(Storage.prototype, "removeItem").mockImplementation(boom);

		await user.click(screen.getByRole("button", DONT_ASK));
		expect(screen.queryByText(TITLE)).toBeNull();
		vi.restoreAllMocks();
	});

	it("does not offer when storage throws on read", async () => {
		vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
			throw new Error("denied");
		});
		renderWithProviders(<PasskeyOffer />);

		await new Promise((r) => setTimeout(r, 20));
		expect(screen.queryByText(TITLE)).toBeNull();
		vi.restoreAllMocks();
	});
});
