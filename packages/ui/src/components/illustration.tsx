import { type ReactElement, type SVGProps, useId } from "react";
import { cn } from "../lib/utils";

/**
 * Spot illustrations for empty, error and flow states: one everyday object per
 * state, drawn with filled shapes.
 *
 * Each object uses two or three tones (lit, base, shade), lit from the top
 * left, over a soft backdrop. Orange marks the single focal detail of a scene.
 * The palette lives in `../illustration.css` and derives from `--primary`, so
 * light/dark and per-app theming work with no extra assets.
 *
 * `art-*` classes are animated in the same stylesheet. The markup is always the
 * finished drawing: an animation only leads up to it, so with reduced motion
 * the drawing simply appears. Animate a wrapper `<g>` when an element has its
 * own `transform`, because a CSS transform replaces the attribute.
 */

const LIT = "var(--art-lit)";
const BASE = "var(--art-base)";
const SHADE = "var(--art-shade)";
const DEEP = "var(--art-deep)";
const PAPER = "var(--art-paper)";
const PAPER_TINT = "var(--art-paper-tint)";
const PAPER_SHADE = "var(--art-paper-shade)";
const INK = "var(--art-ink)";
const WARM = "var(--art-warm)";
const WARM_SHADE = "var(--art-warm-shade)";

const round = { strokeLinecap: "round", strokeLinejoin: "round" } as const;

/** Thin edge that keeps paper readable over the backdrop. */
const paperEdge = { stroke: INK, strokeWidth: 1.2, ...round };

const BLOBS = {
	hill: "M16 116C8 84 34 70 54 48C74 26 110 14 142 22C170 28 186 34 206 54C230 78 236 122 216 146C204 160 52 164 34 150C24 142 18 128 16 116z",
	peak: "M22 128C10 96 34 66 62 52C88 38 106 18 140 24C172 30 178 58 200 76C224 96 232 130 212 150C202 160 44 162 34 150C28 144 25 136 22 128z",
	block:
		"M20 112C14 78 30 34 72 22C108 12 132 30 164 38C202 48 228 78 226 114C225 134 222 146 212 152C196 162 46 162 34 152C24 144 22 126 20 112z",
	wide: "M12 118C8 92 24 78 34 60C46 36 72 30 98 34C126 38 142 18 172 26C202 34 206 60 218 82C232 108 234 136 216 150C204 160 40 162 26 150C16 142 13 130 12 118z",
	round:
		"M26 104C22 60 62 18 118 18C176 18 218 56 216 104C215 128 210 142 200 150C186 162 56 162 42 150C32 142 28 124 26 104z",
};

/** Organic shape behind a scene. Vary shape and `flip` between scenes. */
function Backdrop({
	shape,
	flip = false,
	rx = 100,
}: {
	shape: keyof typeof BLOBS;
	flip?: boolean;
	/** Half width of the ground shadow. */
	rx?: number;
}) {
	return (
		<>
			<path
				d={BLOBS[shape]}
				fill="var(--art-wash)"
				transform={flip ? "matrix(-1 0 0 1 240 0)" : undefined}
			/>
			<ellipse cx="120" cy="161" rx={rx} ry="4.5" fill="var(--art-shadow)" />
		</>
	);
}

