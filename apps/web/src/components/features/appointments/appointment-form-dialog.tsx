import { useText } from "@pengi/shared";
import {
	Badge,
	Button,
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
	Form,
	FormInput,
	FormTextArea,
	Input,
	useToast,
} from "@pengi/ui";
import { Edit, Loader2, Plus, Search, User } from "lucide-react";
import React from "react";
import type { z } from "zod";
import {
	type Appointment,
	type AppointmentPatient,
	createAppointment,
	getAllPatientsWithLastFollowUp,
	type Patient,
	updateAppointment,
} from "@/api/clinical-service";
import { AppointmentTypeField } from "@/components/features/agenda/appointment-type-field";
import { AvailabilityWarning } from "@/components/features/agenda/availability-warning";
import { FormDoctorSelect } from "@/components/features/doctors/doctor-select";
import { FormCalendar } from "@/components/forms/form-calendar";
import { appointmentSchema } from "./appointment-utils";
import { ColorSwatchPicker } from "./color-swatch-picker";
import { NoShowWarning } from "./no-show-history";

const PATIENT_SEARCH_DEBOUNCE_MS = 300;
const PATIENT_RESULTS_LIMIT = 8;

// ─── Props ───────────────────────────────────────────────────────────────────

export interface AppointmentFormDialogProps {
	open: boolean;
	onOpenChange: (open: boolean) => void;
	appointment?: Appointment | null;
	defaultDate?: Date;
	defaultTime?: string;
	defaultPatient?: AppointmentPatient | null;
	/** Doctor of a new appointment (the agenda column it was created from). */
	defaultDoctorId?: number | null;
	onSuccess: () => void;
}

// ─── Component ───────────────────────────────────────────────────────────────

