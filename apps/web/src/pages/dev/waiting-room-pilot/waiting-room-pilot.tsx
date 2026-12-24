import { isPhoneViewport } from "@pengi/ui";
import { ChevronDown } from "lucide-react";
import React from "react";
import { useSearchParams } from "react-router";
import { ColumnsVariant } from "./columns-variant";
import { FiveSecondTest, type TestResult } from "./five-second-test";
import {
	type DoctorCount,
	type PatientCount,
	pilotAppointments,
	pilotDoctors,
} from "./fixtures";
import { usePilotLabels } from "./labels";
import {
	fullName,
	laneOf,
	nextFor,
	type PilotActions,
	testChoices,
	type WaitingStatus,
} from "./model";
import { RingVariant } from "./ring-variant";
import { T } from "./texts";

// Dev-only prototype (route registered only when isDev): the current waiting
// room next to the brand manual's proposal. No API calls and no stores; the
// view lives in the URL (?variant=&patients=&doctors=&doctor=&theme=).

type Variant = "ring" | "columns" | "both";
type Theme = "light" | "dark";
type TestedVariant = "ring" | "columns";

/** Puts the theme on <html>, where menus render, and restores it on leave. */
function usePageTheme(theme: Theme) {
	React.useEffect(() => {
		const { classList } = document.documentElement;
		const wasDark = classList.contains("dark");
		classList.toggle("dark", theme === "dark");
		return () => {
			classList.toggle("dark", wasDark);
		};
	}, [theme]);
}

function DevButton({
	pressed,
	...props
}: React.ComponentProps<"button"> & { pressed?: boolean }) {
	return (
		<button
			type="button"
			aria-pressed={pressed}
			className="inline-flex min-h-9 cursor-pointer items-center gap-1.5 rounded-md border border-background/40 px-2.5 text-sm outline-none focus-visible:ring-2 focus-visible:ring-background aria-pressed:bg-background aria-pressed:text-foreground pointer-coarse:min-h-12 pointer-coarse:min-w-12"
			{...props}
		/>
	);
}

function DevChoice<V extends string | number>({
	label,
	value,
	options,
	onChange,
}: {
	label: string;
	value: V;
	options: { value: V; label: string }[];
	onChange: (value: V) => void;
}) {
	return (
		<fieldset className="flex items-center gap-1">
			<legend className="float-left mr-1.5 text-sm">{label}</legend>
			{options.map((o) => (
				<DevButton
					key={o.value}
					pressed={o.value === value}
					onClick={() => onChange(o.value)}
				>
					{o.label}
				</DevButton>
			))}
		</fieldset>
	);
}

