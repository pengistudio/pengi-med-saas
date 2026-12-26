import {
	type BaseModel,
	createHttpService,
	type ServiceResponse,
} from "@pengi/shared";
import { apiWithTenant, noAuthApi } from ".";
import type { Doctor } from "./doctors-service";
import type { DocumentSignature } from "./signature-service";

const clinicalService = createHttpService(apiWithTenant);
const publicService = createHttpService(noAuthApi);

export interface Patient extends BaseModel {
	tenant_id: number;
	/** Set when the patient came from a file import. */
	import_id?: number | null;
	document: string;
	phone: string;
	/** Agreed to WhatsApp reminders (Meta requires opt-in). */
	whatsapp_opt_in?: boolean;
	whatsapp_opt_in_at?: string | null;
	/** How the consent was last given or withdrawn. */
	whatsapp_opt_in_source?: WhatsAppOptInSource;
	email: string;
	first_name: string;
	last_name: string;
	full_name?: string;
	birth_date: string;
	/** The birth date was derived from a reported age: show the age, not the date. */
	birth_date_estimated?: boolean;
	institution: string;
	gender: string;
	notes: string;
	insurance: string;
	/** Legacy free-text doctor name; superseded by `doctor_id` (read-only). */
	medic: string;
	/** Médico de cabecera. */
	doctor_id?: number | null;
	diagnosis: string;
	critical: boolean;
	/** Follow-up cadence in months (1, 3, 6, 9 or 12); null = none. */
	follow_up_months?: number | null;
	follow_up_enabled?: boolean;
	/** "YYYY-MM-DD"; only on the patient list endpoint. */
	follow_up_due_date?: string | null;
	/** Only on the patient list endpoint. due_soon / overdue = needs follow-up. */
	follow_up_state?: FollowUpState;
	app: string;
	apf: string;
	apqx: string;
	allergies?: string;
	medical_records?: MedicalRecord[];
	appointments?: Appointment[];
}

export type FollowUpState =
	| "off"
	| "discharged"
	| "scheduled"
	| "ok"
	| "due_soon"
	| "overdue";

export type WhatsAppOptInSource =
	| ""
	| "registration"
	| "manual"
	| "bulk"
	| "whatsapp"
	| "whatsapp_stop";

export interface PaginatedResponse<T> {
	items: T[];
	total: number;
	page: number;
	limit: number;
	total_pages: number;
}

export type PatientSortBy = "last_name" | "created_at";
export type PatientSortOrder = "asc" | "desc";

export type PatientListParams = {
	page?: number;
	limit?: number;
	search?: string;
	sort_by?: PatientSortBy;
	sort_order?: PatientSortOrder;
};

export const getAllPatientsWithLastFollowUp = async (
	params: PatientListParams = {},
): Promise<ServiceResponse<PaginatedResponse<Patient>>> => {
	const qs = new URLSearchParams();
	if (params.page) qs.set("page", String(params.page));
	if (params.limit) qs.set("limit", String(params.limit));
	if (params.search) qs.set("search", params.search);
	if (params.sort_by) qs.set("sort_by", params.sort_by);
	if (params.sort_order) qs.set("sort_order", params.sort_order);
	const query = qs.toString() ? `?${qs.toString()}` : "";
	return clinicalService.get<PaginatedResponse<Patient>>(
		`/clinical/patients/follow-up${query}`,
		{ notifyError: true },
	);
};

/** The patient fields the appointment form reads. */
export type AppointmentPatient = Pick<
	Patient,
	"ID" | "document" | "first_name" | "last_name" | "full_name" | "doctor_id"
>;

/** A patient to schedule. Only these fields are sent. */
export interface PendingFollowUp extends AppointmentPatient {
	/** Only the latest record. */
	medical_records?: Pick<MedicalRecord, "next_appointment_date">[];
}

/** Patients with a suggested date and no upcoming appointment, by that date. */
export const getPendingFollowUps = async (): Promise<
	ServiceResponse<PaginatedResponse<PendingFollowUp>>
