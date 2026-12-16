import { useCallback, useRef } from "react";

/**
 * Runs an async action at most once at a time: a call made while the
 * previous one is still running is dropped (resolves to undefined). A ref,
 * not state, so a double click in the same tick is caught before React
 * re-renders the disabled button.
 */
export function useSingleFlight() {
	const busy = useRef(false);
	return useCallback(
		async <T>(action: () => Promise<T>): Promise<T | undefined> => {
			if (busy.current) return undefined;
			busy.current = true;
			try {
				return await action();
			} finally {
				busy.current = false;
			}
		},
		[],
	);
}
