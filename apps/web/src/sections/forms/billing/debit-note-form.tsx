import { useText } from "@pengi/shared";
import {
	Button,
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
	FormSelect,
	Text,
} from "@pengi/ui";
import { Plus, Trash } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { type UseFormReturn, useFieldArray } from "react-hook-form";
import { useNavigate } from "react-router";
import * as z from "zod";
import {
	createDebitNote,
	type Invoice,
	processDebitNoteSRI,
} from "@/api/billing-service";
import {
	AuthorizedInvoicePicker,
	usePreselectedInvoice,
} from "@/components/features/billing/authorized-invoice-picker";
import {
	SaveAndSendActions,
	useSendBlock,
} from "@/components/features/billing/save-and-send-actions";
import { SriReadinessBanner } from "@/components/features/billing/sri-readiness-banner";
import { useBillingReadiness } from "@/hooks/use-billing-readiness";
import { useSingleFlight } from "@/hooks/use-single-flight";
import { ivaLabel } from "@/lib/billing/labels";
import { documentTotals, ivaRate } from "@/lib/billing/sri-documents";
import {
	DEFAULT_IVA_PERCENTAGE_CODE,
	IVA_PERCENTAGE_CODE_LIST,
} from "@/lib/constants";

/** SRI tax code of IVA (tabla 16): the only tax a debit note motive carries. */
const IVA_TAX_CODE = "2";

const debitNoteMotiveSchema = z.object({
	reason: z.string().trim().min(1, "validation.required").max(300),
	value: z.number().min(0.01, "validation.min_0"),
	tax_percentage_code: z.enum(IVA_PERCENTAGE_CODE_LIST),
});

const formSchema = z.object({
	invoice_id: z.string().min(1, "validation.required"),
	motives: z.array(debitNoteMotiveSchema).min(1, "validation.min_1_item"),
});

const emptyMotive = () => ({
	reason: "",
	value: 0,
	tax_percentage_code: DEFAULT_IVA_PERCENTAGE_CODE,
});

