import { useText } from "@pengi/shared";
import {
	Button,
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuGroup,
	DropdownMenuItem,
	DropdownMenuLabel,
	DropdownMenuSeparator,
	DropdownMenuTrigger,
} from "@pengi/ui";
import { Check, ChevronDown, Ellipsis, Monitor, RefreshCw } from "lucide-react";
import React from "react";
import { cn } from "@/lib/utils";
import { PILOT_NOW, type PilotAppointment, type PilotDoctor } from "./fixtures";
import { usePilotLabels } from "./labels";
import {
	byLane,
	FLOW,
	fullName,
	laneOf,
	minutesLate,
	nextFor,
	type PilotActions,
	type WaitingStatus,
} from "./model";
import { T } from "./texts";

/** Sections that take the focus when the button that was pressed goes away. */
type FocusTarget = "next" | WaitingStatus;

const LONG_TITLE = 30;

/** Longer names get smaller, never cut: relative to the ring's own width. */
function nameSize(name: string) {
	const longestWord = Math.max(...name.split(" ").map((w) => w.length));
	if (name.length <= 18 && longestWord <= 9) return "text-[12.5cqw]";
	if (name.length <= 30 && longestWord <= 12) return "text-[9.5cqw]";
	return "text-[7cqw]";
}

/**
 * The brand ring (manual, "El aro"): open 60 degrees at the bottom, an eighth
 * of its hole thick, always around a person. Static on purpose: it is not a
 * progress chart nor a loader. Only the name inside comes in.
 */
function NextRing({
	appointment,
	headingRef,
}: {
	appointment: PilotAppointment;
	headingRef: React.Ref<HTMLHeadingElement>;
}) {
	const name = fullName(appointment);
	return (
		<div className="@container relative mx-auto aspect-[430/405] w-full max-w-[300px] @min-[900px]/ring:max-w-[400px]">
			<svg
				data-testid="next-ring"
				aria-hidden="true"
				viewBox="0 0 430 405"
				className="absolute inset-0 size-full text-plumaje"
			>
				<path
					d="M118.3 382.6 A193.5 193.5 0 1 1 311.8 382.6"
					fill="none"
					stroke="currentColor"
					strokeWidth="43"
					strokeLinecap="round"
				/>
			</svg>
			<div
				key={appointment.ID}
				className="absolute top-[14%] left-[14%] flex h-[78%] w-[72%] flex-col items-center justify-center text-center duration-(--motion-slow) ease-out-soft motion-safe:animate-in motion-safe:fade-in-0 motion-safe:slide-in-from-bottom-4"
			>
				<p className="text-base text-muted-foreground">{T.next}</p>
				<h2
					ref={headingRef}
					tabIndex={-1}
					className={cn(
						nameSize(name),
						"max-w-full rounded-md font-extrabold leading-[1.05] text-balance outline-none focus-visible:ring-2 focus-visible:ring-ring",
					)}
				>
					{name}
				</h2>
				<p className="mt-2 line-clamp-2 max-w-[85%] text-base leading-tight text-muted-foreground tabular-nums">
					{appointment.start_time}, {appointment.title}
				</p>
			</div>
		</div>
	);
}

/** Everything the current card offers that isn't the main action. */
function MoreActions({
	appointment,
	actions,
	onMove,
}: {
	appointment: PilotAppointment;
	actions: PilotActions;
	onMove: (a: PilotAppointment, status: WaitingStatus) => void;
}) {
	const { textGet } = useText();
	const labels = usePilotLabels();
	const lane = laneOf(appointment.status);
	const canTriage = lane === "arrived" || lane === "in_consultation";
	const item = "min-h-10 px-2 text-base pointer-coarse:min-h-12";
	return (
		<DropdownMenu>
			<DropdownMenuTrigger
				render={
					<Button
						variant="ghost"
						size="icon"
						className="text-muted-foreground"
						aria-label={T.moreActions(fullName(appointment))}
					/>
				}
			>
				<Ellipsis />
			</DropdownMenuTrigger>
			<DropdownMenuContent align="end" className="w-60">
				{canTriage && (
					<DropdownMenuItem
						className={item}
						onClick={() => actions.vitals(appointment.ID)}
					>
						{labels.vitalsAction(!!appointment.vital_signs)}
					</DropdownMenuItem>
				)}
				<DropdownMenuItem
					className={item}
					onClick={() => actions.records(appointment.ID)}
				>
					{textGet("waiting_room.card.records")}
				</DropdownMenuItem>
				<DropdownMenuSeparator />
				<DropdownMenuGroup>
					<DropdownMenuLabel className="px-2 text-sm">
						{T.moveTo}
					</DropdownMenuLabel>
					{FLOW.filter((status) => status !== lane).map((status) => (
						<DropdownMenuItem
							key={status}
							className={item}
							onClick={() => onMove(appointment, status)}
						>
							{labels.lane[status]}
						</DropdownMenuItem>
					))}
				</DropdownMenuGroup>
			</DropdownMenuContent>
		</DropdownMenu>
	);
}

