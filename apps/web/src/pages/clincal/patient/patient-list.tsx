import { useText } from "@pengi/shared";
import {
	AlertDialog,
	AlertDialogAction,
	AlertDialogCancel,
	AlertDialogContent,
	AlertDialogDescription,
	AlertDialogFooter,
	AlertDialogHeader,
	AlertDialogTitle,
	AlertDialogTrigger,
	Button,
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuItem,
	DropdownMenuTrigger,
	Select,
	SelectContent,
	SelectItem,
	SelectTrigger,
	SelectValue,
	Text,
} from "@pengi/ui";
import {
	ArrowUpDown,
	BellOff,
	BellRing,
	MessageCircle,
	Plus,
	Stethoscope,
	Trash,
	Upload,
} from "lucide-react";
import React from "react";
import { useNavigate } from "react-router";
import {
	deleteMultiplePatients,
	getAllPatientsWithLastFollowUp,
	type Patient,
	type PatientSortBy,
	type PatientSortOrder,
	setPatientsWhatsAppOptIn,
} from "@/api/clinical-service";
import { PageHeader } from "@/components/custom/page-header";
import { DataTable } from "@/components/custom/table/data-table";
import { RegisterDoctorNotice } from "@/components/features/doctors/doctor-notices";
import { ConfirmActionDialog } from "@/components/features/exam-orders/confirm-action-dialog";
import usePermission from "@/hooks/use-permission";
import { PERMISSIONS, ZERO } from "@/lib/constants";
import { usePatientColumns } from "@/sections/columns/clinical/patient-columns";
import { useClinicalListStore } from "@/store/clinical-list-store";
import { rowsAs, useRowStore } from "@/store/row-store";

const PAGE_LIMIT = 20;

type SortValue =
	| "created_at_desc"
	| "created_at_asc"
	| "last_name_asc"
	| "last_name_desc";

function parseSortValue(v: SortValue): {
	sort_by: PatientSortBy;
	sort_order: PatientSortOrder;
} {
	if (v.startsWith("last_name")) {
		return {
			sort_by: "last_name",
			sort_order: v.endsWith("asc") ? "asc" : "desc",
		};
	}
	const [sort_by, sort_order] = v.split("_") as [
		PatientSortBy,
		PatientSortOrder,
	];
	return { sort_by, sort_order };
}

