import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/test-wrapper";

const { userLogin, setToken } = vi.hoisted(() => ({
	userLogin: vi.fn(),
	setToken: vi.fn(),
}));

vi.mock("@/api/auth-service", () => ({
	userLogin,
	userLoginTwoFactor: vi.fn(),
}));
vi.mock("react-router", () => ({
	Link: ({ children }: { children: React.ReactNode }) => (
		<a href="/">{children}</a>
	),
	useNavigate: () => vi.fn(),
	useSearchParams: () => [new URLSearchParams(), vi.fn()],
}));
vi.mock("@/store/token-store", () => ({
	useTokenStore: () => ({ setToken }),
}));

import LoginForm from "@/sections/forms/login/login-form";

const fail = (code: number, error_code: string, message: string) => ({
	success: false,
	code,
	message,
	data: { error_code, error_message: "x" },
});
const WRONG = fail(401, "E-AUTH-003", "Usuario o contraseña incorrectos");

const username = () => screen.getByLabelText("*login.username*");
const password = () => screen.getByLabelText("*login.password*");
const submit = () =>
	screen.getByRole("button", { name: "*login.login_button*" });

async function signIn() {
	const user = userEvent.setup();
	renderWithProviders(<LoginForm />);
	await user.type(username(), "doctor");
	await user.type(password(), "password123");
	await user.click(submit());
	return user;
}

describe("LoginForm failed sign-in", () => {
	beforeEach(() => vi.clearAllMocks());

	it("shows the API's message above the fields and focuses the password", async () => {
		userLogin.mockResolvedValue(WRONG);
		await signIn();

		const alert = await screen.findByRole("alert");
		expect(alert).toHaveTextContent("Usuario o contraseña incorrectos");
		expect(
			alert.compareDocumentPosition(username()) &
				Node.DOCUMENT_POSITION_FOLLOWING,
		).toBeTruthy();
		await waitFor(() => expect(password()).toHaveFocus());
		expect(setToken).not.toHaveBeenCalled();
	});

	it("clears the message on the next submit", async () => {
		userLogin.mockResolvedValueOnce(WRONG);
		const user = await signIn();
		await screen.findByRole("alert");

		userLogin.mockReturnValue(new Promise(() => {}));
		await user.keyboard("{Enter}");

		expect(userLogin).toHaveBeenCalledTimes(2);
		expect(screen.queryByRole("alert")).toBeNull();
	});

	it("clears it too when the next submit does not pass validation", async () => {
		userLogin.mockResolvedValueOnce(WRONG);
		const user = await signIn();
		await screen.findByText(WRONG.message);

		await user.clear(password());
		await user.click(submit());

		await waitFor(() => expect(password()).toBeInvalid());
		expect(screen.queryByText(WRONG.message)).toBeNull();
		expect(userLogin).toHaveBeenCalledTimes(1);
	});

	it("shows a rate limit without moving to the password", async () => {
		userLogin.mockResolvedValue(fail(429, "E-INT-003", "Espere un momento"));
		await signIn();

		expect(await screen.findByRole("alert")).toHaveTextContent(
			"Espere un momento",
		);
		expect(password()).not.toHaveFocus();
	});

	it("translates a failure that never got an answer from the API", async () => {
		userLogin.mockResolvedValue(fail(500, "UNKNOWN", "Network Error"));
		await signIn();

		expect(await screen.findByRole("alert")).toHaveTextContent(
			"*login.connection_error*",
		);
		expect(screen.queryByText("Network Error")).toBeNull();
	});

	it("an unverified email shows only its own alert", async () => {
		userLogin.mockResolvedValue(fail(403, "E-AUTH-011", "Sin verificar"));
		await signIn();

		// getByRole fails if there is more than one.
		await screen.findByText("*login.email_not_verified.title*");
		expect(screen.getByRole("alert")).toBeInTheDocument();
		expect(screen.queryByText("Sin verificar")).toBeNull();
	});
});
