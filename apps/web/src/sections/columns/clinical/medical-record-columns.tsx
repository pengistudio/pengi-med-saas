import type { DataTableCellContext, DataTableColumnDef } from "@pengi/ui";
import {
	Button,
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuGroup,
	DropdownMenuItem,
	DropdownMenuLabel,
	DropdownMenuSeparator,
	DropdownMenuTrigger,
	Text,
	Tooltip,
	TooltipContent,
	TooltipProvider,
	TooltipTrigger,
} from "@pengi/ui";
import {
	Activity,
	BookOpen,
	CopyPlus,
	Download,
	Edit,
	Eye,
	FileSearch,
	MessageCircle,
	MoreVertical,
	Pill,
	Plus,
	Trash2,
} from "lucide-react";
import type { MedicalRecord } from "@/api/clinical-service";
import { FormattedDate } from "@/components/custom/formatted";
import { selectColumn } from "@/components/custom/table/select-column";
import { ImportedBadge } from "@/components/features/import/imported-badge";
import usePermission from "@/hooks/use-permission";
import { PERMISSIONS } from "@/lib/constants";

interface ActionCellProps {
	row: DataTableCellContext<MedicalRecord, unknown>["row"];
	onView?: (id: number) => void;
	onEdit?: (id: number) => void;
	onViewPrescription?: (record: MedicalRecord) => void;
	onEditPrescription?: (record: MedicalRecord) => void;
	onDownloadPrescription?: (record: MedicalRecord) => void;
	onSendWhatsApp?: (record: MedicalRecord) => void;
	onDelete?: (record: MedicalRecord) => void;
}

function ActionsCell({
	row,
	onView,
	onEdit,
	onViewPrescription,
	onEditPrescription,
	onDownloadPrescription,
	onSendWhatsApp,
	onDelete,
}: ActionCellProps) {
	const { checkPermission } = usePermission();
	const hasPrescription = !!row.original.prescription;

	return (
		<DropdownMenu>
			<DropdownMenuTrigger
				render={
					<Button variant="outline" size="icon" className="ml-auto">
						<MoreVertical className="h-4 w-4" />
						<span className="sr-only">
							<Text uuid="table.button.open_menu" />
						</span>
					</Button>
				}
			/>
			<DropdownMenuContent align="end" className="w-64">
				<DropdownMenuGroup>
					<DropdownMenuLabel>
						<Text uuid="table.actions" />
					</DropdownMenuLabel>
					{checkPermission([
						PERMISSIONS.MEDICAL_RECORD.PERMISSION_READ_MEDICAL_RECORD,
					]) && (
						<DropdownMenuItem onClick={() => onView?.(row.original.ID)}>
							<Eye className="w-4 h-4 mr-2" />
							<Text uuid="clinical.medical_record.view" />
						</DropdownMenuItem>
					)}
					{checkPermission([
						PERMISSIONS.MEDICAL_RECORD.PERMISSION_UPDATE_MEDICAL_RECORD,
					]) && (
						<DropdownMenuItem onClick={() => onEdit?.(row.original.ID)}>
							<Edit className="w-4 h-4 mr-2" />
							<Text uuid="clinical.medical_record.update" />
						</DropdownMenuItem>
					)}
				</DropdownMenuGroup>
				<DropdownMenuSeparator />
				<DropdownMenuGroup>
					<DropdownMenuLabel>
						<Text uuid="clinical.medical_record.prescription" />
					</DropdownMenuLabel>
					{hasPrescription ? (
						<>
							<DropdownMenuItem
								onClick={() => onViewPrescription?.(row.original)}
							>
								<FileSearch className="w-4 h-4 mr-2" />
								<Text uuid="clinical.medical_record.view_prescription" />
							</DropdownMenuItem>
							{checkPermission([
								PERMISSIONS.MEDICAL_RECORD.PERMISSION_UPDATE_MEDICAL_RECORD,
							]) && (
								<DropdownMenuItem
									onClick={() => onEditPrescription?.(row.original)}
								>
									<Pill className="w-4 h-4 mr-2" />
									<Text uuid="clinical.medical_record.edit_prescription" />
								</DropdownMenuItem>
							)}
							<DropdownMenuItem
								onClick={() => onDownloadPrescription?.(row.original)}
							>
								<Download className="w-4 h-4 mr-2" />
								<Text uuid="view.medical_record.prescription.download" />
							</DropdownMenuItem>
							<DropdownMenuItem onClick={() => onSendWhatsApp?.(row.original)}>
								<MessageCircle className="w-4 h-4 mr-2" />
								<Text uuid="view.medical_record.prescription.whatsapp" />
							</DropdownMenuItem>
						</>
					) : (
						checkPermission([
							PERMISSIONS.MEDICAL_RECORD.PERMISSION_UPDATE_MEDICAL_RECORD,
						]) && (
							<DropdownMenuItem
								onClick={() => onEditPrescription?.(row.original)}
							>
								<Plus className="w-4 h-4 mr-2" />
								<Text uuid="clinical.medical_record.create_prescription" />
							</DropdownMenuItem>
						)
					)}
				</DropdownMenuGroup>
				{checkPermission([
					PERMISSIONS.MEDICAL_RECORD.PERMISSION_DELETE_MEDICAL_RECORD,
				]) && (
					<>
						<DropdownMenuSeparator />
						<DropdownMenuItem
							variant="destructive"
							onClick={() => onDelete?.(row.original)}
						>
							<Trash2 className="w-4 h-4 mr-2" />
							<Text uuid="clinical.medical_record.delete" />
						</DropdownMenuItem>
					</>
				)}
			</DropdownMenuContent>
		</DropdownMenu>
	);
}

