import { useText } from "@pengi/shared";
import {
	Badge,
	Button,
	Card,
	CardContent,
	CardDescription,
	CardHeader,
	CardTitle,
	Spinner,
	Table,
	TableBody,
	TableCell,
	TableHead,
	TableHeader,
	TableRow,
} from "@pengi/ui";
import type { ImportKind, ImportPreview } from "@/api/import-service";
import { useImportLabels } from "@/components/features/import/labels";

/** A file holds up to 5 000 rows; the table shows the first ones. */
const MAX_SHOWN_ROWS = 100;

interface PreviewStepProps {
	kind: ImportKind;
	preview: ImportPreview;
	busy: boolean;
	onBack: () => void;
	onConfirm: () => void;
}

export function PreviewStep({
	kind,
	preview,
	busy,
	onBack,
	onConfirm,
}: PreviewStepProps) {
	const { textGet } = useText();
	const { plan, rows } = preview;
	const { statuses, detail } = useImportLabels();
	const counts = [
		[textGet("clinical.import.count.total"), preview.total],
		[textGet("clinical.import.count.valid"), preview.valid],
		[textGet("clinical.import.count.duplicates"), preview.duplicates],
		[textGet("clinical.import.count.errors"), preview.errors],
	] as const;
	const quota = {
		limit: plan.limit,
		current: plan.current,
		incoming: plan.incoming,
	};

	return (
		<Card>
			<CardHeader>
				<CardTitle>{textGet("clinical.import.step.preview")}</CardTitle>
				<CardDescription>
					{textGet("clinical.import.preview.description")}
				</CardDescription>
			</CardHeader>
			<CardContent className="space-y-6">
				<dl className="grid grid-cols-2 gap-3 sm:grid-cols-4">
					{counts.map(([label, value]) => (
						<div key={label} className="rounded-lg border p-3">
							<dt className="text-sm text-muted-foreground">{label}</dt>
							<dd className="text-2xl font-bold tabular-nums">{value}</dd>
						</div>
					))}
				</dl>

				{kind === "patients" && plan.limit !== -1 && (
					<p
						className={
							plan.exceeded
								? "text-sm font-medium text-destructive"
								: "text-sm text-muted-foreground"
						}
						role={plan.exceeded ? "alert" : undefined}
					>
						{plan.exceeded
							? textGet("clinical.import.plan.exceeded", quota)
							: textGet("clinical.import.plan.quota", quota)}
					</p>
				)}

				{rows.length > 0 && (
					<div className="space-y-2">
						<div className="max-h-96 overflow-auto rounded-lg border">
							<Table>
								<TableHeader>
									<TableRow>
										<TableHead>
											{textGet("clinical.import.row.number")}
										</TableHead>
										<TableHead>
											{textGet("clinical.import.row.status")}
										</TableHead>
										<TableHead>
											{textGet("clinical.import.row.detail")}
										</TableHead>
									</TableRow>
								</TableHeader>
								<TableBody>
									{rows.slice(0, MAX_SHOWN_ROWS).map((item) => (
										<TableRow key={item.row}>
											<TableCell className="tabular-nums">{item.row}</TableCell>
											<TableCell>
												<Badge
													variant={
														item.status === "error" ? "destructive" : "outline"
													}
												>
													{statuses[item.status]}
												</Badge>
											</TableCell>
											<TableCell className="whitespace-normal">
												{detail(item)}
											</TableCell>
										</TableRow>
									))}
								</TableBody>
							</Table>
						</div>
						{rows.length > MAX_SHOWN_ROWS && (
							<p className="text-xs text-muted-foreground">
								{textGet("clinical.import.preview.truncated", {
									shown: MAX_SHOWN_ROWS,
									total: rows.length,
								})}
							</p>
						)}
					</div>
				)}

				<div className="flex justify-between gap-2">
					<Button
						type="button"
						variant="outline"
						disabled={busy}
						onClick={onBack}
					>
						{textGet("clinical.import.back")}
					</Button>
					<Button
						type="button"
						disabled={busy || plan.exceeded || preview.valid === 0}
						onClick={onConfirm}
					>
						{busy && <Spinner className="mr-2" />}
						{textGet("clinical.import.confirm")}
					</Button>
				</div>
			</CardContent>
		</Card>
	);
}
