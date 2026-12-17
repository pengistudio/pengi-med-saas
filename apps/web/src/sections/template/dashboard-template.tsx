import { SelectLanguage, useText } from "@pengi/shared";
import {
	AppShell,
	Avatar,
	AvatarFallback,
	AvatarImage,
	Button,
	Card,
	CardContent,
	CardDescription,
	CardHeader,
	CardTitle,
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuGroup,
	DropdownMenuItem,
	DropdownMenuLabel,
	DropdownMenuSeparator,
	DropdownMenuTrigger,
	Illustration,
} from "@pengi/ui";
import {
	AlertTriangle,
	Bug,
	CreditCard,
	HelpCircle,
	Mail,
	MessageCircle,
	Power,
} from "lucide-react";
import {
	Suspense,
	useCallback,
	useEffect,
	useMemo,
	useRef,
	useState,
} from "react";
import { Outlet, useLocation, useNavigate } from "react-router";
import { getPendingReviewCount } from "@/api/exam-order-service";
import { initiatePayment } from "@/api/subscription-service";
import { ClinicBrand } from "@/components/custom/clinic-brand";
import NotificationBell from "@/components/custom/notification-bell";
import { PageSkeleton } from "@/components/custom/page-skeleton";
import { DoctorReviewBanner } from "@/components/features/doctors/doctor-notices";
import { DoctorOnboardingDialog } from "@/components/features/doctors/doctor-onboarding-dialog";
import { PasskeyOffer } from "@/components/features/passkeys/passkey-offer";
import { MFARequiredGuard } from "@/components/features/profile/mfa-required";
import {
	createNavItems,
	createQuickActions,
	type EnabledFeatures,
	filterNavItems,
	MAX_BOTTOM_NAV,
	MAX_BOTTOM_NAV_WITH_CREATE,
	type NavBadgeKey,
	pickBottomNav,
} from "@/config/nav-config";
import useAuth from "@/hooks/use-auth";
import { useNotificationsPoll } from "@/hooks/use-notifications-poll";
import usePermission from "@/hooks/use-permission";
import { usePolling } from "@/hooks/use-polling";
import { PERMISSIONS } from "@/lib/constants";
import { getPageTitle } from "@/lib/page-title";
import { refreshEnvironment } from "@/lib/refresh-environment";
import { supportLinks } from "@/lib/support-links";
import { useAppointmentRequestsStore } from "@/store/appointment-requests-store";
import {
	selectEnvironment,
	selectSubscriptionExpired,
	selectSubscriptionGraceDaysLeft,
	useSessionStore,
} from "@/store/session-store";
import {
	refreshWhatsAppUnread,
	selectUnreadConversations,
	useWhatsAppStore,
} from "@/store/whatsapp-store";

/** Faster than the bell's poll: more unread messages also reload the bell (new-message toast). */
const WHATSAPP_UNREAD_POLL_MS = 15_000;