> =>
	clinicalService.get<PaginatedResponse<PendingFollowUp>>(
		"/clinical/patients/follow-up?pending_follow_up=true",
		{ notifyError: true },
	);

export const deleteMultiplePatients = async (
	ids: number[],
): Promise<ServiceResponse<PaginatedResponse<Patient>>> =>
	// Responds with the remaining patients (first page, with follow-ups).
	clinicalService.post<PaginatedResponse<Patient>>(
		"/clinical/patients/delete-multiple",
		{ id_list: ids },
		{ notifySuccess: true, notifyError: true },
	);

/**
 * Sets (opt_in true) or clears WhatsApp consent on the given patients (at most
 * 1000; the list selects one page at a time). Opting in skips patients who
 * replied STOP (`skipped_opted_out`); the success toast explains it.
 */
export interface BulkWhatsAppOptInResult {
	updated: number;
	skipped_opted_out: number;
}

export const setPatientsWhatsAppOptIn = async (
	ids: number[],
	optIn: boolean,
): Promise<ServiceResponse<BulkWhatsAppOptInResult>> =>
	clinicalService.post<BulkWhatsAppOptInResult>(
		"/clinical/patients/whatsapp-opt-in",
		{ ids, opt_in: optIn },
		{ notifySuccess: true, notifyError: true },
	);

// ─── Medical Report / Certificate API ────────────────────────────────────────

export interface MedicalReportVitalSigns {
	weight?: number | null;
	height?: number | null;
	blood_pressure?: string;
	temperature?: number | null;
	heart_rate?: number | null;
	o2_saturation?: number | null;
}

export interface MedicalReportPrescription {
	indications: string;
	items: Pick<
		PrescriptionItem,
		"medication" | "dose" | "frequency" | "duration" | "notes"
	>[];
}

export interface MedicalReportConsultationEntry {
	medical_record_id: number;
	date: string;
	motive: string;
	visit_type?: string;
	observation?: string;
	subjective?: string;
	objective?: string;
	assessment?: string;
	plan?: string;
	app?: string;
	apf?: string;
	apqx?: string;
	allergies?: string;
	diagnoses?: DiagnosisItem[];
	vital_signs?: MedicalReportVitalSigns | null;
	prescription?: MedicalReportPrescription | null;
	/** Only on reports created before the full consultation snapshot. */
	summary?: string;
}

export interface MedicalReport extends BaseModel, DocumentSignature {
	patient_id: number;
	doctor_id?: number | null;
	consultations: MedicalReportConsultationEntry[];
	plan: string;
}

export interface MedicalCertificate extends BaseModel, DocumentSignature {
	patient_id: number;
	doctor_id?: number | null;
	diagnosis: string;
	observations: string;
	rest_days?: number | null;
	rest_from?: string | null;
	rest_to?: string | null;
}

export const getMedicalReports = async (
	patientId: number,
): Promise<ServiceResponse<MedicalReport[]>> => {
	return clinicalService.get<MedicalReport[]>(
		`/clinical/patients/${patientId}/reports`,
		{ notifyError: true },
	);
};

export const getMedicalCertificates = async (
	patientId: number,
): Promise<ServiceResponse<MedicalCertificate[]>> => {
	return clinicalService.get<MedicalCertificate[]>(
		`/clinical/patients/${patientId}/certificates`,
		{ notifyError: true },
	);
};

export const createMedicalReport = async (
	patientId: number,
	payload: {
		consultations: MedicalReportConsultationEntry[];
		plan: string;
		doctor_id?: number;
	},
): Promise<ServiceResponse<MedicalReport>> => {
	return clinicalService.post<MedicalReport>(
		`/clinical/patients/${patientId}/reports`,
		payload,
		{ notifySuccess: true, notifyError: true },
	);
};

export const downloadMedicalReportPdf = async (
	reportId: number,
): Promise<ServiceResponse<Blob>> => {
	return clinicalService.get<Blob>(`/clinical/reports/${reportId}/download`, {
		responseType: "blob",
		notifyError: true,
	});
};

