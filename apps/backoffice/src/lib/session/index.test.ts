import { AxiosError, type InternalAxiosRequestConfig } from "axios";
import { afterEach, describe, expect, it } from "vitest";
import { noAuthApi } from "@/api/http-clients";
import { session } from "./index";

const originalAdapter = noAuthApi.defaults.adapter;

/** The refresh endpoint answers `status` with `data` (none: no answer). */
function answer(status?: number, data?: unknown) {
	noAuthApi.defaults.adapter = async (config: InternalAxiosRequestConfig) => {
		throw new AxiosError(
			"fail",
			"ERR",
			config,
			null,
			status
				? { status, data, statusText: "", headers: {}, config }
				: undefined,
		);
	};
}

describe("what ends the session at a refresh", () => {
	afterEach(() => {
		noAuthApi.defaults.adapter = originalAdapter;
		session.store.setState({ status: "anonymous" });
	});

	const statusAfterRestore = async () => {
		session.store.setState({ status: "restoring" });
		session.restore();
		await new Promise((r) => setTimeout(r, 20));
		return session.store.getState().status;
	};

	it("a 401 with the API's error code does", async () => {
		answer(401, { code: 401, data: { error_code: "E-AUTH-012" } });
		expect(await statusAfterRestore()).toBe("anonymous");
	});

	it.each([
		["no answer", undefined, undefined],
		["a 502 from the proxy", 502, "bad gateway"],
		["a 401 that isn't the API's", 401, "<html>"],
		["a rate limit", 429, { code: 429, data: { error_code: "E-GEN-429" } }],
		["an API error", 500, { code: 500, data: { error_code: "E-AUTH-005" } }],
	])("%s doesn't", async (_, status, data) => {
		answer(status, data);
		expect(await statusAfterRestore()).toBe("restoring");
	});
});