/** Plug and socket pulled apart: the link failed, plug it back and retry. */
function ErrorArt() {
	return (
		<>
			<Backdrop shape="wide" rx={106} />
			{/* plug and its cable */}
			<g className="art-plug">
				<path
					d="M44 100C12 100 36 156 10 156"
					stroke={SHADE}
					strokeWidth="8"
					{...round}
				/>
				<rect x="104" y="79" width="22" height="10" rx="3" fill={INK} />
				<rect x="104" y="111" width="22" height="10" rx="3" fill={INK} />
				<rect x="36" y="90" width="22" height="20" rx="5" fill={DEEP} />
				<path
					d="M72 66H100A8 8 0 0 1 108 74V126A8 8 0 0 1 100 134H72C58 134 48 124 48 110V90C48 76 58 66 72 66z"
					fill={BASE}
				/>
				<path
					d="M48 108C62 116 86 118 108 116V126A8 8 0 0 1 100 134H72C58 134 48 124 48 110z"
					fill={SHADE}
				/>
				<path
					d="M57 84C59 77 65 74 73 74H94"
					stroke={LIT}
					strokeWidth="4"
					{...round}
				/>
				<path
					d="M72 90V110M82 90V110M92 90V110"
					stroke={DEEP}
					strokeWidth="4"
					{...round}
				/>
			</g>
			{/* socket and its cable */}
			<path
				d="M204 100C236 100 206 156 230 156"
				stroke={SHADE}
				strokeWidth="8"
				{...round}
			/>
			<rect x="190" y="90" width="22" height="20" rx="5" fill={DEEP} />
			<path
				d="M156 66H176C190 66 200 76 200 90V110C200 124 190 134 176 134H156z"
				fill={LIT}
			/>
			<path
				d="M156 116C172 118 188 116 200 108V110C200 124 190 134 176 134H156z"
				fill={BASE}
			/>
			<rect x="146" y="60" width="16" height="80" rx="6" fill={SHADE} />
			<path d="M151 67V132" stroke={BASE} strokeWidth="4" {...round} />
			{/* spark */}
			<path
				className="art-spark"
				d="M134 62V46M121 64L111 52M147 50L153 42"
				stroke={WARM}
				strokeWidth="5"
				{...round}
			/>
		</>
	);
}

/** Open, empty box and the first sheet on its way in: nothing here yet. */
function EmptyArt() {
	return (
		<>
			<Backdrop shape="peak" flip rx={92} />
			{/* inside and back flap */}
			<path d="M84 90H192L200 72H94z" fill={SHADE} />
			<path d="M54 104L84 90H192L162 104z" fill={DEEP} />
			{/* first sheet */}
			<g className="art-sheet">
				<g transform="rotate(8 122 54)">
					<rect
						x="100"
						y="24"
						width="48"
						height="60"
						rx="5"
						fill={PAPER_SHADE}
					/>
					<rect
						x="97"
						y="21"
						width="48"
						height="60"
						rx="5"
						fill={PAPER}
						{...paperEdge}
					/>
					<path d="M106 33H122" stroke={WARM} strokeWidth="5" {...round} />
					<path
						d="M106 46H136M106 57H136M106 68H126"
						stroke={PAPER_SHADE}
						strokeWidth="4"
						{...round}
					/>
				</g>
			</g>
			<path d="M54 104L84 90L62 78L32 91z" fill={LIT} />
			{/* faces */}
			<path d="M162 104L192 90V145L162 160z" fill={SHADE} />
			<path d="M54 104H162V160H59A5 5 0 0 1 54 155z" fill={BASE} />
			<path d="M54 104H162L157 118H49z" fill={LIT} />
			<path d="M162 104L192 90L220 101L191 116z" fill={BASE} />
			<rect x="68" y="134" width="36" height="14" rx="3" fill={PAPER} />
		</>
	);
}

/** Magnifier over a folded map whose route ends in a question: 404. */
function NotFoundArt() {
	return (
		<>
			<Backdrop shape="hill" rx={98} />
			{/* folded map */}
			<path d="M34 58L82 44V146L34 160z" fill={PAPER_TINT} />
			<path d="M82 44L130 58V160L82 146z" fill={PAPER_SHADE} />
			<path d="M130 58L178 44V146L130 160z" fill={PAPER_TINT} />
			{/* land, broken by the folds */}
			<path d="M34 82C50 74 64 82 82 68V92C66 104 52 96 34 108z" fill={LIT} />
			<path
				d="M130 128C146 116 160 124 178 110V132C162 144 146 136 130 148z"
				fill={LIT}
			/>
			<path
				d="M34 58L82 44L130 58L178 44V146L130 160L82 146L34 160z"
				{...paperEdge}
			/>
			{/* route */}
			<circle cx="52" cy="134" r="7" fill={DEEP} />
			<path
				d="M66 128C86 122 80 104 98 106C116 108 118 116 132 104"
				stroke={DEEP}
				strokeWidth="5"
				strokeDasharray="0.1 10"
				{...round}
			/>
			{/* magnifier */}
			<g className="art-lens-x">
				<g className="art-lens-y">
					<path
						d="M184 100L208 124"
						stroke={DEEP}
						strokeWidth="13"
						{...round}
					/>
					<path d="M183 99L190 106" stroke={INK} strokeWidth="9" />
					<circle
						cx="162"
						cy="78"
						r="31"
						fill={PAPER}
						stroke={BASE}
						strokeWidth="8"
					/>
					<path
						d="M135 72A28 28 0 0 1 154 51"
						stroke={LIT}
						strokeWidth="3.5"
						{...round}
					/>
					<g className="art-question">
						<path
							d="M152 71A10 10 0 1 1 166 80.500C163 82 162 84 162 87"
							stroke={WARM_SHADE}
							strokeWidth="6"
							{...round}
						/>
						<circle cx="162" cy="97" r="3.8" fill={WARM_SHADE} />
					</g>
				</g>
			</g>
		</>
	);
}

