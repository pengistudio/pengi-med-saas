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
	Text,
	ToggleGroup,
	ToggleGroupItem,
} from "@pengi/ui";
import { Play, Plus, Trash } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useNavigate, useSearchParams } from "react-router";
import {
	deleteInvoice,
	getAllInvoices,
	type Invoice,
	processInvoiceSRI,
	processMultipleInvoicesSRI,
} from "@/api/billing-service";
import { PageHeader } from "@/components/custom/page-header";
import { DataTable } from "@/components/custom/table/data-table";
import {
	BatchResultSummary,
	type BatchSummary,
} from "@/components/features/billing/batch-result-summary";
import { BillingDocumentsTabs } from "@/components/features/billing/billing-documents-tabs";
import { useSendBlock } from "@/components/features/billing/save-and-send-actions";
import { SriReadinessBanner } from "@/components/features/billing/sri-readiness-banner";
import {
	type ChargeTarget,
	PaymentDialog,
} from "@/components/features/cash/payment-dialog";
import { useBillingReadiness } from "@/hooks/use-billing-readiness";
import { useEnabledFeatures } from "@/hooks/use-enabled-features";
import usePermission from "@/hooks/use-permission";
import { useSingleFlight } from "@/hooks/use-single-flight";
import { useSriStatusPolling } from "@/hooks/use-sri-status-polling";
import {
	documentNumber,
	sriStatusRowClass,
	STATUS_FILTERS,
	summarizeBatch,
} from "@/lib/billing/sri-documents";
import { PERMISSIONS, ZERO } from "@/lib/constants";
import { getInvoiceColumns } from "@/sections/columns/billing/invoice-columns";
import { rowsAs, useRowStore } from "@/store/row-store";

const PAGE_LIMIT = 20;