export const emailMedicalReport = async (
	reportId: number,
	email: string,
): Promise<ServiceResponse<null>> => {
	return clinicalService.post<null>(
		`/clinical/reports/${reportId}/email`,
		{ email },
		{ notifySuccess: true, notifyError: true },
	);
};

export const createMedicalCertificate = async (
	patientId: number,
	payload: {
		diagnosis: string;
		observations: string;
		rest_days?: number | null;
		rest_from?: string | null;
		rest_to?: string | null;
		doctor_id?: number;
	},
): Promise<ServiceResponse<MedicalCertificate>> => {
	return clinicalService.post<MedicalCertificate>(
		`/clinical/patients/${patientId}/certificates`,
		payload,
		{ notifySuccess: true, notifyError: true },
	);
};

export const downloadMedicalCertificatePdf = async (
	certificateId: number,
): Promise<ServiceResponse<Blob>> => {
	return clinicalService.get<Blob>(
		`/clinical/certificates/${certificateId}/download`,
		{ responseType: "blob", notifyError: true },
	);
};

export const emailMedicalCertificate = async (
	certificateId: number,
	email: string,
): Promise<ServiceResponse<null>> => {
	return clinicalService.post<null>(
		`/clinical/certificates/${certificateId}/email`,
		{ email },
		{ notifySuccess: true, notifyError: true },
	);
};

export type CreatePatientPayload = {
	document: string;
	phone?: string;
	whatsapp_opt_in?: boolean;
	email?: string;
	first_name: string;
	last_name: string;
	birth_date?: Date;
	birth_date_estimated?: boolean;
	institution: string;
	gender?: string;
	notes?: string;
	insurance?: string;
	/** Médico de cabecera; 0 clears it on update. */
	doctor_id?: number;
	/** 1, 3, 6, 9 or 12; 0 clears it on update. */
	follow_up_months?: number;
	follow_up_enabled?: boolean;
};

export const createPatient = async (
	payload: CreatePatientPayload,
): Promise<ServiceResponse<Patient>> => {
	return clinicalService.post<Patient>("/clinical/patients", payload, {
		notifySuccess: true,
		notifyError: true,
	});
};

export const getPatientById = async (
	id: number,
): Promise<ServiceResponse<Patient>> => {
	return clinicalService.get<Patient>(`/clinical/patients/${id}`, {
		notifyError: true,
	});
};

export const updatePatient = async (
	id: number,
	payload: Partial<CreatePatientPayload>,
): Promise<ServiceResponse<Patient>> => {
	return clinicalService.put<Patient>(`/clinical/patients/${id}`, payload, {
		notifySuccess: true,
		notifyError: true,
	});
};

export interface Appointment extends BaseModel {
	tenant_id: number;
	patient_id: number;
	title: string;
	date: string;
	start_time: string;
	end_time: string;
	location?: string;
	notes?: string;
	status:
		| "scheduled"
		| "confirmed"
		| "arrived"
		| "in_consultation"
		| "completed"
		| "cancelled"
		| "no_show";
	color_id?: string;
	doctor_id?: number | null;
	/** Optional appointment type (map it with the agenda store's types). */
	appointment_type_id?: number | null;
	/** Preloaded by the appointment endpoints (agenda color and name). */
	doctor?: Doctor | null;
	patient?: Patient;
	/** In the waiting room list: present when triage took the vital signs (only the ID). */
	vital_signs?: Pick<VitalSigns, "ID"> | null;
}

export interface DiagnosisItem {
	code: string;
	title: string;
}

export interface VitalSigns extends BaseModel {
	medical_record_id: number | null;
	/** Set when triage took them on the appointment. */
	appointment_id?: number | null;
	weight?: number | null;
	height?: number | null;
	blood_pressure?: string;
	temperature?: number | null;
	heart_rate?: number | null;
	o2_saturation?: number | null;
}

export interface PrescriptionItem extends BaseModel {
	prescription_id: number;
	medication: string;
	dose: string;
	frequency: string;
	duration: string;
	notes?: string;
}

