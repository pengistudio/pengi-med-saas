import {
	DndContext,
	type DragEndEvent,
	DragOverlay,
	PointerSensor,
	useDraggable,
	useDroppable,
	useSensor,
	useSensors,
} from "@dnd-kit/core";
import { useText } from "@pengi/shared";
import { Button } from "@pengi/ui";
import {
	ArrowLeft,
	ArrowRight,
	Check,
	HeartPulse,
	Monitor,
	RefreshCw,
} from "lucide-react";
import React from "react";
import { PageHeader } from "@/components/custom/page-header";
import { SegmentedProgress } from "@/components/custom/segmented-progress";
import { STATUS_COLORS } from "@/components/features/appointments/appointment-utils";
import { cn } from "@/lib/utils";
import { PILOT_NOW, type PilotAppointment } from "./fixtures";
import { usePilotLabels } from "./labels";
import {
	byLane,
	FLOW,
	fullName,
	laneOf,
	minutesLate,
	type PilotActions,
	type WaitingStatus,
} from "./model";

/**
 * Copy of the current screen (pages/clincal/waiting-room/waiting-room.tsx) on
 * fixtures. That file only exports the page, which calls the API, so the card
 * and lane markup is reproduced here: keep it equal to the original. The only
 * differences are the data, no permissions (everything shown) and container
 * widths instead of viewport ones, so it also works side by side.
 */
function AppointmentCard({
	appointment,
	actions,
	lifted = false,
}: {
	appointment: PilotAppointment;
	/** Absent in the drag overlay, like the original: no buttons. */
	actions?: PilotActions;
	lifted?: boolean;
}) {
	const { textGet } = useText();
	const labels = usePilotLabels();
	const lane = laneOf(appointment.status);
	const index = FLOW.indexOf(lane as WaitingStatus);
	const prevStatus = index > 0 ? FLOW[index - 1] : undefined;
	const nextStatus = FLOW[index + 1] as
		| Exclude<WaitingStatus, "scheduled">
		| undefined;
	const isDone = appointment.status === "completed";
	const canTriage = lane === "arrived" || lane === "in_consultation";
	const triageDone = !!appointment.vital_signs;
	const late = minutesLate(appointment, PILOT_NOW);

	return (
		<div
			className={cn(
				"space-y-3 rounded-xl border bg-card p-3",
				lifted ? "shadow-xl ring-1 ring-primary/30" : "shadow-xs",
			)}
		>
			<div className="flex gap-3">
				<div className="w-11 shrink-0 tabular-nums">
					<p
						className={cn(
							"text-sm font-semibold",
							isDone && "text-muted-foreground",
						)}
					>
						{appointment.start_time}
					</p>
					<p className="text-xs text-muted-foreground">
						{appointment.end_time}
					</p>
				</div>
				<div className="min-w-0 flex-1">
					<p
						className={cn(
							"truncate text-sm font-medium",
							isDone && "text-muted-foreground",
						)}
					>
						{fullName(appointment)}
					</p>
					<p className="truncate text-xs text-muted-foreground">
						{appointment.title}
					</p>
					{appointment.status === "confirmed" && (
						<p
							className={cn(
								"text-xs font-medium",
								STATUS_COLORS.confirmed.text,
							)}
						>
							{labels.confirmed}
						</p>
					)}
					{triageDone && (
						<p className="mt-0.5 flex items-center gap-1 text-xs text-muted-foreground">
							<Check className="size-3" />
							{textGet("waiting_room.vital_signs.done")}
						</p>
					)}
					{late > 0 && (
						<p className="mt-0.5 text-xs font-medium text-destructive">
							{textGet("waiting_room.card.late", { count: late })}
						</p>
					)}
				</div>
			</div>

			{actions && (
				<div className="flex flex-wrap items-center gap-1">
					{canTriage && (
						<Button
							variant="ghost"
							size="sm"
							className="text-muted-foreground"
							onClick={() => actions.vitals(appointment.ID)}
						>
							<HeartPulse />
							{labels.vitalsAction(triageDone)}
						</Button>
					)}
					<Button
						variant="ghost"
						size="sm"
						className="text-muted-foreground"
						onClick={() => actions.records(appointment.ID)}
					>
						{textGet("waiting_room.card.records")}
					</Button>
					<div className="ml-auto flex items-center gap-1">
						{prevStatus && (
							<Button
								variant="ghost"
								size="icon-sm"
								className="text-muted-foreground"
								aria-label={textGet("waiting_room.card.back")}
								title={textGet("waiting_room.card.back")}
								onClick={() => actions.move(appointment.ID, prevStatus)}
							>
								<ArrowLeft />
							</Button>
						)}
						{nextStatus && (
							<Button
								size="sm"
								onClick={() => actions.move(appointment.ID, nextStatus)}
							>
								{labels.advance[nextStatus]}
								<ArrowRight />
							</Button>
						)}
					</div>
				</div>
			)}
		</div>
	);
}