/** Search field over a results board with only empty slots: no match. */
function NoResultsArt() {
	return (
		<>
			<Backdrop shape="round" rx={96} />
			{/* results board */}
			<rect x="46" y="20" width="156" height="140" rx="10" fill={SHADE} />
			<rect x="40" y="20" width="156" height="140" rx="10" fill={BASE} />
			<path d="M50 26.5H184" stroke={LIT} strokeWidth="3.5" {...round} />
			<rect x="50" y="50" width="136" height="100" rx="5" fill={PAPER} />
			<rect x="50" y="60" width="136" height="24" fill={PAPER_SHADE} />
			<g stroke={INK} strokeWidth="2.5" strokeDasharray="6 6" {...round}>
				<rect x="62" y="95" width="112" height="18" rx="5" />
				<rect x="62" y="122" width="112" height="18" rx="5" />
			</g>
			<g fill={PAPER}>
				<circle cx="54" cy="35" r="3" />
				<circle cx="64" cy="35" r="3" />
				<circle cx="74" cy="35" r="3" />
			</g>
			{/* search field */}
			<rect x="24" y="46" width="192" height="34" rx="17" fill={SHADE} />
			<rect
				x="24"
				y="42"
				width="192"
				height="34"
				rx="17"
				fill={PAPER}
				{...paperEdge}
			/>
			<circle cx="46" cy="57" r="7.5" stroke={SHADE} strokeWidth="4.5" />
			<path d="M52 63L58 69" stroke={SHADE} strokeWidth="4.5" {...round} />
			<path d="M72 59H122" stroke={INK} strokeWidth="6" {...round} />
			<path
				className="art-caret"
				d="M134 50V68"
				stroke={WARM}
				strokeWidth="4"
				{...round}
			/>
		</>
	);
}

/** Router whose signal is struck out: no connection. */
function NoConnectionArt() {
	const id = useId();
	return (
		<>
			<Backdrop shape="block" flip rx={92} />
			<mask
				id={id}
				maskUnits="userSpaceOnUse"
				x="0"
				y="0"
				width="240"
				height="180"
			>
				<path d="M0 0H240V180H0z" fill="white" />
				<path
					className="art-strike"
					pathLength={1}
					d="M88 30L152 106"
					stroke="black"
					strokeWidth="19"
					{...round}
				/>
			</mask>
			{/* signal */}
			<g mask={`url(#${id})`} strokeWidth="11" {...round}>
				<path
					className="art-signal"
					style={{ animationDelay: "1.5s" }}
					d="M79 57A58 58 0 0 1 161 57"
					stroke={PAPER_SHADE}
				/>
				<path
					className="art-signal"
					style={{ animationDelay: "1.2s" }}
					d="M93 71A38 38 0 0 1 147 71"
					stroke={LIT}
				/>
				<path
					className="art-signal"
					d="M106 84A20 20 0 0 1 134 84"
					stroke={BASE}
				/>
				<circle cx="120" cy="99" r="7" fill={BASE} />
			</g>
			<path
				className="art-strike"
				pathLength={1}
				d="M88 30L152 106"
				stroke={SHADE}
				strokeWidth="8"
				{...round}
			/>
			{/* antennas */}
			<path
				d="M58 122L46 62M182 122L194 62"
				stroke={DEEP}
				strokeWidth="10"
				{...round}
			/>
			<path
				d="M54 116L44.5 66M179 116L189 66"
				stroke={SHADE}
				strokeWidth="3"
				{...round}
			/>
			{/* router */}
			<path d="M58 150H76V160H62zM164 150H182L178 160H164z" fill={DEEP} />
			<rect x="38" y="116" width="164" height="38" rx="12" fill={BASE} />
			<path
				d="M38 137H202V142A12 12 0 0 1 190 154H50A12 12 0 0 1 38 142z"
				fill={SHADE}
			/>
			<path d="M50 123H150" stroke={LIT} strokeWidth="4" {...round} />
			<circle cx="58" cy="138" r="5" fill={WARM} />
			<circle cx="76" cy="138" r="4" fill={DEEP} />
			<circle cx="92" cy="138" r="4" fill={DEEP} />
			<path d="M154 138H184" stroke={DEEP} strokeWidth="5" {...round} />
		</>
	);
}

