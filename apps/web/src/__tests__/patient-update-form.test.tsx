import { fireEvent, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { DEFAULT_UI_SETTINGS } from "@/api/settings-service";
import EditPatientForm from "@/sections/forms/clinical/patient-update-form";
import { renderWithProviders } from "@/test/test-wrapper";

const api = vi.hoisted(() => ({
	getPatientById: vi.fn(),
	updatePatient: vi.fn(),
}));
vi.mock("@/api/clinical-service", () => api);
vi.mock("@/hooks/use-tenant-settings", () => ({
	default: () => ({ settings: DEFAULT_UI_SETTINGS, saveSettings: vi.fn() }),
}));
vi.mock("@/components/features/doctors/doctor-select", () => ({
	FormDoctorSelect: () => null,
}));

const patient = (document: string) => ({
	ID: 7,
	document,
	first_name: "Ana",
	last_name: "Pérez",
	full_name: "Ana Pérez",
	institution: "Privado",
	birth_date: "1990-01-01T00:00:00Z",
	birth_date_estimated: false,
});

const renderForm = async (document: string) => {
	api.getPatientById.mockResolvedValue({
		success: true,
		data: patient(document),
	});
	api.updatePatient.mockResolvedValue({ success: true, data: null });
	renderWithProviders(
		<MemoryRouter initialEntries={["/patients/7/edit"]}>
			<Routes>
				<Route path="/patients/:id/edit" element={<EditPatientForm />} />
			</Routes>
		</MemoryRouter>,
	);
	return (await screen.findByPlaceholderText(
		"*form.edit_patient.document.placeholder*",
	)) as HTMLInputElement;
};

const submit = (input: HTMLElement) =>
	fireEvent.submit(input.closest("form") as HTMLFormElement);

beforeEach(() => vi.clearAllMocks());

// Messages are not loaded in tests: useText renders each key as *key*.
describe("EditPatientForm document", () => {
	it("keeps a passport patient editable and sends the normalized passport", async () => {
		const input = await renderForm("ab123456");
		// Inferred from the stored value: not 10 digits, so passport.
		expect(
			screen.getAllByText("*form.patient.document_type.passport*").length,
		).toBeGreaterThan(0);
		submit(input);
		await waitFor(() => expect(api.updatePatient).toHaveBeenCalled());
		const [id, payload] = api.updatePatient.mock.calls[0];
		expect(id).toBe(7);
		expect(payload.document).toBe("AB123456");
		expect(payload).not.toHaveProperty("document_type");
	});

	it("infers cédula from 10 digits and rejects a bad check digit", async () => {
		const input = await renderForm("1710034065");
		expect(
			screen.getAllByText("*form.patient.document_type.cedula*").length,
		).toBeGreaterThan(0);
		fireEvent.change(input, { target: { value: "1710034066" } });
		submit(input);
		// FieldError shows the key itself when the catalog lacks it (as in tests).
		expect(
			await screen.findByText("form.patient.document.invalid_cedula"),
		).toBeDefined();
		expect(api.updatePatient).not.toHaveBeenCalled();
	});

	it("saves other edits when a legacy cédula with a bad check digit is untouched", async () => {
		const input = await renderForm("1710034066");
		submit(input);
		await waitFor(() => expect(api.updatePatient).toHaveBeenCalled());
		expect(api.updatePatient.mock.calls[0][1].document).toBe("1710034066");
	});
});
