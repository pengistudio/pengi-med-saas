import type { DataTableColumnDef } from "@pengi/ui";
import { Badge, Button, Text } from "@pengi/ui";
import { Undo2 } from "lucide-react";
import type { ImportBatch } from "@/api/import-service";
import { FormattedDate } from "@/components/custom/formatted";

export const getImportColumns = (
	onUndo: (batch: ImportBatch) => void,
): DataTableColumnDef<ImportBatch>[] => [
	{
		id: "file_name",
		accessorKey: "file_name",
		header: () => <Text uuid="clinical.import.history.file" />,
		meta: { title: "clinical.import.history.file", phone: "title" },
		size: 220,
	},
	{
		id: "kind",
		accessorKey: "kind",
		header: () => <Text uuid="clinical.import.history.kind" />,
		meta: { title: "clinical.import.history.kind", phone: "subtitle" },
		cell: ({ row }) =>
			row.original.kind === "patients" ? (
				<Text uuid="clinical.import.kind.patients" />
			) : (
				<Text uuid="clinical.import.kind.records" />
			),
		size: 120,
	},
	{
		id: "date",
		accessorFn: (row) => row.CreatedAt,
		header: () => <Text uuid="clinical.import.history.date" />,
		meta: { title: "clinical.import.history.date" },
		cell: ({ row }) => (
			<FormattedDate value={row.original.CreatedAt} withTime />
		),
		size: 160,
	},
	{
		id: "user_name",
		accessorKey: "user_name",
		header: () => <Text uuid="clinical.import.history.user" />,
		meta: { title: "clinical.import.history.user" },
		size: 140,
	},
	{
		id: "imported",
		accessorKey: "imported",
		header: () => <Text uuid="clinical.import.history.imported" />,
		meta: { title: "clinical.import.history.imported" },
		size: 90,
	},
	{
		id: "skipped",
		accessorKey: "skipped",
		header: () => <Text uuid="clinical.import.history.skipped" />,
		meta: { title: "clinical.import.history.skipped" },
		size: 90,
	},
	{
		id: "actions",
		cell: ({ row }) =>
			row.original.undone_at ? (
				<Badge variant="outline">
					<Text uuid="clinical.import.history.undone" />
				</Badge>
			) : (
				<Button
					variant="outline"
					size="sm"
					className="ml-auto"
					onClick={() => onUndo(row.original)}
				>
					<Undo2 className="mr-2 h-4 w-4" />
					<Text uuid="clinical.import.history.undo" />
				</Button>
			),
		size: 120,
	},
];
