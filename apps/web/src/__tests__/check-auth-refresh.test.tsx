import { act, screen, waitFor } from "@testing-library/react";
import { type AxiosAdapter, AxiosError, type AxiosResponse } from "axios";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { apiWithTenant, noAuthApi } from "@/api";
import { getMySubscription } from "@/api/subscription-service";
import CheckAuth from "@/contexts/check-auth";
import { useTokenStore } from "@/store/token-store";
import { renderWithProviders } from "@/test/test-wrapper";

const jwt = (exp: number, userId = 1) =>
	`${btoa('{"alg":"none"}')}.${btoa(JSON.stringify({ exp, userId }))}.x`;
const seconds = Math.floor(Date.now() / 1000);
const expired = jwt(seconds - 60);
const fresh = jwt(seconds + 3600);

afterEach(() => {
	vi.useRealTimers();
	sessionStorage.clear();
	useTokenStore.getState().setToken(undefined);
});

/** Another tab wrote `token` (undefined: it signed out) to localStorage. */
const otherTabStored = (token?: string) =>
	localStorage.setItem("token", JSON.stringify({ state: { token } }));

const answer = (
	config: Parameters<AxiosAdapter>[0],
	status: number,
	data: unknown,
) => {
	const response = { status, data, config, headers: {}, statusText: "" };
	if (status < 400) return response as AxiosResponse;
	throw new AxiosError(
		`${status}`,
		undefined,
		config,
		undefined,
		response as AxiosResponse,
	);
};
const refused = (code: string) => ({ data: { error_code: code } });

const renderApp = () =>
	renderWithProviders(
		<MemoryRouter>
			<CheckAuth>
				<input aria-label="FORM" />
			</CheckAuth>
		</MemoryRouter>,
	);

describe("CheckAuth with an expired access token", () => {
	it("refreshes once although its own requests also get a 401", async () => {
		const refresh = vi.fn<AxiosAdapter>(async (config) => {
			await new Promise((resolve) => setTimeout(resolve, 20));
			return {
				status: 200,
				data: { code: 200, data: { token: fresh } },
				config,
				headers: {},
				statusText: "OK",
			};
		});
		noAuthApi.defaults.adapter = refresh;
		const retried = vi.fn();
		apiWithTenant.defaults.adapter = async (config) => {
			const ok = config.headers.Authorization === `Bearer ${fresh}`;
			const response = {
				status: ok ? 200 : 401,
				data: { code: ok ? 200 : 401, data: { days_left: 10 } },
				config,
				headers: {},
				statusText: "",
			} as AxiosResponse;
			if (!ok)
				throw new AxiosError("401", undefined, config, undefined, response);
			retried();
			return response;
		};
		useTokenStore.getState().setToken(expired);

		renderWithProviders(
			<MemoryRouter>
				<CheckAuth>
					<p>APP</p>
				</CheckAuth>
			</MemoryRouter>,
		);

		await waitFor(() => expect(retried).toHaveBeenCalled());
		expect(refresh).toHaveBeenCalledTimes(1);
		expect(useTokenStore.getState().token).toBe(fresh);
		expect(screen.getByText("APP")).toBeDefined();
	});
});

describe("CheckAuth when the renewal gets no session back", () => {
	const refresh = vi.fn<AxiosAdapter>();

	beforeEach(() => {
		refresh.mockReset();
		noAuthApi.defaults.adapter = refresh;
		apiWithTenant.defaults.adapter = async (config) =>
			answer(
				config,
				config.headers.Authorization === `Bearer ${fresh}` ? 200 : 401,
				{
					message: "unauthorized",
					data: { days_left: 10 },
				},
			);
		vi.useFakeTimers();
		useTokenStore.getState().setToken(expired);
	});

	it.each([
		["the API is restarting", 502, ""],
		["it is rate limited", 429, refused("E-RATE-001")],
		["a proxy answers for the API", 403, "<html>"],
	])("keeps the form and tries again when %s", async (_, status, body) => {
		refresh.mockImplementation(async (config) => answer(config, status, body));
		renderApp();
		const form = screen.getByLabelText<HTMLInputElement>("FORM");
		form.value = "typed";
		await act(() => vi.advanceTimersByTimeAsync(1_000));
		expect(useTokenStore.getState().token).toBe(expired);

		refresh.mockImplementation(async (config) =>
			answer(config, 200, { data: { token: fresh } }),
		);
		await act(() => vi.advanceTimersByTimeAsync(10_000));
		expect(useTokenStore.getState().token).toBe(fresh);
		expect(screen.getByLabelText("FORM")).toBe(form);
		expect(form.value).toBe("typed");
	});

	it("tries again as soon as the browser is online", async () => {
		refresh.mockRejectedValue(new AxiosError("Network Error"));
		renderApp();
		await act(() => vi.advanceTimersByTimeAsync(20_000));
		refresh.mockClear();
		window.dispatchEvent(new Event("online"));
		await act(() => vi.advanceTimersByTimeAsync(0));
		expect(refresh).toHaveBeenCalledTimes(1);
		expect(useTokenStore.getState().token).toBe(expired);
	});

	it("tells a request made meanwhile that the API can't be reached", async () => {
		refresh.mockRejectedValue(new AxiosError("Network Error"));
		const res = await getMySubscription();
		expect(res.success).toBe(false);
		expect(res.message).not.toBe("unauthorized");
		expect(useTokenStore.getState().token).toBe(expired);
	});

	it.each([
		["the refresh cookie expired", 400, "E-AUTH-005"],
		["the session was revoked", 401, "E-AUTH-014"],
	])("ends the session when %s", async (_, status, code) => {
		refresh.mockImplementation(async (config) =>
			answer(config, status, refused(code)),
		);
		renderApp();
		await act(() => vi.advanceTimersByTimeAsync(100));
		expect(useTokenStore.getState().token).toBeUndefined();
	});

	it("uses the token another tab already got instead of refreshing", async () => {
		otherTabStored(fresh);
		renderApp();
		await act(() => vi.advanceTimersByTimeAsync(100));
		expect(useTokenStore.getState().token).toBe(fresh);
		expect(refresh).not.toHaveBeenCalled();
	});

	it("ends with the sign-out of another tab", async () => {
		otherTabStored(undefined);
		renderApp();
		await act(() => vi.advanceTimersByTimeAsync(100));
		expect(useTokenStore.getState().token).toBeUndefined();
	});

	it("never takes, nor signs out, the user of another tab", async () => {
		const other = jwt(seconds + 3600, 2);
		// They sign in while this tab's refresh is on its way.
		refresh.mockImplementation(async (config) => {
			otherTabStored(other);
			return answer(config, 200, { data: { token: other } });
		});
		renderApp();
		await act(() => vi.advanceTimersByTimeAsync(100));
		expect(useTokenStore.getState().token).toBe(expired);
		expect(localStorage.getItem("token")).toContain(other);
	});
});
