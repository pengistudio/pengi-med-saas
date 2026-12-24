import { useText } from "@pengi/shared";
import {
	Button,
	Card,
	CardContent,
	CardDescription,
	CardFooter,
	CardHeader,
	CardTitle,
	Form,
	FormCheckbox,
	FormInput,
	FormRadioGroup,
	FormSelect,
	FormTextArea,
	Text,
} from "@pengi/ui";
import { Plus } from "lucide-react";
import React from "react";
import { useNavigate, useSearchParams } from "react-router";
import { z } from "zod";
import { createPatient } from "@/api/clinical-service";
import { FormDoctorSelect } from "@/components/features/doctors/doctor-select";
import { FormCalendar } from "@/components/forms/form-calendar";
import { FormSwitch } from "@/components/forms/form-switch";
import useTenantSettings from "@/hooks/use-tenant-settings";
import { birthDateFromAge } from "@/lib/patient-age";
import {
	isValidPatientDocument,
	normalizePatientDocument,
	PATIENT_DOCUMENT_TYPES,
} from "@/lib/patient-document";

const STATIC_INSTITUTIONS = [
	{ label: "Solca", value: "Solca" },
	{ label: "Fundacen", value: "Fundacen" },
	{ label: "Santa Isabel", value: "Santa Isabel" },
	{ label: "Privado", value: "Privado" },
];

const FOLLOW_UP_VALUES = ["none", "1", "3", "6", "9", "12"] as const;

const formSchema = z
	.object({
		// UI only (not sent): how to validate the document.
		document_type: z.enum(PATIENT_DOCUMENT_TYPES),
		document: z.string().trim().min(1, "validation.required"),
		phone: z.string().optional(),
		whatsapp_opt_in: z.boolean().optional(),
		email: z.union([z.literal(""), z.email()]).optional(),
		first_name: z.string().min(1, "form.validation.required"),
		last_name: z.string().min(1, "form.validation.required"),
		birth_date: z.date().optional(),
		age: z.coerce.number().int().min(0).max(150).optional(),
		notes: z.string().optional(),
		insurance: z.string().optional(),
		doctor_id: z.number().nullable().optional(),
		gender: z.string().optional(),
		institution: z.string(),
		follow_up_months: z.enum(FOLLOW_UP_VALUES).optional(),
		follow_up_enabled: z.boolean().optional(),
	})
	.superRefine((v, ctx) => {
		if (v.document && !isValidPatientDocument(v.document_type, v.document)) {
			ctx.addIssue({
				code: "custom",
				path: ["document"],
				message:
					v.document_type === "cedula"
						? "form.patient.document.invalid_cedula"
						: "form.patient.document.invalid_passport",
			});
		}
	});

