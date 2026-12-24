import { createHttpService, type ServiceResponse } from "@pengi/shared";
import { apiWithTenant } from ".";

const tenantService = createHttpService(apiWithTenant);

export const uploadSriSignature = async (file: File, password: string) => {
	const formData = new FormData();
	formData.append("signature", file);
	formData.append("password", password);

	return tenantService.putForm("/tenants/sri/signature", formData, {
		notifySuccess: true,
		notifyError: true,
	});
};

export const uploadLogo = async (file: File) => {
	const formData = new FormData();
	formData.append("logo", file);

	return tenantService.putForm("/tenants/logo", formData, {
		notifySuccess: true,
		notifyError: true,
	});
};

export const getLogo = async (): Promise<ServiceResponse<Blob>> => {
	return tenantService.get<Blob>("/tenants/logo", {
		responseType: "blob",
		notifyError: false,
	});
};

export type SriStatus = {
	is_configured: boolean;
	expiration_date: string | null;
	tax_id: string;
	trade_name: string;
	corporate_name: string;
	address: string;
	accounting_obliged: boolean;
	special_contributor_number: string;
	/** Always false: regimenMicroempresas is no longer emitted. */
	microenterprise_regime: boolean;
	withholding_agent: string;
	rimpe_taxpayer: string;
	has_logo: boolean;
	/** Default establecimiento / punto de emisión of new invoices. */
	sri_establishment_code: string;
	sri_emission_point: string;
};

export const getSriStatus = async () => {
	return tenantService.get<SriStatus>("/tenants/sri/status", {
		notifyError: true,
	});
};

export type UpdateSriInfoPayload = {
	tax_id: string;
	trade_name: string;
	corporate_name: string;
	address: string;
	accounting_obliged: boolean;
	special_contributor_number: string;
	/** Digits only, up to 8 (E-TEN-007 otherwise); empty = not an agent. */
	withholding_agent: string;
	/** "", or one of RIMPE_LEGENDS (E-TEN-008 otherwise). */
	rimpe_taxpayer: string;
	/** Three digits other than 000 (E-TEN-009); omitted = unchanged. */
	sri_establishment_code?: string;
	sri_emission_point?: string;
};

/** Canonical RIMPE legends the API stores (tenant_models.NormalizeRimpeTaxpayer). */
export const RIMPE_LEGENDS = {
	entrepreneur: "CONTRIBUYENTE RÉGIMEN RIMPE",
	popular_business: "CONTRIBUYENTE NEGOCIO POPULAR - RÉGIMEN RIMPE",
} as const;

/**
 * Moves the clinic from the SRI test environment to production (admin only).
 * The clinic cannot undo it; the server checks every condition again.
 */
export const promoteSriProduction = async (confirmTaxId: string) =>
	tenantService.post<{ environment: "production" }>(
		"/tenants/sri/production",
		{ confirm_tax_id: confirmTaxId },
		{ notifySuccess: true, notifyError: true },
	);

export const updateSriInfo = async (payload: UpdateSriInfoPayload) => {
	return tenantService.put<SriStatus>("/tenants/sri/info", payload, {
		notifySuccess: true,
		notifyError: true,
	});
};

/** Contact data printed on the medical documents ("" = not set). */
export type ClinicContact = {
	office_address: string;
	city: string;
	contact_phone: string;
	contact_email: string;
	/** SRI address, printed while office_address is empty. Read-only here. */
	registered_address: string;
};

/** Every key is required by the API; "" clears it. */
export type UpdateClinicContactPayload = Omit<
	ClinicContact,
	"registered_address"
>;

export const getClinicContact = async () =>
	tenantService.get<ClinicContact>("/tenants/contact", { notifyError: true });

export const updateClinicContact = async (
	payload: UpdateClinicContactPayload,
) =>
	tenantService.put<ClinicContact>("/tenants/contact", payload, {
		notifySuccess: true,
		notifyError: true,
	});
