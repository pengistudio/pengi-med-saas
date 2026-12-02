import { parseDateOnly, useText } from "@pengi/shared";
import type { DataTableCellContext, DataTableColumnDef } from "@pengi/ui";
import {
	Avatar,
	AvatarFallback,
	Button,
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuGroup,
	DropdownMenuItem,
	DropdownMenuLabel,
	DropdownMenuTrigger,
	Text,
	Tooltip,
	TooltipContent,
	TooltipProvider,
	TooltipTrigger,
} from "@pengi/ui";
import {
	Eye,
	FileCheck,
	FileText,
	FolderOpen,
	HelpCircle,
	MoreVertical,
	Paperclip,
	Pencil,
	Plus,
	Repeat,
} from "lucide-react";
import React from "react";
import { useNavigate } from "react-router";
import type { Patient } from "@/api/clinical-service";
import { FormattedDate } from "@/components/custom/formatted";
import { selectColumn } from "@/components/custom/table/select-column";
import { isUpcomingStatus } from "@/components/features/appointments/appointment-utils";
import { DoctorName } from "@/components/features/doctors/doctor-name";
import { FollowUpDialog } from "@/components/features/patients/follow-up-dialog";
import usePermission from "@/hooks/use-permission";
import useTenantSettings from "@/hooks/use-tenant-settings";
import { PERMISSIONS } from "@/lib/constants";
import { resolvePatientDiagnosis } from "@/lib/patient-diagnosis";
import { cn } from "@/lib/utils";
import { useClinicalListStore } from "@/store/clinical-list-store";
import { selectSetPatient, usePatientStore } from "@/store/patient-store";

function getInitials(patient: Patient): string {
	const first = patient.first_name?.[0] ?? "";
	const last = patient.last_name?.[0] ?? "";
	return (first + last).toUpperCase();
}

/** Follow-up is due soon or overdue (the yellow state). */
export function needsFollowUp(p: Patient): boolean {
	return p.follow_up_state === "due_soon" || p.follow_up_state === "overdue";
}

export const FOLLOW_UP_BADGE =
	"bg-yellow-500/15 text-yellow-700 dark:text-yellow-400 border-yellow-400/40";

export function PatientNameCell({ patient: p }: { patient: Patient }) {
	const { textGet, formatDate } = useText();
	const fullName = `${p.last_name} ${p.first_name}`.trim();
	const followUp = !p.critical && needsFollowUp(p);
	const tooltipKey =
		p.follow_up_state === "overdue"
			? "clinical.patient.follow_up.overdue"
			: "clinical.patient.follow_up.due_soon";
	return (
		<div className="flex items-center gap-3 min-w-0">
			<TooltipProvider>
				<Tooltip>
					<TooltipTrigger>
						<Avatar
							className={cn(
								"h-8 w-8 shrink-0 text-xs",
								p.critical && "ring-2 ring-destructive",
								followUp && "ring-2 ring-yellow-500",
							)}
						>
							<AvatarFallback
								className={cn(
									p.critical && "bg-destructive/10 text-destructive",
									followUp &&
										"bg-yellow-500/10 text-yellow-700 dark:text-yellow-400",
								)}
							>
								{getInitials(p)}
							</AvatarFallback>
						</Avatar>
					</TooltipTrigger>
					{p.critical && (
						<TooltipContent side="right">
							<Text uuid="clinical.patient.critical.label" />
						</TooltipContent>
					)}
				</Tooltip>
			</TooltipProvider>
			<span className="font-medium truncate">{fullName}</span>
			{followUp && (
				<TooltipProvider>
					<Tooltip>
						<TooltipTrigger
							data-testid="follow-up-badge"
							className={cn(
								"inline-flex shrink-0 items-center gap-1 rounded-md border px-1.5 py-0.5 text-[10px] font-medium",
								FOLLOW_UP_BADGE,
							)}
						>
							<Repeat className="h-3 w-3" />
							{textGet("clinical.patient.follow_up.label")}
						</TooltipTrigger>
						<TooltipContent side="top">
							{textGet(tooltipKey, {
								date: formatDate(p.follow_up_due_date, "long"),
							})}
						</TooltipContent>
					</Tooltip>
				</TooltipProvider>
			)}
		</div>
	);
}

