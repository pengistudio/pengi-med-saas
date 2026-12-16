import {
	type BaseModel,
	createHttpService,
	type ServiceResponse,
} from "@pengi/shared";
import { apiWithTenant } from ".";
import type { PaginatedResponse, Patient } from "./clinical-service";

const billingService = createHttpService(apiWithTenant);

export interface CatalogItem extends BaseModel {
	name: string;
	sku: string;
	description: string;
	unit_price: number;
	tax: number;
	tax_code: string;
	tax_percentage_code: string;
	ice_tax: number;
	ice_tax_code: string;
	ice_tax_percentage_code: string;
}

export interface Customer extends BaseModel {
	tenant_id: number;
	identification: string;
	name: string;
	address: string;
	email: string;
	phone: string;
}

/** An invoice line: description, price and tax frozen from the catalog. */
export interface InvoiceItem {
	product_id: number;
	invoice_id?: number;
	description: string;
	quantity: number;
	unit_price: number;
	discount: number;
	/** IVA codigoPorcentaje (tabla 17), e.g. "4" for 15 %. */
	tax_percentage: string;
	tax_code: string;
	/** IVA tarifa as a fraction: 0.15 for 15 %. */
	tax_rate: number;
	/** ICE ad valorem rate as a fraction; 0 without ICE. */
	ice_tax: number;
	subtotal: number;
	tax_amount: number;
	total: number;
	product?: CatalogItem;
}

/** SRI ambiente a document was issued in; "test" documents have no tax effect. */
export type SriEnvironment = "test" | "prod";

export interface Invoice extends BaseModel {
	tenant_id: number;
	patient_id: number | null;
	patient?: Patient | null;
	/** Third-party buyer (insurer, company...); omitted when the patient is billed. */
	customer_id?: number | null;
	customer?: Customer | null;
	/** Buyer snapshot written at each signing attempt; empty before the first one. */
	buyer_identification?: string;
	buyer_identification_type?: string;
	buyer_name?: string;
	buyer_address?: string;
	buyer_email?: string;
	buyer_phone?: string;
	establishment_code: string;
	emission_point_code: string;
	sequential: string;
	authorization_date?: string;
	access_key?: string;
	status: string;
	error_message?: string;
	error_code?: string | null;
	payment_method?: string;
	subtotal: number;
	discount: number;
	tax_total: number;
	total: number;
	/** Not loaded by GET /billing/invoices (null there). */
	items: InvoiceItem[] | null;
	/** Collected through the cash desk; null for invoices before the first cash session. */
	paid_amount?: number | null;
	payment_status?: "unpaid" | "partial" | "paid" | null;
	/** Email delivery of the authorized comprobante (null until sent / on success). */
	emailed_at?: string | null;
	emailed_to?: string | null;
	/** i18n key of the last delivery failure. */
	email_error?: string | null;
	sri_environment?: SriEnvironment;
}

export interface CreditNoteItem {
	product_id: number;
	description: string;
	quantity: number;
	unit_price: number;
	discount: number;
	tax_percentage: string;
	/** IVA tarifa as a fraction: 0.15 for 15 %. */
	tax_rate: number;
	ice_tax: number;
	total: number;
}

export interface CreditNote extends BaseModel {
	tenant_id: number;
	invoice_id: number;
	invoice?: Invoice;
	establishment_code: string;
	emission_point_code: string;
	sequential: string;
	access_key?: string;
	status: string;
	error_message?: string;
	error_code?: string | null;
	reason: string;
	subtotal: number;
	tax_total: number;
	total: number;
	items: CreditNoteItem[];
	/** Email delivery of the authorized comprobante (null until sent / on success). */
	emailed_at?: string | null;
	emailed_to?: string | null;
	/** i18n key of the last delivery failure. */
	email_error?: string | null;
	sri_environment?: SriEnvironment;
}

/**
 * Only products of the invoice, by quantity: the API copies description,
 * price and tax from the invoice line and applies its proportional discount.
 */
