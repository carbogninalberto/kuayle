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
			'Connect repositories with a GitHub App, match issue identifiers in development activity, configure status changes, and set the bot’s name, abilities, reviews, merges and releases.',
		heading: 'GitHub Integration',
		intro:
			'Kuayle connects each workspace to GitHub through an App. Repository events are matched to Kuayle issue identifiers and recorded in the issue activity feed. The same linking and status rules also work for GitLab, Gitea and Forgejo.',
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
				heading: 'A bot with its own name and picture',
				body: 'Each workspace can give its GitHub bot a display name (up to 64 characters) and a profile picture, uploaded as PNG, JPEG, WebP or GIF up to 2 MB or linked from an https address. Kuayle starts its comments and pull-request descriptions with that name and picture. GitHub still shows the App’s own logo as the author; change that in the App’s settings on GitHub. An uploaded picture is served publicly so GitHub can display it.',
				list: [
					'Display name falls back to “Kuayle” when left empty',
					'SVG pictures are rejected',
					'Configured in the workspace’s GitHub settings'
				]
			},
			{
				heading: 'Switch each ability on or off',
				body: 'Seven abilities can be turned on or off per workspace: link issues on pull requests, send CI and review feedback to tasks, post agent review findings, act on pull requests, merge pull requests, publish releases and review when mentioned. A turned-off ability is refused where the GitHub write happens, even when someone approves it in Kuayle. Everything is on by default except review on mention, which is opt-in.',
				list: [
					'Link issues, task feedback, review comments, pull-request actions, merges, releases and mention reviews',
					'Enforced by the backend, not only hidden in the interface',
					'Turning an ability off does not undo what the bot already did'
				]
			},
			{
				heading: 'Reviews on @mention',
				body: 'With the ability on, someone with write access to the repository can mention the bot on a pull request that a Kuayle agent task opened and is awaiting review on, and ask for a review. The text after the mention becomes the review’s focus, and the findings are posted back on the pull request. The review runs with the permissions of the person who created the task, on the coding agent you choose for mentions or the task’s own. Mentions from bots, from commenters without write access and on pull requests with no waiting task are ignored.',
				list: [
					'Opt-in; off until an admin turns it on',
					'Optional agent harness and model for mention reviews',
					'A redelivered webhook converges on the same review'
				]
			},
			{
				heading: 'CI failure feedback and review-thread replies',
				body: 'When a check fails on a task’s pull request, or a trusted reviewer requests changes, Kuayle starts a follow-up attempt on the task. With pull-request actions on, the bot can reply to and resolve review threads, bring a pull-request branch up to date and mark a pull request ready, after approval in Kuayle.',
				list: [
					'Failed checks and change requests become follow-up attempts',
					'Only people who can push to the repository can trigger follow-up work',
					'Thread replies, branch updates and ready-for-review follow an approval'
				]
			},
			{
				heading: 'Merge and release actions',
				body: 'After you approve in Kuayle, the bot can merge a task’s pull request and publish a GitHub release. GitHub still enforces branch protection and required checks. Each repository can have its own merge method (squash, merge commit or rebase); without a choice, Kuayle uses the first method the repository allows, in that order.',
				list: [
					'Merge method set per linked repository in Dev Machines settings',
					'Merges and releases each have their own ability switch',
					'Agents publish and merge on GitHub only; GitLab, Gitea and Forgejo are linking and automation only'
				]
			},
			{
				heading: 'App setup checker',
				body: 'The GitHub settings page checks the App against the webhook events and permissions Kuayle needs for CI results and review requests. It lists what is missing or still waiting to be accepted, links to the App’s permissions page and re-checks when you come back to the window.',
				list: [
					'Lists missing events and permissions',
					'Shows permission upgrades waiting for acceptance on the installation',
					'Check again button'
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

	'forge-integrations': {
		slug: 'forge-integrations',
		title: 'GitLab, Gitea and Forgejo Integration — Kuayle',
		description:
			'Link GitLab, Gitea and Forgejo branches, commits and merge requests to Kuayle issues with signed webhooks, issue-link comments and the same status automation as GitHub.',
		heading: 'GitLab, Gitea and Forgejo',
		intro:
			'Besides the GitHub App, Kuayle connects GitLab, Gitea and Forgejo. A workspace owner adds a connection, points the forge’s webhook at Kuayle, links repositories, and the forge’s activity is matched to issue identifiers.',
		sections: [
			{
				heading: 'Signed webhook connections',
				body: 'In Settings → Forge integrations, an owner chooses the provider and enters the forge’s base URL, a webhook secret and an optional access token. Kuayle shows the connection’s webhook URL to paste into the forge. The connection ID selects the secret, so a request with an unknown connection, a bad token or a bad signature is rejected before any payload field is trusted.',
				list: [
					'GitLab: secret token header; Gitea and Forgejo: HMAC-SHA256 signature of the body',
					'Each delivery is processed once per connection; an identical redelivery is ignored',
					'Repositories are linked by external ID and full name',
					'Self-managed instances work; https is required unless the operator opts in to private networks'
				]
			},
			{
				heading: 'Merge request, branch and commit linking',
				body: 'Include an identifier such as ENG-123 in a branch name, commit message or merge or pull request title or description. The same matching rules as GitHub apply: exactly one existing issue must be named, otherwise the item is stored without a link, and words that only look like identifiers, such as SHA-256, are not links.',
				list: [
					'GitLab: merge request and push events',
					'Gitea and Forgejo: push, create and pull request events',
					'GitLab has no branch-created event, so a push from an all-zero commit counts as a new branch',
					'Linked activity appears on the issue'
				]
			},
			{
				heading: 'Issue-link comments',
				body: 'With an access token set, Kuayle comments the linked Kuayle issue on a newly opened merge or pull request. The token needs api scope on GitLab or repository write access on Gitea and Forgejo. Without a token, linking and status automation still work; only the comment is skipped.',
				list: [
					'One comment on a newly opened merge or pull request',
					'The token is optional and used only for that comment'
				]
			},
			{
				heading: 'The same status automation as GitHub',
				body: 'Forge connections reuse the workspace’s GitHub automation rules: a created branch moves the issue to In Progress, an opened merge request to In Review and a merged one to Done, unless an admin changed or disabled a rule. Edit the rules once in the GitHub settings and they apply to every forge.',
				list: [
					'Branch created → In Progress',
					'Merge request opened → In Review',
					'Merge request merged → Done',
					'The first connection adds the default rules only when they are missing'
				],
				links: [{ label: 'GitHub integration', href: '/features/github-integration' }]
			},
			{
				heading: 'What it does not do yet',
				body: 'Agents publish and merge pull requests on GitHub only; on GitLab, Gitea and Forgejo, Kuayle links and automates but does not open or merge requests. Bitbucket is not supported. Unknown or unlinked repositories and unsupported events are acknowledged and change nothing.',
				list: [
					'No agent publishing or merging on GitLab, Gitea or Forgejo',
					'No Bitbucket',
					'Forges on a private network need FORGE_ALLOW_PRIVATE_NETWORK=true'
				]
			}
		]
	},

	'jira-import': {
		slug: 'jira-import',
		title: 'Jira Importer for Jira Cloud and Data Center — Kuayle',
		description:
			'Import Jira Cloud or Jira Server/Data Center issues into Kuayle with JQL selection, a dry-run preview, field mapping, sprints as cycles, attachments and an error report.',
		heading: 'Jira importer',
		intro:
			'Kuayle includes a Jira importer for Jira Cloud and Jira Server/Data Center. A workspace owner or admin connects a site, previews what would be imported, maps Jira values to Kuayle teams, statuses, members and priorities, then runs the import. Jira is the only tracker with an importer today.',
		sections: [
			{
				heading: 'Connect Jira Cloud or Server/Data Center',
				body: 'In Settings → Import, choose Jira Cloud (site URL, account email and API token) or Jira Server / Data Center (base URL and a personal access token). Credentials are stored encrypted and used only by that import. Only workspace owners and admins can run imports.',
				list: [
					'Jira Cloud through the v3 REST API with an email and API token',
					'Jira Server/Data Center through the v2 REST API with a personal access token',
					'An optional JQL filter chooses which issues are imported; empty means all issues',
					'A Jira site on a private network needs the operator to set IMPORT_ALLOW_PRIVATE_NETWORK=true'
				]
			},
			{
				heading: 'Dry-run preview',
				body: 'Run a preview before anything is written. It reads the selection and reports counts of issues, sub-issues, comments, attachments, links and sprints, plus the Jira projects, statuses, priorities, labels and users it found. It also lists what no mapping can carry, such as custom fields and users whose email Jira hides.',
				list: [
					'Nothing is created in Kuayle during a preview',
					'The import cannot start until a preview has completed',
					'Unmapped custom fields are listed so you can decide before importing'
				]
			},
			{
				heading: 'What is mapped',
				body: 'You choose where each Jira project goes and how Jira values translate. Jira users are matched to workspace members by email, or mapped by hand when Jira hides the email.',
				list: [
					'Projects to Kuayle teams, and statuses to each team’s statuses',
					'Users to workspace members; unmatched authors are credited by name in the text',
					'Priorities to Kuayle priorities',
					'Labels and components to labels, created when missing',
					'Sprints to cycles, matched by name, or ignored',
					'Epics to projects or to parent issues; sub-tasks to sub-issues',
					'Issue links to relations'
				]
			},
			{
				heading: 'Comments, attachments and history',
				body: 'Descriptions and comments are converted to Kuayle’s editor format, and content that cannot be represented is listed in the preview. Comments keep their author when the Jira user is matched, and their original times. Attachments are downloaded into Kuayle storage and linked from the description. The Jira change history is added as a summary comment.',
				list: [
					'Attachments over the size limit or that fail to download are skipped and reported',
					'Each issue links back to its Jira key',
					'Imported issues keep their Jira creation and update times'
				]
			},
			{
				heading: 'Error report and re-runs',
				body: 'When an import finishes, fails or is cancelled, the error report lists every skipped or failed item with its reason. An import can be run again against the same Jira site: issues already imported are updated when the Jira issue or your mapping changed and skipped when not, so nothing is duplicated. A re-run also picks up comments and attachments added since.',
				list: [
					'Per-item outcome and reason, with load more',
					'Imports can be cancelled while running',
					'Re-runs update in place using the Jira issue ID and site as the key'
				]
			},
			{
				heading: 'What is not included',
				body: 'There is no Linear, CSV or GitHub Issues importer, and no importer for Asana, ClickUp, Trello or other trackers. Jira custom fields are listed in the preview but not imported. To move other work, use the HTTP API with a scoped personal access token.',
				list: [
					'Linear, CSV and GitHub Issues importers are not shipped',
					'Jira custom fields, workflows and Marketplace app data are not imported'
				],
				links: [
					{ label: 'Jira alternative', href: '/jira-alternative' },
					{ label: 'Jira Data Center end of life', href: '/jira-data-center-end-of-life' },
					{ label: 'API reference', href: '/api-reference' }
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
