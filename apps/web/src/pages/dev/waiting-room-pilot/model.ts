import type { PilotAppointment } from "./fixtures";

export type WaitingStatus =
	| "scheduled"
	| "arrived"
	| "in_consultation"
	| "completed";

/** Same path and threshold as the current screen (waiting-room.tsx). */
export const FLOW: WaitingStatus[] = [
	"scheduled",
	"arrived",
	"in_consultation",
	"completed",
];
export const LATE_AFTER_MINUTES = 5;

/** What the buttons of both variants do; the page keeps it in local state. */
export interface PilotActions {
	move: (id: number, status: WaitingStatus) => void;
	vitals: (id: number) => void;
	records: (id: number) => void;
	display: () => void;
	refresh: () => void;
}

/** A confirmed appointment still has to check in. */
export function laneOf(status: string): string {
	return status === "confirmed" ? "scheduled" : status;
}

export function fullName(a: PilotAppointment) {
	return `${a.patient.first_name} ${a.patient.last_name}`;
}

/** Minutes a patient still to check in is late, or 0 under the threshold. */
export function minutesLate(a: PilotAppointment, now: Date) {
	if (laneOf(a.status) !== "scheduled") return 0;
	const [h, m] = a.start_time.split(":").map(Number);
	const late = now.getHours() * 60 + now.getMinutes() - (h * 60 + m);
	return late >= LATE_AFTER_MINUTES ? late : 0;
}

/** Appointments per lane by start time, optionally only one doctor's. */
export function byLane(appointments: PilotAppointment[], doctorId?: number) {
	const lanes: Record<WaitingStatus, PilotAppointment[]> = {
		scheduled: [],
		arrived: [],
		in_consultation: [],
		completed: [],
	};
	const sorted = [...appointments].sort((a, b) =>
		a.start_time.localeCompare(b.start_time),
	);
	for (const a of sorted) {
		if (doctorId !== undefined && a.doctor.ID !== doctorId) continue;
		const lane = laneOf(a.status);
		if (lane in lanes) lanes[lane as WaitingStatus].push(a);
	}
	return lanes;
}

/**
 * Who is next: of the patients already waiting ("arrived"), the one with the
 * earliest appointment. It is the order the current screen's column implies.
 * The API stores no arrival time, so "first to arrive" can't be computed; a
 * patient who arrives late therefore goes back to the front.
 */
export function nextFor(
	appointments: PilotAppointment[],
	doctorId?: number,
): PilotAppointment | undefined {
	return byLane(appointments, doctorId).arrived[0];
}

/** Up to four names for the five-second test: the answer and likely mix-ups. */
export function testChoices(
	appointments: PilotAppointment[],
	doctorId?: number,
): string[] {
	const own = byLane(appointments, doctorId);
	const all = byLane(appointments);
	const candidates = [
		own.arrived[0],
		own.in_consultation[0],
		own.arrived[1],
		own.scheduled[0],
		all.arrived[0],
		all.arrived[1],
		all.scheduled[0],
	];
	const names = candidates.flatMap((a) => (a ? [fullName(a)] : []));
	return [...new Set(names)].slice(0, 4).sort((a, b) => a.localeCompare(b));
}
