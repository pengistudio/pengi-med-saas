import { browserSupportsWebAuthn } from "@simplewebauthn/browser";
import React from "react";
import { getPasskeys } from "@/api/passkey-service";
import {
	isPasskeyOfferDismissed,
	takePasskeyOfferPending,
} from "@/lib/passkey-offer-storage";
import { selectMfaRequired, useSessionStore } from "@/store/session-store";

// Mounted on every page and rarely shown: the dialog and its form load only
// when there is an offer to make.
const PasskeyOfferDialog = React.lazy(() => import("./passkey-offer-dialog"));

/**
 * Offers a passkey on the first screen after a PASSWORD login (the login form
 * leaves the mark; a passkey login does not). Shows only when the browser
 * supports WebAuthn, the user has no passkey yet and has not chosen "don't
 * ask again" on this device. It never blocks navigation, and stays away while
 * the clinic's MFA-required redirect is active.
 */
export function PasskeyOffer() {
	const mfaRequired = useSessionStore(selectMfaRequired);
	const [userId, setUserId] = React.useState<number>();
	const started = React.useRef(false);

	React.useEffect(() => {
		// Once per page load; the mark is consumed so a reload does not ask again.
		if (started.current) return;
		started.current = true;
		const id = takePasskeyOfferPending();
		if (
			id === null ||
			!browserSupportsWebAuthn() ||
			isPasskeyOfferDismissed(id)
		)
			return;
		getPasskeys(false).then((res) => {
			if (res.success && res.data.length === 0) setUserId(id);
		});
	}, []);

	if (userId === undefined || mfaRequired) return null;
	return (
		<React.Suspense fallback={null}>
			<PasskeyOfferDialog
				userId={userId}
				onClose={() => setUserId(undefined)}
			/>
		</React.Suspense>
	);
}
