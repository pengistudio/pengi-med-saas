import { Spinner } from "@pengi/ui";
import { Activity, type ReactNode } from "react";
import { useMessages } from "./use-messages";

/**
 * Loads the UI messages and shows the app once there are texts to show: on a
 * first visit a spinner stands in for a screen full of raw `*keys*`. The app
 * renders hidden meanwhile, so its page chunk loads in parallel.
 */
export function MessagesGate({ children }: { children: ReactNode }) {
	const ready = useMessages();

	return (
		<>
			{!ready && (
				<div className="flex min-h-dvh items-center justify-center">
					<Spinner />
				</div>
			)}
			<Activity mode={ready ? "visible" : "hidden"}>{children}</Activity>
		</>
	);
}
