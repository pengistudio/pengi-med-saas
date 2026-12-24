import { useText } from "@pengi/shared";
import { Button, Skeleton } from "@pengi/ui";
import { AlertTriangle, RefreshCw } from "lucide-react";
import type { Patient } from "@/api/clinical-service";
import { formatAge } from "@/components/custom/patient-card";
import { parseAllergies } from "@/lib/allergies";
import { patientDisplayName } from "@/lib/exam-orders";
import { ageInYears } from "@/lib/patient-age";

interface ConsultationPatientHeaderProps {
	/** undefined while loading, null when it could not be loaded. */
	patient: Patient | null | undefined;
	onRetry: () => void;
}

/**
 * Whose consultation is being written: name, age, document and allergies,
 * always on screen while scrolling. Sticky, so it must sit directly in the
 * container that holds the form. A failed load says so: it must never look
 * like a patient without allergies.
 */
export function ConsultationPatientHeader({
	patient,
	onRetry,
}: ConsultationPatientHeaderProps) {
	return (
		// Negative offsets cancel the shell's <main> padding (p-4 md:p-6), where
		// the form would show through above the header.
		<header className="sticky -top-4 z-20 -mx-1 px-1 md:-top-6 border-b bg-background py-2">
			<div className="mx-auto w-full max-w-5xl">
				{patient ? (
					<PatientIdentity patient={patient} />
				) : patient === null ? (
					<LoadError onRetry={onRetry} />
				) : (
					<LoadingIdentity />
				)}
			</div>
		</header>
	);
}

function PatientIdentity({ patient }: { patient: Patient }) {
	const { textGet } = useText();
	const age = ageInYears(patient.birth_date);
	const allergies = parseAllergies(patient.allergies);
	const details = [
		age !== null && formatAge(age, patient.birth_date_estimated, textGet),
		patient.document,
	].filter(Boolean);

	return (
		<div className="space-y-1.5">
			<div className="flex flex-wrap items-baseline gap-x-3">
				<h1 className="min-w-0 text-xl font-bold tracking-tight text-foreground wrap-anywhere sm:text-2xl">
					{patientDisplayName(patient)}
				</h1>
				{details.length > 0 && (
					<p className="text-sm text-muted-foreground tabular-nums">
						{details.join(" · ")}
					</p>
				)}
			</div>
			{allergies.length > 0 && (
				<div className="flex flex-col gap-x-3 gap-y-1 rounded-lg border border-warning bg-warning/10 px-3 py-1.5 text-sm sm:flex-row sm:items-start">
					{/* The count tells there are more when the list scrolls. */}
					<p className="flex shrink-0 items-center gap-2 font-semibold text-warning">
						<AlertTriangle className="size-4 shrink-0" aria-hidden />
						<span>
							{textGet("form.create_medical_record.allergy_alert.title")} (
							{allergies.length})
						</span>
					</p>
					<ul className="flex max-h-16 min-w-0 flex-wrap gap-x-1.5 gap-y-1 overflow-y-auto">
						{allergies.map((allergy) => (
							<li
								key={allergy}
								className="rounded-md border border-warning px-2 text-foreground wrap-anywhere"
							>
								{allergy}
							</li>
						))}
					</ul>
				</div>
			)}
		</div>
	);
}

function LoadError({ onRetry }: { onRetry: () => void }) {
	const { textGet } = useText();
	return (
		<div
			role="alert"
			className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between"
		>
			<div className="min-w-0">
				<h1 className="flex items-start gap-2 font-semibold text-foreground">
					<AlertTriangle
						className="mt-1 size-4 shrink-0 text-warning"
						aria-hidden
					/>
					{textGet("clinical.consultation_patient.error.title")}
				</h1>
				<p className="text-sm text-muted-foreground">
					{textGet("clinical.consultation_patient.error.description")}
				</p>
			</div>
			<Button
				type="button"
				variant="outline"
				className="h-12 shrink-0 self-start sm:self-auto"
				onClick={onRetry}
			>
				<RefreshCw aria-hidden />
				{textGet("clinical.consultation_patient.error.retry")}
			</Button>
		</div>
	);
}

function LoadingIdentity() {
	const { textGet } = useText();
	return (
		<div role="status" className="flex flex-wrap items-center gap-x-3 gap-y-1">
			<span className="sr-only">
				{textGet("clinical.consultation_patient.loading")}
			</span>
			<Skeleton className="h-7 w-56 sm:h-8" />
			<Skeleton className="h-4 w-36" />
		</div>
	);
}
