import { AxiosError, type InternalAxiosRequestConfig } from "axios";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useSessionStore } from "@/store/session-store";
import { guestConfig, portalApi, refreshAccessToken } from "./http-clients";

type Answer = { status: number; data?: unknown };

/** Routes portalApi requests to `answer` and records each request's config. */
function fakeApi(answer: (config: InternalAxiosRequestConfig) => Answer) {
	const calls: InternalAxiosRequestConfig[] = [];
	portalApi.defaults.adapter = async (config: InternalAxiosRequestConfig) => {
		calls.push(config);
		const { status, data = {} } = answer(config);
		const response = { data, status, statusText: "", headers: {}, config };
		if (status >= 400) {
			throw new AxiosError("fail", "ERR_BAD_RESPONSE", config, null, response);
		}
		return response;
	};
	return calls;
}

/** An access token of patient `patientId`; `n` makes each one different. */
const tokenOf = (patientId: number, n: number) =>
	`h.${btoa(JSON.stringify({ tenant_id: 1, patient_id: patientId, n }))}.s`;
const STALE = tokenOf(1, 1);
const FRESH = tokenOf(1, 2);
const REFUSED = { code: 401, data: { error_code: "E-PORTAL-003" } };

const auth = (config: InternalAxiosRequestConfig) =>
	config.headers.Authorization as string | undefined;

const originalAdapter = portalApi.defaults.adapter;

describe("portalApi", () => {
	beforeEach(() => useSessionStore.getState().clear());
	afterEach(() => {
		portalApi.defaults.adapter = originalAdapter;
		vi.restoreAllMocks();
	});

	it("sends the session's access token and the interface language", async () => {
		useSessionStore.getState().setAccessToken("access-1");
		const calls = fakeApi(() => ({ status: 200 }));
		await portalApi.get("/me");
		expect(auth(calls[0])).toBe("Bearer access-1");
		expect(calls[0].headers["Accept-Language"]).toBeTruthy();
		expect(calls[0].withCredentials).toBe(true);
	});

	it("sends a guest token as is, never the session's", async () => {
		useSessionStore.getState().setAccessToken("access-1");
		const calls = fakeApi(() => ({ status: 200 }));
		await portalApi.get("/booking/options", guestConfig("guest-1"));
		expect(auth(calls[0])).toBe("Bearer guest-1");
	});

	it("refreshes once on a 401 and retries with the new token", async () => {
		useSessionStore.getState().setAccessToken(STALE);
		const calls = fakeApi((config) => {
			if (config.url === "/refresh") {
				return { status: 200, data: { data: { access_token: FRESH } } };
			}
			return auth(config) === `Bearer ${FRESH}`
				? { status: 200, data: { ok: true } }
				: { status: 401 };
		});
		const res = await portalApi.get("/documents");
		expect(res.data).toEqual({ ok: true });
		expect(calls.map((c) => c.url)).toEqual([
			"/documents",
			"/refresh",
			"/documents",
		]);
		expect(useSessionStore.getState().accessToken).toBe(FRESH);
	});

	it("ends the session when the API refuses the refresh", async () => {
		useSessionStore.getState().setAccessToken(STALE);
		const calls = fakeApi(() => ({ status: 401, data: REFUSED }));
		await expect(portalApi.get("/invoices")).rejects.toBeInstanceOf(AxiosError);
		expect(calls.map((c) => c.url)).toEqual(["/invoices", "/refresh"]);
		expect(useSessionStore.getState().accessToken).toBeUndefined();
	});

	it("ends the session when the clinic's portal is closed", async () => {
		useSessionStore.getState().setAccessToken(STALE);
		fakeApi((config) =>
			config.url === "/refresh"
				? {
						status: 404,
						data: { code: 404, data: { error_code: "E-PORTAL-001" } },
					}
				: { status: 401, data: REFUSED },
		);
		await expect(portalApi.get("/invoices")).rejects.toBeInstanceOf(AxiosError);
		expect(useSessionStore.getState().accessToken).toBeUndefined();
	});

	it.each([
		["a 502", 502, undefined],
		["a rate limit", 429, { code: 429, data: { error_code: "E-GEN-429" } }],
		["a 404 that isn't the API's", 404, "<html>"],
	])(
		"keeps the session on %s at the refresh, and the request can be sent again",
		async (_, status, data) => {
			useSessionStore.getState().setAccessToken(STALE);
			let down = true;
			fakeApi((config) => {
				if (config.url === "/refresh") {
					return down
						? { status, data }
						: { status: 200, data: { data: { access_token: FRESH } } };
				}
				return auth(config) === `Bearer ${FRESH}`
					? { status: 200, data: { ok: true } }
					: { status: 401, data: REFUSED };
			});
			await expect(portalApi.post("/booking/requests")).rejects.toBeInstanceOf(
				AxiosError,
			);
			expect(useSessionStore.getState().accessToken).toBe(STALE);

			down = false;
			const res = await portalApi.post("/booking/requests");
			expect(res.data).toEqual({ ok: true });
		},
	);

	it("never continues with another patient's token", async () => {
		useSessionStore.getState().setAccessToken(STALE);
		const calls = fakeApi((config) =>
			config.url === "/refresh"
				? { status: 200, data: { data: { access_token: tokenOf(2, 1) } } }
				: { status: 401, data: REFUSED },
		);
		await expect(portalApi.post("/booking/requests")).rejects.toBeInstanceOf(
			AxiosError,
		);
		expect(calls.map((c) => c.url)).toEqual(["/booking/requests", "/refresh"]);
		expect(useSessionStore.getState().accessToken).toBeUndefined();
	});

	it("never refreshes on the sign-in endpoints or a guest request", async () => {
		const calls = fakeApi(() => ({ status: 401 }));
		await expect(portalApi.post("/clinics/sol/verify")).rejects.toBeTruthy();
		await expect(portalApi.post("/login")).rejects.toBeTruthy();
		await expect(
			portalApi.post("/new-patient/requests", {}, guestConfig("guest-1")),
		).rejects.toBeTruthy();
		expect(calls.map((c) => c.url)).not.toContain("/refresh");
	});

	it("shares one refresh between parallel callers", async () => {
		const calls = fakeApi(() => ({
			status: 200,
			data: { data: { access_token: FRESH } },
		}));
		const [a, b] = await Promise.all([
			refreshAccessToken(),
			refreshAccessToken(),
		]);
		expect(a).toEqual({ status: "renewed", token: FRESH });
		expect(b).toEqual(a);
		expect(calls).toHaveLength(1);
	});
});
