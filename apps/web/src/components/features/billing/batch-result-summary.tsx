import { useText } from "@pengi/shared";
import { Button } from "@pengi/ui";
import { AlertTriangle, CheckCircle2, X } from "lucide-react";
import type { BatchSummary } from "@/lib/billing/sri-documents";
import { cn } from "@/lib/utils";

export type { BatchSummary };

/**
 * Which documents of a batch action failed and why, one line each, so a
 * partial success never hides the documents left behind. Dismissible.
 */
export function BatchResultSummary({
	summary,
	labelFor,
	onDismiss,
}: {
	summary: BatchSummary | null;
	/** The document number of an id (falls back to #id). */
	labelFor: (id: number) => string | undefined;
	onDismiss: () => void;
}) {
	const { textGet } = useText();
	if (!summary) return null;
	const ok = summary.failures.length === 0;
	if (ok && !summary.doneTitle) return null;
	const Icon = ok ? CheckCircle2 : AlertTriangle;
	return (
		<div
			role={ok ? "status" : "alert"}
			className={cn(
				"flex items-start gap-3 rounded-xl border px-4 py-3 text-sm",
				ok
					? "border-primary/20 bg-primary/5"
					: "border-amber-500/30 bg-amber-500/10",
			)}
		>
			<Icon
				className={cn(
					"mt-0.5 size-5 shrink-0",
					ok ? "text-primary" : "text-amber-600 dark:text-amber-400",
				)}
			/>
			<div className="grid min-w-0 flex-1 gap-1">
				<p className="font-medium">{ok ? summary.doneTitle : summary.title}</p>
				<ul className="list-disc space-y-1 pl-4">
					{summary.failures.map((f) => (
						<li key={f.id}>
							<span className="font-medium tabular-nums">
								{labelFor(f.id) ?? `#${f.id}`}
							</span>
							<span className="text-muted-foreground">: {f.reason}</span>
						</li>
					))}
				</ul>
			</div>
			<Button
				type="button"
				size="icon-sm"
				variant="ghost"
				onClick={onDismiss}
				aria-label={textGet("common.close")}
			>
				<X className="size-4" />
			</Button>
		</div>
	);
}
