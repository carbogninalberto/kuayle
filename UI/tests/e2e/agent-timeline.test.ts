import { test, expect, type Locator, type Page, type WebSocketRoute } from '@playwright/test';

// The Standard task's attempts and requested reviews share the agent timeline.
const time = '2026-10-26T10:00:00Z';
const at = (minute: number, second = 0) =>
	`2026-10-26T10:${String(minute).padStart(2, '0')}:${String(second).padStart(2, '0')}Z`;

const text = (value: string) => ({ type: 'assistant', message: { content: [{ type: 'text', text: value }] } });
const bash = (id: string, command: string, description: string) => ({
	type: 'assistant',
	message: { content: [{ type: 'tool_use', id, name: 'Bash', input: { command, description } }] }
});
const result = (id: string, content: string) => ({
	type: 'user',
	message: { content: [{ tool_use_id: id, type: 'tool_result', content, is_error: false }] }
});
const lines = (run: string, minute: number, values: any[]) =>
	values.map((value, i) => ({
		id: i + 1,
		agent_run_id: run,
		stream: 'stdout',
		sequence: i + 1,
		content: JSON.stringify(value) + '\n',
		truncated: false,
		created_at: at(minute, i)
	}));

const prompt = ['Add search to the issue list.', 'Keep the old route working.', 'Cover it with tests.', 'Write the docs.', 'LAST-LINE-OF-THE-REQUEST'].join(
	'\n'
);
const baseTask = (over: any = {}) => ({
	id: 'task-1',
	workspace_id: 'workspace-1',
	conversation_id: 'chat-1',
	creator_id: 'user-1',
	issue_id: 'issue-1',
	team_id: 'team-1',
	prompt,
	provider: 'opencode',
	model: 'kimi-k2',
	thinking: '',
	state: 'running',
	reason: 'Native coding harness started',
	generation: 3,
	failure_count: 0,
	machine_id: 'machine-1',
	checkout_id: 'checkout-1',
	run_id: 'run-impl-2',
	created_at: time,
	updated_at: at(18),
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
		task: baseTask() as any,
		// Tasks the conversation does not list but serves by id (a step's review).
		tasks: {} as Record<string, any>,
		workflow: { graph: { nodes: [], edges: [], budget: {} }, steps: [], runs: [] } as any,
		workflowRequests: 0,
		cancels: 0,
		cancelRefused: false,
		// Every agent-task request, as "<task>/<rest>?<query>".
		requests: [] as string[],
		// Runs whose records do not exist (yet, or any more).
		missing: [] as string[],
		// A task without a workflow lists its attempts, with the task's usage.
		runs: [] as any[],
		usage: {} as any,
		logs: {} as Record<string, any[]>,
		sessions: [] as any[],
		sockets: [] as WebSocketRoute[],
		events: [] as any[]
	};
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
		if (path.endsWith('/task-options')) return route.fulfill({ json: { providers: [], model_servers: [] } });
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
			const task = id === state.task.id ? state.task : state.tasks[id];
			if (!task) return route.fulfill({ status: 404, json: { error: { code: 'NOT_FOUND' } } });
			state.requests.push(`${id}${rest}${url.search}`);
			if (rest === '/workflow') {
				state.workflowRequests++;
				// Summaries of runs the reader already has are not sent again.
				const since = url.searchParams.get('summaries_since');
				const runs = state.workflow.runs.map((item: any) =>
					since && item.completed_at && Date.parse(item.completed_at) <= Date.parse(since)
						? { ...item, summary: undefined }
						: item
				);
				return route.fulfill({ json: { ...state.workflow, runs } });
			}
			if (rest === '/cancel' && route.request().method() === 'POST') {
				state.cancels++;
				if (state.cancelRefused)
					return route.fulfill({ status: 409, json: { error: { code: 'TASK_CONFLICT', message: 'This request conflicts with the current task' } } });
				state.task = { ...state.task, state: 'cancelling', reason: 'Stopping native execution' };
				return route.fulfill({ status: 204 });
			}
			if (rest === '/runs')
				return route.fulfill({ json: { runs: id === state.task.id ? state.runs : [], usage: id === state.task.id ? state.usage : {} } });
			const logs = rest.match(/^\/runs\/([^/]+)\/logs$/);
			if (logs) {
				if (state.missing.includes(logs[1]))
					return route.fulfill({ status: 404, json: { error: { code: 'NOT_FOUND' } } });
				const all = (state.logs[logs[1]] ?? []).filter((log) => log.id > Number(url.searchParams.get('after') ?? 0));
				return route.fulfill({ json: { logs: all } });
			}
			if (rest.endsWith('/checks')) return route.fulfill({ json: [] });
			if (rest === '/live-messages') return route.fulfill({ json: { messages: [] } });
			if (rest === '/history') return route.fulfill({ json: { transitions: [] } });
			if (rest === '/room') return route.fulfill({ json: { messages: [] } });
			if (rest === '/sessions') return route.fulfill({ json: { sessions: state.sessions } });
			if (rest === '/publication') return route.fulfill({ json: { step: null } });
			if (rest === '/signals') return route.fulfill({ json: [] });
			return route.fulfill({ json: task });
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

function attemptFixture(state: Awaited<ReturnType<typeof fixture>>['state']) {
	state.runs = [
		{ id: 'run-plan', provider_id: 'claude-code', model: 'claude-opus-5-5', status: 'succeeded', created_at: at(0), completed_at: at(4) },
		{ id: 'run-impl-1', provider_id: 'opencode', model: 'kimi-k2', status: 'succeeded', created_at: at(4), completed_at: at(12) },
		{ id: 'run-impl-2', provider_id: 'opencode', model: 'kimi-k2', status: 'running', created_at: at(18) }
	];
	state.logs = {
		'run-plan': lines('run-plan', 1, [
			text('Reading the list first.'),
			bash('p1', 'rg -n list src', 'Find the list'),
			result('p1', 'src/List.svelte'),
			text('Add a **search** box, then:\n\n1. the endpoint\n2. the tests')
		]),
		'run-impl-1': lines('run-impl-1', 5, [
			text('Starting with the endpoint.'),
			bash('i1', 'npm test', 'Run the unit tests'),
			result('i1', '12 passing'),
			text('Search is **added** and covered.')
		]),
		'run-impl-2': lines('run-impl-2', 19, [text('Renaming the parameter.')])
	};
}

const runButton = (page: Page, id: string) => page.locator(`#run-${id}`).getByRole('button').first();

test('requested reviews join the path in order and open with the keyboard', async ({ page }, testInfo) => {
	const { state } = await fixture(page);
	attemptFixture(state);
	const reviewSession = (id: string, taskId: string, created_at: string, provider: string) => ({
		id, task_id: taskId, purpose: 'review', state: 'completed', provider, created_at,
		review: { commit_sha: '0123456789', pull_request_number: 12, findings: '**Check the query.**', verdict: 'comment' }
	});
	state.sessions = [
		reviewSession('later', 'review-later', at(20), 'opencode'),
		reviewSession('second', 'review-1', at(14), 'codex'),
		reviewSession('earlier', 'review-earlier', at(9), 'claude-code')
	];
	await page.goto('/test/assistant?conversation=chat-1&agent=task-1');
	const path = page.getByRole('region', { name: 'Agent thread of ENG-1' }).getByRole('list', { name: 'Path taken' });
	const rows = path.getByRole('listitem');
	await expect(rows).toHaveCount(6);
	await expect(rows.nth(2)).toContainText('Review by Claude Code');
	await expect(rows.nth(3)).toContainText('Review by Codex');
	await expect(rows.last()).toContainText('Review by OpenCode');
	const review = path.getByRole('button', { name: /Review by Claude Code/ });
	await expect(review).toHaveAttribute('aria-expanded', 'false');
	await expect(rows.nth(2).getByText('Check the query.')).toHaveCount(0);
	await review.press('Enter');
	await expect(review).toHaveAttribute('aria-expanded', 'true');
	await expect(rows.nth(2).locator('strong')).toHaveText('Check the query.');
	await review.press('Space');
	await expect(review).toHaveAttribute('aria-expanded', 'false');
	await rows.nth(3).getByRole('button').first().click();
	await expect(rows.nth(3).locator('strong')).toHaveText('Check the query.');
	await expect(rows.nth(3).getByText('Commit 0123456 of pull request #12')).toBeVisible();
	// Opened, its findings show once.
	await expect(rows.nth(3).locator('strong').filter({ hasText: 'Check the query.' })).toHaveCount(1);
	await page.screenshot({ path: testInfo.outputPath('agent-review-timeline.png') });
});

test('attempts open with the keyboard and the current attempt streams', async ({
	page
}, testInfo) => {
	const { state, emit } = await fixture(page);
	attemptFixture(state);
	await page.setViewportSize({ width: 1280, height: 900 });
	await page.goto('/test/assistant?conversation=chat-1&agent=task-1');
	const thread = page.getByRole('region', { name: 'Agent thread of ENG-1' });
	const timeline = thread.getByRole('list', { name: 'Path taken' });
	await expect(timeline.getByRole('listitem')).toHaveCount(3);
	const plan = runButton(page, 'run-plan');
	await expect(plan).not.toContainText('claude-opus-5-5');
	await expect(plan).toContainText('4m 0s');
	await expect(plan.getByRole('img', { name: 'Done' })).toBeVisible();
	await expect(plan).toHaveAttribute('aria-expanded', 'false');
	// Which harness ran and when it started are not on the line: a screen
	// reader hears them, and focus or hover shows them.
	await expect(plan).toHaveAccessibleName(/Claude Code/);
	await expect(plan).toHaveAccessibleName(/2026/);
	const tooltip = page.locator('[data-slot="tooltip-content"]').filter({ hasText: 'Claude Code' });
	await expect(tooltip).toHaveCount(0);
	await runButton(page, 'run-impl-1').focus();
	await page.keyboard.press('Shift+Tab');
	await expect(plan).toBeFocused();
	await expect(tooltip).toContainText('2026');
	await expect(plan).toHaveAttribute('aria-describedby', /.+/);
	await plan.blur();
	const running = page.locator('#run-run-impl-2');
	await expect(runButton(page, 'run-impl-2')).toHaveAttribute('aria-expanded', 'true');
	await expect(runButton(page, 'run-impl-2').getByRole('img', { name: 'Running' })).toBeVisible();
	await expect(runButton(page, 'run-impl-2')).toHaveAccessibleName(/OpenCode/);
	await expect(running.getByText('Renaming the parameter.')).toBeVisible();
	await expect(thread.getByText('Search is added and covered.')).toHaveCount(0);
	state.logs['run-impl-2'] = [
		...state.logs['run-impl-2'],
		...lines('run-impl-2', 20, [text('placeholder'), text('Tests pass now.')]).slice(1)
	];
	emit('task.activity', {
		task_id: 'task-1',
		run_id: 'run-impl-2',
		log_id: 2,
		stream: 'stdout',
		truncated: false,
		events: []
	});
	await expect(running.getByText('Tests pass now.')).toBeVisible();

	// A finished step opens with the keyboard: its result first, as Markdown,
	// the trace that led to it below.
	const implement = runButton(page, 'run-impl-1');
	await implement.focus();
	await page.keyboard.press('Enter');
	await expect(implement).toHaveAttribute('aria-expanded', 'true');
	const first = page.locator('#run-run-impl-1');
	const messages = first.getByRole('article', { name: 'Agent' });
	await expect(messages).toHaveCount(2);
	await expect(messages.first().locator('strong')).toHaveText('added');
	await expect(messages.last()).toContainText('Starting with the endpoint.');
	const chip = first.getByRole('button', { name: /Run the unit tests/ });
	await chip.click();
	await expect(first.getByText('12 passing')).toBeVisible();
	// It closes again; the running step stayed open.
	await implement.focus();
	await page.keyboard.press('Space');
	await expect(implement).toHaveAttribute('aria-expanded', 'false');
	await expect(runButton(page, 'run-impl-2')).toHaveAttribute('aria-expanded', 'true');

	await plan.click();
	const firstAttempt = page.locator('#run-run-plan');
	await expect(firstAttempt.getByTestId('step-details')).toContainText('Claude Code · claude-opus-5-5');
	await expect(firstAttempt.getByRole('button', { name: /Find the list/ })).toBeVisible();

	// The whole request is one click away.
	const header = thread.getByTestId('agent-thread-header');
	const request = thread.getByText(/LAST-LINE-OF-THE-REQUEST/);
	const expand = thread.getByRole('button', { name: 'Expand' });
	await expect(expand).toHaveAttribute('aria-expanded', 'false');
	await expect(request).toBeHidden();
	const headerHeight = (await header.boundingBox())!.height;
	await expand.click();
	await expect(thread.getByRole('button', { name: 'Show less' })).toHaveAttribute('aria-expanded', 'true');
	await expect(request).toBeVisible();
	expect((await header.boundingBox())!.height).toBe(headerHeight);
	await page.screenshot({ path: testInfo.outputPath('timeline-desktop.png'), fullPage: true });

});

test('a linked attempt opens beside the current one and keeps its place after an update', async ({ page }) => {
	const { state, emit } = await fixture(page);
	attemptFixture(state);
	// A short window, so the timeline is taller than the view on any machine
	// and there is something to scroll.
	await page.setViewportSize({ width: 1280, height: 360 });
	await page.goto('/test/assistant?conversation=chat-1&agent=task-1#run-run-impl-1');
	// A link to a step opens that step beside the running one.
	await expect(runButton(page, 'run-impl-1')).toHaveAttribute('aria-expanded', 'true');
	await expect(runButton(page, 'run-impl-2')).toHaveAttribute('aria-expanded', 'true');
	await expect(page.locator('#run-run-impl-1').getByText('Search is added and covered.')).toBeVisible();
	// The reader opens another step and scrolls back up to read it.
	await runButton(page, 'run-plan').click();
	await expect(page.locator('#run-run-plan').getByText('Reading the list first.')).toBeVisible();
	const viewport = page.getByLabel('Messages', { exact: true });
	const scrollTop = () => viewport.evaluate((element) => element.scrollTop);
	// The scrollable transcript moves underneath the pinned header.
	await viewport.hover();
	await page.mouse.wheel(0, 160);
	await expect.poll(scrollTop).toBeGreaterThan(0);
	const header = page.getByTestId('agent-thread-header');
	const viewportTop = (await viewport.boundingBox())!.y;
	const headerTop = (await header.boundingBox())!.y;
	expect(Math.abs(headerTop - viewportTop)).toBeLessThanOrEqual(1);
	await expect(async () => {
		const top = await scrollTop();
		await page.mouse.wheel(0, -60);
		expect(await scrollTop()).toBeLessThan(top);
	}).toPass();
	const before = await scrollTop();

	state.runs[2] = { ...state.runs[2], status: 'succeeded', completed_at: at(25) };
	state.task = { ...state.task, state: 'publishing', updated_at: at(25) };
	emit('task.state_changed', state.task);
	await expect(runButton(page, 'run-impl-2').getByRole('img', { name: 'Done' })).toBeVisible();
	await expect(runButton(page, 'run-impl-2')).toHaveAttribute('aria-expanded', 'true');
	await expect(runButton(page, 'run-plan')).toHaveAttribute('aria-expanded', 'true');
	await expect(runButton(page, 'run-impl-1')).toHaveAttribute('aria-expanded', 'true');
	expect(Math.abs((await scrollTop()) - before)).toBeLessThanOrEqual(2);
	await expect(page.locator('#run-run-impl-2').getByRole('article', { name: 'Agent' })).toContainText('Renaming the parameter.');
});

test('a running task is stopped from the agent view in two clicks', async ({ page }) => {
	const { state, emit } = await fixture(page);
	attemptFixture(state);
	await page.goto('/test/assistant?conversation=chat-1&agent=task-1');
	const thread = page.getByRole('region', { name: 'Agent thread of ENG-1' });
	const stop = thread.getByRole('button', { name: 'Stop', exact: true });
	await expect(stop).toBeVisible();

	// Backing out of the confirmation stops nothing.
	await stop.click();
	const dialog = page.getByRole('alertdialog', { name: 'Stop ENG-1?' });
	await dialog.getByRole('button', { name: 'Cancel' }).click();
	await expect(dialog).toBeHidden();
	expect(state.cancels).toBe(0);

	await stop.click();
	await dialog.getByRole('button', { name: 'Stop', exact: true }).click();
	await expect(dialog).toBeHidden();
	await expect.poll(() => state.cancels).toBe(1);
	await expect(thread.getByRole('status').filter({ hasText: 'Cancelling' })).toBeVisible();
	await expect(thread.getByRole('button', { name: 'Stop', exact: true })).toHaveCount(0);

	// A cleanup that did not finish can be asked for again from here.
	await thread.getByRole('button', { name: 'Retry cancellation' }).click();
	await expect.poll(() => state.cancels).toBe(2);

	state.task = { ...state.task, state: 'cancelled', reason: 'Runtime cancellation confirmed' };
	emit('task.state_changed', state.task);
	await expect(thread.getByRole('status').filter({ hasText: 'Cancelled' })).toBeVisible();
	await expect(thread.getByRole('button', { name: 'Retry cancellation' })).toHaveCount(0);
	await expect(thread.getByRole('button', { name: 'Stop', exact: true })).toHaveCount(0);
});

test('a finished task and another person\'s task have no Stop', async ({ page }) => {
	const { state } = await fixture(page);
	attemptFixture(state);
	state.task = { ...state.task, state: 'completed', reason: 'Pull request #1 was merged on GitHub' };
	await page.goto('/test/assistant?conversation=chat-1&agent=task-1');
	const thread = page.getByRole('region', { name: 'Agent thread of ENG-1' });
	await expect(thread.getByRole('list', { name: 'Path taken' })).toBeVisible();
	await expect(thread.getByRole('button', { name: 'Stop', exact: true })).toHaveCount(0);

	// Someone else's running task: only its creator may stop it.
	state.task = { ...state.task, state: 'running', creator_id: 'user-2', reason: 'Native coding harness started' };
	await page.reload();
	await expect(page.getByRole('region', { name: 'Agent thread of ENG-1' }).getByRole('list', { name: 'Path taken' })).toBeVisible();
	await expect(page.getByRole('button', { name: 'Stop', exact: true })).toHaveCount(0);
});

test('a stop that is refused says so and leaves the task running', async ({ page }) => {
	const { state } = await fixture(page);
	attemptFixture(state);
	state.cancelRefused = true;
	await page.goto('/test/assistant?conversation=chat-1&agent=task-1');
	const thread = page.getByRole('region', { name: 'Agent thread of ENG-1' });
	await thread.getByRole('button', { name: 'Stop', exact: true }).click();
	await page.getByRole('alertdialog', { name: 'Stop ENG-1?' }).getByRole('button', { name: 'Stop', exact: true }).click();
	await expect(thread.getByRole('alert')).toContainText('This request conflicts with the current task');
	await expect(thread.getByRole('button', { name: 'Stop', exact: true })).toBeVisible();
});

test('a task without a workflow is one step per attempt', async ({ page }) => {
	const { state } = await fixture(page);
	state.task = baseTask({ state: 'awaiting_review', reason: 'Ready for review', provider: 'codex', model: 'gpt-5', run_id: 'run-2', generation: 2 });
	state.runs = [
		{ id: 'run-2', provider_id: 'codex', model: 'gpt-5', status: 'succeeded', created_at: at(9), started_at: at(10), completed_at: at(13),
			summary: 'Fixed the **build**.' },
		{ id: 'run-1', provider_id: 'claude-code', model: '', status: 'failed', created_at: at(1), started_at: at(2), completed_at: at(5) }
	];
	state.logs = {
		'run-1': lines('run-1', 2, [text('The build is broken.')]),
		'run-2': lines('run-2', 10, [bash('c1', 'npm test', 'Run the unit tests'), result('c1', 'ok'), text('Fixed the **build**.')])
	};
	await page.goto('/test/assistant?conversation=chat-1&agent=task-1');
	const thread = page.getByRole('region', { name: 'Agent thread of ENG-1' });
	await expect(page.getByRole('navigation', { name: 'Location' })).toContainText('ENG-1 · Iteration 2');
	const steps = thread.getByRole('list', { name: 'Path taken' }).getByRole('listitem');
	await expect(steps).toHaveCount(2);
	expect(state.workflowRequests).toBe(0);
	// Oldest first, named by the harness that ran; the last one is open.
	const [older, latest] = [steps.nth(0), steps.nth(1)];
	await expect(older.getByRole('region', { name: 'Claude Code' })).toBeVisible();
	await expect(older.getByRole('button').first()).toHaveAttribute('aria-expanded', 'false');
	await expect(older.getByRole('img', { name: 'Failed' })).toBeVisible();
	await expect(older.getByRole('button').first()).toContainText('3m 0s');
	await expect(latest.getByRole('region', { name: 'Codex' })).toBeVisible();
	await expect(latest.getByRole('button').first()).toHaveAttribute('aria-expanded', 'true');
	// Its line says what it ended with; the model is inside (KUA-286).
	await expect(latest.getByRole('button').first()).toContainText('Codex — Fixed the build.');
	await expect(latest.getByRole('button').first()).not.toContainText('gpt-5');
	await expect(latest.getByTestId('step-details')).toContainText('Codex · gpt-5');
	await expect(latest.getByRole('article', { name: 'Agent' }).locator('strong')).toHaveText('build');
	await expect(thread.getByText('The build is broken.')).toHaveCount(0);
	await older.getByRole('button').first().click();
	await expect(older.getByText('The build is broken.')).toBeVisible();
});

test('each attempt and the task say what the harness reported they spent', async ({ page }, testInfo) => {
	const { state } = await fixture(page);
	state.task = baseTask({ state: 'awaiting_review', reason: 'Ready for review', provider: 'codex', model: 'gpt-5', run_id: 'run-2', generation: 2 });
	state.runs = [
		{ id: 'run-2', provider_id: 'codex', model: 'gpt-5', status: 'succeeded', created_at: at(9), started_at: at(10), completed_at: at(13),
			input_tokens: 315, output_tokens: 122, cache_read_tokens: 24448 },
		{ id: 'run-1', provider_id: 'claude-code', model: '', status: 'failed', created_at: at(1), started_at: at(2), completed_at: at(5) }
	];
	state.usage = { input_tokens: 315, output_tokens: 122, cache_read_tokens: 24448, cost_usd: 0.4182 };
	state.logs = {
		'run-1': lines('run-1', 2, [text('The build is broken.')]),
		'run-2': lines('run-2', 10, [text('Fixed the **build**.')])
	};
	await page.goto('/test/assistant?conversation=chat-1&agent=task-1');
	const thread = page.getByRole('region', { name: 'Agent thread of ENG-1' });
	const steps = thread.getByRole('list', { name: 'Path taken' }).getByRole('listitem');
	await expect(steps).toHaveCount(2);
	await expect(steps.nth(1).getByTestId('usage-line')).toHaveText('Usage · 315 input · 122 output · 24.4K cache read');
	// The line says the tokens the attempt worked through: input and output.
	await expect(steps.nth(1).getByRole('button').first()).toContainText('437 tokens');
	await expect(steps.nth(0).getByRole('button').first()).not.toContainText('tokens');
	// An attempt whose harness reported nothing says nothing about it.
	await steps.nth(0).getByRole('button').first().click();
	await expect(steps.nth(0).getByText('The build is broken.')).toBeVisible();
	await expect(steps.nth(0).getByTestId('usage-line')).toHaveCount(0);
	// The task's sum is in its details, out of the way until they are opened.
	const details = thread.getByRole('region', { name: 'Execution details' });
	await expect(details.getByTestId('usage-line')).toHaveCount(0);
	await thread.getByRole('button', { name: 'Expand' }).click();
	await expect(details.getByTestId('usage-line')).toHaveText(
		'Usage, all iterations · 315 input · 122 output · 24.4K cache read · $0.42 estimated'
	);
	await page.screenshot({ path: testInfo.outputPath('usage-desktop.png'), fullPage: true });
});

test('the timeline fits a phone', async ({ page }, testInfo) => {
	const { state } = await fixture(page);
	attemptFixture(state);
	await page.setViewportSize({ width: 390, height: 844 });
	await page.goto('/test/assistant?conversation=chat-1&agent=task-1');
	const thread = page.getByRole('region', { name: 'Agent thread of ENG-1' });
	const header = thread.getByTestId('agent-thread-header');
	const controls = ['Expand', 'Stop', 'More actions'].map((name) => header.getByRole('button', { name, exact: true }));
	const boxes = await Promise.all(controls.map((control) => control.boundingBox()));
	expect(new Set(boxes.map((box) => box?.y)).size).toBe(1);
	expect((await header.boundingBox())!.height).toBeLessThanOrEqual(42);
	await expect(thread.getByRole('list', { name: 'Path taken' }).getByRole('listitem')).toHaveCount(3);
	await expect(page.locator('#run-run-impl-2').getByText('Renaming the parameter.')).toBeVisible();
	// The model leaves the line and shows inside the open step instead.
	await expect(runButton(page, 'run-impl-2').getByText('kimi-k2')).toBeHidden();
	await expect(page.locator('#run-run-impl-2').getByText('kimi-k2').last()).toBeVisible();
	await runButton(page, 'run-impl-1').click();
	await expect(page.locator('#run-run-impl-1').getByRole('article', { name: 'Agent' }).first()).toContainText('Search is added');
	for (const id of ['run-plan', 'run-impl-1', 'run-impl-2']) {
		const box = await runButton(page, id).boundingBox();
		expect(box!.x).toBeGreaterThanOrEqual(0);
		expect(box!.x + box!.width).toBeLessThanOrEqual(390);
		// The name stays readable beside the status and the time.
		await expect(runButton(page, id).locator('.font-medium')).toBeVisible();
	}
	for (const dark of [false, true]) {
		await page.evaluate((d) => {
			document.documentElement.classList.toggle('dark', d);
			document.documentElement.setAttribute('data-theme', d ? 'dark' : 'light');
		}, dark);
		expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBeTruthy();
		await page.screenshot({ path: testInfo.outputPath(`timeline-390-${dark ? 'dark' : 'light'}.png`), fullPage: true });
	}
	await page.setViewportSize({ width: 320, height: 740 });
	await expect(header.getByRole('button', { name: 'More actions' })).toBeInViewport();
	expect(await header.evaluate((element) => element.scrollWidth <= element.clientWidth)).toBe(true);
});

test.describe('agent controls on a touch screen', () => {
	test.use({ viewport: { width: 360, height: 800 }, hasTouch: true });

	test('Back, filters, refresh and Latest have usable targets in the compact timeline', async ({ page }, testInfo) => {
		const { state } = await fixture(page);
		attemptFixture(state);
		const attemptsRoute = '**/agent-tasks/task-1/runs';
		await page.route(attemptsRoute, (route) => route.fulfill({ status: 503, json: {} }));
		await page.goto('/test/assistant?conversation=chat-1&agent=task-1');

		const thread = page.getByRole('region', { name: 'Agent thread of ENG-1' });
		const header = thread.getByTestId('agent-thread-header');
		const back = header.getByRole('link', { name: 'Assistant' });
		async function expectTouchTarget(control: Locator) {
			await expect(control).toBeInViewport();
			await expect.poll(async () => {
				const box = (await control.boundingBox())!;
				return Math.min(box.width, box.height);
			}).toBeGreaterThanOrEqual(44);
			expect(await control.evaluate((el) => {
				const { left, top, right, bottom, width, height } = el.getBoundingClientRect();
				const edges = [
					[left + width / 2, top + 1], [left + width / 2, bottom - 1],
					[left + 1, top + height / 2], [right - 1, top + height / 2]
				];
				return edges.flatMap(([x, y]) => {
					const hit = document.elementFromPoint(x, y);
					return el.contains(hit) ? [] : [[x, y, hit?.getAttribute('aria-label') ?? hit?.tagName]];
				});
			})).toEqual([]);
		}

		const refresh = thread.getByRole('button', { name: 'Refresh tasks' });
		await expectTouchTarget(refresh);
		await page.unroute(attemptsRoute);
		await refresh.tap();
		// Open a transcript so Latest has a real scroll distance at this height.
		await runButton(page, 'run-impl-1').tap();
		await expect(page.locator('#run-run-impl-1').getByRole('article', { name: 'Agent' }).first()).toContainText('Search is added');
		await expectTouchTarget(back);
		for (const name of ['Expand', 'Stop', 'More actions']) {
			await expectTouchTarget(header.getByRole('button', { name, exact: true }));
		}
		expect((await header.boundingBox())!.height).toBeLessThanOrEqual(42);
		const expand = header.getByRole('button', { name: 'Expand', exact: true });
		await expect(expand).toHaveAccessibleDescription('Add search to the issue list.');
		await expand.tap();

		await page.getByLabel('Messages', { exact: true }).evaluate((el) => el.scrollTop = 0);
		const latest = page.getByRole('button', { name: 'Scroll to latest' });
		await expect(latest).toHaveAttribute('data-active', 'true');
		await expectTouchTarget(latest);
		await page.screenshot({ path: testInfo.outputPath('timeline-controls-360.png'), animations: 'disabled' });
		await latest.tap();
		await expect(latest).toHaveAttribute('data-active', 'false');

		await back.tap();
		await expect(thread).toBeHidden();
	});
});

const count = (requests: string[], pattern: RegExp) => requests.filter((request) => pattern.test(request)).length;

test('only the running step refetches while the agent streams', async ({ page }) => {
	const { state, emit } = await fixture(page);
	attemptFixture(state);
	await page.goto('/test/assistant?conversation=chat-1&agent=task-1');
	await runButton(page, 'run-plan').click();
	await runButton(page, 'run-impl-1').click();
	await expect(page.locator('#run-run-impl-1').getByText('Search is added and covered.')).toBeVisible();
	await expect(page.locator('#run-run-plan').getByText('Reading the list first.')).toBeVisible();
	await expect(page.locator('#run-run-impl-2').getByText('Renaming the parameter.')).toBeVisible();
	// Each finished run loads its logs and manual checks once.
	const finishedRequests = () => state.requests
		.filter((request) => /^task-1\/runs\/(run-plan|run-impl-1)\//.test(request))
		.map((request) => request.split('?')[0]).sort();
	const expectedFinished = ['run-impl-1', 'run-plan'].flatMap((run) =>
		['checks', 'logs'].map((resource) => `task-1/runs/${run}/${resource}`)
	);
	const running = /^task-1\/runs\/run-impl-2\/logs/;
	expect(finishedRequests()).toEqual(expectedFinished);
	const streamed = count(state.requests, running);
	for (const [id, value] of [
		[2, 'Still renaming.'],
		[3, 'Tests pass now.']
	] as const) {
		state.logs['run-impl-2'] = [
			...state.logs['run-impl-2'],
			{ ...lines('run-impl-2', 20, [text(value)])[0], id, sequence: id }
		];
		emit('task.activity', { task_id: 'task-1', run_id: 'run-impl-2', log_id: id, stream: 'stdout', truncated: false, events: [] });
		await expect(page.locator('#run-run-impl-2').getByText(value)).toBeVisible();
	}
	expect(count(state.requests, running)).toBeGreaterThan(streamed);
	expect(finishedRequests()).toEqual(expectedFinished);
});

test('a pipeline reloads on events and polls until settled, keeping completed summaries', async ({ page }) => {
	const { state, emit } = await fixture(page);
	state.task = baseTask({ pipeline: true, workflow_version_id: 'version-1', workflow_node: 'write', workflow_status: 'waiting' });
	state.workflow = {
		name: 'Team', version: 1, builtin: false, node: 'write', status: 'waiting',
		graph: {
			kind: 'pipeline', phases: [{ id: 'write', label: 'Write', owner: 'writer' }],
			roster: [{ role: 'writer', profile_id: 'writer', writer: true }], budget: {}
		},
		steps: [], profiles: [], visits: {}, iterations: 1,
		runs: [{ id: 'previous', task_id: 'task-1', role: 'writer', provider: 'opencode', status: 'succeeded',
			created_at: at(18), completed_at: at(25), summary: 'Renamed the parameter.' }]
	};
	await page.clock.install();
	await page.goto('/test/assistant?conversation=chat-1&agent=task-1');
	await expect.poll(() => state.workflowRequests).toBeGreaterThan(0);
	const reloads = () => state.requests.filter((request) => request === `task-1/workflow?summaries_since=${encodeURIComponent(at(25))}`).length;
	await page.clock.fastForward(60_000);
	expect(reloads()).toBe(0);
	state.workflow.status = 'running';
	emit('task.workflow_updated', { task_id: 'task-1', sequence: 2, node: 'write', status: 'running' });
	await expect.poll(reloads).toBe(1);
	await page.clock.fastForward(120_000);
	await expect.poll(reloads).toBe(2);
	state.workflow.status = 'done';
	emit('task.workflow_updated', { task_id: 'task-1', sequence: 3, node: 'write', status: 'done' });
	await expect.poll(reloads).toBe(3);
	await page.clock.fastForward(600_000);
	expect(reloads()).toBe(3);
});

test('a run that does not exist yet is waited for, not reported as missing', async ({ page }) => {
	const { state, emit } = await fixture(page);
	// Blocked right after a new attempt was set, before its run was recorded.
	state.task = baseTask({ state: 'blocked', reason: 'Waiting for a machine', provider: 'codex', model: 'gpt-5', run_id: 'run-9' });
	state.runs = [
		{ id: 'run-1', provider_id: 'codex', model: 'gpt-5', status: 'failed', created_at: at(1), started_at: at(2), completed_at: at(5) }
	];
	state.missing = ['run-9'];
	await page.goto('/test/assistant?conversation=chat-1&agent=task-1');
	const thread = page.getByRole('region', { name: 'Agent thread of ENG-1' });
	const steps = thread.getByRole('list', { name: 'Path taken' }).getByRole('listitem');
	await expect(steps).toHaveCount(2);
	await expect(steps.nth(1).getByRole('img', { name: 'Waiting' })).toBeVisible();
	await expect.poll(() => count(state.requests, /^task-1\/runs\/run-9\/logs/)).toBeGreaterThan(0);
	await expect(steps.nth(1).getByText('The agent has not written anything yet.')).toBeVisible();
	await expect(thread.getByRole('alert')).toHaveCount(0);
	// Records that are gone for a task that ended are still said to be gone.
	state.task = { ...state.task, state: 'failed', reason: 'Execution failed', updated_at: at(30) };
	emit('task.state_changed', state.task);
	await expect(thread.getByRole('alert')).toHaveText('This iteration’s records are no longer available.');
});
