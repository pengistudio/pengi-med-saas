import {
	type CustomAxiosRequestConfig,
	createHttpService,
	type ErrorResponse,
	useMessageStore,
} from "@pengi/shared";
import axios, {
	type AxiosError,
	type AxiosInstance,
	type InternalAxiosRequestConfig,
} from "axios";
import { jwtDecode } from "jwt-decode";
import { env } from "@/lib/env";
import { useSessionStore } from "@/store/session-store";

// Public API root, for the UI messages (initShared).
export const rootApi = axios.create({
	baseURL: env.VITE_API_URL,
	timeout: 10000,
	headers: { "Content-Type": "application/json" },
});

// Everything the portal calls lives under /portal. The refresh token travels
// in an httpOnly cookie, hence withCredentials.
export const portalApi = axios.create({
	baseURL: `${env.VITE_API_URL}/portal`,
	timeout: 20000,
	withCredentials: true,
	headers: { "Content-Type": "application/json" },
});

// The API answers in the interface language, not the browser's.
function sendInterfaceLanguage(client: AxiosInstance) {
	client.interceptors.request.use((config) => {
		config.headers["Accept-Language"] = useMessageStore.getState().lang || "es";
		return config;
	});
}

sendInterfaceLanguage(rootApi);
sendInterfaceLanguage(portalApi);

// Endpoints where a 401 is an answer, not an expired session. Matched on the
// path's end: sign-in lives under /clinics/:slug (…/login, …/new-patient/verify).
const NO_REFRESH = ["/login", "/verify", "/refresh", "/logout"];

const isNoRefresh = (url: string | undefined) => {
	const path = url?.split("?")[0] ?? "";
	return NO_REFRESH.some((suffix) => path.endsWith(suffix));
};

/**
 * Whether the API itself refused the session: 401, or 404 when the clinic's
 * portal is closed. A refusal carries one of the API's error codes; the same
 * status from a proxy doesn't, and says nothing about the session.
 */
export const isRefusal = (res: ErrorResponse) =>
	[401, 404].includes(res.code) && res.data.error_code !== "UNKNOWN";

const isSamePatient = (a: string, b: string) => {
	const [x, y] = [a, b].map((token) =>
		jwtDecode<{ tenant_id?: number; patient_id?: number }>(token),
	);
	return x.tenant_id === y.tenant_id && x.patient_id === y.patient_id;
};

/**
 * - `renewed`: the store holds a new token of the same patient.
 * - `ended`: the API refused, or the refresh cookie is another patient's now
 *   (they signed in from another tab). The store is cleared.
 * - `unverified`: no verdict (offline, timeout, 5xx, 429). The session may
 *   still be good: keep the patient where they are.
 */
export type Renewal =
	| { status: "renewed"; token: string }
	| { status: "ended" }
	| { status: "unverified" };

async function renew(): Promise<Renewal> {
	const { accessToken, setAccessToken, clear } = useSessionStore.getState();
	const res = await createHttpService(portalApi).post<{ access_token: string }>(
		"/refresh",
	);
	if (!res.success && !isRefusal(res)) return { status: "unverified" };
	if (
		!res.success ||
		(accessToken && !isSamePatient(res.data.access_token, accessToken))
	) {
		clear();
		return { status: "ended" };
	}
	setAccessToken(res.data.access_token);
	return { status: "renewed", token: res.data.access_token };
}

let refreshing: Promise<Renewal> | undefined;

/** Trades the refresh cookie for a new access token (one call at a time). */
export function refreshAccessToken(): Promise<Renewal> {
	refreshing ??= renew().finally(() => {
		refreshing = undefined;
	});
	return refreshing;
}

/** A request made with a new patient's guest token instead of the session. */
type GuestFlag = { portalGuest?: boolean };

/**
 * Config for a request with a guest token (new patients, no session): it is
 * sent as is, never swapped for the session's token nor refreshed on a 401.
 */
export function guestConfig(guestToken: string): CustomAxiosRequestConfig {
	const config: CustomAxiosRequestConfig & GuestFlag = {
		headers: { Authorization: `Bearer ${guestToken}` },
		portalGuest: true,
	};
	return config;
}

portalApi.interceptors.request.use((config) => {
	if ((config as GuestFlag).portalGuest) return config;
	const token = useSessionStore.getState().accessToken;
	if (token) config.headers.Authorization = `Bearer ${token}`;
	return config;
});

type Retriable = InternalAxiosRequestConfig &
	GuestFlag & { _retried?: boolean };

// On a 401 try the refresh cookie once; if the API refuses it the session is
// over (the store clears and the page sends the patient back to sign in).
portalApi.interceptors.response.use(undefined, async (error: AxiosError) => {
	const config = error.config as Retriable | undefined;
	if (
		error.response?.status !== 401 ||
		!config ||
		config._retried ||
		config.portalGuest ||
		isNoRefresh(config.url)
	) {
		return Promise.reject(error);
	}
	config._retried = true;
	const renewal = await refreshAccessToken();
	if (renewal.status === "unverified") {
		// Not "unauthorized", and no error code: the patient can try again.
		const { messages } = useMessageStore.getState();
		error.response.data = { message: messages["portal.error.internal"] };
	}
	if (renewal.status !== "renewed") return Promise.reject(error);
	config.headers.Authorization = `Bearer ${renewal.token}`;
	return portalApi(config);
});
