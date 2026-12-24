import { useText } from "@pengi/shared";
import { Button } from "@pengi/ui";
import React from "react";
import { useNavigate, useSearchParams } from "react-router";
import { getPatientById, type Patient } from "@/api/clinical-service";
import { PageHeader } from "@/components/custom/page-header";
import { AISummaryPanel } from "@/components/features/ai/ai-summary-panel";
import { RegisterDoctorNotice } from "@/components/features/doctors/doctor-notices";
import { ConsultationPatientHeader } from "@/components/features/patients/consultation-patient-header";
import { PatientSearch } from "@/components/features/patients/patient-search";
import { patientDisplayName } from "@/lib/exam-orders";
import CreateMedicalRecordForm from "@/sections/forms/clinical/medical-record-create-form";
import VisitTypeChooser from "@/sections/forms/clinical/visit-type-chooser";

/**
 * The patient named in the URL, the only source of whose consultation this is.
 * The answer is kept with the ID it was asked for, so another patient's data
 * never shows, not even in the render right after `patient_id` changes.
 * `patient` is undefined while loading and null when it could not be loaded.
 */
function useConsultationPatient(patientId: number | undefined) {
	const [answer, setAnswer] = React.useState<{
		patientId: number;
		patient: Patient | null;
	}>();
	const [attempt, setAttempt] = React.useState(0);

	// `attempt` re-runs the load on retry.
	React.useEffect(() => {
		if (!patientId) return;
		let cancelled = false;
		getPatientById(patientId).then((res) => {
			if (cancelled) return;
			const loaded =
				res.success && res.data?.ID === patientId ? res.data : null;
			setAnswer({ patientId, patient: loaded });
		});
		return () => {
			cancelled = true;
		};
	}, [patientId, attempt]);

	return {
		patient: answer?.patientId === patientId ? answer?.patient : undefined,
		retry: () => {
			setAnswer(undefined);
			setAttempt((n) => n + 1);
		},
	};
}

const CreateMedicalRecordPage = () => {
	const { textGet } = useText();
	const navigate = useNavigate();
	const [searchParams, setSearchParams] = useSearchParams();
	const patientId = Number(searchParams.get("patient_id")) || undefined;
	const rawVisitType = searchParams.get("visit_type");
	const visitType =
		rawVisitType === "first" || rawVisitType === "followup"
			? rawVisitType
			: null;

	const { patient, retry } = useConsultationPatient(patientId);

	const setParam = (key: string, value: string | null) => {
		const next = new URLSearchParams(searchParams);
		if (value === null) next.delete(key);
		else next.set(key, value);
		setSearchParams(next);
	};

	return (
		<main className="grid grid-cols-1 items-start gap-4">
			<RegisterDoctorNotice />
			{!patientId ? (
				// Started without a patient (the create button): pick one first.
				<div className="mx-auto w-full max-w-xl space-y-4">
					<PageHeader
						title={textGet("clinical.medical_record.new_consultation")}
						description={textGet(
							"clinical.medical_record.pick_patient.description",
						)}
					/>
					<PatientSearch
						onPick={(picked) => setParam("patient_id", String(picked.ID))}
						onCreate={() => navigate("/clinical/create?then=consult")}
					/>
				</div>
			) : visitType ? (
				// Keyed by patient: nothing typed or loaded for one carries over to
				// another. One container, so the header sticks along the whole form.
				<div key={patientId} className="flex min-w-0 flex-col gap-4">
					<ConsultationPatientHeader patient={patient} onRetry={retry} />
					<div className="mx-auto mb-4 w-full max-w-5xl">
						<AISummaryPanel patientId={patientId} compact />
					</div>

					<CreateMedicalRecordForm
						visitType={visitType}
						cabeceraDoctorId={patient?.doctor_id}
					/>
				</div>
			) : (
				<VisitTypeChooser
					onSelect={(v) => setParam("visit_type", v)}
					subject={
						patient && (
							<div className="flex items-center gap-2 rounded-full border bg-card py-1 pr-1 pl-3 text-sm">
								<span className="font-medium">
									{patientDisplayName(patient)}
								</span>
								<span className="text-muted-foreground">
									{patient.document}
								</span>
								<Button
									variant="ghost"
									size="sm"
									className="h-7 rounded-full"
									onClick={() => setParam("patient_id", null)}
								>
									{textGet("clinical.medical_record.pick_patient.change")}
								</Button>
							</div>
						)
					}
				/>
			)}
		</main>
	);
};

export default CreateMedicalRecordPage;
