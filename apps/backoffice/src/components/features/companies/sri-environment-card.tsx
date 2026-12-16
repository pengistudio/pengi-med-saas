import { useText } from "@pengi/shared";
import {
	AlertDialog,
	AlertDialogAction,
	AlertDialogCancel,
	AlertDialogContent,
	AlertDialogDescription,
	AlertDialogFooter,
	AlertDialogHeader,
	AlertDialogTitle,
	Badge,
	Button,
	Card,
	CardContent,
	CardDescription,
	CardHeader,
	CardTitle,
	Input,
	Label,
	Spinner,
} from "@pengi/ui";
import React from "react";
import {
	type Company,
	type SriEnvironment,
	updateCompanySriEnvironment,
} from "@/api/company-service";

/**
 * The SRI ambiente the company issues in. The clinic administrator can move
 * it to producción too; going back to pruebas is only done here
 * (docs/adr/0006-ambiente-sri-por-tenant.md). Moving to producción asks for
 * the company's RUC typed exactly; back to pruebas only a confirmation.
 */
export function SriEnvironmentCard({ company }: { company: Company }) {
	const { textGet } = useText();
	const [environment, setEnvironment] = React.useState<SriEnvironment>(
		company.tenant?.sri_environment ?? "test",
	);
	const [open, setOpen] = React.useState(false);
	const [confirmTaxId, setConfirmTaxId] = React.useState("");
	const [busy, setBusy] = React.useState(false);

	const target: SriEnvironment = environment === "prod" ? "test" : "prod";
	const toProd = target === "prod";
	const canConfirm = !toProd || confirmTaxId.trim().length > 0;
	const name = { name: company.trade_name };
	const current =
		environment === "prod"
			? textGet("backoffice.companies.sri_environment.prod")
			: textGet("backoffice.companies.sri_environment.test");
	const labels = toProd
		? {
				action: textGet("backoffice.companies.sri_environment.switch.prod"),
				title: textGet(
					"backoffice.companies.sri_environment.confirm.prod.title",
				),
				description: textGet(
					"backoffice.companies.sri_environment.confirm.prod.description",
					name,
				),
			}
		: {
				action: textGet("backoffice.companies.sri_environment.switch.test"),
				title: textGet(
					"backoffice.companies.sri_environment.confirm.test.title",
				),
				description: textGet(
					"backoffice.companies.sri_environment.confirm.test.description",
					name,
				),
			};

	async function confirm(event: React.MouseEvent) {
		event.preventDefault();
		setBusy(true);
		const res = await updateCompanySriEnvironment(company.ID, {
			environment: target,
			confirm_tax_id: toProd ? confirmTaxId.trim() : undefined,
		});
		setBusy(false);
		if (res.success) {
			setEnvironment(res.data.tenant?.sri_environment ?? target);
			setConfirmTaxId("");
			setOpen(false);
		}
	}

	return (
		<Card>
			<CardHeader>
				<CardTitle className="flex items-center gap-2">
					{textGet("backoffice.companies.sri_environment.title")}
					<Badge
						variant={environment === "prod" ? "default" : "outline"}
						className={
							environment === "test"
								? "border-amber-500 text-amber-700 dark:text-amber-400"
								: undefined
						}
					>
						{current}
					</Badge>
				</CardTitle>
				<CardDescription>
					{textGet("backoffice.companies.sri_environment.description")}
				</CardDescription>
			</CardHeader>
			<CardContent>
				<Button
					type="button"
					variant={toProd ? "default" : "outline"}
					onClick={() => setOpen(true)}
				>
					{labels.action}
				</Button>
			</CardContent>
			<AlertDialog
				open={open}
				onOpenChange={(next) => {
					if (!next && !busy) {
						setOpen(false);
						setConfirmTaxId("");
					}
				}}
			>
				<AlertDialogContent>
					<AlertDialogHeader>
						<AlertDialogTitle>{labels.title}</AlertDialogTitle>
						<AlertDialogDescription>
							{labels.description}
						</AlertDialogDescription>
					</AlertDialogHeader>
					{toProd && (
						<div className="grid gap-2">
							<Label htmlFor="sri-env-confirm-ruc">
								{textGet("backoffice.companies.sri_environment.confirm.ruc")}
							</Label>
							<Input
								id="sri-env-confirm-ruc"
								inputMode="numeric"
								autoComplete="off"
								value={confirmTaxId}
								onChange={(e) => setConfirmTaxId(e.target.value)}
								disabled={busy}
							/>
						</div>
					)}
					<AlertDialogFooter>
						<AlertDialogCancel disabled={busy}>
							{textGet("backoffice.common.cancel")}
						</AlertDialogCancel>
						<AlertDialogAction onClick={confirm} disabled={busy || !canConfirm}>
							{busy && <Spinner />}
							{labels.action}
						</AlertDialogAction>
					</AlertDialogFooter>
				</AlertDialogContent>
			</AlertDialog>
		</Card>
	);
}