export type CreateCreditNotePayload = {
	invoice_id: number;
	reason: string;
	items: {
		product_id: number;
		quantity: number;
	}[];
};

export interface DebitNoteMotive {
	reason: string;
	value: number;
	tax_code: string;
	tax_percentage_code: string;
	tax_rate: number;
}

export interface DebitNote extends BaseModel {
	tenant_id: number;
	invoice_id: number;
	invoice?: Invoice;
	establishment_code: string;
	emission_point_code: string;
	sequential: string;
	access_key?: string;
	status: string;
	error_message?: string;
	error_code?: string | null;
	subtotal: number;
	tax_total: number;
	total: number;
	motives: DebitNoteMotive[];
	/** Email delivery of the authorized comprobante (null until sent / on success). */
	emailed_at?: string | null;
	emailed_to?: string | null;
	/** i18n key of the last delivery failure. */
	email_error?: string | null;
	sri_environment?: SriEnvironment;
}

/** The API derives the tarifa from tax_percentage_code (tabla 17). */
export type CreateDebitNotePayload = {
	invoice_id: number;
	motives: {
		reason: string;
		value: number;
		tax_code: string;
		tax_percentage_code: string;
	}[];
};

/**
 * The establecimiento / punto de emisión come from the issuer's SRI settings:
 * the form does not send them.
 */
export type CreateInvoicePayload = {
	patient_id?: number | null;
	customer_id?: number | null;
	payment_method: string;
	term: number;
	time_unit: string;
	items: {
		product_id: number;
		quantity: number;
		discount: number;
	}[];
};

/** One check of GET /billing/readiness; labels are billing.readiness.<code>. */
export interface ReadinessCheck {
	code: string;
	ok: boolean;
	/** error blocks issuing; warning does not. */
	severity: "error" | "warning";
	/** Expiration date (YYYY-MM-DD), configured code, or a failure reason. */
	detail?: string;
}

/** A condition missing to move to production; label billing.readiness.production.missing.<code>. */
export type ProductionMissingCode =
	| "issuer_ruc"
	| "signature"
	| "authorized_test_document";

/** Whether the clinic administrator may move the clinic to SRI production. */
export interface ProductionEligibility {
	eligible: boolean;
	missing: ProductionMissingCode[];
}

/** Whether the clinic can issue comprobantes now. */
export interface BillingReadiness {
	ready: boolean;
	environment: "test" | "production";
	checks: ReadinessCheck[];
	/** Only while the clinic is in the test environment. */
	production?: ProductionEligibility;
}

/** Silent: forms warn with it, and the API still refuses what is not ready. */
export const getBillingReadiness = async (): Promise<
	ServiceResponse<BillingReadiness>
> =>
	billingService.get<BillingReadiness>("/billing/readiness", {
		notifyError: false,
	});

/** Per-document outcome of a batch send. `message` is an i18n key. */
export interface BatchQueueItem {
	id: number;
	status: "queued" | "error";
	message?: string;
	error_code?: string;
}

export interface BatchQueueResult {
	queued: number;
	failed: number;
	results: BatchQueueItem[];
}

/** Toast flags of a call; batch loops silence them and summarize instead. */
export type Notify = { notifySuccess?: boolean; notifyError?: boolean };

const NOTIFY_ALL: Notify = { notifySuccess: true, notifyError: true };

export type CreateCatalogItemPayload = {
	name: string;
	sku: string;
	description?: string;
	unit_price: number;
	tax?: number;
	tax_code?: string;
	tax_percentage_code?: string;
	ice_tax?: number;
	ice_tax_code?: string;
	ice_tax_percentage_code?: string;
};

export type UpdateCatalogItemPayload = Partial<CreateCatalogItemPayload>;

export type InvoiceListParams = {
	page?: number;
	limit?: number;
	search?: string;
	status?: string;
	/** "current": only the tenant's own ambiente, the only one a new nota may modify. */
	sri_environment?: SriEnvironment | "current";
};

