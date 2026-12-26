/**
 * Kuayle's side of every comparison, verified against the implementation (BE/, UI/, selfhosting/)
 * at the versions listed below. One source of truth: alternative pages, the compare matrix and the homepage read from here.
 * Gaps are stated as gaps. Update this file when the product changes.
 */
import type { Mark } from './competitor-types.ts';

export const KUAYLE_FACTS_SOURCE = 'SSO, SCIM, backups, the Jira importer and Git forge connections were checked against Kuayle v0.4.4. Other Kuayle comparisons use v0.2.23.';

export interface KuayleFact {
	mark: Mark;
	text: string;
}

export const KUAYLE = {
	license: { mark: 'yes', text: 'Apache 2.0. The full source is in one public repository.' },
	hosting: {
		mark: 'yes',
		text: 'Self-hosted with Docker Compose (Caddy, PostgreSQL, Redis, API, frontend). There is no hosted Kuayle service.'
	},
	pricing: {
		mark: 'yes',
		text: 'No licence fee and no paid tier. Nothing is gated behind a key; you pay for your own server.'
	},
	sso: {
		mark: 'yes',
		text: 'Every workspace includes OIDC or SAML 2.0 single sign-on and SCIM 2.0 provisioning for free. SSO supports just-in-time provisioning and verified-email account linking. Workspaces can require SSO while owners keep password access for emergencies. Okta and Microsoft Entra ID can provision users and groups through SCIM. Owners and admins manage SCIM tokens through the API only.'
	},
	ai: {
		mark: 'yes',
		text: 'A built-in assistant on your own OpenAI-compatible model searches, creates and updates issues and delegates them to coding agents (Claude Code, Codex, OpenCode and others) on opt-in, self-hosted Dev Machines. Each task is checked independently and opens a pull request; automations and editable workflows start agents on a label or status. Agents are also members: assign an issue to an agent, alone or with people, or @mention it in a comment, in the teams an admin enables; it works with the permissions of the person who assigned it.'
	},
	mcp: {
		mark: 'yes',
		text: 'Built-in remote MCP server at the instance /mcp endpoint (Streamable HTTP), authenticated with a scoped personal access token: Claude Code, Claude Desktop, Cursor and Codex read and update issues and wiki pages. No OAuth sign-in yet.'
	},
	api: {
		mark: 'yes',
		text: 'HTTP API with a published OpenAPI 3.1 reference and scoped, expiring personal access tokens. Webhooks deliver seven issue and comment events (issue.created, issue.updated, issue.deleted, issue.triaged, comment.created, comment.updated, comment.deleted), HMAC-signed, stored and retried, with a delivery log. Projects, cycles and wiki pages send no events, and webhooks are off in workspaces that have or had a private team.'
	},
	importers: {
		mark: 'partial',
		text: 'A built-in Jira importer for Jira Cloud and Server/Data Center, with JQL selection, a dry-run preview, mapping and a per-item error report; re-runs update instead of duplicating. No Linear, CSV or GitHub Issues importer. Kuayle-to-Kuayle workspace export and import (.kuayle.zip) is built in.'
	},
	gitForges: {
		mark: 'partial',
		text: 'GitHub App, GitLab, Gitea and Forgejo: branches, commits and pull or merge requests link to issues, with status automation on PR events and issue-link comments. GitLab, Gitea and Forgejo connect by signed webhook. No Bitbucket yet, and agents publish and merge pull requests on GitHub only.'
	},
	data: {
		mark: 'yes',
		text: 'In your own PostgreSQL and storage (local disk or S3-compatible). Scheduled, optionally encrypted backups with S3 upload, retention and verify are built in; you run updates and keep a copy of backups off the host.'
	},
	views: {
		mark: 'partial',
		text: 'List and board layouts, saved views, triage inbox and a project Gantt chart. No calendar or table view yet.'
	},
	planning: {
		mark: 'partial',
		text: 'Cycles with burndown, velocity and carry-over; cross-team projects; workspace and team analytics. No initiatives or configurable dashboards.'
	},
	issues: {
		mark: 'yes',
		text: 'Multiple assignees, sub-issues, relations, labels, priorities, due dates, templates, team-specific statuses and title/description version history.'
	},
	access: {
		mark: 'yes',
		text: 'Public and private teams, workspace roles (owner, admin, member, guest) plus custom roles with permission codes and per-team overrides, multiple workspaces per instance.'
	},
	customFields: { mark: 'no', text: 'No custom fields, estimates or time tracking.' }
} as const satisfies Record<string, KuayleFact>;

