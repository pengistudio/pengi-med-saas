import { parseDateOnly, toDateOnlyString, useText } from "@pengi/shared";
import {
	Button,
	Card,
	CardContent,
	CardDescription,
	CardHeader,
	CardTitle,
	Form,
	FormRadioGroup,
	FormTextArea,
	Text,
} from "@pengi/ui";
import {
	Calendar,
	Check,
	ClipboardList,
	FileText,
	Stethoscope,
} from "lucide-react";
import React from "react";
import { type UseFormReturn, useWatch } from "react-hook-form";
import { useNavigate, useParams } from "react-router";
import { z } from "zod";
import {
	getMedicalRecordById,
	type MedicalRecord,
	updateMedicalRecord,
} from "@/api/clinical-service";
import {
	AIScribeCard,
	SoapDraftTag,
	type SoapKey,
	useAIDraftSoap,
} from "@/components/features/ai/ai-scribe-card";
import { FormDoctorSelect } from "@/components/features/doctors/doctor-select";
import { MedicalRecordAttachments } from "@/components/features/patient-attachments/medical-record-attachments";
import { FormCalendar } from "@/components/forms/form-calendar";

// An imported consultation keeps what the source file had: SOAP sections may be
// empty and the motive longer than the form allows, and saving an edit must not
// force the user to make content up.
function buildFormSchema(imported: boolean) {
	const motive = z
		.string({ error: "form.validation.required" })
		.min(1, "form.validation.required");
	const soapText = z
		.string({ error: "form.validation.required" })
		.min(imported ? 0 : 1, "form.validation.required");

	return z
		.object({
			date: z.date({ error: "form.validation.required" }),
			motive: imported
				? motive
				: motive.max(100, "form.medical_record.error.motive_too_long"),
			observation: z.string().optional(),
			// "" is an imported consultation: it has no next-appointment state.
			next_appointment_status: z.enum([
				"",
				"scheduled",
				"pending",
				"not_required",
			]),
			next_appointment_date: z.date().optional(),
			soap_record: z.object({
				subjective: soapText,
				objective: soapText,
				assessment: soapText,
				plan: soapText,
			}),
			doctor_id: z.number().nullable().optional(),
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
}

type FormSchema = ReturnType<typeof buildFormSchema>;

function NextAppointmentCard({
	field,
	textGet,
}: {
	field: UseFormReturn<z.input<FormSchema>, unknown, z.infer<FormSchema>>;
	textGet: (key: string) => string;
}) {
	const status = useWatch({
		control: field.control,
		name: "next_appointment_status",
	});

	return (
		<Card className="border-l-4 border-l-cyan-500">
			<CardHeader>
				<div className="flex items-center gap-3">
					<div className="flex h-9 w-9 items-center justify-center rounded-lg bg-cyan-500 text-white">
						<Calendar className="h-4 w-4" />
					</div>
					<div>
						<CardTitle className="text-base">
							<Text uuid="form.update_medical_record.next_appointment" />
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
							label: textGet("clinical.next_appointment_status.scheduled"),
						},
						{
							value: "pending",
							label: textGet("clinical.next_appointment_status.pending"),
						},
						{
							value: "not_required",
							label: textGet("clinical.next_appointment_status.not_required"),
						},
					]}
				/>
				{status === "scheduled" && (
					<div className="grid md:grid-cols-2 grid-cols-1 gap-4">
						<FormCalendar
							field={field}
							name="next_appointment_date"
							label={textGet("form.update_medical_record.next_appointment")}
							showMonthYearDropdowns
							futureYears={30}
						/>
					</div>
				)}
			</CardContent>
		</Card>
	);
}

