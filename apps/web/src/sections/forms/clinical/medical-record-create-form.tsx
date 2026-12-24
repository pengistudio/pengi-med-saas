import { type AppText, toDateOnlyString, useText } from "@pengi/shared";
import {
	AlertDialog,
	AlertDialogAction,
	AlertDialogCancel,
	AlertDialogContent,
	AlertDialogDescription,
	AlertDialogFooter,
	AlertDialogHeader,
	AlertDialogTitle,
	Badge,
	Button,
	Card,
	CardContent,
	CardDescription,
	CardHeader,
	CardTitle,
	Dialog,
	DialogContent,
	DialogHeader,
	DialogTitle,
	Form,
	FormInput,
	FormRadioGroup,
	FormTextArea,
	Spinner,
	Tabs,
	TabsContent,
	TabsList,
	TabsTrigger,
	Text,
} from "@pengi/ui";
import {
	Activity,
	BookOpen,
	Calendar,
	ChevronLeft,
	ChevronRight,
	ClipboardList,
	Eye,
	Pill,
	Plus,
	Save,
	Stethoscope,
	Trash,
} from "lucide-react";
import React from "react";
import { type UseFormReturn, useFieldArray, useWatch } from "react-hook-form";
import { useNavigate, useSearchParams } from "react-router";
import { z } from "zod";
import {
	type CreateMedicalRecordPayload,
	createMedicalRecord,
	getAppointmentVitalSigns,
	getMedicalRecords,
	getPatientAppointments,
	type MedicalRecord,
} from "@/api/clinical-service";
import {
	linkPatientAttachment,
	type PatientAttachment,
} from "@/api/patient-attachment-service";
import {
	AIScribeCard,
	SoapDraftTag,
	type SoapKey,
	toScribeVitals,
	useAIDraftSoap,
} from "@/components/features/ai/ai-scribe-card";
import { DoctorSelect } from "@/components/features/doctors/doctor-select";
import { MedicalRecordAttachments } from "@/components/features/patient-attachments/medical-record-attachments";
import { AssessmentSuggestion } from "@/components/features/patients/assessment-suggestion";
import { FormCalendar } from "@/components/forms/form-calendar";
import { FormIcd11Select } from "@/components/forms/form-icd11-select";
import { FormTagInput } from "@/components/forms/form-tag-input";
import { useSoapDraft } from "@/hooks/use-soap-draft";
import useTenantSettings from "@/hooks/use-tenant-settings";
import {
	fromVitalSigns,
	toVitalSignsInput,
	type VitalSignsValues,
	vitalSignsSchema,
} from "./vital-signs-schema";

type VisitType = "first" | "followup";

type PrescriptionMode = "text" | "structured";

const prescriptionItemSchema = z.object({
	medication: z.string(),
	dose: z.string(),
	frequency: z.string(),
	duration: z.string(),
	notes: z.string().optional(),
});

const REQUIRED_ITEM_FIELDS = [
	"medication",
	"dose",
	"frequency",
	"duration",
] as const;

type PrescriptionItem = z.infer<typeof prescriptionItemSchema>;

function isBlankItem(item: PrescriptionItem) {
	return (
		REQUIRED_ITEM_FIELDS.every((key) => !item[key]?.trim()) &&
		!item.notes?.trim()
	);
}

// Items are only validated in structured mode: in free text they are hidden
// and not sent, so their errors would block the submit without being visible.
const prescriptionSchema = z
	.object({
		mode: z.enum(["text", "structured"]).default("text"),
		content: z.string().optional(),
		indications: z.string().optional(),
		items: z.array(prescriptionItemSchema).optional(),
	})
	.superRefine((prescription, ctx) => {
		if (prescription.mode !== "structured") return;
		prescription.items?.forEach((item, index) => {
			for (const key of REQUIRED_ITEM_FIELDS) {
				if (!item[key]) {
					ctx.addIssue({
						code: "custom",
						message: "form.validation.required",
						path: ["items", index, key],
					});
				}
			}
		});
	});

const formSchema = z
	.object({
		date: z.date({ error: "form.validation.required" }),
		motive: z
			.string({ error: "form.validation.required" })
			.min(1, "form.validation.required")
			.max(100, "form.medical_record.error.motive_too_long"),
		observation: z.string().optional(),
		next_appointment_status: z
			.enum(["scheduled", "pending", "not_required"])
			.default("pending"),
		next_appointment_date: z.date().optional(),
		soap_record: z.object({
			subjective: z
				.string({ error: "form.validation.required" })
				.min(1, "form.validation.required"),
			objective: z
				.string({ error: "form.validation.required" })
				.min(1, "form.validation.required"),
			assessment: z
				.string({ error: "form.validation.required" })
				.min(1, "form.validation.required"),
			plan: z
				.string({ error: "form.validation.required" })
				.min(1, "form.validation.required"),
		}),
		prescription: prescriptionSchema.optional(),
		vital_signs: vitalSignsSchema.optional(),
		diagnoses: z
			.array(z.object({ code: z.string(), title: z.string() }))
			.optional(),
		app: z.string().optional(),
		apf: z.string().optional(),
		apqx: z.string().optional(),
		allergies: z.string().optional(),
	})
	.refine(
		(data) =>
			data.next_appointment_status !== "scheduled" ||
			!!data.next_appointment_date,
		{
			message: "form.validation.required",
			path: ["next_appointment_date"],
		},
	);

const TABS = ["consulta", "soap", "complementario"] as const;
type TabId = (typeof TABS)[number];

