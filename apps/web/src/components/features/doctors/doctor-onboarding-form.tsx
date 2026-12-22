import { useText } from "@pengi/shared";
import { Button, DialogFooter, Form, FormCombobox, FormInput } from "@pengi/ui";
import { Loader2 } from "lucide-react";
import { z } from "zod";
import { SPECIALTY_OTHER } from "@/api/doctors-service";
import { useSpecialties } from "@/store/doctors-store";

const schema = z
	.object({
		full_name: z.string().trim().min(1, "doctors.form.error.required"),
		specialty: z.string().min(1, "doctors.form.error.required"),
		specialty_other: z.string().optional(),
		professional_registry: z.string().optional(),
	})
	.refine(
		(data) =>
			data.specialty !== SPECIALTY_OTHER || !!data.specialty_other?.trim(),
		{
			message: "doctors.form.error.specialty_other",
			path: ["specialty_other"],
		},
	);

export type DoctorOnboardingValues = z.infer<typeof schema>;

export default function DoctorOnboardingForm({
	defaultName,
	saving,
	onSubmit,
	onBack,
}: {
	defaultName: string;
	saving: boolean;
	onSubmit: (values: DoctorOnboardingValues) => void;
	onBack: () => void;
}) {
	const { textGet } = useText();
	const specialties = useSpecialties();
	return (
		<Form
			schema={schema}
			onSubmit={onSubmit}
			defaultValues={{
				full_name: defaultName,
				specialty: "",
				specialty_other: "",
				professional_registry: "",
			}}
		>
			{(field) => (
				<div className="space-y-4">
					<FormInput
						field={field}
						name="full_name"
						label={textGet("doctors.form.full_name")}
						placeholder={textGet("doctors.form.full_name.placeholder")}
					/>
					<FormCombobox
						field={field}
						name="specialty"
						label={textGet("doctors.form.specialty")}
						placeholder={textGet("doctors.form.specialty.placeholder")}
						options={specialties.map((s) => ({
							value: s.code,
							label: textGet(s.label_key),
						}))}
					/>
					{field.watch("specialty") === SPECIALTY_OTHER && (
						<FormInput
							field={field}
							name="specialty_other"
							label={textGet("doctors.form.specialty_other")}
							placeholder={textGet("doctors.form.specialty_other.placeholder")}
						/>
					)}
					<FormInput
						field={field}
						name="professional_registry"
						label={textGet("doctors.form.professional_registry")}
						placeholder={textGet(
							"doctors.form.professional_registry.placeholder",
						)}
						isOptional
					/>
					<DialogFooter>
						<Button type="button" variant="outline" onClick={onBack}>
							{textGet("doctors.onboarding.back")}
						</Button>
						<Button type="submit" disabled={saving}>
							{saving && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
							{textGet("doctors.onboarding.create")}
						</Button>
					</DialogFooter>
				</div>
			)}
		</Form>
	);
}
