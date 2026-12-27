import axios, { AxiosError, type InternalAxiosRequestConfig } from "axios";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { AuthGateway } from "./session";
import { createSession } from "./session";

/** An access token of admin `userId`; `n` makes each one different. */
const tokenOf = (userId: number, n: number) =>
	`h.${btoa(JSON.stringify({ userId, n }))}.s`;

/** Fake auth API: refresh succeeds while `cookie` is valid and it is up. */
function fakeGateway(opts: { cookie: boolean; down?: boolean }) {
	const calls = { refresh: 0, login: 0, logout: 0 };
	let issued = 0;
	const gateway: AuthGateway = {
		login: async (creds) => {
			calls.login++;
			if (creds.password !== "right") return { kind: "failed" };
			opts.cookie = true;
			return { kind: "session", token: `access-${++issued}` };
		},
		refresh: async () => {
			calls.refresh++;
			await new Promise((r) => setTimeout(r, 5));
			if (opts.down) return { kind: "unverified" };
			return opts.cookie
				? { kind: "renewed", token: `access-${++issued}` }
				: { kind: "refused" };
		},
		logout: async () => {
			calls.logout++;
			opts.cookie = false;
		},
	};
	return { gateway, calls };
}

/**
 * An axios client whose "server" accepts only `validToken` and records the
 * Authorization header of every request it receives.
 */
function fakeApi(valid: { token: string }) {
	const seen: (string | undefined)[] = [];
	const client = axios.create({
		adapter: async (config: InternalAxiosRequestConfig) => {
			const auth = config.headers.Authorization as string | undefined;
			seen.push(auth);
			const response = {
				data: { ok: true },
				status: 200,
				statusText: "OK",
				headers: {},
				config,
			};
			if (auth !== `Bearer ${valid.token}`) {
				throw new AxiosError("401", "ERR_BAD_REQUEST", config, null, {
					...response,
					status: 401,
					statusText: "Unauthorized",
				});
			}
			return response;
		},
	});
	return { client, seen };
}

describe("session", () => {
	it("restores from the refresh cookie and authorizes requests", async () => {
		const { gateway } = fakeGateway({ cookie: true });
		const session = createSession(gateway);
		const api = fakeApi({ token: "access-1" });
		session.attach(api.client);

		await session.restore();

		expect(session.store.getState().status).toBe("authenticated");
		await expect(api.client.get("/plans")).resolves.toMatchObject({
			status: 200,
		});
		expect(api.seen).toEqual(["Bearer access-1"]);
	});

	it("without a refresh cookie, restores to anonymous (not expired)", async () => {
		const { gateway } = fakeGateway({ cookie: false });
		const session = createSession(gateway);

		await session.restore();

		expect(session.store.getState()).toMatchObject({
			status: "anonymous",
			expired: false,
		});
	});

	it("refreshes once for concurrent 401s and retries every request", async () => {
		const { gateway, calls } = fakeGateway({ cookie: true });
		const session = createSession(gateway);
		const valid = { token: "access-1" };
		const api = fakeApi(valid);
		session.attach(api.client);
		await session.restore();
		valid.token = "access-2"; // the server now rejects access-1

		const results = await Promise.all(
			Array.from({ length: 5 }, () => api.client.get("/plans")),
		);

		expect(results.every((r) => r.status === 200)).toBe(true);
		expect(calls.refresh).toBe(2); // one on restore, one for the five 401s
		expect(session.store.getState().status).toBe("authenticated");
	});

	it("when the API refuses the refresh, the session expires and requests are rejected", async () => {
		const opts = { cookie: true };
		const { gateway } = fakeGateway(opts);
		const session = createSession(gateway);
		const valid = { token: "access-1" };
		const api = fakeApi(valid);
		session.attach(api.client);
		await session.restore();
		valid.token = "nobody-has-this";
		opts.cookie = false;

		const results = await Promise.allSettled([
			api.client.get("/plans"),
			api.client.get("/roles"),
		]);

		expect(results.every((r) => r.status === "rejected")).toBe(true);
		expect(session.store.getState()).toMatchObject({
			status: "anonymous",
			expired: true,
			token: undefined,
		});
	});

	it("without a verdict, keeps the session and the request can be sent again", async () => {
		const opts = { cookie: true, down: false };
		const { gateway } = fakeGateway(opts);
		const session = createSession(gateway);
		const valid = { token: "access-1" };
		const api = fakeApi(valid);
		session.attach(api.client);
		await session.restore();
		valid.token = "access-2";
		opts.down = true;

		await expect(api.client.post("/plans")).rejects.toBeInstanceOf(AxiosError);
		expect(session.store.getState().status).toBe("authenticated");

		opts.down = false;
		await expect(api.client.post("/plans")).resolves.toMatchObject({
			status: 200,
		});
	});

	it("never continues with another admin's token", async () => {
		const { gateway } = fakeGateway({ cookie: true });
		const tokens = [tokenOf(1, 1), tokenOf(2, 1)];
		gateway.refresh = async () => ({
			kind: "renewed",
			token: tokens.shift() ?? "",
		});
		const session = createSession(gateway);
		const api = fakeApi({ token: tokenOf(2, 1) });
		session.attach(api.client);
		await session.restore();

		await expect(api.client.post("/plans")).rejects.toBeInstanceOf(AxiosError);

		expect(api.seen).toEqual([`Bearer ${tokenOf(1, 1)}`]);
		expect(session.store.getState()).toMatchObject({
			status: "anonymous",
			token: undefined,
		});
	});

	describe("restoring while the API can't be reached", () => {
		afterEach(() => vi.useRealTimers());

		it("keeps trying, and at once when the browser is back online", async () => {
			vi.useFakeTimers();
			const opts = { cookie: true, down: true };
			const { gateway, calls } = fakeGateway(opts);
			const session = createSession(gateway);
			const restored = session.restore();

			await vi.advanceTimersByTimeAsync(3_100);
			expect(calls.refresh).toBe(2);
			expect(session.store.getState().status).toBe("restoring");

			opts.down = false;
			window.dispatchEvent(new Event("online"));
			await vi.advanceTimersByTimeAsync(10);
			await restored;
			expect(session.store.getState().status).toBe("authenticated");
		});

		it("stops once the admin signs in", async () => {
			vi.useFakeTimers();
			const opts = { cookie: true, down: true };
			const { gateway, calls } = fakeGateway(opts);
			const session = createSession(gateway);
			session.restore();
			await vi.advanceTimersByTimeAsync(10);

			session.establish("signed-in");
			opts.down = false;
			await vi.advanceTimersByTimeAsync(60_000);

			expect(calls.refresh).toBe(1);
			expect(session.store.getState().token).toBe("signed-in");
		});
	});

	it("logs in and out", async () => {
		const { gateway, calls } = fakeGateway({ cookie: false });
		const session = createSession(gateway);
		await session.restore();

		expect(
			await session.login({ user_name: "admin", password: "wrong" }),
		).toEqual({ kind: "failed" });
		expect(session.store.getState().status).toBe("anonymous");

		expect(
			(await session.login({ user_name: "admin", password: "right" })).kind,
		).toBe("session");
		expect(session.store.getState().status).toBe("authenticated");

		await session.logout();
		expect(calls.logout).toBe(1);
		expect(session.store.getState()).toMatchObject({
			status: "anonymous",
			expired: false,
			token: undefined,
		});
	});
});