const CreateMedicalRecordForm = ({
	visitType,
	cabeceraDoctorId,
}: {
	visitType: VisitType;
	/** The patient's médico de cabecera; undefined until the patient loads. */
	cabeceraDoctorId?: number | null;
}) => {
	const [loading, setLoading] = React.useState(false);
	const [lastRecord, setLastRecord] = React.useState<MedicalRecord | null>(
		null,
	);
	const [previewOpen, setPreviewOpen] = React.useState(false);
	const { textGet } = useText();
	const navigate = useNavigate();
	const [searchParams] = useSearchParams();
	const patientId = searchParams.get("patient_id");
	const appointmentId = searchParams.get("appointment_id");
	const clearDraftRef = React.useRef<() => void>(() => {});
	// Files uploaded or picked while writing: the consultation has no ID yet,
	// so they are stored unlinked and linked right after it is created.
	const [pendingAttachments, setPendingAttachments] = React.useState<
		PatientAttachment[]
	>([]);

	// Vital signs taken at triage start the form filled in. They are loaded
	// before mounting it: as defaults they don't trigger the draft autosave.
	// undefined while loading.
	const [triageVitals, setTriageVitals] = React.useState<
		VitalSignsValues | null | undefined
	>(appointmentId ? undefined : null);
	React.useEffect(() => {
		if (!appointmentId) {
			setTriageVitals(null);
			return;
		}
		let cancelled = false;
		getAppointmentVitalSigns(Number(appointmentId)).then((res) => {
			if (cancelled) return;
			setTriageVitals(
				res.success && res.data ? fromVitalSigns(res.data) : null,
			);
		});
		return () => {
			cancelled = true;
		};
	}, [appointmentId]);

	// Who attends: defaults to the user's own profile, then the appointment's
	// doctor, then the patient's cabecera. The appointment's doctor is looked
	// up first (undefined while loading) so the default can use it.
	const [doctorId, setDoctorId] = React.useState<number | null>(null);
	const [appointmentDoctorId, setAppointmentDoctorId] = React.useState<
		number | null | undefined
	>(appointmentId && patientId ? undefined : null);
	React.useEffect(() => {
		if (!appointmentId || !patientId) return;
		let cancelled = false;
		getPatientAppointments(Number(patientId)).then((res) => {
			if (cancelled) return;
			const appointment = res.success
				? res.data?.find((a) => a.ID === Number(appointmentId))
				: undefined;
			setAppointmentDoctorId(appointment?.doctor_id ?? null);
		});
		return () => {
			cancelled = true;
		};
	}, [appointmentId, patientId]);

	React.useEffect(() => {
		if (!patientId) return;
		getMedicalRecords(Number(patientId), { page: 1, limit: 1 }).then((res) => {
			if (res.success && res.data && res.data.items.length > 0) {
				setLastRecord(res.data.items[0]);
			}
		});
	}, [patientId]);

	if (triageVitals === undefined) {
		return (
			<div className="flex h-48 items-center justify-center">
				<Spinner />
			</div>
		);
	}

	return (
		<>
			<Form
				schema={formSchema}
				onSubmit={onSubmit}
				defaultValues={{
					...emptyConsultation(),
					...(triageVitals ? { vital_signs: triageVitals } : {}),
				}}
			>
				{(field) => (
					<FormWithDraft
						field={field}
						patientId={patientId}
						visitType={visitType}
						loading={loading}
						textGet={textGet}
						lastRecord={lastRecord}
						onPreviewLastRecord={() => setPreviewOpen(true)}
						onClearDraftReady={(fn) => {
							clearDraftRef.current = fn;
						}}
						doctorSelect={
							appointmentDoctorId !== undefined && (
								// It applies its default only once: remounted when a cabecera
								// arrives, to try it if no doctor is chosen yet.
								<DoctorSelect
									key={cabeceraDoctorId ?? "none"}
									value={doctorId}
									onChange={setDoctorId}
									fallbacks={[appointmentDoctorId, cabeceraDoctorId]}
								/>
							)
						}
						attachments={
							patientId ? (
								<MedicalRecordAttachments
									patientId={Number(patientId)}
									pendingAttachments={pendingAttachments}
									onPendingChange={setPendingAttachments}
								/>
							) : null
						}
					/>
				)}
			</Form>
			{lastRecord && (
				<LastRecordDialog
					record={lastRecord}
					open={previewOpen}
					onClose={() => setPreviewOpen(false)}
					textGet={textGet}
				/>
			)}
		</>
	);

	async function onSubmit(values: z.infer<typeof formSchema>) {
		if (!patientId) return;
		setLoading(true);

		let prescription: CreateMedicalRecordPayload["prescription"];

		if (values.prescription?.mode !== "structured") {
			const hasText =
				values.prescription?.content || values.prescription?.indications;
			if (hasText) {
				prescription = {
					content: values.prescription?.content || "",
					indications: values.prescription?.indications || "",
					items: [],
				};
			}
		} else {
			const items = values.prescription?.items ?? [];
			if (items.length > 0) {
				const content = items.map((item) => item.medication).join("\n");
				const indications = items
					.map((item) => {
						const usage = [item.dose, item.frequency, item.duration, item.notes]
							.filter(Boolean)
							.join(" — ");
						return usage ? `${item.medication}: ${usage}` : item.medication;
					})
					.join("\n");
				prescription = { content, indications, items };
			}
		}

		const payload = {
			patient_id: Number(patientId),
			// Omitted: the backend picks it (own profile → appointment → cabecera).
			doctor_id: doctorId ?? undefined,
			// Links the consultation to its appointment (and its triage vital signs).
			appointment_id: appointmentId ? Number(appointmentId) : undefined,
			date: values.date.toISOString(),
			motive: values.motive,
			observation: values.observation || "",
			next_appointment_status: values.next_appointment_status,
			next_appointment_date:
				values.next_appointment_status === "scheduled" &&
				values.next_appointment_date
					? toDateOnlyString(values.next_appointment_date)
					: undefined,
			soap_record: values.soap_record,
			prescription,
			diagnoses: values.diagnoses ?? [],
			vital_signs: values.vital_signs
				? toVitalSignsInput(values.vital_signs)
				: undefined,
			visit_type: visitType,
			app: visitType === "first" ? values.app || undefined : undefined,
			apf: visitType === "first" ? values.apf || undefined : undefined,
			apqx: visitType === "first" ? values.apqx || undefined : undefined,
			allergies:
				visitType === "first" ? values.allergies || undefined : undefined,
		};

		try {
			const res = await createMedicalRecord(payload);
			if (res.success) {
				const recordId = res.data?.ID;
				if (recordId && pendingAttachments.length > 0) {
					// A failed link toasts its error; the file stays in the
					// patient's Archivos, linkable later from the consultation.
					await Promise.all(
						pendingAttachments.map((attachment) =>
							linkPatientAttachment(
								Number(patientId),
								attachment.ID,
								recordId,
								{ notifySuccess: false },
							),
						),
					);
				}
				clearDraftRef.current();
				navigate(`/clinical/medical-records/${patientId}`);
			}
		} finally {
			setLoading(false);
		}
	}
};

