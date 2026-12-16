import React from "react";
import {
	type BillingReadiness,
	getBillingReadiness,
} from "@/api/billing-service";

/**
 * GET /billing/readiness once on mount. `readiness` stays null while loading
 * or when the request fails: callers must not block sending on null (the API
 * still refuses what is not ready).
 */
export function useBillingReadiness() {
	const [readiness, setReadiness] = React.useState<BillingReadiness | null>(
		null,
	);

	const reload = React.useCallback(
		() =>
			getBillingReadiness().then((res) => {
				setReadiness(res.success ? res.data : null);
			}),
		[],
	);

	React.useEffect(() => {
		reload();
	}, [reload]);

	return { readiness, reload };
}
