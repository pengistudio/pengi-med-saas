import { describe, expect, it } from "vitest";
import type { VitalSigns } from "@/api/clinical-service";
import {
	fromVitalSigns,
	toVitalSignsInput,
	vitalSignsSchema,
} from "@/sections/forms/clinical/vital-signs-schema";

describe("vital signs form values", () => {
	it("keeps only the measurements that were taken", () => {
		const stored = {
			ID: 4,
			medical_record_id: null,
			appointment_id: 9,
			weight: 70,
			height: null,
			blood_pressure: "",
			temperature: 36.5,
		} as VitalSigns;

		expect(fromVitalSigns(stored)).toEqual({ weight: 70, temperature: 36.5 });
	});

	it("sends empty measurements as null and an empty pressure as absent", () => {
		expect(toVitalSignsInput({ weight: 70, blood_pressure: "" })).toEqual({
			weight: 70,
			height: null,
			blood_pressure: undefined,
			temperature: null,
			heart_rate: null,
			o2_saturation: null,
		});
	});

	it("reads a cleared measurement as not taken, never as 0", () => {
		const cleared = vitalSignsSchema.parse({
			weight: "",
			height: "",
			blood_pressure: "",
			temperature: "",
			heart_rate: "",
			o2_saturation: "",
		});

		expect(toVitalSignsInput(cleared)).toEqual({
			weight: null,
			height: null,
			blood_pressure: undefined,
			temperature: null,
			heart_rate: null,
			o2_saturation: null,
		});
	});

	it("still reads typed measurements as numbers and rejects bad ones", () => {
		expect(
			vitalSignsSchema.parse({ weight: "70.5", o2_saturation: "98" }),
		).toEqual({ weight: 70.5, o2_saturation: 98 });
		expect(vitalSignsSchema.safeParse({ o2_saturation: "101" }).success).toBe(
			false,
		);
		expect(vitalSignsSchema.safeParse({ weight: "0" }).success).toBe(false);
	});
});
