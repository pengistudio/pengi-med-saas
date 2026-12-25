import { z } from "zod";
import type { VitalSigns, VitalSignsInput } from "@/api/clinical-service";

/** An optional measurement: a cleared input ("") is not taken, never 0. */
const measurement = (number: z.ZodCoercedNumber) =>
	z.preprocess(
		(value) => (value === "" ? null : value),
		number.optional().nullable(),
	);

/** Vital signs as typed in a form; shared by the consultation and triage. */
export const vitalSignsSchema = z.object({
	weight: measurement(z.coerce.number().positive()),
	height: measurement(z.coerce.number().positive()),
	blood_pressure: z.string().optional(),
	temperature: measurement(z.coerce.number().positive()),
	heart_rate: measurement(z.coerce.number().int().positive()),
	o2_saturation: measurement(z.coerce.number().int().min(0).max(100)),
});

export type VitalSignsValues = z.infer<typeof vitalSignsSchema>;

/** The fields, in display order, with their unit and placeholder. */
export const VITAL_SIGN_FIELDS = [
	{ name: "weight", unit: "kg", placeholder: "0.0", step: "0.1" },
	{ name: "height", unit: "cm", placeholder: "0.0", step: "0.1" },
	{ name: "blood_pressure", unit: "mmHg", placeholder: "120/80" },
	{ name: "temperature", unit: "°C", placeholder: "36.5", step: "0.1" },
	{ name: "heart_rate", unit: "bpm", placeholder: "70" },
	{ name: "o2_saturation", unit: "%", placeholder: "98" },
] as const satisfies readonly {
	name: keyof VitalSignsValues;
	unit: string;
	placeholder: string;
	step?: string;
}[];

/** Form values to the payload: empty measurements are sent as null. */
export function toVitalSignsInput(values: VitalSignsValues): VitalSignsInput {
	return {
		weight: values.weight ?? null,
		height: values.height ?? null,
		blood_pressure: values.blood_pressure || undefined,
		temperature: values.temperature ?? null,
		heart_rate: values.heart_rate ?? null,
		o2_saturation: values.o2_saturation ?? null,
	};
}

/** Stored vital signs to form values (only the measurements that were taken). */
export function fromVitalSigns(vs: VitalSigns): VitalSignsValues {
	const values: VitalSignsValues = {};
	for (const { name } of VITAL_SIGN_FIELDS) {
		const value = vs[name];
		if (value !== null && value !== undefined && value !== "") {
			(values as Record<string, unknown>)[name] = value;
		}
	}
	return values;
}
