import path from "node:path";
import react from "@vitejs/plugin-react";
import { configDefaults, defineConfig } from "vitest/config";

// These need their own process: they replace window.location, which a vm
// context doesn't allow, or set process.env.TZ, which a thread ignores.
const needsProcess = [
	"src/__tests__/exam-result-item.test.tsx",
	"src/__tests__/medical-certificate-rest-dates.test.tsx",
	"src/__tests__/mfa-required.test.tsx",
	"src/__tests__/refresh-environment.test.tsx",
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
					name: "web",
					// Isolated per file like the default `forks`, but several times
					// faster: most of the time was spent re-importing the same modules.
					pool: "vmThreads",
					include: ["src/**/*.{test,spec}.{ts,tsx}"],
					exclude: [...configDefaults.exclude, ...needsProcess],
				},
			},
			{
				extends: true,
				test: { name: "web-forks", pool: "forks", include: needsProcess },
			},
		],
	},
	resolve: {
		alias: { "@": path.resolve(import.meta.dirname, "./src") },
	},
});
