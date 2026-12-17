import {
	type BaseModel,
	createHttpService,
	type ServiceResponse,
} from "@pengi/shared";
import { apiWithTenant } from ".";

const importService = createHttpService(apiWithTenant);

/** Largest file the server accepts (5 MB). */
export const MAX_IMPORT_SIZE = 5 * 1024 * 1024;

export type ImportKind = "patients" | "records";

/** Field key -> column index of the file. */
export type ImportMapping = Record<string, number>;

export interface ImportDefaults {
	institution?: string;
	doctor_id?: number;
}

export interface ImportField {
	key: string;
	label_key: string;
	required: boolean;
}

export interface ImportInspection {
	headers: string[];
	sample: string[][];
	total_rows: number;
	suggested: ImportMapping;
	fields: ImportField[];
}

export interface ImportRow {
	row: number;
	status: "error" | "duplicate" | "warning";
	/** i18n keys. */
	messages: string[];
}

export interface ImportPreview {
	total: number;
	valid: number;
	duplicates: number;
	errors: number;
	rows: ImportRow[];
	/** `limit` -1 = unlimited. */
	plan: {
		limit: number;
		current: number;
		incoming: number;
		exceeded: boolean;
	};
}

export interface ImportBatch extends BaseModel {
	kind: ImportKind;
	file_name: string;
	user_id: number;
	user_name: string;
	imported: number;
	skipped: number;
	undone_at: string | null;
}

export interface ImportResult {
	batch: ImportBatch;
	rejected: ImportRow[];
}

export interface ImportRequest {
	file: File;
	kind: ImportKind;
	mapping: ImportMapping;
	defaults: ImportDefaults;
}

const fileForm = (file: File, kind: ImportKind) => {
	const formData = new FormData();
	formData.append("file", file);
	formData.append("kind", kind);
	return formData;
};

const requestForm = ({ file, kind, mapping, defaults }: ImportRequest) => {
	const formData = fileForm(file, kind);
	formData.append("mapping", JSON.stringify(mapping));
	formData.append("defaults", JSON.stringify(defaults));
	return formData;
};

export const downloadImportTemplate = async (
	kind: ImportKind,
): Promise<ServiceResponse<Blob>> =>
	importService.get<Blob>("/clinical/imports/template", {
		params: { kind },
		responseType: "blob",
		notifyError: true,
	});

export const inspectImport = async (
	file: File,
	kind: ImportKind,
): Promise<ServiceResponse<ImportInspection>> =>
	importService.postForm<ImportInspection>(
		"/clinical/imports/inspect",
		fileForm(file, kind),
		{ notifyError: true },
	);

export const previewImport = async (
	request: ImportRequest,
): Promise<ServiceResponse<ImportPreview>> =>
	importService.postForm<ImportPreview>(
		"/clinical/imports/preview",
		requestForm(request),
		{ notifyError: true },
	);

export const createImport = async (
	request: ImportRequest,
): Promise<ServiceResponse<ImportResult>> =>
	importService.postForm<ImportResult>(
		"/clinical/imports",
		requestForm(request),
		{ notifySuccess: true, notifyError: true },
	);

export const getImports = async (): Promise<ServiceResponse<ImportBatch[]>> =>
	importService.get<ImportBatch[]>("/clinical/imports", { notifyError: true });

export const undoImport = async (id: number): Promise<ServiceResponse<null>> =>
	importService.delete<null>(`/clinical/imports/${id}`, {
		notifySuccess: true,
		notifyError: true,
	});
