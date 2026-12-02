import type { MedicalRecord, Patient } from "@/api/clinical-service";

export interface PatientDiagnosis {
	text: string;
	/** "patient" = the patient's own field; the others come from the latest record. */
	source: "patient" | "cie10" | "assessment";
}

/**
 * The diagnosis to show for a patient: the patient's own field, else the
 * CIE-10 descriptions of the latest record, else its SOAP assessment.
 * `latestRecord` defaults to the one preloaded on the patient list.
 */
export function resolvePatientDiagnosis(
	patient: Pick<Patient, "diagnosis" | "medical_records">,
	latestRecord?: MedicalRecord | null,
): PatientDiagnosis | null {
	const own = patient.diagnosis?.trim();
	if (own) return { text: own, source: "patient" };

	const record = latestRecord ?? patient.medical_records?.[0];
	if (!record) return null;

	const cie10 = (Array.isArray(record.diagnoses) ? record.diagnoses : [])
		.map((d) => d.title?.trim() || d.code?.trim())
		.filter(Boolean)
		.join("; ");
	if (cie10) return { text: cie10, source: "cie10" };

	const assessment = record.soap_record?.assessment?.trim();
	if (assessment) return { text: assessment, source: "assessment" };
	return null;
}
