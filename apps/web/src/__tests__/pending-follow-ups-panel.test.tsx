import { parseDateOnly } from "@pengi/shared";
import { UiTextProvider } from "@pengi/ui";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import React from "react";
import { beforeEach, expect, it, vi } from "vitest";

const get = vi.fn();
const post = vi.fn();
vi.mock("@/api", () => ({
	apiWithTenant: {
		get: (...args: unknown[]) => get(...args),
		post: (...args: unknown[]) => post(...args),
	},
	noAuthApi: {},
}));
vi.mock("@/store/doctors-store", async (original) => {
	const doctors = [
		{ ID: 4, full_name: "Dr. Paz", active: true },
		{ ID: 7, full_name: "Dra. Vera", active: true },
	];
	return {
		...(await original<typeof import("@/store/doctors-store")>()),
		useDoctors: () => ({ doctors, activeDoctors: doctors, loaded: true }),
		useDoctorStatus: () => ({ doctor: null }),
	};
});
vi.mock("@/components/features/agenda/appointment-type-field", () => ({
	AppointmentTypeField: () => null,
}));
vi.mock("@/components/features/agenda/availability-warning", () => ({
	AvailabilityWarning: () => null,
}));

import type { PendingFollowUp } from "@/api/clinical-service";
import { AppointmentFormDialog } from "@/components/features/appointments/appointment-form-dialog";
import { PendingFollowUpsPanel } from "@/components/features/appointments/pending-follow-ups-panel";

/** The panel and the form it opens, wired as in the agenda. */
function Agenda() {
	const [picked, setPicked] = React.useState<{
		patient: PendingFollowUp;
		date: Date;
	} | null>(null);
	return (
		<>
			<PendingFollowUpsPanel
				refreshKey={0}
				onSchedule={(patient, date) => setPicked({ patient, date })}
			/>
			<AppointmentFormDialog
				open={!!picked}
				onOpenChange={() => {}}
				defaultPatient={picked?.patient}
				defaultDate={picked?.date}
				onSuccess={() => {}}
			/>
		</>
	);
}

beforeEach(() => {
	get.mockReset();
	post.mockReset().mockResolvedValue({ data: { data: {}, message: "" } });
});

// The API sends exactly these fields (TestPendingFollowUps_OnlyThePanelsFieldsInOneQuery).
it("schedules a pending patient from the fields the API sends", async () => {
	get.mockImplementation(async (url: string) => ({
		data: {
			message: "",
			data: url.includes("pending_follow_up=true")
				? {
						items: [
							{
								ID: 12,
								document: "0912345678",
								first_name: "Ana",
								last_name: "Mora",
								full_name: null,
								doctor_id: 7,
								medical_records: [
									{ next_appointment_date: "2027-01-15T00:00:00Z" },
								],
							},
						],
						total: 1,
					}
				: { count: 0 },
		},
	}));
	render(
		<UiTextProvider value={{ textGet: (key) => key }}>
			<Agenda />
		</UiTextProvider>,
	);

	fireEvent.click(await screen.findByRole("button", { name: /Ana Mora/ }));

	const dialog = await screen.findByRole("dialog");
	expect(dialog).toHaveTextContent("0912345678");
	// The patient's own doctor is preselected.
	await waitFor(() => expect(dialog).toHaveTextContent("Dra. Vera"));

	fireEvent.change(dialog.querySelector('input[name="title"]') as Element, {
		target: { value: "Control" },
	});
	fireEvent.submit(dialog.querySelector("form") as Element);
	await waitFor(() => expect(post).toHaveBeenCalled());
	expect(post.mock.calls[0][1]).toMatchObject({
		patient_id: 12,
		doctor_id: 7,
		date: parseDateOnly("2027-01-15T00:00:00Z")?.toISOString(),
	});
});
