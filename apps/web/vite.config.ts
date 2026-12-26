import path from "node:path";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig, loadEnv } from "vite";
import { codeSplitting, earlyMessages } from "../../packages/shared/vite.ts";

// The repo root .env is the one env file for every app (see .env.example).
const envDir = path.resolve(import.meta.dirname, "../..");
// A production build can't fall back to the dev defaults in src/lib/env.ts.
const requiredInBuild = ["VITE_API_URL"];

// https://vite.dev/config/
export default defineConfig(({ command, mode }) => {
	const env = loadEnv(mode, envDir, "VITE_");
	if (command === "build") {
		const missing = requiredInBuild.filter((name) => !env[name]);
		if (missing.length > 0) {
			throw new Error(
				`Missing ${missing.join(", ")} for the build (see .env.example)`,
			);
		}
	}

	return {
		envDir,
		plugins: [
			react(),
			tailwindcss(),
			// Credentials as in the client main.tsx passes to initShared.
			earlyMessages({ apiUrl: env.VITE_API_URL, withCredentials: true }),
		],
		resolve: {
			alias: {
				"@": path.resolve(import.meta.dirname, "./src"),
			},
		},
		build: {
			rolldownOptions: {
				output: {
					codeSplitting,
					// The pdf.js worker ships as .mjs, which nginx serves as
					// application/octet-stream: the browser then refuses to run it and
					// no PDF opens. As .js it also gets the long cache and compression.
					assetFileNames: ({ names }) =>
						names.some((name) => name.endsWith(".mjs"))
							? "assets/[name]-[hash].js"
							: "assets/[name]-[hash][extname]",
				},
			},
		},
	};
});
