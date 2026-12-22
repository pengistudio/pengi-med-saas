import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { StrictMode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/test-wrapper";

const mocks = vi.hoisted(() => ({
	beginPasskeyLogin: vi.fn(),
	loginWithPasskey: vi.fn(),
	startAuthentication: vi.fn(),
	browserSupportsWebAuthn: vi.fn(),
	browserSupportsWebAuthnAutofill: vi.fn(),
	cancelCeremony: vi.fn(),
	userLogin: vi.fn(),
	setToken: vi.fn(),
	navigate: vi.fn(),
}));

vi.mock("@/api/auth-service", () => ({
	userLogin: mocks.userLogin,
	userLoginTwoFactor: vi.fn(),
}));
vi.mock("@/api/passkey-service", () => ({
	beginPasskeyLogin: mocks.beginPasskeyLogin,
	loginWithPasskey: mocks.loginWithPasskey,
}));
vi.mock("@simplewebauthn/browser", () => ({
	startAuthentication: mocks.startAuthentication,
	browserSupportsWebAuthn: mocks.browserSupportsWebAuthn,
	browserSupportsWebAuthnAutofill: mocks.browserSupportsWebAuthnAutofill,
	WebAuthnAbortService: { cancelCeremony: mocks.cancelCeremony },
}));
vi.mock("react-router", () => ({
	Link: ({ children }: { children: React.ReactNode }) => (
		<a href="/">{children}</a>
	),
	useNavigate: () => mocks.navigate,
	useSearchParams: () => [new URLSearchParams(), vi.fn()],
}));
vi.mock("@/store/token-store", () => ({
	useTokenStore: () => ({ setToken: mocks.setToken }),
}));

import LoginForm from "@/sections/forms/login/login-form";

const ok = <T,>(data: T) => ({ success: true, code: 200, message: "", data });
const session = { token: "tok-pk", exchange_token: "ex-9", user_id: 3 };
const BUTTON = { name: "*auth.passkey.login_button*" };

describe("LoginForm passkey sign-in", () => {
	beforeEach(() => {
		vi.clearAllMocks();
		mocks.browserSupportsWebAuthn.mockReturnValue(true);
		mocks.browserSupportsWebAuthnAutofill.mockResolvedValue(false);
		mocks.beginPasskeyLogin.mockResolvedValue(
			ok({ challenge_id: "c1", options: { challenge: "abc" } }),
		);
	});

	it("runs begin -> startAuthentication -> login and completes the session", async () => {
		mocks.startAuthentication.mockResolvedValue({ id: "cred" });
		mocks.loginWithPasskey.mockResolvedValue(ok(session));
		const user = userEvent.setup();
		renderWithProviders(<LoginForm />);

		await user.click(screen.getByRole("button", BUTTON));

		await waitFor(() =>
			expect(mocks.loginWithPasskey).toHaveBeenCalledWith("c1", {
				id: "cred",
			}),
		);
		expect(mocks.startAuthentication).toHaveBeenCalledWith({
			optionsJSON: { challenge: "abc" },
		});
		expect(mocks.setToken).toHaveBeenCalledWith("tok-pk");
		expect(mocks.navigate).toHaveBeenCalledWith(
			"/login/environments?exchange_token=ex-9",
		);
	});

	it("separates the button from the password form", () => {
		renderWithProviders(<LoginForm />);

		expect(screen.getByText("*login.or*")).toBeInTheDocument();
	});

	it("a cancelled prompt does not log in or toast", async () => {
		mocks.startAuthentication.mockRejectedValue(
			Object.assign(new Error("cancelled"), { name: "NotAllowedError" }),
		);
		const user = userEvent.setup();
		renderWithProviders(<LoginForm />);

		await user.click(screen.getByRole("button", BUTTON));

		await waitFor(() => expect(mocks.startAuthentication).toHaveBeenCalled());
		expect(mocks.loginWithPasskey).not.toHaveBeenCalled();
		expect(mocks.setToken).not.toHaveBeenCalled();
		expect(screen.queryByText("*auth.passkey.browser_error*")).toBeNull();
	});

	it("is hidden when the browser lacks WebAuthn", () => {
		mocks.browserSupportsWebAuthn.mockReturnValue(false);
		renderWithProviders(<LoginForm />);

		expect(screen.queryByRole("button", BUTTON)).toBeNull();
		expect(screen.queryByText("*login.or*")).toBeNull();
	});
});

const AUTOFILL = {
	optionsJSON: { challenge: "abc" },
	useBrowserAutofill: true,
};
const MINUTE = 60 * 1000;

/**
 * A browser with a passkey suggested in the username field: `pick` is the
 * user choosing it, `fail` the ceremony rejecting on its own (NotAllowedError
 * is a cancelled prompt), and an aborted ceremony rejects like the real one.
 */
function fakeCeremonies() {
	const autofill: {
		pick: () => void;
		fail: (name: string) => void;
		aborted: boolean;
	}[] = [];
	mocks.startAuthentication.mockImplementation(
		({ useBrowserAutofill }: { useBrowserAutofill?: boolean }) =>
			new Promise((resolve, reject) => {
				if (!useBrowserAutofill) {
					reject(
						Object.assign(new Error("cancelled"), { name: "NotAllowedError" }),
					);
					return;
				}
				const ceremony = {
					pick: () => resolve({ id: "cred" }),
					fail: (name: string) =>
						reject(Object.assign(new Error(name), { name })),
					aborted: false,
				};
				autofill.push(ceremony);
				mocks.cancelCeremony.mockImplementation(() => {
					ceremony.aborted = true;
					reject(Object.assign(new Error("aborted"), { name: "AbortError" }));
				});
			}),
	);
	return autofill;
}

function setVisibility(state: "visible" | "hidden") {
	vi.spyOn(document, "visibilityState", "get").mockReturnValue(state);
	fireEvent(document, new Event("visibilitychange"));
}

/** Lets pending promises settle under fake timers. */
const flush = (ms = 0) => act(() => vi.advanceTimersByTimeAsync(ms));

describe("LoginForm passkey autofill", () => {
	let ceremonies: ReturnType<typeof fakeCeremonies>;

	beforeEach(() => {
		vi.resetAllMocks();
		vi.useFakeTimers();
		mocks.browserSupportsWebAuthn.mockReturnValue(true);
		mocks.browserSupportsWebAuthnAutofill.mockResolvedValue(true);
		mocks.beginPasskeyLogin.mockResolvedValue(
			ok({ challenge_id: "c1", options: { challenge: "abc" } }),
		);
		ceremonies = fakeCeremonies();
	});
	afterEach(() => {
		vi.useRealTimers();
		vi.restoreAllMocks();
	});

	it("signs in with the passkey picked in the username field", async () => {
		mocks.loginWithPasskey.mockResolvedValue(ok(session));
		renderWithProviders(<LoginForm />);
		await flush();

		expect(screen.getByLabelText("*login.username*")).toHaveAttribute(
			"autocomplete",
			"username webauthn",
		);
		expect(mocks.beginPasskeyLogin).toHaveBeenCalledExactlyOnceWith(false);
		expect(mocks.startAuthentication).toHaveBeenCalledExactlyOnceWith(AUTOFILL);

		ceremonies[0].pick();
		await flush();

		expect(mocks.loginWithPasskey).toHaveBeenCalledWith("c1", { id: "cred" });
		expect(mocks.setToken).toHaveBeenCalledWith("tok-pk");
		expect(mocks.navigate).toHaveBeenCalledWith(
			"/login/environments?exchange_token=ex-9",
		);
		// A passkey login leaves no offer, and autofill does not start again.
		expect(sessionStorage.getItem("passkey-offer:pending")).toBeNull();
		await flush(10 * MINUTE);
		expect(mocks.beginPasskeyLogin).toHaveBeenCalledTimes(1);
	});

	it("asks for nothing when the browser has no passkey autofill", async () => {
		mocks.browserSupportsWebAuthnAutofill.mockResolvedValue(false);
		renderWithProviders(<LoginForm />);
		await flush(10 * MINUTE);

		expect(mocks.beginPasskeyLogin).not.toHaveBeenCalled();
	});

	it("starts once under StrictMode's double mount", async () => {
		renderWithProviders(
			<StrictMode>
				<LoginForm />
			</StrictMode>,
		);
		await flush();

		expect(mocks.beginPasskeyLogin).toHaveBeenCalledTimes(1);
		expect(ceremonies).toHaveLength(1);
	});

	it("a failed begin is silent and tried again only at the next renewal", async () => {
		mocks.beginPasskeyLogin.mockResolvedValueOnce({
			success: false,
			code: 429,
			message: "",
		});
		renderWithProviders(<LoginForm />);
		await flush(4 * MINUTE);

		expect(mocks.beginPasskeyLogin).toHaveBeenCalledExactlyOnceWith(false);
		expect(mocks.startAuthentication).not.toHaveBeenCalled();
		expect(screen.queryByText("*auth.passkey.browser_error*")).toBeNull();

		await flush(MINUTE);
		expect(mocks.startAuthentication).toHaveBeenCalledTimes(1);
	});

	it("renews the challenge before its 5 minutes are over", async () => {
		renderWithProviders(<LoginForm />);
		await flush(4 * MINUTE);
		expect(mocks.beginPasskeyLogin).toHaveBeenCalledTimes(1);

		mocks.beginPasskeyLogin.mockResolvedValue(
			ok({ challenge_id: "c2", options: { challenge: "def" } }),
		);
		await flush(MINUTE - 1);
		expect(mocks.beginPasskeyLogin).toHaveBeenCalledTimes(2);
		expect(ceremonies[0].aborted).toBe(true);

		mocks.loginWithPasskey.mockResolvedValue(ok(session));
		ceremonies[1].pick();
		await flush();
		expect(mocks.loginWithPasskey).toHaveBeenCalledExactlyOnceWith("c2", {
			id: "cred",
		});
	});

	it("does not renew in a hidden tab until it is shown again", async () => {
		renderWithProviders(<LoginForm />);
		await flush();
		setVisibility("hidden");
		await flush(30 * MINUTE);
		expect(mocks.beginPasskeyLogin).toHaveBeenCalledTimes(1);

		setVisibility("visible");
		await flush();
		expect(mocks.beginPasskeyLogin).toHaveBeenCalledTimes(2);
	});

	it("the button aborts autofill, which returns when its prompt is cancelled", async () => {
		renderWithProviders(<LoginForm />);
		await flush();

		fireEvent.click(screen.getByRole("button", BUTTON));
		expect(ceremonies[0].aborted).toBe(true);
		await flush();

		expect(mocks.startAuthentication.mock.calls.map(([arg]) => arg)).toEqual([
			AUTOFILL,
			{ optionsJSON: { challenge: "abc" } },
			AUTOFILL,
		]);
		expect(ceremonies[1].aborted).toBe(false);
		expect(mocks.loginWithPasskey).not.toHaveBeenCalled();
	});

	it("starts over after the server refuses the picked passkey", async () => {
		mocks.loginWithPasskey.mockResolvedValue({
			success: false,
			code: 401,
			message: "",
		});
		renderWithProviders(<LoginForm />);
		await flush();
		ceremonies[0].pick();
		await flush();

		expect(mocks.loginWithPasskey).toHaveBeenCalledTimes(1);
		expect(mocks.setToken).not.toHaveBeenCalled();
		expect(ceremonies).toHaveLength(2);
		expect(screen.getByRole("button", BUTTON)).toBeEnabled();
	});

	it("offers a cancelled passkey again once, with the same challenge", async () => {
		mocks.loginWithPasskey.mockResolvedValue(ok(session));
		renderWithProviders(<LoginForm />);
		await flush();

		ceremonies[0].fail("NotAllowedError");
		await flush();

		expect(mocks.startAuthentication.mock.calls.map(([arg]) => arg)).toEqual([
			AUTOFILL,
			AUTOFILL,
		]);
		expect(mocks.beginPasskeyLogin).toHaveBeenCalledTimes(1);

		ceremonies[1].pick();
		await flush();
		expect(mocks.loginWithPasskey).toHaveBeenCalledExactlyOnceWith("c1", {
			id: "cred",
		});
		expect(mocks.setToken).toHaveBeenCalledWith("tok-pk");
	});

	it("a second cancel waits for the next renewal, which can retry again", async () => {
		renderWithProviders(<LoginForm />);
		await flush();
		ceremonies[0].fail("NotAllowedError");
		await flush();
		ceremonies[1].fail("NotAllowedError");
		await flush(4 * MINUTE);

		expect(ceremonies).toHaveLength(2);
		expect(mocks.beginPasskeyLogin).toHaveBeenCalledTimes(1);

		await flush(MINUTE);
		expect(ceremonies).toHaveLength(3);
		expect(mocks.beginPasskeyLogin).toHaveBeenCalledTimes(2);
		ceremonies[2].fail("NotAllowedError");
		await flush();
		expect(ceremonies).toHaveLength(4);
	});

	it("the re-armed autofill is still renewed on time and aborted on unmount", async () => {
		const view = renderWithProviders(<LoginForm />);
		await flush();
		ceremonies[0].fail("NotAllowedError");
		await flush(5 * MINUTE);

		expect(ceremonies[1].aborted).toBe(true);
		expect(ceremonies).toHaveLength(3);

		view.unmount();
		await flush();
		expect(ceremonies[2].aborted).toBe(true);
		expect(ceremonies).toHaveLength(3);
	});

	it("any other failure is silent and waits for the next renewal", async () => {
		renderWithProviders(<LoginForm />);
		await flush();
		ceremonies[0].fail("SecurityError");
		await flush(4 * MINUTE);

		expect(ceremonies).toHaveLength(1);
		expect(mocks.loginWithPasskey).not.toHaveBeenCalled();
		expect(screen.queryByText("*auth.passkey.browser_error*")).toBeNull();

		await flush(MINUTE);
		expect(ceremonies).toHaveLength(2);
	});

	it("does not retry when the browser reports our own abort as a cancel", async () => {
		const view = renderWithProviders(<LoginForm />);
		await flush();
		const [ceremony] = ceremonies;
		mocks.cancelCeremony.mockImplementation(() =>
			ceremony.fail("NotAllowedError"),
		);

		view.unmount();
		await flush(10 * MINUTE);

		expect(ceremonies).toHaveLength(1);
	});

	it("sets no session when it unmounts while the server checks the passkey", async () => {
		let answer: (value: unknown) => void = () => {};
		mocks.loginWithPasskey.mockReturnValue(
			new Promise((resolve) => {
				answer = resolve;
			}),
		);
		const view = renderWithProviders(<LoginForm />);
		await flush();
		ceremonies[0].pick();
		await flush();
		expect(mocks.loginWithPasskey).toHaveBeenCalledTimes(1);

		view.unmount();
		answer(ok(session));
		await flush();

		expect(mocks.setToken).not.toHaveBeenCalled();
		expect(mocks.navigate).not.toHaveBeenCalled();
	});

	it("stops on unmount and ignores a late begin", async () => {
		const first = renderWithProviders(<LoginForm />);
		await flush();
		first.unmount();
		expect(ceremonies[0].aborted).toBe(true);

		let answer: (value: unknown) => void = () => {};
		mocks.beginPasskeyLogin.mockReturnValue(
			new Promise((resolve) => {
				answer = resolve;
			}),
		);
		const second = renderWithProviders(<LoginForm />);
		await flush();
		second.unmount();
		answer(ok({ challenge_id: "c2", options: { challenge: "def" } }));
		await flush(10 * MINUTE);

		expect(ceremonies).toHaveLength(1);
		expect(mocks.beginPasskeyLogin).toHaveBeenCalledTimes(2);
	});

	it("stops on the 2FA step and starts again on the way back", async () => {
		mocks.userLogin.mockResolvedValue(
			ok({ two_factor_required: true, mfa_token: "mfa" }),
		);
		renderWithProviders(<LoginForm />);
		await flush();
		fireEvent.change(screen.getByLabelText("*login.username*"), {
			target: { value: "doctor" },
		});
		fireEvent.change(screen.getByLabelText("*login.password*"), {
			target: { value: "password123" },
		});
		fireEvent.click(
			screen.getByRole("button", { name: "*login.login_button*" }),
		);
		await flush();

		const back = screen.getByRole("button", {
			name: "*login.two_factor.back*",
		});
		expect(ceremonies[0].aborted).toBe(true);
		expect(ceremonies).toHaveLength(1);

		fireEvent.click(back);
		await flush();
		expect(ceremonies).toHaveLength(2);
	});

	it("stops after a password sign-in", async () => {
		mocks.userLogin.mockResolvedValue(ok(session));
		renderWithProviders(<LoginForm />);
		await flush();
		fireEvent.change(screen.getByLabelText("*login.username*"), {
			target: { value: "doctor" },
		});
		fireEvent.change(screen.getByLabelText("*login.password*"), {
			target: { value: "password123" },
		});
		fireEvent.click(
			screen.getByRole("button", { name: "*login.login_button*" }),
		);
		await flush();

		expect(mocks.setToken).toHaveBeenCalledWith("tok-pk");
		expect(ceremonies[0].aborted).toBe(true);
		await flush(10 * MINUTE);
		expect(ceremonies).toHaveLength(1);
	});
});
