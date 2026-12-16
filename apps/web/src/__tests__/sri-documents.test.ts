import { describe, expect, it } from "vitest";
import type { BillingReadiness, InvoiceItem } from "@/api/billing-service";
import {
	batchFailures,
	creditableLines,
	creditedByProduct,
	creditSubtotalExceeded,
	documentTotals,
	finalConsumerOverLimit,
	hasTransientStatus,
	invoiceBuyerName,
	isSendable,
	proportionalDiscount,
	STATUS_FILTERS,
	sendBlock,
	summarizeBatch,
} from "@/lib/billing/sri-documents";
import {
	isValidPatientDocument,
	normalizePatientDocument,
} from "@/lib/patient-document";
import {
	nonCanonicalRimpe,
	rimpeLegend,
	rimpeOption,
} from "@/sections/forms/billing/sri-info-form";

const readiness = (ready: boolean): BillingReadiness => ({
	ready,
	environment: "production",
	checks: [],
});

describe("sendBlock", () => {
	it("blocks without permission, whatever the readiness", () => {
		expect(sendBlock(false, readiness(true))).toBe("permission");
	});
	it("blocks when the checklist has a blocking failure", () => {
		expect(sendBlock(true, readiness(false))).toBe("not_ready");
	});
	it("does not block on an unknown readiness: the API decides", () => {
		expect(sendBlock(true, null)).toBeNull();
		expect(sendBlock(true, readiness(true))).toBeNull();
	});
});

describe("statuses", () => {
	it("offers a draft filter and sends drafts and failures", () => {
		expect(STATUS_FILTERS.map((f) => f.value)).toContain("draft");
		expect(isSendable("draft")).toBe(true);
		expect(isSendable("rejected")).toBe(true);
		expect(isSendable("authorized")).toBe(false);
		expect(isSendable("processing")).toBe(false);
	});
	it("polls only while the SRI is working", () => {
		expect(hasTransientStatus([{ status: "validated" }])).toBe(true);
		expect(
			hasTransientStatus([{ status: "draft" }, { status: "failed" }]),
		).toBe(false);
	});
});

describe("batchFailures", () => {
	const t = (key: string) => `T(${key})`;
	it("translates the batch route's i18n keys and skips queued ones", () => {
		expect(
			batchFailures(
				{
					queued: 1,
					failed: 2,
					results: [
						{ id: 1, status: "queued" },
						{ id: 2, status: "error", message: "billing.sri.error.x" },
						{ id: 3, status: "error" },
					],
				},
				t,
				"fallback",
			),
		).toEqual([
			{ id: 2, reason: "T(billing.sri.error.x)" },
			{ id: 3, reason: "T(fallback)" },
		]);
	});
	it("summarizes a partial batch: counts and each failed document", () => {
		const t = (key: string, values?: Record<string, number>) =>
			values ? `${key} ${JSON.stringify(values)}` : `T(${key})`;
		const summary = summarizeBatch(
			{
				queued: 2,
				failed: 1,
				results: [
					{ id: 1, status: "queued" },
					{ id: 2, status: "queued" },
					{
						id: 3,
						status: "error",
						message: "billing.sri.error.signature_expired",
						error_code: "E-BILL-010",
					},
				],
			},
			t,
		);
		expect(summary.done).toBe(2);
		expect(summary.title).toBe(
			'billing.document.batch.send.summary {"done":2,"failed":1}',
		);
		expect(summary.failures).toEqual([
			{ id: 3, reason: "T(billing.sri.error.signature_expired)" },
		]);
	});
});

describe("documentTotals", () => {
	it("shows the gross subtotal and the discount once", () => {
		const totals = documentTotals([
			{
				quantity: 2,
				unit_price: 50,
				discount: 10,
				iva_rate: 0.15,
				ice_rate: 0,
			},
			{ quantity: 1, unit_price: 20, discount: 0, iva_rate: 0, ice_rate: 0 },
		]);
		expect(totals.gross).toBe(120);
		expect(totals.discount).toBe(10);
		expect(totals.tax).toBeCloseTo(13.5);
		expect(totals.total).toBeCloseTo(123.5);
	});
});

describe("finalConsumerOverLimit", () => {
	it("warns only for Consumidor Final above $50", () => {
		expect(finalConsumerOverLimit(true, 50)).toBe(false);
		expect(finalConsumerOverLimit(true, 50.01)).toBe(true);
		expect(finalConsumerOverLimit(false, 500)).toBe(false);
	});
});

