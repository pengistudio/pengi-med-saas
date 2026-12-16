import {
	type BaseModel,
	createHttpService,
	type ServiceResponse,
} from "@pengi/shared";
import { env } from "@/lib/env";
import { resource } from "@/lib/resource/http-resource";
import { api } from ".";
import type { Role } from "./role-service";

const httpService = createHttpService(api);

export interface Company extends BaseModel {
	legal_name: string;
	trade_name: string;
	plan_code: string;
	tenant_id: number;
	tenant: {
		ID: number;
		name: string;
		slug: string;
		tax_id?: string;
		/** SRI ambiente its new documents are issued in; the clinic admin can move it to prod, only the backoffice moves it back. */
		sri_environment?: SriEnvironment;
	};
	Subscriptions?: {
		ID: number;
		plan_code: string;
		status: string;
		expires_at: string;
	}[];
}

export type SriEnvironment = "test" | "prod";

export interface CreateCompanyRequest extends Record<string, unknown> {
	legal_name: string;
	trade_name: string;
}

export interface UpdateCompanyRequest extends Record<string, unknown> {
	legal_name?: string;
	trade_name?: string;
	plan_code?: string;
}

export const companies = resource<
	Company,
	CreateCompanyRequest,
	UpdateCompanyRequest
>("companies");

/**
 * Moves the company between the SRI ambientes. Moving to "prod" needs the
 * company's RUC typed exactly in confirm_tax_id.
 */
export const updateCompanySriEnvironment = async (
	id: number | string,
	data: { environment: SriEnvironment; confirm_tax_id?: string },
): Promise<ServiceResponse<Company>> => {
	return httpService.put<Company>(
		`/backoffice/companies/${id}/sri-environment`,
		data,
		{ notifySuccess: true, notifyError: true },
	);
};

export interface CompanySignupTokenResponse {
	token: string;
	company_id: number;
	trade_name: string;
}

export const getCompanySignupToken = async (
	id: number | string,
): Promise<ServiceResponse<CompanySignupTokenResponse>> => {
	return httpService.get<CompanySignupTokenResponse>(
		`/backoffice/companies/${id}/signup-token`,
		{ notifyError: true },
	);
};

export const generateCompanyRegisterToken = async (): Promise<
	ServiceResponse<{ token: string }>
> => {
	return httpService.post<{ token: string }>(
		"/backoffice/companies/register-token",
		{},
		{ notifyError: true },
	);
};

// ── Company Users ───────────────────────────────────────────────────────────

export interface CompanyUser {
	environment_id: number;
	user_id: number;
	user_name: string;
	email: string;
	role_id: number;
	role_name: string;
	environment_name: string;
	max_owned_companies: number;
	owned_companies: number;
	locked: boolean;
	two_factor_enabled: boolean;
}

export interface UpdateCompanyUserRequest extends Record<string, unknown> {
	user_name?: string;
	email?: string;
	role_id?: number;
	max_owned_companies?: number;
}

export const getCompanyUsers = async (
	companyId: number | string,
): Promise<ServiceResponse<CompanyUser[]>> => {
	return httpService.get<CompanyUser[]>(
		`/backoffice/companies/${companyId}/users`,
		{ notifyError: true },
	);
};

export const updateCompanyUser = async (
	companyId: number | string,
	userId: number | string,
	data: UpdateCompanyUserRequest,
): Promise<ServiceResponse<null>> => {
	return httpService.put<null>(
		`/backoffice/companies/${companyId}/users/${userId}`,
		data,
		{ notifySuccess: true, notifyError: true },
	);
};

export const unlockCompanyUser = async (
	companyId: number | string,
	userId: number | string,
): Promise<ServiceResponse<null>> => {
	return httpService.post<null>(
		`/backoffice/companies/${companyId}/users/${userId}/unlock`,
		{},
		{ notifySuccess: true, notifyError: true },
	);
};

/** Turns off the user's 2FA and signs them out everywhere. */
export const resetCompanyUserTwoFactor = async (
	companyId: number | string,
	userId: number | string,
): Promise<ServiceResponse<null>> => {
	return httpService.post<null>(
		`/backoffice/companies/${companyId}/users/${userId}/2fa/reset`,
		{},
		{ notifySuccess: true, notifyError: true },
	);
};

/** Removes the user's passkeys and signs them out everywhere. */
export const resetCompanyUserPasskeys = async (
	companyId: number | string,
	userId: number | string,
): Promise<ServiceResponse<null>> => {
	return httpService.post<null>(
		`/backoffice/companies/${companyId}/users/${userId}/passkeys/reset`,
		{},
		{ notifySuccess: true, notifyError: true },
	);
};

export const getRoles = async (): Promise<ServiceResponse<Role[]>> => {
	return httpService.get<Role[]>("/backoffice/roles", { notifyError: true });
};

export interface PasswordResetLinkResponse {
	link: string;
	user_id: number;
	username: string;
	email: string;
}

export const deleteCompanyUser = async (
	companyId: number | string,
	userId: number | string,
): Promise<ServiceResponse<null>> => {
	return httpService.delete<null>(
		`/backoffice/companies/${companyId}/users/${userId}`,
		{ notifySuccess: true, notifyError: true },
	);
};

export const getPasswordResetLink = async (
	companyId: number | string,
	userId: number | string,
): Promise<ServiceResponse<PasswordResetLinkResponse>> => {
	return httpService.get<PasswordResetLinkResponse>(
		`/backoffice/companies/${companyId}/users/${userId}/password-reset-link`,
		{ notifyError: true },
	);
};

const WEB_APP_URL = env.VITE_APP_URL;

/** Web app link where a company's owner signs up with a signup token. */
export const companySignupLink = (token: string) =>
	`${WEB_APP_URL}/signup?token=${encodeURIComponent(token)}`;

/** Web app link where a client creates their own company (register token). */
export const companyRegisterLink = (token: string) =>
	`${WEB_APP_URL}/register?token=${encodeURIComponent(token)}`;
