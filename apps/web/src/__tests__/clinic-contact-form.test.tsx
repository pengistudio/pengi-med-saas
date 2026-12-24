import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { ClinicContactForm } from "@/sections/settings/clinic-contact-form";
import { renderWithProviders } from "@/test/test-wrapper";

const mocks = vi.hoisted(() => ({
	getClinicContact: vi.fn(),
	updateClinicContact: vi.fn(),
}));
vi.mock("@/api/tenant-service", () => mocks);

const CONTACT = {
	office_address: "Av. Kennedy 100",
	city: "Guayaquil",
	contact_phone: "042000000",
	contact_email: "info@clinica.ec",
	registered_address: "Calle Matriz 1",
};
const ok = <T,>(data: T) => ({ success: true, code: 200, message: "", data });

const field = (name: string) =>
	screen.getByLabelText(new RegExp(`settings\\.contact\\.${name}\\.label`));
const save = () => screen.getByRole("button", { name: "*form.save*" });
const fallback = () =>
	screen.queryByText(/settings\.contact\.office_address\.registered_fallback/);

// Messages are not loaded in tests: useText renders each key as *key*.
describe("ClinicContactForm", () => {
	beforeEach(() => {
		vi.resetAllMocks();
		mocks.getClinicContact.mockResolvedValue(ok(CONTACT));
		mocks.updateClinicContact.mockResolvedValue(ok(CONTACT));
	});

	it("loads and shows the stored values", async () => {
		renderWithProviders(<ClinicContactForm />);
		expect(screen.getByRole("status")).toBeInTheDocument();

		await screen.findByDisplayValue("Av. Kennedy 100");
		expect(field("city")).toHaveValue("Guayaquil");
		expect(field("phone")).toHaveValue("042000000");
		expect(field("email")).toHaveValue("info@clinica.ec");
		expect(fallback()).not.toBeInTheDocument();
	});

	it("says the registered address is printed while the office one is empty", async () => {
		const user = userEvent.setup();
		renderWithProviders(<ClinicContactForm />);
		await screen.findByDisplayValue("Av. Kennedy 100");

		await user.clear(field("office_address"));

		expect(fallback()).toBeInTheDocument();
	});

	it("submits all four keys, trimmed, with an empty string to clear", async () => {
		const user = userEvent.setup();
		renderWithProviders(<ClinicContactForm />);
		await screen.findByDisplayValue("Av. Kennedy 100");

		await user.clear(field("office_address"));
		await user.clear(field("email"));
		await user.clear(field("city"));
		await user.type(field("city"), "  Quito  ");
		await user.click(save());

		await waitFor(() =>
			expect(mocks.updateClinicContact).toHaveBeenCalledWith({
				office_address: "",
				city: "Quito",
				contact_phone: "042000000",
				contact_email: "",
			}),
		);
	});

	it("does not submit an invalid email", async () => {
		const user = userEvent.setup();
		renderWithProviders(<ClinicContactForm />);
		await screen.findByDisplayValue("Av. Kennedy 100");

		await user.clear(field("email"));
		await user.type(field("email"), "not-an-email");
		await user.click(save());

		expect(
			await screen.findByText(/tenant\.contact\.email\.invalid/),
		).toBeInTheDocument();
		expect(mocks.updateClinicContact).not.toHaveBeenCalled();
	});

	it("offers no form after a failed load, and recovers on retry", async () => {
		const user = userEvent.setup();
		mocks.getClinicContact.mockResolvedValueOnce({
			success: false,
			code: 500,
			message: "",
		});
		renderWithProviders(<ClinicContactForm />);

		await screen.findByRole("alert");
		expect(screen.queryByRole("textbox")).not.toBeInTheDocument();
		expect(
			screen.queryByRole("button", { name: "*form.save*" }),
		).not.toBeInTheDocument();

		await user.click(
			screen.getByRole("button", { name: "*settings.contact.retry*" }),
		);

		expect(
			await screen.findByDisplayValue("Av. Kennedy 100"),
		).toBeInTheDocument();
	});
});