function FormWithDraft({
	field,
	patientId,
	visitType,
	loading,
	textGet,
	lastRecord,
	onPreviewLastRecord,
	onClearDraftReady,
	attachments,
	doctorSelect,
}: {
	field: UseFormReturn<
		z.input<typeof formSchema>,
		unknown,
		z.infer<typeof formSchema>
	>;
	patientId: string | null;
	visitType: VisitType;
	loading: boolean;
	textGet: AppText["textGet"];
	lastRecord: MedicalRecord | null;
	onPreviewLastRecord: () => void;
	onClearDraftReady: (fn: () => void) => void;
	attachments: React.ReactNode;
	/** Who attends; rendered next to the date. */
	doctorSelect: React.ReactNode;
}) {
	const { formatDateTime } = useText();
	const {
		hasDraft,
		lastSaved,
		clearDraft,
		pendingDraft,
		resumeDraft,
		discardPendingDraft,
	} = useSoapDraft(patientId, field);

	React.useEffect(() => {
		onClearDraftReady(clearDraft);
	}, [clearDraft, onClearDraftReady]);

	return (
		<>
			<AlertDialog open={!!pendingDraft}>
				<AlertDialogContent>
					<AlertDialogHeader>
						<AlertDialogTitle>
							{textGet("form.create_medical_record.draft.pending.title")}
						</AlertDialogTitle>
						<AlertDialogDescription>
							{textGet("form.create_medical_record.draft.pending.description", {
								date: formatDateTime(pendingDraft?.savedAt),
							})}
						</AlertDialogDescription>
					</AlertDialogHeader>
					<AlertDialogFooter>
						<AlertDialogCancel onClick={discardPendingDraft}>
							{textGet("form.create_medical_record.draft.pending.start_new")}
						</AlertDialogCancel>
						<AlertDialogAction onClick={resumeDraft}>
							{textGet("form.create_medical_record.draft.pending.resume")}
						</AlertDialogAction>
					</AlertDialogFooter>
				</AlertDialogContent>
			</AlertDialog>
			<FormInner
				field={field}
				patientId={patientId ? Number(patientId) : undefined}
				visitType={visitType}
				loading={loading}
				textGet={textGet}
				lastRecord={lastRecord}
				onPreviewLastRecord={onPreviewLastRecord}
				hasDraft={hasDraft}
				lastSaved={lastSaved}
				onDiscardDraft={() => {
					clearDraft();
					field.reset(emptyConsultation());
				}}
				attachments={attachments}
				doctorSelect={doctorSelect}
			/>
		</>
	);
}

/** The values a new consultation starts with. */
function emptyConsultation() {
	return {
		date: new Date(),
		// The card is optional: "scheduled" would make the date required.
		next_appointment_status: "pending" as const,
		prescription: { mode: "text" as const, items: [] },
	};
}

