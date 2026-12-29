// Pure helpers for the SSO sign-in and settings pages. Keep them free of
// Svelte and API imports so tests/unit can load them directly.

export function normalizeWorkspaceSlug(raw: string): string {
	return raw
		.trim()
		.replace(/^\/+|\/+$/g, '')
		.split('/')[0]
		.toLowerCase();
}

export function ssoStartUrl(slug: string | null, redirectAfter?: string): string {
	const base = slug === null
		? '/api/auth/instance-sso/start'
		: `/api/auth/sso/${encodeURIComponent(normalizeWorkspaceSlug(slug))}/start`;
	const target = redirectAfter?.trim();
	if (!target || !target.startsWith('/') || target.startsWith('//')) return base;
	return `${base}?redirect_after=${encodeURIComponent(target)}`;
}

export type SSOErrorKey =
	| 'login.sso.error_not_configured'
	| 'login.sso.error_invalid_state'
	| 'login.sso.error_email_unverified'
	| 'login.sso.error_domain_not_allowed'
	| 'login.sso.error_token_invalid'
	| 'login.sso.error_provider'
	| 'login.sso.error_link_required'
	| 'login.sso.error_not_member'
	| 'login.sso.error_identity_taken'
	| 'login.sso.error_session_scoped'
	| 'login.sso.error_generic';

const ERROR_KEYS: Record<string, SSOErrorKey> = {
	not_configured: 'login.sso.error_not_configured',
	invalid_state: 'login.sso.error_invalid_state',
	email_unverified: 'login.sso.error_email_unverified',
	domain_not_allowed: 'login.sso.error_domain_not_allowed',
	token_invalid: 'login.sso.error_token_invalid',
	provider_error: 'login.sso.error_provider',
	link_required: 'login.sso.error_link_required',
	not_member: 'login.sso.error_not_member',
	identity_taken: 'login.sso.error_identity_taken',
	session_scoped: 'login.sso.error_session_scoped',
	SSO_SESSION_SCOPED: 'login.sso.error_session_scoped',
	failed: 'login.sso.error_generic'
};

/** The i18n key for a ?sso_error= value, or the generic key for unknown codes. */
export function ssoErrorKey(code: string | null | undefined): SSOErrorKey {
	if (!code) return ERROR_KEYS.failed;
	return ERROR_KEYS[code] ?? ERROR_KEYS.failed;
}

/** The workspace slug named by an API SSO_REQUIRED error, if any. */
export function ssoRequiredSlug(error: unknown): string | null {
	if (!error || typeof error !== 'object') return null;
	const body = error as { status?: number; error?: { code?: string; workspace_slug?: string } };
	if (body.status !== 403 || body.error?.code !== 'SSO_REQUIRED') return null;
	const slug = normalizeWorkspaceSlug(body.error.workspace_slug ?? '');
	return slug || null;
}

/**
 * The workspace whose link flow must resume after a password or passkey
 * sign-in. Only a link_required callback carries it; any other outcome leaves
 * the sign-in to continue normally.
 */
export function ssoLinkWorkspace(
	errorCode: string | null | undefined,
	workspaceSlug: string | null | undefined
): string | null {
	if (errorCode !== 'link_required') return null;
	return normalizeWorkspaceSlug(workspaceSlug ?? '') || null;
}

/** Whether an API error says the session is limited to its SSO workspace. */
export function ssoSessionScoped(error: unknown): boolean {
	if (!error || typeof error !== 'object') return false;
	const body = error as { status?: number; error?: { code?: string } };
	return body.status === 403 && body.error?.code === 'SSO_SESSION_SCOPED';
}

export type SSOAccessAction =
	| { kind: 'sso_required'; slug: string }
	| { kind: 'session_scoped' };

/**
 * The in-app notice a workspace denial needs, or null when the caller should
 * keep its usual lost-access handling.
 */
export function ssoAccessAction(error: unknown): SSOAccessAction | null {
	const slug = ssoRequiredSlug(error);
	if (slug) return { kind: 'sso_required', slug };
	return ssoSessionScoped(error) ? { kind: 'session_scoped' } : null;
}
