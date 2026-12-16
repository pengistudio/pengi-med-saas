import type { ServiceResponse } from "@pengi/shared";
import type { DataTableColumnDef } from "@pengi/ui";
import { DataTableColumnHeader, Text } from "@pengi/ui";
import {
	type CreditNote,
	type DebitNote,
	downloadCreditNoteRide,
	downloadCreditNoteXml,
	downloadDebitNoteRide,
	downloadDebitNoteXml,
	getAllCreditNotes,
	getAllDebitNotes,
	type SriDocumentEmailResult,
	type SriDocumentPath,
	sendCreditNoteEmail,
	sendDebitNoteEmail,
} from "@/api/billing-service";
import type { PaginatedResponse } from "@/api/clinical-service";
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
import { documentNumber } from "@/lib/billing/sri-documents";

/** A credit or debit note: the fields both lists show. */
export type SriNote = CreditNote | DebitNote;

type ListParams = {
	page?: number;
	limit?: number;
	search?: string;
	status?: string;
};

/** What differs between the credit note and the debit note lists. */
export interface SriNoteKind {
	path: Extract<SriDocumentPath, "credit-notes" | "debit-notes">;
	/** i18n prefix: billing.credit_note / billing.debit_note. */
	keyPrefix: "billing.credit_note" | "billing.debit_note";
	/** Fallback RIDE file name prefix. */
	filePrefix: string;
	list: (
		params: ListParams,
	) => Promise<ServiceResponse<PaginatedResponse<SriNote>>>;
	downloadRide: (id: number) => Promise<ServiceResponse<Blob>>;
	downloadXml: (id: number) => Promise<ServiceResponse<Blob>>;
	sendEmail: (
		id: number,
		email: string,
	) => Promise<ServiceResponse<SriDocumentEmailResult>>;
	/** Credit notes show their reason (debit notes carry one per motive). */
	showReason: boolean;
	/** The list's texts, each key written out so the key test checks it. */
	labels: (textGet: (key: string) => string) => SriNoteLabels;
}

export interface SriNoteLabels {
	title: string;
	description: string;
	createButton: string;
	processSelected: string;
	searchPlaceholder: string;
	columnSequential: string;
	columnInvoice: string;
	columnReason: string;
}

export const CREDIT_NOTE_KIND: SriNoteKind = {
	path: "credit-notes",
	keyPrefix: "billing.credit_note",
	filePrefix: "nota_credito",
	list: getAllCreditNotes,
	downloadRide: downloadCreditNoteRide,
	downloadXml: downloadCreditNoteXml,
	sendEmail: sendCreditNoteEmail,
	showReason: true,
	labels: (textGet) => ({
		title: textGet("dashboard.billing.credit-notes"),
		description: textGet("billing.credit_note.page.description"),
		createButton: textGet("billing.credit_note.create.button"),
		processSelected: textGet("billing.credit_note.process.selected"),
		searchPlaceholder: textGet("billing.credit_note.search.placeholder"),
		columnSequential: textGet("billing.credit_note.column.sequential"),
		columnInvoice: textGet("billing.credit_note.column.invoice"),
		columnReason: textGet("billing.credit_note.column.reason"),
	}),
};

export const DEBIT_NOTE_KIND: SriNoteKind = {
	path: "debit-notes",
	keyPrefix: "billing.debit_note",
	filePrefix: "nota_debito",
	list: getAllDebitNotes,
	downloadRide: downloadDebitNoteRide,
	downloadXml: downloadDebitNoteXml,
	sendEmail: sendDebitNoteEmail,
	showReason: false,
	labels: (textGet) => ({
		title: textGet("dashboard.billing.debit-notes"),
		description: textGet("billing.debit_note.page.description"),
		createButton: textGet("billing.debit_note.create.button"),
		processSelected: textGet("billing.debit_note.process.selected"),
		searchPlaceholder: textGet("billing.debit_note.search.placeholder"),
		columnSequential: textGet("billing.debit_note.column.sequential"),
		columnInvoice: textGet("billing.debit_note.column.invoice"),
		// Debit notes have no reason column.
		columnReason: "",
	}),
};

