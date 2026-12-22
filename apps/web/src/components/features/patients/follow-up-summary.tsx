import { parseDateOnly, useText } from "@pengi/shared";
import { Badge, Button, Text } from "@pengi/ui";
import { Repeat } from "lucide-react";
import React from "react";
import type { Patient } from "@/api/clinical-service";
import { FormattedDate } from "@/components/custom/formatted";
import { FollowUpDialog } from "@/components/features/patients/follow-up-dialog";
import usePermission from "@/hooks/use-permission";
import { PERMISSIONS } from "@/lib/constants";
import { cn } from "@/lib/utils";
import {
	FOLLOW_UP_BADGE,
	needsFollowUp,
} from "@/sections/columns/clinical/patient-columns";

interface FollowUpSummaryProps {
	patient: Patient;
	/** Called after the follow-up is saved, with the updated patient. */
	onSaved: (patient: Patient) => void;
	/** Other actions on the patient's status, before the edit button. */
	actions?: React.ReactNode;
}

/** Follow-up frequency, state, estimated next visit and the edit button. */
export function FollowUpSummary({
	patient,
	onSaved,
	actions,
}: FollowUpSummaryProps) {
	const { textGet } = useText();
	const { checkPermission } = usePermission();
	const [open, setOpen] = React.useState(false);
	const active = patient.follow_up_enabled !== false;
	const dueDate = parseDateOnly(patient.follow_up_due_date);
	const showDue =
		dueDate &&
		patient.follow_up_state &&
		patient.follow_up_state !== "off" &&
		patient.follow_up_state !== "discharged";

	return (
		<div
			data-testid="follow-up-summary"
			className="flex flex-wrap items-center gap-x-3 gap-y-2 rounded-lg border px-3 py-2 text-sm"
		>
			<span className="inline-flex items-center gap-1.5 font-medium">
				<Repeat className="h-4 w-4" />
				<Text uuid="clinical.patient.follow_up.label" />
			</span>
			<span>
				{patient.follow_up_months
					? textGet("clinical.patient.follow_up.every", {
							count: patient.follow_up_months,
						})
					: textGet("clinical.patient.follow_up.months.none")}
			</span>
			<Badge variant={active ? "secondary" : "outline"}>
				{textGet(
					active
						? "clinical.patient.follow_up.active"
						: "clinical.patient.follow_up.inactive",
				)}
			</Badge>
			{showDue && (
				<span
					className={cn(
						"inline-flex items-center gap-1.5 rounded-md border px-2 py-0.5 text-xs font-medium",
						needsFollowUp(patient) && FOLLOW_UP_BADGE,
					)}
				>
					<Text uuid="clinical.patient.follow_up.next_visit" />:
					<FormattedDate value={dueDate} style="long" />
				</span>
			)}
			<div className="ml-auto flex flex-wrap items-center gap-2">
				{actions}
				{checkPermission([
					PERMISSIONS.MEDICAL_RECORD.PERMISSION_UPDATE_PATIENT,
				]) && (
					<>
						<Button
							type="button"
							size="sm"
							variant="outline"
							onClick={() => setOpen(true)}
						>
							<Text uuid="clinical.patient.follow_up.edit" />
						</Button>
						<FollowUpDialog
							open={open}
							onOpenChange={setOpen}
							patient={patient}
							onSaved={onSaved}
						/>
					</>
				)}
			</div>
		</div>
	);
}
