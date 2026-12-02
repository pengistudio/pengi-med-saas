import { Button, Text } from "@pengi/ui";
import { History } from "lucide-react";

interface AssessmentSuggestionProps {
	/** Assessment written on the patient's previous visit. */
	previous?: string | null;
	/** What the field holds now. */
	current?: string | null;
	onUse: (text: string) => void;
}

/**
 * Offers the previous visit's assessment next to the field. Never fills it by
 * itself; hidden when there is nothing to offer or the field already equals it.
 */
export function AssessmentSuggestion({
	previous,
	current,
	onUse,
}: AssessmentSuggestionProps) {
	const text = previous?.trim();
	if (!text || current?.trim() === text) return null;

	return (
		<div className="mb-3 flex items-start justify-between gap-3 rounded-md border bg-muted/40 p-3">
			<div className="min-w-0 space-y-1">
				<p className="flex items-center gap-1.5 text-xs font-medium text-muted-foreground">
					<History className="h-3.5 w-3.5" />
					<Text uuid="form.create_medical_record.soap.assessment.suggestion" />
				</p>
				<p className="line-clamp-2 whitespace-pre-wrap text-sm text-muted-foreground">
					{text}
				</p>
			</div>
			<Button
				type="button"
				variant="outline"
				size="sm"
				className="shrink-0"
				onClick={() => onUse(text)}
			>
				<Text uuid="form.create_medical_record.soap.assessment.use_previous" />
			</Button>
		</div>
	);
}
