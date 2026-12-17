// @ts-check

import { fileURLToPath } from "node:url";
import react from "@astrojs/react";
import tailwindcss from "@tailwindcss/vite";
import { defineConfig, envField, fontProviders } from "astro/config";

// A production build needs every variable; the defaults apply only to
// `astro dev` (they match the dev stack in docker-compose.dev.yaml).
const isBuild = process.argv.includes("build");
const publicUrl = (/** @type {string} */ devDefault) =>
	envField.string({
		context: "client",
		access: "public",
		...(isBuild ? {} : { default: devDefault }),
	});

// https://astro.build/config
export default defineConfig({
	// Canonical and Open Graph URLs (public/sitemap.xml and robots.txt repeat it).
	site: "https://gentoo.pengistudio.com",

	vite: {
		plugins: [tailwindcss()],
		// Without an older Safari in the targets the minifier drops
		// -webkit-backdrop-filter, which Safari 17 and earlier need.
		build: { cssTarget: ["chrome111", "edge111", "firefox114", "safari16"] },
		// The repo root .env is the one env file for every app (see .env.example).
		envDir: fileURLToPath(new URL("../..", import.meta.url)),
	},

	// Every variable the landing reads: import them from "astro:env/client".
	env: {
		schema: {
			PUBLIC_API_URL: publicUrl("http://localhost:8000/api/v1"),
			// The web app, for the "Iniciar sesión" button.
			PUBLIC_APP_URL: publicUrl("http://localhost:3000"),
		},
	},

	integrations: [react()],

	// Downloaded at build time and served from /_astro/, only the weights in use.
	fonts: [
		{
			provider: fontProviders.google(),
			name: "DM Sans",
			cssVariable: "--font-dm-sans",
			weights: [400, 500, 600, 700],
			styles: ["normal"],
			subsets: ["latin"],
			fallbacks: ["system-ui", "sans-serif"],
		},
		{
			provider: fontProviders.google(),
			name: "Manrope",
			cssVariable: "--font-manrope",
			weights: [600, 700, 800],
			styles: ["normal"],
			subsets: ["latin"],
			fallbacks: ["system-ui", "sans-serif"],
		},
	],

	// Astro 7 defaults to "jsx" whitespace handling; keep the HTML as before.
	compressHTML: true,
});