function Row({
	appointment,
	children,
}: {
	appointment: PilotAppointment;
	children?: React.ReactNode;
}) {
	const { textGet } = useText();
	const labels = usePilotLabels();
	const late = minutesLate(appointment, PILOT_NOW);
	const waiting = laneOf(appointment.status) === "arrived";
	return (
		<li className="flex min-h-14 flex-wrap content-center items-baseline gap-x-3 gap-y-1 border-t py-2">
			<span className="w-12 shrink-0 text-base tabular-nums">
				{appointment.start_time}
			</span>
			<div className="min-w-28 flex-1 text-base leading-snug">
				<p className="font-semibold wrap-break-word">{fullName(appointment)}</p>
				{late > 0 && (
					<p className="text-destructive">
						{textGet("waiting_room.card.late", { count: late })}
					</p>
				)}
				{appointment.status === "confirmed" && (
					<p className="text-muted-foreground">{labels.confirmed}</p>
				)}
				{waiting && !appointment.vital_signs && (
					<p className="text-muted-foreground">{T.vitalsPending}</p>
				)}
			</div>
			<div className="ml-auto flex shrink-0 items-center gap-1 self-center">
				{children}
			</div>
		</li>
	);
}

function ListSection({
	title,
	empty,
	count,
	headingRef,
	children,
}: {
	title: string;
	empty: string;
	count: number;
	headingRef?: React.Ref<HTMLHeadingElement>;
	children: React.ReactNode;
}) {
	return (
		<section className="min-w-0">
			<h3
				ref={headingRef}
				tabIndex={-1}
				className="mb-2 rounded-md text-lg font-bold outline-none focus-visible:ring-2 focus-visible:ring-ring"
			>
				{title}{" "}
				{count > 0 && (
					<span className="font-normal text-muted-foreground tabular-nums">
						{count}
					</span>
				)}
			</h3>
			{count === 0 ? (
				<p className="border-t py-3 text-base text-muted-foreground">{empty}</p>
			) : (
				<ul>{children}</ul>
			)}
		</section>
	);
}

function DoctorDot({ doctor }: { doctor: PilotDoctor }) {
	return (
		<span
			aria-hidden="true"
			className="size-2.5 shrink-0 rounded-full"
			style={{ backgroundColor: doctor.color }}
		/>
	);
}