const Clinical = () => {
	const [loading, setLoading] = React.useState(true);
	const [patients, setPatients] = React.useState<Patient[]>([]);
	const [totalPages, setTotalPages] = React.useState(1);
	const [_, setTotal] = React.useState(0);
	// In the store, so going back to the list finds it as it was left.
	const {
		patientSortValue: sortValue,
		setPatientSortValue: setSortValue,
		patientSearch: search,
		setPatientSearch: setSearch,
		patientPage: page,
		setPatientPage: setPage,
	} = useClinicalListStore();
	const [searchInput, setSearchInput] = React.useState(search);

	const { rows } = useRowStore();
	// The consent change waiting for confirmation: true = mark, false = clear.
	const [optInAction, setOptInAction] = React.useState<boolean | null>(null);
	const navigate = useNavigate();
	const { checkPermission } = usePermission();
	const canConsult = checkPermission([
		PERMISSIONS.MEDICAL_RECORD.PERMISSION_CREATE_MEDICAL_RECORD,
	]);
	const patientColumns = usePatientColumns();
	const { textGet } = useText();

	const sortLabels: Record<SortValue, string> = {
		created_at_desc: textGet("clinical.patient.sort.recent"),
		created_at_asc: textGet("clinical.patient.sort.oldest"),
		last_name_asc: textGet("clinical.patient.sort.last_name_asc"),
		last_name_desc: textGet("clinical.patient.sort.last_name_desc"),
	};

	const fetchPatients = React.useCallback(
		(p: number, s: string, sv: SortValue) => {
			const { sort_by, sort_order } = parseSortValue(sv);
			return getAllPatientsWithLastFollowUp({
				page: p,
				limit: PAGE_LIMIT,
				search: s,
				sort_by,
				sort_order,
			}).then((res) => {
				if (res.success && res.data) {
					setPatients(res.data.items);
					setTotal(res.data.total);
					setTotalPages(res.data.total_pages);
					// The remembered page may no longer exist: go to the last one.
					if (p > 1 && p > res.data.total_pages)
						setPage(Math.max(1, res.data.total_pages));
				}
				setLoading(false);
			});
		},
		[setPage],
	);

	// Show the spinner as soon as the query changes (adjust state during render).
	const [prevQuery, setPrevQuery] = React.useState({ page, search, sortValue });
	if (
		prevQuery.page !== page ||
		prevQuery.search !== search ||
		prevQuery.sortValue !== sortValue
	) {
		setPrevQuery({ page, search, sortValue });
		setLoading(true);
	}

	const listVersion = useClinicalListStore((s) => s.patientListVersion);
	React.useEffect(() => {
		fetchPatients(page, search, sortValue);
	}, [page, search, sortValue, fetchPatients, listVersion]);

	// Debounce search input
	React.useEffect(() => {
		// Nothing typed (e.g. on return to the list): keep the remembered page.
		if (searchInput === search) return;
		const timer = setTimeout(() => {
			setPage(1);
			setSearch(searchInput);
		}, 400);
		return () => clearTimeout(timer);
	}, [searchInput, search, setPage, setSearch]);

	const sortSelect = (
		<div className="flex items-center gap-1.5">
			<ArrowUpDown className="h-4 w-4 text-muted-foreground shrink-0" />
			<Select
				value={sortValue}
				onValueChange={(v) => {
					setPage(1);
					setSortValue(v as SortValue);
				}}
			>
				<SelectTrigger className="w-48">
					<SelectValue>{sortLabels[sortValue]}</SelectValue>
				</SelectTrigger>
				<SelectContent>
					<SelectItem value="created_at_desc">
						{sortLabels.created_at_desc}
					</SelectItem>
					<SelectItem value="created_at_asc">
						{sortLabels.created_at_asc}
					</SelectItem>
					<SelectItem value="last_name_asc">
						{sortLabels.last_name_asc}
					</SelectItem>
					<SelectItem value="last_name_desc">
						{sortLabels.last_name_desc}
					</SelectItem>
				</SelectContent>
			</Select>
		</div>
	);

	return (
		<main className="grid grid-cols-1 items-start gap-4">
			<PageHeader
				title={textGet("dashboard.clinical.patients")}
				description={textGet("clinical.patient.page.description")}
				actions={
					<div className="flex flex-wrap gap-2">
						{checkPermission([
							PERMISSIONS.MEDICAL_RECORD.PERMISSION_IMPORT_PATIENT_DATA,
						]) && (
							<Button
								variant="outline"
								onClick={() => navigate("/clinical/import")}
							>
								<Upload className="mr-2 h-4 w-4" />
								<Text uuid="clinical.import.button" />
							</Button>
						)}
						{checkPermission([
							PERMISSIONS.MEDICAL_RECORD.PERMISSION_CREATE_PATIENT,
						]) && (
							<Button
								// The doctor's main action is the consultation; registering
								// a patient steps back when both are offered.
								variant={canConsult ? "outline" : "default"}
								onClick={handleCreate}
							>
								<Plus className="mr-2 h-4 w-4" />
								<Text uuid="clinical.patient.create" />
							</Button>
						)}
						{canConsult && (
							// Without a patient the page asks for one first.
							<Button
								onClick={() => navigate("/clinical/medical-records/create")}
							>
								<Stethoscope className="mr-2 h-4 w-4" />
								<Text uuid="clinical.medical_record.new_consultation" />
							</Button>
						)}
					</div>
				}
			/>
			<RegisterDoctorNotice />
			<div>
				<DataTable
					bulkActions={
						<>
							{checkPermission([
								PERMISSIONS.MEDICAL_RECORD.PERMISSION_UPDATE_PATIENT,
							]) && (
								<DropdownMenu>
									<DropdownMenuTrigger
										render={
											<Button variant="outline" disabled={rows.length === ZERO}>
												<MessageCircle className="mr-2 h-4 w-4" />
												<Text uuid="clinical.patient.whatsapp_opt_in.bulk.menu" />
											</Button>
										}
									/>
									<DropdownMenuContent align="end">
										<DropdownMenuItem onClick={() => setOptInAction(true)}>
											<BellRing className="h-4 w-4" />
											<Text uuid="clinical.patient.whatsapp_opt_in.bulk.set" />
										</DropdownMenuItem>
										<DropdownMenuItem onClick={() => setOptInAction(false)}>
											<BellOff className="h-4 w-4" />
											<Text uuid="clinical.patient.whatsapp_opt_in.bulk.clear" />
										</DropdownMenuItem>
									</DropdownMenuContent>
								</DropdownMenu>
							)}
							<AlertDialog>
								{checkPermission([
									PERMISSIONS.MEDICAL_RECORD.PERMISSION_DELETE_PATIENT,
								]) && (
									<AlertDialogTrigger
										render={
											<Button
												variant="outline"
												disabled={rows.length === ZERO}
												className="md:ml-auto"
											>
												<Trash className="mr-2 h-4 w-4" />
												<Text uuid="table.button.delete.all.selected" />
											</Button>
										}
									/>
								)}
								<AlertDialogContent>
									<AlertDialogHeader>
										<AlertDialogTitle>
											<Text uuid="dialog.title.absolutely.sure" />
										</AlertDialogTitle>
										<AlertDialogDescription>
											<Text uuid="dialog.description.user.delete" />
										</AlertDialogDescription>
									</AlertDialogHeader>
									<AlertDialogFooter>
										<AlertDialogCancel>
											<Text uuid="form.cancel" />
										</AlertDialogCancel>
										<AlertDialogAction onClick={handleDelete}>
											<Text uuid="form.continue" />
										</AlertDialogAction>
									</AlertDialogFooter>
								</AlertDialogContent>
							</AlertDialog>
						</>
					}
					columns={patientColumns}
					data={patients}
					loading={loading}
					searchPlaceholder={textGet("clinical.patient.search.placeholder")}
					searchValue={searchInput}
					onSearchChange={setSearchInput}
					pageCount={totalPages}
					page={page}
					onPageChange={setPage}
					toolbarRight={sortSelect}
					rowClassName={(row) => {
						const p = row.original as Patient;
						return p.critical
							? "border-l-2 border-l-destructive bg-destructive/5"
							: "";
					}}
				/>
			</div>
			<ConfirmActionDialog
				open={optInAction !== null}
				onOpenChange={(open) => {
					if (!open) setOptInAction(null);
				}}
				title={
					<Text
						uuid={
							optInAction === false
								? "clinical.patient.whatsapp_opt_in.bulk.clear.title"
								: "clinical.patient.whatsapp_opt_in.bulk.set.title"
						}
					/>
				}
				description={
					<Text
						uuid={
							optInAction === false
								? "clinical.patient.whatsapp_opt_in.bulk.clear.description"
								: "clinical.patient.whatsapp_opt_in.bulk.set.description"
						}
						values={{ count: rows.length }}
					/>
				}
				onConfirm={handleWhatsAppOptIn}
			/>
		</main>
	);

	async function handleWhatsAppOptIn() {
		if (optInAction === null) return;
		const optIn = optInAction;
		setOptInAction(null);
		const ids = rowsAs<Patient>(rows).map((row) => row.original.ID);
		const res = await setPatientsWhatsAppOptIn(ids, optIn);
		if (res.success) fetchPatients(page, search, sortValue);
	}

	async function handleDelete() {
		const parsedRows = rowsAs<Patient>(rows);
		const res = await deleteMultiplePatients(
			parsedRows.map((row) => row.original.ID),
		);
		if (res.success && res.data) {
			setPatients(res.data.items ?? []);
			setTotal(res.data.total ?? 0);
			setTotalPages(res.data.total_pages ?? 1);
		}
	}

	function handleCreate() {
		navigate("/clinical/create");
	}
};

export default Clinical;
