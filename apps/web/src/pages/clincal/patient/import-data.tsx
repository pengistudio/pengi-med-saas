import { useText } from "@pengi/shared";
import { Button, Text } from "@pengi/ui";
import { ArrowLeft } from "lucide-react";
import React from "react";
import { useNavigate } from "react-router";
import {
	createImport,
	getImports,
	type ImportBatch,
	type ImportDefaults,
	type ImportInspection,
	type ImportKind,
	type ImportMapping,
	type ImportPreview,
	type ImportRequest,
	type ImportResult,
	inspectImport,
	previewImport,
	undoImport,
} from "@/api/import-service";
import { PageHeader } from "@/components/custom/page-header";
import { DataTable } from "@/components/custom/table/data-table";
import { ConfirmActionDialog } from "@/components/features/exam-orders/confirm-action-dialog";
import { FileStep } from "@/components/features/import/file-step";
import { MappingStep } from "@/components/features/import/mapping-step";
import { PreviewStep } from "@/components/features/import/preview-step";
import { ResultStep } from "@/components/features/import/result-step";
import { getImportColumns } from "@/sections/columns/clinical/import-columns";

const STEPS = ["file", "mapping", "preview", "result"] as const;

type Step = (typeof STEPS)[number];

const ImportDataPage = () => {
	const { textGet } = useText();
	const navigate = useNavigate();
	const stepLabels: Record<Step, string> = {
		file: textGet("clinical.import.step.file"),
		mapping: textGet("clinical.import.step.mapping"),
		preview: textGet("clinical.import.step.preview"),
		result: textGet("clinical.import.step.result"),
	};

	// Nothing is kept on the server between steps: the file and the mapping are
	// sent again on preview and on confirm.
	const [step, setStep] = React.useState<Step>("file");
	const [kind, setKind] = React.useState<ImportKind>("patients");
	const [file, setFile] = React.useState<File | null>(null);
	const [inspection, setInspection] = React.useState<ImportInspection>();
	const [mapping, setMapping] = React.useState<ImportMapping>({});
	const [defaults, setDefaults] = React.useState<ImportDefaults>({});
	const [preview, setPreview] = React.useState<ImportPreview>();
	const [result, setResult] = React.useState<ImportResult>();
	const [busy, setBusy] = React.useState(false);

	const [history, setHistory] = React.useState<ImportBatch[]>([]);
	const [loadingHistory, setLoadingHistory] = React.useState(true);
	const [undoing, setUndoing] = React.useState<ImportBatch>();

	const fetchHistory = React.useCallback(
		() =>
			getImports().then((res) => {
				if (res.success) setHistory(res.data ?? []);
				setLoadingHistory(false);
			}),
		[],
	);

	React.useEffect(() => {
		fetchHistory();
	}, [fetchHistory]);

	const columns = React.useMemo(() => getImportColumns(setUndoing), []);

	function request(): ImportRequest | undefined {
		return file ? { file, kind, mapping, defaults } : undefined;
	}

	async function handleInspect() {
		if (!file) return;
		setBusy(true);
		const res = await inspectImport(file, kind);
		setBusy(false);
		if (!res.success || !res.data) return;
		setInspection(res.data);
		setMapping(res.data.suggested ?? {});
		setDefaults({});
		setStep("mapping");
	}

	async function handlePreview() {
		const body = request();
		if (!body) return;
		setBusy(true);
		const res = await previewImport(body);
		setBusy(false);
		if (!res.success || !res.data) return;
		setPreview(res.data);
		setStep("preview");
	}

	async function handleConfirm() {
		const body = request();
		if (!body) return;
		setBusy(true);
		const res = await createImport(body);
		setBusy(false);
		if (!res.success || !res.data) return;
		setResult(res.data);
		setStep("result");
		fetchHistory();
	}

	async function handleUndo() {
		if (!undoing) return;
		const { ID } = undoing;
		setUndoing(undefined);
		const res = await undoImport(ID);
		if (res.success) fetchHistory();
	}

	function restart() {
		setStep("file");
		setFile(null);
		setInspection(undefined);
		setPreview(undefined);
		setResult(undefined);
	}

	return (
		<main className="grid grid-cols-1 items-start gap-4">
			<PageHeader
				title={textGet("clinical.import.title")}
				description={textGet("clinical.import.description")}
				actions={
					<Button variant="outline" onClick={() => navigate("/clinical")}>
						<ArrowLeft className="mr-2 h-4 w-4" />
						<Text uuid="clinical.import.back_to_patients" />
					</Button>
				}
			/>

			<ol className="flex flex-wrap gap-x-6 gap-y-2 text-sm">
				{STEPS.map((item, index) => (
					<li
						key={item}
						aria-current={item === step ? "step" : undefined}
						className={
							item === step
								? "font-semibold text-primary"
								: "text-muted-foreground"
						}
					>
						{index + 1}. {stepLabels[item]}
					</li>
				))}
			</ol>

			{step === "file" && (
				<FileStep
					kind={kind}
					onKindChange={setKind}
					file={file}
					onFileChange={setFile}
					busy={busy}
					onContinue={handleInspect}
				/>
			)}
			{step === "mapping" && inspection && (
				<MappingStep
					kind={kind}
					inspection={inspection}
					mapping={mapping}
					onMappingChange={setMapping}
					defaults={defaults}
					onDefaultsChange={setDefaults}
					busy={busy}
					onBack={() => setStep("file")}
					onContinue={handlePreview}
				/>
			)}
			{step === "preview" && preview && (
				<PreviewStep
					kind={kind}
					preview={preview}
					busy={busy}
					onBack={() => setStep("mapping")}
					onConfirm={handleConfirm}
				/>
			)}
			{step === "result" && result && (
				<ResultStep result={result} onRestart={restart} />
			)}

			<section className="space-y-2">
				<h2 className="text-lg font-semibold">
					{textGet("clinical.import.history.title")}
				</h2>
				<DataTable
					columns={columns}
					data={history}
					loading={loadingHistory}
					emptyState={
						<p className="text-sm text-muted-foreground">
							{textGet("clinical.import.history.empty")}
						</p>
					}
				/>
			</section>

			<ConfirmActionDialog
				open={undoing !== undefined}
				onOpenChange={(open) => {
					if (!open) setUndoing(undefined);
				}}
				title={textGet("clinical.import.undo.title")}
				description={textGet("clinical.import.undo.description", {
					file: undoing?.file_name ?? "",
				})}
				onConfirm={handleUndo}
			/>
		</main>
	);
};

export default ImportDataPage;