function FormInner({
	field,
	patientId,
	visitType,
	loading,
	textGet,
	lastRecord,
	onPreviewLastRecord,
	hasDraft,
	lastSaved,
	onDiscardDraft,
	attachments,
	doctorSelect,
}: {
	field: UseFormReturn<
		z.input<typeof formSchema>,
		unknown,
		z.infer<typeof formSchema>
	>;
	/** For the AI scribe; absent before a patient is picked. */
	patientId?: number;
	visitType: VisitType;
	loading: boolean;
	textGet: AppText["textGet"];
	lastRecord: MedicalRecord | null;
	onPreviewLastRecord: () => void;
	hasDraft: boolean;
	lastSaved: Date | null;
	onDiscardDraft: () => void;
	attachments: React.ReactNode;
	/** Who attends; rendered next to the date. */
	doctorSelect: React.ReactNode;
}) {
	const [activeTab, setActiveTab] = React.useState<TabId>("consulta");
	const [footerStuck, setFooterStuck] = React.useState(false);
	const sentinelRef = React.useRef<HTMLDivElement>(null);

	React.useEffect(() => {
		const sentinel = sentinelRef.current;
		if (!sentinel) return;
		const observer = new IntersectionObserver(
			([entry]) => setFooterStuck(!entry.isIntersecting),
			{ threshold: 0 },
		);
		observer.observe(sentinel);
		return () => observer.disconnect();
	}, []);

	const { fields, append, remove } = useFieldArray({
		name: "prescription.items",
		control: field.control,
	});
	const { settings } = useTenantSettings();
	const { show_vital_signs, show_diagnoses, diagnosis_system } =
		settings.clinical;

	const watchedMotive = useWatch({ control: field.control, name: "motive" });
	const watchedNextAppointmentStatus = useWatch({
		control: field.control,
		name: "next_appointment_status",
	});
	const watchedSoap = useWatch({
		control: field.control,
		name: "soap_record",
	});
	const aiDraft = useAIDraftSoap();

	const watchedPrescription = useWatch({
		control: field.control,
		name: "prescription",
	});
	const prescriptionMode: PrescriptionMode =
		watchedPrescription?.mode ?? "text";

	// Back to free text: medications added but never filled are dropped, so
	// an empty one doesn't linger in the draft or reappear in structured mode.
	function changePrescriptionMode(mode: PrescriptionMode) {
		if (mode === "text") {
			const items = field.getValues("prescription.items") ?? [];
			const blank = items.flatMap((item, index) =>
				isBlankItem(item) ? [index] : [],
			);
			if (blank.length > 0) remove(blank);
			field.clearErrors("prescription.items");
		}
		field.setValue("prescription.mode", mode, { shouldDirty: true });
	}
	const watchedDiagnoses = useWatch({
		control: field.control,
		name: "diagnoses",
	});
	const tabDone: Record<TabId, boolean> = {
		consulta: !!watchedMotive,
		soap: !!(
			watchedSoap?.subjective &&
			watchedSoap?.objective &&
			watchedSoap?.assessment &&
			watchedSoap?.plan
		),
		complementario: !!(
			(watchedDiagnoses && watchedDiagnoses.length > 0) ||
			watchedPrescription?.content ||
			watchedPrescription?.indications ||
			(watchedPrescription?.items && watchedPrescription.items.length > 0)
		),
	};

	const tabNames: Record<TabId, string> = {
		consulta: textGet("form.create_medical_record.tab.consulta"),
		soap: "SOAP",
		complementario: textGet("form.create_medical_record.tab.complementario"),
	};

	function goTo(tab: TabId) {
		setActiveTab(tab);
	}

	function goNext() {
		const idx = TABS.indexOf(activeTab);
		if (idx < TABS.length - 1) setActiveTab(TABS[idx + 1]);
	}

	function goPrev() {
		const idx = TABS.indexOf(activeTab);
		if (idx > 0) setActiveTab(TABS[idx - 1]);
	}

	const isFirst = activeTab === TABS[0];
	const isLast = activeTab === TABS[TABS.length - 1];

	return (
		<div className="max-w-5xl mx-auto flex flex-col gap-4">
			{/* Tab navigation */}
			<Tabs
				value={activeTab}
				onValueChange={(v) => setActiveTab(v as TabId)}
				className="w-full mb-16"
			>
				<TabsList className="w-full">
					<TabsTrigger value="consulta" className="flex-1 gap-1.5">
						<Calendar className="h-3.5 w-3.5 shrink-0" />
						<Text uuid="form.create_medical_record.tab.consulta" />
					</TabsTrigger>
					<TabsTrigger value="soap" className="flex-1 gap-1.5">
						<Stethoscope className="h-3.5 w-3.5 shrink-0" />
						SOAP
					</TabsTrigger>
					<TabsTrigger value="complementario" className="flex-1 gap-1.5">
						<BookOpen className="h-3.5 w-3.5 shrink-0" />
						<Text uuid="form.create_medical_record.tab.complementario" />
					</TabsTrigger>
				</TabsList>

				{/* ── Tab 1: Consulta (General + Vitals + Antecedentes on first visit) ── */}
				<TabsContent value="consulta" className="mt-4 space-y-4 pb-4">
					<Card>
						<CardHeader>
							<CardTitle>
								<Text uuid="form.create_medical_record.title" />
							</CardTitle>
							<CardDescription>
								<Text uuid="form.create_medical_record.description" />
							</CardDescription>
						</CardHeader>
						<CardContent className="space-y-4">
							<div className="grid md:grid-cols-2 grid-cols-1 gap-4">
								<FormCalendar
									field={field}
									name="date"
									label={textGet("form.create_medical_record.date")}
									showMonthYearDropdowns
								/>
								{doctorSelect}
							</div>
							<FormTextArea
								field={field}
								name="motive"
								label={<Text uuid="form.create_medical_record.motive" />}
								placeholder={textGet(
									"form.create_medical_record.motive.placeholder",
								)}
								description={textGet(
									"form.create_medical_record.motive.description",
								)}
								rows={3}
							/>
							<FormTextArea
								field={field}
								name="observation"
								label={<Text uuid="form.create_medical_record.observation" />}
								placeholder={textGet(
									"form.create_medical_record.observation.placeholder",
								)}
								isOptional
								rows={2}
							/>
						</CardContent>
					</Card>

					{show_vital_signs && (
						<Card className="border-l-4 border-l-rose-500">
							<CardHeader>
								<div className="flex items-center gap-3">
									<div className="flex h-9 w-9 items-center justify-center rounded-lg bg-rose-500 text-white">
										<Activity className="h-4 w-4" />
									</div>
									<div>
										<CardTitle className="text-base">
											<Text uuid="form.create_medical_record.vital_signs.title" />
										</CardTitle>
										<p className="text-sm text-muted-foreground">
											<Text uuid="form.create_medical_record.vital_signs.description" />
										</p>
									</div>
								</div>
							</CardHeader>
							<CardContent>
								<div className="grid md:grid-cols-3 grid-cols-2 gap-4">
									<FormInput
										field={field}
										name="vital_signs.weight"
										type="number"
										step="0.1"
										label={textGet(
											"form.create_medical_record.vital_signs.weight",
										)}
										placeholder="0.0"
										endAddon={
											<span className="text-muted-foreground text-sm px-2">
												kg
											</span>
										}
										isOptional
									/>
									<FormInput
										field={field}
										name="vital_signs.height"
										type="number"
										step="0.1"
										label={textGet(
											"form.create_medical_record.vital_signs.height",
										)}
										placeholder="0.0"
										endAddon={
											<span className="text-muted-foreground text-sm px-2">
												cm
											</span>
										}
										isOptional
									/>
									<FormInput
										field={field}
										name="vital_signs.blood_pressure"
										label={textGet(
											"form.create_medical_record.vital_signs.blood_pressure",
										)}
										placeholder="120/80"
										endAddon={
											<span className="text-muted-foreground text-sm px-2">
												mmHg
											</span>
										}
										isOptional
									/>
									<FormInput
										field={field}
										name="vital_signs.temperature"
										type="number"
										step="0.1"
										label={textGet(
											"form.create_medical_record.vital_signs.temperature",
										)}
										placeholder="36.5"
										endAddon={
											<span className="text-muted-foreground text-sm px-2">
												°C
											</span>
										}
										isOptional
									/>
									<FormInput
										field={field}
										name="vital_signs.heart_rate"
										type="number"
										label={textGet(
											"form.create_medical_record.vital_signs.heart_rate",
										)}
										placeholder="70"
										endAddon={
											<span className="text-muted-foreground text-sm px-2">
												bpm
											</span>
										}
										isOptional
									/>
									<FormInput
										field={field}
										name="vital_signs.o2_saturation"
										type="number"
										label={textGet(
											"form.create_medical_record.vital_signs.o2_saturation",
										)}
										placeholder="98"
										endAddon={
											<span className="text-muted-foreground text-sm px-2">
												%
											</span>
										}
										isOptional
									/>
								</div>
							</CardContent>
						</Card>
					)}

					{visitType === "first" && (
						<Card className="border-l-4 border-l-indigo-500">
							<CardHeader>
								<div className="flex items-center gap-3">
									<div className="flex h-9 w-9 items-center justify-center rounded-lg bg-indigo-500 text-white">
										<ClipboardList className="h-4 w-4" />
									</div>
									<div>
										<CardTitle className="text-base">
											<Text uuid="form.create_medical_record.tab.historia_clinica" />
										</CardTitle>
									</div>
								</div>
							</CardHeader>
							<CardContent className="space-y-4">
								<FormTextArea
									field={field}
									name="app"
									placeholder={textGet(
										"form.create_medical_record.app.placeholder",
									)}
									label={<Text uuid="form.create_medical_record.app" />}
									isOptional
								/>
								<FormTextArea
									field={field}
									name="apf"
									placeholder={textGet(
										"form.create_medical_record.apf.placeholder",
									)}
									label={<Text uuid="form.create_medical_record.apf" />}
									isOptional
								/>
								<FormTextArea
									field={field}
									name="apqx"
									placeholder={textGet(
										"form.create_medical_record.apqx.placeholder",
									)}
									label={<Text uuid="form.create_medical_record.apqx" />}
									isOptional
								/>
								<FormTagInput
									field={field}
									name="allergies"
									placeholder={textGet(
										"form.create_medical_record.allergies.placeholder",
									)}
									label={textGet("form.create_medical_record.allergies")}
									isOptional
								/>
							</CardContent>
						</Card>
					)}
				</TabsContent>

				{/* ── Tab 2: SOAP ── */}
				<TabsContent value="soap" className="mt-4 pb-4">
					{/* SOAP step indicator */}
					<div className="flex items-center gap-2 mb-5">
						{(
							[
								{
									letter: "S",
									color: "bg-primary",
									key: "subjective",
									label: textGet(
										"form.create_medical_record.soap.subjective.title",
									),
								},
								{
									letter: "O",
									color: "bg-emerald-500",
									key: "objective",
									label: textGet(
										"form.create_medical_record.soap.objective.title",
									),
								},
								{
									letter: "A",
									color: "bg-orange-500",
									key: "assessment",
									label: textGet(
										"form.create_medical_record.soap.assessment.title",
									),
								},
								{
									letter: "P",
									color: "bg-teal-500",
									key: "plan",
									label: textGet("form.create_medical_record.soap.plan.title"),
								},
							] as const
						).map((step, i) => (
							<React.Fragment key={step.key}>
								<div className="flex items-center gap-2">
									<div
										className={`h-7 w-7 rounded-full ${step.color} text-white flex items-center justify-center text-xs font-bold`}
									>
										{step.letter}
									</div>
									<span className="text-xs text-muted-foreground hidden sm:inline">
										{step.label}
									</span>
								</div>
								{i < 3 && <div className="flex-1 h-px bg-border max-w-8" />}
							</React.Fragment>
						))}
					</div>

					<div className="space-y-4">
						{patientId && (
							<AIScribeCard
								patientId={patientId}
								onApplied={aiDraft.record}
								getSoap={() => field.getValues("soap_record") ?? {}}
								applySoap={(values) => {
									for (const [key, value] of Object.entries(values)) {
										field.setValue(
											`soap_record.${key as SoapKey}`,
											value ?? "",
											{ shouldDirty: true, shouldValidate: true },
										);
									}
								}}
								getContext={() => ({
									motive: field.getValues("motive"),
									vitals: toScribeVitals(field.getValues("vital_signs")),
								})}
								diagnoses={
									show_diagnoses ? (watchedDiagnoses ?? []) : undefined
								}
								onAddDiagnosis={
									show_diagnoses
										? (d) => {
												const current = field.getValues("diagnoses") ?? [];
												if (current.some((x) => x.code === d.code)) return;
												field.setValue("diagnoses", [...current, d], {
													shouldDirty: true,
												});
											}
										: undefined
								}
							/>
						)}
						{/* S — Subjective */}
						<Card className="border-l-4 border-l-primary">
							<CardHeader className="pb-3">
								<div className="flex items-center gap-3">
									<div className="flex h-8 w-8 items-center justify-center rounded-lg bg-primary text-primary-foreground text-sm font-bold">
										S
									</div>
									<div>
										<CardTitle className="flex items-center gap-2 text-base">
											<Text uuid="form.create_medical_record.soap.subjective.title" />
											<SoapDraftTag
												control={field.control}
												name="subjective"
												applied={aiDraft.applied}
											/>
										</CardTitle>
										<p className="text-xs text-muted-foreground">
											<Text uuid="form.create_medical_record.soap.subjective.description" />
										</p>
									</div>
								</div>
							</CardHeader>
							<CardContent>
								<FormTextArea
									field={field}
									name="soap_record.subjective"
									label={
										<Text uuid="form.create_medical_record.soap.subjective" />
									}
									placeholder={textGet(
										"form.create_medical_record.soap.subjective.placeholder",
									)}
									rows={4}
								/>
							</CardContent>
						</Card>

						{/* O — Objective */}
						<Card className="border-l-4 border-l-emerald-500">
							<CardHeader className="pb-3">
								<div className="flex items-center gap-3">
									<div className="flex h-8 w-8 items-center justify-center rounded-lg bg-emerald-500 text-white text-sm font-bold">
										O
									</div>
									<div>
										<CardTitle className="flex items-center gap-2 text-base">
											<Text uuid="form.create_medical_record.soap.objective.title" />
											<SoapDraftTag
												control={field.control}
												name="objective"
												applied={aiDraft.applied}
											/>
										</CardTitle>
										<p className="text-xs text-muted-foreground">
											<Text uuid="form.create_medical_record.soap.objective.description" />
										</p>
									</div>
								</div>
							</CardHeader>
							<CardContent>
								<FormTextArea
									field={field}
									name="soap_record.objective"
									label={
										<Text uuid="form.create_medical_record.soap.objective" />
									}
									placeholder={textGet(
										"form.create_medical_record.soap.objective.placeholder",
									)}
									rows={4}
								/>
							</CardContent>
						</Card>

						{/* A — Assessment */}
						<Card className="border-l-4 border-l-orange-500">
							<CardHeader className="pb-3">
								<div className="flex items-center gap-3">
									<div className="flex h-8 w-8 items-center justify-center rounded-lg bg-orange-500 text-white text-sm font-bold">
										A
									</div>
									<div>
										<CardTitle className="flex items-center gap-2 text-base">
											<Text uuid="form.create_medical_record.soap.assessment.title" />
											<SoapDraftTag
												control={field.control}
												name="assessment"
												applied={aiDraft.applied}
											/>
										</CardTitle>
										<p className="text-xs text-muted-foreground">
											<Text uuid="form.create_medical_record.soap.assessment.description" />
										</p>
									</div>
								</div>
							</CardHeader>
							<CardContent>
								<AssessmentSuggestion
									previous={lastRecord?.soap_record?.assessment}
									current={watchedSoap?.assessment}
									onUse={(text) =>
										field.setValue("soap_record.assessment", text, {
											shouldDirty: true,
											shouldValidate: true,
										})
									}
								/>
								<FormTextArea
									field={field}
									name="soap_record.assessment"
									label={
										<Text uuid="form.create_medical_record.soap.assessment" />
									}
									placeholder={textGet(
										"form.create_medical_record.soap.assessment.placeholder",
									)}
									rows={4}
								/>
							</CardContent>
						</Card>

						{/* P — Plan */}
						<Card className="border-l-4 border-l-teal-500">
							<CardHeader className="pb-3">
								<div className="flex items-center gap-3">
									<div className="flex h-8 w-8 items-center justify-center rounded-lg bg-teal-500 text-white text-sm font-bold">
										P
									</div>
									<div>
										<CardTitle className="flex items-center gap-2 text-base">
											<Text uuid="form.create_medical_record.soap.plan.title" />
											<SoapDraftTag
												control={field.control}
												name="plan"
												applied={aiDraft.applied}
											/>
										</CardTitle>
										<p className="text-xs text-muted-foreground">
											<Text uuid="form.create_medical_record.soap.plan.description" />
										</p>
									</div>
								</div>
							</CardHeader>
							<CardContent>
								<FormTextArea
									field={field}
									name="soap_record.plan"
									label={<Text uuid="form.create_medical_record.soap.plan" />}
									placeholder={textGet(
										"form.create_medical_record.soap.plan.placeholder",
									)}
									rows={4}
								/>
							</CardContent>
						</Card>
					</div>
				</TabsContent>

				{/* ── Tab 3: Complementario (Diagnoses + Prescription) ── */}
				<TabsContent value="complementario" className="mt-4 space-y-4 pb-4">
					{/* Próxima Cita Sugerida */}
					<Card className="border-l-4 border-l-cyan-500">
						<CardHeader>
							<div className="flex items-center gap-3">
								<div className="flex h-9 w-9 items-center justify-center rounded-lg bg-cyan-500 text-white">
									<Calendar className="h-4 w-4" />
								</div>
								<div>
									<CardTitle className="text-base">
										<Text uuid="form.create_medical_record.next_appointment" />
									</CardTitle>
									<CardDescription className="text-xs">
										<Text uuid="form.optional" />
									</CardDescription>
								</div>
							</div>
						</CardHeader>
						<CardContent className="space-y-4">
							<FormRadioGroup
								field={field}
								name="next_appointment_status"
								options={[
									{
										value: "scheduled",
										label: textGet(
											"clinical.next_appointment_status.scheduled",
										),
									},
									{
										value: "pending",
										label: textGet("clinical.next_appointment_status.pending"),
									},
									{
										value: "not_required",
										label: textGet(
											"clinical.next_appointment_status.not_required",
										),
									},
								]}
							/>
							{watchedNextAppointmentStatus === "scheduled" && (
								<div className="grid md:grid-cols-2 grid-cols-1 gap-4">
									<FormCalendar
										field={field}
										name="next_appointment_date"
										label={textGet(
											"form.create_medical_record.next_appointment",
										)}
										showMonthYearDropdowns
										futureYears={30}
									/>
								</div>
							)}
						</CardContent>
					</Card>

					{show_diagnoses && (
						<Card className="border-l-4 border-l-blue-500">
							<CardHeader>
								<div className="flex items-center gap-3">
									<div className="flex h-9 w-9 items-center justify-center rounded-lg bg-blue-500 text-white">
										<BookOpen className="h-4 w-4" />
									</div>
									<div>
										<CardTitle className="text-base flex items-center gap-2">
											<Text uuid="form.create_medical_record.diagnoses" />
											<span className="text-xs font-mono bg-blue-100 dark:bg-blue-900/40 text-blue-700 dark:text-blue-300 px-1.5 py-0.5 rounded">
												{diagnosis_system === "cie10" ? "CIE-10" : "CIE-11"}
											</span>
											<span className="text-xs text-muted-foreground font-normal">
												(<Text uuid="form.optional" />)
											</span>
										</CardTitle>
									</div>
								</div>
							</CardHeader>
							<CardContent>
								<FormIcd11Select
									field={field}
									name="diagnoses"
									isOptional
									system={diagnosis_system}
								/>
							</CardContent>
						</Card>
					)}

					<Card className="border-l-4 border-l-violet-500">
						<CardHeader>
							<div className="flex items-center gap-3">
								<div className="flex h-9 w-9 items-center justify-center rounded-lg bg-violet-500 text-white">
									<Pill className="h-4 w-4" />
								</div>
								<div>
									<CardTitle className="text-base">
										<Text uuid="form.create_medical_record.prescription.title" />
									</CardTitle>
									<p className="text-sm text-muted-foreground">
										<Text uuid="form.create_medical_record.prescription.description" />
									</p>
								</div>
							</div>
						</CardHeader>
						<CardContent>
							<Tabs
								value={prescriptionMode}
								onValueChange={(v) =>
									changePrescriptionMode(v as PrescriptionMode)
								}
							>
								<TabsList>
									<TabsTrigger value="text">
										<Text uuid="form.create_medical_record.prescription.tab.text" />
									</TabsTrigger>
									<TabsTrigger value="structured">
										<Text uuid="form.create_medical_record.prescription.tab.structured" />
									</TabsTrigger>
								</TabsList>

								<TabsContent value="text" className="space-y-4 pt-4">
									<FormTextArea
										field={field}
										name="prescription.content"
										label={
											<Text uuid="form.create_medical_record.prescription.content" />
										}
										isOptional
										rows={4}
									/>
									<FormTextArea
										field={field}
										name="prescription.indications"
										label={
											<Text uuid="form.create_medical_record.prescription.indications" />
										}
										isOptional
										rows={3}
									/>
								</TabsContent>

								<TabsContent value="structured" className="pt-4 space-y-3">
									<div className="flex justify-end">
										<Button
											type="button"
											variant="outline"
											size="sm"
											onClick={() =>
												append({
													medication: "",
													dose: "",
													frequency: "",
													duration: "",
													notes: "",
												})
											}
										>
											<Plus className="mr-2 h-4 w-4" />
											<Text uuid="form.create_medical_record.prescription.add_item" />
										</Button>
									</div>
									{fields.length === 0 && (
										<p className="text-sm text-muted-foreground text-center py-8 border border-dashed rounded-lg">
											<Text uuid="form.create_medical_record.prescription.items.empty" />
										</p>
									)}
									{fields.map((f, index) => (
										<div
											key={f.id}
											className="border rounded-lg p-4 space-y-3 bg-muted/20"
										>
											<div className="flex items-center justify-between mb-1">
												<span className="text-xs font-medium text-muted-foreground uppercase tracking-wide">
													{textGet(
														"form.create_medical_record.prescription.item.number",
														{ number: index + 1 },
													)}
												</span>
												<Button
													type="button"
													variant="ghost"
													size="sm"
													className="h-7 w-7 p-0 text-destructive hover:text-destructive"
													onClick={() => remove(index)}
												>
													<Trash className="h-3.5 w-3.5" />
												</Button>
											</div>
											<div className="grid md:grid-cols-2 grid-cols-1 gap-3">
												<FormInput
													field={field}
													name={`prescription.items.${index}.medication`}
													label={textGet(
														"form.create_medical_record.prescription.item.medication",
													)}
													placeholder={textGet(
														"form.create_medical_record.prescription.item.medication.placeholder",
													)}
												/>
												<FormInput
													field={field}
													name={`prescription.items.${index}.dose`}
													label={textGet(
														"form.create_medical_record.prescription.item.dose",
													)}
													placeholder={textGet(
														"form.create_medical_record.prescription.item.dose.placeholder",
													)}
												/>
												<FormInput
													field={field}
													name={`prescription.items.${index}.frequency`}
													label={textGet(
														"form.create_medical_record.prescription.item.frequency",
													)}
													placeholder={textGet(
														"form.create_medical_record.prescription.item.frequency.placeholder",
													)}
												/>
												<FormInput
													field={field}
													name={`prescription.items.${index}.duration`}
													label={textGet(
														"form.create_medical_record.prescription.item.duration",
													)}
													placeholder={textGet(
														"form.create_medical_record.prescription.item.duration.placeholder",
													)}
												/>
											</div>
											<FormInput
												field={field}
												name={`prescription.items.${index}.notes`}
												label={textGet(
													"form.create_medical_record.prescription.item.notes",
												)}
												placeholder={textGet(
													"form.create_medical_record.prescription.item.notes.placeholder",
												)}
												isOptional
											/>
										</div>
									))}
								</TabsContent>
							</Tabs>
						</CardContent>
					</Card>

					{attachments}
				</TabsContent>
			</Tabs>

			{/* Sentinel — detected to know when footer is sticky */}
			<div ref={sentinelRef} className="h-px" />

			{/* Sticky bottom action bar */}
			<div
				className={`sticky z-10 bg-background/95 backdrop-blur-sm px-4 py-3 transition-all ${
					footerStuck
						? "bottom-3 -mx-1 border border-border rounded-2xl shadow-[0_4px_24px_rgba(0,0,0,0.10)] dark:shadow-[0_4px_24px_rgba(0,0,0,0.35)]"
						: "bottom-0 -mx-1"
				}`}
			>
				<div className="flex items-center justify-between gap-3">
					{/* Left: last record preview + draft status */}
					<div className="flex items-center gap-2 shrink-0">
						{lastRecord && (
							<Button
								type="button"
								variant="ghost"
								size="sm"
								className="text-muted-foreground"
								onClick={onPreviewLastRecord}
							>
								<Eye className="mr-1.5 h-4 w-4" />
								<span className="hidden sm:inline">
									<Text uuid="form.create_medical_record.preview_last" />
								</span>
							</Button>
						)}
						{hasDraft && lastSaved && (
							<div className="flex items-center gap-1.5">
								<Badge
									variant="outline"
									className="text-xs text-muted-foreground gap-1 hidden sm:flex"
								>
									<Save className="h-3 w-3" />
									{textGet("form.create_medical_record.draft.saved")}
								</Badge>
								<Button
									type="button"
									variant="ghost"
									size="sm"
									className="text-muted-foreground text-xs h-7 px-2"
									onClick={onDiscardDraft}
								>
									{textGet("form.create_medical_record.draft.discard")}
								</Button>
							</div>
						)}
					</div>

					{/* Center: tab step dots */}
					<div className="flex items-center gap-2">
						{TABS.map((tab, index) => (
							<button
								key={tab}
								type="button"
								aria-label={textGet("form.create_medical_record.nav.step", {
									step: index + 1,
									name: tabNames[tab],
								})}
								aria-current={activeTab === tab ? "step" : undefined}
								onClick={() => goTo(tab)}
								className={`rounded-full transition-all ${
									activeTab === tab
										? "h-2.5 w-2.5 bg-primary"
										: tabDone[tab]
											? "h-2 w-2 bg-emerald-500"
											: "h-2 w-2 bg-muted-foreground/25"
								}`}
							/>
						))}
					</div>

					{/* Right: navigation + submit */}
					<div className="flex items-center gap-2 shrink-0">
						{!isFirst && (
							<Button
								type="button"
								variant="outline"
								size="sm"
								onClick={goPrev}
								aria-label={textGet("appointments.nav.previous")}
							>
								<ChevronLeft className="h-4 w-4" />
								<span className="hidden sm:inline ml-1">
									{textGet("appointments.nav.previous")}
								</span>
							</Button>
						)}
						{!isLast ? (
							<Button
								key="nav-next"
								type="button"
								size="sm"
								onClick={goNext}
								aria-label={textGet("appointments.nav.next")}
							>
								<span className="hidden sm:inline mr-1">
									{textGet("appointments.nav.next")}
								</span>
								<ChevronRight className="h-4 w-4" />
							</Button>
						) : (
							<Button
								key="nav-submit"
								type="submit"
								disabled={loading}
								size="sm"
							>
								<Plus className="mr-1.5 h-4 w-4" />
								<Text uuid="form.create_medical_record.submit" />
							</Button>
						)}
					</div>
				</div>
			</div>
		</div>
	);
}