export type KuayleDimension = keyof typeof KUAYLE;

/** Implemented features, grouped for the homepage grid. Only list what ships today. */
export const KUAYLE_FEATURE_GROUPS: { group: string; blurb: string; items: { label: string; href?: string }[] }[] = [
	{
		group: 'Track',
		blurb: 'Shape the work.',
		items: [
			{ label: 'Multiple assignees per issue', href: '/features/issue-tracking' },
			{ label: 'Sub-issues and relations', href: '/features/issue-tracking' },
			{ label: 'Labels, priorities, due dates', href: '/features/issue-tracking' },
			{ label: 'Issue templates', href: '/features/issue-tracking' },
			{ label: 'Title and description history', href: '/features/issue-tracking' },
			{ label: 'Team-specific statuses', href: '/features/views-and-triage' }
		]
	},
	{
		group: 'Plan',
		blurb: 'See where it stands.',
		items: [
			{ label: 'Cycles with carry-over', href: '/features/cycles' },
			{ label: 'Burndown and velocity', href: '/features/cycles' },
			{ label: 'Cross-team projects', href: '/features/projects' },
			{ label: 'Project Gantt chart', href: '/features/projects' },
			{ label: 'Workspace and team insights', href: '/features/analytics-insights' }
		]
	},
	{
		group: 'Collaborate',
		blurb: 'Work in one place.',
		items: [
			{ label: 'Threaded comments and @mentions', href: '/features/issue-tracking' },
			{ label: 'Team and project wikis', href: '/features/wiki' },
			{ label: 'Saved views and triage inbox', href: '/features/views-and-triage' },
			{ label: 'Real-time sync', href: '/features/real-time-sync' },
			{ label: 'Keyboard shortcuts and ⌘K', href: '/features/keyboard-shortcuts' },
			{ label: 'Installable app with push notifications', href: '/features/real-time-sync' },
			{ label: 'Public share links' },
			{ label: 'Attachments' }
		]
	},
	{
		group: 'Integrate',
		blurb: 'Connect your code and your agents.',
		items: [
			{ label: 'Built-in assistant on your own model', href: '/features/assistant' },
			{ label: 'Telegram bot for the assistant', href: '/features/assistant' },
			{ label: 'Voice dictation on your own server', href: '/features/assistant' },
			{ label: 'Delegate issues to coding agents', href: '/features/dev-machines' },
			{ label: 'Agent automations and workflows', href: '/features/dev-machines' },
			{ label: 'GitHub App: branches, commits, PRs', href: '/features/github-integration' },
			{ label: 'GitHub bot with its own name, avatar and ability switches', href: '/features/github-integration' },
			{ label: 'GitLab, Gitea and Forgejo linking', href: '/features/forge-integrations' },
			{ label: 'Status automation on PR events', href: '/features/github-integration' },
			{ label: 'Jira importer (Cloud and Server/Data Center)', href: '/features/jira-import' },
			{ label: 'Signed webhooks', href: '/features/developer-platform' },
			{ label: 'kuayle CLI for people and agents', href: '/features/developer-platform' },
			{ label: 'MCP server for coding agents', href: '/features/developer-platform' },
			{ label: 'Scoped personal access tokens', href: '/features/teams-and-access-control' }
		]
	},
	{
		group: 'Control',
		blurb: 'Decide who sees what.',
		items: [
			{ label: 'Private teams', href: '/features/teams-and-access-control' },
			{ label: 'OIDC or SAML single sign-on', href: '/features/sso-and-scim' },
			{ label: 'SCIM user and group provisioning', href: '/features/sso-and-scim' },
			{ label: 'Workspace roles', href: '/features/teams-and-access-control' },
			{ label: 'Multiple workspaces', href: '/features/sso-and-scim' },
			{ label: 'Workspace export and import', href: '/self-hosting/workspace-transfer' }
		]
	},
	{
		group: 'Deploy',
		blurb: 'Run it yourself.',
		items: [
			{ label: 'Docker Compose stack', href: '/self-hosting/docker-compose' },
			{ label: 'Local disk or S3 storage', href: '/self-hosting/storage' },
			{ label: 'Scripted and in-app updates', href: '/self-hosting/updating' },
			{ label: 'Scheduled encrypted backups', href: '/self-hosting/backups' },
			{ label: 'Opt-in Dev Machines', href: '/features/dev-machines' }
		]
	}
];