export function DebitNoteForm() {
	const [loading, setLoading] = useState(false);
	const navigate = useNavigate();
	const { readiness } = useBillingReadiness();
	const { block } = useSendBlock(readiness);
	const sendRef = useRef(false);
	const once = useSingleFlight();
	const preselected = usePreselectedInvoice();

	// One submission at a time; the pressed button is read once, up front.
	const onSubmit = (values: z.infer<typeof formSchema>) =>
		once(() => submit(values, sendRef.current));

	async function submit(values: z.infer<typeof formSchema>, send: boolean) {
		setLoading(true);
		try {
			// The tarifa is derived by the API from the tabla 17 code: not sent.
			const res = await createDebitNote({
				invoice_id: Number.parseInt(values.invoice_id, 10),
				motives: values.motives.map((motive) => ({
					reason: motive.reason.trim(),
					value: motive.value,
					tax_code: IVA_TAX_CODE,
					tax_percentage_code: motive.tax_percentage_code,
				})),
			});
			if (!res.success) return;
			if (send && block === null) {
				await processDebitNoteSRI(res.data.ID);
			}
			navigate("/billing/debit-notes");
		} finally {
			setLoading(false);
		}
	}

	return (
		<Form
			schema={formSchema}
			onSubmit={onSubmit}
			defaultValues={{ invoice_id: "", motives: [emptyMotive()] }}
		>
			{(form) => (
				<DebitNoteFormInner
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

function DebitNoteFormInner({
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
	const { fields, append, remove } = useFieldArray({
		name: "motives",
		control: form.control,
	});
	const { textGet, formatMoney } = useText();
	const [invoice, setInvoice] = useState<Invoice | null>(null);

	const [appliedPreselect, setAppliedPreselect] = useState<number | null>(null);
	if (preselected && appliedPreselect !== preselected.ID) {
		setAppliedPreselect(preselected.ID);
		setInvoice(preselected);
	}

	useEffect(() => {
		form.setValue("invoice_id", invoice ? invoice.ID.toString() : "", {
			shouldValidate: form.formState.isSubmitted,
		});
	}, [invoice, form]);

	const motivesWatch: z.infer<typeof debitNoteMotiveSchema>[] =
		form.watch("motives") ?? [];
	const asLine = (
		motive: z.infer<typeof debitNoteMotiveSchema> | undefined,
	) => ({
		quantity: 1,
		unit_price: motive?.value || 0,
		discount: 0,
		iva_rate: ivaRate(motive?.tax_percentage_code),
		ice_rate: 0,
	});
	const totals = documentTotals(motivesWatch.map(asLine));

	const taxOptions = IVA_PERCENTAGE_CODE_LIST.map((code) => ({
		value: code,
		label: ivaLabel(textGet, code),
	}));

	return (
		<div className="space-y-6">
			<SriReadinessBanner readiness={readiness} />
			<Card>
				<CardHeader>
					<CardTitle>
						<Text uuid="billing.debit_note.create.title" />
					</CardTitle>
					<CardDescription>
						<Text uuid="billing.debit_note.create.description" />
					</CardDescription>
				</CardHeader>
				<CardContent className="space-y-4">
					<Field>
						<FieldLabel>{textGet("billing.debit_note.invoice")}</FieldLabel>
						<AuthorizedInvoicePicker
							value={invoice}
							onChange={setInvoice}
							placeholder={textGet("billing.debit_note.invoice.placeholder")}
						/>
						<FieldError errors={[form.formState.errors.invoice_id]} />
					</Field>
				</CardContent>
			</Card>

			<Card>
				<CardHeader className="flex flex-row items-center justify-between">
					<CardTitle>
						<Text uuid="billing.debit_note.motives" />
					</CardTitle>
					<div className="flex items-center gap-4">
						<span className="whitespace-nowrap text-sm font-medium">
							<Text uuid="billing.invoice.total" />: {formatMoney(totals.total)}
						</span>
						<Button
							type="button"
							variant="outline"
							size="sm"
							onClick={() => append(emptyMotive())}
						>
							<Plus className="mr-2 h-4 w-4" />
							<Text uuid="billing.debit_note.motive.add" />
						</Button>
					</div>
				</CardHeader>
				<CardContent className="space-y-4">
					{fields.map((field, index) => (
						<div
							key={field.id}
							className="grid items-end gap-2 rounded-md border p-4 lg:grid-cols-[3fr_2fr_2fr_2fr_1fr]"
						>
							<FormInput
								field={form}
								name={`motives.${index}.reason`}
								label={textGet("billing.debit_note.motive.reason")}
								placeholder={textGet(
									"billing.debit_note.motive.reason.placeholder",
								)}
							/>
							<FormInput
								type="number"
								step="0.01"
								min={0}
								field={form}
								name={`motives.${index}.value`}
								label={textGet("billing.debit_note.motive.value")}
							/>
							<FormSelect
								field={form}
								name={`motives.${index}.tax_percentage_code`}
								label={textGet("billing.debit_note.motive.tax")}
								options={taxOptions}
							/>
							<Field className="flex h-full flex-col justify-end">
								<FieldLabel className="mb-2">
									{textGet("billing.invoice.item.total")}
								</FieldLabel>
								<div className="flex h-9 items-center rounded-md border bg-muted/30 px-3 text-sm font-medium">
									{formatMoney(
										documentTotals([asLine(motivesWatch[index])]).total,
									)}
								</div>
							</Field>
							<div className="flex justify-end pb-2">
								<Button
									type="button"
									variant="destructive"
									size="icon"
									onClick={() => remove(index)}
									disabled={fields.length === 1}
									aria-label={textGet("billing.debit_note.motive.remove")}
								>
									<Trash className="h-4 w-4" />
								</Button>
							</div>
						</div>
					))}
				</CardContent>
			</Card>

			<Card>
				<CardContent>
					<div className="flex w-full justify-end">
						<div className="w-full space-y-2 md:w-1/3">
							<div className="flex justify-between text-muted-foreground">
								<span>
									<Text uuid="billing.invoice.subtotal" />
								</span>
								<span>{formatMoney(totals.gross)}</span>
							</div>
							<div className="flex justify-between text-muted-foreground">
								<span>
									<Text uuid="billing.invoice.tax" />
								</span>
								<span>{formatMoney(totals.tax)}</span>
							</div>
							<div className="flex justify-between border-t pt-2 text-lg font-bold">
								<span>
									<Text uuid="billing.invoice.total" />
								</span>
								<span>{formatMoney(totals.total)}</span>
							</div>
						</div>
					</div>
				</CardContent>
			</Card>

			<SaveAndSendActions
				loading={loading}
				readiness={readiness}
				saveLabel={<Text uuid="billing.debit_note.save" />}
				onIntent={onIntent}
			/>
		</div>
	);
}
