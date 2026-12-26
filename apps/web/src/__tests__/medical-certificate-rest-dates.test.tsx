import { fireEvent, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/test-wrapper";

const api = vi.hoisted(() => ({
	getPatientById: vi.fn(),
	createMedicalCertificate: vi.fn(),
}));
vi.mock("@/api/clinical-service", async (importOriginal) => ({
	...(await importOriginal<typeof import("@/api/clinical-service")>()),
	...api,
}));
vi.mock("@/components/features/doctors/doctor-notices", () => ({
	RegisterDoctorNotice: () => null,
}));
vi.mock("@/components/features/doctors/doctor-select", () => ({
	FormDoctorSelect: () => null,
}));

import GenerateMedicalCertificatePage from "@/pages/clincal/patient/generate-medical-certificate";

const ORIGINAL_TZ = process.env.TZ;
beforeEach(() => {
	process.env.TZ = "America/Guayaquil";
	// 20:00 of March 9th in Ecuador, already the 10th in UTC.
	vi.useFakeTimers({ toFake: ["Date"], now: new Date("2026-03-10T01:00:00Z") });
	api.getPatientById.mockResolvedValue({
		success: true,
		data: { ID: 7, first_name: "Ana", last_name: "Paz", diagnosis: "Gripe" },
	});
	api.createMedicalCertificate.mockResolvedValue({ success: false });
});
afterEach(() => {
	vi.useRealTimers();
	process.env.TZ = ORIGINAL_TZ;
});

describe("medical certificate rest dates", () => {
	it("sends the days shown when it is saved in the evening", async () => {
		renderWithProviders(
			<MemoryRouter initialEntries={["/?patient_id=7"]}>
				<GenerateMedicalCertificatePage />
			</MemoryRouter>,
		);
		fireEvent.change(await screen.findByRole("spinbutton"), {
			target: { value: "3" },
		});
		fireEvent.click(
			screen.getAllByRole("button", { name: /save_certificate/ })[0],
		);

		await waitFor(() =>
			expect(api.createMedicalCertificate).toHaveBeenCalledTimes(1),
		);
		expect(api.createMedicalCertificate.mock.calls[0][1]).toMatchObject({
			rest_days: 3,
			rest_from: "2026-03-09T00:00:00Z",
			rest_to: "2026-03-11T00:00:00Z",
		});
	});
});