function DraggableCard(props: React.ComponentProps<typeof AppointmentCard>) {
	const { attributes, listeners, setNodeRef, isDragging } = useDraggable({
		id: props.appointment.ID,
		data: { appointment: props.appointment },
	});

	if (isDragging) {
		return (
			<div
				ref={setNodeRef}
				className="min-h-[108px] rounded-xl border-2 border-dashed border-primary/30 bg-primary/5"
			/>
		);
	}

	return (
		<div
			ref={setNodeRef}
			{...listeners}
			{...attributes}
			className="cursor-grab touch-none rounded-xl outline-none focus-visible:ring-2 focus-visible:ring-ring active:cursor-grabbing"
		>
			<AppointmentCard {...props} />
		</div>
	);
}

function Lane({
	status,
	count,
	children,
}: {
	status: WaitingStatus;
	count: number;
	children: React.ReactNode;
}) {
	const labels = usePilotLabels();
	const { setNodeRef, isOver } = useDroppable({ id: status });
	const title = labels.lane[status];

	return (
		<section
			ref={setNodeRef}
			aria-label={title}
			className={cn(
				"flex min-w-0 flex-col rounded-2xl bg-muted/50 ring-1 ring-transparent ring-inset transition-colors",
				isOver && "bg-primary/5 ring-primary/30",
			)}
		>
			<header className="flex items-center gap-2 px-4 pt-3.5 pb-2">
				<span
					className={cn("size-2 rounded-full", STATUS_COLORS[status].dot)}
				/>
				<h2 className="text-sm font-semibold">{title}</h2>
				<span className="text-sm text-muted-foreground tabular-nums">
					{count}
				</span>
			</header>
			<div className="flex flex-col gap-2 px-2.5 pb-3">
				{count === 0 ? (
					<p className="rounded-xl border border-dashed border-border px-4 py-5 text-center text-xs text-muted-foreground">
						{labels.empty[status]}
					</p>
				) : (
					children
				)}
			</div>
		</section>
	);
}

export function ColumnsVariant({
	appointments,
	actions,
}: {
	appointments: PilotAppointment[];
	actions: PilotActions;
}) {
	const { textGet, formatDate } = useText();
	const [dragged, setDragged] = React.useState<PilotAppointment | null>(null);
	const sensors = useSensors(
		useSensor(PointerSensor, { activationConstraint: { distance: 8 } }),
	);
	const lanes = byLane(appointments);
	const total = FLOW.reduce((sum, s) => sum + lanes[s].length, 0);

	const handleDragEnd = ({ active, over }: DragEndEvent) => {
		setDragged(null);
		if (!over) return;
		const appointment = active.data.current?.appointment as PilotAppointment;
		const target = over.id as WaitingStatus;
		if (appointment && laneOf(appointment.status) !== target) {
			actions.move(appointment.ID, target);
		}
	};

	return (
		<div className="@container space-y-5">
			<PageHeader
				title={textGet("waiting_room.title")}
				description={
					<span className="capitalize">{formatDate(PILOT_NOW, "full")}</span>
				}
				actions={
					<>
						<Button variant="outline" onClick={actions.display}>
							<Monitor />
							{textGet("waiting_room.tv.title")}
						</Button>
						<Button
							variant="outline"
							size="icon"
							onClick={actions.refresh}
							aria-label={textGet("waiting_room.refresh")}
							title={textGet("waiting_room.refresh")}
						>
							<RefreshCw />
						</Button>
					</>
				}
			/>

			<SegmentedProgress
				summary={textGet("waiting_room.summary", {
					done: lanes.completed.length,
					total,
				})}
				segments={FLOW.map((status) => ({
					key: status,
					count: lanes[status].length,
					className: STATUS_COLORS[status].dot,
				}))}
			/>

			<DndContext
				sensors={sensors}
				onDragStart={(e) =>
					setDragged(e.active.data.current?.appointment ?? null)
				}
				onDragEnd={handleDragEnd}
				onDragCancel={() => setDragged(null)}
			>
				<div className="grid grid-cols-1 items-start gap-3 @min-[620px]:grid-cols-2 @min-[960px]:grid-cols-4">
					{FLOW.map((status) => (
						<Lane key={status} status={status} count={lanes[status].length}>
							{lanes[status].map((a) => (
								<DraggableCard key={a.ID} appointment={a} actions={actions} />
							))}
						</Lane>
					))}
				</div>
				<DragOverlay dropAnimation={null}>
					{dragged && (
						<div className="rotate-1">
							<AppointmentCard appointment={dragged} lifted />
						</div>
					)}
				</DragOverlay>
			</DndContext>
		</div>
	);
}
