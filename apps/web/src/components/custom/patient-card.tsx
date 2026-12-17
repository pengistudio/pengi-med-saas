import { useText } from "@pengi/shared";
import {
	Accordion,
	AccordionContent,
	AccordionItem,
	AccordionTrigger,
	Badge,
	Button,
	Card,
	CardContent,
	Separator,
	Tabs,
	TabsContent,
	TabsList,
	TabsTrigger,
	Text,
} from "@pengi/ui";
import {
	AlertTriangle,
	Pencil,
	Phone,
	Pill,
	Stethoscope,
	UserRound,
} from "lucide-react";
import React from "react";
import type { MedicalRecord, Patient } from "@/api/clinical-service";
import { DoctorName } from "@/components/features/doctors/doctor-name";
import PrescriptionDialog from "@/components/features/patient/prescription-dialog";
import useTenantSettings from "@/hooks/use-tenant-settings";
import { parseAllergies } from "@/lib/allergies";
import { ageInYears } from "@/lib/patient-age";
import { resolvePatientDiagnosis } from "@/lib/patient-diagnosis";

/**
 * Extends `Patient` with optional fields that may be injected
 * by the view layer (e.g. latest prescription, family contacts).
 */
interface PatientCardData extends Patient {
	full_name?: string;
	family_number?: string;
	second_family_number?: string;
	family_members_count?: number;
	latest_prescription?: {
		content: string;
		indications: string;
	} | null;
}

interface PatientCardProps {
	patient: PatientCardData;
	onEditPatient?: () => void;
	/** Latest record, for the diagnosis when the patient has none of its own. */
	latestRecord?: MedicalRecord | null;
}

const NotAvailable = () => <span className="text-muted-foreground">—</span>;

