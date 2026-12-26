import { useMessageStore } from "@pengi/shared";
import axios, { type InternalAxiosRequestConfig } from "axios";
import { toast } from "sonner";
import { env } from "@/lib/env";
import { MFA_REQUIRED_ERROR } from "@/lib/mfa-required";
import { clearLocalStorageKeepingOffer } from "@/lib/passkey-offer-storage";
import { useSessionStore } from "@/store/session-store";
import { useTokenStore } from "@/store/token-store";
import { useUserStore } from "@/store/user-store";

type RetryableConfig = InternalAxiosRequestConfig & { _retry?: boolean };

// Called when a 401 is received at runtime (token revoked or expired server-side).
// Uses store getState() directly since interceptors run outside React.
let sessionExpiredHandled = false;
export function resetSessionExpiredFlag() {
	sessionExpiredHandled = false;
}
function handleSessionExpired() {
	if (sessionExpiredHandled || !useTokenStore.getState().token) return;
	sessionExpiredHandled = true;

	const messages = useMessageStore.getState().messages;
	toast.error(messages["session.expired"] ?? "Sesión expirada");

	clearLocalStorageKeepingOffer();
	sessionStorage.clear();
	useTokenStore.getState().setToken(undefined);
	useUserStore.getState().clean();
	window.location.href = "/login";
}

export const api = axios.create({
	baseURL: env.VITE_API_URL,
	headers: {
		"Content-Type": "application/json",
	},
});

export const noAuthApi = axios.create({
	baseURL: env.VITE_API_URL,
	headers: {
		"Content-Type": "application/json",
	},
	withCredentials: true,
});

export const apiWithTenant = axios.create({
	baseURL: env.VITE_API_URL,
	headers: {
		"Content-Type": "application/json",
	},
});

apiWithTenant.interceptors.request.use(
	(config) => {
		const token = useTokenStore.getState().token;
		const lang = useMessageStore.getState().lang || "es";
		const tenant = useSessionStore.getState().environment?.tenant_slug;

		if (token) {
			config.headers.Authorization = `Bearer ${token}`;
		}
		config.headers["Accept-Language"] = lang;
		config.headers["X-Tenant-Slug"] = tenant;
		return config;
	},
	(error) => {
		return Promise.reject(error);
	},
);

api.interceptors.request.use(
	(config) => {
		const token = useTokenStore.getState().token;
		const lang = useMessageStore.getState().lang || "es";

		if (token) {
			config.headers.Authorization = `Bearer ${token}`;
		}
		config.headers["Accept-Language"] = lang;
		return config;
	},
	(error) => {
		return Promise.reject(error);
	},
);

noAuthApi.interceptors.request.use(
	(config) => {
		const lang = useMessageStore.getState().lang || "es";
		config.headers["Accept-Language"] = lang;
		return config;
	},
	(error) => {
		return Promise.reject(error);
	},
);

function make401Interceptor(instance: ReturnType<typeof axios.create>) {
	instance.interceptors.response.use(
		(response) => response,
		(error) => {
			const status = error.response?.status;
			const config = error.config as RetryableConfig | undefined;

			if (status === 401) {
				if (config && !config._retry) {
					config._retry = true;
					const rejected = String(config.headers.Authorization ?? "").replace(
						"Bearer ",
						"",
					);
					// Imported lazily because that module imports this one.
					return import("@/lib/session-renewal").then(async (m) => {
						const renewal = await m.renewSession(rejected);
						if (renewal.status === "renewed") {
							config.headers.Authorization = `Bearer ${renewal.token}`;
							return instance(config);
						}
						if (renewal.status === "ended") handleSessionExpired();
						if (renewal.status === "replaced") m.leaveReplacedSession();
						if (renewal.status === "unverified") {
							// Not "unauthorized": the user stays and can try again.
							const messages = useMessageStore.getState().messages;
							error.response.data = {
								...error.response.data,
								message: messages["login.connection_error"],
							};
						}
						return Promise.reject(error);
					});
				}
				handleSessionExpired();
			}

			if (
				status === 403 &&
				error.response?.data?.data?.error_code === MFA_REQUIRED_ERROR
			) {
				// The clinic requires two-step verification: MFARequiredGuard sends
				// the user to enrol and the profile shows one banner. The request
				// never settles, so the service layer doesn't toast each refused
				// call. Only this answer is held: later requests still go out, and
				// succeed once the user has enrolled.
				useSessionStore.getState().setMfaRequired(true);
				return new Promise(() => {});
			}
			if (
				status === 403 &&
				error.response?.data?.data?.error_code === "E-BO-007"
			) {
				useSessionStore.getState().setSubscriptionExpired(true);
			}
			if (
				status === 403 &&
				["E-PERM-002", "E-PERM-003"].includes(
					error.response?.data?.data?.error_code,
				)
			) {
				// Permission or plan feature missing: the stored environment may be
				// stale. Imported lazily because that module imports this one.
				import("@/lib/refresh-environment").then((m) =>
					m.refreshEnvironmentThrottled(),
				);
			}
			return Promise.reject(error);
		},
	);
}

make401Interceptor(api);
make401Interceptor(apiWithTenant);
