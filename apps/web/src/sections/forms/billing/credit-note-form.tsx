import { useText } from "@pengi/shared";
import {
	Card,
	CardContent,
	CardDescription,
	CardHeader,
	CardTitle,
	Field,
	FieldError,
	FieldLabel,
	Form,
	FormInput,
	FormTextArea,
	Text,
} from "@pengi/ui";
import { type ReactNode, useEffect, useMemo, useRef, useState } from "react";
import type { UseFormReturn } from "react-hook-form";
import { useNavigate } from "react-router";
import * as z from "zod";
import {
	createCreditNote,
	getInvoiceById,
	type Invoice,
	type InvoiceDetail,
	processCreditNoteSRI,
} from "@/api/billing-service";
import {
	AuthorizedInvoicePicker,
	usePreselectedInvoice,
} from "@/components/features/billing/authorized-invoice-picker";
import { ReadOnlyValue } from "@/components/features/billing/read-only-value";
import {
	SaveAndSendActions,
	useSendBlock,
} from "@/components/features/billing/save-and-send-actions";
import { SriReadinessBanner } from "@/components/features/billing/sri-readiness-banner";
import { useBillingReadiness } from "@/hooks/use-billing-readiness";
import { useSingleFlight } from "@/hooks/use-single-flight";
import { ivaLabel } from "@/lib/billing/labels";
import {
	type CreditableLine,
	creditableLines,
	creditedByProduct,
	creditSubtotalExceeded,
	documentTotals,
	proportionalDiscount,
} from "@/lib/billing/sri-documents";

const lineSchema = z.object({
	product_id: z.number(),
	quantity: z.coerce
		.number()
		.int("validation.integer")
		.min(0, "validation.min_0"),
	max: z.number(),
});

const formSchema = z.object({
	invoice_id: z.string().min(1, "validation.required"),
	reason: z.string().trim().min(1, "validation.required").max(300),
	items: z
		.array(lineSchema)
		.superRefine((items, ctx) => {
			items.forEach((item, index) => {
				if (item.quantity > item.max) {
					ctx.addIssue({
						code: "custom",
						path: [index, "quantity"],
						message: "billing.credit_note.quantity.over_max",
					});
				}
			});
		})
		.refine((items) => items.some((i) => i.quantity > 0), {
			message: "billing.credit_note.quantity.none",
		}),
});

type FormValues = z.infer<typeof formSchema>;

export function CreditNoteForm() {
	const [loading, setLoading] = useState(false);
	const navigate = useNavigate();
	const { readiness } = useBillingReadiness();
	const { block } = useSendBlock(readiness);
	const sendRef = useRef(false);
	const once = useSingleFlight();
	const preselected = usePreselectedInvoice();

	// One submission at a time; the pressed button is read once, up front.
	const onSubmit = (values: FormValues) =>
		once(() => submit(values, sendRef.current));

	async function submit(values: FormValues, send: boolean) {
		setLoading(true);
		try {
			const res = await createCreditNote({
				invoice_id: Number.parseInt(values.invoice_id, 10),
				reason: values.reason.trim(),
				items: values.items
					.filter((item) => item.quantity > 0)
					.map((item) => ({
						product_id: item.product_id,
						quantity: item.quantity,
					})),
			});
			if (!res.success) return;
			// The note is saved: a failed send leaves it in the list to retry.
			if (send && block === null) {
				await processCreditNoteSRI(res.data.ID);
			}
			navigate("/billing/credit-notes");
		} finally {
			setLoading(false);
		}
	}

	return (
		<Form
			schema={formSchema}
			onSubmit={onSubmit}
			defaultValues={{ invoice_id: "", reason: "", items: [] }}
		>
			{(form) => (
				<CreditNoteFormInner
					form={form}
					loading={loading}
					readiness={readiness}
					preselected={preselected}
					onIntent={(send) => {
						sendRef.current = send;
					}}
				/>
			)}
		</Form>
	);
}

