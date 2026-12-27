import { waitToRetry } from "@pengi/shared";
import React from "react";
import { isRefusal, refreshAccessToken } from "@/api/http-clients";
import { getMe, logout, type Me } from "@/api/portal-service";
import { useSessionStore } from "@/store/session-store";

export type PortalSession =
	| { status: "loading" }
	| { status: "signed-out" }
	| { status: "ready"; me: Me; logout: () => Promise<void> };

/**
 * The signed-in patient of the clinic at `slug`. Restores the session from
 * the refresh cookie on a reload; every page behind sign-in uses it. While
 * the API can't be reached it keeps trying: only a refusal signs out.
 */
export function usePortalSession(slug: string): PortalSession {
	const accessToken = useSessionStore((s) => s.accessToken);
	const clear = useSessionStore((s) => s.clear);
	const [me, setMe] = React.useState<Me>();
	const [restoring, setRestoring] = React.useState(!accessToken);

	React.useEffect(() => {
		let active = true;
		const restore = async () => {
			for (let failures = 0; active; failures++) {
				if (useSessionStore.getState().accessToken) break;
				const renewal = await refreshAccessToken();
				if (!active) return;
				if (renewal.status !== "unverified") break;
				await waitToRetry(failures);
			}
			if (active) setRestoring(false);
		};
		restore();
		return () => {
			active = false;
		};
	}, []);

	React.useEffect(() => {
		if (!accessToken) return;
		let active = true;
		const load = async () => {
			for (let failures = 0; active; failures++) {
				const res = await getMe();
				if (!active) return;
				// The refresh cookie is shared by every clinic's URL: a session from
				// another clinic must not open this one. Sign out and ask again.
				if (res.success && res.data.clinic.slug === slug) {
					return setMe(res.data);
				}
				if (res.success) return logout().finally(clear);
				if (isRefusal(res)) return clear();
				await waitToRetry(failures);
			}
		};
		load();
		return () => {
			active = false;
		};
	}, [accessToken, clear, slug]);

	const signOut = React.useCallback(async () => {
		await logout();
		clear();
	}, [clear]);

	if (!accessToken && !restoring) return { status: "signed-out" };
	if (!me) return { status: "loading" };
	return { status: "ready", me, logout: signOut };
}
