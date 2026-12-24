import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { createMemoryRouter, RouterProvider } from "react-router";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { Patient } from "@/api/clinical-service";
import { DEFAULT_UI_SETTINGS } from "@/api/settings-service";
import CreateMedicalRecordPage from "@/pages/clincal/patient/create-medical-record";
import { usePatientStore } from "@/store/patient-store";
import { renderWithProviders } from "@/test/test-wrapper";

const api = vi.hoisted(() => ({
	getPatientById: vi.fn(),
	getPatientAppointments: vi.fn(),
	getMedicalRecordDraft: vi.fn(),
	getMedicalRecords: vi.fn(),
	getAppointmentVitalSigns: vi.fn(),
	saveMedicalRecordDraft: vi.fn(),
	deleteMedicalRecordDraft: vi.fn(),
	createMedicalRecord: vi.fn(),
}));
const doctors = vi.hoisted(() => {
	const list = [
		{ ID: 1, full_name: "Dra. Uno", active: true },
		{ ID: 2, full_name: "Dr. Dos", active: true },
	];
	return { list, status: { doctor: null } };
});
vi.mock("@/api/clinical-service", () => api);
vi.mock("@/store/doctors-store", () => ({
	useDoctors: () => ({
		doctors: doctors.list,
		activeDoctors: doctors.list,
		loaded: true,
	}),
	useDoctorStatus: () => doctors.status,
	findDoctor: (all: { ID: number }[], id?: number | null) =>
		all.find((d) => d.ID === id),
}));
vi.mock("@/components/features/doctors/doctor-utils", () => ({
	specialtyLabel: () => "General",
}));
vi.mock("@/hooks/use-tenant-settings", () => ({
	default: () => ({ settings: DEFAULT_UI_SETTINGS, saveSettings: vi.fn() }),
}));
vi.mock("@/components/features/ai/ai-summary-panel", () => ({
	AISummaryPanel: () => null,
}));
vi.mock("@/components/features/ai/ai-scribe-card", () => ({
	AIScribeCard: () => null,
	SoapDraftTag: () => null,
	toScribeVitals: vi.fn(),
	useAIDraftSoap: () => ({}),
}));
vi.mock("@/components/features/doctors/doctor-notices", () => ({
	RegisterDoctorNotice: () => null,
}));
vi.mock(
	"@/components/features/patient-attachments/medical-record-attachments",
	() => ({ MedicalRecordAttachments: () => null }),
);
vi.mock("@/components/features/patients/patient-search", () => ({
	PatientSearch: () => null,
}));

const ana = {
	ID: 7,
	first_name: "Ana",
	last_name: "Ficticia",
	document: "0000000007",
	birth_date: "1990-01-01T00:00:00Z",
	allergies: '["Penicilina"]',
} as Patient;
const luis = {
	...ana,
	ID: 8,
	first_name: "Luis",
	last_name: "Inventado",
	document: "0000000008",
	allergies: '["Ibuprofeno","Látex"]',
	doctor_id: 2,
} as Patient;

const ALERT = /allergy_alert\.title/;
const ERROR = "*clinical.consultation_patient.error.title*";
const RETRY = { name: "*clinical.consultation_patient.error.retry*" };
const ok = (data: Patient) => ({ success: true, data });
const url = (id: number) =>
	`/clinical/medical-records/create?patient_id=${id}&visit_type=followup`;

/** Answers of getPatientById, resolved by hand and in any order. */
function deferPatients() {
	const answers: Record<number, (value: unknown) => void> = {};
	api.getPatientById.mockImplementation(
		(id: number) =>
			new Promise((resolve) => {
				answers[id] = resolve;
			}),
	);
	return (id: number, value: unknown) =>
		act(async () => {
			answers[id](value);
		});
}

function renderPage(id: number) {
	const router = createMemoryRouter(
		[
			{
				path: "/clinical/medical-records/create",
				element: <CreateMedicalRecordPage />,
			},
		],
		{ initialEntries: [url(id)] },
	);
	renderWithProviders(<RouterProvider router={router} />);
	return router;
}

const motive = () =>
	screen.getByPlaceholderText(
		"*form.create_medical_record.motive.placeholder*",
	) as HTMLTextAreaElement;

