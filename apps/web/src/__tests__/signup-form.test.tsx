import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/test-wrapper";

const { checkCompanySignupEmail } = vi.hoisted(() => ({
	checkCompanySignupEmail: vi.fn(),
}));

vi.mock("@/api/auth-service", () => ({
	checkCompanySignupEmail,
	companySignup: vi.fn(),
	joinCompanyWithExistingAccount: vi.fn(),
	userLoginTwoFactor: vi.fn(),
}));
vi.mock("react-router", () => ({
	useNavigate: () => vi.fn(),
	useSearchParams: () => [new URLSearchParams("token=abc"), vi.fn()],
}));

import SignupForm from "@/sections/forms/signup/signup-form";

const EMAIL = "ana@clinica.ec";

async function passEmailStep(exists: boolean) {
	checkCompanySignupEmail.mockResolvedValue({
		success: true,
		data: { exists },
	});
	const user = userEvent.setup();
	renderWithProviders(<SignupForm />);
	await user.type(screen.getByLabelText("*signup.email*"), EMAIL);
	await user.click(
		screen.getByRole("button", { name: "*signup.email_step.continue*" }),
	);
}

describe("SignupForm steps", () => {
	beforeEach(() => vi.clearAllMocks());

	it("starts the new account step clean, with only the email filled in", async () => {
		await passEmailStep(false);

		const name = await screen.findByLabelText("*signup.name*");
		// Leave room for a stray validation of the new step to show up.
		await new Promise((resolve) => setTimeout(resolve, 50));

		expect(name).toHaveValue("");
		expect(screen.getByLabelText("*signup.username*")).toHaveValue("");
		expect(screen.getByLabelText("*signup.email*")).toHaveValue(EMAIL);
		expect(document.querySelector('[aria-invalid="true"]')).toBeNull();
	});

	it("starts the existing account step with an empty password", async () => {
		await passEmailStep(true);

		const password = await screen.findByLabelText("*signup.password*");
		await new Promise((resolve) => setTimeout(resolve, 50));

		expect(password).toHaveValue("");
		expect(document.querySelector('[aria-invalid="true"]')).toBeNull();
	});
});