export default function WaitingRoomPilot() {
	const labels = usePilotLabels();
	const [params, setParams] = useSearchParams();
	const rawVariant = params.get("variant");
	const variant: Variant =
		rawVariant === "columns" || rawVariant === "both" ? rawVariant : "ring";
	const patients: PatientCount = params.get("patients") === "3" ? 3 : 25;
	const doctorCount: DoctorCount = params.get("doctors") === "4" ? 4 : 1;
	const theme: Theme = params.get("theme") === "dark" ? "dark" : "light";
	const doctors = pilotDoctors(doctorCount);
	const doctor =
		doctors.find((d) => d.ID === Number(params.get("doctor"))) ?? doctors[0];
	usePageTheme(theme);

	const setParam = (changes: Record<string, string | number>) =>
		setParams(
			(prev) => {
				const next = new URLSearchParams(prev);
				for (const [key, value] of Object.entries(changes)) {
					next.set(key, String(value));
				}
				return next;
			},
			{ replace: true },
		);

	const [appointments, setAppointments] = React.useState(() =>
		pilotAppointments(patients, doctorCount),
	);
	const [message, setMessage] = React.useState("");
	const [showControls, setShowControls] = React.useState(
		() => !isPhoneViewport(),
	);
	const [testing, setTesting] = React.useState<TestedVariant | null>(null);
	const [results, setResults] = React.useState<TestResult[]>([]);

	const load = (p: PatientCount, d: DoctorCount) => {
		setAppointments(pilotAppointments(p, d));
		setMessage("");
	};

	const nameOf = (id: number) => {
		const found = appointments.find((a) => a.ID === id);
		return found ? fullName(found) : "";
	};
	const actions: PilotActions = {
		move: (id: number, status: WaitingStatus) => {
			const moved = appointments.find((a) => a.ID === id);
			if (!moved || laneOf(moved.status) === status) return;
			const updated = appointments.map((a) =>
				a.ID === id ? { ...a, status } : a,
			);
			setAppointments(updated);
			const before = nextFor(appointments, moved.doctor.ID);
			const now = nextFor(updated, moved.doctor.ID);
			const parts = [T.moved(fullName(moved), labels.lane[status])];
			if (before?.ID !== now?.ID) {
				parts.push(now ? T.nowNext(fullName(now)) : T.nobodyNext);
			}
			setMessage(parts.join(" "));
		},
		vitals: (id) => {
			const target = appointments.find((a) => a.ID === id);
			if (target?.vital_signs) {
				setMessage(T.vitalsEdit(nameOf(id)));
				return;
			}
			setAppointments(
				appointments.map((a) =>
					a.ID === id ? { ...a, vital_signs: { ID: id } } : a,
				),
			);
			setMessage(T.vitalsMarked(nameOf(id)));
		},
		records: (id) => setMessage(T.recordsOpened(nameOf(id))),
		display: () => setMessage(T.displayOpened),
		refresh: () => setMessage(T.refreshed),
	};

	const ring = (
		<RingVariant
			appointments={appointments}
			doctors={doctors}
			doctorId={doctor.ID}
			onDoctorChange={(id) => setParam({ doctor: id })}
			actions={actions}
		/>
	);
	const columns = (
		<ColumnsVariant appointments={appointments} actions={actions} />
	);

	if (testing) {
		// The columns don't say whose patient each one is, so with several
		// doctors the only answer they can give is the clinic's first in line.
		const wholeClinic = testing === "columns" && doctorCount > 1;
		const scope = wholeClinic ? undefined : doctor.ID;
		const expected = nextFor(appointments, scope);
		return (
			<div className="min-h-dvh bg-background text-foreground">
				<FiveSecondTest
					variant={testing === "ring" ? T.ring : T.columns}
					question={
						doctorCount > 1 && testing === "ring"
							? T.questionFor(doctor.full_name)
							: T.question
					}
					choices={testChoices(appointments, scope)}
					expected={expected && fullName(expected)}
					caveat={wholeClinic ? T.columnsCaveat : undefined}
					onResult={(result) => setResults((prev) => [...prev, result])}
					onExit={() => setTesting(null)}
				>
					<div className="mx-auto max-w-[1136px]">
						{testing === "ring" ? ring : columns}
					</div>
				</FiveSecondTest>
			</div>
		);
	}

	return (
		<div className="min-h-dvh bg-background text-foreground">
			<aside
				aria-label={T.pilot}
				className="sticky top-0 z-20 bg-foreground px-4 py-1.5 text-background sm:px-6"
			>
				<div className="flex flex-wrap items-center gap-x-5 gap-y-2">
					<DevButton
						aria-expanded={showControls}
						onClick={() => setShowControls(!showControls)}
					>
						{T.pilot}
						<ChevronDown
							aria-hidden="true"
							className={`size-4 ${showControls ? "rotate-180" : ""}`}
						/>
					</DevButton>
					{showControls && (
						<>
							<DevChoice<Variant>
								label={T.variant}
								value={variant}
								options={[
									{ value: "ring", label: T.ring },
									{ value: "columns", label: T.columns },
									{ value: "both", label: T.both },
								]}
								onChange={(v) => setParam({ variant: v })}
							/>
							<DevChoice<PatientCount>
								label={T.patients}
								value={patients}
								options={[
									{ value: 3, label: "3" },
									{ value: 25, label: "25" },
								]}
								onChange={(v) => {
									load(v, doctorCount);
									setParam({ patients: v });
								}}
							/>
							<DevChoice<DoctorCount>
								label={T.doctors}
								value={doctorCount}
								options={[
									{ value: 1, label: "1" },
									{ value: 4, label: "4" },
								]}
								onChange={(v) => {
									load(patients, v);
									setParam({ doctors: v, doctor: 1 });
								}}
							/>
							<DevChoice<Theme>
								label={T.theme}
								value={theme}
								options={[
									{ value: "light", label: T.light },
									{ value: "dark", label: T.dark },
								]}
								onChange={(v) => setParam({ theme: v })}
							/>
							<fieldset className="flex flex-wrap items-center gap-1">
								<legend className="float-left mr-1.5 text-sm">{T.test}</legend>
								<DevButton onClick={() => setTesting("ring")}>
									{T.testWith(T.ring)}
								</DevButton>
								<DevButton onClick={() => setTesting("columns")}>
									{T.testWith(T.columns)}
								</DevButton>
							</fieldset>
							<DevButton onClick={() => load(patients, doctorCount)}>
								{T.reset}
							</DevButton>
						</>
					)}
					<p
						role="status"
						className={`min-h-5 min-w-0 text-sm leading-tight ${showControls ? "basis-full" : "flex-1"}`}
					>
						{message}
					</p>
				</div>
			</aside>

			<main className="p-4 sm:p-6">
				{variant === "both" ? (
					<div className="grid gap-10 xl:grid-cols-2">
						<section aria-label={T.ring} className="min-w-0">
							{ring}
						</section>
						<section
							aria-label={T.columns}
							className="min-w-0 border-t pt-8 xl:border-t-0 xl:border-l xl:pt-0 xl:pl-10"
						>
							{columns}
						</section>
					</div>
				) : (
					// As wide as the page inside the app at 1440px, beside the sidebar.
					<div className="mx-auto max-w-[1136px]">
						{variant === "ring" ? ring : columns}
					</div>
				)}
			</main>

			<footer className="p-4 text-sm text-muted-foreground sm:p-6">
				<div className="mx-auto max-w-[1136px] space-y-4">
					{results.length > 0 && (
						<section>
							<h2 className="font-semibold text-foreground">{T.results}</h2>
							<ul>
								{results.map((r, i) => (
									<li key={i}>{T.resultLine(r.variant, r.right, r.seconds)}</li>
								))}
							</ul>
						</section>
					)}
					<details className="group/notes">
						<summary className="flex min-h-12 cursor-pointer items-center gap-2 font-semibold text-foreground">
							{T.notes}
							<ChevronDown
								aria-hidden="true"
								className="size-4 group-open/notes:rotate-180"
							/>
						</summary>
						<ul className="max-w-prose list-disc space-y-1.5 pl-5">
							{T.noteList.map((note) => (
								<li key={note}>{note}</li>
							))}
						</ul>
					</details>
				</div>
			</footer>
		</div>
	);
}
