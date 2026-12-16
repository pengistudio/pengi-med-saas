import { useText } from "@pengi/shared";
import { Button, Text } from "@pengi/ui";
import { Loader2, Send } from "lucide-react";
import type { ReactNode } from "react";
import { useNavigate } from "react-router";
import type { BillingReadiness } from "@/api/billing-service";
import usePermission from "@/hooks/use-permission";
import { sendBlock } from "@/lib/billing/sri-documents";
import { PERMISSIONS } from "@/lib/constants";

/**
 * Whether the user may send to the SRI now, and why not: SEND_SRI_DOCUMENT
 * plus a readiness checklist without blocking failures.
 */
export function useSendBlock(readiness: BillingReadiness | null) {
	const { checkPermission } = usePermission();
	const canSend = checkPermission([
		PERMISSIONS.BILLING.PERMISSION_SEND_SRI_DOCUMENT,
	]);
	const block = sendBlock(canSend, readiness);
	return { canSend, block };
}

/**
 * Footer of the invoice / credit note / debit note forms: Cancelar, Guardar
 * (draft) and Guardar y enviar. Both are submit buttons; `onIntent` tells
 * the form which one was pressed before it submits. Without permission the
 * send button is hidden; when the clinic is not ready it shows disabled with
 * the reason.
 */
export function SaveAndSendActions({
	loading,
	readiness,
	saveLabel,
	onIntent,
	disabled = false,
}: {
	loading: boolean;
	readiness: BillingReadiness | null;
	/** Label of the plain save button. */
	saveLabel: ReactNode;
	onIntent: (send: boolean) => void;
	/** The form says the document cannot be saved as is (reason shown by it). */
	disabled?: boolean;
}) {
	const { textGet } = useText();
	const navigate = useNavigate();
	const { canSend, block } = useSendBlock(readiness);

	return (
		<div className="grid justify-items-end gap-2">
			<div className="flex flex-wrap justify-end gap-2">
				<Button type="button" variant="outline" onClick={() => navigate(-1)}>
					<Text uuid="form.cancel" />
				</Button>
				<Button
					type="submit"
					variant={canSend ? "outline" : "default"}
					disabled={loading || disabled}
					onClick={() => onIntent(false)}
				>
					{loading && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
					{saveLabel}
				</Button>
				{canSend && (
					<Button
						type="submit"
						disabled={loading || disabled || block !== null}
						onClick={() => onIntent(true)}
					>
						{loading ? (
							<Loader2 className="mr-2 h-4 w-4 animate-spin" />
						) : (
							<Send className="mr-2 h-4 w-4" />
						)}
						<Text uuid="billing.document.save_and_send" />
					</Button>
				)}
			</div>
			{canSend && block && (
				<p className="text-sm text-muted-foreground">
					{block === "permission"
						? textGet("billing.send.blocked.permission")
						: textGet("billing.send.blocked.not_ready")}
				</p>
			)}
		</div>
	);
}
