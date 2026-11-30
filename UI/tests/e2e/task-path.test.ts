import { copyFileSync, mkdirSync } from 'node:fs';
import { join } from 'node:path';
import { test, expect, type Page, type TestInfo, type WebSocketRoute } from '@playwright/test';
import { openPanel } from './side-panel';

// The sidebar's task card shows the path the task took (KUA-133): compact by
// default, one control for the whole path, each step linking to its section
// in the agent view. Messages and reviews are in the agent view only.
test.use({ timezoneId: 'UTC', locale: 'en-US' });

const at = (minute: number, second = 0) =>
	`2026-10-26T10:${String(minute).padStart(2, '0')}:${String(second).padStart(2, '0')}Z`;
const time = at(0);

const baseTask = (over: any = {}) => ({
	id: 'task-1',
	workspace_id: 'workspace-1',
	conversation_id: 'chat-1',
	creator_id: 'user-1',
	issue_id: 'issue-1',
	team_id: 'team-1',
	prompt: 'Add search to the issue list',
	provider: 'opencode',
	model: 'kimi-k2',
	thinking: '',
	state: 'awaiting_review',
	reason: 'Workflow · Review → CI: approved; waiting for CI on the pull request',
	generation: 3,
	failure_count: 0,
	machine_id: 'machine-1',
	checkout_id: 'checkout-1',
	run_id: 'run-impl-2',
	created_at: time,
	updated_at: at(29),
	...over
});
let column = 0;
const node = (id: string, type: string, label: string, over: any = {}) => ({
	id,
	type,
	label,
	position: { x: type === 'start' ? (column = 0) : (column += 300), y: 0 },
	...over
});
async function fixture(page: Page) {
	const conversation = {
		id: 'chat-1',
		workspace_id: 'workspace-1',
		creator_id: 'user-1',
		issue_id: 'issue-1',
		team_id: 'team-1',
		title: 'Implement search',
		created_at: time,
		updated_at: time
	};
	const issue = { id: 'issue-1', identifier: 'ENG-1', title: 'Implement search', status: 'todo', description: '' };
	const state = {
		task: baseTask({ reason: 'Ready for review', run_id: 'run-3' }) as any,
		workflow: {
			task_state: 'awaiting_review',
			task_generation: 3,
			can_decide: false,
			workflow_id: 'standard',
			name: 'Standard',
			version: 1,
			builtin: true,
			graph: {
				nodes: [node('start', 'start', 'Start'), node('implement', 'agent', 'Implement'), node('end', 'end', 'Done')],
				edges: [],
				budget: {}
			},
			node: 'implement',
			status: 'awaiting_review',
			visits: {},
			sequence: 0,
			steps: [],
			runs: [],
			pauses: [],
			profiles: []
		} as any,
		// A task without a workflow lists its attempts and its state changes.
		runs: [
			{
				id: 'run-3',
				provider_id: 'codex',
				status: 'succeeded',
				created_at: at(9),
				started_at: at(10),
				completed_at: at(13),
				changed_files: []
			},
			{
				id: 'run-2',
				provider_id: 'codex',
				status: 'failed',
				created_at: at(6),
				started_at: at(7),
				completed_at: at(8),
				changed_files: []
			},
			{
				id: 'run-1',
				provider_id: 'claude-code',
				status: 'failed',
				created_at: at(1),
				started_at: at(2),
				completed_at: at(5),
				changed_files: []
			}
		] as any[],
		transitions: [] as any[],
		providers: [] as any[],
		// How many of the next reads of the workflow fail.
		workflowFails: 0,
		attemptFails: 0,
		publication: { step: null } as any,
		sessions: [] as any[],
		// Every agent-task request, as "<method> <task>/<rest>".
		requests: [] as string[],
		sockets: [] as WebSocketRoute[],
		events: [] as any[]
	};
	// The task's times are today's, so the path shows hours, not dates.
	await page.clock.setFixedTime(new Date(at(40)));
	await page.routeWebSocket('**/api/workspaces/test/ws', () => {});
	await page.routeWebSocket('**/conversations/chat-1/stream*', (socket) => state.sockets.push(socket));
	await page.route('https://raw.githubusercontent.com/**', (route) => route.fulfill({ json: [] }));
	await page.route('**/api/**', async (route) => {
		const url = new URL(route.request().url()),
			path = url.pathname;
		const workspace = { id: 'workspace-1', slug: 'test', name: 'Test Workspace', current_user_role: 'owner' };
		if (path === '/api/auth/me')
			return route.fulfill({ json: { id: 'user-1', name: 'Owner', email: 'owner@example.test' } });
		if (path === '/api/workspaces') return route.fulfill({ json: [workspace] });
		if (path === '/api/workspaces/test') return route.fulfill({ json: workspace });
		if (path === '/api/notifications') return route.fulfill({ json: { notifications: [], unread_count: 0 } });
		if (path.endsWith('/assistant/status'))
			return route.fulfill({ json: { configured: true, model: 'assistant-model' } });
		if (path.endsWith('/conversations')) return route.fulfill({ json: [conversation] });
		if (path.endsWith('/task-options'))
			return route.fulfill({ json: { providers: state.providers, model_servers: [] } });
		if (path.endsWith('/tasks')) return route.fulfill({ json: { tasks: [state.task] } });
		if (path.endsWith('/events'))
			return route.fulfill({ json: state.events.filter((e) => e.cursor > Number(url.searchParams.get('after') ?? 0)) });
		if (path.endsWith('/conversations/chat-1'))
			return route.fulfill({
				json: { conversation, issue, messages: [], agent_messages: [], cursor: 0, has_more: false }
			});
		const match = path.match(/\/agent-tasks\/([^/]+)(\/.*)?$/);
		if (match) {
			const [, id, rest = ''] = match;
			if (id !== state.task.id) return route.fulfill({ status: 404, json: { error: { code: 'NOT_FOUND' } } });
			state.requests.push(`${route.request().method()} ${id}${rest}`);
			if (rest === '/workflow') {
				if (state.workflowFails > 0) {
					state.workflowFails--;
					return route.fulfill({ status: 500, json: { error: { code: 'INTERNAL' } } });
				}
				return route.fulfill({ json: state.workflow });
			}
			if (rest === '/runs' && state.attemptFails > 0) {
				state.attemptFails--;
				return route.fulfill({ status: 500, json: { error: { code: 'INTERNAL' } } });
			}
			if (rest === '/runs') return route.fulfill({ json: { runs: state.runs } });
			if (rest === '/history') {
				const after = Number(url.searchParams.get('after') ?? 0);
				return route.fulfill({ json: { transitions: state.transitions.filter((t) => t.sequence > after) } });
			}
			if (/^\/runs\/[^/]+\/logs$/.test(rest)) return route.fulfill({ json: { logs: [] } });
			if (rest.endsWith('/checks')) return route.fulfill({ json: [] });
			if (rest === '/live-messages') return route.fulfill({ json: { messages: [] } });
			if (rest === '/sessions') return route.fulfill({ json: { sessions: state.sessions } });
			if (rest.endsWith('/publication')) return route.fulfill({ json: state.publication });
			if (rest === '/signals') return route.fulfill({ json: [] });
			return route.fulfill({ json: state.task });
		}
		return route.fulfill({ json: [] });
	});
	const emit = (type: string, payload: any) => {
		const event = {
			id: crypto.randomUUID(),
			conversation_id: 'chat-1',
			cursor: state.events.length + 1,
			type,
			payload
		};
		state.events.push(event);
		state.sockets.at(-1)!.send(JSON.stringify(event));
	};
	return { state, emit };
}

