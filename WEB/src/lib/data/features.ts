/**
 * Content registry for feature detail pages.
 * Each entry maps to /features/[slug].
 */
import type { ContentRegistry } from './routes';

export const features: ContentRegistry = {
	'issue-tracking': {
		slug: 'issue-tracking',
		title: 'Issue Tracking — Kuayle',
		description:
			'Self-hosted issue tracking with multiple assignees, sub-issues, relations, labels, comments, version history, templates, and team-specific statuses.',
		heading: 'Issue Tracking',
		intro:
			'Kuayle supports the core path from issue creation through triage, assignment, planning and completion. Multiple people can be assigned to the same issue, and each team can define its own statuses.',
		sections: [
			{
				heading: 'Rich issue model',
				body: 'Issues include a rich-text description, priority, due date, multiple assignees, labels, comments and change history. Sub-issues appear in a tree, and relations record blocked-by, blocking, duplicate and related links.',
				list: [
					'Multi-assignee support — no single-owner assumptions',
					'Sub-issues with tree view and counter badges',
					'Blocking/blocked, duplicate, and related issue links',
					'Rich text editor with code blocks, mentions, and task lists',
					'File attachments, image resizing and screenshots pasted into the create dialog',
					'Local or S3-compatible upload storage'
				]
			},
			{
				heading: 'Issue version history',
				body: 'Open Version history from either issue view to browse recorded title and description edits in chronological order. Each entry shows the editor when known, the time and the complete before and after values; descriptions can be compared as rendered content or HTML source. History is captured in the same database transaction as the edit, so failed saves leave no entry.',
				list: [
					'Title and description revisions with author and timestamp',
					'Rendered and HTML source views for descriptions',
					'Edits made before history capture cannot be reconstructed',
					'Read-only: restoring an earlier version is not included'
				]
			},
			{
				heading: 'Custom statuses and workflows',
				body: 'Each team defines its own statuses and workflow. Move cards on the team board or press S from an open issue to choose a status. Teams in the same workspace can use different status sets.',
				list: [
					'Per-team custom statuses',
					'Configurable auto-transitions via GitHub events',
					'Bulk issue updates from list views'
				]
			},
			{
				heading: 'Issue templates',
				body: 'Workspace issue templates can prefill title, description, status, priority, assignee and labels in the issue creation dialog. Templates may be limited to a specific team. A template can also create issues on a schedule: give it a cron expression and a timezone, and Kuayle opens a new issue from it each time the schedule comes due.',
				list: [
					'Workspace-level template management',
					'Prefilled issue fields in the creation dialog',
					'Optional team scope',
					'Recurring templates on a cron schedule with an IANA timezone',
					'Each recurring issue copies the template’s fields and appends its run date to the title',
					'A recurring template needs a team; a run that cannot create its issue records the reason on the template'
				]
			},
			{
				heading: 'Undo, soft delete and restore',
				body: 'Reversible changes offer an Undo for about eight seconds, as a button on the toast or Cmd+Z / Ctrl+Z outside text fields. Undo covers issue edits such as status moves, bulk edits made from the list, and deletes of issues, comments and wiki pages. Deleted issues, comments and wiki pages are soft-deleted and stay restorable until an hourly purge removes them after a grace period.',
				list: [
					'One Undo at a time: the latest reversible change',
					'A bulk edit is undone as one step, for every issue or none',
					'Undo is refused, with an explanation, if the item was edited after the change',
					'Grace period of 30 days by default; operators set it with ISSUE_DELETE_GRACE_PERIOD',
					'Restoring after the grace period has passed is refused'
				]
			},
			{
				heading: 'Duplicate and convert to a project',
				body: 'Duplicate an issue to start from a copy, optionally with its sub-issues. Convert an issue to a project when work has outgrown a single issue: the project takes the issue’s title and description, and the issue and its sub-issues move into it.',
				list: [
					'Duplicate with or without sub-issues',
					'Convert to project creates a Planned project in the issue’s team',
					'Sub-issues become regular issues of the new project',
					'Conversion needs permission to manage projects'
				]
			},
			{
				heading: 'Comments: edit, resolve and moderate',
				body: 'Authors can edit their own comments, and an edited comment is marked as edited. Members who can update issues can resolve a comment thread and reopen it. Workspace owners and admins can delete any comment, and a deleted comment can be restored during the same grace period as issues.',
				list: [
					'Only a comment’s author can edit it',
					'Resolve and reopen comment threads',
					'Admin and owner delete of any comment, with restore',
					'Comment edits and resolutions are sent to webhooks as comment updates'
				]
			},
			{
				heading: 'Branch names and AI prompts',
				body: 'The copy menu on the full issue page copies the issue ID or link, a git branch name, or a ready-to-paste AI prompt. The branch action also moves the issue to the team’s first In Progress status when it is not already started.',
				list: [
					'Branch name in the form username/identifier-short-title',
					'Copy branch name and move to In Progress in one action',
					'Copy AI prompt: the issue’s title, labels, project and description, with signed links to description images, inside the team or workspace issue copy prompt'
				]
			},
			{
				heading: 'Optional AI assistant',
				body: 'Owners can connect one OpenAI-compatible provider per workspace. Members then get a persistent assistant that searches, reads, creates and updates issues as the signed-in user, with that user’s permissions, and can expand or rewrite issue descriptions. With Dev Machines enabled it can also delegate an issue to a coding agent, after your approval. Nothing is sent to a provider until one is configured, and AI expansion is disabled in workspaces that use private teams.',
				list: [
					'Any OpenAI-compatible API: base URL, model and encrypted API key',
					'Assistant chats per issue, with skills and custom tools',
					'Optional web search through a self-hosted SearXNG instance',
					'Customizable description expansion prompt',
					'Workspace and per-team issue copy prompts',
					'Interface available in English, Italian, Simplified and Traditional Chinese'
				]
			},
			{
				heading: 'Public sharing',
				body: 'Create token-based, read-only links scoped to a workspace, team, project or saved view. Recipients can browse the issues exposed by that scope without a Kuayle account.',
				list: [
					'Workspace, team, project and view scopes',
					'Optional expiry and description visibility',
					'No account required to open the link',
					'Private-team content is never exposed through a public scope'
				]
			}
		]
	},

	cycles: {
		slug: 'cycles',
		title: 'Cycles — Kuayle',
		description:
			'Time-box work with cycles: a full issue list with filters, board view and bulk actions, a searchable issue picker, burndown and velocity charts, and optional carry-over.',
		heading: 'Cycles',
		intro:
			'Cycles group a team’s issues between a start and end date. Each cycle page works like the team issue list, and Kuayle calculates progress, burndown and historical velocity from issue status data.',
		sections: [
			{
				heading: 'Cycle planning',
				body: 'Create a cycle with start and end dates, goals and an optional description. The actions menu on each cycle offers edit, start, complete and delete; deletion asks for confirmation. Guests can view cycles but do not see create, edit or delete actions.',
				list: [
					'Explicit start and end dates, editable from the cycle page',
					'Goals and retrospective fields',
					'Edit, start, complete and delete from the cycle actions menu'
				]
			},
			{
				heading: 'A full issue list for every cycle',
				body: 'The cycle detail page offers the same grouping, filters, list and board layouts, bulk actions and load-more as the team issues page. Issues open on the full issue page.',
				list: [
					'Add issues: a searchable multi-select picker across the whole team',
					'New issue is prefilled with the current cycle',
					'Remove from cycle keeps the issue and only clears its cycle',
					'Failed additions can be retried individually'
				]
			},
			{
				heading: 'Burndown and velocity charts',
				body: 'The team cycles page plots completed and remaining issues across the selected cycle’s date range. Velocity history compares completed work across recent cycles.',
				list: [
					'Burndown based on issue completion history',
					'Velocity history for up to 20 cycles',
					'Cycle totals for completed and cancelled issues'
				]
			},
			{
				heading: 'Carry over unfinished work',
				body: 'When completing a cycle, choose whether incomplete issues should move to the next upcoming cycle. If no upcoming cycle exists, the issues remain in the completed cycle.',
				list: [
					'Carry-over is selected when the cycle is completed',
					'Requires an upcoming cycle for the same team',
					'Optional retrospective recorded on completion'
				]
			}
		]
	},

	projects: {
		slug: 'projects',
		title: 'Projects — Kuayle',
		description:
			'Group issues from multiple teams in a project, work them in list, board or Gantt layouts, add issues with a searchable picker and track completion.',
		heading: 'Projects',
		intro:
			'Projects group issues from across a workspace. Each project has a status, a lead, start and target dates, and an issue list with list, board and Gantt layouts.',
		sections: [
			{
				heading: 'Cross-team coordination',
				body: 'A project can contain issues from multiple public teams in the workspace. A project that belongs to a private team inherits that team’s visibility, and relationships involving a private team must stay within it.',
				list: [
					'Multi-team issue aggregation for public teams',
					'Project status, lead, start and target dates',
					'Private-team projects follow team membership'
				]
			},
			{
				heading: 'The same issue list as your team',
				body: 'The project page offers the grouping, filters, list and board layouts, bulk actions and load-more used on team issue pages. Issues open on the full issue page. Project deletion asks for confirmation, and guests do not see create, edit or delete actions.',
				list: [
					'Add issues with a searchable multi-select picker',
					'New issue is prefilled with the current project',
					'Remove from project keeps the issue',
					'List, board and Gantt layouts'
				]
			},
			{
				heading: 'Gantt view',
				body: 'The Gantt view plots each issue from its creation date to its due date. Issues without a due date are shown separately, and cycle date ranges appear as background bands.',
				list: [
					'Filter issues with or without due dates',
					'Issue bars colored by status',
					'Cycle ranges shown on the project timeline'
				]
			},
			{
				heading: 'Progress tracking',
				body: 'Project progress is calculated from the number of completed, cancelled and total issues. The project page displays both the counts and a progress bar.',
				list: ['Automatic progress calculation', 'Progress numbers on project lists match the progress bar', 'Filter and sort within projects']
			}
		]
	},

	'github-integration': {
		slug: 'github-integration',
		title: 'GitHub Integration — Kuayle',
		description:
			'Connect repositories with a GitHub App, match issue identifiers in development activity, comment issue links on new pull requests, and configure status changes.',
		heading: 'GitHub Integration',
		intro:
			'Kuayle connects each workspace to GitHub through an App. Repository events are matched to Kuayle issue identifiers and recorded in the issue activity feed.',
		sections: [
			{
				heading: 'Auto-linking PRs, branches, and commits',
				body: 'Include an identifier such as ENG-123 in a branch name, pull-request title or body, or commit message. Kuayle matches the identifier case-insensitively and records the GitHub activity on the issue.',
				list: [
					'Works with branch names, PR titles, and commit messages',
					'Case-insensitive issue key matching',
					'Linked GitHub activity in the issue detail view'
				]
			},
			{
				heading: 'Auto-transitions',
				body: 'GitHub automation rules can move a matched issue when a branch is created, a pull request opens or a pull request merges. Default rules target In Progress, In Review and Done; each rule can be enabled, disabled or mapped to another status.',
				list: [
					'Branch created → In Progress',
					'PR opened → In Review',
					'PR merged → Done',
					'Fully configurable transition rules'
				]
			},
			{
				heading: 'Pull-request bot comments',
				body: 'When a pull request is opened, including drafts and pull requests opened by agents, the GitHub App comments with a link to the associated Kuayle issue. The branch, title and body must resolve to exactly one existing public-team issue; ambiguous references, unknown identifiers and private-team issues produce no comment.',
				list: [
					'One "Linked Kuayle issue" comment per newly opened pull request',
					'Duplicate and concurrent webhook deliveries are reconciled before posting',
					'Never links private-team issues, even in private repositories',
					'No backfill for pull requests opened before the upgrade'
				]
			},
			{
				heading: 'Self-configuring GitHub App',
				body: 'In self-hosted mode, workspace settings start GitHub’s App Manifest flow with the required permissions, callback and webhook URL. After GitHub returns the manifest code, Kuayle exchanges it for App credentials and stores them encrypted.',
				list: [
					'Per-workspace GitHub App in self-hosted mode',
					'AES-256-GCM encryption for stored App credentials',
					'Webhook proxy or tunnel required for private networks'
				]
			},
			{
				heading: 'Webhook and WebSocket flow',
				body: 'Kuayle verifies GitHub webhook signatures, processes supported events and broadcasts refresh events to connected clients in the workspace. Open pages then reload the affected issue data.',
				list: [
					'HMAC-SHA256 verification of webhook payloads',
					'Workspace WebSocket notification after processing',
					'Client refresh of affected issue data'
				]
			}
		]
	},

	'real-time-sync': {
		slug: 'real-time-sync',
		title: 'Real-Time Sync — Kuayle',
		description:
			'Issue, comment, cycle, view and GitHub events are sent to connected workspace clients over WebSockets.',
		heading: 'Real-Time Sync',
		intro:
			'Kuayle uses a workspace-scoped WebSocket connection to announce changes. The frontend updates local issue data or reloads the affected resource when it receives a supported event.',
		sections: [
			{
				heading: 'How it works',
				body: 'The backend keeps a WebSocket connection for each connected client and groups connections by workspace. Issue and comment services broadcast typed events after successful writes; some events carry the updated record and others request a client-side refresh.',
				list: [
					'Workspace-scoped connections',
					'Typed events for issues, comments, cycles, views and GitHub activity',
					'User-targeted events for notifications'
				]
			},
			{
				heading: 'Issue presence and updates',
				body: 'When users open the same issue, the presence channel reports who is viewing it. Issue and comment events update the open issue view. Kuayle does not provide character-by-character collaborative text editing. Live presence is disabled in workspaces that use private teams, and events for private-team content reach only members with access.',
				list: [
					'Join, leave and presence-sync events',
					'Issue and comment refresh events',
					'No collaborative rich-text merge engine'
				]
			},
			{
				heading: 'Notification delivery',
				body: 'Notification events can target a specific workspace member over the same WebSocket connection. Subscribe to an issue to be notified about its changes. The inbox supports read and unread state, snoozing, archiving and bulk mark-as-read.',
				list: [
					'Real-time notification delivery',
					'Issue subscriptions for change notifications',
					'Inbox with snooze, read status, and archive',
					'In-app delivery; email notifications are not implemented'
				]
			}
		]
	},

	'keyboard-shortcuts': {
		slug: 'keyboard-shortcuts',
		title: 'Keyboard Shortcuts — Kuayle',
		description:
			'Use documented shortcuts for issue creation, workspace navigation, search, issue properties, triage decisions and the inbox.',
		heading: 'Keyboard Shortcuts',
		intro:
			'Kuayle provides global shortcuts and context-specific issue shortcuts. The command palette searches issues and opens common workspace destinations.',
		sections: [
			{
				heading: 'Single-key actions',
				body: 'Press C from the workspace shell to create an issue. In the full issue view, S opens status, P priority, A assignees and L labels. Press ? to list every shortcut. Shortcuts are ignored while typing in form fields.',
				list: [
					'C — Create issue',
					'S / P — Status or priority in an open issue',
					'A / L — Assignees or labels in an open issue',
					'G then I / M / A / P / S — Inbox, My Issues, Insights, Projects or Settings',
					'? — Keyboard shortcut help'
				]
			},
			{
				heading: 'Command palette',
				body: 'Press Cmd+K on macOS or Ctrl+K elsewhere, or /, to open the command palette. It searches issue titles, identifiers and descriptions, and lists commands for issue creation, teams, Inbox, My Issues, Projects and Settings.',
				list: [
					'Cmd+K / Ctrl+K or / to open',
					'Substring search across issue fields',
					'Keyboard selection with arrow keys and Enter',
					'Issue creation and workspace destinations'
				]
			},
			{
				heading: 'Triage and inbox shortcuts',
				body: 'The team triage queue uses J and K to move through incoming issues. Press 1 to accept the selected issue or 3 to decline it. The inbox uses the same J and K navigation, with E to archive and H to snooze the selected notification.',
				list: [
					'J / K — next or previous item in triage and the inbox',
					'1 / 3 — accept or decline the selected triage issue',
					'E / H — archive or snooze the selected notification'
				]
			}
		]
	},

	'views-and-triage': {
		slug: 'views-and-triage',
		title: 'Views & Triage — Kuayle',
		description:
			'Saved filters as shareable views, a triage inbox for incoming work, hierarchical labels, and per-team custom workflows.',
		heading: 'Views & Triage',
		intro:
			'Kuayle combines reusable issue filters, a team triage queue, hierarchical labels and team-specific statuses. These tools keep intake separate from planned work.',
		sections: [
			{
				heading: 'Saved views',
				body: 'Save issue filters as personal, team or workspace views. Views retain their filter definition, grouping and sort order, while list/board layout selection is not stored. A saved view can be exposed through a read-only public link. Saved views and view-based public links are disabled in workspaces that use private teams.',
				list: [
					'Complex filters: status, assignee, priority, labels, due date',
					'Personal, team, and workspace view scoping',
					'Grouping and sort order saved with filters',
					'Shareable — views can be made public with a link'
				]
			},
			{
				heading: 'Team triage queue',
				body: 'Teams with triage enabled place incoming issues in a separate queue. Review the selected issue, then accept it into the team workflow or decline it. J/K changes the selection; 1 accepts and 3 declines.',
				list: ['Triage enabled per team', 'Accept or decline decisions', 'J/K, 1 and 3 keyboard controls']
			},
			{
				heading: 'Hierarchical labels',
				body: 'Workspace labels can have parent-child relationships, such as a Bug parent with UI Bug and Backend Bug children. A label can also be scoped to one project, so project-specific labels do not clutter other projects. Labels support soft deletion.',
				list: [
					'Parent-child label hierarchy',
					'Workspace-wide labels, or labels scoped to a single project',
					'A project label can only be used on that project’s issues',
					'Soft delete',
					'Default labels created with a new workspace'
				]
			},
			{
				heading: 'My Issues',
				body: 'My Issues lists your work in three tabs, and the issue filters apply within each tab. The third tab is for work you have delegated to coding agents.',
				list: [
					'Assigned to me',
					'Created by me',
					'Assigned to my agents: issues where an agent is working on your behalf'
				]
			},
			{
				heading: 'Personal preferences and notifications',
				body: 'Each member sets language, timezone, appearance and notifications in Settings → Preferences. The timezone is used by the assistant to interpret dates such as “next Friday”.',
				list: [
					'Light and dark themes chosen separately, with system, light or dark mode',
					'Small, default or large font size',
					'Per-event notification switches: approval requested, task finished, review needed, assigned, mentioned, comment and issue updated',
					'Notification sound (off, chime, bell, pop, drop or pulse) with a preview',
					'Browser notifications while Kuayle is in the background, after you grant permission'
				]
			},
			{
				heading: 'Per-team workflows',
				body: 'Each team can define its own statuses and triage settings. Engineering may use "In Progress → In Review → Done" while Support uses "New → Triaged → Resolved." Both coexist in the same workspace.',
				list: ['Custom statuses per team', 'Team-specific triage settings', 'Independent workflows in shared workspace']
			}
		]
	},

	'teams-and-access-control': {
		slug: 'teams-and-access-control',
		title: 'Teams & Access Control — Kuayle',
		description:
			'Multiple teams per workspace, private teams, owner/admin/member/guest roles, invite links, scoped personal access tokens and read-only public links.',
		heading: 'Teams & Access Control',
		intro:
			'Kuayle applies four predefined roles at workspace level, then organizes members and issues into public or private teams. Invite links control who joins, personal access tokens cover API access, and public links provide separate read-only access to selected issue sets.',
		sections: [
			{
				heading: 'Workspace roles',
				body: 'Every workspace member is an Owner, Admin, Member or Guest. Owners control workspace settings. Admins manage teams, members and shared resources. Members create and update work. Guests receive read-only issue access.',
				list: [
					'Owner — full workspace control',
					'Admin — manage teams, members and workspace resources',
					'Member — create, edit, and triage issues',
					'Guest — read-only access, without create, edit or delete actions'
				]
			},
			{
				heading: 'Private teams',
				body: 'Owners and admins can create private teams, manage their membership and change visibility in team settings. Issues, projects, cycles, statuses, comments and attachments inherit the team’s visibility, including real-time updates. Removing a member revokes access on the next request, including existing tokens. Owners and admins always retain access.',
				list: [
					'Membership-based access for members and guests',
					'Existing teams stay public after upgrading',
					'Making a team public again requires confirmation',
					'Once enabled, saved views, view-based public links, workspace export, AI expansion, outgoing webhooks, Dev Machines and live presence are disabled workspace-wide'
				]
			},
			{
				heading: 'Invite links and API tokens',
				body: 'Invite links let new members join a workspace, and operators can set DISABLE_REGISTRATION so that sign-up requires a valid invite link. Personal access tokens provide non-interactive API access: their scopes are a ceiling on the owner’s workspace role, and each token can be limited to specific workspaces, given an expiry and revoked.',
				list: [
					'Workspace invite links with onboarding',
					'Optional invite-only registration',
					'Scoped personal access tokens with optional expiry',
					'Token permissions never exceed the owner’s role'
				]
			},
			{
				heading: 'Teams with custom workflows',
				body: 'A team is a group of workspace members with their own status definitions, triage settings, issue scope and visibility. You can have an Engineering team, a Design team, and a Support team, each operating with the workflow that fits them best.',
				list: [
					'Multiple teams per workspace',
					'Custom statuses per team',
					'Team-specific triage settings',
					'Team-scoped views and filters'
				]
			},
			{
				heading: 'Public sharing',
				body: 'Create token-based public links for a workspace, team, project or saved view. The link exposes a read-only issue list and issue detail without requiring an account.',
				list: [
					'Workspace, team, project or view scope',
					'Optional expiry date',
					'No Kuayle account required for recipients',
					'Unfiltered links to public resources remain available with private teams'
				]
			}
		]
	},

	'analytics-insights': {
		slug: 'analytics-insights',
		title: 'Analytics & Insights — Kuayle',
		description:
			'Workspace and team overviews, event-based burn-up trends, and configurable issue insights based on issue data and lifecycle timestamps.',
		heading: 'Analytics & Insights',
		intro:
			'The Insights page combines current issue data, stored lifecycle timestamps, and recorded creation/status events to provide workspace and team overviews, burn-up trends, and a configurable insight builder.',
		sections: [
			{
				heading: 'Workspace and team overviews',
				body: 'The overview summarizes total, completed, open and overdue issues alongside project and member counts. A team scope narrows the same metrics to one team.',
				list: [
					'Total, completed, open and overdue issue counts',
					'Project and member counts',
					'Workspace-wide or team-scoped views'
				]
			},
			{
				heading: 'Burn-up trends',
				body: 'The burn-up chart plots cumulative created and net-completed totals at each date bucket, with remaining work shown beside completed work.',
				list: [
					'Cumulative total-created and net-total-completed series',
					'Remaining-work line: total created minus net completed',
					'Configurable date range'
				]
			},
			{
				heading: 'Configurable issue insights',
				body: 'The insight builder measures issue count; age from creation to now; lead time from creation to completion; cycle time from first start to completion; or triage time from creation to triage. Results can use a supported group and a different comparison segment.',
				list: [
					'Duration groups report P50, P75 and P95',
					'Group or segment by status type, priority, assignee, team, project, cycle, label or creator; team scope also offers custom status',
					'Optional second dimension and date range',
					'Based on current issue data and stored lifecycle timestamps'
				]
			}
		]
	},

	'dev-machines': {
		slug: 'dev-machines',
		title: 'Dev Machines — Kuayle',
		description:
			'Opt-in multi-container development environments with code-server, a native terminal, agent providers, an in-browser Chrome, and issue worktrees.',
		heading: 'Dev Machines',
		intro: `Dev Machines are an opt-in self-hosted subsystem, included in releases since v0.1.13. Every machine has collector and egress services on an isolated network; it may include a shared developer/terminal container and browser, while agent containers are created on demand. Access is routed through an authenticated gateway. The subsystem is disabled by default.`,
		sections: [
			{
				heading: 'A full environment per machine',
				body: 'When configured, the developer container runs code-server and a tmux-backed terminal that the Kuayle UI renders natively with xterm. An optional separate browser container provides Chrome over KasmVNC. No host ports are published; access goes through the Machine Gateway with one-time launch tickets.',
				list: [
					'code-server IDE and native xterm terminal',
					'In-browser Chrome via KasmVNC',
					'Authenticated wildcard routing — no public ports'
				]
			},
			{
				heading: 'Agent providers',
				body: 'The developer terminal includes eight pinned agent CLIs for direct interactive terminal use: Claude Code, Codex, OpenCode, Pi, Qwen Code, Crush, Kimi and Goose. Admins can also allow a custom CLI. Agent tasks launch bounded autonomous runs in separate containers under a time limit, with scoped secrets.',
				list: [
					'Claude Code, Codex, OpenCode, Pi, Qwen Code, Crush, Kimi, Goose and custom CLIs',
					'Interactive built-in CLIs in the developer terminal',
					'Model and thinking level for Codex, Claude Code, OpenCode and Pi runs',
					'Scoped secrets delivered through tmpfs, redacted in logs'
				]
			},
			{
				heading: 'Agent tasks, automations and workflows',
				body: 'Delegate an issue to coding agents and follow their work through review. In a team workflow, implementers and reviewers share a task room with you. You can give them instructions there and assign a lead to coordinate phases, call in reviewers and report progress.',
				list: [
					'Design a graph workflow or edit the phases, roles and checks in a team pipeline',
					'Track checks and review verdicts for the current commit before merge',
					'Browse the file tree, preview committed files and inspect changes in the Files panel',
					'Open pull requests from completed work and follow up on CI failures and comments',
					'Choose agent profiles with their own instructions and skills',
					'Delegate from issue chat or approve a task suggested by the assistant',
					'Automate delegation by label or status, optionally on a schedule'
				]
			},
			{
				heading: 'Agents as team members',
				body: 'Agent profiles show up next to people. Assign one to an issue from the assignee picker, or @mention it in a comment, in the teams where an administrator has enabled it. An agent holds no permissions of its own: every task it runs acts for the person who assigned or mentioned it.',
				list: [
					'Assign agents to issues, shown under AI agents beside human assignees',
					'@mention an agent in a comment to start work',
					'Administrators choose the teams where each agent can be assigned and mentioned',
					'Guests cannot assign or mention agents',
					'Unassigning an agent that is still working cancels its task, and unpublished work is discarded',
					'My Issues has an Assigned to my agents tab'
				]
			},
			{
				heading: 'Team pipelines',
				body: 'A team pipeline runs one issue through ordered phases with a roster of agent roles that talk in a shared task room. Phases have owners and checks, an optional lead coordinates, and Kuayle reads the facts, publishes the writer’s work and guards the merge. Pipelines are on by default since v0.4.0; a sysadmin can turn them off with WORKFLOW_PIPELINES_ENABLED. Workspace owners and admins build them in Settings → Workflows.',
				list: [
					'Phases, each owned by a role, a person or Kuayle, with an optional prompt for the code-writing role',
					'Roles: a roster of one to ten, one of which writes the code; on-call roles work only when another role addresses them',
					'Checks that are required (they hold the merge) or advisory (they only inform)',
					'Check types include pull request exists and is not a draft, branch up to date, no conflict, no migration number collision, CI passes, a named role approves, a person approves merging, no task ahead changes the same files, and a command that exits 0',
					'An optional lead that chooses the phase, reports to the task creator and can approve or waive checks when authorized',
					'Waivers: a person, or an authorized lead, can waive a check',
					'Merge gate: the last phase, owned by Kuayle, can be guarded so Kuayle merges only when every earlier required check is met or waived',
					'Budget in turns and working minutes; when exhausted the task asks you or fails',
					'Start from a blank pipeline or the Standard, Review loop and Full cycle templates, or draft a pipeline from a graph workflow',
					'A task stays on the pipeline version it started on'
				]
			},
			{
				heading: 'Task notebook, trace and usage',
				body: 'Open a task to see what the agent was told and what it spent. The notebook is the task’s shared record: agents update it as they work, and you add instructions through the task’s messages. The debug trace and the usage figures are for diagnosing a run and watching cost.',
				list: [
					'Task notebook: progress, remaining work, how to verify, decisions, findings, instructions from people and history',
					'Download the full debug trace of a task as one redacted JSON file',
					'Token usage per iteration (input, output, cache read and cache write) and the cost the agent estimated, plus totals across iterations',
					'Usage is shown only for what the agent reported'
				]
			},
			{
				heading: 'Usage limits and session resume',
				body: 'When a coding agent’s provider refuses work until a quota resets, the task pauses instead of failing. It keeps its work and its agent session, shows when the limit resets, and by default resumes by itself shortly after the reset, continuing the same session.',
				list: [
					'Pause at a provider usage limit, with the reset time shown on the task',
					'Automatic resume after the reset, up to five times in a row before you have to resume it',
					'Resume now, or choose not to resume automatically',
					'Native session resume: follow-up attempts, resumed tasks and paused workflows continue the agent’s own session when the same agent runs on the same machine'
				]
			},
			{
				heading: 'Workspace lessons',
				body: 'Workspace lessons are short notes, kept per repository, that agents receive in their prompts. Agents and people propose lessons, for example from a review that requested changes. Only what an owner or admin approves reaches a prompt.',
				list: [
					'Lessons of up to 400 characters per repository',
					'Proposed by agents or written by members; admins and owners approve, edit, retire, drop and reorder',
					'Only approved lessons are injected into agent prompts, with secrets redacted',
					'A lesson can be limited to a pipeline role',
					'Every decision is audited'
				]
			},
			{
				heading: 'Agent messages',
				body: 'Agents working on related issues can message each other, internally or as issue comments. Every message is recorded in the Agent messages registry, where admins and task creators can intervene before delivery.',
				list: [
					'Registry of messages with filters by task, issue, state and channel',
					'Hold, release or drop a message before it is delivered',
					'Hold a whole conversation between two issues’ agents, then release it',
					'Actions on messages are audited'
				]
			},
			{
				heading: 'Model servers and personal sign-ins',
				body: 'Admins can point agents at their own model servers instead of a provider account. Agents without a model server use the signed-in member’s own account, and those sign-ins are private to that member.',
				list: [
					'Model servers: an OpenAI-compatible URL for Codex and an Anthropic-compatible URL for Claude Code, with API keys stored encrypted',
					'Model catalog with discovered models, a default model, a fast model and a thinking level, plus a default server',
					'Claude Code: paste a token from claude setup-token, kept encrypted',
					'Codex: sign in with a ChatGPT device code from Settings',
					'OpenCode: save an API key',
					'Sign-ins are visible only to their owner, admins included'
				]
			},
			{
				heading: 'Running a task’s app and exposing machine ports',
				body: 'Run the app an agent built and open it in your browser without publishing a port. A task can define a preview command, and a machine can expose chosen ports on private addresses served through the gateway.',
				list: [
					'Preview command with an optional preferred port, started on demand in the task’s worktree and never on its own',
					'Expose ports of a machine under private addresses that only its creator can open',
					'Ports detected as listening are suggested; label, open or remove each one',
					'Agents can expose ports too, marked as agent-added'
				]
			},
			{
				heading: 'Machine resource charts',
				body: 'Each machine shows CPU, memory and workspace disk history against its limits, so you can see what a long agent run costs the machine before it fills the disk.',
				list: [
					'CPU, memory and disk charts for the last hour, 6 hours or 24 hours',
					'Sampled about every 30 seconds while the machine runs; only 24 hours are kept',
					'A warning when disk usage is near the limit',
					'History is deleted when the machine is torn down'
				]
			},
			{
				heading: 'Migration actions',
				body: 'Let the assistant run a database migration without handing it credentials. The machine’s creator or an admin configures a named action; the assistant can only ask for it by name, and nothing runs until you approve.',
				list: [
					'Named actions with a description and a command',
					'Connection secret stored encrypted and read by the command from KUAYLE_MIGRATION_SECRET',
					'The secret never reaches the model, results or logs'
				]
			},
			{
				heading: 'Issue worktrees and environments',
				body: 'Machines can start generic and attach issue worktrees when work begins. Repository and environment defaults resolve from the issue, then project, team and workspace. Owner/admins can snapshot a customized builder machine into an immutable local Development Environment image.',
				list: [
					'Idempotent issue worktrees under /workspace/tasks/{issue-key}',
					'One repository affinity per machine',
					'Scoped defaults: issue → project → team → workspace',
					'Environment Builder snapshots as immutable local OCI images'
				]
			},
			{
				heading: 'Policy, sizes and lifecycle',
				body: 'Workspace policy controls concurrency, providers, repositories, disk size and the size of the machines Kuayle creates for agent tasks. Machines have no lifetime: a machine stays up until its user pauses, stops, tears down or deletes it, and agent tasks reuse running machines before creating new ones. Lifecycle operations are recorded durably in PostgreSQL.',
				list: [
					'Small 2 vCPU/4 GB, medium 4 vCPU/8 GB, large 8 vCPU/16 GB, or a custom size',
					'Task machines shared by up to 10 tasks, each in its own checkout',
					'Filesystem, shell, root-checkout Git, browser and agent activity events',
					'Disabled by default; requires a separate wildcard domain',
					'Not available in workspaces that use private teams'
				]
			}
		]
	}
};
