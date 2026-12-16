import path from "node:path";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

export default defineConfig({
	plugins: [react()],
	test: {
		environment: "jsdom",
		// Isolated per file like the default `forks`, but several times faster:
		// most of the time was spent re-importing the same modules.
		pool: "vmThreads",
		globals: true,
		setupFiles: ["./src/test/setup.ts"],
		include: ["src/**/*.{test,spec}.{ts,tsx}"],
	},
	resolve: {
		alias: { "@": path.resolve(import.meta.dirname, "./src") },
	},
});
