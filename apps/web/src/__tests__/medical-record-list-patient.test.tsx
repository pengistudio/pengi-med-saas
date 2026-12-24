import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { createMemoryRouter, RouterProvider } from "react-router";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { Patient } from "@/api/clinical-service";
import { DEFAULT_UI_SETTINGS } from "@/api/settings-service";
import MedicalRecords from "@/pages/clincal/patient/medical-record-list";
import { usePatientStore } from "@/store/patient-store";
import { renderWithProviders } from "@/test/test-wrapper";

const api = vi.hoisted(() => ({
	getPatientById: vi.fn(),
	getMedicalRecords: vi.fn(),
	getDeletedMedicalRecords: vi.fn(),
	updateCritical: vi.fn(),
	updateCriticalRevert: vi.fn(),
	bulkDeleteMedicalRecords: vi.fn(),
	deleteMedicalRecord: vi.fn(),
	restoreMedicalRecord: vi.fn(),
	downloadPrescription: vi.fn(),
	updatePrescription: vi.fn(),
}));
vi.mock("@/api/clinical-service", () => api);
vi.mock("@/hooks/use-permission", () => ({
	default: () => ({ checkPermission: () => true }),
}));
vi.mock("@/hooks/use-tenant-settings", () => ({
	default: () => ({ settings: DEFAULT_UI_SETTINGS, saveSettings: vi.fn() }),
}));
vi.mock("@/components/features/ai/ai-summary-panel", () => ({
	AISummaryPanel: () => null,
}));
vi.mock("@/components/features/appointments/no-show-history", () => ({
	NoShowBadge: () => null,
}));
vi.mock("@/components/features/whatsapp/open-chat-button", () => ({
	OpenChatButton: () => null,
}));
vi.mock("@/components/features/patients/follow-up-dialog", () => ({
	FollowUpDialog: () => null,
}));
vi.mock("@/components/features/doctors/doctor-name", () => ({
	DoctorName: () => null,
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
	allergies: '["Ibuprofeno"]',
} as Patient;

const ANA = /Ana|Penicilina|0000000007/;
const PATIENT_ERROR = "*clinical.consultation_patient.error.title*";
const LIST_ERROR = "*portal.section.error*";
const EMPTY = "*clinical.medical_record.empty*";
const RETRY = { name: "*clinical.consultation_patient.error.retry*" };
const NEW = { name: "*clinical.medical_record.new_consultation*" };
const SHOW_DELETED = { name: "*clinical.medical_record.deleted.show*" };
const NEXT_PAGE = { name: /pagination\.next/ };

const ok = (data: unknown) => ({ success: true, data });
const record = (ID: number, motive: string) => ({
	ID,
	motive,
	date: "2026-01-01T00:00:00Z",
});
const records = (motive: string, total_pages = 1) =>
	ok({ items: [record(1, motive)], total_pages });

/** Answers of a mocked call, resolved by hand and in any order. */
function defer(mock: ReturnType<typeof vi.fn>) {
	const answers: Record<number, (value: unknown) => void> = {};
	mock.mockImplementation(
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

function renderPage(url: string) {
	const router = createMemoryRouter(
		[
			{
				path: "/clinical/medical-records/create",
				element: <p>new consultation</p>,
			},
			{
				path: "/clinical/medical-records/:patientId",
				element: <MedicalRecords />,
			},
		],
		{ initialEntries: [url] },
	);
	renderWithProviders(<RouterProvider router={router} />);
	return router;
}
const page = (id: number) => `/clinical/medical-records/${id}`;

beforeEach(() => {
	vi.resetAllMocks();
	usePatientStore.setState({ patient: undefined });
	api.getPatientById.mockImplementation(async (id: number) =>
		ok(id === 7 ? ana : luis),
	);
	api.getMedicalRecords.mockResolvedValue(ok({ items: [], total_pages: 1 }));
	api.getDeletedMedicalRecords.mockResolvedValue(ok([]));
});

// Messages are not loaded in tests: useText renders each key as *key*.
describe("MedicalRecords patient", () => {
	it("shows and acts on the patient of the URL, not the one in the store", async () => {
		usePatientStore.setState({ patient: ana });
		const answer = defer(api.getPatientById);
		const router = renderPage(`${page(8)}?appointment_id=5`);
		expect(screen.queryByText(ANA)).toBeNull();
		expect(screen.queryByRole("button")).toBeNull();
		expect(api.getMedicalRecords).not.toHaveBeenCalled();

		await answer(8, ok(luis));
		expect(screen.getByRole("heading", { level: 1 }).textContent).toContain(
			"Luis Inventado",
		);
		expect(screen.queryByText(ANA)).toBeNull();
		expect(api.getMedicalRecords.mock.calls.every(([id]) => id === 8)).toBe(
			true,
		);

		await act(async () => {
			fireEvent.click(screen.getAllByRole("button", NEW)[0]);
		});
		expect(router.state.location.search).toBe("?patient_id=8&appointment_id=5");
	});

	it("drops the previous patient at once and ignores a late answer", async () => {
		const answer = defer(api.getPatientById);
		const router = renderPage(page(7));
		await act(() => router.navigate(page(8)));
		await answer(7, ok(ana));
		expect(screen.queryByText(ANA)).toBeNull();
		await answer(8, ok(luis));
		expect(screen.getAllByText("Luis Inventado").length).toBeGreaterThan(0);

		await act(() => router.navigate(page(7)));
		expect(screen.queryByText(/Luis|Ibuprofeno/)).toBeNull();
		expect(screen.queryByRole("button")).toBeNull();
	});

	it("ignores late records and deleted records of the previous patient", async () => {
		const answerRecords = defer(api.getMedicalRecords);
		const answerDeleted = defer(api.getDeletedMedicalRecords);
		const router = renderPage(page(7));
		fireEvent.click(await screen.findByRole("button", SHOW_DELETED));
		await act(() => router.navigate(page(8)));
		// The deleted view was closed by the switch.
		fireEvent.click(await screen.findByRole("button", SHOW_DELETED));
		await answerDeleted(8, ok([record(3, "Borrada de Luis")]));
		await answerDeleted(7, ok([record(2, "Borrada de Ana")]));
		expect(screen.getByText("Borrada de Luis")).toBeDefined();
		expect(screen.queryByText("Borrada de Ana")).toBeNull();

		fireEvent.click(
			screen.getByRole("button", {
				name: "*clinical.medical_record.deleted.hide*",
			}),
		);
		await answerRecords(8, records("Control de Luis"));
		await answerRecords(7, records("Control de Ana"));
		expect(screen.getByText("Control de Luis")).toBeDefined();
		expect(screen.queryByText("Control de Ana")).toBeNull();
	});

	it("starts the new patient on page 1", async () => {
		api.getMedicalRecords.mockResolvedValue(records("Control", 3));
		const router = renderPage(page(7));
		await screen.findByText("Control");
		fireEvent.click(screen.getByRole("button", NEXT_PAGE));
		await waitFor(() =>
			expect(api.getMedicalRecords).toHaveBeenLastCalledWith(7, {
				page: 2,
				limit: 10,
			}),
		);
		await act(() => router.navigate(page(8)));
		await waitFor(() =>
			expect(api.getMedicalRecords).toHaveBeenLastCalledWith(8, {
				page: 1,
				limit: 10,
			}),
		);
		expect(api.getMedicalRecords).not.toHaveBeenCalledWith(8, {
			page: 2,
			limit: 10,
		});
	});

	it("does not bring the previous patient back when a change is saved late", async () => {
		const answer = defer(api.updateCritical);
		const router = renderPage(page(7));
		fireEvent.click(
			await screen.findByRole("button", {
				name: "*clinical.medical_record.mark_critical*",
			}),
		);
		await act(() => router.navigate(page(8)));
		await answer(7, ok({ ...ana, critical: true }));
		expect(screen.getAllByText("Luis Inventado").length).toBeGreaterThan(0);
		expect(screen.queryByText(ANA)).toBeNull();
		expect(
			screen.queryByText("*clinical.medical_record.unmark_critical*"),
		).toBeNull();
	});

	it("says the patient could not be loaded, and retries", async () => {
		usePatientStore.setState({ patient: ana });
		api.getPatientById.mockResolvedValueOnce({ success: false });
		renderPage(page(8));
		await screen.findByText(PATIENT_ERROR);
		expect(screen.queryByText(ANA)).toBeNull();
		expect(screen.queryByText(EMPTY)).toBeNull();
		expect(screen.queryByRole("button", NEW)).toBeNull();

		fireEvent.click(screen.getByRole("button", RETRY));
		await waitFor(() =>
			expect(screen.getAllByText("Luis Inventado").length).toBeGreaterThan(0),
		);
		expect(screen.queryByText(PATIENT_ERROR)).toBeNull();
	});

	it("does not show failed records as an empty history, and retries", async () => {
		api.getMedicalRecords.mockResolvedValueOnce({ success: false });
		renderPage(page(8));
		await screen.findByText(LIST_ERROR);
		expect(screen.queryByText(EMPTY)).toBeNull();

		api.getMedicalRecords.mockResolvedValue(records("Control de Luis"));
		fireEvent.click(screen.getByRole("button", RETRY));
		await screen.findByText("Control de Luis");
		expect(screen.queryByText(LIST_ERROR)).toBeNull();
	});
});