export function RingVariant({
	appointments,
	doctors,
	doctorId,
	onDoctorChange,
	actions,
}: {
	appointments: PilotAppointment[];
	doctors: PilotDoctor[];
	doctorId: number;
	onDoctorChange: (id: number) => void;
	actions: PilotActions;
}) {
	const { textGet } = useText();
	const labels = usePilotLabels();
	const lanes = byLane(appointments, doctorId);
	const next = nextFor(appointments, doctorId);
	const after = lanes.arrived.slice(1);
	const total = FLOW.reduce((sum, s) => sum + lanes[s].length, 0);
	const doctor = doctors.find((d) => d.ID === doctorId) ?? doctors[0];
	const others = doctors.filter((d) => d.ID !== doctorId);
	const othersNext = others.flatMap((d) => nextFor(appointments, d.ID) ?? []);

	const headings = React.useRef<
		Partial<Record<FocusTarget, HTMLHeadingElement | null>>
	>({});
	const pendingFocus = React.useRef<FocusTarget | null>(null);
	const headingRef =
		(target: FocusTarget) => (el: HTMLHeadingElement | null) => {
			headings.current[target] = el;
		};

	// The pressed button leaves with its patient: put the focus on what took
	// its place instead of losing it to the page.
	React.useEffect(() => {
		const target = pendingFocus.current;
		if (!target) return;
		pendingFocus.current = null;
		headings.current[target]?.focus({ preventScroll: true });
	});

	const move = (a: PilotAppointment, status: WaitingStatus) => {
		pendingFocus.current =
			a.ID === next?.ID ? "next" : (laneOf(a.status) as WaitingStatus);
		actions.move(a.ID, status);
	};
	const chooseDoctor = (id: number) => {
		pendingFocus.current = "next";
		onDoctorChange(id);
	};

	return (
		<div className="@container/ring space-y-5">
			<header className="flex items-center justify-between gap-3">
				<div className="min-w-0">
					<h1 className="text-2xl font-extrabold tracking-tight">
						{textGet("waiting_room.title")}
					</h1>
					<p className="text-base text-muted-foreground tabular-nums">
						{doctors.length === 1 && `${doctor.full_name}, `}
						{textGet("waiting_room.summary", {
							done: lanes.completed.length,
							total,
						})}
					</p>
				</div>
				<div className="flex shrink-0 gap-1 text-muted-foreground">
					<Button
						variant="ghost"
						size="icon"
						aria-label={textGet("waiting_room.tv.title")}
						title={textGet("waiting_room.tv.title")}
						onClick={actions.display}
					>
						<Monitor />
					</Button>
					<Button
						variant="ghost"
						size="icon"
						aria-label={textGet("waiting_room.refresh")}
						title={textGet("waiting_room.refresh")}
						onClick={actions.refresh}
					>
						<RefreshCw />
					</Button>
				</div>
			</header>

			{doctors.length > 1 && (
				// biome-ignore lint/a11y/useSemanticElements: a fieldset can't be a grid container in every browser
				<div
					role="group"
					aria-label={T.chooseDoctor}
					className="grid grid-cols-2 gap-2 @min-[900px]/ring:grid-cols-4"
				>
					{doctors.map((d) => (
						<button
							key={d.ID}
							type="button"
							aria-pressed={d.ID === doctorId}
							onClick={() => onDoctorChange(d.ID)}
							className="flex min-h-12 min-w-0 cursor-pointer items-center gap-2 rounded-xl border bg-card px-3 py-1.5 text-left outline-none focus-visible:ring-3 focus-visible:ring-ring/50 aria-pressed:border-foreground aria-pressed:bg-secondary"
						>
							<DoctorDot doctor={d} />
							<span className="min-w-0 leading-tight">
								<span className="block text-sm font-semibold wrap-break-word">
									{d.full_name}
								</span>
								<span className="block text-sm text-muted-foreground tabular-nums">
									{T.waitingCount(byLane(appointments, d.ID).arrived.length)}
								</span>
							</span>
						</button>
					))}
				</div>
			)}

			<div className="grid gap-8 @min-[620px]/ring:grid-cols-[minmax(0,280px)_minmax(0,1fr)] @min-[900px]/ring:grid-cols-[minmax(0,400px)_minmax(0,1fr)] @min-[900px]/ring:gap-12">
				<div className="@min-[620px]/ring:sticky @min-[620px]/ring:top-24 @min-[620px]/ring:self-start">
					{next ? (
						<>
							<NextRing appointment={next} headingRef={headingRef("next")} />
							{/* Sticks to the bottom edge when the screen is too short for
							    the ring, so the action never needs scrolling. */}
							<div className="sticky bottom-3 z-10 mx-auto mt-4 max-w-[400px]">
								<Button
									className="h-12 w-full rounded-xl text-base font-bold"
									// A double click must not send two people in.
									onClick={(e) =>
										e.detail <= 1 && move(next, "in_consultation")
									}
								>
									{T.passToConsultation}
								</Button>
							</div>
						</>
					) : (
						<div className="flex flex-col items-center justify-center rounded-2xl bg-muted px-6 py-14 text-center">
							<h2
								ref={headingRef("next")}
								tabIndex={-1}
								className="rounded-md text-2xl font-extrabold outline-none focus-visible:ring-2 focus-visible:ring-ring"
							>
								{labels.empty.arrived}
							</h2>
							<p className="mt-2 text-base text-muted-foreground">
								{T.emptyHint(lanes.scheduled[0]?.start_time)}
							</p>
						</div>
					)}
				</div>

				<div className="grid content-start gap-x-10 gap-y-7 @min-[1080px]/ring:grid-cols-2">
					{next && (
						<section className="min-w-0">
							<h3 className="mb-2 text-lg font-bold">{T.forConsultation}</h3>
							<div className="border-t pt-3">
								{/* The ring cuts a long reason after two lines. */}
								{next.title.length > LONG_TITLE && (
									<p className="mb-2 text-base">{next.title}</p>
								)}
								<p className="flex items-center gap-2 text-base">
									{next.vital_signs && (
										<Check aria-hidden="true" className="size-5 text-success" />
									)}
									{next.vital_signs
										? textGet("waiting_room.vital_signs.done")
										: T.vitalsPending}
								</p>
								<div className="mt-2 flex flex-wrap items-center gap-2">
									<Button
										variant="outline"
										className="text-base"
										onClick={() => actions.vitals(next.ID)}
									>
										{labels.vitalsAction(!!next.vital_signs)}
									</Button>
									<Button
										variant="outline"
										className="text-base"
										onClick={() => actions.records(next.ID)}
									>
										{textGet("waiting_room.card.records")}
									</Button>
									<MoreActions
										appointment={next}
										actions={actions}
										onMove={move}
									/>
								</div>
							</div>
						</section>
					)}

					<ListSection
						title={T.inConsultationNow}
						empty={labels.empty.in_consultation}
						count={lanes.in_consultation.length}
						headingRef={headingRef("in_consultation")}
					>
						{lanes.in_consultation.map((a) => (
							<Row key={a.ID} appointment={a}>
								<Button
									variant="outline"
									className="text-base"
									aria-label={`${T.finish}: ${fullName(a)}`}
									onClick={() => move(a, "completed")}
								>
									{T.finish}
								</Button>
								<MoreActions appointment={a} actions={actions} onMove={move} />
							</Row>
						))}
					</ListSection>

					<ListSection
						title={T.after}
						empty={T.afterEmpty}
						count={after.length}
						headingRef={headingRef("arrived")}
					>
						{after.map((a) => (
							<Row key={a.ID} appointment={a}>
								<MoreActions appointment={a} actions={actions} onMove={move} />
							</Row>
						))}
					</ListSection>

					<ListSection
						title={labels.lane.scheduled}
						empty={labels.empty.scheduled}
						count={lanes.scheduled.length}
						headingRef={headingRef("scheduled")}
					>
						{lanes.scheduled.map((a) => (
							<Row key={a.ID} appointment={a}>
								<Button
									variant="outline"
									className="text-base"
									aria-label={`${labels.advance.arrived}: ${fullName(a)}`}
									onClick={() => move(a, "arrived")}
								>
									{labels.advance.arrived}
								</Button>
								<MoreActions appointment={a} actions={actions} onMove={move} />
							</Row>
						))}
					</ListSection>

					{others.length > 0 && (
						<ListSection
							title={T.otherDoctors}
							empty={T.otherDoctorsEmpty}
							count={othersNext.length}
						>
							{othersNext.map((a) => (
								<li key={a.ID} className="border-t">
									<button
										type="button"
										onClick={() => chooseDoctor(a.doctor.ID)}
										className="flex min-h-12 w-full cursor-pointer items-start gap-3 rounded-md py-2 text-left text-base leading-snug outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50"
									>
										<span className="w-12 shrink-0 tabular-nums">
											{a.start_time}
										</span>
										<span className="min-w-0">
											<span className="block font-semibold wrap-break-word">
												{fullName(a)}
											</span>
											<span className="flex items-center gap-2 text-muted-foreground">
												<DoctorDot doctor={a.doctor} />
												{a.doctor.full_name}
											</span>
										</span>
										<span className="sr-only">
											{T.seeDoctor(a.doctor.full_name)}
										</span>
									</button>
								</li>
							))}
						</ListSection>
					)}

					<details className="group/finished min-w-0">
						<summary className="flex min-h-12 cursor-pointer items-center justify-between rounded-md border-t text-lg font-bold outline-none focus-visible:ring-2 focus-visible:ring-ring">
							<h3
								ref={headingRef("completed")}
								tabIndex={-1}
								className="outline-none"
							>
								{T.finished}{" "}
								<span className="font-normal text-muted-foreground tabular-nums">
									{lanes.completed.length}
								</span>
							</h3>
							<ChevronDown
								aria-hidden="true"
								className="size-5 text-muted-foreground group-open/finished:rotate-180"
							/>
						</summary>
						<ul>
							{lanes.completed.map((a) => (
								<Row key={a.ID} appointment={a}>
									<MoreActions
										appointment={a}
										actions={actions}
										onMove={move}
									/>
								</Row>
							))}
						</ul>
					</details>
				</div>
			</div>
		</div>
	);
}