export interface MedicalRecord extends BaseModel {
	patient_id: number;
	/** Set when the consultation came from a file import. */
	import_id?: number | null;
	patient?: Patient | null;
	date: string;
	appointment_id?: number | null;
	appointment?: Appointment | null;
	next_appointment_date?: string | null;
	next_appointment_status?: "scheduled" | "pending" | "not_required" | null;
	motive: string;
	observation: string;
	soap_record?: {
		subjective: string;
		objective: string;
		assessment: string;
		plan: string;
	} | null;
	prescription?:
		| ({
				content: string;
				indications: string;
				items?: PrescriptionItem[];
		  } & DocumentSignature)
		| null;
	vital_signs?: VitalSigns | null;
	diagnoses?: DiagnosisItem[];
	visit_type: "first" | "followup";
	app?: string;
	apf?: string;
	apqx?: string;
	allergies?: string;
	/** Who attended. */
	doctor_id?: number | null;
	/** Who wrote it. */
	created_by_user_id?: number | null;
}

export type MedicalRecordListParams = {
	page?: number;
	limit?: number;
};

export const getMedicalRecords = async (
	patientId: number,
	params: MedicalRecordListParams = {},
): Promise<ServiceResponse<PaginatedResponse<MedicalRecord>>> => {
	const qs = new URLSearchParams();
	if (params.page) qs.set("page", String(params.page));
	if (params.limit) qs.set("limit", String(params.limit));
	const query = qs.toString() ? `?${qs.toString()}` : "";
	return clinicalService.get<PaginatedResponse<MedicalRecord>>(
		`/clinical/records/patient/${patientId}${query}`,
		{ notifyError: true },
	);
};

/** A deleted medical record, with who deleted it, when (DeletedAt) and why. */
export interface DeletedMedicalRecord extends MedicalRecord {
	deleted_by_id?: number | null;
	deleted_by_name?: string;
	delete_reason?: string;
}

/** Soft delete: the record stays on file and can be restored. */
export const deleteMedicalRecord = async (
	id: number,
	reason: string,
): Promise<ServiceResponse<null>> =>
	clinicalService.delete<null>(`/clinical/records/${id}`, {
		data: { reason },
		notifySuccess: true,
		notifyError: true,
	});

export const bulkDeleteMedicalRecords = async (
	ids: number[],
	reason: string,
): Promise<ServiceResponse<null>> =>
	clinicalService.post<null>(
		"/clinical/records/bulk-delete",
		{ ids, reason },
		{ notifySuccess: true, notifyError: true },
	);

export const getDeletedMedicalRecords = async (
	patientId: number,
): Promise<ServiceResponse<DeletedMedicalRecord[]>> =>
	clinicalService.get<DeletedMedicalRecord[]>(
		`/clinical/records/patient/${patientId}/deleted`,
		{ notifyError: true },
	);

export const restoreMedicalRecord = async (
	id: number,
): Promise<ServiceResponse<null>> =>
	clinicalService.post<null>(`/clinical/records/${id}/restore`, undefined, {
		notifySuccess: true,
		notifyError: true,
	});

export const getMedicalRecordById = async (
	id: number,
): Promise<ServiceResponse<MedicalRecord>> => {
	return clinicalService.get<MedicalRecord>(`/clinical/records/${id}`, {
		notifyError: true,
	});
};

export const updateCritical = async (
	patientId: number,
): Promise<ServiceResponse<Patient>> => {
	return clinicalService.put<Patient>(
		`/clinical/patients/${patientId}/critical`,
		{},
		{ notifyError: true },
	);
};

export const updatePatientFollowUp = async (
	patientId: number,
	followUp: { enabled: boolean; months: number },
): Promise<ServiceResponse<Patient>> =>
	clinicalService.put<Patient>(
		`/clinical/patients/${patientId}/follow-up`,
		followUp,
		{ notifySuccess: true, notifyError: true },
	);

export const updateCriticalRevert = async (
	patientId: number,
): Promise<ServiceResponse<Patient>> => {
	return clinicalService.put<Patient>(
		`/clinical/patients/${patientId}/critical-revert`,
		{},
		{ notifyError: true },
	);
};