beforeEach(() => {
	vi.clearAllMocks();
	vi.stubGlobal(
		"IntersectionObserver",
		class {
			observe() {}
			disconnect() {}
		},
	);
	usePatientStore.setState({ patient: undefined });
	api.getMedicalRecordDraft.mockResolvedValue({ success: false });
	api.getMedicalRecords.mockResolvedValue({ success: false });
	api.saveMedicalRecordDraft.mockResolvedValue({ success: true });
});

// Messages are not loaded in tests: useText renders each key as *key*.
describe("CreateMedicalRecordPage patient header", () => {
	it("shows the patient of the URL, not the one left in the store", async () => {
		usePatientStore.setState({ patient: ana });
		const answer = deferPatients();
		renderPage(8);
		// While loading: neither the previous patient nor "no allergies".
		expect(
			screen.getByText("*clinical.consultation_patient.loading*"),
		).toBeDefined();
		expect(screen.queryByText(/Ana|Penicilina/)).toBeNull();

		await answer(8, ok(luis));
		expect(screen.getByRole("heading", { level: 1 }).textContent).toBe(
			"Luis Inventado",
		);
		expect(screen.getByText(/0000000008/)).toBeDefined();
		expect(screen.getByText(ALERT)).toBeDefined();
		expect(screen.getByText("Ibuprofeno")).toBeDefined();
		expect(screen.getByText("Látex")).toBeDefined();
		expect(screen.queryByText(/Ana|Penicilina/)).toBeNull();
	});

	it("says nothing about allergies when none are recorded", async () => {
		api.getPatientById.mockResolvedValue(ok({ ...ana, allergies: "[]" }));
		renderPage(7);
		await screen.findByText("Ana Ficticia");
		expect(screen.queryByText(ALERT)).toBeNull();
		expect(screen.queryByText(ERROR)).toBeNull();
	});

	it("says the load failed, and retries without losing the text", async () => {
		api.getPatientById.mockResolvedValueOnce({ success: false });
		renderPage(7);
		await screen.findByText(ERROR);
		fireEvent.change(motive(), { target: { value: "Control anual" } });

		api.getPatientById.mockResolvedValueOnce(ok(ana));
		fireEvent.click(screen.getByRole("button", RETRY));
		await screen.findByText("Penicilina");
		expect(screen.queryByText(ERROR)).toBeNull();
		expect(motive().value).toBe("Control anual");
	});

	it("drops the previous patient at once and ignores a late answer", async () => {
		const answer = deferPatients();
		const router = renderPage(7);
		await act(() => router.navigate(url(8)));
		await answer(7, ok(ana));
		expect(screen.queryByText(/Ana|Penicilina/)).toBeNull();
		await answer(8, ok(luis));
		expect(screen.getByText("Luis Inventado")).toBeDefined();

		// And back: Luis goes away before Ana's answer arrives.
		fireEvent.change(motive(), { target: { value: "Texto de Luis" } });
		await act(() => router.navigate(url(7)));
		expect(screen.queryByText(/Luis|Ibuprofeno/)).toBeNull();
		expect(motive().value).toBe("");
	});

	it("applies the cabecera when the patient arrives late, keeping the text", async () => {
		const answer = deferPatients();
		renderPage(8);
		const field = motive();
		fireEvent.change(field, { target: { value: "Dolor de cabeza" } });
		await answer(8, ok(luis));
		await waitFor(() => expect(screen.getByText(/Dr\. Dos/)).toBeDefined());
		expect(motive()).toBe(field);
		expect(field.value).toBe("Dolor de cabeza");
	});

	it("does not override a doctor picked before the patient arrives", async () => {
		const answer = deferPatients();
		renderPage(8);
		fireEvent.click(screen.getByRole("combobox"));
		const option = await screen.findByRole("option", { name: /Dra\. Uno/ });
		fireEvent.pointerDown(option);
		fireEvent.click(option);
		await waitFor(() =>
			expect(screen.getByRole("combobox").textContent).toContain("Dra. Uno"),
		);
		await answer(8, ok(luis));
		expect(screen.getByRole("combobox").textContent).toContain("Dra. Uno");
	});
});
