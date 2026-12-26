import { useText } from "@pengi/shared";
import {
	Button,
	cn,
	type DataTableColumnDef,
	DataTablePagination,
	type DataTableRow,
	DataTableViewOptions,
	dataTableFeatures,
	EmptyState,
	Skeleton,
	Table,
	TableBody,
	TableCell,
	TableHead,
	TableHeader,
	TableRow,
	useViewport,
} from "@pengi/ui";
import {
	type ColumnFiltersState,
	type ColumnVisibilityState,
	flexRender,
	type RowData,
	type RowSelectionState,
	type SortingState,
	useTable,
} from "@tanstack/react-table";
import * as React from "react";
import { useEffect } from "react";
import { useRowStore } from "@/store/row-store";
import { DataTablePhoneList } from "./data-table-phone-list";
import { DataTableSearch } from "./data-table-search";

// How long the user must pause before a search runs: longer when it costs a
// request than when it filters rows already in memory.
const SERVER_SEARCH_DELAY_MS = 400;
const LOCAL_SEARCH_DELAY_MS = 150;

interface DataTableProps<TData extends RowData> {
	columns: DataTableColumnDef<TData>[];
	data: TData[];
	loading?: boolean;
	searchKey?: string;
	searchPlaceholder?: string;
	// Search run by the parent. `onSearchChange` is already debounced: pass the
	// search in effect as `searchValue` and don't debounce again.
	searchValue?: string;
	onSearchChange?: (value: string) => void;
	// Server-side pagination
	pageCount?: number;
	page?: number;
	onPageChange?: (page: number) => void;
	// Extra content rendered between search and Vista button
	toolbarRight?: React.ReactNode;
	// Actions on the selected rows. They take the toolbar's place while at
	// least one row is selected, so they never sit idle above the table.
	bulkActions?: React.ReactNode;
	// Optional per-row className
	rowClassName?: (row: DataTableRow<TData>) => string;
	// Optional custom empty state (replaces default "no results" text)
	emptyState?: React.ReactNode;
}

