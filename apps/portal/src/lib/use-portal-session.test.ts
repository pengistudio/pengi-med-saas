import { act, renderHook } from "@testing-library/react";
import { AxiosError, type InternalAxiosRequestConfig } from "axios";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { portalApi } from "@/api/http-clients";
import { useSessionStore } from "@/store/session-store";
import { usePortalSession } from "./use-portal-session";

const originalAdapter = portalApi.defaults.adapter;
const OK = {
	"/refresh": { access_token: "access-1" },
	"/me": { clinic: { slug: "sol" } },
};
const REFUSED = { code: 401, data: { error_code: "E-PORTAL-003" } };

/** The API answers normally except the urls in `failing`. */
function fakeApi(failing: Record<string, { status: number; data?: unknown }>) {
	portalApi.defaults.adapter = async (config: InternalAxiosRequestConfig) => {
		const url = config.url as keyof typeof OK;
		const base = { statusText: "", headers: {}, config };
		if (failing[url]) {
			const response = { ...base, data: undefined, ...failing[url] };
			throw new AxiosError("fail", "ERR", config, null, response);
		}
		return { ...base, status: 200, data: { data: OK[url] } };
	};
}

const tick = (ms: number) =>
	act(async () => {
		await vi.advanceTimersByTimeAsync(ms);
	});

describe("usePortalSession", () => {
	beforeEach(() => {
		vi.useFakeTimers();
		useSessionStore.getState().clear();
	});
	afterEach(() => {
		portalApi.defaults.adapter = originalAdapter;
		vi.useRealTimers();
	});

	it.each(["/refresh", "/me"])(
		"keeps loading while %s can't be reached, then opens the session",
		async (url) => {
			const failing: Parameters<typeof fakeApi>[0] = { [url]: { status: 502 } };
			fakeApi(failing);
			const { result } = renderHook(() => usePortalSession("sol"));
			await tick(3_100);
			expect(result.current.status).toBe("loading");

			delete failing[url];
			window.dispatchEvent(new Event("online"));
			await tick(10);
			expect(result.current.status).toBe("ready");
		},
	);

	it("signs out when the API refuses the refresh", async () => {
		fakeApi({ "/refresh": { status: 401, data: REFUSED } });
		const { result } = renderHook(() => usePortalSession("sol"));
		await tick(10);
		expect(result.current.status).toBe("signed-out");
	});

	it("signs out when the clinic's portal is closed", async () => {
		fakeApi({
			"/me": {
				status: 404,
				data: { code: 404, data: { error_code: "E-PORTAL-001" } },
			},
		});
		const { result } = renderHook(() => usePortalSession("sol"));
		await tick(10);
		expect(result.current.status).toBe("signed-out");
	});
});