export type CreateMedicalRecordPayload = {
	patient_id: number;
	doctor_id?: number;
	date: string;
	motive: string;
	observation: string;
	appointment_id?: number;
	next_appointment_date?: string;
	next_appointment_status?: "scheduled" | "pending" | "not_required";
	soap_record: {
		subjective: string;
		objective: string;
		assessment: string;
		plan: string;
	};
	prescription?: {
		content: string;
		indications: string;
		items?: {
			medication: string;
			dose: string;
			frequency: string;
			duration: string;
			notes?: string;
		}[];
	};
	vital_signs?: {
		weight?: number | null;
		height?: number | null;
		blood_pressure?: string;
		temperature?: number | null;
		heart_rate?: number | null;
		o2_saturation?: number | null;
	};
	diagnoses?: DiagnosisItem[];
	visit_type: "first" | "followup";
	app?: string;
	apf?: string;
	apqx?: string;
	allergies?: string;
};

export const createMedicalRecord = async (
	payload: CreateMedicalRecordPayload,
): Promise<ServiceResponse<MedicalRecord>> => {
	return clinicalService.post<MedicalRecord>("/clinical/records", payload, {
		notifySuccess: true,
		notifyError: true,
	});
};

export interface MedicalRecordDraft extends BaseModel {
	tenant_id: number;
	user_id: number;
	patient_id: number;
	data: Record<string, unknown>;
}

export const getMedicalRecordDraft = async (
	patientId: number,
): Promise<ServiceResponse<MedicalRecordDraft | null>> => {
	return clinicalService.get<MedicalRecordDraft | null>(
		`/clinical/records/draft/${patientId}`,
		{ notifyError: false },
	);
};

export const saveMedicalRecordDraft = async (
	patientId: number,
	data: Record<string, unknown>,
): Promise<ServiceResponse<MedicalRecordDraft>> => {
	return clinicalService.put<MedicalRecordDraft>(
		`/clinical/records/draft/${patientId}`,
		{ data },
		{ notifySuccess: false, notifyError: false },
	);
};

export const deleteMedicalRecordDraft = async (
	patientId: number,
): Promise<ServiceResponse<null>> => {
	return clinicalService.delete<null>(`/clinical/records/draft/${patientId}`, {
		notifySuccess: true,
		notifyError: false,
	});
};

export type UpdateMedicalRecordPayload = {
	doctor_id?: number;
	date?: string;
	motive?: string;
	observation?: string;
	appointment_id?: number;
	next_appointment_date?: string;
	next_appointment_status?: "scheduled" | "pending" | "not_required";
	soap_record?: {
		subjective: string;
		objective: string;
		assessment: string;
		plan: string;
	};
	diagnoses?: DiagnosisItem[];
};

export const updateMedicalRecord = async (
	id: number,
	payload: UpdateMedicalRecordPayload,
): Promise<ServiceResponse<MedicalRecord>> => {
	return clinicalService.put<MedicalRecord>(
		`/clinical/records/${id}`,
		payload,
		{
			notifySuccess: true,
			notifyError: true,
		},
	);
};

export type UpdatePrescriptionPayload = {
	content: string;
	indications: string;
};

export const updatePrescription = async (
	recordId: number,
	payload: UpdatePrescriptionPayload,
): Promise<ServiceResponse<MedicalRecord>> => {
	return clinicalService.put<MedicalRecord>(
		`/clinical/records/${recordId}/prescription`,
		payload,
		{
			notifySuccess: true,
			notifyError: true,
		},
	);
};

export const searchICD11 = async (
	q: string,
): Promise<ServiceResponse<DiagnosisItem[]>> => {
	return clinicalService.get<DiagnosisItem[]>(
		`/clinical/icd11/search?q=${encodeURIComponent(q)}`,
		{ notifyError: true },
	);
};

export const searchICD10 = async (
	q: string,
): Promise<ServiceResponse<DiagnosisItem[]>> => {
	return clinicalService.get<DiagnosisItem[]>(
		`/clinical/icd10/search?q=${encodeURIComponent(q)}`,
		{ notifyError: true },
	);
};