export const getMedicalRecordColumns = (
	onView?: (id: number) => void,
	onEdit?: (id: number) => void,
	onViewPrescription?: (record: MedicalRecord) => void,
	onEditPrescription?: (record: MedicalRecord) => void,
	onDownloadPrescription?: (record: MedicalRecord) => void,
	onSendWhatsApp?: (record: MedicalRecord) => void,
	onDelete?: (record: MedicalRecord) => void,
): DataTableColumnDef<MedicalRecord>[] => [
	selectColumn<MedicalRecord>(),
	{
		accessorFn: (row) => row.date,
		cell: ({ row }) => (
			<span className="inline-flex flex-wrap items-center gap-2">
				<FormattedDate value={row.original.date} />
				{row.original.import_id && <ImportedBadge />}
			</span>
		),
		id: "date",
		header: () => <Text uuid="clinical.medical_record.date" />,
		meta: { title: "table.column.date", phone: "title" },
		size: 150,
	},
	{
		accessorKey: "motive",
		header: () => <Text uuid="clinical.medical_record.motive" />,
		meta: { title: "table.column.motive", phone: "subtitle" },
		size: 200,
	},
	{
		accessorKey: "observation",
		header: () => <Text uuid="clinical.medical_record.observation" />,
		meta: { title: "table.column.observation" },
		size: 250,
		cell: ({ row }) => {
			const obs = row.original.observation;
			return obs ? (
				<span className="line-clamp-2 text-sm" title={obs}>
					{obs}
				</span>
			) : (
				<span className="text-muted-foreground">—</span>
			);
		},
	},
	{
		id: "vital_signs",
		header: () => <Text uuid="clinical.medical_record.vital_signs" />,
		meta: { title: "table.column.vital_signs" },
		size: 80,
		cell: ({ row }) => {
			return row.original.vital_signs ? (
				<Activity className="w-5 h-5 text-rose-500" />
			) : (
				<span className="text-muted-foreground">—</span>
			);
		},
	},
	{
		id: "diagnoses",
		header: () => <Text uuid="clinical.medical_record.diagnoses" />,
		meta: { title: "table.column.diagnoses" },
		size: 80,
		cell: ({ row }) => {
			const count = row.original.diagnoses?.length ?? 0;
			if (count > 0) {
				return (
					<span className="inline-flex items-center gap-1 text-blue-500">
						<BookOpen className="w-4 h-4" />
						<span className="text-xs font-medium">{count}</span>
					</span>
				);
			}
			const assessment = row.original.soap_record?.assessment?.trim();
			return assessment ? (
				<TooltipProvider>
					<Tooltip>
						<TooltipTrigger className="text-left">
							<span className="line-clamp-2 max-w-[220px] cursor-help text-xs text-muted-foreground">
								{assessment}
							</span>
						</TooltipTrigger>
						<TooltipContent side="top" className="max-w-sm whitespace-pre-wrap">
							{assessment}
						</TooltipContent>
					</Tooltip>
				</TooltipProvider>
			) : (
				<span className="text-muted-foreground">—</span>
			);
		},
	},
	{
		id: "prescription",
		header: () => <Text uuid="clinical.medical_record.prescription" />,
		meta: { title: "table.column.prescription" },
		size: 100,
		cell: ({ row }) => {
			return row.original.prescription ? (
				<CopyPlus className="w-5 h-5 text-primary" />
			) : (
				<span className="text-muted-foreground">—</span>
			);
		},
	},
	{
		id: "actions",
		cell: ({ row }) => (
			<ActionsCell
				row={row}
				onView={onView}
				onEdit={onEdit}
				onViewPrescription={onViewPrescription}
				onEditPrescription={onEditPrescription}
				onDownloadPrescription={onDownloadPrescription}
				onSendWhatsApp={onSendWhatsApp}
				onDelete={onDelete}
			/>
		),
		size: 50,
	},
];
