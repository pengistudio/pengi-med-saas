import {
	browserSupportsWebAuthn,
	platformAuthenticatorIsAvailable,
} from "@simplewebauthn/browser";
import React from "react";
import { getPasskeys } from "@/api/passkey-service";
import {
	isPasskeyOfferDismissed,
	type PendingPasskeyOffer,
	takePasskeyOfferPending,
} from "@/lib/passkey-offer-storage";
import { selectMfaRequired, useSessionStore } from "@/store/session-store";

// Mounted on every page and rarely shown: the dialog and its form load only
// when there is an offer to make.
const PasskeyOfferDialog = React.lazy(() => import("./passkey-offer-dialog"));

/**
 * Offers a passkey on the first screen after a PASSWORD login (the login form
 * leaves the mark; a passkey login does not). Shows only when the browser
 * supports WebAuthn, the device can verify the user itself (fingerprint, face
 * or PIN), the user has no passkey yet and has not silenced the offer on this
 * device. It never blocks navigation, and stays away while
 * the clinic's MFA-required redirect is active.
 */
export function PasskeyOffer() {
	const mfaRequired = useSessionStore(selectMfaRequired);
	const [offer, setOffer] = React.useState<PendingPasskeyOffer>();
	const started = React.useRef(false);

	React.useEffect(() => {
		// Once per page load; the mark is consumed so a reload does not ask again.
		if (started.current) return;
		started.current = true;
		const pending = takePasskeyOfferPending();
		if (
			pending === null ||
			!browserSupportsWebAuthn() ||
			isPasskeyOfferDismissed(pending.userId)
		)
			return;
		check(pending);

		async function check(pending: PendingPasskeyOffer) {
			if (!(await platformAuthenticatorIsAvailable().catch(() => false)))
				return;
			const res = await getPasskeys(false);
			if (res.success && res.data.length === 0) setOffer(pending);
		}
	}, []);

	if (!offer || mfaRequired) return null;
	return (
		<React.Suspense fallback={null}>
			<PasskeyOfferDialog
				userId={offer.userId}
				twoFactor={offer.twoFactor}
				onClose={() => setOffer(undefined)}
			/>
		</React.Suspense>
	);
}
