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
	FormInput,
} from "@pengi/ui";
import { AlertTriangle, Loader2, Rocket } from "lucide-react";
import React from "react";
import { z } from "zod";
import type { ProductionEligibility } from "@/api/billing-service";
import { promoteSriProduction } from "@/api/tenant-service";

/** The RUC typed exactly (spaces around it ignored), as the API checks it. */
function confirmSchema(ruc: string) {
	return z.object({
		confirm_tax_id: z
			.string()
			.trim()
			.refine(
				(value) => value === ruc.trim(),
				"billing.readiness.production.dialog.confirm_mismatch",
			),
	});
}

type ConfirmValues = z.infer<ReturnType<typeof confirmSchema>>;

/**
 * "Pasar a producción": the clinic administrator moves the clinic from the
 * SRI test environment to production. Disabled, with what is missing, until
 * the server says it is eligible; the confirmation asks for the RUC typed.
 * The clinic cannot undo it: going back to test is done by Pengi.
 */
export function SriProductionForm({
	eligibility,
	taxId,
	onPromoted,
}: {
	eligibility: ProductionEligibility;
	/** The company's RUC, shown in the confirmation. */
	taxId: string;
	onPromoted: () => void;
}) {
	const { textGet } = useText();
	const [open, setOpen] = React.useState(false);
	const [saving, setSaving] = React.useState(false);
	const schema = React.useMemo(() => confirmSchema(taxId), [taxId]);

	async function onSubmit(values: ConfirmValues) {
		setSaving(true);
		const res = await promoteSriProduction(values.confirm_tax_id);
		setSaving(false);
		if (res.success) {
			setOpen(false);
			onPromoted();
		}
	}

	return (
		<div className="grid gap-4">
			{!eligibility.eligible && eligibility.missing.length > 0 && (
				<div className="grid gap-2 text-sm">
					<p className="font-medium">
						{textGet("billing.readiness.production.missing.title")}
					</p>
					<ul className="list-disc space-y-1 pl-4 text-muted-foreground">
						{eligibility.missing.map((code) => (
							<li key={code}>
								{textGet(`billing.readiness.production.missing.${code}`)}
							</li>
						))}
					</ul>
				</div>
			)}
			<Button
				type="button"
				className="w-fit"
				disabled={!eligibility.eligible}
				onClick={() => setOpen(true)}
			>
				<Rocket />
				{textGet("billing.readiness.production.action")}
			</Button>

			<Dialog open={open} onOpenChange={(next) => !saving && setOpen(next)}>
				<DialogContent className="sm:max-w-lg">
					<DialogHeader>
						<DialogTitle>
							{textGet("billing.readiness.production.dialog.title")}
						</DialogTitle>
						<DialogDescription>
							{textGet("billing.readiness.production.dialog.warning")}
						</DialogDescription>
					</DialogHeader>
					<div
						role="alert"
						className="flex items-start gap-3 rounded-xl border border-amber-500/30 bg-amber-500/10 px-4 py-3 text-sm"
					>
						<AlertTriangle className="mt-0.5 size-5 shrink-0 text-amber-600 dark:text-amber-400" />
						<p>{textGet("billing.readiness.production.dialog.irreversible")}</p>
					</div>
					<Form
						schema={schema}
						defaultValues={{ confirm_tax_id: "" }}
						onSubmit={onSubmit}
					>
						{(field) => (
							<>
								<FormInput
									field={field}
									name="confirm_tax_id"
									label={textGet(
										"billing.readiness.production.dialog.confirm_label",
										{ ruc: taxId },
									)}
									inputMode="numeric"
									autoComplete="off"
								/>
								<DialogFooter className="mt-6">
									<Button
										type="button"
										variant="outline"
										disabled={saving}
										onClick={() => setOpen(false)}
									>
										{textGet("common.cancel")}
									</Button>
									<Button type="submit" disabled={saving}>
										{saving && <Loader2 className="animate-spin" />}
										{textGet("billing.readiness.production.action")}
									</Button>
								</DialogFooter>
							</>
						)}
					</Form>
				</DialogContent>
			</Dialog>
		</div>
	);
}