/** Recessed door panel, lit from the top left. */
function DoorPanel({ x, y, height }: { x: number; y: number; height: number }) {
	return (
		<>
			<rect x={x} y={y} width="32" height={height} rx="3" fill={DEEP} />
			<rect
				x={x + 3}
				y={y + 3}
				width="29"
				height={height - 3}
				rx="2"
				fill={LIT}
			/>
			<rect
				x={x + 3}
				y={y + 3}
				width="26.5"
				height={height - 5.5}
				rx="1.5"
				fill={SHADE}
			/>
		</>
	);
}

/** Closed door with a padlock on its bar: no permission. */
function NoAccessArt() {
	return (
		<>
			<Backdrop shape="block" rx={92} />
			{/* frame, leaf and step */}
			<path
				d="M64 152V24A8 8 0 0 1 72 16H168A8 8 0 0 1 176 24V152z"
				fill={SHADE}
			/>
			<path
				d="M64 152V24A8 8 0 0 1 72 16H168A8 8 0 0 1 174.5 19H74A6 6 0 0 0 68 25V152z"
				fill={LIT}
			/>
			<path d="M74 152V26H166V152z" fill={DEEP} />
			<path d="M79 152V31H166V152z" fill={BASE} />
			<path d="M80.5 151V32.500H164" stroke={LIT} strokeWidth="3" />
			<DoorPanel x={87} y={40} height={38} />
			<DoorPanel x={126} y={40} height={38} />
			<DoorPanel x={87} y={104} height={38} />
			<DoorPanel x={126} y={104} height={38} />
			<rect x="50" y="150" width="140" height="10" rx="3" fill={PAPER_SHADE} />
			<path d="M53 151.500H187" stroke={PAPER} strokeWidth="3" {...round} />
			{/* bar and padlock */}
			<rect x="70" y="84" width="100" height="13" rx="4" fill={DEEP} />
			<circle cx="78" cy="90.5" r="2.5" fill={INK} />
			<circle cx="162" cy="90.5" r="2.5" fill={INK} />
			<g className="art-padlock">
				<path
					className="art-shackle"
					d="M109 114V91A13 13 0 0 1 135 91V114"
					stroke={PAPER_SHADE}
					strokeWidth="7"
				/>
				<rect x="98" y="101" width="48" height="38" rx="8" fill={WARM_SHADE} />
				<path
					d="M106 101H138A8 8 0 0 1 141 102V126A8 8 0 0 1 133 134H98V109A8 8 0 0 1 106 101z"
					fill={WARM}
				/>
				<path d="M121 114V123" stroke={DEEP} strokeWidth="6.5" {...round} />
			</g>
			{/* plant */}
			<path
				d="M34 142C22 130 20 118 24 106C34 112 38 126 36 142z"
				fill={BASE}
			/>
			<path d="M38 142C36 124 42 112 52 106C56 120 50 134 40 142z" fill={LIT} />
			<path
				d="M24 138H50L46 157A4 4 0 0 1 42 160H32A4 4 0 0 1 28 157z"
				fill={SHADE}
			/>
			<rect x="22" y="136" width="30" height="7" rx="3" fill={DEEP} />
		</>
	);
}

