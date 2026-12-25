import { screen, waitFor } from "@testing-library/react";
import { type AxiosAdapter, AxiosError, type AxiosResponse } from "axios";
import { MemoryRouter } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { apiWithTenant, noAuthApi } from "@/api";
import CheckAuth from "@/contexts/check-auth";
import { useTokenStore } from "@/store/token-store";
import { renderWithProviders } from "@/test/test-wrapper";

const jwt = (exp: number) =>
	`${btoa('{"alg":"none"}')}.${btoa(JSON.stringify({ exp }))}.x`;
const seconds = Math.floor(Date.now() / 1000);
const expired = jwt(seconds - 60);
const fresh = jwt(seconds + 3600);

afterEach(() => useTokenStore.getState().setToken(undefined));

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
