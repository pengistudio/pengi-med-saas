import type { Appointment, Patient } from "@/api/clinical-service";
import type { Doctor } from "@/api/doctors-service";

/** The part of the API's appointment the waiting room reads. */
export type PilotAppointment = Pick<
	Appointment,
	| "ID"
	| "patient_id"
	| "title"
	| "start_time"
	| "end_time"
	| "status"
	| "vital_signs"
> & {
	patient: Pick<Patient, "first_name" | "last_name">;
	doctor: PilotDoctor;
};
export type PilotDoctor = Pick<Doctor, "ID" | "full_name" | "color">;

export type PatientCount = 3 | 25;
export type DoctorCount = 1 | 4;

/** Fixed clock, so delays and screenshots are stable. */
export const PILOT_NOW = new Date(2026, 11, 23, 10, 32);

// Fictional people. Any likeness is a coincidence.
export const DOCTORS: PilotDoctor[] = [
	{ ID: 1, full_name: "Dra. Elisa Vega", color: "#3f6fb5" },
	{ ID: 2, full_name: "Dr. Julián Ortega", color: "#8e4ea6" },
	{ ID: 3, full_name: "Dra. Carla Benavides", color: "#4d8a3f" },
	{ ID: 4, full_name: "Dr. Tomás Iturralde", color: "#b0476b" },
];

type Status = Appointment["status"];
type Row = [
	start: string,
	first: string,
	last: string,
	title: string,
	status: Status,
	doctorId?: number,
	vitals?: "vitals",
];

const THREE: Row[] = [
	["10:00", "Marcos", "Cedeño", "Control", "in_consultation", 1, "vitals"],
	["10:30", "Lucía", "Andrade", "Control", "arrived", 1, "vitals"],
	["11:00", "Andrés", "Paredes", "Primera consulta", "scheduled", 1],
];

const THREE_FOUR_DOCTORS: Row[] = [
	["10:00", "Marcos", "Cedeño", "Control", "in_consultation", 2, "vitals"],
	["10:30", "Lucía", "Andrade", "Control", "arrived", 1, "vitals"],
	["11:00", "Andrés", "Paredes", "Primera consulta", "scheduled", 3],
];

const FULL_ONE_DOCTOR: Row[] = [
	["08:00", "Rosa", "Quimí", "Control", "completed", 1, "vitals"],
	["08:15", "Iván", "Lucero", "Control", "completed", 1, "vitals"],
	["08:30", "Teresa", "Almeida", "Resultados", "completed", 1],
	["08:45", "Bruno", "Salcedo", "Primera consulta", "completed", 1, "vitals"],
	["09:00", "Nora", "Chiriboga", "Control", "completed", 1, "vitals"],
	["09:15", "Gabriel", "Montero", "Control", "completed", 1, "vitals"],
	["09:30", "Sofía", "Granda", "Primera consulta", "scheduled", 1],
	["09:45", "Raúl", "Espinel", "Control", "completed", 1, "vitals"],
	["10:00", "Camila", "Bastidas", "Resultados", "completed", 1, "vitals"],
	["10:15", "Marcos", "Cedeño", "Control", "in_consultation", 1, "vitals"],
	["10:30", "Lucía", "Andrade", "Control", "arrived", 1, "vitals"],
	[
		"10:45",
		"María Fernanda de los Ángeles",
		"Villavicencio Montesdeoca",
		"Control de presión arterial y revisión de medicación",
		"arrived",
		1,
	],
	["11:00", "Andrés", "Paredes", "Primera consulta", "arrived", 1, "vitals"],
	["11:15", "Diego", "Sarmiento", "Control", "scheduled", 1],
	["11:30", "Elena", "Villamar", "Control", "arrived", 1],
	["11:45", "Julia", "Peñafiel", "Resultados", "confirmed", 1],
	["12:00", "Pablo", "Zambrano", "Control", "confirmed", 1],
	["12:15", "Verónica", "Moreta", "Control", "scheduled", 1],
	["12:30", "Hugo", "Terán", "Primera consulta", "scheduled", 1],
	["12:45", "Daniela", "Freire", "Control", "confirmed", 1],
	["13:00", "Óscar", "Balseca", "Control", "scheduled", 1],
	["13:15", "Inés", "Proaño", "Resultados", "scheduled", 1],
	["13:30", "Mateo", "Jaramillo", "Control", "confirmed", 1],
	["13:45", "Clara", "Ubidia", "Primera consulta", "scheduled", 1],
	["14:00", "Emilio", "Rosero", "Control", "scheduled", 1],
];

