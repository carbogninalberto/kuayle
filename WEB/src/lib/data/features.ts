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
				body: 'Workspace issue templates can prefill title, description, status, priority, assignee and labels in the issue creation dialog. Templates may be limited to a specific team.',
				list: [
					'Workspace-level template management',
					'Prefilled issue fields in the creation dialog',
					'Optional team scope'
				]
			},
			{
				heading: 'Optional AI assistant',
				body: 'Owners can connect one OpenAI-compatible provider per workspace. Members then get a persistent assistant that works on issues as the signed-in user, with that user’s permissions, and an issue can open its own assistant chat. Nothing is sent to a provider until one is configured, and AI expansion is disabled in workspaces that use private teams.',
				list: [
					'Customizable description expansion prompt',
					'Workspace and per-team issue copy prompts',
					'Interface available in English, Italian, Simplified and Traditional Chinese'
				],
				links: [{ label: 'Everything the assistant can do', href: '/features/assistant' }]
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

	assistant: {
		slug: 'assistant',
		title: 'Built-in Assistant — Kuayle',
		description:
			'A self-hosted issue assistant on your own OpenAI-compatible model: chat with tool calling, skills, custom tools, scheduled jobs, Telegram, voice dictation, pull request and release tools, all behind approvals.',
		heading: 'Built-in Assistant',
		intro:
			'Connect one OpenAI-compatible model and every non-guest member gets a persistent assistant that calls tools as the signed-in user, with that user’s permissions. Anything that changes code, machines or the instance waits on an approval card. Nothing is sent to a provider until an owner configures one.',
		sections: [
			{
				heading: 'Chat that calls tools',
				body: 'The assistant is a function-calling chat on your own model: base URL, model name and an encrypted API key. Conversations and their events are stored in PostgreSQL, survive navigation and API restarts, and are private to their creator. An issue can open its own chat, which starts from a fresh snapshot of that issue and keeps the issue’s team visibility.',
				list: [
					'Search, read, create and update issues, list teams, and watch agent work from chat',
					'Delegate an issue to a coding agent on a Dev Machine, after your approval',
					'One reply is bounded: up to 10 minutes, 400 tool calls and 10 issue changes',
					'Interrupted replies can be retried; generation attempts are leased and idempotent',
					'Guests cannot use the assistant'
				]
			},
			{
				heading: 'Folders, projects and searchable history',
				body: 'Conversations are never shared. Folders and project tags only organize your own list, and the recent-chats list can be searched and filtered by folder or project. A chat attached to an issue follows that issue’s project.',
				list: [
					'Private conversation folders: create, rename, and file chats in them',
					'Tag a chat with a project you can see, or filter for chats with none',
					'Search recents by title'
				]
			},
			{
				heading: 'Skills',
				body: 'Skills are versioned Markdown guidance for the whole workspace or for one team. The assistant lists the active ones by name and description and loads a body when a request matches. It can only propose a skill as a draft: an owner or admin reviews the diff, activates it, or restores an earlier version.',
				list: [
					'Versions, drafts, activation, restore and delete in Settings → Assistant → Skills',
					'Workspace-wide or team scope; private-team skills stay with that team',
					'Members can read skills; owners and admins write them',
					'An editable release-notes style skill drives release drafts'
				]
			},
			{
				heading: 'Custom script tools',
				body: 'Owners and admins can add their own tools: a script in sh, bash, Node or Python with a typed parameter schema. Each saved change is a version that can be restored, and a tool can be test-run with sample arguments and its run history reviewed. The assistant can draft a tool but never activate one. Scripts run on a Dev Machine, in a container without credentials.',
				list: [
					'Versions, drafts, restore and per-tool run history',
					'Test runs from Settings → Assistant → Custom tools',
					'Each run asks for approval, unless an admin marked the tool read-only and automatic',
					'Requires Dev Machines'
				]
			},
			{
				heading: 'Web search',
				body: 'Owners and admins choose a search provider in Settings → Assistant → Research. Results are returned as untrusted data and the assistant cites the URLs it used. Web search is read-only.',
				list: [
					'Brave Search or Tavily with an encrypted API key that is never shown again',
					'Self-hosted SearXNG with no key, when the operator sets WEB_SEARCH_SEARXNG_URL',
					'Optional parallel research sub-tasks (up to eight) on a model you choose, such as a cheaper one, off until an admin turns them on'
				],
				links: [{ label: 'Self-hosting configuration', href: '/self-hosting/configuration' }]
			},
			{
				heading: 'Scheduled jobs',
				body: 'Ask the assistant for a reminder or a deferred turn. A job either posts your instructions as a reminder or continues the chat with them as a new turn, with the usual approvals. Fires, cancellations and expirations are announced in the chat, by web push and on linked Telegram.',
				list: [
					'Once, at a time or after a delay',
					'Interval, repeating, at least a minute apart',
					'Cron with five fields in your profile time zone',
					'Condition: poll a read tool until a field matches or a deadline passes, for example “CI is passing”',
					'Every job expires within 30 days; up to 10 active per conversation'
				]
			},
			{
				heading: 'Images and vision',
				body: 'Attach PNG, JPEG, WebP or GIF images by button, paste or drag and drop, up to 10 MB each and 6 per message. Images are stored in your configured upload storage and served only to the conversation’s readers. Turn on “Model can see images” in the AI settings, which has a built-in probe, and the newest images are sent to a vision-capable model; otherwise the model gets a text note. The assistant can also file the images on an issue as a comment or attachment.',
				list: [
					'Vision is off by default and opt-in per workspace',
					'Telegram photos are stored the same way',
					'Served with nosniff and a script sandbox'
				]
			},
			{
				heading: 'Telegram',
				body: 'The workspace owner saves a BotFather token and a numeric Telegram user-ID allowlist in Settings → Telegram. Each allowed person then links their own Telegram ID to their Kuayle account with a one-time code. The bot answers private messages only, and the web chat and Telegram share the same conversation records. It needs a publicly reachable HTTPS address for Telegram’s webhook.',
				list: [
					'Assistant chat with its issue tools, plus /new and /stop',
					'Inline Approve and Deny buttons on pending approvals, decided as the linked user through the same path as the web card',
					'Photos and image files become chat images; captions become the message',
					'Voice notes and audio messages are transcribed when voice dictation is on',
					'Up to 100 numeric user IDs; usernames and group IDs are refused, and an empty list permits nobody',
					'Notices when a coding task is ready for review, completed, failed or blocked',
					'Messages to a coding agent are approved on the web card only, not by button'
				]
			},
			{
				heading: 'Voice dictation',
				body: 'Dictation is transcription only: no translation and no spoken replies. An optional internal service, started with the voice Compose profile, runs faster-whisper or Vosk on your own server. The owner picks one model in Settings → Voice and the microphone appears in the composer once it is ready. You review the transcript before sending it as an ordinary message, and no audio is stored.',
				list: [
					'faster-whisper base, small, medium or large-v3-turbo, or Vosk small English or Italian',
					'Models are downloaded only from their publishers and verified against pinned digests',
					'Recordings up to 5 minutes; one transcription at a time with a short queue',
					'In the self-hosted stack the service publishes no port and is reachable only from the API'
				]
			},
			{
				heading: 'Approvals, commands and processes',
				body: 'Actions that change something wait on an approval card in the chat. The approver’s role is checked when the request is made and again when it is approved, and each request, decision and outcome is written to the audit log. Commands and servers run on a Dev Machine you own, in a container without credentials.',
				list: [
					'Run one shell command after approval: read-only, or writing only to the chat’s own folder; 60 seconds by default, up to 600',
					'Start a temporary machine for commands when you have none running',
					'Start a server with a private, owner-only preview for up to 30 minutes, then read its status or stop it from chat or the card',
					'Commands never commit or push; changes to a task branch go through a task follow-up',
					'Requires Dev Machines'
				]
			},
			{
				heading: 'Repository scan tools',
				body: 'For questions about code, the assistant reads a temporary, read-only checkout of a repository linked through the GitHub App. Results name the repository, ref and commit read, so a recorded answer shows what was looked at.',
				list: [
					'List files, find files by glob, grep with a regular expression, read a line range and list symbols',
					'Respects .gitignore; links and traversal are blocked; size caps apply',
					'The checkout is removed after 15 minutes',
					'Can read an issue’s live task worktree, uncommitted changes included'
				],
				links: [{ label: 'GitHub integration', href: '/features/github-integration' }]
			},
			{
				heading: 'Pull requests and releases',
				body: 'Read the pull request Kuayle published for an issue’s task, then act on it. Reads need no approval; every change does, and needs a workspace owner or admin, or the task’s creator. A merge only goes through for a head that contains its base branch and whose checks passed.',
				list: [
					'Read pull request state, checks and review comments, with what blocks a merge and the next step',
					'Reply to a review comment, resolve a thread, update the branch, mark ready or back to draft',
					'Merge with the repository’s merge method; a branch behind its base is updated and the approval waits for the checks',
					'List and read releases, and draft the next notes from merged pull requests in your own style skill',
					'Publish a release (owners and admins) after a secret scan, with notes you can edit on the card, then follow its build',
					'Ship in one approval (owners and admins): merge, wait for checks, publish the release and optionally upgrade; the upgrade step needs an instance administrator'
				]
			},
			{
				heading: 'Instance version and upgrade',
				body: 'Ask which version is installed and what the latest release changes. Instance administrators can approve an upgrade from chat; it starts the same updater as Settings → Version, and the card follows progress while the instance restarts.',
				list: [
					'Only instance administrators can upgrade',
					'Needs the in-app updater to be configured and a release newer than the installed one',
					'Requests, refusals and results are audited'
				],
				links: [{ label: 'Updating Kuayle', href: '/self-hosting/updating' }]
			},
			{
				heading: 'Control which tools exist',
				body: 'Settings → Assistant lists every built-in tool with its description, whether it needs approval and whether it is available on this server. Owners and admins switch tools off per workspace; members see the list read-only. A disabled tool is not offered to the model, is refused if called anyway, and a pending approval for it fails when approved, from the web or Telegram.',
				list: [
					'Enforced on the server, not only in the interface',
					'Session-only: personal access tokens cannot change switches',
					'Research sub-tasks start switched off'
				]
			},
			{
				heading: 'Charts and widgets in chat',
				body: 'In the web chat a finished reply can include a chart or a small interactive widget. Charts are drawn from a JSON spec, so no model text becomes HTML. HTML widgets run in an iframe sandboxed without same-origin access, under a content security policy that blocks network requests; this lowers the risk, but WebRTC blocking is not guaranteed in every browser.',
				list: [
					'Bar, line, area and pie charts, one to five series (a pie has exactly one)',
					'Sandboxed HTML widgets, up to 64 KB, with inline scripts and styles only',
					'A malformed or oversized block stays an ordinary code block',
					'Charts and widgets render in the web chat only'
				]
			},
			{
				heading: 'Slack: connected, not delivering yet',
				body: 'An owner or admin can connect one Slack workspace and map a team or project to a channel in Settings → Slack. Saved channels do not receive notifications yet; delivery is still pending, so use Telegram or web push for alerts today.',
				list: [
					'Working: install the Slack app, pick channels, save and remove mappings',
					'Pending: posting notifications or assistant replies to those channels'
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
				body: 'Workspace labels can have parent-child relationships, such as a Bug parent with UI Bug and Backend Bug children. Labels support soft deletion.',
				list: [
					'Parent-child label hierarchy',
					'Workspace-scoped labels',
					'Soft delete',
					'Default labels created with a new workspace'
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
			'Opt-in development machines on one Ubuntu image with a native terminal, eight agent CLIs, Playwright for browser checks, and issue worktrees.',
		heading: 'Dev Machines',
		intro: `Dev Machines are an opt-in self-hosted subsystem, included in releases since v0.1.13. Every machine runs a terminal on one Ubuntu image beside an egress proxy on an isolated network, while agent containers are created on demand from the same image. Access is routed through an authenticated gateway. The subsystem is disabled by default.`,
		sections: [
			{
				heading: 'One machine image',
				body: 'Every machine runs a regular Ubuntu with common tools, a fixed font set and Playwright with Chromium. Its tmux-backed terminal is rendered natively in the Kuayle UI with xterm, and agents install what a project needs with sudo, run the app and take screenshots that look the same on every machine. No host ports are published; access goes through the Machine Gateway with one-time launch tickets.',
				list: [
					'Native xterm terminal in the browser',
					'Playwright and Chromium for agent screenshots',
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
					'Edit the phases, roles and checks of a team pipeline',
					'Track checks and review verdicts for the current commit before merge',
					'Browse the file tree, preview committed files and inspect changes in the Files panel',
					'Open pull requests from completed work and follow up on CI failures and comments',
					'Choose agent profiles with their own instructions and skills',
					'Delegate from issue chat or approve a task suggested by the assistant',
					'Automate delegation by label or status, optionally on a schedule'
				]
			},
			{
				heading: 'Issue worktrees',
				body: 'Machines can start generic and attach issue worktrees when work begins. Repository defaults resolve from the issue, then project, team and workspace.',
				list: [
					'Idempotent issue worktrees under /workspace/tasks/{issue-key}',
					'One repository affinity per machine',
					'Scoped defaults: issue → project → team → workspace'
				]
			},
			{
				heading: 'Policy, sizes and lifecycle',
				body: 'Workspace policy controls concurrency, providers, repositories, disk size and the size of the machines Kuayle creates for agent tasks. Machines have no lifetime: a machine stays up until its user pauses, stops, tears down or deletes it, and agent tasks reuse running machines before creating new ones. Lifecycle operations are recorded durably in PostgreSQL.',
				list: [
					'Small 2 vCPU/4 GB, medium 4 vCPU/8 GB, large 8 vCPU/16 GB, or a custom size',
					'Task machines shared by up to 10 tasks, each in its own checkout',
					'Agent task, lifecycle and resource events recorded per machine',
					'Disabled by default; requires a separate wildcard domain',
					'Not available in workspaces that use private teams'
				]
			}
		]
	},

	'developer-platform': {
		slug: 'developer-platform',
		title: 'Developer Platform — CLI, MCP Server, API and Webhooks | Kuayle',
		description:
			'Work with a self-hosted Kuayle from the terminal and from coding agents: the kuayle CLI, a built-in MCP server for Claude Code, Cursor and Codex, the HTTP API and signed webhooks.',
		heading: 'Developer Platform',
		intro:
			'Kuayle can be driven without the browser: an official command-line interface for people and coding agents, an MCP server built into every instance, a documented HTTP API with scoped personal access tokens, and signed webhooks for issue and comment events.',
		sections: [
			{
				heading: 'The kuayle CLI',
				body: 'kuayle is the official command-line interface and Rust SDK for Kuayle, built for people and coding agents. Issues are addressed by identifier (KUA-123), and teams, projects, labels and people by name. Output is a table on a terminal and JSON when piped.',
				list: [
					'Issues, comments, relations, labels, teams, projects, cycles, templates, views, assets, wiki and registry commands',
					'JSON output with --format json, and JSON errors',
					'Typed exit codes: 2 authentication, 3 not found, 4 invalid input, 5 forbidden, 6 rate limited, 7 network or server error',
					'kuayle usage prints the whole command reference in under 1,000 tokens',
					'Profiles bind an instance URL, workspace and credentials, so one machine can talk to several instances',
					'Credentials live in your OS keychain, with a 0600 file fallback',
					'Agent tasks and workflows are readable; starting or changing them stays in the web app'
				],
				code: [
					{
						label: 'Install on Linux and macOS',
						text: 'curl -fsSL https://raw.githubusercontent.com/carbogninalberto/kuayle/main/CLI/install.sh | sh'
					},
					{
						label: 'Install on Windows (PowerShell)',
						text: 'irm https://raw.githubusercontent.com/carbogninalberto/kuayle/main/CLI/install.ps1 | iex'
					},
					{
						label: 'Or build from source with cargo',
						text: 'cargo install --git https://github.com/carbogninalberto/kuayle kuayle'
					},
					{
						label: 'Everyday commands',
						text: `kuayle usage                                   # every command, for people and agents
kuayle issues list --team ENG --format json
kuayle issues create --title "Fix login redirect" --team ENG --priority 2
kuayle wiki list --team ENG
kuayle registry feed --team ENG --limit 3`
					}
				]
			},
			{
				heading: 'Safe installs, completions and self-update',
				body: 'Both installers download only from the Kuayle repository’s cli-v* releases, check the archive against the release’s checksums.txt (SHA-256) and stop without installing on a missing entry or a mismatch. kuayle self-update does the same checks. Prebuilt targets are Linux x86_64 and arm64 (static, musl), macOS arm64 and Windows x86_64; elsewhere, build from source.',
				list: [
					'KUAYLE_VERSION=cli-vX.Y.Z pins a release; KUAYLE_INSTALL_DIR chooses the directory',
					'Shell completions for bash, zsh and fish',
					'Checksum-verified updates with kuayle self-update'
				],
				code: [
					{ label: 'Shell completions', text: 'kuayle completion <bash|zsh|fish>' },
					{ label: 'Check for updates or update the binary', text: 'kuayle self-update' }
				]
			},
			{
				heading: 'Sign in from the browser, without copying a token',
				body: 'Open Settings → API Tokens → Connect CLI, choose the scopes, workspace and lifetime, then run the command it shows. The secret is in the URL fragment of the /cli/connect link, so a browser never sends it to the server; the CLI posts it directly and the server stores only its hash. Links expire after 15 minutes by default (up to 24 hours) and are single-use unless you allow more uses.',
				list: [
					'Pass the link on stdin or set KUAYLE_CONNECT_LINK to keep it out of shell history',
					'--force replaces existing credentials; a failed setup restores the previous state and revokes the token it minted',
					'What the CLI can do is the token’s scopes intersected with your workspace role, exactly as in the web app',
					'Prefer a manual token? Create one in Settings → API Tokens; the Developer preset covers the CLI, and Read only is enough for reading',
					'For CI and agents, set KUAYLE_URL and KUAYLE_WORKSPACE and log in with a token from the environment'
				],
				code: [
					{
						label: 'Connect with the link from Settings',
						text: `kuayle auth connect 'https://kuayle.example.com/cli/connect#code=kuayle_cl_...'
kuayle auth status`
					},
					{
						label: 'Or log in with a personal access token',
						text: 'kuayle auth login --url https://kuayle.example.com --workspace acme --token kuayle_pat_...'
					}
				]
			},
			{
				heading: 'Teach your coding agent the CLI',
				body: 'The repository bundles an agent skill, compatible with skills.sh, so Claude Code and other agents learn when and how to call kuayle. Without it, add a few lines to your agent’s context file.',
				list: [
					'The skill tells the agent to run kuayle usage, prefer --format json and branch on exit codes',
					'Wiki edits send the page version and fail with WIKI_VERSION_CONFLICT instead of overwriting a colleague’s change',
					'The skill tells agents never to print the access token'
				],
				code: [
					{
						label: 'Install the bundled skill',
						text: 'npx skills add carbogninalberto/kuayle --skill kuayle'
					}
				],
				links: [
					{ label: 'Full CLI guide (docs/cli.md)', href: 'https://github.com/carbogninalberto/kuayle/blob/main/docs/cli.md' },
					{ label: 'The skill (CLI/skills/kuayle/SKILL.md)', href: 'https://github.com/carbogninalberto/kuayle/blob/main/CLI/skills/kuayle/SKILL.md' }
				]
			},
			{
				heading: 'MCP server for coding agents',
				body: 'Every Kuayle instance serves a Model Context Protocol server at /mcp, so Claude Code, Claude Desktop, Cursor, Codex and other MCP clients can read and update issues and wiki pages. Create a personal access token under Settings → API Tokens with only the scopes the agent needs, then open Settings → MCP server and copy the snippet for your client. Replace kuayle.example.com, acme and kuayle_pat_YOUR_TOKEN with your own instance, workspace slug and token.',
				list: [
					'Tools for workspaces, teams, statuses, projects, cycles, labels, members, issues, comments and wiki pages',
					'Resources: kuayle://issue/{identifier} and kuayle://wiki/{team|project}/{scope_id}/{page_id}',
					'Each call is dispatched to the HTTP API with the caller’s token: scopes, workspace role and private-team visibility all apply, and changes appear in history under the token’s user',
					'Only personal access tokens are accepted; OAuth sign-in for MCP clients is not available yet',
					'Streamable HTTP, stateless; requests are limited to 10 per second per client address',
					'?workspace=<slug> selects the workspace; it can be left out when the token reaches a single workspace'
				],
				code: [
					{
						label: 'Claude Code',
						text: `claude mcp add --transport http kuayle "https://kuayle.example.com/mcp?workspace=acme" \\
  --header "Authorization: Bearer kuayle_pat_YOUR_TOKEN"`
					},
					{
						label: 'Cursor',
						file: '~/.cursor/mcp.json',
						text: `{
  "mcpServers": {
    "kuayle": {
      "url": "https://kuayle.example.com/mcp?workspace=acme",
      "headers": {
        "Authorization": "Bearer kuayle_pat_YOUR_TOKEN"
      }
    }
  }
}`
					},
					{
						label: 'Codex (set the KUAYLE_TOKEN environment variable to your token)',
						file: '~/.codex/config.toml',
						text: `[mcp_servers.kuayle]
url = "https://kuayle.example.com/mcp?workspace=acme"
bearer_token_env_var = "KUAYLE_TOKEN"`
					}
				],
				links: [{ label: 'MCP server guide (docs/mcp.md)', href: 'https://github.com/carbogninalberto/kuayle/blob/main/docs/mcp.md' }]
			},
			{
				heading: 'HTTP API',
				body: 'The same API the web app uses is available with scoped, expiring personal access tokens, and the reference is published as an OpenAPI 3.1 document.',
				links: [{ label: 'API reference', href: '/api-reference' }]
			},
			{
				heading: 'Webhooks',
				body: 'Register a payload URL and a secret under Settings → Webhooks and choose the events you want. Kuayle sends an HTTP POST for each one. Payloads are signed with HMAC-SHA256 using your secret, in the X-Webhook-Signature header (sha256=…); X-Webhook-Event names the event and X-Webhook-Delivery identifies the delivery.',
				list: [
					'Seven events: issue.created, issue.updated, issue.deleted, issue.triaged, comment.created, comment.updated and comment.deleted',
					'Delivered at least once and stored in the database, so they survive restarts; deduplicate on X-Webhook-Delivery and do not rely on order',
					'Retries: a failed delivery is retried after 30 s, 2 min, 10 min, 30 min and 2 h, then given up',
					'Pause on failure: a webhook that fails three times in a row is paused for five minutes, and its deliveries wait',
					'Delivery log: the history icon next to a webhook lists recent deliveries with their state (pending, retrying, delivered or failed), event, time, attempts, last error and next attempt',
					'Each webhook can be switched off without deleting it',
					'Off for workspaces that have or had a private team; creating or enabling one there is refused',
					'Projects, cycles and wiki pages send no events, and neither does restoring a deleted issue or comment'
				],
				links: [{ label: 'Webhook payloads and signature in the API reference', href: '/api-reference' }]
			}
		]
	}
};