export default function PatientCard({
	patient,
	onEditPatient,
	latestRecord,
}: PatientCardProps) {
	const [showPrescription, setShowPrescription] = React.useState(false);
	const { textGet, formatDate } = useText();
	const { settings } = useTenantSettings();
	const useAgeInput = settings.clinical.patient_age_input;
	const age = ageInYears(patient.birth_date);
	// An estimated birth date only means an age: never show it as a day.
	const showAge = useAgeInput || !!patient.birth_date_estimated;

	const diagnosis = resolvePatientDiagnosis(patient, latestRecord);
	const allergies = parseAllergies(patient.allergies);
	const hasMedicalHistory = !!(
		patient.app?.trim() ||
		patient.apf?.trim() ||
		patient.apqx?.trim()
	);

	return (
		<>
			<Card className="h-fit">
				<CardContent>
					<Tabs defaultValue="resumen">
						<TabsList className="w-full mb-4">
							<TabsTrigger value="resumen" className="flex-1">
								<Text uuid="clinical.patient_card.tab.summary" />
							</TabsTrigger>
							<TabsTrigger value="antecedentes" className="flex-1">
								<Text uuid="clinical.patient_card.tab.history" />
							</TabsTrigger>
							<TabsTrigger value="notas" className="flex-1">
								<Text uuid="clinical.patient_card.tab.notes" />
							</TabsTrigger>
						</TabsList>

						{/* ── Tab: Resumen ── */}
						<TabsContent value="resumen" className="space-y-5 mt-0">
							{/* Personal */}
							<div className="space-y-3">
								<h3 className="flex items-center gap-2 text-sm font-medium">
									<UserRound className="h-4 w-4 text-muted-foreground" />
									<Text uuid="clinical.patient_card.personal_info" />
								</h3>
								<div className="grid gap-2.5 text-sm">
									<div className="grid grid-cols-[110px_1fr] items-center">
										<span className="text-muted-foreground">
											{showAge ? (
												<Text uuid="clinical.patient_card.age" />
											) : (
												<Text uuid="clinical.patient_card.birth_date" />
											)}
										</span>
										<span>
											{age === null ? (
												<NotAvailable />
											) : showAge ? (
												formatAge(age, patient.birth_date_estimated, textGet)
											) : (
												formatDate(patient.birth_date)
											)}
										</span>
									</div>
									<div className="grid grid-cols-[110px_1fr] items-center">
										<span className="text-muted-foreground">
											<Text uuid="clinical.patient_card.gender" />
										</span>
										<span>{formatGender(patient.gender, textGet)}</span>
									</div>
									<div className="grid grid-cols-[110px_1fr] items-center">
										<span className="text-muted-foreground">
											<Text uuid="clinical.patient_card.phone" />
										</span>
										<div className="flex items-center gap-2">
											{patient.phone ? (
												<span>{patient.phone}</span>
											) : (
												<Badge variant="secondary" className="font-normal">
													<Phone className="h-3 w-3 mr-1" />
													<Text uuid="clinical.patient_card.not_registered" />
												</Badge>
											)}
										</div>
									</div>
									{patient.family_number && (
										<div className="grid grid-cols-[110px_1fr] items-center">
											<span className="text-muted-foreground">
												<Text uuid="clinical.patient_card.family_phone" />
											</span>
											<span>{patient.family_number}</span>
										</div>
									)}
									{patient.second_family_number && (
										<div className="grid grid-cols-[110px_1fr] items-center">
											<span className="text-muted-foreground">
												<Text uuid="clinical.patient_card.family_phone_2" />
											</span>
											<span>{patient.second_family_number}</span>
										</div>
									)}
								</div>
							</div>

							<Separator />

							{/* Médica */}
							<div className="space-y-3">
								<h3 className="flex items-center gap-2 text-sm font-medium">
									<Stethoscope className="h-4 w-4 text-muted-foreground" />
									<Text uuid="clinical.patient_card.medical_info" />
								</h3>
								<div className="grid gap-2.5 text-sm">
									<div className="grid grid-cols-[110px_1fr] items-center">
										<span className="text-muted-foreground">
											<Text uuid="clinical.patient_card.insurance" />
										</span>
										{patient.insurance ? (
											<span>{patient.insurance}</span>
										) : (
											<NotAvailable />
										)}
									</div>
									<div className="grid grid-cols-[110px_1fr] items-center">
										<span className="text-muted-foreground">
											<Text uuid="clinical.patient_card.medic" />
										</span>
										<DoctorName
											doctorId={patient.doctor_id}
											legacyName={patient.medic}
											fallback={<NotAvailable />}
										/>
									</div>
									<div className="grid grid-cols-[110px_1fr] items-start">
										<span className="text-muted-foreground">
											<Text uuid="clinical.patient_card.diagnosis" />
										</span>
										{diagnosis ? (
											<span className="wrap-break-word">
												{diagnosis.text}
												{diagnosis.source !== "patient" && (
													<span className="block text-xs text-muted-foreground">
														<Text uuid="clinical.patient.diagnosis.from_assessment" />
													</span>
												)}
											</span>
										) : (
											<NotAvailable />
										)}
									</div>
								</div>
							</div>

							{/* Alergias */}
							{allergies.length > 0 && (
								<>
									<Separator />
									<div className="space-y-2.5">
										<h3 className="flex items-center gap-2 text-sm font-medium text-amber-700 dark:text-amber-500">
											<AlertTriangle className="h-4 w-4" />
											<Text uuid="clinical.patient_card.allergies" />
										</h3>
										<div className="flex flex-wrap gap-2">
											{allergies.map((allergy) => (
												<Badge
													key={allergy}
													className="bg-amber-100 text-amber-800 border-amber-300 hover:bg-amber-100"
													variant="outline"
												>
													{allergy}
												</Badge>
											))}
										</div>
									</div>
								</>
							)}

							{/* Receta */}
							{patient.latest_prescription && (
								<>
									<Separator />
									<div className="space-y-3">
										<h3 className="flex items-center gap-2 text-sm font-medium">
											<Pill className="h-4 w-4 text-muted-foreground" />
											<Text uuid="clinical.patient_card.latest_prescription" />
										</h3>
										<Button
											variant="outline"
											size="sm"
											onClick={() => setShowPrescription(true)}
											className="w-full"
										>
											<Pill className="h-4 w-4 mr-2" />
											<Text uuid="clinical.patient_card.view_prescription" />
										</Button>
									</div>
								</>
							)}
						</TabsContent>

						{/* ── Tab: Antecedentes ── */}
						<TabsContent value="antecedentes" className="mt-0">
							{hasMedicalHistory ? (
								<Accordion multiple className="w-full">
									{patient.app?.trim() && (
										<AccordionItem value="app">
											<AccordionTrigger className="text-sm hover:no-underline">
												<span className="font-medium">
													<Text uuid="clinical.patient_card.app" />
												</span>
											</AccordionTrigger>
											<AccordionContent>
												<p className="text-sm text-muted-foreground whitespace-pre-wrap bg-muted p-3 rounded-md">
													{patient.app}
												</p>
											</AccordionContent>
										</AccordionItem>
									)}
									{patient.apf?.trim() && (
										<AccordionItem value="apf">
											<AccordionTrigger className="text-sm hover:no-underline">
												<span className="font-medium">
													<Text uuid="clinical.patient_card.apf" />
												</span>
											</AccordionTrigger>
											<AccordionContent>
												<p className="text-sm text-muted-foreground whitespace-pre-wrap bg-muted p-3 rounded-md">
													{patient.apf}
												</p>
											</AccordionContent>
										</AccordionItem>
									)}
									{patient.apqx?.trim() && (
										<AccordionItem value="apqx">
											<AccordionTrigger className="text-sm hover:no-underline">
												<span className="font-medium">
													<Text uuid="clinical.patient_card.apqx" />
												</span>
											</AccordionTrigger>
											<AccordionContent>
												<p className="text-sm text-muted-foreground whitespace-pre-wrap bg-muted p-3 rounded-md">
													{patient.apqx}
												</p>
											</AccordionContent>
										</AccordionItem>
									)}
								</Accordion>
							) : (
								<p className="text-sm text-muted-foreground text-center py-8">
									<Text uuid="clinical.patient_card.no_history" />
								</p>
							)}
						</TabsContent>

						{/* ── Tab: Notas ── */}
						<TabsContent value="notas" className="mt-0">
							{patient.notes ? (
								<div className="space-y-3">
									<p className="text-sm whitespace-pre-wrap">{patient.notes}</p>
									{onEditPatient && (
										<Button
											variant="ghost"
											size="sm"
											onClick={onEditPatient}
											className="text-muted-foreground"
										>
											<Pencil className="h-3.5 w-3.5 mr-1.5" />
											<Text uuid="clinical.patient_card.edit_notes" />
										</Button>
									)}
								</div>
							) : (
								<div className="flex flex-col items-center gap-3 py-8">
									<p className="text-sm text-muted-foreground">
										<Text uuid="clinical.patient_card.no_notes" />
									</p>
									{onEditPatient && (
										<Button variant="outline" size="sm" onClick={onEditPatient}>
											<Pencil className="h-3.5 w-3.5 mr-1.5" />
											<Text uuid="clinical.patient_card.add_notes" />
										</Button>
									)}
								</div>
							)}
						</TabsContent>
					</Tabs>
				</CardContent>
			</Card>

			<PrescriptionDialog
				open={showPrescription}
				onOpenChange={setShowPrescription}
				prescription={patient.latest_prescription}
			/>
		</>
	);
}

/** "57 años", or "57 años (aprox.)" when the birth date was estimated. */
export function formatAge(
	age: number,
	estimated: boolean | undefined,
	textGet: (key: string, values?: { count: number }) => string,
): string {
	return textGet(
		estimated
			? "clinical.patient_card.age_years_estimated"
			: "clinical.patient_card.age_years",
		{ count: age },
	);
}

function formatGender(
	gender: string | undefined,
	textGet: (key: string) => string,
): string {
	switch (gender) {
		case "M":
			return textGet("clinical.patient_card.gender.male");
		case "F":
			return textGet("clinical.patient_card.gender.female");
		case "":
		case undefined:
			return textGet("clinical.patient_card.not_registered");
		default:
			return textGet("clinical.patient_card.gender.other");
	}
}
