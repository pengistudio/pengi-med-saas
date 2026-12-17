import { useText } from "@pengi/shared";
import {
	Button,
	Card,
	CardContent,
	CardDescription,
	CardHeader,
	CardTitle,
} from "@pengi/ui";
import { Download } from "lucide-react";
import { useNavigate } from "react-router";
import type { ImportResult } from "@/api/import-service";
import { useImportLabels } from "@/components/features/import/labels";
import { toCsv } from "@/lib/csv";
import { saveBlob } from "@/pages/reports/report-utils";

interface ResultStepProps {
	result: ImportResult;
	onRestart: () => void;
}

export function ResultStep({ result, onRestart }: ResultStepProps) {
	const { textGet } = useText();
	const navigate = useNavigate();
	const { statuses, detail } = useImportLabels();
	// Warnings were imported: only the rows left out are rejected.
	const rejected = (result.rejected ?? []).filter(
		(item) => item.status !== "warning",
	);

	function downloadRejected() {
		const csv = toCsv([
			[
				textGet("clinical.import.row.number"),
				textGet("clinical.import.row.status"),
				textGet("clinical.import.row.detail"),
			],
			...rejected.map((item) => [
				item.row,
				statuses[item.status],
				detail(item),
			]),
		]);
		saveBlob(
			new Blob([csv], { type: "text/csv;charset=utf-8" }),
			textGet("clinical.import.result.file_name"),
		);
	}

	return (
		<Card>
			<CardHeader>
				<CardTitle>{textGet("clinical.import.step.result")}</CardTitle>
				<CardDescription>
					{textGet("clinical.import.result.summary", {
						imported: result.batch.imported,
						skipped: result.batch.skipped,
					})}
				</CardDescription>
			</CardHeader>
			<CardContent className="flex flex-wrap gap-2">
				{rejected.length > 0 && (
					<Button type="button" variant="outline" onClick={downloadRejected}>
						<Download className="mr-2 h-4 w-4" />
						{textGet("clinical.import.result.download_rejected")}
					</Button>
				)}
				<Button type="button" variant="outline" onClick={onRestart}>
					{textGet("clinical.import.result.new")}
				</Button>
				<Button type="button" onClick={() => navigate("/clinical")}>
					{textGet("clinical.import.result.go_patients")}
				</Button>
			</CardContent>
		</Card>
	);
}
