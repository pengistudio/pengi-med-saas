import { Button } from "@pengi/ui";
import React from "react";
import { T } from "./texts";

const SHOW_MS = 5000;

export interface TestResult {
	variant: string;
	right: boolean;
	seconds: string;
}

/** Tenths of a second with a decimal comma: 2,3. */
function toSeconds(ms: number) {
	return String(Math.round(ms / 100) / 10).replace(".", ",");
}

/**
 * Shows a variant for five seconds, hides it and asks who is next. The result
 * goes to the page's local state and nowhere else.
 */
export function FiveSecondTest({
	variant,
	question,
	choices,
	expected,
	caveat,
	onResult,
	onExit,
	children,
}: {
	variant: string;
	question: string;
	choices: string[];
	/** The right name; undefined when nobody is next. */
	expected?: string;
	caveat?: string;
	onResult: (result: TestResult) => void;
	onExit: () => void;
	children: React.ReactNode;
}) {
	const [round, setRound] = React.useState(0);
	const [phase, setPhase] = React.useState<"show" | "ask">("show");
	const [result, setResult] = React.useState<TestResult | null>(null);
	const askedAt = React.useRef(0);
	const questionRef = React.useRef<HTMLHeadingElement>(null);
	const resultRef = React.useRef<HTMLParagraphElement>(null);
	const answer = expected ?? T.nobody;

	React.useEffect(() => {
		window.scrollTo({ top: 0 });
		const id = setTimeout(() => {
			askedAt.current = performance.now();
			setPhase("ask");
		}, SHOW_MS);
		return () => clearTimeout(id);
	}, [round]);

	React.useEffect(() => {
		if (phase === "ask") questionRef.current?.focus();
	}, [phase]);
	React.useEffect(() => {
		if (result) resultRef.current?.focus();
	}, [result]);

	if (phase === "show") {
		return (
			<div inert className="p-4 sm:p-6">
				{children}
			</div>
		);
	}

	const choose = (choice: string) => {
		const outcome = {
			variant,
			right: choice === answer,
			seconds: toSeconds(performance.now() - askedAt.current),
		};
		setResult(outcome);
		onResult(outcome);
	};

	return (
		<main className="mx-auto flex min-h-dvh max-w-md flex-col justify-center gap-5 p-6">
			<h1
				ref={questionRef}
				tabIndex={-1}
				className="text-3xl font-extrabold text-balance outline-none"
			>
				{question}
			</h1>
			{result ? (
				<>
					<div className="space-y-2 text-base">
						<p
							ref={resultRef}
							tabIndex={-1}
							className={`text-2xl font-bold outline-none ${result.right ? "text-success" : "text-destructive"}`}
						>
							{result.right ? T.right : T.wrong}
						</p>
						<p>{T.answerWas(answer)}</p>
						<p>{T.secondsTaken(result.seconds)}</p>
						{caveat && <p className="text-muted-foreground">{caveat}</p>}
					</div>
					<div className="flex flex-wrap gap-2">
						<Button className="text-base" onClick={onExit}>
							{T.back}
						</Button>
						<Button
							variant="outline"
							className="text-base"
							onClick={() => {
								setResult(null);
								setPhase("show");
								setRound(round + 1);
							}}
						>
							{T.again}
						</Button>
					</div>
				</>
			) : (
				<div className="grid gap-2">
					{[...choices, T.nobody, T.unknown].map((choice) => (
						<Button
							key={choice}
							variant="outline"
							className="h-auto min-h-12 justify-start px-4 py-2 text-left text-base whitespace-normal"
							onClick={() => choose(choice)}
						>
							{choice}
						</Button>
					))}
				</div>
			)}
		</main>
	);
}
