import { useEffect, useRef } from "react";
import { hasTransientStatus } from "@/lib/billing/sri-documents";

const POLL_INTERVAL_MS = 4000;
const POLL_MAX_DURATION_MS = 2 * 60 * 1000;

/**
 * The SRI works asynchronously (RabbitMQ worker): while any listed document is
 * in a transient status, call `refresh` every few seconds, up to two minutes
 * from the first such load. `refresh` should reload the current page silently;
 * a new identity (page, search or filter changed) restarts the wait.
 */
export function useSriStatusPolling(
	docs: { status: string }[],
	refresh: () => void,
) {
	// The wall-clock start survives re-renders: a local variable would reset
	// every time the list changes and the effect re-runs.
	const startedAtRef = useRef<number | null>(null);
	useEffect(() => {
		if (!hasTransientStatus(docs)) {
			startedAtRef.current = null;
			return;
		}
		if (startedAtRef.current === null) startedAtRef.current = Date.now();
		if (Date.now() - startedAtRef.current >= POLL_MAX_DURATION_MS) return;
		const timeout = setTimeout(refresh, POLL_INTERVAL_MS);
		return () => clearTimeout(timeout);
	}, [docs, refresh]);
}
