import { useText } from "@pengi/shared";
import type { WaitingStatus } from "./model";

/**
 * The existing i18n texts both variants pick by status. Written as literal keys
 * so the catalog test in @pengi/shared checks them.
 */
export function usePilotLabels() {
	const { textGet } = useText();
	const lane: Record<WaitingStatus, string> = {
		scheduled: textGet("waiting_room.column.scheduled"),
		arrived: textGet("appointments.status.arrived"),
		in_consultation: textGet("appointments.status.in_consultation"),
		completed: textGet("appointments.status.completed"),
	};
	const empty: Record<WaitingStatus, string> = {
		scheduled: textGet("waiting_room.lane.empty.scheduled"),
		arrived: textGet("waiting_room.lane.empty.arrived"),
		in_consultation: textGet("waiting_room.lane.empty.in_consultation"),
		completed: textGet("waiting_room.lane.empty.completed"),
	};
	/** The button that moves a patient into each status. */
	const advance: Record<Exclude<WaitingStatus, "scheduled">, string> = {
		arrived: textGet("waiting_room.advance.arrived"),
		in_consultation: textGet("waiting_room.advance.in_consultation"),
		completed: textGet("waiting_room.advance.completed"),
	};
	const confirmed = textGet("appointments.status.confirmed");
	const editVitals = textGet("waiting_room.vital_signs.edit");
	const recordVitals = textGet("waiting_room.vital_signs.record");
	return {
		lane,
		empty,
		advance,
		confirmed,
		vitalsAction: (taken: boolean) => (taken ? editVitals : recordVitals),
	};
}
