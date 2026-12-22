import {
	browserSupportsWebAuthnAutofill,
	startAuthentication,
	WebAuthnAbortService,
} from "@simplewebauthn/browser";
import React from "react";
import { beginPasskeyLogin, loginWithPasskey } from "@/api/passkey-service";
import type { LoginResponse } from "@/types/user-type";

/** The server's challenge lives 5 minutes: ask for a new one before that. */
const RENEW_AFTER_MS = 4.5 * 60 * 1000;
/** Checked against the clock, so a laptop that slept renews on waking up. */
const CHECK_EVERY_MS = 15 * 1000;

/**
 * Passkey autofill (WebAuthn conditional UI): while `enabled`, the browser
 * suggests the user's passkeys in the field marked `autocomplete="… webauthn"`.
 * Nobody asked for it, so everything before the user picks a passkey fails
 * silently; a refused sign-in is reported by the service and autofill starts
 * over. A prompt the user cancels is offered again once with the same challenge. Turning `enabled` off (or unmounting) aborts it, which leaves the
 * browser free for another ceremony: only one can run at a time.
 */
export function usePasskeyAutofill({
	enabled,
	onSuccess,
}: {
	enabled: boolean;
	onSuccess: (session: LoginResponse) => void;
}) {
	// The user picked a passkey and the server is checking it.
	const [signingIn, setSigningIn] = React.useState(false);
	const onSignedIn = React.useEffectEvent(onSuccess);

	React.useEffect(() => {
		if (!enabled) return;
		let disposed = false;
		// Answers of an older round (renewed or stopped meanwhile) are ignored.
		let round = 0;
		let listening = false;
		let renewAt = 0;
		let timer: ReturnType<typeof setInterval> | undefined;

		function stop() {
			round++;
			if (listening) WebAuthnAbortService.cancelCeremony();
			listening = false;
		}

		async function start() {
			stop();
			const current = round;
			// Also after a failure: the next try waits for the next renewal.
			renewAt = Date.now() + RENEW_AFTER_MS;
			const begin = await beginPasskeyLogin(false);
			if (current !== round || !begin.success) return;

			const listen = () => {
				listening = true;
				return startAuthentication({
					optionsJSON: begin.data.options,
					useBrowserAutofill: true,
				});
			};
			let credential: Awaited<ReturnType<typeof startAuthentication>>;
			try {
				credential = await listen().catch((err) => {
					// Only a cancelled prompt, and never one that `stop` aborted.
					const cancelled =
						err instanceof Error && err.name === "NotAllowedError";
					if (current !== round || !cancelled) throw err;
					return listen();
				});
			} catch {
				if (current === round) listening = false;
				return;
			}
			if (current !== round) return;
			listening = false;

			renewAt = Number.POSITIVE_INFINITY;
			setSigningIn(true);
			const res = await loginWithPasskey(begin.data.challenge_id, credential);
			setSigningIn(false);
			if (current !== round) return;
			if (res.success) onSignedIn(res.data);
			else start();
		}

		// A hidden tab asks for nothing; it catches up when it is shown again.
		function startIfDue() {
			if (document.visibilityState !== "hidden" && Date.now() >= renewAt) {
				start();
			}
		}

		browserSupportsWebAuthnAutofill()
			.catch(() => false)
			.then((supported) => {
				if (disposed || !supported) return;
				document.addEventListener("visibilitychange", startIfDue);
				timer = setInterval(startIfDue, CHECK_EVERY_MS);
				startIfDue();
			});

		return () => {
			disposed = true;
			document.removeEventListener("visibilitychange", startIfDue);
			clearInterval(timer);
			stop();
		};
	}, [enabled]);

	return { signingIn };
}