export function NextAppointmentCell({ patient }: { patient: Patient }) {
	const nextScheduled = patient.appointments?.find((a) =>
		isUpcomingStatus(a.status),
	);

	// Priority 1: a formal scheduled appointment
	if (nextScheduled) {
		const apptDate = new Date(nextScheduled.date);
		const today = new Date();
		today.setHours(0, 0, 0, 0);
		const apptDay = new Date(apptDate);
		apptDay.setHours(0, 0, 0, 0);
		const diffDays = Math.round(
			(apptDay.getTime() - today.getTime()) / 86400000,
		);

		const colorClass =
			diffDays === 0
				? "bg-red-500/15 text-red-700 dark:text-red-400 border-red-400/40"
				: diffDays === 1
					? "bg-amber-500/15 text-amber-700 dark:text-amber-400 border-amber-400/40"
					: "bg-emerald-500/15 text-emerald-700 dark:text-emerald-400 border-emerald-400/40";

		return (
			<span
				className={`inline-flex flex-col gap-0.5 rounded-md border px-2 py-1 text-xs font-medium ${colorClass}`}
			>
				<FormattedDate value={apptDate} style="day-month" />
				<span className="opacity-80">
					{nextScheduled.start_time} – {nextScheduled.end_time}
				</span>
			</span>
		);
	}

	const lastRecord = patient.medical_records?.[0];

	// Priority 2: marked "no more appointments" (discharged)
	if (lastRecord?.next_appointment_status === "not_required") {
		return (
			<span className="inline-flex rounded-md border px-2 py-1 text-xs font-medium bg-slate-500/15 text-slate-600 dark:text-slate-400 border-slate-400/40">
				<Text uuid="clinical.patient.appointment.not_required" />
			</span>
		);
	}

	// Priority 3: date suggested by the doctor
	const suggestedDate = parseDateOnly(lastRecord?.next_appointment_date);
	if (suggestedDate) {
		return (
			<span className="inline-flex flex-col gap-0.5 rounded-md border px-2 py-1 text-xs font-medium bg-blue-500/15 text-blue-700 dark:text-blue-400 border-blue-400/40">
				<FormattedDate value={suggestedDate} style="day-month" />
				<span className="opacity-80 text-[10px]">
					<Text uuid="clinical.patient.appointment.suggested" />
				</span>
			</span>
		);
	}

	// Priority 4: date estimated from the periodic follow-up
	const dueDate = parseDateOnly(patient.follow_up_due_date);
	if (
		dueDate &&
		patient.follow_up_state &&
		patient.follow_up_state !== "off" &&
		patient.follow_up_state !== "discharged"
	) {
		return (
			<span
				className={cn(
					"inline-flex flex-col gap-0.5 rounded-md border px-2 py-1 text-xs font-medium",
					needsFollowUp(patient)
						? FOLLOW_UP_BADGE
						: "bg-blue-500/5 text-blue-700 dark:text-blue-400 border-blue-400/40",
				)}
			>
				<FormattedDate value={dueDate} style="day-month" />
				<span className="opacity-80 text-[10px]">
					<Text uuid="clinical.patient.appointment.estimated" />
				</span>
			</span>
		);
	}

	// Priority 5: pending with no date
	if (lastRecord?.next_appointment_status === "pending") {
		return (
			<span className="inline-flex rounded-md border px-2 py-1 text-xs font-medium bg-slate-500/5 text-muted-foreground border-slate-400/40">
				<Text uuid="clinical.patient.appointment.pending_no_date" />
			</span>
		);
	}

	return <span className="text-muted-foreground">—</span>;
}

