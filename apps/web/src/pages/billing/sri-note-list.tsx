import { useText } from "@pengi/shared";
import { Button, Text, ToggleGroup, ToggleGroupItem } from "@pengi/ui";
import { Play, Plus } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useNavigate } from "react-router";
import {
	processSriDocument,
	processSriDocumentsBatch,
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
import { useBillingReadiness } from "@/hooks/use-billing-readiness";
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
import {
	getSriNoteColumns,
	type SriNote,
	type SriNoteKind,
} from "@/sections/columns/billing/sri-note-columns";
import { rowsAs, useRowStore } from "@/store/row-store";

const PAGE_LIMIT = 20;

/**
 * The credit note or debit note list (one page, parametrized by kind): status
 * filter, search, polling while the SRI works on a note, per-row and batch
 * send with a summary of the notes that could not be sent.
 */
export function SriNoteListPage({ kind }: { kind: SriNoteKind }) {
	const [loading, setLoading] = useState(true);
	const [processing, setProcessing] = useState(false);
	const [notes, setNotes] = useState<SriNote[]>([]);
	const [page, setPage] = useState(1);
	const [totalPages, setTotalPages] = useState(1);
	const [search, setSearch] = useState("");
	const [searchInput, setSearchInput] = useState("");
	const [statusFilter, setStatusFilter] = useState("all");
	const [summary, setSummary] = useState<BatchSummary | null>(null);
	const { rows } = useRowStore();
	const navigate = useNavigate();
	const { checkPermission } = usePermission();
	const { textGet } = useText();
	const { readiness } = useBillingReadiness();
	const { canSend, block } = useSendBlock(readiness);
	const sendBlocked = block === "not_ready";
	const once = useSingleFlight();
	const labels = useMemo(() => kind.labels(textGet), [kind, textGet]);

	// Requests the page. Only the latest request applies: a slow answer for a
	// previous filter or page never overwrites the current one. The latest
	// answer clears the spinner, silent (polling) or not.
	const requestRef = useRef(0);
	const loadNotes = useCallback(
		(p: number, s: string, st: string) => {
			const request = ++requestRef.current;
			return kind
				.list({
					page: p,
					limit: PAGE_LIMIT,
					search: s,
					status: st === "all" ? undefined : st,
				})
				.then((res) => {
					if (request !== requestRef.current) return;
					if (res.success && res.data) {
						setNotes(res.data.items);
						setTotalPages(res.data.total_pages);
					}
					setLoading(false);
				});
		},
		[kind],
	);

	const fetchNotes = useCallback(
		(p: number, s: string, st: string, silent = false) => {
			if (!silent) setLoading(true);
			return loadNotes(p, s, st);
		},
		[loadNotes],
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
		loadNotes(page, search, statusFilter);
	}, [page, search, statusFilter, loadNotes]);

	// The SRI works asynchronously: poll while a note is in a transient status.
	const refreshSilently = useCallback(() => {
		fetchNotes(page, search, statusFilter, true);
	}, [fetchNotes, page, search, statusFilter]);
	useSriStatusPolling(notes, refreshSilently);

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
				const res = await processSriDocument(kind.path, id);
				if (res.success) fetchNotes(page, search, statusFilter, true);
			} finally {
				sendingRef.current.delete(id);
			}
		},
		[kind.path, page, search, statusFilter, fetchNotes],
	);

	const columns = useMemo(
		() =>
			getSriNoteColumns(kind, labels, {
				onSend: canSend ? handleSend : undefined,
				sendBlocked,
				onEmailed: () => fetchNotes(page, search, statusFilter, true),
			}),
		[
			kind,
			labels,
			canSend,
			handleSend,
			sendBlocked,
			fetchNotes,
			page,
			search,
			statusFilter,
		],
	);

	const labelFor = (id: number) => {
		const note = notes.find((n) => n.ID === id);
		return note ? documentNumber(note) : undefined;
	};

	return (
		<main className="grid grid-cols-1 items-start gap-4">
			<BillingDocumentsTabs />
			<PageHeader
				title={labels.title}
				description={labels.description}
				actions={
					checkPermission([PERMISSIONS.BILLING.PERMISSION_CREATE_BILLING]) && (
						<Button onClick={() => navigate(`/billing/${kind.path}/create`)}>
							<Plus className="mr-2 h-4 w-4" />
							{labels.createButton}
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
						canSend && (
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
								{labels.processSelected}
							</Button>
						)
					}
					searchPlaceholder={labels.searchPlaceholder}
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
					data={notes}
					loading={loading}
					pageCount={totalPages}
					page={page}
					onPageChange={setPage}
					rowClassName={(row) => sriStatusRowClass(row.original.status)}
				/>
			</div>
		</main>
	);

	// The batch route answers per note; the summary shows the outcome and lists
	// the notes left behind. None queued (other than already authorized): an
	// error, toasted by the service. One batch at a time, even on a double click.
	function handleProcessSelected() {
		return once(processSelected);
	}

	async function processSelected() {
		const ids = rowsAs<SriNote>(rows).map((row) => row.original.ID);
		setProcessing(true);
		try {
			const res = await processSriDocumentsBatch(kind.path, ids);
			if (res.success) {
				setSummary(summarizeBatch(res.data, textGet));
				fetchNotes(page, search, statusFilter);
			}
		} finally {
			setProcessing(false);
		}
	}
}
