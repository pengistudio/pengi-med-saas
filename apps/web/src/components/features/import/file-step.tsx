import { useText } from "@pengi/shared";
import {
	Button,
	Card,
	CardContent,
	CardDescription,
	CardHeader,
	CardTitle,
	Label,
	RadioGroup,
	RadioGroupItem,
	Spinner,
	useToast,
} from "@pengi/ui";
import { Download } from "lucide-react";
import {
	downloadImportTemplate,
	type ImportKind,
	MAX_IMPORT_SIZE,
} from "@/api/import-service";
import { FilePicker } from "@/components/custom/file-picker";
import { useImportLabels } from "@/components/features/import/labels";
import { saveBlob } from "@/pages/reports/report-utils";

const KINDS: ImportKind[] = ["patients", "records"];

interface FileStepProps {
	kind: ImportKind;
	onKindChange: (kind: ImportKind) => void;
	file: File | null;
	onFileChange: (file: File | null) => void;
	busy: boolean;
	onContinue: () => void;
}

export function FileStep({
	kind,
	onKindChange,
	file,
	onFileChange,
	busy,
	onContinue,
}: FileStepProps) {
	const { textGet } = useText();
	const { errorToast } = useToast();
	const { kinds } = useImportLabels();
	const kindDescriptions: Record<ImportKind, string> = {
		patients: textGet("clinical.import.kind.patients.description"),
		records: textGet("clinical.import.kind.records.description"),
	};

	function handleFile(next: File | null) {
		if (next && !/\.(xlsx|csv)$/i.test(next.name)) {
			errorToast(null, textGet("clinical.import.file.invalid_type"));
			onFileChange(null);
			return;
		}
		if (next && next.size > MAX_IMPORT_SIZE) {
			errorToast(null, textGet("clinical.import.file.too_large"));
			onFileChange(null);
			return;
		}
		onFileChange(next);
	}

	async function handleTemplate() {
		const res = await downloadImportTemplate(kind);
		if (res.success && res.data) {
			saveBlob(res.data, res.filename?.replaceAll('"', "") || `${kind}.xlsx`);
		}
	}

	return (
		<Card>
			<CardHeader>
				<CardTitle>{textGet("clinical.import.step.file")}</CardTitle>
				<CardDescription>
					{textGet("clinical.import.file.description")}
				</CardDescription>
			</CardHeader>
			<CardContent className="space-y-6">
				<RadioGroup
					value={kind}
					onValueChange={(value) => onKindChange(value as ImportKind)}
					aria-label={textGet("clinical.import.kind.label")}
				>
					{KINDS.map((option) => (
						<div key={option} className="flex items-start gap-3">
							<RadioGroupItem value={option} id={`import-kind-${option}`} />
							<div>
								<Label htmlFor={`import-kind-${option}`}>{kinds[option]}</Label>
								<p className="mt-1 text-sm text-muted-foreground">
									{kindDescriptions[option]}
								</p>
							</div>
						</div>
					))}
				</RadioGroup>
				<Button type="button" variant="outline" onClick={handleTemplate}>
					<Download className="mr-2 h-4 w-4" />
					{textGet("clinical.import.template.download")}
				</Button>
				<div className="space-y-2">
					<Label htmlFor="import-file">
						{textGet("clinical.import.file.label")}
					</Label>
					<FilePicker
						id="import-file"
						file={file}
						onChange={handleFile}
						accept=".xlsx,.csv"
						disabled={busy}
					/>
				</div>
				<div className="flex justify-end">
					<Button type="button" disabled={!file || busy} onClick={onContinue}>
						{busy && <Spinner className="mr-2" />}
						{textGet("clinical.import.continue")}
					</Button>
				</div>
			</CardContent>
		</Card>
	);
}