function RenderActions({ row }: DataTableCellContext<Patient, unknown>) {
	const navigate = useNavigate();
	const setPatient = usePatientStore(selectSetPatient);
	const params = new URLSearchParams({
		patient_id: String(row.original.ID),
	});
	const { checkPermission } = usePermission();
	const refreshPatientList = useClinicalListStore((s) => s.refreshPatientList);
	const [followUpOpen, setFollowUpOpen] = React.useState(false);
	return (
		<div className="flex items-center gap-1 justify-end">
			<FollowUpDialog
				open={followUpOpen}
				onOpenChange={setFollowUpOpen}
				patient={row.original}
				onSaved={refreshPatientList}
			/>
			<DropdownMenu>
				<DropdownMenuTrigger
					render={
						<Button variant="ghost" size="icon">
							<MoreVertical className="h-4 w-4" />
							<span className="sr-only">
								<Text uuid="table.button.open_menu" />
							</span>
						</Button>
					}
				/>
				<DropdownMenuContent align="end" className="w-48">
					<DropdownMenuGroup>
						<DropdownMenuLabel>
							<Text uuid="table.actions" />
						</DropdownMenuLabel>
						{checkPermission([
							PERMISSIONS.MEDICAL_RECORD.PERMISSION_CREATE_PATIENT,
						]) && (
							<DropdownMenuItem
								onClick={() => {
									navigate(
										`/clinical/medical-records/create?${params.toString()}`,
									);
								}}
							>
								<Plus className="w-4 h-4 mr-2" />
								<Text uuid="clinical.medical_record.new" />
							</DropdownMenuItem>
						)}
						<DropdownMenuItem
							onClick={() => {
								setPatient(row.original);
								navigate(`/clinical/medical-records/${row.original.ID}`);
							}}
						>
							<Eye className="w-4 h-4 mr-2" />
							<Text uuid="clinical.medical_record.view" />
						</DropdownMenuItem>
						{checkPermission([
							PERMISSIONS.MEDICAL_RECORD.PERMISSION_UPDATE_PATIENT,
						]) && (
							<DropdownMenuItem
								onClick={() => {
									navigate(`/clinical/edit/${row.original.ID}`);
								}}
							>
								<Pencil className="w-4 h-4 mr-2" />
								<Text uuid="clinical.patient.edit" />
							</DropdownMenuItem>
						)}
						{checkPermission([
							PERMISSIONS.MEDICAL_RECORD.PERMISSION_CREATE_MEDICAL_REPORT,
						]) && (
							<DropdownMenuItem
								onClick={() =>
									navigate(
										`/clinical/medical-reports/create?${params.toString()}`,
									)
								}
							>
								<FileText className="w-4 h-4 mr-2" />
								<Text uuid="clinical.patient.generate_report" />
							</DropdownMenuItem>
						)}
						{checkPermission([
							PERMISSIONS.MEDICAL_RECORD.PERMISSION_CREATE_MEDICAL_CERTIFICATE,
						]) && (
							<DropdownMenuItem
								onClick={() =>
									navigate(
										`/clinical/medical-certificates/create?${params.toString()}`,
									)
								}
							>
								<FileCheck className="w-4 h-4 mr-2" />
								<Text uuid="clinical.patient.generate_certificate" />
							</DropdownMenuItem>
						)}
						<DropdownMenuItem
							onClick={() =>
								navigate(`/clinical/medical-documents?${params.toString()}`)
							}
						>
							<FolderOpen className="w-4 h-4 mr-2" />
							<Text uuid="clinical.patient.generate_documents" />
						</DropdownMenuItem>
						{checkPermission([
							PERMISSIONS.MEDICAL_RECORD.PERMISSION_UPDATE_PATIENT,
						]) && (
							<DropdownMenuItem onClick={() => setFollowUpOpen(true)}>
								<Repeat className="w-4 h-4 mr-2" />
								<Text uuid="clinical.patient.follow_up.edit" />
							</DropdownMenuItem>
						)}
						{(checkPermission([
							PERMISSIONS.MEDICAL_RECORD.PERMISSION_READ_PATIENT_ATTACHMENT,
						]) ||
							checkPermission([
								PERMISSIONS.MEDICAL_RECORD.PERMISSION_UPLOAD_PATIENT_ATTACHMENT,
							])) && (
							<DropdownMenuItem
								onClick={() =>
									navigate(
										`/clinical/medical-documents?${params.toString()}&tab=files`,
									)
								}
							>
								<Paperclip className="w-4 h-4 mr-2" />
								<Text uuid="clinical.patient.files" />
							</DropdownMenuItem>
						)}
					</DropdownMenuGroup>
				</DropdownMenuContent>
			</DropdownMenu>
		</div>
	);
}