function CreditNoteFormInner({
	form,
	loading,
	readiness,
	preselected,
	onIntent,
}: {
	// biome-ignore lint/suspicious/noExplicitAny: UseFormReturn<any> is acceptable here
	form: UseFormReturn<any>;
	loading: boolean;
	readiness: ReturnType<typeof useBillingReadiness>["readiness"];
	preselected: Invoice | null;
	onIntent: (send: boolean) => void;
}) {
	const { textGet, formatMoney } = useText();
	const [invoice, setInvoice] = useState<Invoice | null>(null);
	// The picked invoice with its lines and what is left to credit.
	const [detail, setDetail] = useState<InvoiceDetail | null>(null);
	const [detailFailed, setDetailFailed] = useState(false);
	const lines = useMemo(
		() =>
			detail
				? creditableLines(detail.items, creditedByProduct(detail.items))
				: [],
		[detail],
	);

	useEffect(() => {
		setDetail(null);
		setDetailFailed(false);
		if (!invoice) return;
		let cancelled = false;
		getInvoiceById(invoice.ID).then((res) => {
			if (cancelled) return;
			if (res.success) setDetail(res.data);
			else setDetailFailed(true);
		});
		return () => {
			cancelled = true;
		};
	}, [invoice]);

	// Opened from an invoice row: select it once it is known.
	const [appliedPreselect, setAppliedPreselect] = useState<number | null>(null);
	if (preselected && appliedPreselect !== preselected.ID) {
		setAppliedPreselect(preselected.ID);
		setInvoice(preselected);
	}

	// A new invoice replaces the lines: one per product, quantity 0.
	useEffect(() => {
		form.setValue("invoice_id", invoice ? invoice.ID.toString() : "");
		form.setValue(
			"items",
			lines.map((line) => ({
				product_id: line.product_id,
				quantity: 0,
				max: line.max,
			})),
		);
	}, [invoice, lines, form]);

	const quantities: { quantity: number }[] = form.watch("items") ?? [];
	const totals = documentTotals(
		lines.map((line, i) => {
			const quantity = Number(quantities[i]?.quantity) || 0;
			return {
				quantity,
				unit_price: line.unit_price,
				discount: proportionalDiscount(line, quantity),
				iva_rate: line.tax_rate,
				ice_rate: line.ice_tax,
			};
		}),
	);
	// Units may remain while the money does not (earlier notes, discounts).
	// The cap is before taxes; up to a cent per product is rounding (see
	// creditSubtotalExceeded), left to the API to decide.
	const creditedProducts = quantities.filter(
		(q) => (Number(q?.quantity) || 0) > 0,
	).length;
	const overTotal =
		!!detail &&
		creditSubtotalExceeded(
			totals.gross - totals.discount,
			detail.remaining_subtotal,
			// Without a discount the preview is exact: no slack.
			totals.discount > 0 ? creditedProducts : 0,
		);
	const itemsError = form.formState.errors.items?.root?.message as
		| string
		| undefined;

	return (
		<div className="space-y-6">
			<SriReadinessBanner readiness={readiness} />
			<Card>
				<CardHeader>
					<CardTitle>
						<Text uuid="billing.credit_note.create.title" />
					</CardTitle>
					<CardDescription>
						<Text uuid="billing.credit_note.create.description" />
					</CardDescription>
				</CardHeader>
				<CardContent className="space-y-4">
					<Field>
						<FieldLabel>{textGet("billing.credit_note.invoice")}</FieldLabel>
						<AuthorizedInvoicePicker
							value={invoice}
							onChange={setInvoice}
							placeholder={textGet("billing.credit_note.invoice.placeholder")}
						/>
						<FieldError errors={[form.formState.errors.invoice_id]} />
					</Field>
					<FormTextArea
						field={form}
						name="reason"
						label={textGet("billing.credit_note.reason")}
						placeholder={textGet("billing.credit_note.reason.placeholder")}
					/>
				</CardContent>
			</Card>

			<Card>
				<CardHeader>
					<CardTitle>
						<Text uuid="billing.invoice.items" />
					</CardTitle>
					<CardDescription>
						<Text uuid="billing.credit_note.items.desc" />
					</CardDescription>
				</CardHeader>
				<CardContent className="space-y-4">
					{!invoice && (
						<p className="text-sm text-muted-foreground">
							{textGet("billing.credit_note.items.pick_invoice")}
						</p>
					)}
					{invoice && !detail && !detailFailed && (
						<p className="text-sm text-muted-foreground" role="status">
							{textGet("common.loading")}
						</p>
					)}
					{(detailFailed || (detail && lines.length === 0)) && (
						<p className="text-sm text-muted-foreground" role="status">
							{textGet("billing.credit_note.items.unavailable")}
						</p>
					)}
					{lines.map((line, index) => (
						<CreditLine
							key={line.product_id}
							form={form}
							index={index}
							line={line}
							quantity={Number(quantities[index]?.quantity) || 0}
						/>
					))}
					{itemsError && <FieldError errors={[{ message: itemsError }]} />}
				</CardContent>
			</Card>

			<Card>
				<CardContent>
					<div className="flex w-full justify-end">
						<div className="w-full space-y-2 md:w-1/3">
							<SummaryRow
								label={<Text uuid="billing.invoice.subtotal" />}
								value={formatMoney(totals.gross)}
							/>
							<SummaryRow
								label={<Text uuid="billing.invoice.discount" />}
								value={`-${formatMoney(totals.discount)}`}
							/>
							<SummaryRow
								label={<Text uuid="billing.invoice.tax" />}
								value={formatMoney(totals.tax)}
							/>
							<div className="flex justify-between border-t pt-2 text-lg font-bold">
								<span>
									<Text uuid="billing.invoice.total" />
								</span>
								<span>{formatMoney(totals.total)}</span>
							</div>
							{totals.discount > 0 && (
								<p className="text-xs text-muted-foreground">
									{textGet("billing.credit_note.totals.estimate")}
								</p>
							)}
							{detail && (
								<SummaryRow
									label={<Text uuid="billing.credit_note.remaining_subtotal" />}
									value={formatMoney(detail.remaining_subtotal)}
								/>
							)}
							{overTotal && (
								<p role="alert" className="text-destructive text-sm">
									{textGet("billing.credit_note.subtotal.over_remaining", {
										amount: formatMoney(detail?.remaining_subtotal ?? 0),
									})}
								</p>
							)}
						</div>
					</div>
				</CardContent>
			</Card>

			<SaveAndSendActions
				loading={loading}
				readiness={readiness}
				saveLabel={<Text uuid="billing.credit_note.save" />}
				onIntent={onIntent}
				disabled={overTotal}
			/>
		</div>
	);
}