/** The frame of every signed-in page; the route tree renders pages in its Outlet. */
export function DashboardLayout() {
	const { logout } = useAuth();
	const { checkPermission } = usePermission();
	// Paying and changing plan are admin-only, as in the API.
	const canManageSubscription = checkPermission([
		PERMISSIONS.SETTINGS.PERMISSION_MANAGE_CLINIC_SETTINGS,
	]);
	const { textGet } = useText();
	const navigate = useNavigate();
	const [paying, setPaying] = useState(false);
	const reloadNotifications = useNotificationsPoll();
	// Persisted permissions can predate a deploy: re-read them once per load.
	useEffect(() => {
		refreshEnvironment();
	}, []);

	const handlePay = useCallback(async () => {
		setPaying(true);
		const res = await initiatePayment();
		setPaying(false);
		if (res.success) {
			window.open(res.data.checkout_url, "_blank");
		}
	}, []);

	const { pathname } = useLocation();
	const isSubscriptionPage = pathname === "/subscription";

	const environment = useSessionStore(selectEnvironment);
	const subscriptionExpired = useSessionStore(selectSubscriptionExpired);
	const graceDaysLeft = useSessionStore(selectSubscriptionGraceDaysLeft);

	const initials = environment?.name
		? environment.name
				.split(" ")
				.map((n) => n[0])
				.join("")
		: "";

	// Parse enabled features from environment
	const rawEnabledFeatures = environment?.enabled_features;
	const enabledFeatures: EnabledFeatures = useMemo(() => {
		if (!rawEnabledFeatures) {
			return { clinical: true, billing: true, team: true, cash: true };
		}
		try {
			return JSON.parse(rawEnabledFeatures);
		} catch {
			return { clinical: true, billing: true, team: true, cash: true };
		}
	}, [rawEnabledFeatures]);

	const unfilteredNavItems = useMemo(() => createNavItems(textGet), [textGet]);
	const allNavItems = useMemo(
		() => filterNavItems(unfilteredNavItems, checkPermission, enabledFeatures),
		[unfilteredNavItems, enabledFeatures, checkPermission],
	);
	const quickActions = useMemo(
		() =>
			filterNavItems(
				createQuickActions(textGet),
				checkPermission,
				enabledFeatures,
			),
		[textGet, enabledFeatures, checkPermission],
	);
	const pageTitle =
		getPageTitle(unfilteredNavItems, pathname, textGet) ??
		textGet("dashboard.title");
	const canReviewExams =
		checkPermission([PERMISSIONS.EXAM_ORDERS.PERMISSION_READ_EXAM_ORDER]) &&
		checkPermission([PERMISSIONS.EXAM_ORDERS.PERMISSION_REVIEW_EXAM_RESULTS]);
	const [pendingExamReviews, setPendingExamReviews] = useState(0);
	// Once per route change, no polling; pathname is the trigger, not an input.
	useEffect(() => {
		if (!canReviewExams) {
			setPendingExamReviews(0);
			return;
		}
		let cancelled = false;
		getPendingReviewCount().then((n) => {
			if (!cancelled) setPendingExamReviews(n);
		});
		return () => {
			cancelled = true;
		};
	}, [canReviewExams, pathname]);
	const canUseInbox =
		checkPermission([PERMISSIONS.WHATSAPP.PERMISSION_USE_WHATSAPP_INBOX]) &&
		enabledFeatures.whatsapp !== false;
	const whatsappUnread = useWhatsAppStore(selectUnreadConversations);
	useEffect(() => {
		if (canUseInbox) refreshWhatsAppUnread();
	}, [canUseInbox]);
	usePolling(refreshWhatsAppUnread, WHATSAPP_UNREAD_POLL_MS, canUseInbox);
	// A new WhatsApp message shows up here first: reload the bell now so its
	// toast doesn't wait for the next notifications poll.
	const whatsappUnreadMessages = useWhatsAppStore((s) => s.unreadMessages);
	const previousUnreadMessages = useRef(whatsappUnreadMessages);
	useEffect(() => {
		if (whatsappUnreadMessages > previousUnreadMessages.current) {
			reloadNotifications();
		}
		previousUnreadMessages.current = whatsappUnreadMessages;
	}, [whatsappUnreadMessages, reloadNotifications]);
	const canManageRequests =
		checkPermission([
			PERMISSIONS.PATIENT_PORTAL.PERMISSION_MANAGE_APPOINTMENT_REQUESTS,
		]) && enabledFeatures.patient_portal === true;
	const pendingAppointmentRequests = useAppointmentRequestsStore(
		(s) => s.pendingCount,
	);
	const refreshPendingRequests = useAppointmentRequestsStore(
		(s) => s.refreshPendingCount,
	);
	// Once per route change, like the exam reviews; the inbox refreshes it too.
	useEffect(() => {
		if (canManageRequests) refreshPendingRequests();
	}, [canManageRequests, refreshPendingRequests, pathname]);
	const badges: Record<NavBadgeKey, number> = {
		pendingExamReviews,
		whatsappUnread: canUseInbox ? whatsappUnread : 0,
		pendingAppointmentRequests: canManageRequests
			? pendingAppointmentRequests
			: 0,
	};
	const withBadges = <T extends { badgeKey?: NavBadgeKey }>(items: T[]) =>
		items.map((item) =>
			item.badgeKey ? { ...item, badge: badges[item.badgeKey] } : item,
		);
	const navItems = withBadges(allNavItems.filter((item) => !item.isBottom));
	const bottomNavItems = withBadges(
		pickBottomNav(
			allNavItems,
			textGet,
			quickActions.length ? MAX_BOTTOM_NAV_WITH_CREATE : MAX_BOTTOM_NAV,
		),
	);
	const support = supportLinks(
		{
			clinic: environment?.trade_name || environment?.name || "",
			slug: environment?.tenant_slug ?? "",
			page: `${window.location.origin}${pathname}`,
		},
		textGet,
	);
	const footerNavItems = [
		...allNavItems.filter((item) => item.isBottom),
		{
			label: textGet("dashboard.help"),
			icon: HelpCircle,
			menuItems: [
				{
					label: textGet("dashboard.help.whatsapp.label"),
					description: textGet("dashboard.help.whatsapp.description"),
					icon: MessageCircle,
					href: support.whatsapp,
				},
				{
					label: textGet("dashboard.help.email.label"),
					description: textGet("dashboard.help.email.description"),
					icon: Mail,
					href: support.email,
				},
				{
					label: textGet("dashboard.help.report.label"),
					description: textGet("dashboard.help.report.description"),
					icon: Bug,
					href: support.report,
				},
			],
		},
	];

	const showExpiredWall =
		subscriptionExpired && !isSubscriptionPage && graceDaysLeft === 0;

	return (
		<AppShell
			brand={{ mark: <ClinicBrand /> }}
			nav={navItems}
			footerNav={footerNavItems}
			matchNested
			bottomNav={bottomNavItems}
			quickActions={quickActions}
			title={pageTitle}
			actions={
				<>
					<SelectLanguage />
					<NotificationBell />
					<DropdownMenu>
						<DropdownMenuTrigger className="relative h-10 w-10 cursor-pointer rounded-full">
							<Avatar className="h-10 w-10">
								<AvatarImage alt="User" />
								<AvatarFallback>{initials}</AvatarFallback>
							</Avatar>
						</DropdownMenuTrigger>
						<DropdownMenuContent align="end" className="w-56">
							<DropdownMenuGroup>
								<DropdownMenuLabel>
									{textGet("dashboard.dropdown.profile.title")}
								</DropdownMenuLabel>
								<DropdownMenuSeparator />
								<DropdownMenuItem onClick={() => navigate("/profile")}>
									{textGet("dashboard.dropdown.profile")}
								</DropdownMenuItem>
								<DropdownMenuItem onClick={() => navigate("/settings")}>
									{textGet("dashboard.dropdown.settings")}
								</DropdownMenuItem>
								{canManageSubscription && (
									<DropdownMenuItem onClick={() => navigate("/subscription")}>
										{textGet("subscription.nav.title")}
									</DropdownMenuItem>
								)}
							</DropdownMenuGroup>
							<DropdownMenuSeparator />
							<DropdownMenuItem onClick={logout} variant="destructive">
								<Power className="w-4 h-4 text-red-500" />
								{textGet("dashboard.dropdown.logout")}
							</DropdownMenuItem>
						</DropdownMenuContent>
					</DropdownMenu>
				</>
			}
			banner={
				<>
					{graceDaysLeft < 0 && !isSubscriptionPage && (
						<div className="flex shrink-0 flex-wrap items-center justify-between gap-x-3 gap-y-2 border-b border-amber-500/30 bg-amber-500/10 px-4 py-2.5">
							<div className="flex items-center gap-2">
								<AlertTriangle className="h-4 w-4 shrink-0 text-amber-600" />
								<p className="text-sm font-medium text-amber-700 dark:text-amber-400">
									{textGet("subscription.grace.banner")}{" "}
									<span className="font-bold">
										{textGet("subscription.grace.days_remaining", {
											count: 3 + graceDaysLeft,
										})}
									</span>
								</p>
							</div>
							<Button
								size="sm"
								variant="outline"
								className="shrink-0 border-amber-500/50 text-amber-700 hover:bg-amber-500/10 dark:text-amber-400"
								onClick={() => navigate("/subscription")}
							>
								{textGet("subscription.grace.cta")}
							</Button>
						</div>
					)}
					{enabledFeatures.clinical !== false && <DoctorReviewBanner />}
				</>
			}
		>
			{showExpiredWall ? (
				<div className="flex h-full items-center justify-center">
					<Card className="w-full max-w-md border-destructive/50">
						<CardHeader className="text-center">
							<div className="mb-2 flex justify-center">
								<Illustration name="plan-expired" className="w-40" />
							</div>
							<CardTitle className="text-destructive">
								{textGet("subscription.expired.title")}
							</CardTitle>
							<CardDescription>
								{textGet("subscription.expired.description")}
							</CardDescription>
						</CardHeader>
						<CardContent className="space-y-2 text-center">
							<p className="text-sm text-muted-foreground">
								{textGet("subscription.expired.contact")}
							</p>
							{canManageSubscription && (
								<Button
									className="w-full"
									onClick={handlePay}
									disabled={paying}
								>
									<CreditCard className="mr-2 h-4 w-4" />
									{textGet("dashboard.subscription.pay_now")}
								</Button>
							)}
							<Button variant="outline" className="w-full" onClick={logout}>
								<Power className="mr-2 h-4 w-4" />
								{textGet("dashboard.dropdown.logout")}
							</Button>
						</CardContent>
					</Card>
				</div>
			) : (
				// Lazy pages load inside the shell, so the frame stays while they do.
				<>
					{/* Outside Suspense: redirects even while a page chunk loads. */}
					<MFARequiredGuard />
					<PasskeyOffer />
					<Suspense fallback={<PageSkeleton />}>
						<Outlet />
						<DoctorOnboardingDialog
							enabled={enabledFeatures.clinical !== false}
						/>
					</Suspense>
				</>
			)}
		</AppShell>
	);
}