const tasksRegion = (page: Page) => page.getByRole('region', { name: 'Coding tasks' });
const pathOf = (page: Page) => tasksRegion(page).getByRole('list', { name: 'Path taken' });
const count = (requests: string[], wanted: string) => requests.filter((request) => request === wanted).length;

async function showAgents(page: Page) {
	const tasks = tasksRegion(page);
	await expect(page.getByTestId('panel-toggle')).toBeVisible();
	if (!(await tasks.isVisible())) await openPanel(page, 'Agents');
	await expect(tasks).toBeVisible();
}

// The screenshots asked for with the change are also kept outside the test
// output when KUA133_SHOTS names a directory.
async function shot(page: Page, testInfo: TestInfo, name: string) {
	const file = testInfo.outputPath(name);
	await page.screenshot({ path: file });
	const keep = process.env.KUA133_SHOTS;
	if (keep) {
		mkdirSync(keep, { recursive: true });
		copyFileSync(file, join(keep, name));
	}
}

test('a task without a workflow shows its attempts and state changes the same way', async ({ page }) => {
	const { state } = await fixture(page);
	// The Standard flow, as the workflow panel draws it for such a task.

	state.task = baseTask({
		state: 'awaiting_review',
		reason: 'Ready for review',
		provider: 'codex',
		model: 'gpt-5',
		run_id: 'run-3',
		generation: 3
	});
	state.runs = [
		{
			id: 'run-3',
			provider_id: 'codex',
			status: 'succeeded',
			created_at: at(9),
			started_at: at(10),
			completed_at: at(13),
			changed_files: []
		},
		{
			id: 'run-2',
			provider_id: 'codex',
			status: 'failed',
			created_at: at(6),
			started_at: at(7),
			completed_at: at(8),
			changed_files: []
		},
		{
			id: 'run-1',
			provider_id: 'claude-code',
			status: 'failed',
			created_at: at(1),
			started_at: at(2),
			completed_at: at(5),
			changed_files: []
		}
	];
	const change = (sequence: number, from_state: string, to_state: string, minute: number, reason = '') => ({
		sequence,
		task_id: 'task-1',
		from_state,
		to_state,
		reason,
		created_at: at(minute)
	});
	state.transitions = [
		change(1, '', 'queued', 1, 'Created'),
		change(2, 'queued', 'running', 2),
		change(3, 'running', 'failed', 5, 'The build is broken'),
		change(4, 'failed', 'queued', 6, 'Retried'),
		change(5, 'queued', 'failed', 8, 'No machine'),
		change(6, 'failed', 'queued', 9, 'Retried'),
		change(7, 'queued', 'running', 10),
		change(8, 'running', 'awaiting_review', 13, 'Ready for review')
	];
	await page.setViewportSize({ width: 1440, height: 900 });
	await page.goto('/test/assistant?conversation=chat-1');
	await showAgents(page);
	const rows = pathOf(page).getByRole('listitem');
	// Compact: the last outcome and the attempt the task is on.
	await expect(page.getByRole('region', { name: 'Agents', exact: true }).getByTestId('task-workflow')).toHaveCount(0);
	await expect(rows.getByRole('link')).toHaveText([/^Codex/, /^Codex/]);
	await expect(rows.nth(0).getByRole('img', { name: 'Failed' })).toBeVisible();
	await expect(rows.nth(0).getByRole('link')).toContainText('×2');
	await expect(rows.nth(1).getByRole('img', { name: 'Done' })).toBeVisible();
	await expect(rows.nth(1).getByRole('link')).toContainText('×3');
	await expect(rows.nth(1).getByRole('link')).toContainText('10:10 AM · 3m');
	await expect(rows.nth(1).getByRole('link')).toHaveAttribute('href', /agent=task-1#run-run-3$/);
	// The attempt is over and the task waits: the path says why, once.
	await expect(rows.nth(1).getByTestId('task-path-note')).toHaveText('Ready for review');
	await expect(tasksRegion(page).getByText('Ready for review')).toHaveCount(1);
	expect(state.requests).not.toContain('GET task-1/workflow');

	await tasksRegion(page).getByRole('button', { name: 'Full path' }).click();
	await expect(rows.getByRole('link')).toHaveText([/^Claude Code/, /^Codex/, /^Codex/]);
	// An attempt opens to its state changes, each with its time.
	await rows.nth(0).getByRole('button', { name: 'Details of Claude Code' }).click();
	const changes = rows.nth(0).getByTestId('task-path-detail').locator('p');
	await expect(changes).toHaveText([
		/^Queued · Created\s*10:01 AM/,
		/^Running\s*10:02 AM/,
		/^Failed · The build is broken\s*10:05 AM/
	]);
	// Its time is absolute for a screen reader, and on keyboard focus.
	const when = changes.nth(2).getByRole('button');
	await expect(when).toHaveAccessibleName(/Oct 26, 2026, 10:05 AM/);
	await rows.nth(1).getByRole('link').focus();
	await page.keyboard.press('Shift+Tab');
	await expect(when).toBeFocused();
	await expect(
		page
			.locator('[data-slot="tooltip-content"]:not([data-state="closed"])')
			.filter({ hasText: 'Oct 26, 2026, 10:05 AM' })
	).toBeVisible();
	await when.blur();

	// The workflow panel draws the Standard flow and shows the same path under it.
	await openPanel(page, 'Workflow');
	const panel = page.getByTestId('workflow-panel');
	await expect(panel.getByTestId('task-workflow')).toContainText('Standard · version 1');
	await expect(panel.getByRole('list', { name: 'Path taken' }).getByRole('link')).toHaveText([/^Codex/, /^Codex/]);
	expect(count(state.requests, 'GET task-1/workflow')).toBe(1);
});

test('the path fits a phone, in the sheet, and its links leave the sheet', async ({ page }, testInfo) => {
	await fixture(page);
	await page.setViewportSize({ width: 390, height: 844 });
	await page.goto('/test/assistant?conversation=chat-1');
	await showAgents(page);
	const rows = pathOf(page).getByRole('listitem');
	await expect(rows).toHaveCount(2);
	await expect(pathOf(page).getByTestId('task-path-note')).toHaveText(['Ready for review']);
	const sheet = page.getByRole('dialog');
	await expect(sheet).toBeVisible();
	const within = async () => {
		for (const row of await rows.all()) {
			const box = await row.boundingBox();
			expect(box!.x).toBeGreaterThanOrEqual(0);
			expect(box!.x + box!.width).toBeLessThanOrEqual(390);
		}
		// The name and the time are both readable on every step.
		for (const link of await rows.getByRole('link').all()) {
			await expect(link.locator('.font-medium')).toBeVisible();
			await expect(link.locator('time')).toBeVisible();
		}
		expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBeTruthy();
	};
	await within();
	await shot(page, testInfo, 'path-compact-phone.png');
	await tasksRegion(page).getByRole('button', { name: 'Full path' }).click();
	await expect(rows).toHaveCount(3);
	await within();
	await page.screenshot({ path: testInfo.outputPath('path-expanded-phone.png') });

	// A step opens in the agent view, which the sheet would cover.
	await rows.nth(0).getByRole('link').click();
	await expect(page).toHaveURL(/agent=task-1#run-run-1$/);
	await expect(sheet).toBeHidden();
	await expect(page.locator('#run-run-1').getByRole('button').first()).toHaveAttribute('aria-expanded', 'true');
});

test('the sidebar has no composer and no review action; both are in the agent view', async ({ page }) => {
	const { state, emit } = await fixture(page);
	state.providers = [
		{ id: 'codex', display_name: 'Codex', supported_modes: ['autonomous'], custom: false },
		{ id: 'opencode', display_name: 'OpenCode', supported_modes: ['autonomous'], custom: false },
		{ id: 'claude-code', display_name: 'Claude Code', supported_modes: ['autonomous'], custom: false }
	];
	state.publication = {
		step: {
			id: 'publication-1',
			agent_run_id: 'run-impl-2',
			status: 'succeeded',
			command_argv: [],
			completed_at: at(25)
		},
		branch: 'kuayle/eng-1',
		pull_request_url: 'https://github.com/acme/app/pull/12'
	};
	await page.setViewportSize({ width: 1440, height: 900 });
	await page.goto('/test/assistant?conversation=chat-1');
	await showAgents(page);
	const tasks = tasksRegion(page);
	await expect(pathOf(page).getByRole('listitem')).toHaveCount(2);
	await expect(tasks.getByRole('link', { name: 'Open pull request' })).toBeVisible();

	// The card neither writes to the agent nor asks for a review.
	await expect(tasks.getByRole('textbox')).toHaveCount(0);
	await expect(tasks.getByRole('region', { name: 'Live messages' })).toHaveCount(0);
	await expect(tasks.getByRole('button', { name: 'Send', exact: true })).toHaveCount(0);
	await tasks.getByRole('button', { name: 'More actions', exact: true }).click();
	await expect(page.getByRole('menuitem', { name: 'Open environment' })).toBeVisible();
	await expect(page.getByRole('menuitem', { name: /review/i })).toHaveCount(0);
	await page.keyboard.press('Escape');

	// The agent view writes to the agent…
	await pathOf(page).getByRole('listitem').last().getByRole('link').click();
	const thread = page.getByRole('region', { name: 'Agent thread of ENG-1' });
	await expect(thread).toBeVisible();
	await expect(page.getByRole('textbox', { name: 'Write to the agent' })).toBeVisible();

	// …and shows the reviews asked of the task's pull request.
	state.sessions = [
		{
			id: 'session-2',
			task_id: 'review-9',
			provider: 'claude-code',
			purpose: 'review',
			state: 'completed',
			created_at: at(31),
			updated_at: at(33),
			task_state: 'completed',
			review: {
				task_id: 'review-9',
				reviewed_task_id: 'task-1',
				requested_by: 'user-1',
				provider: 'claude-code',
				commit_sha: '0123456789abcdef0123456789abcdef01234567',
				repository: 'acme/app',
				pull_request_number: 12,
				pull_request_url: 'https://github.com/acme/app/pull/12',
				base_branch: 'main',
				focus: '',
				attempt: 1,
				post_to_pull_request: false,
				verdict: 'request_changes',
				findings: '- handle the **empty** query',
				comment_state: 'not_requested',
				created_at: at(31),
				updated_at: at(33)
			}
		}
	];
	emit('task.review_updated', { task_id: 'task-1', review_task_id: 'review-9', state: 'completed' });
	const reviews = thread
		.getByRole('list', { name: 'Path taken' })
		.getByRole('region', { name: 'Review by Claude Code' });
	await expect(reviews.getByText('Review by Claude Code', { exact: true })).toBeVisible();
	await reviews.getByRole('button', { name: /Review by Claude Code/ }).click();
	await expect(reviews.getByText('handle the empty query')).toBeVisible();
	await expect(tasks.getByRole('region', { name: 'Review by Claude Code' })).toHaveCount(0);

	// A review is asked for from its header's menu: nothing is started, the
	// request is written for the assistant, which asks for approval.
	const sent: string[] = [];
	page.on('request', (request) => {
		if (request.method() !== 'GET') sent.push(request.url());
	});
	await thread.getByRole('button', { name: 'More actions', exact: true }).click();
	await page.getByRole('menuitem', { name: 'Request review', exact: true }).click();
	const items = page.getByRole('menu').last().getByRole('menuitem');
	await expect(items).toHaveText([/OpenCode\s*Same agent$/, /Claude Code$/, /Codex$/]);
	await page.getByRole('menuitem', { name: 'Claude Code' }).click();
	await expect(page).not.toHaveURL(/agent=/);
	const composer = page.getByRole('textbox', { name: 'Message', exact: true });
	await expect(composer).toHaveValue('Review ENG-1 with Claude Code');
	await expect(composer).toBeFocused();
	expect(sent).toEqual([]);
});

test('a first load that fails is tried again, then leaves one quiet retry on the card', async ({ page }) => {
	const { state } = await fixture(page);
	// One blip: the path arrives by itself, with no event and no click.
	state.attemptFails = 1;
	await page.setViewportSize({ width: 1440, height: 900 });
	await page.goto('/test/assistant?conversation=chat-1');
	await showAgents(page);
	const rows = pathOf(page).getByRole('listitem');
	const retry = tasksRegion(page).getByRole('button', { name: 'Retry', exact: true });
	await expect(rows).toHaveCount(2, { timeout: 10_000 });
	await expect(retry).toHaveCount(0);
	expect(count(state.requests, 'GET task-1/runs')).toBe(2);

	// It keeps failing: the card says so with one control, not a sentence.
	state.attemptFails = 2;
	await page.reload();
	await showAgents(page);
	await expect(retry).toBeVisible({ timeout: 10_000 });
	// Even before its run can be loaded, Standard shows the current attempt.
	await expect(rows).toHaveCount(1);
	await expect(rows.getByRole('link')).toHaveAttribute('href', /#run-run-3$/);
	await expect(tasksRegion(page).getByRole('alert')).toHaveCount(0);
	await expect.poll(() => state.attemptFails).toBe(0);
	await retry.focus();
	await page.keyboard.press('Enter');
	await expect(rows).toHaveCount(2);
	await expect(retry).toHaveCount(0);
});

test('a chart that does not load leaves a task without a workflow its attempts', async ({ page }) => {
	const { state } = await fixture(page);
	state.task = baseTask({
		state: 'awaiting_review',
		reason: 'Ready for review',
		provider: 'codex',
		model: 'gpt-5',
		run_id: 'run-2',
		generation: 2
	});
	state.runs = [
		{
			id: 'run-2',
			provider_id: 'codex',
			status: 'succeeded',
			created_at: at(9),
			started_at: at(10),
			completed_at: at(13),
			changed_files: []
		},
		{
			id: 'run-1',
			provider_id: 'claude-code',
			status: 'failed',
			created_at: at(1),
			started_at: at(2),
			completed_at: at(5),
			changed_files: []
		}
	];
	state.workflowFails = 100;
	await page.setViewportSize({ width: 1440, height: 900 });
	await page.goto('/test/assistant?conversation=chat-1');
	await showAgents(page);
	await expect(pathOf(page).getByRole('link')).toHaveText([/^Claude Code/, /^Codex/]);
	await openPanel(page, 'Workflow');
	const panel = page.getByTestId('workflow-panel');
	await expect(panel.getByRole('alert')).toContainText("Could not load the task's workflow");
	// The attempts are their own load: they stay, with no retry of their own.
	await expect(panel.getByRole('list', { name: 'Path taken' }).getByRole('link')).toHaveText([
		/^Claude Code/,
		/^Codex/
	]);
	await expect(panel.getByRole('button', { name: 'Retry', exact: true })).toHaveCount(0);
	// Also when the chart is asked for with them, on the first load: the
	// panel the person left open comes back with the page.
	await page.reload();
	await expect(panel.getByRole('alert')).toContainText("Could not load the task's workflow");
	await expect(panel.getByRole('list', { name: 'Path taken' }).getByRole('link')).toHaveText([
		/^Claude Code/,
		/^Codex/
	]);
	await expect(panel.getByRole('button', { name: 'Retry', exact: true })).toHaveCount(0);
});
