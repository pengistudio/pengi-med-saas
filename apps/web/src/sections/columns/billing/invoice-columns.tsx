import { useText } from "@pengi/shared";
import type { DataTableColumnDef } from "@pengi/ui";
import { Button, DataTableColumnHeader, Text } from "@pengi/ui";
import { FileMinus, Wallet } from "lucide-react";
import {
	downloadInvoiceRide,
	downloadInvoiceXml,
	type Invoice,
	sendInvoiceEmail,
} from "@/api/billing-service";
import { InvoiceStatusBadge } from "@/components/custom/billing/invoice-status-badge";
import { SriDocumentDownloads } from "@/components/custom/billing/sri-document-downloads";
import {
	SriDocumentEmailAction,
	SriDocumentEmailStatus,
} from "@/components/custom/billing/sri-document-email";
import { Money } from "@/components/custom/formatted";
import { RelativeDate } from "@/components/custom/relative-date";
import { selectColumn } from "@/components/custom/table/select-column";
import { SendDocumentButton } from "@/components/features/billing/send-document-button";
import { SriDocumentEnvironmentBadge } from "@/components/features/billing/sri-readiness-banner";
import { PaymentStatusBadge } from "@/components/features/cash/payment-status-badge";
import { documentNumber, invoiceBuyerName } from "@/lib/billing/sri-documents";

function ChargeButton({
	invoice,
	onCharge,
}: {
	invoice: Invoice;
	onCharge: (invoice: Invoice) => void;
}) {
	const { textGet } = useText();
	// Null: issued before the first cash session, never charged at the desk.
	if (
		invoice.payment_status !== "unpaid" &&
		invoice.payment_status !== "partial"
	)
		return null;
	return (
		<Button variant="ghost" size="sm" onClick={() => onCharge(invoice)}>
			<Wallet className="mr-2 h-4 w-4" />
			{textGet("cash.payment.charge")}
		</Button>
	);
}

function CreditNoteButton({
	invoice,
	onCreditNote,
}: {
	invoice: Invoice;
	onCreditNote: (invoice: Invoice) => void;
}) {
	const { textGet } = useText();
	if (invoice.status !== "authorized") return null;
	return (
		<Button variant="ghost" size="sm" onClick={() => onCreditNote(invoice)}>
			<FileMinus className="mr-2 h-4 w-4" />
			{textGet("billing.invoice.action.credit_note")}
		</Button>
	);
}

const invoicePatientName = (invoice: Invoice) =>
	invoice.patient
		? `${invoice.patient.first_name} ${invoice.patient.last_name}`.trim()
		: "";

const invoiceBuyerIdentification = (invoice: Invoice) =>
	invoice.buyer_identification ||
	invoice.customer?.identification ||
	invoice.patient?.document ||
	"";

/** Row actions the invoice list wires in; absent ones are not offered. */
export interface InvoiceActions {
	/** (Re)send to the SRI; absent without SEND_SRI_DOCUMENT. */
	onSend?: (id: number) => void | Promise<void>;
	/** The clinic is not ready to issue: sending shows disabled. */
	sendBlocked?: boolean;
	/**
	 * Set when the plan includes the cash desk (adds the collection status);
	 * `cash.onCharge` (the Cobrar action) only when the user may charge too.
	 */
	cash?: { onCharge?: (invoice: Invoice) => void };
	/** "Nota de crédito" on an authorized invoice (CREATE_BILLING). */
	onCreditNote?: (invoice: Invoice) => void;
	onEmailed?: () => void;
}