const FULL_FOUR_DOCTORS: Row[] = [
	["08:30", "Rosa", "Quimí", "Control", "completed", 1, "vitals"],
	["09:00", "Iván", "Lucero", "Control", "completed", 1, "vitals"],
	["09:30", "Teresa", "Almeida", "Resultados", "completed", 1],
	["10:00", "Marcos", "Cedeño", "Control", "in_consultation", 1, "vitals"],
	["10:30", "Lucía", "Andrade", "Control", "arrived", 1, "vitals"],
	["11:00", "Andrés", "Paredes", "Primera consulta", "arrived", 1],
	["11:30", "Elena", "Villamar", "Control", "confirmed", 1],
	["12:00", "Pablo", "Zambrano", "Control", "scheduled", 1],

	["08:30", "Bruno", "Salcedo", "Control", "completed", 2, "vitals"],
	["09:00", "Nora", "Chiriboga", "Control", "completed", 2, "vitals"],
	["09:30", "Gabriel", "Montero", "Control", "in_consultation", 2, "vitals"],
	[
		"10:00",
		"María Fernanda de los Ángeles",
		"Villavicencio Montesdeoca",
		"Control de presión arterial y revisión de medicación",
		"arrived",
		2,
		"vitals",
	],
	["10:30", "Raúl", "Espinel", "Control", "arrived", 2],
	["11:00", "Camila", "Bastidas", "Resultados", "scheduled", 2],
	["11:30", "Diego", "Sarmiento", "Control", "confirmed", 2],

	["09:00", "Julia", "Peñafiel", "Resultados", "completed", 3, "vitals"],
	["09:40", "Verónica", "Moreta", "Control", "completed", 3, "vitals"],
	["10:20", "Sofía", "Granda", "Primera consulta", "scheduled", 3],
	["11:00", "Hugo", "Terán", "Primera consulta", "arrived", 3],
	["11:40", "Daniela", "Freire", "Control", "scheduled", 3],
	["12:20", "Óscar", "Balseca", "Control", "confirmed", 3],

	// Nobody waiting for this one.
	["09:00", "Inés", "Proaño", "Resultados", "completed", 4, "vitals"],
	["09:45", "Mateo", "Jaramillo", "Control", "completed", 4, "vitals"],
	["11:15", "Clara", "Ubidia", "Primera consulta", "scheduled", 4],
	["12:00", "Emilio", "Rosero", "Control", "confirmed", 4],
];

function endTime(start: string, minutes: number) {
	const [h, m] = start.split(":").map(Number);
	const total = h * 60 + m + minutes;
	const pad = (n: number) => String(n).padStart(2, "0");
	return `${pad(Math.floor(total / 60))}:${pad(total % 60)}`;
}

export function pilotDoctors(count: DoctorCount): PilotDoctor[] {
	return DOCTORS.slice(0, count);
}

export function pilotAppointments(
	patients: PatientCount,
	doctors: DoctorCount,
): PilotAppointment[] {
	const small = doctors === 1 ? THREE : THREE_FOUR_DOCTORS;
	const full = doctors === 1 ? FULL_ONE_DOCTOR : FULL_FOUR_DOCTORS;
	const rows = patients === 3 ? small : full;
	return rows.map(
		([start, first, last, title, status, doctorId, vitals], i) => {
			const doctor = DOCTORS.find((d) => d.ID === doctorId) ?? DOCTORS[0];
			return {
				ID: i + 1,
				patient_id: i + 1,
				title,
				start_time: start,
				end_time: endTime(start, doctors === 1 ? 15 : 30),
				status,
				vital_signs: vitals ? { ID: i + 1 } : null,
				patient: { first_name: first, last_name: last },
				doctor,
			};
		},
	);
}
