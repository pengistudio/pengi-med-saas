import { useText } from "@pengi/shared";
import {
	Button,
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
	Form,
	FormSelect,
	Text,
} from "@pengi/ui";
import { Save } from "lucide-react";
import React from "react";
import { z } from "zod";
import { type Patient, updatePatientFollowUp } from "@/api/clinical-service";
import { FormSwitch } from "@/components/forms/form-switch";

export const FOLLOW_UP_VALUES = ["none", "1", "3", "6", "9", "12"] as const;

const followUpSchema = z.object({
	follow_up_months: z.enum(FOLLOW_UP_VALUES),
	follow_up_enabled: z.boolean(),
});

type FollowUpValues = z.infer<typeof followUpSchema>;

interface FollowUpDialogProps {
	open: boolean;
	onOpenChange: (open: boolean) => void;
	patient: Pick<Patient, "ID" | "follow_up_months" | "follow_up_enabled">;
	/** Called after a successful save, with the updated patient. */
	onSaved?: (patient: Patient) => void;
}

/** Edit a patient's follow-up: visit frequency (or none) and on/off. */
export function FollowUpDialog({
	open,
	onOpenChange,
	patient,
	onSaved,
}: FollowUpDialogProps) {
	const { textGet } = useText();
	const [loading, setLoading] = React.useState(false);

	const options = FOLLOW_UP_VALUES.map((v) => ({
		value: v,
		label:
			v === "none"
				? textGet("clinical.patient.follow_up.months.none")
				: textGet("clinical.patient.follow_up.every", { count: Number(v) }),
	}));

	const defaultValues: FollowUpValues = {
		follow_up_months: (patient.follow_up_months
			? String(patient.follow_up_months)
			: "none") as FollowUpValues["follow_up_months"],
		follow_up_enabled: patient.follow_up_enabled ?? true,
	};

	async function onSubmit(values: FollowUpValues) {
		setLoading(true);
		const res = await updatePatientFollowUp(patient.ID, {
			enabled: values.follow_up_enabled,
			months:
				values.follow_up_months === "none"
					? 0
					: Number(values.follow_up_months),
		});
		setLoading(false);
		if (res.success) {
			onOpenChange(false);
			if (res.data) onSaved?.(res.data);
		}
	}

	return (
		<Dialog open={open} onOpenChange={onOpenChange}>
			<DialogContent className="sm:max-w-[480px]">
				<DialogHeader>
					<DialogTitle>
						<Text uuid="clinical.patient.follow_up.dialog.title" />
					</DialogTitle>
					<DialogDescription>
						<Text uuid="clinical.patient.follow_up.dialog.description" />
					</DialogDescription>
				</DialogHeader>
				<Form
					schema={followUpSchema}
					defaultValues={defaultValues}
					onSubmit={onSubmit}
				>
					{(field) => (
						<div className="space-y-4">
							<FormSelect
								field={field}
								name="follow_up_months"
								label={textGet("clinical.patient.follow_up.months")}
								description={textGet("clinical.patient.follow_up.months.help")}
								options={options}
							/>
							<FormSwitch
								field={field}
								name="follow_up_enabled"
								label={textGet("clinical.patient.follow_up.enabled")}
								description={textGet("clinical.patient.follow_up.enabled.help")}
							/>
							<DialogFooter>
								<Button type="submit" disabled={loading}>
									<Save />
									<Text uuid="clinical.patient.follow_up.dialog.save" />
								</Button>
							</DialogFooter>
						</div>
					)}
				</Form>
			</DialogContent>
		</Dialog>
	);
}
