import { useText } from "@pengi/shared";
import type { DataTableCell, DataTableInstance, DataTableRow } from "@pengi/ui";
import { cn, EmptyState, Skeleton } from "@pengi/ui";
import type { RowData } from "@tanstack/react-table";
import { flexRender } from "@tanstack/react-table";
import type * as React from "react";

type Slot =
	| "select"
	| "actions"
	| "title"
	| "end"
	| "subtitle"
	| "status"
	| "detail"
	| "hidden";

type Slots<TData extends RowData> = Partial<
	Record<Slot, DataTableCell<TData, unknown>[]>
>;

const slotOf = <TData extends RowData>(
	cell: DataTableCell<TData, unknown>,
): Slot => {
	const { column } = cell;
	if (column.id === "select") return "select";
	if (column.id === "actions") return "actions";
	return column.columnDef.meta?.phone ?? "detail";
};

function slotsOf<TData extends RowData>(
	row: DataTableRow<TData>,
): Slots<TData> {
	const slots: Slots<TData> = {};
	for (const cell of row.getVisibleCells()) {
		const slot = slotOf(cell);
		slots[slot] = [...(slots[slot] ?? []), cell];
	}
	// Columns without phone placement still read: the first one leads the row.
	if (!slots.title && slots.detail?.length) {
		const [first, ...rest] = slots.detail;
		slots.title = [first];
		slots.detail = rest;
	}
	// A detail without a value is a "—" taking a line; leave it out.
	slots.detail = slots.detail?.filter((cell) => !isEmpty(cell));
	return slots;
}

const isEmpty = <TData extends RowData>(
	cell: DataTableCell<TData, unknown>,
) => {
	if (!cell.column.accessorFn) return false;
	const value = cell.getValue();
	return value === null || value === undefined || value === "";
};

const render = <TData extends RowData>(cell: DataTableCell<TData, unknown>) =>
	flexRender(cell.column.columnDef.cell, cell.getContext());

const renderAll = <TData extends RowData>(
	cells?: DataTableCell<TData, unknown>[],
	className?: string,
) =>
	cells?.map((cell) => (
		<span key={cell.id} className={className}>
			{render(cell)}
		</span>
	));

// Text cells shrink to the line and wrap. Without min-w-0 a long name keeps its
// full width and runs under the row's actions.
const TEXT_CELL = "min-w-0 wrap-break-word";

interface DataTablePhoneListProps<TData extends RowData> {
	table: DataTableInstance<TData>;
	loading?: boolean;
	rowClassName?: (row: DataTableRow<TData>) => string;
	emptyState?: React.ReactNode;
}

/**
 * The table reflowed for a phone: one entry per row, columns placed by their
 * `meta.phone` (title and end on the first line, subtitle and status on the
 * second, the rest as labelled details), selection and actions at the edges.
 */
export function DataTablePhoneList<TData extends RowData>({
	table,
	loading,
	rowClassName,
	emptyState,
}: DataTablePhoneListProps<TData>) {
	const { textGet } = useText();
	const rows = table.getRowModel().rows;
	const selectHeader = table
		.getHeaderGroups()[0]
		?.headers.find((header) => header.column.id === "select");

	return (
		<div className="rounded-md border">
			{selectHeader && rows.length > 0 && !loading && (
				<div className="flex items-center gap-3 border-b px-3 py-2.5 text-sm text-muted-foreground">
					{flexRender(
						selectHeader.column.columnDef.header,
						selectHeader.getContext(),
					)}
					<span>{textGet("table.select_all")}</span>
				</div>
			)}
			<ul className="divide-y">
				{loading ? (
					Array.from({ length: 6 }).map((_, i) => (
						<li key={i} className="space-y-2 px-3 py-3.5">
							<Skeleton className="h-4 w-2/3" />
							<Skeleton className="h-3 w-1/3" />
						</li>
					))
				) : rows.length ? (
					rows.map((row, index) => {
						const slots = slotsOf(row);
						return (
							<li
								key={row.id}
								data-state={row.getIsSelected() ? "selected" : undefined}
								className={cn(
									"flex flex-wrap gap-3 px-3 py-3 data-[state=selected]:bg-muted",
									"animate-in fade-in-0 slide-in-from-bottom-1 duration-(--motion-base) ease-out-soft [animation-fill-mode:backwards]",
									rowClassName?.(row),
								)}
								style={{ animationDelay: `${Math.min(index, 8) * 30}ms` }}
							>
								{slots.select && (
									<div className="flex h-5 shrink-0 items-center">
										{renderAll(slots.select)}
									</div>
								)}
								<div className="min-w-0 flex-[1_1_11rem] space-y-1">
									<div className="flex items-start justify-between gap-3">
										<div className="flex min-w-0 flex-wrap items-center gap-x-2 text-sm font-medium">
											{renderAll(slots.title, TEXT_CELL)}
										</div>
										{slots.end && (
											<div className="flex shrink-0 items-center gap-2 text-sm">
												{renderAll(slots.end)}
											</div>
										)}
									</div>
									{(slots.subtitle || slots.status) && (
										<div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1 text-sm text-muted-foreground">
											<div className="flex min-w-0 flex-wrap items-center gap-x-2">
												{renderAll(slots.subtitle, TEXT_CELL)}
											</div>
											{slots.status && (
												<div className="flex shrink-0 items-center gap-2">
													{renderAll(slots.status)}
												</div>
											)}
										</div>
									)}
									{slots.detail && slots.detail.length > 0 && (
										<div className="flex flex-wrap gap-x-4 gap-y-1 pt-0.5 text-xs">
											{slots.detail.map((cell) => {
												const label = cell.column.columnDef.meta?.title;
												return (
													<span key={cell.id} className="flex min-w-0 gap-1.5">
														{label && (
															<span className="shrink-0 text-muted-foreground">
																{textGet(label)}
															</span>
														)}
														<span className="min-w-0">{render(cell)}</span>
													</span>
												);
											})}
										</div>
									)}
								</div>
								{slots.actions && (
									<div className="-my-1 -mr-1 ml-auto flex max-w-full items-start [&_div]:flex-wrap [&_div]:justify-end">
										{renderAll(slots.actions)}
									</div>
								)}
							</li>
						);
					})
				) : (
					<li className="flex items-center justify-center px-3 text-center text-sm">
						{emptyState ?? (
							<EmptyState
								size="sm"
								illustration="no-results"
								title={textGet("table.no_results")}
							/>
						)}
					</li>
				)}
			</ul>
		</div>
	);
}
