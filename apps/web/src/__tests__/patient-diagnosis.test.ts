import { describe, expect, it } from "vitest";
import type { MedicalRecord, Patient } from "@/api/clinical-service";
import { resolvePatientDiagnosis } from "@/lib/patient-diagnosis";

const record = (extra: Partial<MedicalRecord> = {}) =>
	({
		diagnoses: [],
		soap_record: { assessment: "" },
		...extra,
	}) as unknown as MedicalRecord;

const patient = (extra: Partial<Patient> = {}) =>
	({ diagnosis: "", ...extra }) as Patient;

describe("resolvePatientDiagnosis", () => {
	it("prefers the patient's own diagnosis", () => {
		const r = record({
			diagnoses: [{ code: "J00", title: "Rinofaringitis" }],
			soap_record: { assessment: "Gripe" } as MedicalRecord["soap_record"],
		});
		expect(
			resolvePatientDiagnosis(patient({ diagnosis: " Asma " }), r),
		).toEqual({ text: "Asma", source: "patient" });
	});

	it("then the CIE-10 descriptions of the latest record", () => {
		const r = record({
			diagnoses: [
				{ code: "J00", title: "Rinofaringitis" },
				{ code: "R50", title: "Fiebre" },
			],
			soap_record: { assessment: "Gripe" } as MedicalRecord["soap_record"],
		});
		expect(resolvePatientDiagnosis(patient(), r)).toEqual({
			text: "Rinofaringitis; Fiebre",
			source: "cie10",
		});
	});

	it("then the SOAP assessment, using medical_records[0] by default", () => {
		const r = record({
			soap_record: { assessment: " Gripe " } as MedicalRecord["soap_record"],
		});
		expect(resolvePatientDiagnosis(patient({ medical_records: [r] }))).toEqual({
			text: "Gripe",
			source: "assessment",
		});
	});

	it("is null when there is nothing", () => {
		expect(resolvePatientDiagnosis(patient())).toBeNull();
		expect(
			resolvePatientDiagnosis(patient({ medical_records: [record()] })),
		).toBeNull();
	});
});
