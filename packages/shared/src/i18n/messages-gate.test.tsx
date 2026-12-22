import { act, render, screen } from "@testing-library/react";
import axios, { type AxiosResponse } from "axios";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { initShared } from "..";
import { LanguageProvider } from "./language-context";
import { useMessageStore } from "./message-store";
import { MessagesGate } from "./messages-gate";
import { useText } from "./use-text";

vi.mock("sonner", () => ({ toast: { error: vi.fn(), success: vi.fn() } }));

/** The API answers only when the test says so. */
function pendingApi() {
	const { promise, resolve, reject } = Promise.withResolvers<AxiosResponse>();
	initShared({ client: axios.create({ adapter: () => promise }) });
	return {
		send: (messages: Record<string, string>) =>
			act(async () =>
				resolve({ status: 200, data: { data: messages } } as AxiosResponse),
			),
		fail: () => act(async () => reject(new Error("down"))),
	};
}

function Title() {
	return <h1>{useText().textGet("login.title")}</h1>;
}

const renderApp = () =>
	render(
		<LanguageProvider>
			<MessagesGate>
				<Title />
			</MessagesGate>
		</LanguageProvider>,
	);

describe("MessagesGate", () => {
	beforeEach(() => {
		useMessageStore.setState({ messages: {}, etag: undefined, lang: "es" });
	});

	it("hides the app until its texts arrive", async () => {
		const api = pendingApi();
		renderApp();
		await act(async () => {});
		expect(screen.queryByRole("heading")).toBeNull();

		await api.send({ "login.title": "Ingresar" });
		expect(screen.getByRole("heading")).toBeVisible();
		expect(screen.getByRole("heading")).toHaveTextContent("Ingresar");
	});

	it("shows the app right away with cached texts", async () => {
		useMessageStore.setState({ messages: { "login.title": "Ingresar" } });
		const api = pendingApi();
		renderApp();
		expect(screen.getByRole("heading")).toHaveTextContent("Ingresar");
		await api.send({ "login.title": "Ingresar" });
	});

	it("still opens the app when the texts can't be loaded", async () => {
		const api = pendingApi();
		renderApp();
		await api.fail();
		expect(screen.getByRole("heading")).toBeVisible();
	});
});
