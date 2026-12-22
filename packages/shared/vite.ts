// Build-time config shared by the Vite apps. Imported only from their
// vite.config.ts, never from app code.

const NODE_MODULES = /[\\/]node_modules[\\/]/;
const FRAMEWORK =
	/[\\/]node_modules[\\/](react|react-dom|react-router|scheduler)[\\/]/;

/**
 * Chunks for `build.rolldownOptions.output.codeSplitting`. Only code every
 * page loads is grouped (`$initial`), libraries apart from app code so they
 * stay cached across deploys. The rest is split by the pages that import it:
 * a group without the tag would load on every page (recharts once did).
 */
export const codeSplitting = {
	groups: [
		{ name: "vendor-react", test: FRAMEWORK, priority: 3 },
		{
			name: "vendor",
			tags: ["$initial" as const],
			test: NODE_MODULES,
			priority: 2,
		},
		{ name: "app", tags: ["$initial" as const], priority: 1 },
	],
};

/**
 * Production HTML that opens the API connection and, on a first visit, starts
 * loading the message catalog alongside the JS instead of after it. Returning
 * visitors have the catalog in localStorage and only revalidate it.
 *
 * `withCredentials` must match the client passed to `initShared`; otherwise
 * the browser doesn't reuse the preload and downloads the catalog twice.
 */
export function earlyMessages({
	apiUrl,
	withCredentials,
}: {
	apiUrl: string | undefined;
	withCredentials: boolean;
}) {
	return {
		name: "pengi-early-messages",
		apply: "build" as const,
		transformIndexHtml() {
			// vite.config.ts already fails a build without the API URL.
			if (!apiUrl) return [];
			const crossorigin = withCredentials ? "use-credentials" : "anonymous";
			// Same URL as getMessages() for the default language.
			const href = JSON.stringify(`${apiUrl}/i18n/messages?lang=es`);
			return [
				{
					tag: "link",
					attrs: {
						rel: "preconnect",
						href: new URL(apiUrl).origin,
						crossorigin,
					},
					injectTo: "head-prepend" as const,
				},
				{
					tag: "script",
					children: `try{if(!localStorage.getItem("messages")){const l=document.createElement("link");l.rel="preload";l.as="fetch";l.crossOrigin="${crossorigin}";l.href=${href};document.head.append(l)}}catch{}`,
					injectTo: "head-prepend" as const,
				},
			];
		},
	};
}