const line = (over: Partial<InvoiceItem>): InvoiceItem => ({
	product_id: 1,
	description: "Consulta",
	quantity: 1,
	unit_price: 40,
	discount: 0,
	tax_percentage: "0",
	tax_code: "2",
	tax_rate: 0,
	ice_tax: 0,
	subtotal: 40,
	tax_amount: 0,
	total: 40,
	...over,
});

describe("creditableLines", () => {
	it("merges the lines of a product, keeping the first line's price and tax", () => {
		const lines = creditableLines([
			line({ quantity: 2, discount: 4 }),
			line({ quantity: 1, unit_price: 99, discount: 2 }),
			line({
				product_id: 2,
				description: "Eco",
				tax_percentage: "4",
				tax_rate: 0.15,
			}),
		]);
		expect(lines).toHaveLength(2);
		expect(lines[0]).toMatchObject({
			product_id: 1,
			unit_price: 40,
			billed: 3,
			discount: 6,
			max: 3,
		});
		expect(lines[1]).toMatchObject({ product_id: 2, tax_rate: 0.15, max: 1 });
	});
	it("subtracts what earlier credit notes credited, never below 0", () => {
		const [first] = creditableLines([line({ quantity: 3 })], { 1: 5 });
		expect(first.credited).toBe(5);
		expect(first.max).toBe(0);
	});
	it("is empty when the invoice came without its lines", () => {
		expect(creditableLines(null)).toEqual([]);
	});
	it("applies the invoice discount proportionally", () => {
		const [first] = creditableLines([line({ quantity: 4, discount: 10 })]);
		expect(proportionalDiscount(first, 1)).toBe(2.5);
		expect(proportionalDiscount(first, 0)).toBe(0);
	});
});

describe("patient document", () => {
	it("validates a cédula by its check digit", () => {
		expect(isValidPatientDocument("cedula", "1710034065")).toBe(true);
		expect(isValidPatientDocument("cedula", "1710034066")).toBe(false);
	});
	it("accepts a passport, normalized to uppercase without spaces", () => {
		expect(isValidPatientDocument("passport", "ab 12345")).toBe(true);
		expect(normalizePatientDocument("passport", "ab 12345")).toBe("AB12345");
		expect(isValidPatientDocument("passport", "ab1")).toBe(false);
	});
});

describe("RIMPE legend", () => {
	it("round-trips the canonical legends and maps anything else to none", () => {
		expect(rimpeLegend(rimpeOption("CONTRIBUYENTE RÉGIMEN RIMPE"))).toBe(
			"CONTRIBUYENTE RÉGIMEN RIMPE",
		);
		expect(
			rimpeLegend(rimpeOption("CONTRIBUYENTE NEGOCIO POPULAR - RÉGIMEN RIMPE")),
		).toBe("CONTRIBUYENTE NEGOCIO POPULAR - RÉGIMEN RIMPE");
		expect(rimpeOption("")).toBe("none");
		expect(rimpeLegend("none")).toBe("");
	});

	it("flags a stored legend no option represents, so it is not dropped silently", () => {
		expect(nonCanonicalRimpe("RIMPE")).toBe("RIMPE");
		expect(nonCanonicalRimpe("CONTRIBUYENTE RÉGIMEN RIMPE")).toBeNull();
		expect(nonCanonicalRimpe("")).toBeNull();
		expect(nonCanonicalRimpe(undefined)).toBeNull();
	});
});

