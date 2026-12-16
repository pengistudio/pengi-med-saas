import { Field, FieldLabel } from "@pengi/ui";

/** A labelled value laid out like a form input, for amounts the API derives. */
export function ReadOnlyValue({
	label,
	value,
}: {
	label: string;
	value: string;
}) {
	return (
		<Field className="flex h-full flex-col justify-end">
			<FieldLabel className="mb-2">{label}</FieldLabel>
			<div className="flex h-9 items-center rounded-md border bg-muted/30 px-3 text-sm font-medium">
				{value}
			</div>
		</Field>
	);
}
