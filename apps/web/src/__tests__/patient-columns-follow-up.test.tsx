import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { Patient } from "@/api/clinical-service";
import {
	NextAppointmentCell,
	needsFollowUp,
	PatientNameCell,
} from "@/sections/columns/clinical/patient-columns";
import { renderWithProviders } from "@/test/test-wrapper";

const patient = (extra: Partial<Patient> = {}): Patient =>
	({
		ID: 1,
		first_name: "Ana",
		last_name: "Perez",
		critical: false,
		follow_up_state: "off",
		...extra,
	}) as Patient;

const withRecord = (
	status: "scheduled" | "pending" | "not_required",
	date?: string,
) =>
	[
		{ next_appointment_status: status, next_appointment_date: date },
	] as unknown as Patient["medical_records"];

const upcoming = () => {
	const date = new Date();
	date.setDate(date.getDate() + 10);
	return [
		{
			date: date.toISOString(),
			status: "scheduled",
			start_time: "09:00",
			end_time: "09:30",
		},
	] as unknown as Patient["appointments"];
};

describe("needsFollowUp", () => {
	it("is true only for due_soon and overdue", () => {
		expect(needsFollowUp(patient({ follow_up_state: "due_soon" }))).toBe(true);
		expect(needsFollowUp(patient({ follow_up_state: "overdue" }))).toBe(true);
		expect(needsFollowUp(patient({ follow_up_state: "ok" }))).toBe(false);
		expect(needsFollowUp(patient({ follow_up_state: "scheduled" }))).toBe(
			false,
		);
	});
});

describe("PatientNameCell", () => {
	it("shows the follow-up badge when due soon or overdue", () => {
		renderWithProviders(
			<PatientNameCell
				patient={patient({
					follow_up_state: "overdue",
					follow_up_due_date: "2026-11-01",
				})}
			/>,
		);
		expect(screen.getByTestId("follow-up-badge")).toBeTruthy();
	});

	it("shows no badge when the follow-up is fine", () => {
		renderWithProviders(
			<PatientNameCell patient={patient({ follow_up_state: "ok" })} />,
		);
		expect(screen.queryByTestId("follow-up-badge")).toBeNull();
	});

	it("keeps the critical look instead of the yellow badge", () => {
		renderWithProviders(
			<PatientNameCell
				patient={patient({ critical: true, follow_up_state: "overdue" })}
			/>,
		);
		expect(screen.queryByTestId("follow-up-badge")).toBeNull();
	});
});

describe("NextAppointmentCell priorities", () => {
	it("a scheduled appointment wins over everything", () => {
		renderWithProviders(
			<NextAppointmentCell
				patient={patient({
					appointments: upcoming(),
					follow_up_state: "overdue",
					follow_up_due_date: "2026-11-01",
					medical_records: withRecord("not_required"),
				})}
			/>,
		);
		expect(screen.getByText(/09:00/)).toBeTruthy();
		expect(screen.queryByText(/appointment\.estimated/)).toBeNull();
	});

	it("alta beats the suggested date and the estimate", () => {
		renderWithProviders(
			<NextAppointmentCell
				patient={patient({
					follow_up_state: "overdue",
					follow_up_due_date: "2026-11-01",
					medical_records: withRecord("not_required", "2026-12-20"),
				})}
			/>,
		);
		expect(screen.getByText(/appointment\.not_required/)).toBeTruthy();
	});

	it("the doctor-suggested date beats the estimate", () => {
		renderWithProviders(
			<NextAppointmentCell
				patient={patient({
					follow_up_state: "ok",
					follow_up_due_date: "2027-01-10",
					medical_records: withRecord("pending", "2026-12-20"),
				})}
			/>,
		);
		expect(screen.getByText(/appointment\.suggested/)).toBeTruthy();
	});

	it("falls back to the estimated follow-up date", () => {
		renderWithProviders(
			<NextAppointmentCell
				patient={patient({
					follow_up_state: "due_soon",
					follow_up_due_date: "2027-01-10",
					medical_records: withRecord("pending"),
				})}
			/>,
		);
		expect(screen.getByText(/appointment\.estimated/)).toBeTruthy();
	});

	it("shows pending-without-date when there is no estimate", () => {
		renderWithProviders(
			<NextAppointmentCell
				patient={patient({ medical_records: withRecord("pending") })}
			/>,
		);
		expect(screen.getByText(/appointment\.pending_no_date/)).toBeTruthy();
	});

	it("ignores the estimate when follow-up is off or discharged", () => {
		for (const state of ["off", "discharged"] as const) {
			const { unmount } = renderWithProviders(
				<NextAppointmentCell
					patient={patient({
						follow_up_state: state,
						follow_up_due_date: "2027-01-10",
					})}
				/>,
			);
			expect(screen.queryByText(/appointment\.estimated/)).toBeNull();
			unmount();
		}
	});
});
