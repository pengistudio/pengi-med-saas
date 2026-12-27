const RETRY_MIN_MS = 2_000;
const RETRY_MAX_MS = 30_000;

/**
 * Waits before trying again something the API gave no answer to: 2 s after the
 * first failure, doubling up to 30 s, or until the browser is back online.
 * `failures` counts the earlier ones (0 the first time).
 */
export function waitToRetry(failures: number): Promise<void> {
	// Up to 50% more, so open pages don't all come back at once.
	const delay =
		Math.min(RETRY_MIN_MS * 2 ** failures, RETRY_MAX_MS) *
		(1 + Math.random() / 2);
	return new Promise((resolve) => {
		const done = () => {
			clearTimeout(timer);
			window.removeEventListener("online", done);
			resolve();
		};
		const timer = setTimeout(done, delay);
		window.addEventListener("online", done);
	});
}
