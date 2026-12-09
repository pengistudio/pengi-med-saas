import path from "node:path";
import react from "@vitejs/plugin-react";
import { configDefaults, defineConfig } from "vitest/config";

// They replace window.location, which a vm context doesn't allow.
const stubsLocation = [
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
					exclude: [...configDefaults.exclude, ...stubsLocation],
				},
			},
			{
				extends: true,
				test: { name: "web-forks", pool: "forks", include: stubsLocation },
			},
		],
	},
	resolve: {
		alias: { "@": path.resolve(import.meta.dirname, "./src") },
	},
});
