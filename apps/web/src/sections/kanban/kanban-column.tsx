import { useDroppable } from "@dnd-kit/core";
import {
	SortableContext,
	verticalListSortingStrategy,
} from "@dnd-kit/sortable";
import { useText } from "@pengi/shared";
import { Button } from "@pengi/ui";
import { ChevronDown, Plus } from "lucide-react";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { cn } from "@/lib/utils";
import type { Task, TaskStatus } from "@/types/kanban-type";

import KanbanCard from "./kanban-card";
import { taskStatusConfig } from "./status-config";

/** Cards a lane shows at first, and adds each time more are needed. */
export const LANE_PAGE_SIZE = 30;
/** Load ahead, so neither scrolling nor a drag reaches the end of the shown cards. */
const LOAD_AHEAD = "600px 0px";

interface KanbanColumnProps {
	status: TaskStatus;
	/** Every task of the lane; only the first ones are rendered. */
	tasks: Task[];
	/** Cards that stay mounted wherever they are in the lane (being dragged or saved). */
	pinnedIds?: (number | undefined)[];
	/** The dragged task currently sits in this lane. */
	isDropTarget?: boolean;
	onAddTask?: () => void;
}

export default function KanbanColumn({
	status,
	tasks,
	pinnedIds = [],
	isDropTarget = false,
	onAddTask,
}: KanbanColumnProps) {
	const { textGet } = useText();
	const { setNodeRef } = useDroppable({ id: status });
	const config = taskStatusConfig[status];
	const title = textGet(config.label);

	const [limit, setLimit] = useState(LANE_PAGE_SIZE);
	const [isMoreFocused, setIsMoreFocused] = useState(false);
	const scrollerRef = useRef<HTMLDivElement>(null);
	const moreRef = useRef<HTMLButtonElement>(null);
	const focusTaskId = useRef<number>(undefined);

	// Pinned cards don't use up the limit: one entering the lane mid-drag must
	// not unmount another.
	const isPinned = (task: Task) => pinnedIds.includes(task.id);
	const unpinned = tasks.filter((task) => !isPinned(task));
	const firstHidden = unpinned.at(limit);
	const end = firstHidden ? tasks.indexOf(firstHidden) : tasks.length;
	const shown = tasks.filter((task, index) => index < end || isPinned(task));

	const handleShowMoreClick = () => {
		focusTaskId.current = firstHidden?.id;
		setIsMoreFocused(false);
		setLimit((current) => current + LANE_PAGE_SIZE);
	};

	// The button moves down (or goes away) when pressed: continue at the first
	// new card instead of losing the reader's place.
	useLayoutEffect(() => {
		if (focusTaskId.current === undefined) return;
		scrollerRef.current
			?.querySelector<HTMLElement>(`[data-task-id="${focusTaskId.current}"]`)
			?.focus();
		focusTaskId.current = undefined;
	}, [limit]);

	// Re-observes after every page, because the observer only reports changes.
	// Paused while the button has focus, so it doesn't move away from the reader.
	const hasMore = firstHidden !== undefined;
	useEffect(() => {
		if (!hasMore || isMoreFocused || !moreRef.current) return;
		const observer = new IntersectionObserver(
			(entries) => {
				if (entries.some((entry) => entry.isIntersecting))
					setLimit((current) => current + LANE_PAGE_SIZE);
			},
			{ root: scrollerRef.current, rootMargin: LOAD_AHEAD },
		);
		observer.observe(moreRef.current);
		return () => observer.disconnect();
	}, [hasMore, isMoreFocused, limit]);

	// The browser only finds text that is on the page: show the whole lane before
	// its search opens. The shortcut itself is left alone.
	useEffect(() => {
		if (!hasMore) return;
		const handleKeyDown = (event: KeyboardEvent) => {
			const isFind =
				event.key === "F3" ||
				((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "f");
			if (isFind) setLimit(Number.POSITIVE_INFINITY);
		};
		window.addEventListener("keydown", handleKeyDown);
		return () => window.removeEventListener("keydown", handleKeyDown);
	}, [hasMore]);

	return (
		<section
			ref={setNodeRef}
			aria-label={title}
			className={cn(
				"flex max-h-full min-h-0 flex-col rounded-2xl bg-muted/50 ring-1 ring-transparent ring-inset transition-colors",
				isDropTarget && "bg-primary/5 ring-primary/30",
			)}
		>
			<header className="flex items-center gap-2 px-4 pt-3.5 pb-2">
				<span className={cn("size-2 rounded-full", config.dot)} />
				<h2 className="text-sm font-semibold">{title}</h2>
				<span className="text-sm text-muted-foreground tabular-nums">
					{tasks.length}
				</span>
			</header>

			<SortableContext
				items={shown.map((t) => t.id)}
				strategy={verticalListSortingStrategy}
			>
				<div
					ref={scrollerRef}
					className="custom-scrollbar flex min-h-0 flex-1 flex-col gap-2 overflow-y-auto px-2.5 pb-3"
				>
					{shown.map((task, index) => (
						<KanbanCard
							key={task.id}
							task={task}
							standsInFor={index >= end ? firstHidden?.id : undefined}
						/>
					))}

					{hasMore && (
						<Button
							ref={moreRef}
							variant="ghost"
							size="sm"
							onClick={handleShowMoreClick}
							onFocus={() => setIsMoreFocused(true)}
							onBlur={() => setIsMoreFocused(false)}
							className="justify-start text-muted-foreground"
						>
							<ChevronDown />
							{textGet("tasks.column.show_more", {
								shown: shown.length,
								total: tasks.length,
							})}
						</Button>
					)}

					{tasks.length === 0 && (
						<p className="rounded-xl border border-dashed border-border px-4 py-5 text-center text-xs text-muted-foreground">
							{textGet(config.empty)}
						</p>
					)}

					{onAddTask && (
						<Button
							variant="ghost"
							size="sm"
							onClick={onAddTask}
							className="justify-start text-muted-foreground"
						>
							<Plus />
							{textGet("tasks.column.add_task")}
						</Button>
					)}
				</div>
			</SortableContext>
		</section>
	);
}
