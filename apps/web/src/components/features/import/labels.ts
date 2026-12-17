import { useText } from "@pengi/shared";
import type { ImportKind, ImportRow } from "@/api/import-service";

/** Literal keys, so the catalog test can check them. */
export function useImportLabels() {
	const { textGet } = useText();
	const kinds: Record<ImportKind, string> = {
		patients: textGet("clinical.import.kind.patients"),
		records: textGet("clinical.import.kind.records"),
	};
	const statuses: Record<ImportRow["status"], string> = {
		error: textGet("clinical.import.row.status.error"),
		duplicate: textGet("clinical.import.row.status.duplicate"),
		warning: textGet("clinical.import.row.status.warning"),
	};
	/** For keys that arrive from the API (field labels, row messages). */
	const translate = (key: string) => textGet(key);
	const detail = (row: ImportRow) => row.messages.map(translate).join(" · ");
	return { kinds, statuses, translate, detail };
}
