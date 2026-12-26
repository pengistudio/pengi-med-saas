import { describe, expect, it } from "vitest";

// Recharts animates every series for 1.5 s by default, so charts looked
// loaded long after their data had arrived. It has no global switch: each
// series element needs `isAnimationActive={false}`.
const sources = import.meta.glob<string>("../**/*.tsx", {
	query: "?raw",
	import: "default",
	eager: true,
});

const SERIES =
	/<(Area|Bar|Funnel|Line|Pie|Radar|RadialBar|Scatter|Treemap)(?=[\s/>])[^>]*>/g;

describe("charts", () => {
	it("draw their series without animation", () => {
		const series = Object.entries(sources)
			.filter(([, code]) => code.includes('from "recharts"'))
			.flatMap(([file, code]) =>
				Array.from(code.matchAll(SERIES), ([tag]) => ({ file, tag })),
			);

		expect(series.length).toBeGreaterThan(0);
		expect(
			series.filter((s) => !s.tag.includes("isAnimationActive={false}")),
		).toEqual([]);
	});
});
