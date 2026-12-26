import type { DataTableColumnDef } from "@pengi/ui";
import { act, fireEvent, screen } from "@testing-library/react";
import * as React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { DataTable } from "@/components/custom/table/data-table";
import { renderWithProviders } from "@/test/test-wrapper";

type Row = { ID: number; name: string };

const cellRendered = vi.fn();
const columns: DataTableColumnDef<Row>[] = [
	{
		id: "select",
		cell: ({ row }) => (
			<button type="button" onClick={() => row.toggleSelected()}>
				select {row.original.ID}
			</button>
		),
	},
	{
		accessorKey: "name",
		header: "Name",
		cell: ({ row }) => {
			cellRendered();
			return row.original.name;
		},
	},
];
const data: Row[] = [
	{ ID: 1, name: "Ana" },
	{ ID: 2, name: "Berta" },
];

const onSearch = vi.fn();
let setSearchOutside: (value: string) => void;

// A screen that owns the search in effect, as the list pages do.
function Screen({ server = true }: { server?: boolean }) {
	const [search, setSearch] = React.useState("");
	setSearchOutside = setSearch;
	return (
		<DataTable
			columns={columns}
			data={data}
			searchValue={search}
			onSearchChange={(value) => {
				onSearch(value);
				setSearch(value);
			}}
			bulkActions={<span>bulk</span>}
			{...(server && { pageCount: 1, page: 1, onPageChange: () => {} })}
		/>
	);
}

const input = () => screen.getByRole<HTMLInputElement>("textbox");
const type = (value: string) =>
	fireEvent.change(input(), { target: { value } });
const wait = (ms: number) => act(() => vi.advanceTimersByTime(ms));

describe("DataTable search", () => {
	beforeEach(() => {
		vi.useFakeTimers();
		vi.clearAllMocks();
	});
	afterEach(() => vi.useRealTimers());

	it("does not render the rows while typing", () => {
		renderWithProviders(<Screen />);
		cellRendered.mockClear();
		for (const value of ["a", "an", "ana"]) type(value);
		expect(input()).toHaveValue("ana");
		expect(cellRendered).not.toHaveBeenCalled();
	});

	it("keeps what was typed while the search was being applied", () => {
		let apply = () => {};
		function SlowScreen() {
			const [search, setSearch] = React.useState("");
			return (
				<DataTable
					columns={columns}
					data={data}
					searchValue={search}
					onSearchChange={(value) => {
						onSearch(value);
						apply = () => setSearch(value);
					}}
				/>
			);
		}
		renderWithProviders(<SlowScreen />);
		type("an");
		wait(400);
		type("ana");
		act(() => apply());
		expect(input()).toHaveValue("ana");
		wait(400);
		expect(onSearch.mock.calls).toEqual([["an"], ["ana"]]);
	});

	it("follows a change made outside and drops the pending search", () => {
		renderWithProviders(<Screen />);
		type("ana");
		wait(400);
		type("anabel");
		act(() => setSearchOutside(""));
		expect(input()).toHaveValue("");
		wait(2000);
		expect(onSearch.mock.calls).toEqual([["ana"]]);

		// Also when it goes back to a text that was typed here before.
		act(() => setSearchOutside("ana"));
		expect(input()).toHaveValue("ana");
	});

	it("searches during IME composition", () => {
		renderWithProviders(<Screen />);
		fireEvent.compositionStart(input());
		type("ni");
		wait(400);
		expect(onSearch.mock.calls).toEqual([["ni"]]);
		type("niño");
		fireEvent.compositionEnd(input());
		expect(input()).toHaveValue("niño");
		wait(400);
		expect(onSearch.mock.calls).toEqual([["ni"], ["niño"]]);
	});

	it("keeps the text and its pending search under the bulk actions", () => {
		renderWithProviders(<Screen />);
		type("ana");
		fireEvent.click(screen.getByText("select 1"));
		expect(screen.getByText("bulk")).toBeInTheDocument();
		wait(400);
		expect(onSearch.mock.calls).toEqual([["ana"]]);
		fireEvent.click(screen.getByText("select 1"));
		expect(input()).toHaveValue("ana");
	});

	it("filters rows in memory after a shorter pause", () => {
		renderWithProviders(
			<DataTable columns={columns} data={data} searchKey="name" />,
		);
		type("ber");
		wait(150);
		expect(screen.queryByText("Ana")).not.toBeInTheDocument();
		expect(screen.getByText("Berta")).toBeInTheDocument();
		type("");
		wait(150);
		expect(screen.getByText("Ana")).toBeInTheDocument();
	});
});