/** Dashboard with a keyhole and its key at hand: a higher plan opens it. */
function LockedFeatureArt() {
	return (
		<>
			<Backdrop shape="wide" flip rx={84} />
			{/* stand */}
			<path d="M94 130H134L140 154H88z" fill={DEEP} />
			<rect x="70" y="151" width="88" height="9" rx="4" fill={SHADE} />
			{/* screen */}
			<rect x="30" y="22" width="174" height="116" rx="10" fill={SHADE} />
			<rect x="26" y="22" width="174" height="116" rx="10" fill={BASE} />
			<path d="M38 27.500H176" stroke={LIT} strokeWidth="3.5" {...round} />
			<rect x="36" y="34" width="154" height="94" rx="4" fill={PAPER} />
			{/* dimmed feature */}
			<path d="M48 47H86" stroke={INK} strokeWidth="5" {...round} />
			<g fill={PAPER_SHADE}>
				<rect className="art-bar" x="48" y="92" width="18" height="26" rx="3" />
				<rect
					className="art-bar"
					style={{ animationDelay: "60ms" }}
					x="74"
					y="74"
					width="18"
					height="44"
					rx="3"
				/>
				<rect
					className="art-bar"
					style={{ animationDelay: "120ms" }}
					x="134"
					y="66"
					width="18"
					height="52"
					rx="3"
				/>
				<rect
					className="art-bar"
					style={{ animationDelay: "180ms" }}
					x="160"
					y="50"
					width="18"
					height="68"
					rx="3"
				/>
			</g>
			{/* lock plate */}
			<circle cx="115" cy="83" r="28" fill={DEEP} />
			<circle cx="113" cy="81" r="27" fill={BASE} />
			<path
				d="M92 78A22 22 0 0 1 109 60"
				stroke={LIT}
				strokeWidth="3.5"
				{...round}
			/>
			<path
				d="M113 68A8.5 8.5 0 0 1 118 83.500L121 96H105L108 83.500A8.5 8.5 0 0 1 113 68z"
				fill={PAPER}
			/>
			{/* key */}
			<g className="art-key">
				<g transform="translate(198 136) rotate(212)">
					<path d="M44 0V-13M56 0V-10" stroke={WARM_SHADE} strokeWidth="7" />
					<path
						d="M15 0H62"
						stroke={WARM}
						strokeWidth="8"
						strokeLinecap="round"
					/>
					<circle r="15" stroke={WARM} strokeWidth="9" />
				</g>
			</g>
		</>
	);
}

/** Clipboard with every row ticked and the pencil put down: all caught up. */
function AllClearArt() {
	return (
		<>
			<Backdrop shape="hill" flip rx={84} />
			{/* board */}
			<rect x="58" y="28" width="112" height="132" rx="10" fill={SHADE} />
			<rect x="52" y="28" width="112" height="132" rx="10" fill={BASE} />
			<path
				d="M58 148V40A6 6 0 0 1 64 34H82"
				stroke={LIT}
				strokeWidth="3.5"
				{...round}
			/>
			<rect x="66" y="46" width="88" height="104" rx="4" fill={PAPER_SHADE} />
			<rect x="64" y="44" width="88" height="104" rx="4" fill={PAPER} />
			{/* clip */}
			<path
				d="M84 34A6 6 0 0 1 90 28H97A11 11 0 0 1 119 28H126A6 6 0 0 1 132 34V50H84z"
				fill={DEEP}
			/>
			<circle cx="108" cy="27" r="4" fill={PAPER_SHADE} />
			{/* rows */}
			{[62, 90, 118].map((y, row) => (
				<g
					key={y}
					className="art-tick-box"
					style={{ animationDelay: `${row * 120}ms` }}
				>
					<rect x="74" y={y} width="20" height="20" rx="5" fill={BASE} />
					<path
						className="art-tick"
						style={{ animationDelay: `${row * 120 + 60}ms` }}
						pathLength={1}
						d={`M79 ${y + 10}L83 ${y + 14}L90 ${y + 6}`}
						stroke={PAPER}
						strokeWidth="3.5"
						{...round}
					/>
				</g>
			))}
			<path
				d="M104 72H140M104 100H134M104 128H140"
				stroke={INK}
				strokeWidth="5"
				{...round}
			/>
			{/* pencil */}
			<g transform="rotate(-14 192 160)">
				<path d="M184 72H200V140L192 158L184 140z" fill={PAPER_SHADE} />
				<path d="M184 76H192V141H184z" fill={WARM} />
				<path d="M192 76H200V141H192z" fill={WARM_SHADE} />
				<path d="M188.5 150H195.500L192 158z" fill={DEEP} />
				<path
					d="M184 70A5 5 0 0 1 189 65H195A5 5 0 0 1 200 70V78H184z"
					fill={DEEP}
				/>
			</g>
		</>
	);
}