describe("summarizeBatch outcomes", () => {
	const t = (key: string, values?: Record<string, number>) =>
		values ? `${key} ${JSON.stringify(values)}` : `T(${key})`;
	const refused = (id: number, message: string) => ({
		id,
		status: "error" as const,
		message,
		error_code:
			message === "billing.invoice.error.already_authorized"
				? "E-BILL-037"
				: "E-BILL-002",
	});

	it("reads a batch where every document was already authorized as that, not a failure", () => {
		const summary = summarizeBatch(
			{
				queued: 0,
				failed: 2,
				results: [
					refused(1, "billing.invoice.error.already_authorized"),
					refused(2, "billing.invoice.error.already_authorized"),
				],
			},
			t,
		);
		expect(summary.failures).toEqual([]);
		expect(summary.doneTitle).toBe(
			"T(billing.document.batch.send.already_authorized)",
		);
	});

	it("recognizes E-BILL-037 by its code alone", () => {
		const summary = summarizeBatch(
			{
				queued: 0,
				failed: 1,
				results: [{ id: 1, status: "error", error_code: "E-BILL-037" }],
			},
			t,
		);
		expect(summary.failures).toEqual([]);
		expect(summary.doneTitle).toBe(
			"T(billing.document.batch.send.already_authorized)",
		);
	});

	it("keeps the per-document reasons when other causes are mixed in", () => {
		const summary = summarizeBatch(
			{
				queued: 0,
				failed: 2,
				results: [
					refused(1, "billing.invoice.error.already_authorized"),
					refused(2, "billing.invoice.error.not_found"),
				],
			},
			t,
		);
		expect(summary.failures).toHaveLength(2);
		// A partial batch names an already authorized one as such, even without a message.
		const partial = summarizeBatch(
			{
				queued: 1,
				failed: 1,
				results: [
					{ id: 1, status: "queued" },
					{ id: 2, status: "error", error_code: "E-BILL-037" },
				],
			},
			t,
		);
		expect(partial.failures).toEqual([
			{ id: 2, reason: "T(billing.invoice.error.already_authorized)" },
		]);
		expect(summary.title).toBe(
			'billing.document.batch.send.summary {"done":0,"failed":2}',
		);
	});

	it("titles a full success, which the service no longer toasts", () => {
		const summary = summarizeBatch({ queued: 2, failed: 0, results: [] }, t);
		expect(summary.failures).toEqual([]);
		expect(summary.doneTitle).toBe(
			'billing.document.batch.send.done {"done":2}',
		);
	});
});

describe("invoiceBuyerName", () => {
	const base = {
		buyer_name: "",
		buyer_identification: "",
		customer: null,
		patient: null,
	};

	it("names the snapshot, else the customer, else the patient", () => {
		expect(invoiceBuyerName({ ...base, buyer_name: "ACME S.A." })).toBe(
			"ACME S.A.",
		);
		expect(
			invoiceBuyerName({
				...base,
				customer: { name: "Clínica Norte" } as never,
			}),
		).toBe("Clínica Norte");
		expect(
			invoiceBuyerName({
				...base,
				patient: { first_name: "Ana", last_name: "Pérez" } as never,
			}),
		).toBe("Ana Pérez");
	});

	it("is empty only for Consumidor Final", () => {
		expect(
			invoiceBuyerName({
				...base,
				buyer_name: "CONSUMIDOR FINAL",
				buyer_identification: "9999999999999",
				patient: { first_name: "Ana", last_name: "Pérez" } as never,
			}),
		).toBe("");
		expect(invoiceBuyerName(base)).toBe("");
	});
});

describe("credit limits from the invoice detail", () => {
	const detailLine = (
		over: Partial<InvoiceItem> & { credited_quantity: number },
	) => ({ ...line(over), remaining_quantity: 0 });

	it("adds up what each product credited over its lines", () => {
		const items = [
			detailLine({ quantity: 2, credited_quantity: 2 }),
			detailLine({ quantity: 3, credited_quantity: 1 }),
			detailLine({ product_id: 2, credited_quantity: 0 }),
		];
		expect(creditedByProduct(items)).toEqual({ 1: 3, 2: 0 });
		const lines = creditableLines(items, creditedByProduct(items));
		expect(lines[0]).toMatchObject({ billed: 5, credited: 3, max: 2 });
		expect(lines[1]).toMatchObject({ billed: 1, credited: 0, max: 1 });
	});

	it("refuses a subtotal above what is left to credit, in cents", () => {
		expect(creditSubtotalExceeded(10.01, 10)).toBe(true);
		expect(creditSubtotalExceeded(10, 10)).toBe(false);
		// Float noise does not count as over.
		expect(creditSubtotalExceeded(0.1 + 0.2, 0.3)).toBe(false);
		expect(creditSubtotalExceeded(1, 0)).toBe(true);
	});

	it("lets the discount rounding (a cent per product) through to the API", () => {
		expect(creditSubtotalExceeded(10.01, 10, 1)).toBe(false);
		expect(creditSubtotalExceeded(10.02, 10, 1)).toBe(true);
	});
});
