import { useText } from "@pengi/shared";
import { Text } from "@pengi/ui";
import { differenceInCalendarDays } from "date-fns";
import { AlertTriangle, CheckCircle2, Loader2, XCircle } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { getSriStatus, type SriStatus } from "@/api/tenant-service";
import { PageHeader } from "@/components/custom/page-header";
import { SettingsSection } from "@/components/custom/settings-section";
import { SriReadinessBanner } from "@/components/features/billing/sri-readiness-banner";
import { useBillingReadiness } from "@/hooks/use-billing-readiness";
import usePermission from "@/hooks/use-permission";
import { PERMISSIONS } from "@/lib/constants";
import { cn } from "@/lib/utils";
import { SriInfoForm } from "@/sections/forms/billing/sri-info-form";
import { SriProductionForm } from "@/sections/forms/billing/sri-production-form";
import { SriSignatureForm } from "@/sections/forms/billing/sri-signature-form";

/** Warn about the signature this many days before it expires. */
const EXPIRY_WARNING_DAYS = 30;

/**
 * The state of the tenant's SRI signature. The server reports an expired P12 as
 * not configured but keeps its date, so the date is read first.
 */
function SignatureStatus({ status }: { status: SriStatus | null }) {
	const { textGet, formatDate } = useText();

	let tone: "ok" | "warn" | "error" = "error";
	let title = textGet("billing.sri.status.unconfigured");
	let detail = textGet("billing.sri.status.unconfigured_desc");

	if (status?.expiration_date) {
		const expires = new Date(status.expiration_date);
		const days = differenceInCalendarDays(expires, new Date());
		const date = formatDate(expires, "long");
		if (days < 0) {
			title = textGet("billing.sri.status.expired");
			detail = textGet("billing.sri.status.expired_desc", { date });
		} else {
			tone = days <= EXPIRY_WARNING_DAYS ? "warn" : "ok";
			title = textGet(
				tone === "warn"
					? "billing.sri.status.expiring"
					: "billing.sri.status.configured",
			);
			detail = textGet("billing.sri.status.expires_on", { date, days });
		}
	} else if (status?.is_configured) {
		tone = "ok";
		title = textGet("billing.sri.status.configured");
		detail = "";
	}

	const Icon =
		tone === "ok" ? CheckCircle2 : tone === "warn" ? AlertTriangle : XCircle;

	return (
		<div
			className={cn(
				"flex items-start gap-3 rounded-xl border px-4 py-3",
				tone === "ok" && "border-primary/20 bg-primary/5",
				tone === "warn" && "border-amber-500/30 bg-amber-500/10",
				tone === "error" && "border-destructive/30 bg-destructive/5",
			)}
		>
			<Icon
				className={cn(
					"mt-0.5 size-5 shrink-0",
					tone === "ok" && "text-primary",
					tone === "warn" && "text-amber-600 dark:text-amber-400",
					tone === "error" && "text-destructive",
				)}
			/>
			<div>
				<p className="text-sm font-medium">{title}</p>
				{detail && <p className="text-sm text-muted-foreground">{detail}</p>}
			</div>
		</div>
	);
}

/** The SRI requires the issuer's address in every document: none can be sent without it. */
function MissingAddressWarning() {
	const { textGet } = useText();
	return (
		<div
			role="alert"
			className="flex items-start gap-3 rounded-xl border border-amber-500/30 bg-amber-500/10 px-4 py-3"
		>
			<AlertTriangle className="mt-0.5 size-5 shrink-0 text-amber-600 dark:text-amber-400" />
			<div>
				<p className="text-sm font-medium">
					{textGet("billing.sri.address.missing.title")}
				</p>
				<p className="text-sm text-muted-foreground">
					{textGet("billing.sri.address.missing.desc")}{" "}
					<a href="#sri-company-info" className="font-medium underline">
						{textGet("billing.sri.address.missing.action")}
					</a>
				</p>
			</div>
		</div>
	);
}

const SriSettingsPage = () => {
	const [status, setStatus] = useState<SriStatus | null>(null);
	const [loading, setLoading] = useState(true);
	const { readiness, reload: reloadReadiness } = useBillingReadiness();
	const { checkPermission } = usePermission();
	const canPromote = checkPermission([
		PERMISSIONS.BILLING.PERMISSION_PROMOTE_SRI_PRODUCTION,
	]);

	// Loading starts true, so the initial load doesn't need to set it.
	const loadStatus = useCallback(
		() =>
			getSriStatus().then((res) => {
				if (res.success) {
					setStatus(res.data);
				}
				setLoading(false);
			}),
		[],
	);

	const fetchStatus = useCallback(() => {
		setLoading(true);
		reloadReadiness();
		return loadStatus();
	}, [loadStatus, reloadReadiness]);

	useEffect(() => {
		loadStatus();
	}, [loadStatus]);

	return (
		<div className="grid max-w-5xl gap-8">
			<div className="grid gap-4">
				<PageHeader title={<Text uuid="billing.sri.settings.title" />} />
				{loading && !status ? (
					<div className="flex h-12 items-center">
						<Loader2 className="size-5 animate-spin text-muted-foreground" />
					</div>
				) : (
					<SignatureStatus status={status} />
				)}
				{status && !status.address?.trim() && <MissingAddressWarning />}
				<SriReadinessBanner readiness={readiness} hideAction />
			</div>

			<SettingsSection
				title={<Text uuid="billing.sri.signature.title" />}
				description={
					<>
						<p>
							<Text uuid="billing.sri.signature.description" />
						</p>
						<p>
							<Text uuid="billing.sri.info.p1" />
						</p>
					</>
				}
			>
				<SriSignatureForm onSuccess={fetchStatus} />
			</SettingsSection>

			{status && (
				<SettingsSection
					id="sri-company-info"
					title={<Text uuid="billing.sri.company_info.title" />}
					description={<Text uuid="billing.sri.company_info.description" />}
				>
					<SriInfoForm initialData={status} onSuccess={fetchStatus} />
				</SettingsSection>
			)}

			{canPromote && status && readiness?.production && (
				<SettingsSection
					id="sri-production"
					title={<Text uuid="billing.readiness.production.title" />}
					description={<Text uuid="billing.readiness.production.description" />}
				>
					<SriProductionForm
						eligibility={readiness.production}
						taxId={status.tax_id}
						onPromoted={fetchStatus}
					/>
				</SettingsSection>
			)}
		</div>
	);
};

export default SriSettingsPage;