const InvoiceListPage = () => {
	const [loading, setLoading] = useState(true);
	const [processing, setProcessing] = useState(false);
	const [invoiceList, setInvoiceList] = useState<Invoice[]>([]);
	const [page, setPage] = useState(1);
	const [totalPages, setTotalPages] = useState(1);
	const [search, setSearch] = useState("");
	const [searchInput, setSearchInput] = useState("");
	const [searchParams] = useSearchParams();
	// ?status= preselects a filter (the dashboard links to failed invoices).
	const [statusFilter, setStatusFilter] = useState(() => {
		const initial = searchParams.get("status");
		return STATUS_FILTERS.some((f) => f.value === initial)
			? (initial as string)
			: "all";
	});
	const [summary, setSummary] = useState<BatchSummary | null>(null);
	const { rows } = useRowStore();
	const navigate = useNavigate();
	const { checkPermission } = usePermission();
	const { textGet } = useText();
	const cashEnabled = useEnabledFeatures().cash !== false;
	const canCharge =
		cashEnabled &&
		checkPermission([PERMISSIONS.CASH.PERMISSION_CREATE_PAYMENT]);
	const canCreate = checkPermission([
		PERMISSIONS.BILLING.PERMISSION_CREATE_BILLING,
	]);
	const canDelete = checkPermission([
		PERMISSIONS.BILLING.PERMISSION_DELETE_BILLING,
	]);
	const [charging, setCharging] = useState<ChargeTarget | null>(null);
	const { readiness } = useBillingReadiness();
	const { canSend, block } = useSendBlock(readiness);
	const sendBlocked = block === "not_ready";
	// One batch action (send or delete) at a time, even on a double click.
	const once = useSingleFlight();

	const selected = rowsAs<Invoice>(rows).map((row) => row.original);
	// Only drafts can be deleted (anything sent is corrected with a credit note).
	const onlyDraftsSelected =
		selected.length > 0 && selected.every((inv) => inv.status === "draft");

	// Requests the page. Only the latest request applies: a slow answer for a
	// previous filter or page never overwrites the current one. The latest
	// answer clears the spinner, silent (polling) or not.
	const requestRef = useRef(0);
	const loadInvoices = useCallback((p: number, s: string, st: string) => {
		const request = ++requestRef.current;
		return getAllInvoices({
			page: p,
			limit: PAGE_LIMIT,
			search: s,
			status: st === "all" ? undefined : st,
		}).then((res) => {
			if (request !== requestRef.current) return;
			if (res.success && res.data) {
				setInvoiceList(res.data.items);
				setTotalPages(res.data.total_pages);
			}
			setLoading(false);
		});
	}, []);

	const fetchInvoices = useCallback(
		(p: number, s: string, st: string, silent = false) => {
			if (!silent) setLoading(true);
			return loadInvoices(p, s, st);
		},
		[loadInvoices],
	);

	// Show the spinner as soon as the query changes (adjust state during render).
	const [prevQuery, setPrevQuery] = useState({ page, search, statusFilter });
	if (
		prevQuery.page !== page ||
		prevQuery.search !== search ||
		prevQuery.statusFilter !== statusFilter
	) {
		setPrevQuery({ page, search, statusFilter });
		setLoading(true);
	}

	useEffect(() => {
		loadInvoices(page, search, statusFilter);
	}, [page, search, statusFilter, loadInvoices]);

	// Invoice processing is async (RabbitMQ worker): poll while any row is in a
	// transient status so the table reflects progress without a manual reload.
	const refreshSilently = useCallback(() => {
		fetchInvoices(page, search, statusFilter, true);
	}, [fetchInvoices, page, search, statusFilter]);
	useSriStatusPolling(invoiceList, refreshSilently);

	// Debounce search
	useEffect(() => {
		const timer = setTimeout(() => {
			setPage(1);
			setSearch(searchInput);
		}, 400);
		return () => clearTimeout(timer);
	}, [searchInput]);

	// Ids being sent from their row: a second click on the same row is dropped.
	const sendingRef = useRef(new Set<number>());
	const handleSend = useCallback(
		async (id: number) => {
			if (sendingRef.current.has(id)) return;
			sendingRef.current.add(id);
			try {
				const res = await processInvoiceSRI(id);
				if (res.success) {
					fetchInvoices(page, search, statusFilter, true);
				}
			} finally {
				sendingRef.current.delete(id);
			}
		},
		[page, search, statusFilter, fetchInvoices],
	);

	const columns = useMemo(
		() =>
			getInvoiceColumns({
				onSend: canSend ? handleSend : undefined,
				sendBlocked,
				cash: cashEnabled
					? {
							onCharge: canCharge
								? (invoice: Invoice) =>
										setCharging({
											id: invoice.ID,
											number: documentNumber(invoice),
										})
								: undefined,
						}
					: undefined,
				// The form reads the invoice from the navigation state; the
				// query keeps the link meaningful on reload.
				onCreditNote: canCreate
					? (invoice: Invoice) =>
							navigate(
								`/billing/credit-notes/create?invoice_id=${invoice.ID}&q=${invoice.sequential}`,
								{ state: { invoice } },
							)
					: undefined,
				onEmailed: () => fetchInvoices(page, search, statusFilter, true),
			}),
		[
			canSend,
			handleSend,
			sendBlocked,
			cashEnabled,
			canCharge,
			canCreate,
			navigate,
			fetchInvoices,
			page,
			search,
			statusFilter,
		],
	);

	const labelFor = (id: number) => {
		const invoice = invoiceList.find((inv) => inv.ID === id);
		return invoice ? documentNumber(invoice) : undefined;
	};

	return (
		<main className="grid grid-cols-1 items-start gap-4">
			<BillingDocumentsTabs />
			<PageHeader
				title={textGet("dashboard.billing.invoices")}
				description={textGet("billing.invoice.page.description")}
				actions={
					canCreate && (
						<Button onClick={() => navigate("/billing/create")}>
							<Plus className="mr-2 h-4 w-4" />
							<Text uuid="billing.invoice.create.button" />
						</Button>
					)
				}
			/>
			{canSend && <SriReadinessBanner readiness={readiness} />}
			<BatchResultSummary
				summary={summary}
				labelFor={labelFor}
				onDismiss={() => setSummary(null)}
			/>
			<div>
				<DataTable
					bulkActions={
						<>
							{canSend && (
								<Button
									variant="secondary"
									disabled={rows.length === ZERO || processing || sendBlocked}
									title={
										sendBlocked
											? textGet("billing.send.blocked.not_ready")
											: undefined
									}
									onClick={handleProcessSelected}
								>
									<Play className="mr-2 h-4 w-4" />
									<Text uuid="billing.invoice.process.selected" />
								</Button>
							)}

							<AlertDialog>
								{canDelete && (
									<AlertDialogTrigger
										render={
											<Button
												variant="outline"
												disabled={!onlyDraftsSelected}
												title={
													rows.length > 0 && !onlyDraftsSelected
														? textGet("billing.invoice.delete.only_drafts")
														: undefined
												}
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
											<Text uuid="billing.invoice.delete.description" />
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
					searchPlaceholder={textGet("billing.invoice.search.placeholder")}
					searchValue={searchInput}
					onSearchChange={setSearchInput}
					toolbarRight={
						<ToggleGroup
							value={[statusFilter]}
							onValueChange={(value) => {
								setStatusFilter(value[0] ?? "all");
								setPage(1);
							}}
						>
							{STATUS_FILTERS.map((filter) => (
								<ToggleGroupItem key={filter.value} value={filter.value}>
									<Text uuid={filter.labelKey} />
								</ToggleGroupItem>
							))}
						</ToggleGroup>
					}
					columns={columns}
					data={invoiceList}
					loading={loading}
					pageCount={totalPages}
					page={page}
					onPageChange={setPage}
					rowClassName={(row) => sriStatusRowClass(row.original.status)}
				/>
			</div>
			<PaymentDialog
				invoice={charging}
				onOpenChange={(open) => !open && setCharging(null)}
				onPaid={() => fetchInvoices(page, search, statusFilter, true)}
			/>
		</main>
	);

	// Deletes every selected draft, without stopping at the first refusal, and
	// lists the ones the API kept (sent, or with payments) with its reason.
	function handleDelete() {
		return once(deleteSelected);
	}

	async function deleteSelected() {
		const failures: BatchSummary["failures"] = [];
		let done = 0;
		for (const invoice of selected) {
			const res = await deleteInvoice(invoice.ID, {
				notifySuccess: false,
				notifyError: false,
			});
			if (res.success) done++;
			else failures.push({ id: invoice.ID, reason: res.message });
		}
		setSummary({
			title: textGet("billing.invoice.delete.batch.summary", {
				done,
				failed: failures.length,
			}),
			doneTitle: textGet("billing.invoice.delete.batch.done", { done }),
			done,
			failures,
		});
		fetchInvoices(page, search, statusFilter);
	}

	// The batch route answers per invoice: the summary shows the outcome and
	// lists the ones it did not queue (all already authorized: a notice, not an
	// error). None queued for other causes: an error the service toasts.
	function handleProcessSelected() {
		return once(processSelected);
	}

	async function processSelected() {
		const ids = selected.map((invoice) => invoice.ID);
		setProcessing(true);
		try {
			const res = await processMultipleInvoicesSRI(ids);
			if (res.success) {
				setSummary(summarizeBatch(res.data, textGet));
				fetchInvoices(page, search, statusFilter);
			}
		} finally {
			setProcessing(false);
		}
	}
};

export default InvoiceListPage;