export function DataTable<TData extends RowData>({
	columns,
	data,
	loading,
	searchKey,
	searchPlaceholder,
	searchValue,
	onSearchChange,
	pageCount,
	page,
	onPageChange,
	toolbarRight,
	bulkActions,
	rowClassName,
	emptyState,
}: DataTableProps<TData>) {
	const { textGet } = useText();
	const { isPhone } = useViewport();
	const [sorting, setSorting] = React.useState<SortingState>([]);
	const [columnFilters, setColumnFilters] = React.useState<ColumnFiltersState>(
		[],
	);
	const [columnVisibility, setColumnVisibility] =
		React.useState<ColumnVisibilityState>({});
	const [rowSelection, setRowSelection] = React.useState<RowSelectionState>({});
	const setRows = useRowStore((s) => s.setRows);

	const isServerPaginated =
		pageCount !== undefined && onPageChange !== undefined;

	const table = useTable({
		features: dataTableFeatures,
		data,
		columns,
		state: {
			sorting,
			columnFilters,
			columnVisibility,
			rowSelection,
			...(isServerPaginated && {
				pagination: { pageIndex: (page ?? 1) - 1, pageSize: 20 },
			}),
		},
		...(isServerPaginated && {
			manualPagination: true,
			pageCount,
			onPaginationChange: (updater) => {
				const prev = { pageIndex: (page ?? 1) - 1, pageSize: 20 };
				const next = typeof updater === "function" ? updater(prev) : updater;
				onPageChange(next.pageIndex + 1);
			},
		}),
		enableRowSelection: true,
		// Select by record ID, not row position: after a delete or a refetch
		// the selection must not jump to whichever rows took those positions.
		getRowId: (row, index) => {
			const id = (row as { ID?: number }).ID;
			return id === undefined ? String(index) : String(id);
		},
		onRowSelectionChange: setRowSelection,
		onSortingChange: setSorting,
		onColumnFiltersChange: setColumnFilters,
		onColumnVisibilityChange: setColumnVisibility,
	});

	// The row model is memoized: same array until the selection or the data
	// change. (The table object itself is new on every render in v9.)
	const selectedRows = table.getFilteredSelectedRowModel().rows;
	useEffect(() => {
		setRows(selectedRows as DataTableRow<RowData>[]);
	}, [selectedRows, setRows]);

	const selectedCount = selectedRows.length;
	const showBulkActions = bulkActions !== undefined && selectedCount > 0;

	const search = onSearchChange
		? {
				value: searchValue ?? "",
				onChange: onSearchChange,
				delay: isServerPaginated
					? SERVER_SEARCH_DELAY_MS
					: LOCAL_SEARCH_DELAY_MS,
			}
		: searchKey
			? {
					value: (table.getColumn(searchKey)?.getFilterValue() as string) ?? "",
					onChange: (value: string) =>
						table.getColumn(searchKey)?.setFilterValue(value),
					delay: LOCAL_SEARCH_DELAY_MS,
				}
			: null;

	return (
		<div className="space-y-4">
			<div
				className={cn(
					"flex flex-wrap items-center gap-2 py-4",
					// Same height as the search row, so the table doesn't jump.
					showBulkActions ? "min-h-[4.25rem]" : "justify-between",
				)}
			>
				{/* Hidden, not unmounted, under the bulk actions: it holds the text
				    being typed. */}
				{search && (
					<div
						className={cn(
							"flex w-full items-center sm:max-w-sm",
							showBulkActions && "hidden",
						)}
					>
						<DataTableSearch
							placeholder={
								searchPlaceholder || textGet("table.search.placeholder")
							}
							{...search}
						/>
					</div>
				)}
				{showBulkActions ? (
					<>
						<span className="text-sm font-medium">
							{textGet("table.selection.count", { count: selectedCount })}
						</span>
						<Button
							variant="ghost"
							size="sm"
							onClick={() => table.resetRowSelection()}
						>
							{textGet("table.selection.clear")}
						</Button>
						<div className="ml-auto flex flex-wrap items-center gap-2">
							{bulkActions}
						</div>
					</>
				) : (
					// On a phone the filters get their own line and scroll sideways.
					<div className="flex max-w-full items-center gap-2 overflow-x-auto max-sm:w-full sm:ml-auto">
						{toolbarRight}
						<DataTableViewOptions table={table} />
					</div>
				)}
			</div>

			{isPhone ? (
				<DataTablePhoneList
					table={table}
					loading={loading}
					rowClassName={rowClassName}
					emptyState={emptyState}
				/>
			) : (
				<div className="rounded-md border">
					<Table>
						<TableHeader>
							{table.getHeaderGroups().map((headerGroup) => (
								<TableRow key={headerGroup.id}>
									{headerGroup.headers.map((header) => {
										return (
											<TableHead key={header.id}>
												{header.isPlaceholder
													? null
													: flexRender(
															header.column.columnDef.header,
															header.getContext(),
														)}
											</TableHead>
										);
									})}
								</TableRow>
							))}
						</TableHeader>
						<TableBody>
							{loading ? (
								Array.from({ length: 6 }).map((_, i) => (
									<TableRow key={i}>
										{columns.map((_, j) => (
											<TableCell key={j}>
												<Skeleton className="h-4 w-full" />
											</TableCell>
										))}
									</TableRow>
								))
							) : table.getRowModel().rows?.length ? (
								table.getRowModel().rows.map((row, index) => (
									<TableRow
										key={row.id}
										data-state={row.getIsSelected() && "selected"}
										className={cn(
											"animate-in fade-in-0 slide-in-from-bottom-1 duration-(--motion-base) ease-out-soft [animation-fill-mode:backwards]",
											rowClassName?.(row),
										)}
										style={{ animationDelay: `${Math.min(index, 8) * 30}ms` }}
									>
										{row.getVisibleCells().map((cell) => (
											<TableCell key={cell.id}>
												{flexRender(
													cell.column.columnDef.cell,
													cell.getContext(),
												)}
											</TableCell>
										))}
									</TableRow>
								))
							) : (
								<TableRow>
									<TableCell colSpan={columns.length} className="text-center">
										{emptyState ?? (
											<EmptyState
												size="sm"
												illustration="no-results"
												title={textGet("table.no_results")}
											/>
										)}
									</TableCell>
								</TableRow>
							)}
						</TableBody>
					</Table>
				</div>
			)}
			<DataTablePagination table={table} serverSide={isServerPaginated} />
		</div>
	);
}
