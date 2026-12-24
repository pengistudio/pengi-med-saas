import type { RowData } from "@tanstack/react-table";
import {
	ChevronLeft,
	ChevronRight,
	ChevronsLeft,
	ChevronsRight,
} from "lucide-react";
import { useUiText } from "../context/text-context";
import { Button } from "./button";
import type { DataTableInstance } from "./data-table-features";
import {
	Select,
	SelectContent,
	SelectItem,
	SelectTrigger,
	SelectValue,
} from "./select";

interface DataTablePaginationProps<TData extends RowData> {
	table: DataTableInstance<TData>;
	serverSide?: boolean;
}

export function DataTablePagination<TData extends RowData>({
	table,
	serverSide,
}: DataTablePaginationProps<TData>) {
	const { textGet } = useUiText();
	return (
		<div className="flex flex-wrap items-center justify-between gap-y-2 px-2">
			<div className="flex-auto text-sm text-muted-foreground">
				{table.getFilteredSelectedRowModel().rows.length}
				{textGet("table.pagination.of")}
				{table.getFilteredRowModel().rows.length}
				{textGet("table.pagination.rows_selected")}
			</div>
			<div className="flex flex-wrap items-center gap-x-6 gap-y-2 lg:gap-x-8">
				{!serverSide && (
					<div className="flex items-center space-x-2">
						<p className="text-sm font-medium">
							{textGet("table.pagination.rows_per_page")}
						</p>
						<Select
							value={`${table.state.pagination.pageSize}`}
							onValueChange={(value) => {
								table.setPageSize(Number(value));
							}}
						>
							<SelectTrigger className="h-8 w-[70px]">
								<SelectValue placeholder={table.state.pagination.pageSize} />
							</SelectTrigger>
							<SelectContent side="top">
								{[10, 20, 30, 40, 50].map((pageSize) => (
									<SelectItem key={pageSize} value={`${pageSize}`}>
										{pageSize}
									</SelectItem>
								))}
							</SelectContent>
						</Select>
					</div>
				)}
				<div className="flex w-[100px] items-center justify-center text-sm font-medium">
					{textGet("table.pagination.page")}
					{table.state.pagination.pageIndex + 1}
					{textGet("table.pagination.of")}
					{table.getPageCount()}
				</div>
				<div className="flex items-center space-x-2">
					<Button
						variant="outline"
						className="hidden h-8 w-8 p-0 lg:flex"
						onClick={() => table.setPageIndex(0)}
						disabled={!table.getCanPreviousPage()}
					>
						<span className="sr-only">
							{textGet("table.pagination.first_page")}
						</span>
						<ChevronsLeft className="h-4 w-4" />
					</Button>
					<Button
						variant="outline"
						className="h-8 w-8 p-0"
						onClick={() => table.previousPage()}
						disabled={!table.getCanPreviousPage()}
					>
						<span className="sr-only">
							{textGet("table.pagination.previous_page")}
						</span>
						<ChevronLeft className="h-4 w-4" />
					</Button>
					<Button
						variant="outline"
						className="h-8 w-8 p-0"
						onClick={() => table.nextPage()}
						disabled={!table.getCanNextPage()}
					>
						<span className="sr-only">
							{textGet("table.pagination.next_page")}
						</span>
						<ChevronRight className="h-4 w-4" />
					</Button>
					<Button
						variant="outline"
						className="hidden h-8 w-8 p-0 lg:flex"
						onClick={() => table.setPageIndex(table.getPageCount() - 1)}
						disabled={!table.getCanNextPage()}
					>
						<span className="sr-only">
							{textGet("table.pagination.last_page")}
						</span>
						<ChevronsRight className="h-4 w-4" />
					</Button>
				</div>
			</div>
		</div>
	);
}