export const getAllInvoices = async (
	params: InvoiceListParams = {},
): Promise<ServiceResponse<PaginatedResponse<Invoice>>> => {
	const qs = new URLSearchParams();
	if (params.page) qs.set("page", String(params.page));
	if (params.limit) qs.set("limit", String(params.limit));
	if (params.search) qs.set("search", params.search);
	if (params.status) qs.set("status", params.status);
	if (params.sri_environment) qs.set("sri_environment", params.sri_environment);
	const query = qs.toString() ? `?${qs.toString()}` : "";
	return billingService.get<PaginatedResponse<Invoice>>(
		`/billing/invoices${query}`,
		{ notifyError: true },
	);
};

export const createInvoice = async (
	payload: CreateInvoicePayload,
): Promise<ServiceResponse<Invoice>> => {
	return billingService.post<Invoice>("/billing/invoices", payload, {
		notifySuccess: true,
		notifyError: true,
	});
};

/**
 * Only a draft without payments can be deleted; anything else answers 409
 * (E-BILL-030 / E-BILL-031) with a translated message.
 */
export const deleteInvoice = async (
	id: number,
	notify: Notify = NOTIFY_ALL,
): Promise<ServiceResponse<null>> => {
	return billingService.delete<null>(`/billing/invoices/${id}`, notify);
};

/** Route segment of each comprobante electrónico under /billing. */
export type SriDocumentPath = "invoices" | "credit-notes" | "debit-notes";

/** Queues one comprobante for the SRI (POST /billing/:path/:id/sri/process). */
export const processSriDocument = async (
	path: SriDocumentPath,
	id: number,
	notify: Notify = NOTIFY_ALL,
): Promise<ServiceResponse<null>> =>
	billingService.post<null>(`/billing/${path}/${id}/sri/process`, undefined, {
		...notify,
	});

export const processInvoiceSRI = (id: number, notify?: Notify) =>
	processSriDocument("invoices", id, notify);

/**
 * Sends several comprobantes of one kind. 200 when at least one was queued,
 * or when every refused one was already authorized (per-id outcome in
 * `results`, `message` an i18n key): not toasted, the page shows the summary.
 * An error, toasted here, when none was queued for any other cause.
 */
export const processSriDocumentsBatch = async (
	path: SriDocumentPath,
	ids: number[],
): Promise<ServiceResponse<BatchQueueResult>> =>
	billingService.post<BatchQueueResult>(
		`/billing/${path}/sri/process-batch`,
		{ id_list: ids },
		{ notifySuccess: false, notifyError: true },
	);

export const processMultipleInvoicesSRI = (ids: number[]) =>
	processSriDocumentsBatch("invoices", ids);

/** An invoice line with what its credit notes already credited. */
export interface InvoiceDetailItem extends InvoiceItem {
	credited_quantity: number;
	remaining_quantity: number;
}

/**
 * GET /billing/invoices/:id: the invoice with its lines and what its credit
 * notes (all but rejected and deleted ones) already credit. The cap a new
 * note is checked against is before taxes: its subtotal may not exceed
 * `remaining_subtotal` (409 E-BILL-034). `credited_total` is informative.
 */
export interface InvoiceDetail extends Omit<Invoice, "items"> {
	items: InvoiceDetailItem[];
	/** Sum of the notes' totals, with taxes. */
	credited_total: number;
	/** Sum of the notes' subtotals, before taxes. */
	credited_subtotal: number;
	/** Invoice subtotal minus credited_subtotal, never below 0. */
	remaining_subtotal: number;
}

export const getInvoiceById = async (
	id: number,
): Promise<ServiceResponse<InvoiceDetail>> =>
	billingService.get<InvoiceDetail>(`/billing/invoices/${id}`, {
		notifyError: true,
	});