/** Award rosette with a check and falling confetti: done, well done. */
function SuccessArt() {
	return (
		<>
			<Backdrop shape="round" flip rx={62} />
			{/* ribbons */}
			<path d="M92 100L74 158L96 150L110 164L124 112z" fill={WARM} />
			<path d="M148 100L166 158L144 150L130 164L116 112z" fill={WARM_SHADE} />
			{/* rosette */}
			<g className="art-rosette">
				{" "}
				{[0, 30, 60].map((angle) => (
					<rect
						key={angle}
						x="77"
						y="31"
						width="92"
						height="92"
						rx="16"
						fill={DEEP}
						transform={`rotate(${angle} 123 77)`}
					/>
				))}
				{[0, 30, 60].map((angle) => (
					<rect
						key={angle}
						x="74"
						y="28"
						width="92"
						height="92"
						rx="16"
						fill={BASE}
						transform={`rotate(${angle} 120 74)`}
					/>
				))}
				<circle cx="120" cy="74" r="41" fill={LIT} />
				<circle cx="121.5" cy="75.5" r="35" fill={SHADE} />
				<path
					className="art-rosette-check"
					pathLength={1}
					d="M104 76L116 88L139 63"
					stroke={PAPER}
					strokeWidth="10"
					{...round}
				/>
			</g>
			{/* confetti */}
			<g className="art-confetti">
				<g fill={LIT}>
					<rect
						x="38"
						y="46"
						width="13"
						height="7"
						rx="2"
						transform="rotate(-28 44 50)"
					/>
					<rect
						x="196"
						y="92"
						width="13"
						height="7"
						rx="2"
						transform="rotate(-40 202 96)"
					/>
					<circle cx="46" cy="112" r="4.5" />
				</g>
				<g fill={SHADE}>
					<rect
						x="188"
						y="36"
						width="13"
						height="7"
						rx="2"
						transform="rotate(34 194 40)"
					/>
					<rect
						x="32"
						y="80"
						width="13"
						height="7"
						rx="2"
						transform="rotate(48 38 84)"
					/>
					<circle cx="206" cy="66" r="4.5" />
				</g>
			</g>
		</>
	);
}

/** Envelope behind a clock that has run out: the link expired. */
function LinkExpiredArt() {
	return (
		<>
			<Backdrop shape="peak" rx={92} />
			{/* envelope */}
			<rect x="30" y="50" width="142" height="110" rx="10" fill={DEEP} />
			<rect x="26" y="50" width="142" height="110" rx="10" fill={BASE} />
			<path
				d="M28 154L84 104H110L166 154A10 10 0 0 1 158 160H36A10 10 0 0 1 28 154z"
				fill={SHADE}
			/>
			<path
				d="M27 58A10 10 0 0 1 36 52H158A10 10 0 0 1 167 58L106 116A13 13 0 0 1 88 116z"
				fill={DEEP}
			/>
			<path
				d="M27 56A10 10 0 0 1 36 50H158A10 10 0 0 1 167 56L106 110A13 13 0 0 1 88 110z"
				fill={LIT}
			/>
			{/* clock */}
			<circle cx="177" cy="119" r="41" fill={DEEP} />
			<circle cx="174" cy="117" r="41" fill={SHADE} />
			<path
				d="M137 113A37 37 0 0 1 166 81"
				stroke={LIT}
				strokeWidth="3.5"
				{...round}
			/>
			<circle cx="174" cy="117" r="31" fill={PAPER} />
			<path
				d="M174 92V96M199 117H195M174 142V138M149 117H153"
				stroke={INK}
				strokeWidth="4"
				{...round}
			/>
			<g stroke={WARM_SHADE} strokeWidth="6" {...round}>
				<path className="art-minute" d="M174 117V101" />
				<path className="art-hour" d="M174 117L163 110" />
			</g>
			<circle cx="174" cy="117" r="4.5" fill={DEEP} />
		</>
	);
}