// ─── Appointment API ─────────────────────────────────────────────────────────

export type CreateAppointmentPayload = {
	patient_id: number;
	title: string;
	date: string;
	start_time: string;
	end_time: string;
	location?: string;
	notes?: string;
	color_id?: string;
	doctor_id?: number;
	/** On create: omitted or 0 = none. On update: omitted = keep, 0 = remove. */
	appointment_type_id?: number;
};

export type UpdateAppointmentPayload = Partial<CreateAppointmentPayload>;

export const getAppointments = async (
	start?: string,
	end?: string,
): Promise<ServiceResponse<Appointment[]>> => {
	const params = new URLSearchParams();
	if (start) params.set("start", start);
	if (end) params.set("end", end);
	const qs = params.toString() ? `?${params.toString()}` : "";
	return clinicalService.get<Appointment[]>(`/clinical/appointments${qs}`, {
		notifyError: true,
	});
};

export const getPatientAppointments = async (
	patientId: number,
	status?: string,
): Promise<ServiceResponse<Appointment[]>> => {
	const qs = status ? `?status=${status}` : "";
	return clinicalService.get<Appointment[]>(
		`/clinical/appointments/patient/${patientId}${qs}`,
		{ notifyError: true },
	);
};

export const createAppointment = async (
	payload: CreateAppointmentPayload,
): Promise<ServiceResponse<Appointment>> => {
	return clinicalService.post<Appointment>("/clinical/appointments", payload, {
		notifySuccess: true,
		notifyError: true,
	});
};

export const updateAppointment = async (
	id: number,
	payload: UpdateAppointmentPayload,
): Promise<ServiceResponse<Appointment>> => {
	return clinicalService.put<Appointment>(
		`/clinical/appointments/${id}`,
		payload,
		{ notifySuccess: true, notifyError: true },
	);
};

/** A patient's no-shows in the last `months` months (GET .../no-shows). */
export interface PatientNoShows {
	count: number;
	last_date: string | null;
	months: number;
}

/** Quiet on error: the history is a hint, never in the way of the screen. */
export const getPatientNoShows = async (
	patientId: number,
): Promise<ServiceResponse<PatientNoShows>> => {
	return clinicalService.get<PatientNoShows>(
		`/clinical/appointments/patient/${patientId}/no-shows`,
		{ notifyError: false },
	);
};

export const updateAppointmentStatus = async (
	id: number,
	status: string,
): Promise<ServiceResponse<Appointment>> => {
	return clinicalService.put<Appointment>(
		`/clinical/appointments/${id}/status`,
		{ status },
		{ notifySuccess: true, notifyError: true },
	);
};

export const getTodayAppointments = async (): Promise<
	ServiceResponse<Appointment[]>
> => {
	return clinicalService.get<Appointment[]>("/clinical/appointments/today", {
		notifyError: true,
	});
};

/** The measurements a client sends; the server sets who they belong to. */
export type VitalSignsInput = Pick<
	VitalSigns,
	| "weight"
	| "height"
	| "blood_pressure"
	| "temperature"
	| "heart_rate"
	| "o2_saturation"
>;

/** Vital signs taken at triage; data is null when none were taken yet. */
export const getAppointmentVitalSigns = async (
	appointmentId: number,
): Promise<ServiceResponse<VitalSigns | null>> =>
	clinicalService.get<VitalSigns | null>(
		`/clinical/appointments/${appointmentId}/vital-signs`,
		{ notifyError: false },
	);

export const saveAppointmentVitalSigns = async (
	appointmentId: number,
	payload: VitalSignsInput,
): Promise<ServiceResponse<VitalSigns>> =>
	clinicalService.put<VitalSigns>(
		`/clinical/appointments/${appointmentId}/vital-signs`,
		payload,
		{ notifySuccess: true, notifyError: true },
	);

