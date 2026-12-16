import { isValidIssuerRuc, useText } from "@pengi/shared";
import {
	Button,
	Checkbox,
	Form,
	FormInput,
	FormSelect,
	Label,
	Text,
} from "@pengi/ui";
import { Loader2, Save } from "lucide-react";
import { useMemo, useRef, useState } from "react";
import type { UseFormReturn } from "react-hook-form";
import * as z from "zod";
import {
	RIMPE_LEGENDS,
	type SriStatus,
	updateSriInfo,
} from "@/api/tenant-service";

/** Establecimiento / punto de emisión: three digits other than 000. */
const emissionCode = z
	.string()
	.trim()
	.regex(/^\d{3}$/, "billing.sri.info.emission_code.invalid")
	.refine((v) => v !== "000", "billing.sri.info.emission_code.invalid");

/** "none" stands for "no RIMPE legend" (a select cannot hold ""). */
const RIMPE_OPTIONS = ["none", "entrepreneur", "popular_business"] as const;
type RimpeOption = (typeof RIMPE_OPTIONS)[number];

/** The select option of a stored legend; an unknown legend counts as none. */
export function rimpeOption(legend: string | undefined): RimpeOption {
	if (legend === RIMPE_LEGENDS.entrepreneur) return "entrepreneur";
	if (legend === RIMPE_LEGENDS.popular_business) return "popular_business";
	return "none";
}

export const rimpeLegend = (option: RimpeOption) =>
	option === "none" ? "" : RIMPE_LEGENDS[option];

/** A stored legend that none of the options represent (saving would drop it). */
export const nonCanonicalRimpe = (legend: string | undefined) => {
	const trimmed = legend?.trim() ?? "";
	return trimmed !== "" && rimpeOption(legend) === "none" ? trimmed : null;
};

/** API error codes that belong to one field of this form. */
const FIELD_ERRORS: Record<string, { field: keyof FormValues; key: string }[]> =
	{
		"E-TEN-007": [
			{
				field: "withholding_agent",
				key: "billing.sri.info.withholding_agent.invalid",
			},
		],
		"E-TEN-008": [
			{ field: "rimpe", key: "billing.sri.info.rimpe_taxpayer.invalid" },
		],
		"E-TEN-010": [{ field: "tax_id", key: "billing.sri.info.tax_id.invalid" }],
		"E-TEN-009": [
			{
				field: "sri_establishment_code",
				key: "billing.sri.info.emission_code.invalid",
			},
			{
				field: "sri_emission_point",
				key: "billing.sri.info.emission_code.invalid",
			},
		],
	};

const sriInfoFields = {
	trade_name: z.string().trim().min(1, "form.validation.required").max(300),
	corporate_name: z.string().trim().min(1, "form.validation.required").max(300),
	address: z.string().trim().min(1, "form.validation.required").max(300),
	accounting_obliged: z.boolean().default(false),
	special_contributor_number: z.string().default(""),
	withholding_agent: z
		.string()
		.trim()
		.regex(/^\d{0,8}$/, "billing.sri.info.withholding_agent.invalid")
		.default(""),
	rimpe: z.enum(RIMPE_OPTIONS),
	sri_establishment_code: emissionCode,
	sri_emission_point: emissionCode,
};

/**
 * The form's schema. The RUC is checked like the API does: in full when it
 * changes (isValidIssuerRuc), while the RUC already stored is accepted as is,
 * so a company saved before the check can still save its other settings.
 */
export const sriInfoSchema = (storedTaxId = "") =>
	z.object({
		tax_id: z
			.string()
			.trim()
			.refine(
				(v) => (v !== "" && v === storedTaxId) || isValidIssuerRuc(v),
				"billing.sri.info.tax_id.invalid",
			),
		...sriInfoFields,
	});

type FormValues = z.infer<ReturnType<typeof sriInfoSchema>>;

interface SriInfoFormProps {
	initialData?: SriStatus | null;
	onSuccess?: () => void;
}

