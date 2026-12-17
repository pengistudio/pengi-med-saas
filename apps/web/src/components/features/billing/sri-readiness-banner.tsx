import { parseDateOnly, useText } from "@pengi/shared";
import { Badge } from "@pengi/ui";
import {
	AlertTriangle,
	ClipboardList,
	FlaskConical,
	XCircle,
} from "lucide-react";
import { Link } from "react-router";
import type {
	BillingReadiness,
	ReadinessCheck,
	SriEnvironment,
} from "@/api/billing-service";
import usePermission from "@/hooks/use-permission";
import { PERMISSIONS } from "@/lib/constants";
import { cn } from "@/lib/utils";

/** Checks whose detail is a date (YYYY-MM-DD) worth showing. */
const DATE_DETAIL_CODES = ["signature_not_expired", "signature_not_expiring"];

/**
 * Blocking checks that only mean "not filled in yet". The rest are failures of
 * something already loaded (expired or unreadable signature, wrong RUC).
 */
const SETUP_CODES = [
	"signature_uploaded",
	"issuer_ruc",
	"issuer_corporate_name",
	"issuer_address",
	"establishment_code",
	"emission_point",
];

function CheckLine({ check }: { check: ReadinessCheck }) {
	const { textGet, formatDate } = useText();
	const date =
		check.detail && DATE_DETAIL_CODES.includes(check.code)
			? parseDateOnly(check.detail)
			: null;
	return (
		<li>
			<span className="font-medium">
				{textGet(`billing.readiness.${check.code}`)}
			</span>
			{date && <span> ({formatDate(date, "long")})</span>}
			<span className="text-muted-foreground">
				{": "}
				{textGet(`billing.readiness.${check.code}.fail`)}
			</span>
		</li>
	);
}

/** The "PRUEBAS" badge: issued in the SRI test environment, no tax effect. */
export function SriTestBadge({ className }: { className?: string }) {
	const { textGet } = useText();
	return (
		<Badge
			className={cn("bg-amber-500 text-white hover:bg-amber-600", className)}
			title={textGet("billing.readiness.environment.test.desc")}
		>
			<FlaskConical />
			{textGet("billing.readiness.environment.test")}
		</Badge>
	);
}

/** "PRUEBAS": the clinic's new documents are issued in the SRI test environment. */
export function SriEnvironmentBadge({
	readiness,
}: {
	readiness: BillingReadiness | null;
}) {
	if (readiness?.environment !== "test") return null;
	return <SriTestBadge />;
}

/** "PRUEBAS" on a document issued in the SRI test environment; nothing otherwise. */
export function SriDocumentEnvironmentBadge({
	environment,
}: {
	environment?: SriEnvironment;
}) {
	if (environment !== "test") return null;
	return <SriTestBadge className="ml-2" />;
}

/**
 * What stands between the clinic and issuing a comprobante: the data still to
 * be filled in (neutral), the failed blocking checks (red), the warnings (amber, e.g. the signature expires soon)
 * and the test environment. Points to the SRI settings for whoever may change
 * them, and to the administrator for everyone else. Renders nothing when all
 * is well in production, or while the checklist is unknown.
 */
export function SriReadinessBanner({
	readiness,
	className,
	hideAction = false,
}: {
	readiness: BillingReadiness | null;
	className?: string;
	/** On the SRI settings page itself: no link to it. */
	hideAction?: boolean;
}) {
	const { textGet } = useText();
	const { checkPermission } = usePermission();
	if (!readiness) return null;

	const failed = readiness.checks.filter((c) => !c.ok);
	const errors = failed.filter((c) => c.severity === "error");
	const warnings = failed.filter((c) => c.severity === "warning");
	const isTest = readiness.environment === "test";
	if (errors.length === 0 && warnings.length === 0 && !isTest) return null;

	const canConfigure = checkPermission([
		PERMISSIONS.BILLING.PERMISSION_MANAGE_SRI_SETTINGS,
	]);
	const canPromote = checkPermission([
		PERMISSIONS.BILLING.PERMISSION_PROMOTE_SRI_PRODUCTION,
	]);
	const blocking = errors.length > 0;
	const pendingSetup =
		blocking && errors.every((c) => SETUP_CODES.includes(c.code));
	const failure = blocking && !pendingSetup;
	const Icon = failure ? XCircle : pendingSetup ? ClipboardList : AlertTriangle;

	return (
		<div
			role={failure ? "alert" : "status"}
			className={cn(
				"flex items-start gap-3 rounded-xl border px-4 py-3 text-sm",
				failure
					? "border-destructive/30 bg-destructive/5"
					: pendingSetup
						? "border-border bg-muted/40"
						: "border-amber-500/30 bg-amber-500/10",
				className,
			)}
		>
			<Icon
				className={cn(
					"mt-0.5 size-5 shrink-0",
					failure
						? "text-destructive"
						: pendingSetup
							? "text-primary"
							: "text-amber-600 dark:text-amber-400",
				)}
			/>
			<div className="grid min-w-0 gap-2">
				<div className="flex flex-wrap items-center gap-2">
					<p className="font-medium">
						{textGet(
							failure
								? "billing.readiness.blocked.title"
								: pendingSetup
									? "billing.readiness.setup.title"
									: warnings.length > 0
										? "billing.readiness.warning.title"
										: "billing.readiness.environment.test.title",
						)}
					</p>
					<SriEnvironmentBadge readiness={readiness} />
				</div>
				{errors.length > 0 && (
					<ul className="list-disc space-y-1 pl-4">
						{errors.map((check) => (
							<CheckLine key={check.code} check={check} />
						))}
					</ul>
				)}
				{warnings.length > 0 && (
					<ul className="list-disc space-y-1 pl-4">
						{warnings.map((check) => (
							<CheckLine key={check.code} check={check} />
						))}
					</ul>
				)}
				{isTest && (
					<p className="text-muted-foreground">
						{textGet("billing.readiness.environment.test.desc")}{" "}
						{textGet(
							canPromote
								? "billing.readiness.environment.test.switch"
								: "billing.readiness.environment.test.switch.ask_admin",
						)}
					</p>
				)}
				{(errors.length > 0 || warnings.length > 0) &&
					!hideAction &&
					(canConfigure ? (
						<Link
							to="/billing/settings"
							className="w-fit font-medium underline underline-offset-4"
						>
							{textGet("billing.readiness.action.settings")}
						</Link>
					) : (
						<p className="text-muted-foreground">
							{textGet("billing.readiness.action.ask_admin")}
						</p>
					))}
			</div>
		</div>
	);
}