export const deleteAppointment = async (
	id: number,
): Promise<ServiceResponse<null>> => {
	return clinicalService.delete<null>(`/clinical/appointments/${id}`, {
		notifySuccess: true,
		notifyError: true,
	});
};

/** The TV display token and its full link, built by the API from APP_URL (the same link the QR encodes). */
export interface DisplayToken {
	token: string;
	display_url: string;
}

/** Current TV display token and link; the token is created only if the tenant has none. Never unlinks the TV. */
export const getDisplayToken = async (): Promise<
	ServiceResponse<DisplayToken>
> => {
	return clinicalService.get<DisplayToken>("/tenants/display-token", {
		notifyError: true,
	});
};

/** PNG QR code of the TV link, built by the API from its configured web URL. A credential: never cached. */
export const getDisplayTokenQr = async (): Promise<ServiceResponse<Blob>> => {
	return clinicalService.get<Blob>("/tenants/display-token/qr", {
		responseType: "blob",
		notifySuccess: false,
		notifyError: false,
	});
};

/** Replaces the TV display token, which unlinks the TV using the current link. */
export const generateDisplayToken = async (): Promise<
	ServiceResponse<DisplayToken>
> => {
	return clinicalService.post<DisplayToken>(
		"/tenants/display-token",
		{},
		{ notifySuccess: true, notifyError: true },
	);
};

/** One appointment as the public waiting-room TV receives it: no patient record. */
export interface PublicAppointment {
	id: number;
	start_time: string;
	end_time: string;
	status: string;
	/** First name plus last-name initial ("Juan P."). */
	patient_name: string;
}

export const getTodayAppointmentsPublic = async (
	token: string,
): Promise<ServiceResponse<PublicAppointment[]>> => {
	return publicService.get<PublicAppointment[]>(
		`/public/appointments/today?token=${encodeURIComponent(token)}`,
		{ notifyError: false },
	);
};

export const downloadPrescription = async (
	recordId: number,
): Promise<ServiceResponse<Blob>> => {
	return clinicalService.get<Blob>(
		`/clinical/records/${recordId}/prescription/download`,
		{
			responseType: "blob",
			notifyError: true,
		},
	);
};

// ─── Dashboard API ───────────────────────────────────────────────────────────

export interface WeekDayStat {
	/** Calendar day, `YYYY-MM-DD`; the weekday label is formatted in the UI language. */
	date: string;
	count: number;
}

export interface UpcomingAppointment {
	id: number;
	title: string;
	start_time: string;
	end_time: string;
	patient_name: string;
	patient_id: number;
	status: string;
}

export interface SubscriptionInfo {
	plan_name: string;
	plan_code: string;
	status: string;
	expires_at: string;
	days_left: number;
	amount: number;
	last_payment_amount: number;
	last_payment_months: number;
	last_payment_date: string | null;
	enabled_features: Record<string, boolean>;
}

export interface DashboardStats {
	total_patients: number;
	new_patients_this_month: number;
	critical_patients: number;
	today_appointments: number;
	yesterday_appointments: number;
	monthly_completed: number;
	prev_month_completed: number;
	weekly_appointments: WeekDayStat[];
	/** Every appointment of today except cancelled ones, by start time. */
	today_agenda: UpcomingAppointment[];
	critical_patient_list: DashboardPatientRef[];
	/** The current user's unfinished medical records. */
	pending_drafts: DashboardDraft[];
	pending_drafts_count: number;
	/** Invoices the SRI rejected or that failed. */
	failed_invoices: number;
	open_tasks: DashboardTask[];
	open_tasks_count: number;
	subscription?: SubscriptionInfo;
}

export interface DashboardPatientRef {
	id: number;
	name: string;
}

export interface DashboardDraft {
	patient_id: number;
	patient_name: string;
	updated_at: string;
}

export interface DashboardTask {
	id: number;
	title: string;
	status: string;
	due_date: string | null;
}

export const getDashboardStats = async (): Promise<
	ServiceResponse<DashboardStats>
> => {
	return clinicalService.get<DashboardStats>("/companies/dashboard/stats", {
		notifyError: true,
	});
};