export function SriInfoForm({ initialData, onSuccess }: SriInfoFormProps) {
	const [loading, setLoading] = useState(false);
	const { textGet } = useText();
	// The form instance, to turn the API's field errors into field messages.
	const formRef = useRef<UseFormReturn<FormValues> | null>(null);
	// A legacy legend the options can't show: say so instead of dropping it silently.
	const legacyRimpe = nonCanonicalRimpe(initialData?.rimpe_taxpayer);
	const storedTaxId = initialData?.tax_id ?? "";
	const schema = useMemo(() => sriInfoSchema(storedTaxId), [storedTaxId]);

	const defaultValues: FormValues = {
		tax_id: initialData?.tax_id || "",
		trade_name: initialData?.trade_name || "",
		corporate_name: initialData?.corporate_name || "",
		address: initialData?.address || "",
		accounting_obliged: initialData?.accounting_obliged || false,
		special_contributor_number: initialData?.special_contributor_number || "",
		withholding_agent: initialData?.withholding_agent || "",
		rimpe: rimpeOption(initialData?.rimpe_taxpayer),
		sri_establishment_code: initialData?.sri_establishment_code || "001",
		sri_emission_point: initialData?.sri_emission_point || "001",
	};

	const onSubmit = async (values: FormValues) => {
		setLoading(true);
		try {
			const { rimpe, ...rest } = values;
			const response = await updateSriInfo({
				...rest,
				rimpe_taxpayer: rimpeLegend(rimpe),
			});
			if (response.success) {
				onSuccess?.();
				return;
			}
			for (const { field, key } of FIELD_ERRORS[
				response.data?.error_code ?? ""
			] ?? []) {
				formRef.current?.setError(field, { message: key });
			}
		} finally {
			setLoading(false);
		}
	};

	return (
		<Form schema={schema} defaultValues={defaultValues} onSubmit={onSubmit}>
			{(field) => {
				formRef.current = field as unknown as UseFormReturn<FormValues>;
				return (
					<div className="space-y-6">
						<div className="grid gap-4 md:grid-cols-2">
							<FormInput
								field={field}
								name="tax_id"
								label={textGet("billing.sri.info.tax_id.label")}
								placeholder="0999999999001"
								inputMode="numeric"
								maxLength={13}
							/>
							<FormInput
								field={field}
								name="corporate_name"
								label={textGet("billing.sri.info.corporate_name.label")}
								placeholder={textGet(
									"billing.sri.info.corporate_name.placeholder",
								)}
							/>
							<FormInput
								field={field}
								name="trade_name"
								label={textGet("billing.sri.info.trade_name.label")}
								placeholder={textGet("billing.sri.info.trade_name.placeholder")}
							/>
							<FormInput
								field={field}
								name="address"
								label={textGet("billing.sri.info.address.label")}
								placeholder={textGet("billing.sri.info.address.placeholder")}
							/>
						</div>
						<div className="flex items-center space-x-2">
							<Checkbox
								id="accounting_obliged"
								checked={field.watch("accounting_obliged")}
								onCheckedChange={(checked) =>
									field.setValue("accounting_obliged", checked as boolean)
								}
							/>
							<Label
								htmlFor="accounting_obliged"
								className="text-sm font-medium leading-none peer-disabled:cursor-not-allowed peer-disabled:opacity-70"
							>
								<Text uuid="billing.sri.info.accounting_obliged.label" />
							</Label>
						</div>

						<div className="space-y-4 border-t pt-4">
							<div>
								<span className="block text-sm font-medium">
									<Text uuid="billing.sri.info.emission.title" />
								</span>
								<span className="text-muted-foreground block text-xs">
									<Text uuid="billing.sri.info.emission.desc" />
								</span>
							</div>
							<div className="grid gap-4 md:grid-cols-2">
								<FormInput
									field={field}
									name="sri_establishment_code"
									label={textGet("billing.invoice.establishment.code")}
									placeholder="001"
									inputMode="numeric"
									maxLength={3}
								/>
								<FormInput
									field={field}
									name="sri_emission_point"
									label={textGet("billing.invoice.emission.point")}
									placeholder="001"
									inputMode="numeric"
									maxLength={3}
								/>
							</div>
						</div>

						<div className="space-y-4 border-t pt-4">
							<div>
								<span className="block text-sm font-medium">
									<Text uuid="billing.sri.info.tax_classification.title" />
								</span>
								<span className="text-muted-foreground block text-xs">
									<Text uuid="billing.sri.info.tax_classification.desc" />
								</span>
							</div>
							{/* Same two columns as the fields above, so the edges line up */}
							<div className="grid gap-4 md:grid-cols-2">
								<FormInput
									field={field}
									name="special_contributor_number"
									label={textGet(
										"billing.sri.info.special_contributor_number.label",
									)}
									placeholder="0000"
								/>
								<FormInput
									field={field}
									name="withholding_agent"
									label={textGet("billing.sri.info.withholding_agent.label")}
									description={textGet(
										"billing.sri.info.withholding_agent.desc",
									)}
									placeholder="1"
									inputMode="numeric"
									maxLength={8}
								/>
								<div className="md:col-span-2">
									<FormSelect
										field={field}
										name="rimpe"
										label={textGet("billing.sri.info.rimpe_taxpayer.label")}
										options={[
											{
												value: "none",
												label: textGet("billing.sri.info.rimpe.none"),
											},
											{
												value: "entrepreneur",
												label: textGet("billing.sri.info.rimpe.entrepreneur"),
											},
											{
												value: "popular_business",
												label: textGet(
													"billing.sri.info.rimpe.popular_business",
												),
											},
										]}
									/>
									{legacyRimpe && (
										<p
											role="status"
											className="mt-2 text-sm text-amber-700 dark:text-amber-400"
										>
											{textGet("billing.sri.info.rimpe.legacy", {
												value: legacyRimpe,
											})}
										</p>
									)}
								</div>
							</div>
						</div>

						<Button type="submit" disabled={loading} className="w-fit">
							{loading ? (
								<Loader2 className="mr-2 h-4 w-4 animate-spin" />
							) : (
								<Save className="mr-2 h-4 w-4" />
							)}
							<Text uuid="form.save" />
						</Button>
					</div>
				);
			}}
		</Form>
	);
}
