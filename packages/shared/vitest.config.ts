import react from "@vitejs/plugin-react";
import { configDefaults, defineConfig } from "vitest/config";

// They set process.env.TZ, which a thread ignores.
const needsProcess = [
	"src/i18n/date-only.test.ts",
	"src/i18n/use-text-time-zone.test.ts",
];

export default defineConfig({
	plugins: [react()],
	test: {
		environment: "jsdom",
		globals: true,
		setupFiles: ["./src/test/setup.ts"],
		projects: [
			{
				extends: true,
				test: {
					name: "shared",
					// Isolated per file like the default `forks`, but several times
					// faster: most of the time was spent re-importing the same modules.
					pool: "vmThreads",
					include: ["src/**/*.{test,spec}.{ts,tsx}"],
					exclude: [...configDefaults.exclude, ...needsProcess],
				},
			},
			{
				extends: true,
				test: { name: "shared-forks", pool: "forks", include: needsProcess },
			},
		],
	},
});
