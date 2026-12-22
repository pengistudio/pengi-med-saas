import { useMessageStore } from "@pengi/shared";
import { UiTextProvider } from "@pengi/ui";
import { act, fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { beforeEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({
	getAllPatientsWithLastFollowUp: vi.fn(),
}));

vi.mock("@/api/clinical-service", () => ({
	...mocks,
	deleteMultiplePatients: vi.fn(),
	setPatientsWhatsAppOptIn: vi.fn(),
}));
vi.mock("@/hooks/use-permission", () => ({
	default: () => ({ checkPermission: () => false }),
}));
vi.mock("@/components/features/doctors/doctor-notices", () => ({
	RegisterDoctorNotice: () => null,
}));
vi.mock("@/sections/columns/clinical/patient-columns", () => ({
	usePatientColumns: () => [{ accessorKey: "last_name", header: "name" }],
}));

import Clinical from "@/pages/clincal/patient/patient-list";
import { useClinicalListStore } from "@/store/clinical-list-store";

const PLACEHOLDER = /clinical\.patient\.search\.placeholder/;

const renderList = () =>
	render(
		<UiTextProvider value={{ textGet: (key) => key }}>
			<MemoryRouter>
				<Clinical />
			</MemoryRouter>
		</UiTextProvider>,
	);

const wait = (ms: number) =>
	act(async () => {
		await vi.advanceTimersByTimeAsync(ms);
	});

const lastQuery = () =>
	mocks.getAllPatientsWithLastFollowUp.mock.lastCall?.[0] as {
		page: number;
		search: string;
	};

const respondWithPages = (total_pages: number) =>
	mocks.getAllPatientsWithLastFollowUp.mockResolvedValue({
		success: true,
		data: { items: [{ ID: 1, last_name: "Villacis" }], total: 1, total_pages },
	});

describe("patient list memory", () => {
	beforeEach(() => {
		vi.useFakeTimers();
		localStorage.clear();
		act(() => {
			useMessageStore.setState({ lang: "en", messages: {} });
			useClinicalListStore.setState({ patientSearch: "", patientPage: 1 });
		});
		mocks.getAllPatientsWithLastFollowUp.mockReset();
		respondWithPages(5);
		return () => vi.useRealTimers();
	});

	it("keeps the search and page when coming back to the list", async () => {
		const { unmount } = renderList();
		fireEvent.change(screen.getByPlaceholderText(PLACEHOLDER), {
			target: { value: "villacis" },
		});
		await wait(500);
		expect(lastQuery()).toMatchObject({ search: "villacis", page: 1 });
		act(() => useClinicalListStore.getState().setPatientPage(3));
		await wait(0);
		unmount();

		mocks.getAllPatientsWithLastFollowUp.mockClear();
		renderList();
		// Past the search debounce, which must not send it back to page 1.
		await wait(1000);
		expect(screen.getByPlaceholderText(PLACEHOLDER)).toHaveValue("villacis");
		expect(mocks.getAllPatientsWithLastFollowUp).toHaveBeenCalledOnce();
		expect(lastQuery()).toMatchObject({ search: "villacis", page: 3 });
	});

	it("starts at page 1 when the search changes", async () => {
		useClinicalListStore.setState({ patientSearch: "vill", patientPage: 3 });
		renderList();
		fireEvent.change(screen.getByPlaceholderText(PLACEHOLDER), {
			target: { value: "" },
		});
		await wait(500);
		expect(lastQuery()).toMatchObject({ search: "", page: 1 });
	});

	it("goes to the last page when the remembered one is gone", async () => {
		respondWithPages(2);
		useClinicalListStore.setState({ patientPage: 4 });
		renderList();
		await wait(0);
		expect(lastQuery()).toMatchObject({ page: 2 });
	});

	it("never writes the search to localStorage", async () => {
		act(() => useClinicalListStore.getState().setPatientSearch("villacis"));
		expect(JSON.stringify({ ...localStorage })).not.toContain("villacis");
	});
});