/** Invoice list columns. */
export function getInvoiceColumns({
	onSend,
	sendBlocked = false,
	cash,
	onCreditNote,
	onEmailed,
}: InvoiceActions): DataTableColumnDef<Invoice>[] {
	const onCharge = cash?.onCharge;
	const canSendNow = onSend && !sendBlocked;
	const paymentStatusColumn: DataTableColumnDef<Invoice> = {
		accessorKey: "payment_status",
		meta: { title: "cash.payment_status.column" },
		header: ({ column }) => (
			<DataTableColumnHeader
				column={column}
				title={<Text uuid="cash.payment_status.column" />}
			/>
		),
		cell: ({ row }) => (
			<PaymentStatusBadge status={row.original.payment_status} />
		),
	};
	return [
		selectColumn<Invoice>(),
		{
			accessorKey: "sequential",
			meta: { title: "billing.invoice.column.sequential", phone: "title" },
			header: ({ column }) => (
				<DataTableColumnHeader
					column={column}
					title={<Text uuid="billing.invoice.column.sequential" />}
				/>
			),
			cell: ({ row }) => {
				const invoice = row.original;
				return (
					<span className="font-medium">
						{documentNumber(invoice)}
						<SriDocumentEnvironmentBadge
							environment={invoice.sri_environment}
						/>
					</span>
				);
			},
		},
		{
			accessorKey: "patient.document",
			meta: { title: "billing.invoice.column.document" },
			header: ({ column }) => (
				<DataTableColumnHeader
					column={column}
					title={<Text uuid="billing.invoice.column.document" />}
				/>
			),
			cell: ({ row }) => {
				const identification = invoiceBuyerIdentification(row.original);
				return (
					<span>
						{identification || <Text uuid="billing.invoice.final_consumer" />}
					</span>
				);
			},
		},
		{
			accessorKey: "patient.full_name",
			meta: { title: "billing.invoice.column.name", phone: "subtitle" },
			header: ({ column }) => (
				<DataTableColumnHeader
					column={column}
					title={<Text uuid="billing.invoice.column.name" />}
				/>
			),
			cell: ({ row }) => {
				const buyerName = invoiceBuyerName(row.original);
				const patientName = invoicePatientName(row.original);
				return (
					<span className="flex flex-col">
						{buyerName ? (
							<span>{buyerName}</span>
						) : (
							<span className="text-muted-foreground">
								<Text uuid="billing.invoice.final_consumer" />
							</span>
						)}
						{patientName && patientName !== buyerName && (
							<span className="text-muted-foreground text-xs">
								{patientName}
							</span>
						)}
					</span>
				);
			},
		},
		{
			accessorKey: "total",
			meta: { title: "billing.invoice.column.total", phone: "end" },
			header: ({ column }) => (
				<DataTableColumnHeader
					column={column}
					title={<Text uuid="billing.invoice.column.total" />}
				/>
			),
			cell: ({ row }) => {
				const amount = parseFloat(row.getValue("total"));
				return (
					<Money amount={amount} className="font-mono text-right font-medium" />
				);
			},
		},
		{
			accessorKey: "status",
			meta: { title: "billing.invoice.column.status", phone: "status" },
			header: ({ column }) => (
				<DataTableColumnHeader
					column={column}
					title={<Text uuid="billing.invoice.column.status" />}
				/>
			),
			cell: ({ row }) => {
				const invoice = row.original;
				return (
					<InvoiceStatusBadge
						status={invoice.status}
						errorMessage={invoice.error_message}
						errorCode={invoice.error_code}
						onRetry={canSendNow ? () => onSend(invoice.ID) : undefined}
					/>
				);
			},
			filterFn: (row, id, value) => {
				return value.includes(row.getValue(id));
			},
		},
		...(cash ? [paymentStatusColumn] : []),
		{
			accessorKey: "createdAt",
			meta: { title: "billing.invoice.column.date" },
			header: ({ column }) => (
				<DataTableColumnHeader
					column={column}
					title={<Text uuid="billing.invoice.column.date" />}
				/>
			),
			cell: ({ row }) => (
				<RelativeDate date={row.original.CreatedAt as string} />
			),
		},
		{
			id: "email",
			meta: { title: "billing.document.email.column" },
			header: () => <Text uuid="billing.document.email.column" />,
			cell: ({ row }) => <SriDocumentEmailStatus doc={row.original} />,
			enableSorting: false,
		},
		{
			id: "actions",
			header: () => null,
			cell: ({ row }) => (
				<div className="flex justify-end gap-1">
					{onSend && row.original.status === "draft" && (
						<SendDocumentButton
							blocked={sendBlocked}
							onSend={() => onSend(row.original.ID)}
						/>
					)}
					{onCharge && (
						<ChargeButton invoice={row.original} onCharge={onCharge} />
					)}
					{onCreditNote && (
						<CreditNoteButton
							invoice={row.original}
							onCreditNote={onCreditNote}
						/>
					)}
					<SriDocumentEmailAction
						doc={row.original}
						buyerEmail={
							row.original.buyer_email ||
							row.original.customer?.email ||
							row.original.patient?.email
						}
						send={(email) => sendInvoiceEmail(row.original.ID, email)}
						onSent={onEmailed}
					/>
					<SriDocumentDownloads
						status={row.original.status}
						fileBase={`factura_${documentNumber(row.original)}`}
						accessKey={row.original.access_key}
						downloadRide={() => downloadInvoiceRide(row.original.ID)}
						downloadXml={() => downloadInvoiceXml(row.original.ID)}
					/>
				</div>
			),
			enableSorting: false,
			enableHiding: false,
		},
	];
}