const UpdateMedicalRecordForm = () => {
	const { id } = useParams<{ id: string }>();
	const [loading, setLoading] = React.useState(false);
	const [initialData, setInitialData] =
		React.useState<z.infer<FormSchema> | null>(null);
	const [imported, setImported] = React.useState(false);
	const formSchema = React.useMemo(() => buildFormSchema(imported), [imported]);
	const [patientId, setPatientId] = React.useState<number | null>(null);
	const { textGet } = useText();
	const navigate = useNavigate();
	const aiDraft = useAIDraftSoap();

	React.useEffect(() => {
		if (!id) return;

		getMedicalRecordById(Number(id)).then((res) => {
			if (!res.success) {
				navigate(-1 as unknown as string);
				return;
			}
			const record = res.data as MedicalRecord;
			setPatientId(record.patient_id);
			setImported(!!record.import_id);
			setInitialData({
				date: new Date(record.date),
				doctor_id: record.doctor_id ?? null,
				motive: record.motive,
				observation: record.observation || "",
				next_appointment_status:
					record.next_appointment_status ??
					(record.next_appointment_date ? "scheduled" : "pending"),
				next_appointment_date: parseDateOnly(record.next_appointment_date),
				soap_record: {
					subjective: record.soap_record?.subjective || "",
					objective: record.soap_record?.objective || "",
					assessment: record.soap_record?.assessment || "",
					plan: record.soap_record?.plan || "",
				},
			});
		});
	}, [id, navigate]);

	if (!initialData) {
		return (
			<div className="flex items-center justify-center h-64">
				<p className="text-muted-foreground">
					<Text uuid="form.update_medical_record.loading" />
				</p>
			</div>
		);
	}

	return (
		<Form schema={formSchema} defaultValues={initialData} onSubmit={onSubmit}>
			{(field) => (
				<div className="space-y-4 max-w-4xl mx-auto">
					{/* General Info */}
					<Card>
						<CardHeader>
							<CardTitle>
								<Text uuid="form.update_medical_record.title" />
							</CardTitle>
							<CardDescription>
								<Text uuid="form.update_medical_record.description" />
							</CardDescription>
						</CardHeader>
						<CardContent className="space-y-4">
							<div className="grid md:grid-cols-2 grid-cols-1 gap-2 md:gap-4">
								<FormCalendar
									field={field}
									name="date"
									label={textGet("form.update_medical_record.date")}
									showMonthYearDropdowns
								/>
								<FormDoctorSelect
									field={field}
									name="doctor_id"
									autoDefault={false}
								/>
							</div>
							<FormTextArea
								field={field}
								name="motive"
								label={<Text uuid="form.update_medical_record.motive" />}
								placeholder={textGet(
									"form.update_medical_record.motive.placeholder",
								)}
								description={textGet(
									"form.update_medical_record.motive.description",
								)}
							/>
							<FormTextArea
								field={field}
								name="observation"
								label={<Text uuid="form.update_medical_record.observation" />}
								placeholder={textGet(
									"form.update_medical_record.observation.placeholder",
								)}
								isOptional
							/>
						</CardContent>
					</Card>

					{/* Próxima Cita Sugerida */}
					<NextAppointmentCard field={field} textGet={textGet} />

					{patientId && (
						<AIScribeCard
							patientId={patientId}
							onApplied={aiDraft.record}
							getSoap={() => field.getValues("soap_record") ?? {}}
							applySoap={(values) => {
								for (const [key, value] of Object.entries(values)) {
									field.setValue(`soap_record.${key as SoapKey}`, value ?? "", {
										shouldDirty: true,
										shouldValidate: true,
									});
								}
							}}
							getContext={() => ({ motive: field.getValues("motive") })}
						/>
					)}

					{/* SOAP: Subjective */}
					<Card className="border-l-4 border-l-primary">
						<CardHeader>
							<div className="flex items-center gap-3">
								<div className="flex h-9 w-9 items-center justify-center rounded-lg bg-primary text-primary-foreground">
									<FileText className="h-4 w-4" />
								</div>
								<div>
									<CardTitle className="flex items-center gap-2 text-lg">
										<Text uuid="form.create_medical_record.soap.subjective.title" />
										<SoapDraftTag
											control={field.control}
											name="subjective"
											applied={aiDraft.applied}
										/>
									</CardTitle>
									<p className="text-sm text-muted-foreground">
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
							/>
						</CardContent>
					</Card>

					{/* SOAP: Objective */}
					<Card className="border-l-4 border-l-emerald-400">
						<CardHeader>
							<div className="flex items-center gap-3">
								<div className="flex h-9 w-9 items-center justify-center rounded-lg bg-emerald-400 text-primary-foreground">
									<Stethoscope className="h-4 w-4" />
								</div>
								<div>
									<CardTitle className="flex items-center gap-2 text-lg">
										<Text uuid="form.create_medical_record.soap.objective.title" />
										<SoapDraftTag
											control={field.control}
											name="objective"
											applied={aiDraft.applied}
										/>
									</CardTitle>
									<p className="text-sm text-muted-foreground">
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
							/>
						</CardContent>
					</Card>

					{/* SOAP: Assessment */}
					<Card className="border-l-4 border-l-orange-500">
						<CardHeader>
							<div className="flex items-center gap-3">
								<div className="flex h-9 w-9 items-center justify-center rounded-lg bg-orange-500 text-primary-foreground">
									<ClipboardList className="h-4 w-4" />
								</div>
								<div>
									<CardTitle className="flex items-center gap-2 text-lg">
										<Text uuid="form.create_medical_record.soap.assessment.title" />
										<SoapDraftTag
											control={field.control}
											name="assessment"
											applied={aiDraft.applied}
										/>
									</CardTitle>
									<p className="text-sm text-muted-foreground">
										<Text uuid="form.create_medical_record.soap.assessment.description" />
									</p>
								</div>
							</div>
						</CardHeader>
						<CardContent>
							<FormTextArea
								field={field}
								name="soap_record.assessment"
								label={
									<Text uuid="form.create_medical_record.soap.assessment" />
								}
							/>
						</CardContent>
					</Card>

					{/* SOAP: Plan */}
					<Card className="border-l-4 border-l-teal-400">
						<CardHeader>
							<div className="flex items-center gap-3">
								<div className="flex h-9 w-9 items-center justify-center rounded-lg bg-teal-400 text-primary-foreground">
									<Calendar className="h-4 w-4" />
								</div>
								<div>
									<CardTitle className="flex items-center gap-2 text-lg">
										<Text uuid="form.create_medical_record.soap.plan.title" />
										<SoapDraftTag
											control={field.control}
											name="plan"
											applied={aiDraft.applied}
										/>
									</CardTitle>
									<p className="text-sm text-muted-foreground">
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
							/>
						</CardContent>
					</Card>

					{patientId && (
						<MedicalRecordAttachments
							patientId={patientId}
							medicalRecordId={Number(id)}
						/>
					)}

					<div className="flex justify-end">
						<Button type="submit" disabled={loading}>
							<Check className="mr-2 h-4 w-4" />
							<Text uuid="form.update_medical_record.submit" />
						</Button>
					</div>
				</div>
			)}
		</Form>
	);

	async function onSubmit(values: z.infer<FormSchema>) {
		if (!id) return;
		setLoading(true);

		const payload = {
			// Omitted (no doctor chosen) keeps the record's doctor as is.
			doctor_id: values.doctor_id ?? undefined,
			date: values.date.toISOString(),
			motive: values.motive,
			observation: values.observation || "",
			// Omitted while nothing is chosen, so the record stays without one.
			next_appointment_status: values.next_appointment_status || undefined,
			next_appointment_date:
				values.next_appointment_status === "scheduled" &&
				values.next_appointment_date
					? toDateOnlyString(values.next_appointment_date)
					: undefined,
			soap_record: values.soap_record,
		};

		try {
			const res = await updateMedicalRecord(Number(id), payload);
			if (res.success) {
				navigate(-1 as unknown as string);
			}
		} finally {
			setLoading(false);
		}
	}
};

export default UpdateMedicalRecordForm;
