import { renderHook } from "@testing-library/react";
import { afterAll, expect, it } from "vitest";
import { useMessageStore } from "./message-store";
import { useText } from "./use-text";

const systemZone = process.env.TZ;

afterAll(() => {
	if (systemZone === undefined) delete process.env.TZ;
	else process.env.TZ = systemZone;
});

it("follows the device to another time zone while the app is open", () => {
	useMessageStore.setState({ lang: "en", messages: {} });
	const instant = "2026-11-17T04:30:00Z";
	const format = () =>
		renderHook(() => useText()).result.current.formatDateTime(instant);
	process.env.TZ = "America/Guayaquil";
	expect(format()).toBe("Nov 16, 2026, 11:30 PM");
	process.env.TZ = "Europe/Madrid";
	expect(format()).toBe("Nov 17, 2026, 5:30 AM");
});