function SummaryRow({ label, value }: { label: ReactNode; value: string }) {
	return (
		<div className="flex justify-between text-muted-foreground">
			<span>{label}</span>
			<span>{value}</span>
		</div>
	);
}

/** One product of the invoice: frozen price and tax, only the quantity edits. */
function CreditLine({
	form,
	index,
	line,
	quantity,
}: {
	// biome-ignore lint/suspicious/noExplicitAny: UseFormReturn<any> is acceptable here
	form: UseFormReturn<any>;
	index: number;
	line: CreditableLine;
	quantity: number;
}) {
	const { textGet, formatMoney } = useText();
	const total = documentTotals([
		{
			quantity,
			unit_price: line.unit_price,
			discount: proportionalDiscount(line, quantity),
			iva_rate: line.tax_rate,
			ice_rate: line.ice_tax,
		},
	]).total;

	return (
		<div className="grid items-end gap-2 rounded-md border p-4 lg:grid-cols-[3fr_2fr_2fr_2fr_2fr]">
			<div className="min-w-0">
				<p className="truncate font-medium">{line.description}</p>
				<p className="text-xs text-muted-foreground">
					{textGet("billing.credit_note.line.available", {
						billed: line.billed,
						available: line.max,
					})}
				</p>
			</div>
			<ReadOnlyValue
				label={textGet("billing.invoice.item.price")}
				value={formatMoney(line.unit_price)}
			/>
			<ReadOnlyValue
				label={textGet("billing.invoice.item.tax")}
				value={ivaLabel(textGet, line.tax_percentage)}
			/>
			<FormInput
				type="number"
				min={0}
				max={line.max}
				step={1}
				field={form}
				name={`items.${index}.quantity`}
				label={textGet("billing.invoice.item.qty")}
				disabled={line.max === 0}
			/>
			<ReadOnlyValue
				label={textGet("billing.invoice.item.total")}
				value={formatMoney(total)}
			/>
		</div>
	);
}