export const downloadInvoiceRide = (id: number) =>
	downloadSriDocumentFile("invoices", id, "ride");

/** RIDE PDF or signed XML of an authorized comprobante. */
const downloadSriDocumentFile = async (
	path: SriDocumentPath,
	id: number,
	file: "ride" | "xml",
): Promise<ServiceResponse<Blob>> =>
	billingService.get<Blob>(`/billing/${path}/${id}/${file}`, {
		responseType: "blob",
		notifyError: true,
	});

export const downloadInvoiceXml = (id: number) =>
	downloadSriDocumentFile("invoices", id, "xml");

export const downloadCreditNoteRide = (id: number) =>
	downloadSriDocumentFile("credit-notes", id, "ride");

export const downloadCreditNoteXml = (id: number) =>
	downloadSriDocumentFile("credit-notes", id, "xml");

export const downloadDebitNoteRide = (id: number) =>
	downloadSriDocumentFile("debit-notes", id, "ride");

export const downloadDebitNoteXml = (id: number) =>
	downloadSriDocumentFile("debit-notes", id, "xml");

export interface SriDocumentEmailResult {
	emailed_at: string | null;
	emailed_to: string | null;
	email_error: string | null;
}

/** Emails the authorized comprobante to `email` (the backend validates it). */
const sendSriDocumentEmail = (
	path: SriDocumentPath,
	id: number,
	email: string,
): Promise<ServiceResponse<SriDocumentEmailResult>> =>
	billingService.post<SriDocumentEmailResult>(
		`/billing/${path}/${id}/email`,
		{ email },
		{ notifySuccess: true, notifyError: true },
	);

export const sendInvoiceEmail = (id: number, email: string) =>
	sendSriDocumentEmail("invoices", id, email);

export const sendCreditNoteEmail = (id: number, email: string) =>
	sendSriDocumentEmail("credit-notes", id, email);

export const sendDebitNoteEmail = (id: number, email: string) =>
	sendSriDocumentEmail("debit-notes", id, email);

export type CreditNoteListParams = {
	page?: number;
	limit?: number;
	search?: string;
	status?: string;
};

export const getAllCreditNotes = async (
	params: CreditNoteListParams = {},
): Promise<ServiceResponse<PaginatedResponse<CreditNote>>> => {
	const qs = new URLSearchParams();
	if (params.page) qs.set("page", String(params.page));
	if (params.limit) qs.set("limit", String(params.limit));
	if (params.search) qs.set("search", params.search);
	if (params.status) qs.set("status", params.status);
	const query = qs.toString() ? `?${qs.toString()}` : "";
	return billingService.get<PaginatedResponse<CreditNote>>(
		`/billing/credit-notes${query}`,
		{ notifyError: true },
	);
};

export const createCreditNote = async (
	payload: CreateCreditNotePayload,
): Promise<ServiceResponse<CreditNote>> => {
	return billingService.post<CreditNote>("/billing/credit-notes", payload, {
		notifySuccess: true,
		notifyError: true,
	});
};

export const processCreditNoteSRI = (id: number, notify?: Notify) =>
	processSriDocument("credit-notes", id, notify);

export type DebitNoteListParams = {
	page?: number;
	limit?: number;
	search?: string;
	status?: string;
};

export const getAllDebitNotes = async (
	params: DebitNoteListParams = {},
): Promise<ServiceResponse<PaginatedResponse<DebitNote>>> => {
	const qs = new URLSearchParams();
	if (params.page) qs.set("page", String(params.page));
	if (params.limit) qs.set("limit", String(params.limit));
	if (params.search) qs.set("search", params.search);
	if (params.status) qs.set("status", params.status);
	const query = qs.toString() ? `?${qs.toString()}` : "";
	return billingService.get<PaginatedResponse<DebitNote>>(
		`/billing/debit-notes${query}`,
		{ notifyError: true },
	);
};

