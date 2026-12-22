import type { AuthenticationResponseJSON } from "@simplewebauthn/browser";
import { AxiosError, type InternalAxiosRequestConfig } from "axios";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));
vi.mock("sonner", () => ({ toast }));

import { noAuthApi } from "@/api";
import { userLogin, userLoginTwoFactor } from "@/api/auth-service";
import { loginWithPasskey } from "@/api/passkey-service";

const adapter = noAuthApi.defaults.adapter;

/** Every request gets this envelope back, like the API would answer. */
function answer(status: number, message: string) {
	noAuthApi.defaults.adapter = async (config: InternalAxiosRequestConfig) => {
		const response = {
			data: { code: status, message, data: null },
			status,
			statusText: "",
			headers: {},
			config,
		};
		if (status < 400) return response;
		throw new AxiosError("failed", undefined, config, null, response);
	};
}

const signIns = {
	password: () => userLogin({ user_name: "doctor", password: "password123" }),
	"two-factor": () => userLoginTwoFactor("mfa", "123456"),
	passkey: () =>
		loginWithPasskey("c1", { id: "cred" } as AuthenticationResponseJSON),
};

describe("sign-in toasts", () => {
	beforeEach(() => vi.clearAllMocks());
	afterEach(() => {
		noAuthApi.defaults.adapter = adapter;
	});

	it.each(Object.entries(signIns))(
		"a %s sign-in shows none",
		async (_, run) => {
			answer(200, "Sesión iniciada correctamente");
			const res = await run();

			expect(res.success).toBe(true);
			expect(toast.success).not.toHaveBeenCalled();
			expect(toast.error).not.toHaveBeenCalled();
		},
	);

	it("leaves a failed password sign-in to the form", async () => {
		answer(401, "Usuario o contraseña incorrectos");
		const res = await signIns.password();

		expect(res).toMatchObject({
			success: false,
			message: "Usuario o contraseña incorrectos",
		});
		expect(toast.error).not.toHaveBeenCalled();
	});

	it.each(["two-factor", "passkey"] as const)(
		"reports a failed %s sign-in",
		async (method) => {
			answer(401, "No se pudo verificar");
			await signIns[method]();

			expect(toast.error).toHaveBeenCalledExactlyOnceWith(
				"No se pudo verificar",
			);
		},
	);
});
