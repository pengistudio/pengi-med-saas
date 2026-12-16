import { FINAL_CONSUMER_IDENTIFICATION } from "@pengi/shared";
import type {
	BatchQueueResult,
	BillingReadiness,
	Invoice,
	InvoiceItem,
} from "@/api/billing-service";
import {
	FINAL_CONSUMER_MAX_TOTAL,
	IVA_PERCENTAGE_CODES_AS_NUMBER,
	type TaxPercentageCode,
} from "@/lib/constants";

/**
 * The buyer an invoice names: signed snapshot, else the chosen customer, else
 * the patient. "" for Consumidor Final (its 9999999999999 snapshot, or a
 * draft with neither customer nor patient): callers show their own label.
 */
export function invoiceBuyerName(
	invoice: Pick<
		Invoice,
		"buyer_name" | "buyer_identification" | "customer" | "patient"
	>,
): string {
	if (invoice.buyer_identification === FINAL_CONSUMER_IDENTIFICATION) return "";
	if (invoice.buyer_name) return invoice.buyer_name;
	if (invoice.customer?.name) return invoice.customer.name;
	if (invoice.patient)
		return `${invoice.patient.first_name} ${invoice.patient.last_name}`.trim();
	return "";
}

/** Statuses the SRI pipeline is still working on: lists poll while any shows. */
export const TRANSIENT_STATUSES = [
	"pending",
	"processing",
	"signed",
	"validated",
] as const;

export const hasTransientStatus = (docs: { status: string }[]) =>
	docs.some((d) =>
		(TRANSIENT_STATUSES as readonly string[]).includes(d.status),
	);

/** Row tint of the SRI document lists: red when refused, amber when offline. */
export function sriStatusRowClass(status: string): string {
	if (status === "failed" || status === "rejected")
		return "bg-destructive/5 hover:bg-destructive/10";
	if (status === "connection_error")
		return "bg-amber-500/5 hover:bg-amber-500/10";
	return "";
}

/** Statuses a document can be (re)sent from. */
export const SENDABLE_STATUSES = [
	"draft",
	"failed",
	"rejected",
	"connection_error",
] as const;

export const isSendable = (status: string) =>
	(SENDABLE_STATUSES as readonly string[]).includes(status);

/** Status filter of the SRI document lists (value = comma-separated statuses). */
export const STATUS_FILTERS = [
	{ value: "all", labelKey: "billing.filter.all" },
	{ value: "draft", labelKey: "billing.filter.draft" },
	{
		value: "pending,processing,signed,validated",
		labelKey: "billing.filter.pending",
	},
	{ value: "failed,rejected", labelKey: "billing.filter.failed" },
	{ value: "connection_error", labelKey: "billing.filter.connection_error" },
	{ value: "authorized", labelKey: "billing.filter.authorized" },
] as const;

/** 001-001-000000123 */
export const documentNumber = (doc: {
	establishment_code: string;
	emission_point_code: string;
	sequential: string;
}) => `${doc.establishment_code}-${doc.emission_point_code}-${doc.sequential}`;

/**
 * Why sending is not possible now, or null when it is: no permission, or the
 * readiness checklist has a blocking failure. A readiness that could not be
 * loaded does not block: the API is the authority and will refuse.
 */
export type SendBlock = "permission" | "not_ready" | null;

export function sendBlock(
	canSend: boolean,
	readiness: BillingReadiness | null,
): SendBlock {
	if (!canSend) return "permission";
	if (readiness && !readiness.ready) return "not_ready";
	return null;
}

/** One failed document of a batch send, ready to show. */
export interface BatchFailure {
	id: number;
	/** Translated reason. */
	reason: string;
}

/** Outcome of a batch action (send or delete) over the selected documents. */
export interface BatchSummary {
	/** Title when some failed (translated). */
	title: string;
	/** Title when nothing failed; without it a full success shows nothing. */
	doneTitle?: string;
	done: number;
	failures: BatchFailure[];
}

/**
 * The failed documents of a batch send. The batch routes answer each reason
 * as an i18n key (the envelope only translates the top-level message).
 */
export function batchFailures(
	result: BatchQueueResult,
	translate: (key: string) => string,
	fallbackKey: string,
): BatchFailure[] {
	return result.results
		.filter((r) => r.status === "error")
		.map((r) => ({
			id: r.id,
			reason: translate(
				r.message ||
					(r.error_code === "E-BILL-037"
						? "billing.invoice.error.already_authorized"
						: fallbackKey),
			),
		}));
}

/** A line's amounts as the API computes them (ICE first, IVA on base + ICE). */
export function lineAmounts(line: {
	quantity: number;
	unit_price: number;
	discount: number;
	/** IVA tarifa as a fraction. */
	iva_rate: number;
	/** ICE rate as a fraction. */
	ice_rate: number;
}) {
	const gross = (line.quantity || 0) * (line.unit_price || 0);
	const discount = line.discount || 0;
	const base = gross - discount;
	const ice = base * (line.ice_rate || 0);
	const tax = ice + (base + ice) * (line.iva_rate || 0);
	return { gross, discount, base, tax, total: base + tax };
}

/** Sum of the lines: gross before discount, discount, tax and total. */
export function documentTotals(lines: Parameters<typeof lineAmounts>[0][]) {
	return lines.reduce(
		(acc, line) => {
			const a = lineAmounts(line);
			return {
				gross: acc.gross + a.gross,
				discount: acc.discount + a.discount,
				tax: acc.tax + a.tax,
				total: acc.total + a.total,
			};
		},
		{ gross: 0, discount: 0, tax: 0, total: 0 },
	);
}