function LastRecordDialog({
	record,
	open,
	onClose,
	textGet,
}: {
	record: MedicalRecord;
	open: boolean;
	onClose: () => void;
	textGet: AppText["textGet"];
}) {
	const { formatDate } = useText();
	const date = formatDate(record.date);

	return (
		<Dialog open={open} onOpenChange={(v) => !v && onClose()}>
			<DialogContent className="sm:max-w-3xl max-h-[80vh] overflow-y-auto">
				<DialogHeader>
					<DialogTitle className="flex items-center gap-2">
						<Eye className="h-4 w-4" />
						<Text uuid="form.create_medical_record.preview_last.title" />
						<span className="text-sm font-normal text-muted-foreground">
							— {date}
						</span>
					</DialogTitle>
				</DialogHeader>

				<div className="space-y-4 pt-2">
					<div>
						<p className="text-xs font-medium text-muted-foreground uppercase tracking-wide mb-1">
							<Text uuid="form.create_medical_record.motive" />
						</p>
						<p className="text-sm">{record.motive}</p>
					</div>

					{record.observation && (
						<div>
							<p className="text-xs font-medium text-muted-foreground uppercase tracking-wide mb-1">
								<Text uuid="form.create_medical_record.observation" />
							</p>
							<p className="text-sm">{record.observation}</p>
						</div>
					)}

					{record.soap_record && (
						<div className="grid gap-3 border rounded-md p-4">
							<p className="text-xs font-medium text-muted-foreground uppercase tracking-wide">
								SOAP
							</p>
							{(["subjective", "objective", "assessment", "plan"] as const).map(
								(key) =>
									record.soap_record?.[key] ? (
										<div key={key}>
											<p className="text-xs font-medium capitalize text-muted-foreground mb-0.5">
												{textGet(`form.create_medical_record.soap.${key}`)}
											</p>
											<p className="text-sm whitespace-pre-wrap">
												{record.soap_record[key]}
											</p>
										</div>
									) : null,
							)}
						</div>
					)}

					{record.vital_signs && (
						<div className="border rounded-md p-4">
							<p className="text-xs font-medium text-muted-foreground uppercase tracking-wide mb-2">
								<Text uuid="form.create_medical_record.vital_signs.title" />
							</p>
							<div className="grid grid-cols-2 gap-2 text-sm sm:grid-cols-3">
								{record.vital_signs.weight && (
									<span>
										{textGet("form.create_medical_record.vital_signs.weight")}:{" "}
										<strong>{record.vital_signs.weight} kg</strong>
									</span>
								)}
								{record.vital_signs.height && (
									<span>
										{textGet("form.create_medical_record.vital_signs.height")}:{" "}
										<strong>{record.vital_signs.height} cm</strong>
									</span>
								)}
								{record.vital_signs.blood_pressure && (
									<span>
										{textGet(
											"form.create_medical_record.vital_signs.blood_pressure",
										)}
										: <strong>{record.vital_signs.blood_pressure}</strong>
									</span>
								)}
								{record.vital_signs.temperature && (
									<span>
										{textGet(
											"form.create_medical_record.vital_signs.temperature",
										)}
										: <strong>{record.vital_signs.temperature} °C</strong>
									</span>
								)}
								{record.vital_signs.heart_rate && (
									<span>
										{textGet(
											"form.create_medical_record.vital_signs.heart_rate",
										)}
										: <strong>{record.vital_signs.heart_rate} bpm</strong>
									</span>
								)}
								{record.vital_signs.o2_saturation && (
									<span>
										{textGet(
											"form.create_medical_record.vital_signs.o2_saturation",
										)}
										: <strong>{record.vital_signs.o2_saturation}%</strong>
									</span>
								)}
							</div>
						</div>
					)}

					{record.diagnoses && record.diagnoses.length > 0 && (
						<div>
							<p className="text-xs font-medium text-muted-foreground uppercase tracking-wide mb-2">
								<Text uuid="form.create_medical_record.diagnoses" />
							</p>
							<div className="flex flex-wrap gap-2">
								{record.diagnoses.map((d) => (
									<Badge key={d.code} variant="secondary">
										<span className="font-mono mr-1">{d.code}</span> {d.title}
									</Badge>
								))}
							</div>
						</div>
					)}

					{record.prescription &&
						(record.prescription.content ||
							record.prescription.indications) && (
							<div className="border rounded-md p-4">
								<p className="text-xs font-medium text-muted-foreground uppercase tracking-wide mb-2">
									<Text uuid="form.create_medical_record.prescription.title" />
								</p>
								{record.prescription.content && (
									<p className="text-sm whitespace-pre-wrap">
										{record.prescription.content}
									</p>
								)}
								{record.prescription.indications && (
									<p className="text-sm text-muted-foreground whitespace-pre-wrap mt-1">
										{record.prescription.indications}
									</p>
								)}
							</div>
						)}
				</div>
			</DialogContent>
		</Dialog>
	);
}

export default CreateMedicalRecordForm;