/** Server with a gear and a wrench at work: maintenance, back soon. */
function MaintenanceArt() {
	return (
		<>
			<Backdrop shape="block" rx={92} />
			{/* server */}
			<path d="M44 152H62V160H44zM112 152H130V160H112z" fill={DEEP} />
			<rect x="36" y="24" width="112" height="130" rx="10" fill={DEEP} />
			<rect x="30" y="24" width="112" height="130" rx="10" fill={SHADE} />
			{[32, 72, 112].map((y) => (
				<g key={y}>
					<rect x="38" y={y} width="96" height="34" rx="6" fill={BASE} />
					<path
						d={`M45 ${y + 5.5}H127`}
						stroke={LIT}
						strokeWidth="3"
						{...round}
					/>
					<circle
						className="art-light"
						style={{ animationDelay: `${1 + y / 80}s` }}
						cx="52"
						cy={y + 19}
						r="5"
						fill={PAPER}
					/>
					<path
						d={`M68 ${y + 19}H92`}
						stroke={DEEP}
						strokeWidth="5"
						{...round}
					/>
				</g>
			))}
			{/* gear */}
			{[
				{ dx: 3, dy: 2, fill: DEEP },
				{ dx: 0, dy: 0, fill: LIT },
			].map(({ dx, dy, fill }) => (
				<g
					key={fill}
					transform={`translate(${168 + dx} ${116 + dy})`}
					fill={fill}
				>
					<g className="art-gear">
						{" "}
						<circle r="33" />
						{[0, 45, 90, 135].map((angle) => (
							<rect
								key={angle}
								x="-9"
								y="-43"
								width="18"
								height="86"
								rx="4"
								transform={`rotate(${angle})`}
							/>
						))}
					</g>{" "}
				</g>
			))}
			<circle cx="168" cy="116" r="17" fill={SHADE} />
			{/* wrench */}
			<g transform="translate(168 116) rotate(40)">
				<path
					d="M-6 -30A17 17 0 0 1 -9 -61V-46L0 -40L9 -46V-61A17 17 0 0 1 6 -30V38A6 6 0 0 1 -6 38z"
					fill={WARM}
				/>
				<path d="M0 -29H6V38A6 6 0 0 1 0 44z" fill={WARM_SHADE} />
			</g>
		</>
	);
}

/** Calendar with the due day marked and a renew badge: the plan expired. */
function PlanExpiredArt() {
	return (
		<>
			<Backdrop shape="round" rx={92} />
			{/* calendar */}
			<rect x="44" y="32" width="140" height="128" rx="10" fill={DEEP} />
			<rect
				x="38"
				y="32"
				width="140"
				height="128"
				rx="10"
				fill={PAPER}
				{...paperEdge}
			/>
			<path
				d="M38 64V42A10 10 0 0 1 48 32H168A10 10 0 0 1 178 42V64z"
				fill={BASE}
			/>
			<path d="M46 38.500H168" stroke={LIT} strokeWidth="3.5" {...round} />
			<path
				d="M70 24V46M108 24V46M146 24V46"
				stroke={DEEP}
				strokeWidth="8"
				{...round}
			/>
			{/* days */}
			<g fill={PAPER_SHADE}>
				{[76, 104, 132].flatMap((y) =>
					[50, 80, 110, 140].map((x) => (
						<rect key={`${x}-${y}`} x={x} y={y} width="22" height="19" rx="4" />
					)),
				)}
			</g>
			{/* an ordinary day until the due mark lands on it */}
			<rect x="81" y="105" width="20" height="17" rx="3" fill={PAPER_SHADE} />
			<rect
				className="art-due"
				x="80"
				y="104"
				width="22"
				height="19"
				rx="4"
				fill={WARM}
			/>
			{/* renew badge */}
			<circle cx="177" cy="125" r="34" fill={DEEP} />
			<circle cx="174" cy="123" r="34" fill={SHADE} />
			<path
				d="M144 119A30 30 0 0 1 167 94"
				stroke={LIT}
				strokeWidth="3.5"
				{...round}
			/>
			<g className="art-renew">
				{" "}
				<path
					d="M159 119A16 16 0 0 1 187 113M189 127A16 16 0 0 1 161 133"
					stroke={PAPER}
					strokeWidth="6"
					{...round}
				/>
				<path d="M192 102V118H176zM156 144V128H172z" fill={PAPER} />
			</g>
		</>
	);
}