export const patientColumns: DataTableColumnDef<Patient>[] = [
	selectColumn<Patient>(),
	{
		id: "patient",
		header: () => <Text uuid="clinical.patient.name" />,
		meta: { title: "table.column.patient", phone: "title" },
		size: 220,
		cell: ({ row }) => <PatientNameCell patient={row.original} />,
	},
	{
		accessorKey: "document",
		header: () => <Text uuid="clinical.patient.document" />,
		meta: { title: "table.column.document", phone: "subtitle" },
		size: 130,
	},
	{
		accessorKey: "phone",
		header: () => <Text uuid="clinical.patient.phone" />,
		meta: { title: "table.column.phone" },
		cell: ({ row }) => {
			return row.original.phone ? (
				<span>{row.original.phone}</span>
			) : (
				<span className="text-muted-foreground">—</span>
			);
		},
		size: 120,
	},
	{
		accessorKey: "diagnosis",
		header: () => <Text uuid="clinical.patient.diagnosis" />,
		meta: { title: "table.column.diagnosis" },
		cell: ({ row }) => {
			const diagnosis = resolvePatientDiagnosis(row.original);
			if (!diagnosis) return <span className="text-muted-foreground">—</span>;
			if (diagnosis.source === "patient") {
				return (
					<span className="truncate max-w-[180px] block">{diagnosis.text}</span>
				);
			}
			return (
				<TooltipProvider>
					<Tooltip>
						<TooltipTrigger className="text-left">
							<span className="block max-w-[180px] cursor-help">
								<span className="line-clamp-2 text-muted-foreground">
									{diagnosis.text}
								</span>
							</span>
						</TooltipTrigger>
						<TooltipContent side="top" className="max-w-sm space-y-1 text-xs">
							<p className="whitespace-pre-wrap">{diagnosis.text}</p>
							<p className="text-muted-foreground">
								<Text uuid="clinical.patient.diagnosis.from_assessment" />
							</p>
						</TooltipContent>
					</Tooltip>
				</TooltipProvider>
			);
		},
		size: 180,
	},
	{
		id: "next_appointment",
		header: () => (
			<div className="flex items-center gap-1">
				<Text uuid="clinical.patient.next_appointment" />
				<TooltipProvider>
					<Tooltip>
						<TooltipTrigger className="cursor-help">
							<HelpCircle className="h-3.5 w-3.5 text-muted-foreground shrink-0" />
						</TooltipTrigger>
						<TooltipContent side="top" className="max-w-48 text-xs space-y-1">
							<p className="font-medium">
								<Text uuid="clinical.patient.next_appointment" />
							</p>
							<div className="flex items-center gap-1.5">
								<span className="inline-block h-2 w-2 rounded-full bg-red-500" />
								<span>
									<Text uuid="clinical.patient.appointment.today" />
								</span>
							</div>
							<div className="flex items-center gap-1.5">
								<span className="inline-block h-2 w-2 rounded-full bg-amber-500" />
								<span>
									<Text uuid="clinical.patient.appointment.tomorrow" />
								</span>
							</div>
							<div className="flex items-center gap-1.5">
								<span className="inline-block h-2 w-2 rounded-full bg-emerald-500" />
								<span>
									<Text uuid="clinical.patient.appointment.upcoming" />
								</span>
							</div>
							<div className="flex items-center gap-1.5">
								<span className="inline-block h-2 w-2 rounded-full bg-blue-500" />
								<span>
									<Text uuid="clinical.patient.appointment.suggested" />
								</span>
							</div>
							<div className="flex items-center gap-1.5">
								<span className="inline-block h-2 w-2 rounded-full bg-slate-400" />
								<span>
									<Text uuid="clinical.patient.appointment.not_required" />
								</span>
							</div>
							<div className="flex items-center gap-1.5">
								<span className="inline-block h-2 w-2 rounded-full bg-yellow-500" />
								<span>
									<Text uuid="clinical.patient.follow_up.legend" />
								</span>
							</div>
						</TooltipContent>
					</Tooltip>
				</TooltipProvider>
			</div>
		),
		meta: { title: "table.column.next_appointment", phone: "status" },
		size: 120,
		cell: ({ row }) => <NextAppointmentCell patient={row.original} />,
	},
	{
		accessorKey: "medic",
		header: () => <Text uuid="clinical.patient.medic" />,
		meta: { title: "table.column.medic" },
		cell: ({ row }) => (
			<DoctorName
				doctorId={row.original.doctor_id}
				legacyName={row.original.medic}
				fallback={<span className="text-muted-foreground">—</span>}
			/>
		),
		size: 120,
	},
	{
		cell: (props) => <RenderActions {...props} />,
		id: "actions",
		size: 50,
	},
];

const OPTIONAL_COLUMN_KEYS: Record<string, string> = {
	diagnosis: "show_diagnosis",
	next_appointment: "show_next_appointment",
	medic: "show_medic",
};

export function usePatientColumns(): DataTableColumnDef<Patient>[] {
	const { settings } = useTenantSettings();
	const clinical = settings.clinical;

	return patientColumns.filter((col) => {
		const key =
			(col as { accessorKey?: string }).accessorKey ??
			(col as { id?: string }).id;
		const settingKey = key ? OPTIONAL_COLUMN_KEYS[key] : undefined;
		if (!settingKey) return true;
		return clinical[settingKey as keyof typeof clinical] !== false;
	});
}
