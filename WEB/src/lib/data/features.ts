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
					'Dependency badges and hover cards count a link only while both issues are open. Completing or cancelling either issue clears the warning. Issue details keep the link, and reopening restores the warning when both issues are open again.',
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
					'Copy AI prompt: the issue’s title, labels, project and description, with signed links to description images, wrapped in the team’s or workspace’s AI prompt template'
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
			'Issue, comment, cycle, view and GitHub events are sent to connected workspace clients over WebSockets, with Web Push and an installable app for notifications.',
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
					'In-app delivery over WebSockets, plus Web Push to enrolled devices; email notifications are not implemented'
				]
			},
			{
				heading: 'Web Push notifications',
				body: 'With Web Push enabled, notifications also reach members whose browser or installed app is closed. A sysadmin generates a VAPID key pair, enters a contact and enables Web Push in Settings → Push notifications; the key pair is stored encrypted, and the three VAPID variables can manage it from the environment instead. Each member then enrolls individual devices in Settings → Preferences, and can revoke the current device or pause push on all devices. The page needs a secure context (HTTPS), and the backend needs outbound HTTPS on port 443 to the browser push services.',
				list: [
					'VAPID keys — generated in the app or with the backend image’s vapid-keys command',
					'Per-device enrollment — each browser or installed app opts in on its own',
					'Send test notification — shows how many of your devices accepted or failed delivery',
					'Every push shows a system notification; Kuayle sends no silent pushes',
					'Regenerating the key pair needs confirmation, and every device must enable push again afterwards',
					'iOS and iPadOS 16.4 or later deliver push only to the app launched from the Home Screen; Safari tabs and Telegram’s in-app browser receive none'
				]
			},
			{
				heading: 'Installable app and offline shell',
				body: 'Kuayle ships a web app manifest and a service worker, so supported browsers can install it as a standalone app. The worker precaches only the built app shell and public icons and shows a static offline page when a navigation cannot reach the server. API data, WebSockets, authenticated responses and page HTML always go to the network and are never cached. A new version waits until you choose to reload, or until every Kuayle tab has closed. Kuayle does not work offline: the offline shell only replaces a browser error page.',
				list: [
					'Web app manifest with standalone display and install icons',
					'Service worker with a cache-first app shell and an offline fallback page',
					'Notification clicks open the matching issue in the app',
					'Self-hosting setup: see Configuration for the VAPID variables'
				],
				links: [{ label: 'Web Push configuration', href: '/self-hosting/configuration' }]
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

	'sso-and-scim': {
		slug: 'sso-and-scim',
		title: 'SSO, SCIM and Passkeys — Kuayle',
		description:
			'Set up OIDC across workspaces or choose OIDC or SAML for each workspace. Kuayle includes SCIM provisioning and passkeys for free.',
		heading: 'Authentication: SSO, SCIM and passkeys',
		intro:
			'People who belong to several workspaces can sign in once through an OIDC provider managed by the operator. Each workspace can still choose its own OIDC or SAML provider and require that sign-in. SSO, SCIM and passkeys are free.',
		sections: [
			{
				heading: 'One sign-in across workspaces',
				body: 'Choose Sign in with instance SSO. The first time, use your password or passkey to prove you own the Kuayle account, then finish signing in with the provider. A matching email alone cannot link an account.',
				list: [
					'Switch between workspaces where you already belong. Linking an account adds no memberships or roles.',
					'Removing a membership ends access to that workspace.',
					'A workspace that requires its own SSO still asks you to sign in through its provider.'
				],
				links: [{ label: 'Configure instance OIDC', href: '/self-hosting/configuration' }]
			},
			{
				heading: 'OIDC or SAML 2.0 for each workspace',
				body: 'An owner or admin configures the provider in Settings → SSO and chooses OIDC or SAML 2.0. For OIDC, the page shows the exact redirect URI to register. For SAML, Kuayle publishes metadata for the workspace and imports the identity provider’s metadata from an uploaded XML file or an HTTPS URL. The OIDC client secret is encrypted at rest and never returned by the API.',
				list: [
					'OIDC authorization-code flow with PKCE S256, a random state and a nonce; the ID token’s signature, issuer, audience and expiry are verified',
					'SAML 2.0 sign-in started by Kuayle, with signed assertions, a per-workspace entity ID and several signing certificates for key rollover',
					'Allowed email domains; Google and Microsoft multi-tenant issuers require at least one',
					'Provider notes for Keycloak, Microsoft Entra ID, Google and Okta in the single sign-on guide',
					'Operators can also pin the OIDC settings of a single workspace through environment variables'
				]
			},
			{
				heading: 'Workspace provisioning and account linking',
				body: 'The first sign-in through a workspace’s identity provider can create the account. Kuayle needs a verified email from the provider, and its domain must be allowed. The new account joins the workspace as a Member or a Guest, whichever the workspace is set to. Apart from accounts created by SCIM, an existing account is never linked by email alone.',
				list: [
					'Verified email required; a missing email_verified claim counts as unverified',
					'Default role for new accounts: Member or Guest',
					'An existing account signs in with its password or passkey and links the identity, and only if it is already a workspace member',
					'Returning identities stop working when the person leaves the workspace or the domain list no longer covers their email'
				]
			},
			{
				heading: 'Require SSO, with owner break-glass',
				body: 'Turn on Require SSO and members and guests can reach the workspace only with a session minted by its identity provider. Owners keep password sign-in, so a misconfigured provider does not lock the workspace out. The owner exemption covers interactive sign-in only: personal access tokens and CLI links for a workspace that requires SSO must be created from that workspace’s SSO session.',
				list: [
					'Password and passkey sessions for members and guests are refused with SSO_REQUIRED',
					'Owners keep password sign-in as the break-glass path',
					'Turning Require SSO on stops older tokens for that workspace unless they were created through its SSO',
					'People without a linked identity can still sign in with a password to link one'
				]
			},
			{
				heading: 'How workspace SSO stays isolated',
				body: 'Signing in through a workspace provider limits the session to that workspace. Kuayle stores each identity by workspace, issuer and subject. Even if two workspaces use the same provider, one administrator cannot grant access to the other workspace.',
				list: [
					'Separate SSO configuration, identities and Require SSO setting per workspace',
					'Other workspaces answer 403 SSO_SESSION_SCOPED and are hidden from the workspace list',
					'Passkey changes, profile edits, creating workspaces, accepting invites and starting updates are refused from a workspace SSO session',
					'Personal access tokens created from a workspace SSO session must be limited to that workspace'
				]
			},
			{
				heading: 'SCIM 2.0 users and groups',
				body: 'Point Okta or Microsoft Entra ID at the workspace’s SCIM base URL, /api/scim/v2/<workspace-slug>, with a bearer token. Users and Groups support create, read, replace, patch and delete, and the ServiceProviderConfig, ResourceTypes and Schemas discovery endpoints are available. Bulk operations are not supported. Provisioned users join as Members.',
				list: [
					'Deactivating a user removes workspace and team access, ends their sessions and revokes their personal access tokens and CLI links',
					'Map a SCIM group to a Kuayle team and its members join the team, including private teams; unmapping removes only the memberships SCIM granted',
					'Step-by-step Okta and Microsoft Entra ID guides in the self-hosting documentation',
					'A SCIM-created account can bind its first identity-provider subject through SSO using its verified email'
				]
			},
			{
				heading: 'SCIM token management',
				body: 'Each workspace has one SCIM token. Kuayle stores only its SHA-256 hash and shows the new token once, when it is rotated. Owners and admins read the token status, rotate or revoke the token and map groups to teams through the workspace API. Settings → SSO has no SCIM section yet; the self-hosting guide shows how to rotate the token from the browser console while signed in.',
				list: [
					'Rotate returns the new token once; update the identity provider immediately',
					'Revoke keeps provisioned users, groups and team mappings',
					'A token is rejected for any workspace other than its own'
				]
			},
			{
				heading: 'Passkeys (WebAuthn)',
				body: 'People can add passkeys to their account and sign in with a fingerprint, face, screen lock or security key instead of a password. Passkeys need HTTPS and use the instance’s FRONTEND_URL as the relying party. An owner can keep a passkey next to a password as break-glass access.',
				list: [
					'User verification is required on every passkey sign-in',
					'Up to 20 passkeys per account; adding one needs a recent sign-in',
					'Rename a passkey, or remove it to end the sessions it created',
					'A workspace SSO session cannot add or remove passkeys'
				]
			},
			{
				heading: 'Workspace basics for owners',
				body: 'Two general workspace settings sit next to access control. Owners choose the minimum role allowed to create shared links and give the workspace a logo.',
				list: [
					'Shared link minimum role: Owner, Admin or Member; the default is Admin and only an owner can change it',
					'Workspace logo: upload a PNG, JPEG, WebP or GIF up to 2 MB, or enter an image URL'
				],
				links: [{ label: 'Roles, custom roles and private teams', href: '/features/teams-and-access-control' }]
			}
		]
	},

	'teams-and-access-control': {
		slug: 'teams-and-access-control',
		title: 'Teams & Access Control — Kuayle',
		description:
			'Multiple teams per workspace, private teams, four built-in roles plus custom roles with permission codes and per-team overrides, invite links, scoped tokens and read-only public links.',
		heading: 'Teams & Access Control',
		intro:
			'Kuayle gives every workspace four built-in roles and lets owners define custom roles with their own permission codes and per-team overrides. Members and issues are organized into public or private teams. Invite links control who joins, personal access tokens cover API access, and public links provide separate read-only access to selected issue sets. Single sign-on and SCIM have their own page.',
		sections: [
			{
				heading: 'Built-in workspace roles',
				body: 'Every workspace starts with four built-in roles: Owner, Admin, Member and Guest. Owners control workspace settings. Admins manage teams, members and shared resources. Members create and update work. Guests receive read-only issue access. Built-in roles cannot be edited or deleted.',
				list: [
					'Owner — full workspace control',
					'Admin — manage teams, members and workspace resources',
					'Member — create, edit, and triage issues',
					'Guest — read-only access, without create, edit or delete actions'
				]
			},
			{
				heading: 'Custom roles, presets and team overrides',
				body: 'Owners can define custom roles in Settings → Members. A role has a name, a description and a set of permission codes, such as issue:create, project:manage or workspace:transfer. When creating one, start from a built-in role as a preset or choose the codes yourself. An owner can also give a member a different role inside one team. Permissions are read on every request, so a change applies without signing in again.',
				list: [
					'Permission codes grouped by area, or a preset copied from the Owner, Admin, Member or Guest role',
					'Per-team overrides: a person can hold one role in the workspace and another in a team',
					'Member and team assignment counts per role; a role that is still assigned cannot be deleted',
					'Assigning a role is limited to grants the assigner already holds, in the workspace and in every team override',
					'Invite links offer Member and Guest; give a custom role after the person joins or in a direct invitation',
					'In older features without a matching permission code, custom roles and team overrides get guest-level access; SSO, SCIM and import settings still need a built-in Admin or Owner'
				],
				links: [{ label: 'Single sign-on, SCIM and passkeys', href: '/features/sso-and-scim' }]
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
				body: 'The developer terminal includes eight pinned agent CLIs for direct interactive terminal use: Claude Code, Codex, OpenCode, Pi, Qwen Code, Crush, Kimi and Goose. Admins can also allow a custom CLI. Dashboard tasks start bounded autonomous runs. When the workspace allows sudo, built-in agents can run directly in a dedicated agent terminal. Other attempts, including custom providers, run in separate containers.',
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
				body: 'A team pipeline runs one issue through ordered phases with a roster of agent roles that talk in a shared task room. Phases have owners and checks, an optional lead coordinates, and Kuayle reads the facts, publishes the writer’s work and guards the merge. Pipelines are on by default; a sysadmin can turn them off with WORKFLOW_PIPELINES_ENABLED. Workspace owners and admins build them in Settings → Workflows.',
				list: [
					'Phases, each owned by a role, a person or Kuayle, with an optional prompt for the code-writing role',
					'One to ten roles can share the work. Writers take turns, and on-call roles join when addressed or needed for a required check',
					'Checks that are required (they hold the merge) or advisory (they only inform)',
					'Check types include pull request exists and is not a draft, branch up to date, no conflict, no migration number collision, CI passes, a named role approves, a person approves merging, no task ahead changes the same files, and a command that exits 0',
					'An optional lead that chooses the phase, reports to the task creator and can approve or waive checks when authorized',
					'Waivers: a person, or an authorized lead, can waive a check',
					'Merge gate: the last phase, owned by Kuayle, can be guarded so Kuayle merges only when every earlier required check is met or waived',
					'Budget in turns and working minutes; when exhausted the task asks you or fails',
					'Start from a blank pipeline or the Standard, Review loop and Full cycle templates',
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
					'Run kuayle self-update to install the latest CLI security fixes. CLI releases are independent of server upgrades.'
				],
				code: [
					{ label: 'Shell completions', text: 'kuayle completion <bash|zsh|fish>' },
					{ label: 'Check for updates or update the binary', text: 'kuayle self-update' }
				],
				links: [{ label: 'CLI releases and checksums', href: 'https://github.com/carbogninalberto/kuayle/releases?q=cli-v' }]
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
				body: 'Every Kuayle instance serves a Model Context Protocol server at /mcp, so Claude Code, Claude Desktop, Cursor, Codex and other MCP clients can create projects and work with issues and wiki pages. Create a personal access token under Settings → API Tokens with only the scopes the agent needs, then open Settings → MCP server and copy the snippet for your client. Replace kuayle.example.com, acme and kuayle_pat_YOUR_TOKEN with your own instance, workspace slug and token.',
				list: [
					'Tools for workspaces, teams, statuses, projects, cycles, labels, members, issues, comments and wiki pages',
					'Use create_project with the project:manage scope and a project name. You can also set a team and lead. Retrying the call creates another project.',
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
	},

	wiki: {
		slug: 'wiki',
		title: 'Wiki — Kuayle',
		description:
			'Self-hosted team and project wikis next to your issues: a folder tree, autosave, version history with restore, read-only publishing, backlinks, a daily registry and AI help.',
		heading: 'Wiki',
		intro:
			'Every team and every project in Kuayle has its own wiki, so specs, runbooks and meeting notes live next to the issues they explain. Pages are written in the same rich-text editor as issue descriptions, and the assistant, the MCP server and the CLI can read and edit them too.',
		sections: [
			{
				heading: 'Team and project wikis in a folder tree',
				body: 'Organize pages in a tree up to six levels deep. Folders group pages, and you can add a page inside another one, rename, move up or down, or move a page to another parent or the top level. A side panel shows the page outline from its headings and the files it contains. Deleting a folder moves its pages up a level.',
				list: [
					'One wiki per team and one per project',
					'Rich-text editor with slash-command blocks, headings and file uploads',
					'Deleted pages can be restored for the same grace period as deleted issues',
					'Read access follows the team: private team wikis stay invisible to non-members, and guests can read but not write'
				]
			},
			{
				heading: 'Autosave and live viewers',
				body: 'Edits are saved automatically two seconds after you stop typing, and leaving the page saves immediately. Each save carries the page version, so a page someone else changed is never overwritten: Kuayle stops, keeps your text and offers to load the latest version. Avatars show who else is viewing the page.',
				list: [
					'Unsaved, Saved and Not saved states in the page header',
					'Version-conflict warning instead of a silent overwrite',
					'Viewer avatars for people on the same page'
				]
			},
			{
				heading: 'Version history with diffs and restore',
				body: 'Title and content changes are recorded with who made them. Open the history to read each change as a git-style diff or as before and after panes, then restore the title or content to the value from before or after a change. A restore is saved as a new change, so the text you replaced stays in the history.',
				list: [
					'History for every page, oldest to newest',
					'Diff or before/after view',
					'Restore from the history dialog'
				]
			},
			{
				heading: 'Publish a page read-only',
				body: 'Each page can be off, internal or public. Internal opens a clean reader for members who can already see the wiki. Public creates a link anyone can read without signing in. Optionally include the pages inside it, replace the link when it leaks, or turn publishing off to make the old link stop working at once.',
				list: [
					'Off, internal or public per page, with optional child pages',
					'Replace a public link: the old one stops working immediately',
					'Public links need a workspace role that is allowed to share publicly',
					'Pages of private teams cannot be made public',
					'A public page shows mentioned wiki pages by title; pages of private teams are never named'
				]
			},
			{
				heading: 'References and backlinks',
				body: 'Attach wiki pages to an issue from a team or project, search every wiki you can see, or drag a page from the tree onto the issue. Type @ in an issue description or a comment to mention a wiki page as a chip. Each page lists the issues and pages that reference it, so you can see where a decision is used.',
				list: [
					'Wiki pages section on every issue',
					'@ mention chips in issues, comments and other pages',
					'"Referenced in" backlinks on each page',
					'People without access see a restricted-page chip instead of the title'
				],
				links: [{ label: 'Issue tracking', href: '/features/issue-tracking' }]
			},
			{
				heading: 'Daily registry and AI overviews',
				body: 'Turn on the registry for a wiki to get a dated log of work. Agents and the assistant add entries as work happens, and a published pull request from an agent task is logged automatically. When an admin has set up AI, generate an overview of a period on demand (today, the last 7 days, or up to 31 days) or have one written daily or weekly on a schedule.',
				list: [
					'Off by default, enabled per team or project wiki',
					'Entries from agent tasks, the assistant, the CLI and the API',
					'AI overviews on demand or on a daily or weekly schedule, kept as past overviews',
					'Overviews use the AI model configured in Settings → AI'
				],
				links: [{ label: 'Dev Machines and agent tasks', href: '/features/dev-machines' }]
			},
			{
				heading: 'AI rework and ask in chat',
				body: 'Select text in a page and rework it with the workspace AI, the same way as an issue description. Or open the page in the assistant chat, with the page and any selected text added as context, then ask a question or request an edit. The assistant reads and edits the page with your permissions.'
			},
			{
				heading: 'Assistant, MCP and CLI',
				body: 'The built-in assistant can list, read, create, update and move pages, read their history and set internal publishing. Deleting a page, restoring a version, making a page public, replacing or removing a public link, and turning the registry off wait for your approval. External tools use a personal access token: the MCP server searches, reads, creates and updates pages with the wiki:read and wiki:write scopes, and the CLI covers listing, the tree, reading, writing, moving, history, restore and the registry.',
				list: [
					'Assistant tools with approval cards for destructive and public changes',
					'MCP search_wiki_pages, get_wiki_page, create_wiki_page and update_wiki_page',
					'Updates need the page version and fail on a conflict instead of overwriting',
					'CLI wiki and registry commands; page content may be Markdown or HTML'
				],
				links: [{ label: 'API reference', href: '/api-reference' }]
			}
		]
	}
};
