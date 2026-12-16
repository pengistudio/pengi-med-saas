import { useText } from "@pengi/shared";
import {
	Button,
	Card,
	CardContent,
	CardDescription,
	CardHeader,
	CardTitle,
	Combobox,
	ComboboxContent,
	ComboboxEmpty,
	ComboboxInput,
	ComboboxItem,
	ComboboxList,
	Field,
	FieldLabel,
	Form,
	FormInput,
	FormSelect,
	Label,
	RadioGroup,
	RadioGroupItem,
	Text,
} from "@pengi/ui";
import { AlertTriangle, ExternalLink, Plus, Trash } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { type UseFormReturn, useFieldArray } from "react-hook-form";
import { Link, useNavigate } from "react-router";
import * as z from "zod";
import {
	type CatalogItem,
	type Customer,
	createInvoice,
	getAllCatalogItems,
	processInvoiceSRI,
} from "@/api/billing-service";
import {
	getAllPatientsWithLastFollowUp,
	type Patient,
} from "@/api/clinical-service";
import {
	CustomerCombobox,
	NewCustomerDialog,
} from "@/components/features/billing/customer-picker";
import { ReadOnlyValue } from "@/components/features/billing/read-only-value";
import {
	SaveAndSendActions,
	useSendBlock,
} from "@/components/features/billing/save-and-send-actions";
import { SriReadinessBanner } from "@/components/features/billing/sri-readiness-banner";
import {
	type ChargeTarget,
	PaymentDialog,
} from "@/components/features/cash/payment-dialog";
import { useBillingReadiness } from "@/hooks/use-billing-readiness";
import { useEnabledFeatures } from "@/hooks/use-enabled-features";
import usePermission from "@/hooks/use-permission";
import { useSingleFlight } from "@/hooks/use-single-flight";
import { ivaLabel, paymentMethodLabel } from "@/lib/billing/labels";
import {
	documentNumber,
	documentTotals,
	finalConsumerOverLimit,
	ivaRate,
} from "@/lib/billing/sri-documents";
import {
	DEFAULT_PAYMENT_METHOD,
	FINAL_CONSUMER_MAX_TOTAL,
	PAYMENT_METHOD_CODES,
	PERMISSIONS,
} from "@/lib/constants";
import { cn } from "@/lib/utils";

// SRI forma de pago "01" = Sin utilización del sistema financiero (pago
// inmediato) — el único caso donde plazo/unidad de tiempo no aplican.
const CASH_PAYMENT_METHOD = DEFAULT_PAYMENT_METHOD;

const invoiceItemSchema = z.object({
	product_id: z.string().min(1, "validation.required"),
	description: z.string().min(1, "validation.required"),
	// uint in the backend: whole units only.
	quantity: z.number().int("validation.integer").min(1, "validation.min_1"),
	unit_price: z.number().min(0, "validation.min_0"),
	discount: z.number().min(0, "validation.min_0"),
	tax_rate: z.string().min(1, "validation.required"),
	ice_tax: z.number().min(0, "validation.min_0"),
});

const BILL_TO = ["patient", "customer", "final"] as const;
type BillTo = (typeof BILL_TO)[number];

const formSchema = z
	.object({
		bill_to: z.enum(BILL_TO),
		patient_id: z.string().optional(),
		customer_id: z.string().optional(),
		payment_method: z.string().min(1, "validation.required"),
		term: z.coerce.number().min(0, "validation.min_0"),
		time_unit: z.string().min(1, "validation.required"),
		items: z.array(invoiceItemSchema).min(1, "validation.min_1_item"),
	})
	.refine((v) => v.bill_to !== "customer" || !!v.customer_id, {
		path: ["customer_id"],
		message: "billing.invoice.bill_to.customer.required",
	});

const PATIENT_SEARCH_DEBOUNCE_MS = 300;
const PATIENT_RESULTS_LIMIT = 10;

function patientLabel(p: Patient) {
	const name = p.full_name || `${p.first_name} ${p.last_name}`;
	return `${name} - ${p.document}`;
}

/**
 * Patient combobox that searches on the server: the patient list is
 * paginated, so loading one page and filtering it here misses most patients.
 */
