import { UiTextProvider } from "@pengi/ui";
import {
	act,
	fireEvent,
	render,
	screen,
	waitFor,
	within,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import KanbanPage from "@/pages/kanban/kanban-page";
import { LANE_PAGE_SIZE } from "@/sections/kanban/kanban-column";
import { TASK_STATUSES } from "@/sections/kanban/status-config";
import { useKanbanStore } from "@/store/kanban-store";
import type { Task, TaskStatus } from "@/types/kanban-type";

const api = vi.hoisted(() => ({
	getTasks: vi.fn(),
	createTask: vi.fn(),
	updateTask: vi.fn(),
	moveTask: vi.fn(),
	deleteTask: vi.fn(),
}));
vi.mock("@/api/kanban-service", () => api);

vi.mock("@pengi/shared", async (importOriginal) => ({
	...(await importOriginal<typeof import("@pengi/shared")>()),
	useText: () => ({
		textGet: (key: string, values?: Record<string, unknown>) =>
			values ? `${key} ${Object.values(values).join("/")}` : key,
		formatDate: (date: string) => date,
	}),
}));

const FIRST_ID: Record<TaskStatus, number> = {
	todo: 1001,
	in_progress: 2001,
	done: 3001,
};

/** `count` tasks whose position isn't their index, as after moves and archiving. */
const lane = (status: TaskStatus, count: number): Task[] =>
	Array.from({ length: count }, (_, i) => ({
		id: FIRST_ID[status] + i,
		tenant_id: 1,
		title: `${status} ${i + 1}`,
		description: "",
		status,
		position: (i + 1) * 3,
		created_at: "2026-01-01",
		updated_at: "2026-01-01",
	}));

const board = (todo: number, in_progress: number, done: number) => ({
	success: true,
	data: {
		todo: lane("todo", todo),
		in_progress: lane("in_progress", in_progress),
		done: lane("done", done),
	},
});

const laneOf = (status: TaskStatus) =>
	screen.getByRole("region", { name: `tasks.column.${status}` });
const cardsIn = (status: TaskStatus) =>
	[...laneOf(status).querySelectorAll<HTMLElement>("[data-task-id]")].map((c) =>
		Number(c.dataset.taskId),
	);
const card = (id: number) => {
	const found = document.querySelector<HTMLElement>(`[data-task-id="${id}"]`);
	if (!found) throw new Error(`card ${id} is not shown`);
	return found;
};
const moreButton = (status: TaskStatus) =>
	within(laneOf(status)).queryByRole("button", { name: /show_more/ });

/** Reaches the end of the shown cards, as scrolling does. */
let observers: { target?: Element; fire: () => void }[] = [];
const scrollToEnd = (status: TaskStatus) =>
	act(() => {
		const button = moreButton(status);
		for (const o of [...observers]) if (o.target === button) o.fire();
	});

const renderBoard = async (todo: number, in_progress: number, done: number) => {
	api.getTasks.mockResolvedValue(board(todo, in_progress, done));
	render(
		<UiTextProvider value={{ textGet: (key) => key }}>
			<KanbanPage />
		</UiTextProvider>,
	);
	await screen.findByRole("region", { name: "tasks.column.todo" });
};

// jsdom has no layout: lanes sit side by side and cards are 80px apart.
const LANE_WIDTH = 300;
const CARD_STEP = 80;
const LANE_HEIGHT = 800;
const rect = (x: number, y: number, width: number, height: number) =>
	new DOMRect(x, y, width, height);
function layout(this: Element) {
	const section = this.closest("section");
	if (!section) {
		// The drag overlay is placed with the style of its wrapper.
		const style = this.closest<HTMLElement>('[style*="top"]')?.style;
		return rect(
			Number.parseFloat(style?.left ?? "") || 0,
			Number.parseFloat(style?.top ?? "") || 0,
			280,
			70,
		);
	}
	const x = [...document.querySelectorAll("section")].indexOf(section);
	const scroller = section.querySelector(".custom-scrollbar");
	const index = scroller ? [...scroller.children].indexOf(this) : -1;
	return index < 0
		? rect(x * LANE_WIDTH, 0, 280, LANE_HEIGHT)
		: rect(x * LANE_WIDTH, index * CARD_STEP, 280, 70);
}

const tick = () => act(() => new Promise((r) => setTimeout(r, 20)));
const pickUp = async (id: number) => {
	const box = card(id).getBoundingClientRect();
	const from = { clientX: box.x + 10, clientY: box.y + 10 };
	fireEvent.mouseDown(card(id), { ...from, button: 0 });
	fireEvent.mouseMove(document, { ...from, clientY: from.clientY + 10 });
	await tick();
};
/** Drags over the `index`-th place of a lane (0 is the first card). */
const dragTo = async (status: TaskStatus, index: number) => {
	const to = {
		clientX: TASK_STATUSES.indexOf(status) * LANE_WIDTH + 10,
		clientY: index * CARD_STEP + 10,
	};
	for (let i = 0; i < 3; i++) {
		fireEvent.mouseMove(document, to);
		await tick();
	}
};
const drop = async () => {
	fireEvent.mouseUp(document);
	await tick();
};

describe("KanbanPage", () => {
	beforeEach(() => {
		for (const fn of Object.values(api)) fn.mockReset();
		useKanbanStore.setState({ tasks: [], activeTask: undefined });
		observers = [];
		vi.stubGlobal(
			"IntersectionObserver",
			class {
				self: (typeof observers)[number];
				constructor(callback: (entries: unknown[]) => void) {
					this.self = { fire: () => callback([{ isIntersecting: true }]) };
					observers.push(this.self);
				}
				observe(target: Element) {
					this.self.target = target;
				}
				disconnect() {
					observers = observers.filter((o) => o !== this.self);
				}
			},
		);
		vi.spyOn(Element.prototype, "getBoundingClientRect").mockImplementation(
			layout,
		);
	});

	afterEach(() => {
		vi.unstubAllGlobals();
		vi.restoreAllMocks();
	});

	describe("showing part of a lane", () => {
		it("renders the first cards and counts every task", async () => {
			await renderBoard(100, 5, 0);

			expect(cardsIn("todo")).toHaveLength(LANE_PAGE_SIZE);
			expect(within(laneOf("todo")).getByText("100")).toBeInTheDocument();
			expect(moreButton("todo")).toHaveTextContent("30/100");
			expect(cardsIn("in_progress")).toHaveLength(5);
			expect(moreButton("in_progress")).toBeNull();
			expect(
				within(laneOf("done")).getByText("tasks.lane.empty.done"),
			).toBeInTheDocument();
			expect(screen.getByText("tasks.board.summary 0/105")).toBeInTheDocument();
		});

		it("adds cards on scroll, only in that lane, until all are shown", async () => {
			await renderBoard(70, 70, 0);

			scrollToEnd("todo");
			expect(cardsIn("todo")).toHaveLength(60);
			scrollToEnd("todo");
			expect(cardsIn("todo")).toHaveLength(70);
			expect(moreButton("todo")).toBeNull();
			expect(cardsIn("in_progress")).toHaveLength(LANE_PAGE_SIZE);
		});

		it("moves the focus to the first new card when the button is pressed", async () => {
			await renderBoard(70, 0, 0);

			for (const firstNew of [1031, 1061]) {
				const button = moreButton("todo") as HTMLElement;
				act(() => button.focus());
				fireEvent.click(button);
				expect(card(firstNew)).toHaveFocus();
			}
			expect(moreButton("todo")).toBeNull();
		});

		it("doesn't load by itself while the button has the focus", async () => {
			await renderBoard(70, 0, 0);
			const button = moreButton("todo") as HTMLElement;

			act(() => button.focus());
			expect(observers).toHaveLength(0);
			act(() => button.blur());
			scrollToEnd("todo");
			expect(cardsIn("todo")).toHaveLength(60);
		});

		it("shows every card when the browser's search opens", async () => {
			await renderBoard(100, 70, 0);

			fireEvent.keyDown(document.body, { key: "f" });
			expect(cardsIn("todo")).toHaveLength(LANE_PAGE_SIZE);

			// true: nothing called preventDefault, so the search still opens.
			expect(
				fireEvent.keyDown(document.body, { key: "f", ctrlKey: true }),
			).toBe(true);
			expect(cardsIn("todo")).toHaveLength(100);
			expect(cardsIn("in_progress")).toHaveLength(70);
			expect(moreButton("todo")).toBeNull();
		});
	});

	describe("creating, editing and deleting", () => {
		it("counts a task created past the shown cards and shows it at the end", async () => {
			await renderBoard(40, 0, 0);
			api.createTask.mockResolvedValue({
				success: true,
				data: { ...lane("todo", 1)[0], id: 9000, title: "New", position: 121 },
			});

			fireEvent.click(
				within(laneOf("todo")).getByRole("button", {
					name: "tasks.column.add_task",
				}),
			);
			fireEvent.change(
				await screen.findByPlaceholderText("tasks.task.title.placeholder"),
				{ target: { value: "New" } },
			);
			fireEvent.click(screen.getByRole("button", { name: "common.save" }));

			await waitFor(() =>
				expect(moreButton("todo")).toHaveTextContent("30/41"),
			);
			expect(cardsIn("todo")).not.toContain(9000);
			scrollToEnd("todo");
			expect(cardsIn("todo").at(-1)).toBe(9000);
		});

		it("mounts the dialogs on first open and edits from the details", async () => {
			await renderBoard(40, 0, 0);
			scrollToEnd("todo");
			const updated = { ...lane("todo", 35)[34], title: "Renamed" };
			api.updateTask.mockResolvedValue({ success: true, data: updated });

			expect(screen.queryByRole("dialog")).toBeNull();
			fireEvent.click(card(1035));
			fireEvent.click(
				within(await screen.findByRole("dialog")).getByRole("button", {
					name: "common.edit",
				}),
			);
			const title = await screen.findByDisplayValue("todo 35");
			fireEvent.change(title, { target: { value: "Renamed" } });
			fireEvent.click(screen.getByRole("button", { name: "common.save" }));

			await waitFor(() => expect(card(1035)).toHaveTextContent("Renamed"));
			expect(api.updateTask).toHaveBeenCalledWith(
				1035,
				expect.objectContaining({ title: "Renamed" }),
			);
			await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
		});

		it("fills the place of a deleted card with the next hidden one", async () => {
			await renderBoard(31, 0, 0);
			api.deleteTask.mockResolvedValue({ success: true });

			fireEvent.click(card(1001));
			fireEvent.click(
				await screen.findByRole("button", { name: "common.delete" }),
			);

			await waitFor(() => expect(cardsIn("todo")).not.toContain(1001));
			expect(api.deleteTask).toHaveBeenCalledWith(1001);
			expect(cardsIn("todo")).toHaveLength(LANE_PAGE_SIZE);
			expect(cardsIn("todo").at(-1)).toBe(1031);
			expect(moreButton("todo")).toBeNull();
		});
	});

	describe("dragging", () => {
		beforeEach(() => api.moveTask.mockResolvedValue({ success: true }));

		it("drops on the last shown card and on one loaded during the drag", async () => {
			await renderBoard(100, 0, 0);
			await pickUp(1002);
			await dragTo("todo", 29);
			scrollToEnd("todo");
			await drop();
			expect(api.moveTask).toHaveBeenLastCalledWith(1002, {
				status: "todo",
				position: 90,
			});

			await pickUp(1002);
			await dragTo("todo", 44);
			await drop();
			expect(api.moveTask).toHaveBeenLastCalledWith(1002, {
				status: "todo",
				position: 135,
			});
		});

		it("moves a card into a partly shown lane without unmounting others", async () => {
			// From a later lane the card joins at the end, past the shown cards.
			await renderBoard(100, 0, 100);
			await pickUp(3003);
			await dragTo("todo", 5);

			expect(within(laneOf("todo")).getByText("101")).toBeInTheDocument();
			expect(cardsIn("todo")).toEqual(
				lane("todo", LANE_PAGE_SIZE).map((t) => t.id),
			);
			await drop();
			expect(api.moveTask).toHaveBeenCalledWith(3003, {
				status: "todo",
				position: 18,
			});
		});

		it("targets the first hidden card when dropped below the last shown one", async () => {
			await renderBoard(100, 0, 100);
			await pickUp(3003);
			await dragTo("todo", 30);
			await drop();
			expect(api.moveTask).toHaveBeenCalledWith(3003, {
				status: "todo",
				position: 93,
			});
		});

		it("drops into an empty lane", async () => {
			await renderBoard(100, 0, 0);
			await pickUp(1004);
			// Halfway down, the closest target is the lane itself.
			await dragTo("in_progress", 4);
			await drop();
			expect(api.moveTask).toHaveBeenCalledWith(1004, {
				status: "in_progress",
				position: 1,
			});
		});

		it("keeps the dropped card in view until the move is saved", async () => {
			await renderBoard(100, 0, 100);
			let save: (v: unknown) => void = () => {};
			api.moveTask.mockReturnValue(
				new Promise((resolve) => {
					save = resolve;
				}),
			);
			await pickUp(3003);
			await dragTo("todo", 5);
			await drop();
			expect(cardsIn("todo")).toContain(3003);

			await act(async () => save({ success: true }));
			expect(api.getTasks).toHaveBeenCalledTimes(2);
			expect(cardsIn("todo")).toHaveLength(LANE_PAGE_SIZE);
		});

		it("puts the card back when the move fails", async () => {
			await renderBoard(100, 0, 100);
			api.moveTask.mockResolvedValue({ success: false });
			await pickUp(3003);
			await dragTo("todo", 5);
			await drop();

			expect(api.getTasks).toHaveBeenCalledTimes(1);
			expect(within(laneOf("todo")).getByText("100")).toBeInTheDocument();
			expect(cardsIn("todo")).not.toContain(3003);
			expect(cardsIn("done").slice(0, 4)).toEqual([3001, 3002, 3003, 3004]);
		});
	});
});