export const createDebitNote = async (
	payload: CreateDebitNotePayload,
): Promise<ServiceResponse<DebitNote>> => {
	return billingService.post<DebitNote>("/billing/debit-notes", payload, {
		notifySuccess: true,
		notifyError: true,
	});
};

export const processDebitNoteSRI = (id: number, notify?: Notify) =>
	processSriDocument("debit-notes", id, notify);

export type CatalogItemListParams = {
	page?: number;
	limit?: number;
	search?: string;
};

export const getAllCatalogItems = async (
	params: CatalogItemListParams = {},
): Promise<ServiceResponse<PaginatedResponse<CatalogItem>>> => {
	const qs = new URLSearchParams();
	if (params.page) qs.set("page", String(params.page));
	if (params.limit) qs.set("limit", String(params.limit));
	if (params.search) qs.set("search", params.search);
	const query = qs.toString() ? `?${qs.toString()}` : "";
	return billingService.get<PaginatedResponse<CatalogItem>>(
		`/billing/catalog-items${query}`,
		{ notifyError: true },
	);
};

export const getCatalogItemById = async (
	id: number,
): Promise<ServiceResponse<CatalogItem>> => {
	return billingService.get<CatalogItem>(`/billing/catalog-items/${id}`, {
		notifyError: true,
	});
};

export const createCatalogItem = async (
	payload: CreateCatalogItemPayload,
): Promise<ServiceResponse<CatalogItem>> => {
	return billingService.post<CatalogItem>("/billing/catalog-items", payload, {
		notifySuccess: true,
		notifyError: true,
	});
};

export const updateCatalogItem = async (
	id: number,
	payload: UpdateCatalogItemPayload,
): Promise<ServiceResponse<CatalogItem>> => {
	return billingService.put<CatalogItem>(
		`/billing/catalog-items/${id}`,
		payload,
		{
			notifySuccess: true,
			notifyError: true,
		},
	);
};

export const deleteCatalogItem = async (
	id: number,
): Promise<ServiceResponse<null>> => {
	return billingService.delete<null>(`/billing/catalog-items/${id}`, {
		notifySuccess: true,
		notifyError: true,
	});
};

export type CreateCustomerPayload = {
	identification: string;
	name: string;
	address?: string;
	email?: string;
	phone?: string;
};

export type UpdateCustomerPayload = Partial<CreateCustomerPayload>;

export type CustomerListParams = {
	page?: number;
	limit?: number;
	search?: string;
};

export const getCustomers = async (
	params: CustomerListParams = {},
): Promise<ServiceResponse<PaginatedResponse<Customer>>> => {
	const qs = new URLSearchParams();
	if (params.page) qs.set("page", String(params.page));
	if (params.limit) qs.set("limit", String(params.limit));
	if (params.search) qs.set("search", params.search);
	const query = qs.toString() ? `?${qs.toString()}` : "";
	return billingService.get<PaginatedResponse<Customer>>(
		`/billing/customers${query}`,
		{ notifyError: true },
	);
};

export const getCustomerById = async (
	id: number,
): Promise<ServiceResponse<Customer>> => {
	return billingService.get<Customer>(`/billing/customers/${id}`, {
		notifyError: true,
	});
};

export const createCustomer = async (
	payload: CreateCustomerPayload,
): Promise<ServiceResponse<Customer>> => {
	return billingService.post<Customer>("/billing/customers", payload, {
		notifySuccess: true,
		notifyError: true,
	});
};

export const updateCustomer = async (
	id: number,
	payload: UpdateCustomerPayload,
): Promise<ServiceResponse<Customer>> => {
	return billingService.put<Customer>(`/billing/customers/${id}`, payload, {
		notifySuccess: true,
		notifyError: true,
	});
};

export const deleteCustomer = async (
	id: number,
): Promise<ServiceResponse<null>> => {
	return billingService.delete<null>(`/billing/customers/${id}`, {
		notifySuccess: true,
		notifyError: true,
	});
};
