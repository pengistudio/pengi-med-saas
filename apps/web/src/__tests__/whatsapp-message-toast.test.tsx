import { act, renderHook } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { Notification } from "@/api/notification-service";
import { useWhatsAppMessageAlerts } from "@/hooks/use-whatsapp-message-alerts";

const message = vi.hoisted(() => vi.fn());
vi.mock("sonner", () => ({ toast: { message } }));
vi.mock("@/lib/notification-sound", () => ({ playNotificationSound: vi.fn() }));
vi.mock("@pengi/shared", () => ({
	useText: () => ({ textGet: (key: string) => key }),
}));

const notification = (params: Record<string, unknown>) =>
	({
		ID: 1,
		CreatedAt: "2026-10-05T10:00:00Z",
		UpdatedAt: "2026-10-05T10:00:00Z",
		type: "whatsapp.message",
		params,
		action_url: "/whatsapp?c=7",
	}) as unknown as Notification;

describe("useWhatsAppMessageAlerts", () => {
	beforeEach(() => message.mockClear());

	it("announces who wrote without showing what they wrote", () => {
		const { result } = renderHook(() => useWhatsAppMessageAlerts(), {
			wrapper: MemoryRouter,
		});
		act(() => result.current([]));
		act(() =>
			result.current([
				notification({ name: "Ana", preview: "Tengo fiebre", count: 1 }),
			]),
		);
		expect(message).toHaveBeenCalledTimes(1);
		const [title, options] = message.mock.calls[0];
		expect(title).toBe("Ana");
		expect(options.description).toBe("whatsapp.alert.new_message");
		expect(JSON.stringify(message.mock.calls)).not.toContain("Tengo fiebre");
	});
});
