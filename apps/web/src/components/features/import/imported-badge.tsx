import { Badge, Text } from "@pengi/ui";

/** Marks data that came from a file instead of being entered in the app. */
export function ImportedBadge() {
	return (
		<Badge variant="secondary">
			<Text uuid="clinical.import.badge" />
		</Badge>
	);
}