/** IVA tarifa of a tabla 17 code; unknown codes count as 0. */
export const ivaRate = (code: string | undefined) =>
	IVA_PERCENTAGE_CODES_AS_NUMBER[code as TaxPercentageCode] ?? 0;

/** Consumidor Final may not be the buyer above $50 (SRI). */
export const finalConsumerOverLimit = (
	isFinalConsumer: boolean,
	total: number,
) => isFinalConsumer && total > FINAL_CONSUMER_MAX_TOTAL;

/** A product of an invoice a credit note may credit. */
export interface CreditableLine {
	product_id: number;
	description: string;
	unit_price: number;
	tax_percentage: string;
	/** IVA tarifa as a fraction. */
	tax_rate: number;
	ice_tax: number;
	billed: number;
	/** Units already credited by earlier credit notes (0 when unknown). */
	credited: number;
	/** billed − credited, never below 0. */
	max: number;
	/** The invoice's discount for all the billed units of the product. */
	discount: number;
}

/**
 * The invoice lines a credit note may credit, one per product: the API sums
 * every line of a product and copies the first line's description, price and
 * tax (credit-note-limits.go), so the form does the same.
 */
export function creditableLines(
	items: InvoiceItem[] | null | undefined,
	credited: Record<number, number> = {},
): CreditableLine[] {
	const byProduct = new Map<number, CreditableLine>();
	for (const item of items ?? []) {
		const existing = byProduct.get(item.product_id);
		if (existing) {
			existing.billed += item.quantity;
			existing.discount += item.discount || 0;
			continue;
		}
		byProduct.set(item.product_id, {
			product_id: item.product_id,
			description: item.description,
			unit_price: item.unit_price,
			tax_percentage: item.tax_percentage,
			tax_rate: item.tax_rate,
			ice_tax: item.ice_tax || 0,
			billed: item.quantity,
			credited: 0,
			max: 0,
			discount: item.discount || 0,
		});
	}
	return [...byProduct.values()].map((line) => {
		const done = credited[line.product_id] ?? 0;
		return { ...line, credited: done, max: Math.max(0, line.billed - done) };
	});
}

/** Message key the batch routes give a document the SRI already authorized. */
export const ALREADY_AUTHORIZED_KEY =
	"billing.invoice.error.already_authorized";

/** E-BILL-037 (ErrBillingAlreadyAuthorized): the SRI already authorized it. */
export const ALREADY_AUTHORIZED_CODE = "E-BILL-037";

const isAlreadyAuthorized = (item: BatchQueueResult["results"][number]) =>
	item.error_code === ALREADY_AUTHORIZED_CODE ||
	item.message === ALREADY_AUTHORIZED_KEY;

/**
 * What a batch send left behind, ready for BatchResultSummary: the title
 * with the counts and each failed document's reason. The service does not
 * toast a 200, so a full success gets its own title (`doneTitle`), and a
 * batch where every document was already authorized (200, queued 0) reads as
 * that, not as a failure.
 */
export function summarizeBatch(
	result: BatchQueueResult,
	textGet: (key: string, values?: Record<string, number>) => string,
): BatchSummary {
	const results = result.results ?? [];
	const refused = results.filter((r) => r.status === "error");
	if (
		result.queued === 0 &&
		refused.length > 0 &&
		refused.every(isAlreadyAuthorized)
	) {
		const title = textGet("billing.document.batch.send.already_authorized");
		return { title, doneTitle: title, done: 0, failures: [] };
	}
	const failures = batchFailures(
		{ ...result, results },
		textGet,
		"billing.document.batch.send.unknown_error",
	);
	return {
		title: textGet("billing.document.batch.send.summary", {
			done: result.queued,
			failed: failures.length,
		}),
		doneTitle: textGet("billing.document.batch.send.done", {
			done: result.queued,
		}),
		done: result.queued,
		failures,
	};
}

/**
 * Units each product already credited: the detail spreads a product's
 * credited units over its lines, so they add up per product_id.
 */
export function creditedByProduct(
	items: { product_id: number; credited_quantity: number }[] | null | undefined,
): Record<number, number> {
	const out: Record<number, number> = {};
	for (const item of items ?? []) {
		out[item.product_id] =
			(out[item.product_id] ?? 0) + (item.credited_quantity || 0);
	}
	return out;
}

/**
 * Whether a credit note subtotal (before taxes) exceeds what is left to
 * credit on the invoice (the API answers 409 E-BILL-034). Compared in cents,
 * like the API. The preview spreads the discount evenly while the API gives
 * a product's last unit the remainder, so the preview may be off by a cent
 * per product: `toleranceCents` absorbs that so the form never blocks a note
 * the API would accept (the API still checks the exact amount).
 */
export const creditSubtotalExceeded = (
	subtotal: number,
	remainingSubtotal: number,
	toleranceCents = 0,
) =>
	Math.round(subtotal * 100) >
	Math.round(remainingSubtotal * 100) + toleranceCents;

/** The invoice's proportional discount for `quantity` units of a line. */
export const proportionalDiscount = (line: CreditableLine, quantity: number) =>
	line.billed > 0
		? Math.round((line.discount * quantity * 100) / line.billed) / 100
		: 0;
