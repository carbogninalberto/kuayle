import { api } from './client';

export type SSODefaultRole = 'member' | 'guest';

export interface SSOConfig {
	protocol?: 'oidc' | 'saml';
	issuer_url: string;
	client_id: string;
	has_client_secret: boolean;
	allowed_domains: string[];
	default_role: SSODefaultRole;
	require_sso: boolean;
	enabled: boolean;
	provider_name: string;
	managed_by_instance: boolean;
	redirect_uri: string;
}

export interface SSOConfigRequest {
	protocol?: 'oidc' | 'saml';
	metadata_xml?: string;
	metadata_url?: string;
	issuer_url?: string;
	client_id?: string;
	/** Write-only: omit or leave empty to keep the stored secret. */
	client_secret?: string;
	allowed_domains: string[];
	default_role: SSODefaultRole;
	require_sso: boolean;
	enabled: boolean;
	provider_name: string;
}

export interface SSOPublicInfo {
	enabled: boolean;
	provider_name: string;
}

export interface SSOLinkResponse {
	auth_url: string;
}

const path = (slug: string) => `/api/workspaces/${encodeURIComponent(slug)}/sso`;

export const sso = {
	get: (slug: string) => api.get<SSOConfig>(path(slug)),
	save: (slug: string, request: SSOConfigRequest) => api.put<SSOConfig>(path(slug), request),
	remove: (slug: string) => api.delete<{ status: string }>(path(slug)),
	publicInfo: (slug: string) =>
		api.get<SSOPublicInfo>(`/api/auth/sso/${encodeURIComponent(slug)}`, {
			redirectOnUnauthorized: false,
			retryUnauthorized: false
		}),
	/** Link the IdP subject to the signed-in account, returning the IdP URL. */
	startLink: (slug: string | null, redirectAfter?: string) => {
		const target = redirectAfter?.trim();
		const query =
			target && target.startsWith('/') && !target.startsWith('//')
				? `?redirect_after=${encodeURIComponent(target)}`
				: '';
		const base = slug === null ? '/api/auth/instance-sso' : `/api/auth/sso/${encodeURIComponent(slug)}`;
		return api.post<SSOLinkResponse>(`${base}/link${query}`);
	}
};
