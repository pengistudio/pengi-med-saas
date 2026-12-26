import { useSortable } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { useState } from "react";

import { deleteTask } from "@/api/kanban-service";
import { useKanbanStore } from "@/store/kanban-store";
import type { Task } from "@/types/kanban-type";

import TaskCardContent from "./task-card-content";
import TaskDetailsPanel from "./task-details-panel";
import TaskFormDialog from "./task-form-dialog";

interface KanbanCardProps {
	task: Task;
	/**
	 * First hidden task of the lane, when the dragged card is shown in its place:
	 * dropping there means dropping on that task.
	 */
	standsInFor?: number;
}

export default function KanbanCard({ task, standsInFor }: KanbanCardProps) {
	const {
		attributes,
		listeners,
		setNodeRef,
		transform,
		transition,
		isDragging,
	} = useSortable({
		id: task.id,
		data: { standsInFor },
	});
	const { removeTask } = useKanbanStore();
	const [isEditOpen, setIsEditOpen] = useState(false);
	const [isDetailsOpen, setIsDetailsOpen] = useState(false);
	// Mounted on first open and kept after, so closing still animates.
	const [hasOpened, setHasOpened] = useState(false);
	if ((isDetailsOpen || isEditOpen) && !hasOpened) setHasOpened(true);

	const style = {
		transform: CSS.Transform.toString(transform),
		transition,
		opacity: isDragging ? 0.4 : 1,
	};

	const handleDelete = async () => {
		const res = await deleteTask(task.id);
		if (res.success) {
			removeTask(task.id);
		}
	};

	const handleEdit = () => {
		setIsEditOpen(true);
	};

	const handleCardClick = (_e: React.MouseEvent) => {
		// Don't open details if user is dragging
		if (isDragging) return;
		setIsDetailsOpen(true);
	};

	const handleKeyDown = (e: React.KeyboardEvent) => {
		// Open details on Enter or Space
		if (e.key === "Enter" || e.key === " ") {
			e.preventDefault();
			if (!isDragging) {
				setIsDetailsOpen(true);
			}
		}
	};

	if (isDragging) {
		return (
			<div
				ref={setNodeRef}
				style={style}
				className="min-h-[76px] w-full rounded-xl border-2 border-dashed border-primary/30 bg-primary/5"
			/>
		);
	}

	return (
		<>
			<button
				ref={setNodeRef}
				style={style}
				data-task-id={task.id}
				className="group w-full cursor-grab appearance-none rounded-xl text-left outline-none focus-visible:ring-2 focus-visible:ring-ring active:cursor-grabbing"
				{...attributes}
				{...listeners}
				onClick={handleCardClick}
				onKeyDown={handleKeyDown}
			>
				<TaskCardContent task={task} />
			</button>

			{hasOpened && (
				<>
					<TaskDetailsPanel
						open={isDetailsOpen}
						onOpenChange={setIsDetailsOpen}
						task={task}
						onEdit={handleEdit}
						onDelete={handleDelete}
					/>

					<TaskFormDialog
						open={isEditOpen}
						onOpenChange={setIsEditOpen}
						initialTask={task}
					/>
				</>
			)}
		</>
	);
}