function PatientCombobox({
	value,
	onChange,
	disabled,
	placeholder,
}: {
	value: Patient | null;
	onChange: (patient: Patient | null) => void;
	disabled: boolean;
	placeholder: string;
}) {
	const { textGet } = useText();
	const [search, setSearch] = useState("");
	const [query, setQuery] = useState("");
	const [patients, setPatients] = useState<Patient[]>([]);

	// Debounce the typed text into the query sent to the server.
	useEffect(() => {
		const id = setTimeout(
			() => setQuery(search.trim()),
			PATIENT_SEARCH_DEBOUNCE_MS,
		);
		return () => clearTimeout(id);
	}, [search]);

	useEffect(() => {
		// Picking a patient writes its label into the input: nothing to search.
		if (!query || (value && query === patientLabel(value))) return;
		let cancelled = false;
		getAllPatientsWithLastFollowUp({
			search: query,
			limit: PATIENT_RESULTS_LIMIT,
		}).then((res) => {
			if (cancelled) return;
			setPatients(res.success ? (res.data?.items ?? []) : []);
		});
		return () => {
			cancelled = true;
		};
	}, [query, value]);

	return (
		<Combobox
			items={patients}
			filter={null}
			value={value}
			onValueChange={(p) => onChange((p as Patient | null) ?? null)}
			onInputValueChange={setSearch}
			itemToStringLabel={(p: Patient) => patientLabel(p)}
			isItemEqualToValue={(a: Patient, b: Patient) => a.ID === b.ID}
			disabled={disabled}
		>
			<ComboboxInput placeholder={placeholder} disabled={disabled} />
			<ComboboxContent>
				<ComboboxEmpty>{textGet("common.no_results")}</ComboboxEmpty>
				<ComboboxList>
					{(p: Patient) => (
						<ComboboxItem key={p.ID} value={p}>
							{patientLabel(p)}
						</ComboboxItem>
					)}
				</ComboboxList>
			</ComboboxContent>
		</Combobox>
	);
}

export function InvoiceForm() {
	const [catalogItems, setCatalogItems] = useState<CatalogItem[]>([]);
	const [loading, setLoading] = useState(false);
	const navigate = useNavigate();
	const { textGet } = useText();
	const { checkPermission } = usePermission();
	// Right after creating it, offer to charge the invoice at the cash desk.
	const canCharge =
		useEnabledFeatures().cash !== false &&
		checkPermission([PERMISSIONS.CASH.PERMISSION_CREATE_PAYMENT]);
	const [charging, setCharging] = useState<ChargeTarget | null>(null);
	const [catalogLoaded, setCatalogLoaded] = useState(false);
	const { readiness } = useBillingReadiness();
	const { block } = useSendBlock(readiness);
	// Which submit button was pressed: Guardar (draft) or Guardar y enviar.
	const sendRef = useRef(false);
	const once = useSingleFlight();

	useEffect(() => {
		getAllCatalogItems({ limit: 100 }).then((res) => {
			if (res.success && res.data) {
				setCatalogItems(res.data.items);
			}
			setCatalogLoaded(true);
		});
	}, []);

	// One submission at a time; the pressed button is read once, up front.
	const onSubmit = (values: z.infer<typeof formSchema>) =>
		once(() => submit(values, sendRef.current));

	async function submit(values: z.infer<typeof formSchema>, send: boolean) {
		setLoading(true);

		// Pricing, tax rate and totals are always computed server-side from the
		// tenant's own catalog — never trust client-supplied numbers for a document
		// with legal/fiscal effect. Only product_id, quantity and discount travel.
		// customer_id travels only for "Otro cliente"; patient_id stays whatever
		// was chosen (empty for Consumidor Final: the switch clears it).
		const { bill_to: billTo, ...rest } = values;
		const payload = {
			...rest,
			patient_id: values.patient_id ? parseInt(values.patient_id, 10) : null,
			customer_id:
				billTo === "customer" && values.customer_id
					? parseInt(values.customer_id, 10)
					: null,
			items: values.items.map((item) => ({
				product_id: parseInt(item.product_id, 10),
				quantity: item.quantity,
				discount: item.discount,
			})),
		};

		try {
			const res = await createInvoice(payload);
			if (res.success) {
				// Saved as a draft; a failed send leaves it in the list to retry.
				if (send && block === null) {
					await processInvoiceSRI(res.data.ID);
				}
				if (canCharge && res.data) {
					setCharging({ id: res.data.ID, number: documentNumber(res.data) });
				} else {
					navigate("/billing");
				}
			}
		} finally {
			setLoading(false);
		}
	}

	return (
		<>
			<PaymentDialog
				invoice={charging}
				cancelLabel={textGet("cash.payment.later")}
				onOpenChange={(open) => {
					if (!open) navigate("/billing");
				}}
			/>
			<Form
				schema={formSchema}
				onSubmit={onSubmit}
				defaultValues={{
					bill_to: "patient",
					patient_id: "",
					customer_id: "",
					payment_method: DEFAULT_PAYMENT_METHOD,
					term: 0,
					time_unit: "dias",
					items: [
						{
							product_id: undefined,
							description: undefined,
							quantity: 1,
							unit_price: 0,
							discount: 0,
							tax_rate: "0",
							ice_tax: 0,
						},
					],
				}}
			>
				{(form) => (
					<InvoiceFormInner
						form={form}
						catalogItems={catalogItems}
						catalogLoaded={catalogLoaded}
						loading={loading}
						readiness={readiness}
						onIntent={(send) => {
							sendRef.current = send;
						}}
					/>
				)}
			</Form>
		</>
	);
}