const CreatePatientForm = () => {
	const [loading, setLoading] = React.useState(false);
	const navigate = useNavigate();
	// Registered from the new-consultation search: go on to its first visit.
	const [searchParams] = useSearchParams();
	const thenConsult = searchParams.get("then") === "consult";
	const { settings } = useTenantSettings();
	const { textGet } = useText();
	const followUpOptions = FOLLOW_UP_VALUES.map((v) => ({
		value: v,
		label:
			v === "none"
				? textGet("clinical.patient.follow_up.months.none")
				: textGet("clinical.patient.follow_up.every", { count: Number(v) }),
	}));
	const useAgeInput = settings.clinical.patient_age_input;
	const [exactDate, setExactDate] = React.useState(false);

	return (
		<Form
			schema={formSchema}
			onSubmit={onSubmit}
			defaultValues={{
				document_type: "cedula" as const,
				doctor_id: null,
				whatsapp_opt_in: true,
				follow_up_months: "none" as const,
				follow_up_enabled: true,
			}}
		>
			{(field) => (
				<Card className="max-w-4xl mx-auto">
					<CardHeader>
						<CardTitle>
							<Text uuid="form.create_patient.title" />
						</CardTitle>
						<CardDescription>
							<Text uuid="form.create_patient.description" />
						</CardDescription>
					</CardHeader>
					<CardContent className="space-y-4">
						<div className="grid md:grid-cols-4 grid-cols-1 gap-2 md:gap-4">
							<FormSelect
								field={field}
								name="document_type"
								label={textGet("form.patient.document_type")}
								options={[
									{
										value: "cedula",
										label: textGet("form.patient.document_type.cedula"),
									},
									{
										value: "passport",
										label: textGet("form.patient.document_type.passport"),
									},
								]}
							/>
							<FormInput
								field={field}
								name="document"
								placeholder={textGet("form.edit_patient.document.placeholder")}
								label={textGet("form.patient.document_number")}
							/>
							<FormInput
								field={field}
								name="first_name"
								placeholder={textGet(
									"form.edit_patient.first_name.placeholder",
								)}
								label={textGet("form.edit_patient.first_name")}
							/>
							<FormInput
								field={field}
								name="last_name"
								placeholder={textGet("form.edit_patient.last_name.placeholder")}
								label={textGet("form.edit_patient.last_name")}
							/>
						</div>
						<div className="grid md:grid-cols-2 grid-cols-1 gap-2 md:gap-4">
							<FormInput
								field={field}
								name="phone"
								placeholder={textGet("form.edit_patient.phone.placeholder")}
								label={textGet("form.edit_patient.phone")}
								isOptional
							/>
							<FormInput
								field={field}
								name="email"
								type="email"
								placeholder={textGet("form.edit_patient.email.placeholder")}
								label={textGet("form.edit_patient.email")}
								isOptional
							/>

							<div className="md:col-span-2">
								<FormCheckbox
									field={field}
									name="whatsapp_opt_in"
									label={textGet("form.patient.whatsapp_opt_in")}
									description={textGet(
										"form.patient.whatsapp_opt_in.description_create",
									)}
								/>
							</div>

							{useAgeInput && !exactDate ? (
								<div className="space-y-1.5">
									<FormInput
										field={field}
										name="age"
										type="number"
										placeholder={textGet("form.patient.age.placeholder")}
										label={textGet("form.patient.age")}
										isOptional
									/>
									<button
										type="button"
										onClick={() => setExactDate(true)}
										className="text-xs text-primary underline-offset-4 hover:underline"
									>
										{textGet("form.patient.enter_exact_birth_date")}
									</button>
								</div>
							) : (
								<div className="space-y-1.5">
									<FormCalendar
										field={field}
										name="birth_date"
										label={textGet("form.edit_patient.birth_date")}
										isOptional
										showMonthYearDropdowns
									/>
									{useAgeInput && (
										<button
											type="button"
											onClick={() => setExactDate(false)}
											className="text-xs text-primary underline-offset-4 hover:underline"
										>
											{textGet("form.patient.enter_age_only")}
										</button>
									)}
								</div>
							)}

							<FormRadioGroup
								name="gender"
								label={textGet("form.edit_patient.gender")}
								field={field}
								isRow
								options={[
									{
										label: textGet("clinical.patient_card.gender.male"),
										value: "M",
									},
									{
										label: textGet("clinical.patient_card.gender.female"),
										value: "F",
									},
								]}
							/>
							<FormSelect
								name="institution"
								label={textGet("form.edit_patient.institution")}
								placeholder={textGet(
									"form.edit_patient.institution.placeholder",
								)}
								field={field}
								options={STATIC_INSTITUTIONS}
							/>
							<FormDoctorSelect
								field={field}
								name="doctor_id"
								allowNone
								autoDefault="single"
								label={textGet("form.patient.doctor")}
							/>
							<FormInput
								field={field}
								name="insurance"
								placeholder={textGet("form.edit_patient.insurance.placeholder")}
								label={textGet("form.edit_patient.insurance")}
								isOptional
							/>
						</div>

						<div className="grid md:grid-cols-2 grid-cols-1 gap-2 md:gap-4">
							<FormSelect
								field={field}
								name="follow_up_months"
								label={textGet("clinical.patient.follow_up.months")}
								description={textGet("clinical.patient.follow_up.months.help")}
								options={followUpOptions}
								isOptional
							/>
							<FormSwitch
								field={field}
								name="follow_up_enabled"
								label={textGet("clinical.patient.follow_up.enabled")}
								description={textGet("clinical.patient.follow_up.enabled.help")}
							/>
						</div>

						<FormTextArea
							field={field}
							name="notes"
							placeholder={textGet("form.edit_patient.notes.placeholder")}
							label={<Text uuid="form.edit_patient.notes" />}
							isOptional
						/>
					</CardContent>
					<CardFooter>
						<Button type="submit" disabled={loading}>
							<Plus className="mr-2 h-4 w-4" />
							<Text uuid="form.create_patient.submit" />
						</Button>
					</CardFooter>
				</Card>
			)}
		</Form>
	);

	async function onSubmit(values: z.infer<typeof formSchema>) {
		setLoading(true);

		const byAge = useAgeInput && !exactDate;
		const birth_date = byAge
			? values.age !== undefined
				? birthDateFromAge(values.age)
				: undefined
			: values.birth_date;

		const {
			age: _age,
			doctor_id,
			follow_up_months,
			document_type,
			...rest
		} = values;
		const payload = {
			...rest,
			document: normalizePatientDocument(document_type, values.document),
			follow_up_months:
				follow_up_months && follow_up_months !== "none"
					? Number(follow_up_months)
					: undefined,
			doctor_id: doctor_id ?? undefined,
			birth_date,
			birth_date_estimated: byAge && birth_date !== undefined,
		};

		try {
			const res = await createPatient(payload);
			if (res.success) {
				navigate(
					thenConsult
						? `/clinical/medical-records/create?patient_id=${res.data.ID}&visit_type=first`
						: "/clinical",
				);
			}
		} finally {
			setLoading(false);
		}
	}
};

export default CreatePatientForm;