export function AppointmentFormDialog({
	open,
	onOpenChange,
	appointment,
	defaultDate,
	defaultTime,
	defaultPatient,
	defaultDoctorId,
	onSuccess,
}: AppointmentFormDialogProps) {
	const [loading, setLoading] = React.useState(false);
	const [patientSearch, setPatientSearch] = React.useState("");
	const [patientQuery, setPatientQuery] = React.useState("");
	// Results with the query they answer: searching while they don't match.
	const [patientResults, setPatientResults] = React.useState<{
		query: string;
		patients: Patient[];
	}>({ query: "", patients: [] });
	const [selectedPatient, setSelectedPatient] =
		React.useState<AppointmentPatient | null>(null);
	const [showPatientList, setShowPatientList] = React.useState(false);
	const { errorToast } = useToast();
	const { textGet } = useText();
	const isEdit = !!appointment;

	// Debounce the typed search into the query sent to the server: the patient
	// list is paginated, so filtering one page here misses most patients.
	React.useEffect(() => {
		const id = setTimeout(
			() => setPatientQuery(patientSearch.trim()),
			PATIENT_SEARCH_DEBOUNCE_MS,
		);
		return () => clearTimeout(id);
	}, [patientSearch]);

	React.useEffect(() => {
		if (!open || isEdit || !patientQuery || selectedPatient) return;
		let cancelled = false;
		getAllPatientsWithLastFollowUp({
			search: patientQuery,
			limit: PATIENT_RESULTS_LIMIT,
		}).then((res) => {
			if (cancelled) return;
			setPatientResults({
				query: patientQuery,
				patients: res.success ? (res.data?.items ?? []) : [],
			});
		});
		return () => {
			cancelled = true;
		};
	}, [open, isEdit, patientQuery, selectedPatient]);
	const searchingPatients = patientSearch.trim() !== patientResults.query;

	// Reset the selected patient when the dialog opens or its inputs change
	// (adjust state during render instead of in an effect).
	const [prevInputs, setPrevInputs] = React.useState<{
		open: boolean;
		appointment: Appointment | null | undefined;
		defaultPatient: AppointmentPatient | null | undefined;
	} | null>(null);
	if (
		prevInputs === null ||
		prevInputs.open !== open ||
		prevInputs.appointment !== appointment ||
		prevInputs.defaultPatient !== defaultPatient
	) {
		setPrevInputs({ open, appointment, defaultPatient });
		if (open && !isEdit) {
			setSelectedPatient(defaultPatient ?? null);
			setPatientSearch(
				defaultPatient
					? defaultPatient.full_name ||
							`${defaultPatient.first_name} ${defaultPatient.last_name}`
					: "",
			);
		}
		if (open && isEdit && appointment?.patient) {
			setSelectedPatient(appointment.patient);
			setPatientSearch(
				appointment.patient.full_name ||
					`${appointment.patient.first_name} ${appointment.patient.last_name}`,
			);
		}
	}

	const formDate = appointment
		? new Date(appointment.date)
		: defaultDate || new Date();

	async function onSubmit(values: z.infer<typeof appointmentSchema>) {
		if (!isEdit && !selectedPatient) {
			errorToast(null, textGet("appointments.form.select_patient"));
			return;
		}
		setLoading(true);

		if (isEdit && appointment) {
			const res = await updateAppointment(appointment.ID, {
				title: values.title,
				date: values.date.toISOString(),
				start_time: values.start_time,
				end_time: values.end_time,
				location: values.location || "",
				notes: values.notes || "",
				color_id: values.color_id || "",
				doctor_id: values.doctor_id ?? undefined,
				// 0 removes the type.
				appointment_type_id: values.appointment_type_id ?? 0,
			});
			if (res.success) {
				onOpenChange(false);
				onSuccess();
			}
		} else if (selectedPatient) {
			const res = await createAppointment({
				patient_id: selectedPatient.ID,
				title: values.title,
				date: values.date.toISOString(),
				start_time: values.start_time,
				end_time: values.end_time,
				location: values.location || "",
				notes: values.notes || "",
				color_id: values.color_id || "",
				doctor_id: values.doctor_id ?? undefined,
				appointment_type_id: values.appointment_type_id ?? undefined,
			});
			if (res.success) {
				onOpenChange(false);
				onSuccess();
			}
		}
		setLoading(false);
	}

	return (
		<Dialog open={open} onOpenChange={onOpenChange}>
			<DialogContent className="sm:max-w-[500px]">
				<DialogHeader>
					<DialogTitle>
						{isEdit
							? textGet("appointments.edit")
							: textGet("appointments.new")}
					</DialogTitle>
					<DialogDescription>
						{textGet("appointments.form.subtitle")}
					</DialogDescription>
				</DialogHeader>

				{/* Patient Search (only for create) */}
				{!isEdit && (
					<div className="relative">
						<span className="text-sm font-medium mb-1.5 block">
							{textGet("appointments.patient")} *
						</span>
						<div className="relative">
							<Search className="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-muted-foreground" />
							<Input
								value={patientSearch}
								onChange={(e) => {
									setPatientSearch(e.target.value);
									setShowPatientList(true);
									setSelectedPatient(null);
								}}
								onFocus={() => setShowPatientList(true)}
								placeholder={textGet("appointments.patient.search")}
								className="pl-9"
							/>
						</div>
						{selectedPatient && (
							<Badge className="mt-2" variant="secondary">
								<User className="h-3 w-3 mr-1" />
								{selectedPatient.full_name ||
									`${selectedPatient.first_name} ${selectedPatient.last_name}`}
								{" — "}
								{selectedPatient.document}
							</Badge>
						)}
						<NoShowWarning patientId={selectedPatient?.ID ?? null} />
						{showPatientList &&
							!selectedPatient &&
							patientSearch.length > 0 && (
								<div className="absolute z-50 w-full mt-1 max-h-48 overflow-auto rounded-md border bg-popover shadow-lg">
									{searchingPatients ? (
										<Loader2 className="mx-auto my-3 h-4 w-4 animate-spin text-muted-foreground" />
									) : patientResults.patients.length === 0 ? (
										<p className="p-3 text-sm text-muted-foreground">
											{textGet("appointments.patient.not_found")}
										</p>
									) : (
										patientResults.patients.map((p) => (
											<button
												type="button"
												key={p.ID}
												className="w-full text-left px-3 py-2 hover:bg-accent text-sm flex justify-between items-center"
												onClick={() => {
													setSelectedPatient(p);
													setPatientSearch(
														p.full_name || `${p.first_name} ${p.last_name}`,
													);
													setShowPatientList(false);
												}}
											>
												<span className="font-medium">
													{p.full_name || `${p.first_name} ${p.last_name}`}
												</span>
												<span className="text-muted-foreground text-xs">
													{p.document}
												</span>
											</button>
										))
									)}
								</div>
							)}
					</div>
				)}

				<Form
					schema={appointmentSchema}
					defaultValues={{
						title: appointment?.title || "",
						date: formDate,
						start_time: appointment?.start_time || defaultTime || "09:00",
						end_time: appointment?.end_time
							? appointment.end_time
							: defaultTime
								? `${(Number.parseInt(defaultTime, 10) + 1).toString().padStart(2, "0")}:00`
								: "10:00",
						location: appointment?.location || "",
						notes: appointment?.notes || "",
						color_id: appointment?.color_id || "",
						doctor_id: appointment?.doctor_id ?? defaultDoctorId ?? null,
						appointment_type_id: appointment?.appointment_type_id ?? null,
					}}
					onSubmit={onSubmit}
				>
					{(field) => (
						<div className="space-y-4">
							<FormInput
								field={field}
								name="title"
								label={`${textGet("appointments.form.title_label")} *`}
								placeholder={textGet("appointments.form.title_placeholder")}
							/>
							<FormDoctorSelect
								field={field}
								name="doctor_id"
								autoDefault={!isEdit}
								fallbacks={[defaultPatient?.doctor_id]}
							/>
							<AppointmentTypeField
								field={field}
								isEdit={isEdit}
								currentTypeId={appointment?.appointment_type_id}
							/>
							<FormCalendar
								field={field}
								name="date"
								label={`${textGet("appointments.form.date")} *`}
								showMonthYearDropdowns
							/>
							<div className="grid grid-cols-2 gap-4">
								<FormInput
									field={field}
									name="start_time"
									label={`${textGet("appointments.form.start_time")} *`}
									type="time"
								/>
								<FormInput
									field={field}
									name="end_time"
									label={`${textGet("appointments.form.end_time")} *`}
									type="time"
								/>
							</div>
							<AvailabilityWarning control={field.control} />
							<FormInput
								field={field}
								name="location"
								label={textGet("appointments.form.location")}
								placeholder={textGet("appointments.form.location_placeholder")}
								isOptional
							/>
							<FormTextArea
								field={field}
								name="notes"
								label={textGet("appointments.form.notes")}
								placeholder={textGet("appointments.form.notes_placeholder")}
								isOptional
							/>
							<ColorSwatchPicker
								field={field}
								name="color_id"
								label={textGet("appointments.form.color_label")}
							/>
							<DialogFooter>
								<Button type="submit" disabled={loading}>
									{isEdit ? (
										<>
											<Edit className="mr-2 h-4 w-4" />
											{textGet("appointments.form.save")}
										</>
									) : (
										<>
											<Plus className="mr-2 h-4 w-4" />
											{textGet("appointments.form.create")}
										</>
									)}
								</Button>
							</DialogFooter>
						</div>
					)}
				</Form>
			</DialogContent>
		</Dialog>
	);
}