/** Row actions the list wires in; absent ones are not offered. */
export interface SriNoteActions {
	/** (Re)send to the SRI; absent without SEND_SRI_DOCUMENT. */
	onSend?: (id: number) => void | Promise<void>;
	/** The clinic is not ready to issue: sending shows disabled. */
	sendBlocked?: boolean;
	onEmailed?: () => void;
}

/** Columns of the credit note and debit note lists. */
export function getSriNoteColumns(
	kind: SriNoteKind,
	labels: SriNoteLabels,
	actions: SriNoteActions,
): DataTableColumnDef<SriNote>[] {
	const { onSend, sendBlocked = false, onEmailed } = actions;
	const canSendNow = onSend && !sendBlocked;
	const reasonColumn: DataTableColumnDef<SriNote> = {
		accessorKey: "reason",
		meta: { title: `${kind.keyPrefix}.column.reason`, phone: "subtitle" },
		header: ({ column }) => (
			<DataTableColumnHeader column={column} title={labels.columnReason} />
		),
		cell: ({ row }) => (
			<span className="text-muted-foreground line-clamp-1 max-w-xs">
				{"reason" in row.original ? row.original.reason : ""}
			</span>
		),
	};

	return [
		selectColumn<SriNote>(),
		{
			accessorKey: "sequential",
			meta: { title: `${kind.keyPrefix}.column.sequential`, phone: "title" },
			header: ({ column }) => (
				<DataTableColumnHeader
					column={column}
					title={labels.columnSequential}
				/>
			),
			cell: ({ row }) => (
				<span className="font-medium">
					{documentNumber(row.original)}
					<SriDocumentEnvironmentBadge
						environment={row.original.sri_environment}
					/>
				</span>
			),
		},
		{
			accessorKey: "invoice.sequential",
			meta: {
				title: `${kind.keyPrefix}.column.invoice`,
				...(kind.showReason ? {} : { phone: "subtitle" as const }),
			},
			header: ({ column }) => (
				<DataTableColumnHeader column={column} title={labels.columnInvoice} />
			),
			cell: ({ row }) => {
				const invoice = row.original.invoice;
				return <span>{invoice ? documentNumber(invoice) : "—"}</span>;
			},
		},
		...(kind.showReason ? [reasonColumn] : []),
		{
			accessorKey: "total",
			meta: { title: "billing.invoice.column.total", phone: "end" },
			header: ({ column }) => (
				<DataTableColumnHeader
					column={column}
					title={<Text uuid="billing.invoice.column.total" />}
				/>
			),
			cell: ({ row }) => (
				<Money
					amount={Number(row.original.total)}
					className="font-mono text-right font-medium"
				/>
			),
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
				const note = row.original;
				return (
					<InvoiceStatusBadge
						status={note.status}
						errorMessage={note.error_message}
						errorCode={note.error_code}
						onRetry={canSendNow ? () => onSend(note.ID) : undefined}
					/>
				);
			},
			filterFn: (row, id, value) => value.includes(row.getValue(id)),
		},
		{
			id: "email",
			meta: { title: "billing.document.email.column" },
			header: () => <Text uuid="billing.document.email.column" />,
			cell: ({ row }) => <SriDocumentEmailStatus doc={row.original} />,
			enableSorting: false,
		},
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
			id: "actions",
			header: () => null,
			cell: ({ row }) => {
				const note = row.original;
				return (
					<div className="flex justify-end gap-1">
						{onSend && note.status === "draft" && (
							<SendDocumentButton
								blocked={sendBlocked}
								onSend={() => onSend(note.ID)}
							/>
						)}
						<SriDocumentEmailAction
							doc={note}
							buyerEmail={
								note.invoice?.buyer_email || note.invoice?.patient?.email
							}
							send={(email) => kind.sendEmail(note.ID, email)}
							onSent={onEmailed}
						/>
						<SriDocumentDownloads
							status={note.status}
							fileBase={`${kind.filePrefix}_${documentNumber(note)}`}
							accessKey={note.access_key}
							downloadRide={() => kind.downloadRide(note.ID)}
							downloadXml={() => kind.downloadXml(note.ID)}
						/>
					</div>
				);
			},
			enableSorting: false,
			enableHiding: false,
		},
	];
}