/** Open envelope with its letter out and a check badge: the email is on its way. */
function EmailSentArt() {
	return (
		<>
			<Backdrop shape="hill" flip rx={92} />
			{/* back: thickness, open flap and inside */}
			<path
				d="M40 84H178A6 6 0 0 1 184 90V150A10 10 0 0 1 174 160H50A10 10 0 0 1 40 150z"
				fill={DEEP}
			/>
			<path d="M36 84L100 24A12 12 0 0 1 116 24L180 84z" fill={SHADE} />
			<path d="M43 80.5L100 27" stroke={LIT} strokeWidth="3.5" {...round} />
			<path d="M36 84H180V104H36z" fill={DEEP} />
			{/* letter */}
			<g className="art-letter">
				<rect x="63" y="45" width="96" height="100" rx="6" fill={PAPER_SHADE} />
				<rect
					x="60"
					y="42"
					width="96"
					height="100"
					rx="6"
					fill={PAPER}
					{...paperEdge}
				/>
				<path d="M74 57H100" stroke={WARM} strokeWidth="6" {...round} />
				<path
					d="M74 73H142M74 86H142M74 99H126"
					stroke={PAPER_SHADE}
					strokeWidth="5"
					{...round}
				/>
			</g>
			{/* pocket */}
			<path
				d="M36 84L108 130L180 84V150A10 10 0 0 1 170 160H46A10 10 0 0 1 36 150z"
				fill={BASE}
			/>
			<path
				d="M38 155L99 113A16 16 0 0 1 117 113L178 155A10 10 0 0 1 170 160H46A10 10 0 0 1 38 155z"
				fill={SHADE}
			/>
			<path d="M39.5 90V148" stroke={LIT} strokeWidth="3" {...round} />
			{/* check badge */}
			<g className="art-badge">
				<circle cx="181" cy="128" r="30" fill={DEEP} />
				<circle cx="178" cy="126" r="30" fill={BASE} />
				<path
					d="M152 122A26 26 0 0 1 172 100.5"
					stroke={LIT}
					strokeWidth="3.5"
					{...round}
				/>
				<path
					className="art-badge-check"
					pathLength={1}
					d="M165 127L174 136L191 117"
					stroke={PAPER}
					strokeWidth="8"
					{...round}
				/>
			</g>
		</>
	);
}

const ARTS = {
	error: ErrorArt,
	empty: EmptyArt,
	"not-found": NotFoundArt,
	"no-results": NoResultsArt,
	"no-connection": NoConnectionArt,
	"no-access": NoAccessArt,
	"locked-feature": LockedFeatureArt,
	"all-clear": AllClearArt,
	success: SuccessArt,
	"link-expired": LinkExpiredArt,
	maintenance: MaintenanceArt,
	"plan-expired": PlanExpiredArt,
	"email-sent": EmailSentArt,
} satisfies Record<string, () => ReactElement>;

export type IllustrationName = keyof typeof ARTS;

/** Every registered illustration, for galleries and tests. */
export const ILLUSTRATION_NAMES = Object.keys(ARTS) as IllustrationName[];

export interface IllustrationProps
	extends Omit<SVGProps<SVGSVGElement>, "name"> {
	name: IllustrationName;
}

/** Decorative by default (`aria-hidden`); pass `aria-label` to expose it. */
export function Illustration({ name, className, ...props }: IllustrationProps) {
	const Art = ARTS[name];
	const labelled = props["aria-label"] !== undefined;
	return (
		// biome-ignore lint/a11y/noSvgWithoutTitle: decorative (aria-hidden) unless the caller passes aria-label
		<svg
			viewBox="0 0 240 180"
			fill="none"
			role={labelled ? "img" : undefined}
			aria-hidden={labelled ? undefined : true}
			className={cn("illustration h-auto w-48", className)}
			{...props}
		>
			<Art />
		</svg>
	);
}
