import { type JwtPayload, jwtDecode } from "jwt-decode";
import { refreshToken } from "@/api/auth-service";
import { ONE_SECOND } from "@/lib/constants";
import { useTokenStore } from "@/store/token-store";

/** The access token is renewed this long before it expires. */
export const REFRESH_BUFFER_MS = 60_000;

/**
 * - `renewed`: the token store holds a valid token.
 * - `ended`: the API refused the refresh, or the user signed out in another tab.
 * - `replaced`: another user signed in from another tab; the refresh cookie and
 *   localStorage are theirs now, so this tab must leave without touching them.
 * - `unverified`: no verdict (offline, timeout, 5xx, 429). The session may
 *   still be good: keep the user where they are and try again.
 */
export type Renewal =
	| { status: "renewed"; token: string }
	| { status: "ended"; errorCode?: string }
	| { status: "replaced" }
	| { status: "unverified" };

type AccessToken = JwtPayload & { userId?: number };

const isSameUser = (a: string, b: string) =>
	jwtDecode<AccessToken>(a).userId === jwtDecode<AccessToken>(b).userId;

const isValid = (token: string) =>
	(jwtDecode<AccessToken>(token).exp ?? 0) * ONE_SECOND - Date.now() >
	REFRESH_BUFFER_MS;

/** The token in localStorage: null after a sign-out, undefined if unreadable. */
function storedToken(): string | null | undefined {
	try {
		const raw = localStorage.getItem("token");
		return raw === null ? undefined : (JSON.parse(raw).state?.token ?? null);
	} catch {
		return undefined;
	}
}

/** What another tab did to the session `current` belongs to, if anything. */
function changedElsewhere(current: string): Renewal | undefined {
	const stored = storedToken();
	if (stored === undefined || stored === current) return undefined;
	if (stored === null) return { status: "ended" };
	if (!isSameUser(stored, current)) return { status: "replaced" };
	if (!isValid(stored)) return undefined;
	useTokenStore.getState().setToken(stored);
	return { status: "renewed", token: stored };
}

async function renew(rejected: string | undefined): Promise<Renewal> {
	const current = useTokenStore.getState().token;
	if (!current) return { status: "ended" };
	// Renewed while the rejected request was in flight.
	if (rejected && rejected !== current && isValid(current)) {
		return { status: "renewed", token: current };
	}
	const before = changedElsewhere(current);
	if (before) return before;

	const res = await refreshToken();
	// A sign-out or sign-in in another tab during the request wins over it.
	const after = changedElsewhere(current);
	if (after) return after;

	if (!res.success) {
		// A refusal carries one of the API's error codes. The same status from a
		// proxy doesn't, and says nothing about the session. 400 is the API's
		// answer to a missing or expired refresh cookie.
		const refused =
			[400, 401, 403].includes(res.code) && res.data.error_code !== "UNKNOWN";
		return refused
			? { status: "ended", errorCode: res.data.error_code }
			: { status: "unverified" };
	}
	const token = res.data?.token;
	if (!token) return { status: "unverified" };
	if (!isSameUser(token, current)) return { status: "replaced" };
	useTokenStore.getState().setToken(token);
	return { status: "renewed", token };
}

let pending: Promise<Renewal> | null = null;

/**
 * The only way to renew the session. The refresh token rotates on use and the
 * API takes a second request with the same one as theft and revokes the
 * session, so there is one renewal at a time: per tab, and across tabs where
 * the browser has Web Locks. `rejected` is the access token that got a 401.
 */
export function renewSession(rejected?: string): Promise<Renewal> {
	const run = () => renew(rejected);
	pending ??= Promise.resolve(
		navigator.locks ? navigator.locks.request("session-renewal", run) : run(),
	).finally(() => {
		pending = null;
	});
	return pending;
}

/** For `replaced`: drops only what belongs to this tab. */
export function leaveReplacedSession() {
	sessionStorage.clear();
	window.location.href = "/login";
}
