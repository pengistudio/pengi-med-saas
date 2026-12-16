import { useText } from "@pengi/shared";
import { Button } from "@pengi/ui";
import { Loader2, Send } from "lucide-react";
import { useState } from "react";

/**
 * "Enviar" on a draft row. Disabled, with the reason as its title and label,
 * while the clinic is not ready to issue.
 */
export function SendDocumentButton({
	onSend,
	blocked = false,
}: {
	onSend: () => void | Promise<void>;
	/** The clinic is not ready to issue (readiness checklist). */
	blocked?: boolean;
}) {
	const { textGet } = useText();
	const [sending, setSending] = useState(false);

	async function handleClick() {
		setSending(true);
		try {
			await onSend();
		} finally {
			setSending(false);
		}
	}

	return (
		<Button
			variant="ghost"
			size="sm"
			disabled={sending || blocked}
			onClick={handleClick}
			title={blocked ? textGet("billing.send.blocked.not_ready") : undefined}
		>
			{sending ? (
				<Loader2 className="mr-2 h-4 w-4 animate-spin" />
			) : (
				<Send className="mr-2 h-4 w-4" />
			)}
			{textGet("billing.document.send")}
		</Button>
	);
}
