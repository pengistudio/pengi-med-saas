import { useText } from "@pengi/shared";
import { useToast } from "@pengi/ui";
import { type JwtPayload, jwtDecode } from "jwt-decode";
import React from "react";
import { useLocation, useNavigate } from "react-router";
import { getMySubscription } from "@/api/subscription-service";
import useAuth from "@/hooks/use-auth";
import { ONE_SECOND } from "@/lib/constants";
import {
	leaveReplacedSession,
	REFRESH_BUFFER_MS,
	renewSession,
} from "@/lib/session-renewal";
import {
	selectSetSubscriptionGraceDaysLeft,
	useSessionStore,
} from "@/store/session-store";

type Props = {
	children?: React.ReactNode;
};

const RETRY_MIN_MS = 2_000;
const RETRY_MAX_MS = 30_000;

const CheckAuth = (props: Props) => {
	const { children } = props;
	const { token, logout } = useAuth();
	const { textGet } = useText();
	const { infoToast } = useToast();
	const navigate = useNavigate();
	const { pathname } = useLocation();
	const setGraceDaysLeft = useSessionStore(selectSetSubscriptionGraceDaysLeft);

	const decoded = React.useMemo(() => {
		return token ? jwtDecode<JwtPayload>(token) : undefined;
	}, [token]);

	const endSession = (errorCode?: string) => {
		const description =
			errorCode === "E-AUTH-013"
				? textGet("auth.refresh.reused")
				: errorCode === "E-AUTH-014"
					? textGet("auth.refresh.revoked")
					: textGet("session.expired");

		infoToast(textGet("session.expired.title"), { description });

		logout();
		navigate("/login");
	};
	// Latest callback without restarting the renewal schedule on every render.
	const endSessionRef = React.useRef(endSession);
	React.useEffect(() => {
		endSessionRef.current = endSession;
	});

	// Renew silently before the token expires. Without a verdict from the API
	// the user stays on the page: try again with backoff, or as soon as the
	// browser is back online.
	React.useEffect(() => {
		if (!decoded?.exp) return;

		let stopped = false;
		let failures = 0;
		let timer: ReturnType<typeof setTimeout>;

		const run = async () => {
			const renewal = await renewSession();
			if (stopped) return;
			if (renewal.status === "ended") endSessionRef.current(renewal.errorCode);
			if (renewal.status === "replaced") leaveReplacedSession();
			if (renewal.status === "unverified") {
				const delay = Math.min(RETRY_MIN_MS * 2 ** failures, RETRY_MAX_MS);
				failures++;
				// Up to 50% more, so a clinic's tabs don't all come back at once.
				timer = setTimeout(run, delay * (1 + Math.random() / 2));
			}
		};
		const onOnline = () => {
			if (failures === 0) return;
			clearTimeout(timer);
			run();
		};

		timer = setTimeout(
			run,
			Math.max(0, decoded.exp * ONE_SECOND - Date.now() - REFRESH_BUFFER_MS),
		);
		window.addEventListener("online", onOnline);
		return () => {
			stopped = true;
			clearTimeout(timer);
			window.removeEventListener("online", onOnline);
		};
	}, [decoded]);

	// Redirect to login if no token
	React.useEffect(() => {
		if (!token) {
			navigate("/login");
		}
	}, [navigate, token]);

	const GRACE_PERIOD_DAYS = 3;

	// Check subscription grace period on load
	React.useEffect(() => {
		if (!token) return;
		getMySubscription().then((res) => {
			if (!res.success) return;
			const { days_left } = res.data;
			if (days_left < -GRACE_PERIOD_DAYS && pathname !== "/subscription") {
				navigate("/subscription");
				return;
			}
			// Only store grace days when within the grace window (-3 to 0)
			setGraceDaysLeft(
				days_left < 0 && days_left >= -GRACE_PERIOD_DAYS ? days_left : 0,
			);
		});
	}, [token, navigate, pathname, setGraceDaysLeft]);

	// Don't mount protected children at all without a token — otherwise
	// they fire their own data-fetching effects (unauthenticated) in the
	// same render pass, before the redirect-to-login effect above runs.
	if (!token) return null;

	return <>{children}</>;
};

export default CheckAuth;