function InvoiceFormInner({
	form,
	catalogItems,
	catalogLoaded,
	loading,
	readiness,
	onIntent,
}: {
	// biome-ignore lint/suspicious/noExplicitAny: UseFormReturn<any> is acceptable here
	form: UseFormReturn<any>;
	catalogItems: CatalogItem[];
	catalogLoaded: boolean;
	loading: boolean;
	readiness: ReturnType<typeof useBillingReadiness>["readiness"];
	onIntent: (send: boolean) => void;
}) {
	const { fields, append, remove } = useFieldArray({
		name: "items",
		control: form.control,
	});
	const { textGet, formatMoney } = useText();
	const { checkPermission } = usePermission();
	const canCreatePatient = checkPermission([
		PERMISSIONS.MEDICAL_RECORD.PERMISSION_CREATE_PATIENT,
	]);
	const canCreateCatalogItem = checkPermission([
		PERMISSIONS.BILLING.PERMISSION_CREATE_BILLING,
	]);
	const [selectedPatient, setSelectedPatient] = useState<Patient | null>(null);
	const [selectedCustomer, setSelectedCustomer] = useState<Customer | null>(
		null,
	);
	const [newCustomerOpen, setNewCustomerOpen] = useState(false);
	const billTo: BillTo = form.watch("bill_to") ?? "patient";
	const isFinalCustomer = billTo === "final";
	const [itemInputValues, setItemInputValues] = useState<string[]>([]);

	const itemsWatch: z.infer<typeof invoiceItemSchema>[] = form.watch("items");

	// An estimate: the API computes the stored amounts from its catalog.
	const asLine = (item: z.infer<typeof invoiceItemSchema> | undefined) => ({
		quantity: Number(item?.quantity) || 0,
		unit_price: item?.unit_price || 0,
		discount: Number(item?.discount) || 0,
		iva_rate: ivaRate(item?.tax_rate),
		ice_rate: item?.ice_tax || 0,
	});
	const totals = documentTotals((itemsWatch || []).map(asLine));
	const total = totals.total;
	// The SRI buyer is Consumidor Final when chosen, without a patient, or for
	// a patient without a document (same rule as the API).
	const buyerIsFinalConsumer =
		billTo === "final" || (billTo === "patient" && !selectedPatient?.document);
	const overFinalConsumerLimit = finalConsumerOverLimit(
		buyerIsFinalConsumer,
		total,
	);

	const paymentMethod = form.watch("payment_method");
	const showPaymentTerm = paymentMethod !== CASH_PAYMENT_METHOD;

	useEffect(() => {
		if (!showPaymentTerm) {
			form.setValue("time_unit", "dias");
			form.setValue("term", 0);
		}
	}, [showPaymentTerm, form]);

	const handleBillToChange = (next: BillTo) => {
		form.setValue("bill_to", next);
		if (next === "final") {
			setSelectedPatient(null);
			form.setValue("patient_id", "");
		}
		if (next !== "customer") {
			form.clearErrors("customer_id");
		}
	};

	const handleCustomerChange = (c: Customer | null) => {
		setSelectedCustomer(c);
		form.setValue("customer_id", c ? c.ID.toString() : "", {
			shouldValidate: form.formState.isSubmitted,
		});
	};

	// Who the SRI document will name as buyer, mirroring the backend rule:
	// customer if chosen, else the patient (when it has a document), else
	// Consumidor Final.
	function renderBuyerHelper() {
		if (billTo === "customer") {
			return selectedCustomer
				? textGet("billing.invoice.bill_to.helper.buyer", {
						name: selectedCustomer.name,
						identification: selectedCustomer.identification,
					})
				: textGet("billing.invoice.bill_to.helper.pick_customer");
		}
		if (billTo === "patient" && selectedPatient) {
			return selectedPatient.document
				? textGet("billing.invoice.bill_to.helper.buyer", {
						name:
							selectedPatient.full_name ||
							`${selectedPatient.first_name} ${selectedPatient.last_name}`,
						identification: selectedPatient.document,
					})
				: textGet("billing.invoice.bill_to.helper.patient_no_document");
		}
		return textGet("billing.invoice.bill_to.helper.final");
	}

	function renderPaymentMethod() {
		return PAYMENT_METHOD_CODES.map((value) => ({
			label: paymentMethodLabel(textGet, value),
			value,
		}));
	}

	function renderTimeUnits() {
		const units = [
			{ label: textGet("common.days"), value: "dias" },
			{ label: textGet("common.months"), value: "meses" },
			{ label: textGet("common.years"), value: "anios" },
		];
		return units;
	}

	return (
		<div className="space-y-6">
			<SriReadinessBanner readiness={readiness} />
			<Card>
				<CardHeader>
					<CardTitle>
						<Text uuid="billing.invoice.client.title" />
					</CardTitle>
					<CardDescription>
						<Text uuid="billing.invoice.client.desc" />
					</CardDescription>
				</CardHeader>
				<CardContent className="space-y-4">
					<Field>
						<FieldLabel>{textGet("billing.invoice.bill_to")}</FieldLabel>
						<RadioGroup
							value={billTo}
							onValueChange={(v) => handleBillToChange(v as BillTo)}
							className="grid-cols-1 gap-3 sm:grid-cols-3"
						>
							{BILL_TO.map((option) => (
								<Label
									key={option}
									htmlFor={`bill-to-${option}`}
									className="flex cursor-pointer items-center gap-2 font-normal"
								>
									<RadioGroupItem id={`bill-to-${option}`} value={option} />
									{textGet(`billing.invoice.bill_to.${option}`)}
								</Label>
							))}
						</RadioGroup>
						<span className="text-muted-foreground block text-sm">
							{renderBuyerHelper()}
						</span>
					</Field>

					<div className="flex flex-row gap-2 items-end w-full">
						<Field className="flex-1">
							<FieldLabel>{textGet("billing.invoice.patient")}</FieldLabel>
							<PatientCombobox
								value={selectedPatient}
								onChange={(p) => {
									setSelectedPatient(p);
									form.setValue("patient_id", p ? p.ID.toString() : "");
								}}
								disabled={isFinalCustomer}
								placeholder={textGet("billing.invoice.patient.placeholder")}
							/>
						</Field>
						{canCreatePatient && (
							// A new tab: the patient form is a full page, and leaving
							// would lose this invoice. Search the patient once saved.
							<Button
								type="button"
								variant="outline"
								disabled={isFinalCustomer}
								onClick={() =>
									window.open("/clinical/patients/create", "_blank", "noopener")
								}
								title={textGet("billing.invoice.new_patient.hint")}
							>
								<ExternalLink className="mr-2 h-4 w-4" />
								<Text uuid="billing.invoice.new_patient" />
							</Button>
						)}
					</div>

					{billTo === "customer" && (
						<div className="flex flex-row gap-2 items-end w-full">
							<Field className="flex-1">
								<FieldLabel>{textGet("billing.invoice.customer")}</FieldLabel>
								<CustomerCombobox
									value={selectedCustomer}
									onChange={handleCustomerChange}
									disabled={false}
									placeholder={textGet("billing.invoice.customer.placeholder")}
								/>
								{form.formState.errors.customer_id?.message && (
									<span className="text-destructive text-sm">
										{textGet(String(form.formState.errors.customer_id.message))}
									</span>
								)}
							</Field>
							<Button type="button" onClick={() => setNewCustomerOpen(true)}>
								<Plus className="mr-2 h-4 w-4" />
								<Text uuid="billing.invoice.new_customer" />
							</Button>
						</div>
					)}
					<NewCustomerDialog
						open={newCustomerOpen}
						onOpenChange={setNewCustomerOpen}
						onCreated={handleCustomerChange}
					/>

					<div
						className={cn(
							"grid gap-4 mt-4 grid-cols-1",
							showPaymentTerm && "md:grid-cols-3",
						)}
					>
						<FormSelect
							field={form}
							name="payment_method"
							options={renderPaymentMethod()}
							label={textGet("billing.invoice.payment.method")}
							placeholder={textGet(
								"billing.invoice.payment.method.placeholder",
							)}
						/>
						{showPaymentTerm && (
							<>
								<FormSelect
									name="time_unit"
									label={textGet("billing.invoice.time.unit")}
									field={form}
									options={renderTimeUnits()}
									placeholder={textGet("billing.invoice.time.unit.placeholder")}
								/>
								<FormInput
									name="term"
									label={textGet("billing.invoice.term")}
									field={form}
									type="number"
									placeholder={textGet("billing.invoice.term.placeholder")}
								/>
							</>
						)}
					</div>
				</CardContent>
			</Card>

			<Card>
				<CardHeader className="flex flex-row justify-between items-center">
					<div>
						<CardTitle>
							<Text uuid="billing.invoice.items" />
						</CardTitle>
						<CardDescription>
							<Text uuid="billing.invoice.items.desc" />
						</CardDescription>
					</div>
					<div className="flex items-center gap-4">
						<span className="text-sm font-medium whitespace-nowrap">
							<Text uuid="billing.invoice.total" />: {formatMoney(total)}
						</span>
						<Button
							type="button"
							variant="outline"
							size="sm"
							disabled={catalogLoaded && catalogItems.length === 0}
							onClick={() =>
								append({
									product_id: undefined,
									description: "",
									quantity: 1,
									unit_price: 0,
									discount: 0,
									tax_rate: "0",
									ice_tax: 0,
								})
							}
						>
							<Plus className="mr-2 h-4 w-4" />
							<Text uuid="billing.invoice.item.add" />
						</Button>
					</div>
				</CardHeader>
				<CardContent className="space-y-4">
					{catalogLoaded && catalogItems.length === 0 && (
						<div
							role="status"
							className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-dashed p-4 text-sm"
						>
							<span className="text-muted-foreground">
								{textGet("billing.invoice.catalog.empty")}
							</span>
							{canCreateCatalogItem && (
								<Link
									to="/billing/catalog-items/create"
									className="inline-flex items-center font-medium underline underline-offset-4"
								>
									<Plus className="mr-1 h-4 w-4" />
									<Text uuid="billing.invoice.catalog.create_item" />
								</Link>
							)}
						</div>
					)}
					{fields.map((field, index) => {
						const item = itemsWatch?.[index];
						const lineTotal = documentTotals([asLine(item)]).total;

						return (
							<div
								key={field.id}
								className="grid lg:grid-cols-[1fr_3fr_2fr_2fr_2fr_2fr_1fr] gap-2 items-end border p-4 rounded-md"
							>
								<div>
									<FormInput
										type="number"
										field={form}
										name={`items.${index}.quantity` as const}
										label={textGet("billing.invoice.item.qty")}
									/>
								</div>
								<div>
									<Field className="flex flex-col h-full justify-end">
										<FieldLabel className="mb-2">
											{textGet("billing.invoice.item.description")}
										</FieldLabel>
										<Combobox
											value={form.watch(`items.${index}.description` as const)}
											onValueChange={(val) => {
												if (!val) return;
												form.setValue(
													`items.${index}.description` as const,
													val as string,
												);
												setItemInputValues((prev) => {
													const next = [...prev];
													next[index] = val as string;
													return next;
												});

												const selectedItem = catalogItems.find(
													(item) => item.name === val,
												);
												if (selectedItem) {
													form.setValue(
														`items.${index}.product_id` as const,
														selectedItem.ID.toString(),
													);
													form.setValue(
														`items.${index}.unit_price` as const,
														selectedItem.unit_price,
													);
													form.setValue(
														`items.${index}.tax_rate` as const,
														selectedItem.tax_percentage_code,
													);
													form.setValue(
														`items.${index}.ice_tax` as const,
														selectedItem.ice_tax,
													);
												}
											}}
											onInputValueChange={(val) => {
												form.setValue(
													`items.${index}.description` as const,
													val,
												);
												setItemInputValues((prev) => {
													const next = [...prev];
													next[index] = val;
													return next;
												});
											}}
											filteredItems={catalogItems
												.filter((item) => {
													const q = (
														itemInputValues[index] ?? ""
													).toLowerCase();
													return !q || item.name.toLowerCase().includes(q);
												})
												.map((item) => item.name)}
										>
											<ComboboxInput
												placeholder={textGet(
													"billing.invoice.item.combobox.placeholder",
												)}
											/>
											<ComboboxContent>
												<ComboboxEmpty>
													{textGet("common.no_results")}
												</ComboboxEmpty>
												<ComboboxList>
													{catalogItems
														.filter((item) => {
															const q = (
																itemInputValues[index] ?? ""
															).toLowerCase();
															return !q || item.name.toLowerCase().includes(q);
														})
														.map((item) => (
															<ComboboxItem
																key={item.ID.toString()}
																value={item.name}
															>
																{item.name}
															</ComboboxItem>
														))}
												</ComboboxList>
											</ComboboxContent>
										</Combobox>
									</Field>
								</div>
								<div>
									<FormInput
										type="number"
										step="0.01"
										field={form}
										name={`items.${index}.unit_price` as const}
										label={textGet("billing.invoice.item.price")}
										disabled
									/>
								</div>
								<div>
									<FormInput
										type="number"
										step="0.01"
										field={form}
										name={`items.${index}.discount` as const}
										label={textGet("billing.invoice.item.discount")}
									/>
								</div>
								<div>
									{/* The API derives the line's tax from the catalog item. */}
									<ReadOnlyValue
										label={textGet("billing.invoice.item.tax")}
										value={
											item?.product_id ? ivaLabel(textGet, item.tax_rate) : "—"
										}
									/>
								</div>
								<div>
									<Field className="flex flex-col h-full justify-end">
										<FieldLabel className="mb-2">
											{textGet("billing.invoice.item.total")}
										</FieldLabel>
										<div className="h-9 flex items-center px-3 text-sm font-medium border rounded-md bg-muted/30">
											{formatMoney(lineTotal)}
										</div>
									</Field>
								</div>
								<div className="flex justify-end pb-2">
									<Button
										type="button"
										variant="destructive"
										size="icon"
										onClick={() => remove(index)}
										disabled={fields.length === 1}
									>
										<Trash className="h-4 w-4" />
									</Button>
								</div>
							</div>
						);
					})}
				</CardContent>
			</Card>

			<Card>
				<CardHeader>
					<CardTitle>
						<Text uuid="billing.invoice.summary.title" />
					</CardTitle>
					<CardDescription>
						<Text uuid="billing.invoice.summary.desc" />
					</CardDescription>
				</CardHeader>
				<CardContent>
					<div className="w-full flex justify-end">
						<div className="w-full md:w-1/3 space-y-2">
							<div className="flex justify-between text-muted-foreground">
								<span>
									<Text uuid="billing.invoice.subtotal" />
								</span>
								<span>{formatMoney(totals.gross)}</span>
							</div>
							{totals.discount > 0 && (
								<div className="flex justify-between text-muted-foreground">
									<span>
										<Text uuid="billing.invoice.discount" />
									</span>
									<span>-{formatMoney(totals.discount)}</span>
								</div>
							)}
							<div className="flex justify-between text-muted-foreground">
								<span>
									<Text uuid="billing.invoice.tax" />
								</span>
								<span>{formatMoney(totals.tax)}</span>
							</div>
							<div className="flex justify-between text-lg font-bold border-t pt-2">
								<span>
									<Text uuid="billing.invoice.total" />
								</span>
								<span>{formatMoney(total)}</span>
							</div>
						</div>
					</div>
				</CardContent>
			</Card>

			{overFinalConsumerLimit && (
				<div
					role="alert"
					className="flex items-start gap-3 rounded-xl border border-amber-500/30 bg-amber-500/10 px-4 py-3 text-sm"
				>
					<AlertTriangle className="mt-0.5 size-5 shrink-0 text-amber-600 dark:text-amber-400" />
					<p>
						{textGet("billing.invoice.final_consumer.over_limit", {
							limit: formatMoney(FINAL_CONSUMER_MAX_TOTAL),
						})}
					</p>
				</div>
			)}

			<SaveAndSendActions
				loading={loading}
				readiness={readiness}
				saveLabel={<Text uuid="billing.invoice.save" />}
				onIntent={onIntent}
			/>
		</div>
	);
}
