import {
	Button,
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuItem,
	DropdownMenuTrigger,
	Text,
} from "@pengi/ui";
import {
	ChevronDown,
	ExternalLink,
	MessageCircle,
	MessagesSquare,
} from "lucide-react";
import React from "react";
import { useNavigate } from "react-router";
import type { Patient } from "@/api/clinical-service";
import { getWhatsAppConversations } from "@/api/whatsapp-service";
import usePermission from "@/hooks/use-permission";
import { PERMISSIONS } from "@/lib/constants";
import {
	recipientFromPatient,
	TemplateMessageDialog,
} from "@/sections/whatsapp/template-message-dialog";

interface OpenChatButtonProps {
	patient: Patient;
	/** Opens the patient's chat in WhatsApp itself (wa.me), outside the app. */
	onOpenExternal: () => void;
}

/**
 * "WhatsApp" on the patient's page. Whoever can use the inbox chooses between
 * it and WhatsApp itself; for everyone else it goes straight to WhatsApp.
 * With a conversation in the inbox (linked to the patient, or with their
 * phone) the inbox option opens it; without one it opens "Nuevo mensaje" with
 * the patient already chosen.
 */
export function OpenChatButton({
	patient,
	onOpenExternal,
}: OpenChatButtonProps) {
	const navigate = useNavigate();
	const { checkPermission } = usePermission();
	const canUseInbox = checkPermission([
		PERMISSIONS.WHATSAPP.PERMISSION_USE_WHATSAPP_INBOX,
	]);
	const patientId = patient.ID;
	const phone = patient.phone;
	const [found, setFound] = React.useState<{
		patientId: number;
		conversationId: number | null;
	} | null>(null);
	const [dialogOpen, setDialogOpen] = React.useState(false);

	React.useEffect(() => {
		if (!canUseInbox || !phone) return;
		let cancelled = false;
		// Silent: if the lookup fails, the option starts a new message.
		getWhatsAppConversations({ search: phone, limit: 5 }).then((res) => {
			if (cancelled) return;
			const items = res.success ? (res.data.items ?? []) : [];
			const match =
				items.find((c) => c.patient_id === patientId) ?? items[0] ?? null;
			setFound({ patientId, conversationId: match?.id ?? null });
		});
		return () => {
			cancelled = true;
		};
	}, [canUseInbox, phone, patientId]);

	if (!canUseInbox || !phone) {
		return (
			<Button variant="outline" onClick={onOpenExternal}>
				<MessageCircle />
				<Text uuid="clinical.medical_record.contact_ws" />
			</Button>
		);
	}

	// Ignore a lookup made for another patient; wait for this one's.
	const lookup = found?.patientId === patientId ? found : null;
	const conversationId = lookup?.conversationId;

	return (
		<>
			<DropdownMenu>
				<DropdownMenuTrigger
					render={
						<Button variant="outline">
							<MessageCircle />
							<Text uuid="clinical.medical_record.contact_ws" />
							<ChevronDown className="text-muted-foreground" />
						</Button>
					}
				/>
				<DropdownMenuContent align="end" className="w-60">
					<DropdownMenuItem
						disabled={!lookup}
						onClick={() =>
							conversationId
								? navigate(`/whatsapp?c=${conversationId}`)
								: setDialogOpen(true)
						}
					>
						<MessagesSquare />
						<Text uuid="whatsapp.patient.write" />
					</DropdownMenuItem>
					<DropdownMenuItem onClick={onOpenExternal}>
						<ExternalLink />
						<Text uuid="whatsapp.patient.open_external" />
					</DropdownMenuItem>
				</DropdownMenuContent>
			</DropdownMenu>
			{lookup && !conversationId && (
				<TemplateMessageDialog
					open={dialogOpen}
					onOpenChange={setDialogOpen}
					patient={recipientFromPatient(patient)}
					onSent={({ conversation }) =>
						navigate(`/whatsapp?c=${conversation.id}`)
					}
				/>
			)}
		</>
	);
}
