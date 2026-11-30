import { expect, test, type Locator, type Page, type WebSocketRoute } from '@playwright/test';
import { openPanel } from './side-panel';

// A task's run chart runs left to right, pans, zooms, fits, centres the step
// the run is at and expands full-screen, with a minimap where there is room
// for one. Graph workflows were removed, and the graph editor with them; the
// chart is the one pipelines and the built-in Standard flow are drawn on.
// These runs are drawn from a graph of steps (as the Standard flow is), which
// exercises the routed transitions a pipeline's chart never has.

const time = '2026-11-01T00:00:00Z';
const sizes = [
	{ name: 'desktop', width: 1440, height: 900 },
	{ name: 'phone', width: 390, height: 844 }
];

type Node = Record<string, unknown> & { id: string; type: string; position: { x: number; y: number } };
type Edge = { id: string; source: string; target: string; condition: string };
type Graph = { nodes: Node[]; edges: Edge[]; budget: Record<string, unknown> };

// Where the server places a built-in graph's nodes (workflowAt in
// BE/internal/domain/workflow.go): a column per step, lane 1 under the path.
const at = (column: number, lane = 0, inset = false) => ({
	x: (column > 0 ? 316 + (column - 1) * 380 : 0) + (inset ? 32 : 0),
	y: lane * 120
});
const edges = (list: string[][]): Edge[] =>
	list.map(([source, target, condition]) => ({ id: `${source}-${target}-${condition}`, source, target, condition }));

const standard: Graph = {
	nodes: [
		{ id: 'start', type: 'start', label: 'Start', position: at(0) },
		{ id: 'implement', type: 'agent', label: 'Implement', position: at(1) },
		{ id: 'publish', type: 'publish', label: 'Publish pull request', position: at(2) },
		{ id: 'review', type: 'approval', label: 'Human review', position: at(3) },
		{ id: 'done', type: 'end', label: 'Done', outcome: 'done', position: at(4) },
		{ id: 'failed', type: 'end', label: 'Failed', outcome: 'failed', position: at(2, 1, true) }
	],
	edges: edges([
		['start','implement','else'], ['implement','publish','agent_finished'], ['implement','failed','agent_failed'],
		['publish','review','published'], ['review','done','approval_approved'], ['review','implement','approval_denied']
	]),
	budget: {}
};

type Box = { x: number; y: number; width: number; height: number };
const touching = (a: Box, b: Box) =>
	a.x < b.x + b.width && b.x < a.x + a.width && a.y < b.y + b.height && b.y < a.y + a.height;

async function boxes(scope: Locator, graph: Graph) {
	const found = new Map<string, Box>();
	for (const node of graph.nodes) {
		const card = scope.getByTestId(`workflow-node-${node.id}`);
		await expect(card).toBeAttached();
		found.set(node.id, (await card.boundingBox())!);
	}
	return found;
}

// The chart as a person reads it: every transition but a loop back runs to the
// right, steps on the path share one line, and no card or label covers another.
async function expectLeftToRight(scope: Locator, graph: Graph, loops: string[][]) {
	await expect(async () => {
		const at = await boxes(scope, graph);
		const isLoop = (edge: Edge) => loops.some(([source, target]) => source === edge.source && target === edge.target);
		for (const edge of graph.edges) {
			if (edge.source === edge.target) continue;
			const from = at.get(edge.source)!,
				to = at.get(edge.target)!;
			if (isLoop(edge)) expect(to.x, `${edge.id} loops back`).toBeLessThan(from.x);
			else expect(to.x, `${edge.id} runs right`).toBeGreaterThan(from.x + from.width);
		}
		const path = graph.nodes.filter((n) => n.outcome !== 'failed').map((n) => at.get(n.id)!);
		for (const box of path) expect(Math.abs(box.y - path[0].y)).toBeLessThan(2);
		const cards = [...at.entries()];
		for (const [i, [a, boxA]] of cards.entries())
			for (const [b, boxB] of cards.slice(i + 1)) expect(touching(boxA, boxB), `${a} overlaps ${b}`).toBe(false);
		// No transition runs through a card other than the two it joins.
		const drawn = await scope.evaluate((root, list) => {
			const cards = [...root.querySelectorAll<HTMLElement>('[data-testid^="workflow-node-"]')].map((el) => ({
				id: el.dataset.testid!.slice('workflow-node-'.length),
				box: el.getBoundingClientRect()
			}));
			const through = new Set<string>();
			let checked = 0;
			for (const group of root.querySelectorAll<SVGGElement>('.svelte-flow__edge')) {
				const edge = list.find((e) => e.id === group.dataset.id);
				const path = group.querySelector<SVGPathElement>('.svelte-flow__edge-path');
				const matrix = path?.getScreenCTM();
				if (!edge || !path || !matrix) continue;
				checked++;
				for (let along = 0; along <= path.getTotalLength(); along += 3) {
					const point = path.getPointAtLength(along).matrixTransform(matrix);
					for (const card of cards)
						if (
							card.id !== edge.source &&
							card.id !== edge.target &&
							point.x > card.box.left &&
							point.x < card.box.right &&
							point.y > card.box.top &&
							point.y < card.box.bottom
						)
							through.add(`${edge.id} through ${card.id}`);
				}
			}
			return { checked, through: [...through] };
		}, graph.edges);
		expect(drawn.checked).toBe(graph.edges.filter((e) => e.source !== e.target).length);
		expect(drawn.through).toEqual([]);
		const labels = await scope.locator('.svelte-flow__edge-label').all();
		expect(labels.length).toBeGreaterThan(0);
		const labelBoxes: Array<{ text: string; box: Box }> = [];
		for (const label of labels) labelBoxes.push({ text: await label.innerText(), box: (await label.boundingBox())! });
		for (const [i, a] of labelBoxes.entries()) {
			for (const [id, card] of cards) expect(touching(a.box, card), `"${a.text}" covers ${id}`).toBe(false);
			for (const b of labelBoxes.slice(i + 1))
				expect(touching(a.box, b.box), `"${a.text}" covers "${b.text}"`).toBe(false);
		}
	}).toPass({ timeout: 10_000 });
}

for (const size of sizes) {
	test.describe(`${size.name} width`, () => {
		test.use({ viewport: { width: size.width, height: size.height } });
		test("a task's workflow runs left to right and pans when it does not fit", async ({ page }) => {
			const { chart } = await openTaskChart(page);

			await expectLeftToRight(chart, standard, [['review', 'implement']]);

			// It opens on the step the task is at, and the page itself never scrolls sideways.
			await expect(chart.getByTestId('workflow-node-review')).toHaveAttribute('data-current', 'true');
			await expect.poll(() => inView(chart, 'review')).toBe(true);
			expect(await inView(chart, 'start')).toBe(false);
			expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
			// The side panel's short chart draws no minimap: it would cover it.
			await expect(chart.locator('.svelte-flow__minimap')).toHaveCount(0);

			// It is reached with the keyboard, and its arrow keys pan it.
			await expect(chart).toHaveRole('group');
			await expect(chart).toHaveAccessibleName('Workflow');
			await chart.focus();
			await expect(chart).toBeFocused();
			const from = await settled(chart, 'review');
			await page.keyboard.press('ArrowLeft');
			await expect.poll(() => left(chart, 'review')).toBeGreaterThan(from + 40);

			// Dragging pans it too, as far as the first step.
			await expect(async () => {
				await drag(page, chart, 1);
				expect(await inView(chart, 'start')).toBe(true);
			}).toPass();

			// F fits the whole graph back in.
			await chart.focus();
			await page.keyboard.press('f');
			await expect.poll(async () => (await inView(chart, 'start')) && (await inView(chart, 'done'))).toBe(true);
			expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
		});

		test("a task's chart centres the step the run is at, on request and never against the viewer", async ({ page }) => {
			const { chart, advance } = await openTaskChart(page);
			const tools = chart.getByRole('toolbar', { name: 'Chart tools' });
			await expect(tools).toBeVisible();
			for (const name of ['Zoom out', 'Zoom in', 'Fit to view', 'Centre on current step', 'Expand chart'])
				await expect(tools.getByRole('button', { name, exact: true })).toBeVisible();
			const centre = tools.getByRole('button', { name: 'Centre on current step', exact: true });

			// It opens centred on the current step, so there is nothing to centre.
			await expect.poll(() => offCentre(chart, 'review')).toBeLessThanOrEqual(8);
			await expect(centre).toBeDisabled();

			// Zooming out and back in from the toolbar keeps the step centred.
			const wide = (await chart.getByTestId('workflow-node-review').boundingBox())!.width;
			await tools.getByRole('button', { name: 'Zoom out', exact: true }).click();
			// Zoom in scales from wherever the view is, so it waits for zoom out to
			// finish. The animation ends exactly on the new zoom; a pixel short of it
			// is still moving (and leaves zoom in more than a pixel off).
			await expect
				.poll(async () => Math.abs((await chart.getByTestId('workflow-node-review').boundingBox())!.width - wide / 1.2))
				.toBeLessThanOrEqual(0.1);
			await tools.getByRole('button', { name: 'Zoom in', exact: true }).click();
			await expect
				.poll(async () => Math.abs((await chart.getByTestId('workflow-node-review').boundingBox())!.width - wide))
				.toBeLessThanOrEqual(1);
			await expect.poll(() => offCentre(chart, 'review')).toBeLessThanOrEqual(8);

			// Fit shows the whole graph; the step is then off-centre and Centre brings it back.
			await tools.getByRole('button', { name: 'Fit to view', exact: true }).click();
			await expect(centre).toBeEnabled();
			await expect.poll(async () => (await inView(chart, 'start')) && (await inView(chart, 'done'))).toBe(true);
			await centre.click();
			await expect.poll(() => offCentre(chart, 'review')).toBeLessThanOrEqual(8);
			await expect(centre).toBeDisabled();

			// Its keyboard shortcut: C centres again after the viewer panned away.
			await expect(chart).toHaveAttribute('aria-keyshortcuts', /\bC\b/);
			await drag(page, chart, 1);
			await expect(centre).toBeEnabled();
			await chart.focus();
			await page.keyboard.press('c');
			await expect.poll(() => offCentre(chart, 'review')).toBeLessThanOrEqual(8);
			await expect(centre).toBeDisabled();

			// Once the viewer has moved it, a resize does not snap it back.
			await drag(page, chart, -1);
			await expect(centre).toBeEnabled();
			const moved = await settled(chart, 'review');
			await page.setViewportSize({ width: size.width - 20, height: size.height });
			await page.setViewportSize({ width: size.width, height: size.height });
			// Nothing should move: give a re-centre time to happen before checking it did not.
			await page.waitForTimeout(500);
			expect(Math.abs((await left(chart, 'review')) - moved)).toBeLessThanOrEqual(2);
			await expect(centre).toBeEnabled();

			// The next step does take the view there.
			await advance();
			await expect(chart.getByTestId('workflow-node-implement')).toHaveAttribute('data-current', 'true');
			await expect.poll(() => offCentre(chart, 'implement')).toBeLessThanOrEqual(8);
			await expect(centre).toBeDisabled();
		});

		test("a task's chart expands full-screen with its tools and closes back to Expand", async ({ page }) => {
			const { chart } = await openTaskChart(page);
			const expand = chart
				.getByRole('toolbar', { name: 'Chart tools' })
				.getByRole('button', { name: 'Expand chart', exact: true });
			await expand.click();

			const dialog = page.getByRole('dialog', { name: 'Standard workflow' });
			await expect(dialog).toBeVisible();
			const big = dialog.getByTestId('task-workflow-chart-expanded');
			await expect(big).toHaveRole('group');
			await expect(big).toHaveAccessibleName('Workflow');
			// It zooms in as it opens: measure it once it has.
			await animationsEnd(dialog);
			const dialogBox = (await dialog.boundingBox())!;
			expect(dialogBox.width).toBeGreaterThanOrEqual(size.width - 1);
			expect(dialogBox.height).toBeGreaterThanOrEqual(size.height - 1);

			// The same chart and tools, opened on the current step.
			const tools = big.getByRole('toolbar', { name: 'Chart tools' });
			const centre = tools.getByRole('button', { name: 'Centre on current step', exact: true });
			await expect(big.getByTestId('workflow-node-review')).toHaveAttribute('data-current', 'true');
			await expect.poll(() => offCentre(big, 'review')).toBeLessThanOrEqual(8);
			await expect(centre).toBeDisabled();
			await expect(tools.getByRole('button', { name: 'Expand chart' })).toHaveCount(0);
			// A minimap where there is room for one.
			const minimap = big.getByRole('img', { name: 'Workflow minimap' });
			if (size.name === 'phone') await expect(minimap).toBeHidden();
			else await expect(minimap).toBeVisible();

			await tools.getByRole('button', { name: 'Fit to view', exact: true }).click();
			await expect.poll(async () => (await inView(big, 'start')) && (await inView(big, 'done'))).toBe(true);
			await expect(centre).toBeEnabled();
			await centre.click();
			await expect.poll(() => offCentre(big, 'review')).toBeLessThanOrEqual(8);

			// Esc closes it and focus goes back to Expand.
			await page.keyboard.press('Escape');
			await expect(dialog).toBeHidden();
			await expect(expand).toBeFocused();
		});
	});
}

// Opens the issue conversation's agent panel on the task's running chart.
async function openTaskChart(page: Page) {
	const { advance } = await mockTask(page);
	await page.goto('/test/assistant?conversation=chat-1');
	await expect(page.getByTestId('panel-toggle')).toBeVisible();
	const view = page.getByTestId('task-workflow');
	if (!(await view.isVisible())) await openPanel(page, 'Workflow');
	await expect(view).toBeVisible();
	const chart = view.getByTestId('task-workflow-chart');
	await expect(chart.getByTestId('workflow-node-review')).toBeVisible();
	return { view, chart, advance };
}

const nodeBox = async (chart: Locator, id: string) => (await chart.getByTestId(`workflow-node-${id}`).boundingBox())!;
const left = async (chart: Locator, id: string) => (await nodeBox(chart, id)).x - (await chart.boundingBox())!.x;

// Where the step is once the view has stopped moving: two reads 100 ms apart agree.
async function settled(chart: Locator, id: string) {
	let last = Number.NaN;
	await expect
		.poll(
			async () => {
				const now = await left(chart, id);
				const still = Math.abs(now - last) < 0.5;
				last = now;
				return still;
			},
			{ intervals: [100] }
		)
		.toBe(true);
	return last;
}

// Waits for the element's own CSS animations (a dialog zooming in as it
// opens) to end, so that it is measured where it comes to rest.
async function animationsEnd(element: Locator) {
	await element.evaluate((el) => Promise.allSettled(el.getAnimations().map((animation) => animation.finished)));
}

// Whether the step is wholly inside the chart.
async function inView(chart: Locator, id: string) {
	const frame = (await chart.getByRole('region').boundingBox())!;
	const box = await nodeBox(chart, id);
	return (
		box.x >= frame.x &&
		box.x + box.width <= frame.x + frame.width &&
		box.y >= frame.y &&
		box.y + box.height <= frame.y + frame.height
	);
}

// How far the step's centre is from the chart's.
async function offCentre(chart: Locator, id: string) {
	const frame = (await chart.getByRole('region').boundingBox())!;
	const box = await nodeBox(chart, id);
	return Math.hypot(
		box.x + box.width / 2 - (frame.x + frame.width / 2),
		box.y + box.height / 2 - (frame.y + frame.height / 2)
	);
}

// Drags half a viewport so repeated gestures cannot skip past a visible step (1: to the
// right, showing what is left of the view; -1: to the left).
async function drag(page: Page, chart: Locator, direction: 1 | -1) {
	const frame = (await chart.getByRole('region').boundingBox())!;
	const y = frame.y + frame.height - 12;
	const [from, to] = [frame.x + frame.width / 4, frame.x + frame.width * 3 / 4];
	await page.mouse.move(direction === 1 ? from : to, y);
	await page.mouse.down();
	await page.mouse.move(direction === 1 ? to : from, y, { steps: 8 });
	await page.mouse.up();
}

// An issue conversation whose coding task follows a workflow. advance()
// updates the run as the server would announce it.
async function mockTask(page: Page) {
	const sockets: WebSocketRoute[] = [];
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
	const task = {
		id: 'task-1',
		workspace_id: 'workspace-1',
		conversation_id: 'chat-1',
		creator_id: 'user-1',
		issue_id: 'issue-1',
		team_id: 'team-1',
		request_id: 'request-1',
		provider: 'codex',
		model: '',
		thinking: '',
		prompt: 'Implement and test issue search',
		state: 'awaiting_review',
		reason: 'Ready for review',
		generation: 1,
		failure_count: 0,
		checkout_id: 'checkout-1',
		run_id: 'run-1',
		created_at: time,
		updated_at: time
	};
	await page.routeWebSocket('**/api/workspaces/test/ws', () => {});
	await page.routeWebSocket('**/conversations/chat-1/stream*', (socket) => void sockets.push(socket));
	await page.route('https://raw.githubusercontent.com/**', (route) => route.fulfill({ json: [] }));
	await page.route('**/api/**', async (route) => {
		const path = new URL(route.request().url()).pathname;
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
			return route.fulfill({
				json: {
					providers: [{ id: 'codex', display_name: 'Codex', supported_modes: ['autonomous'], custom: false }],
					model_servers: []
				}
			});
		if (path.endsWith('/tasks')) return route.fulfill({ json: { tasks: [task] } });
		if (path.endsWith('/conversations/chat-1'))
			return route.fulfill({
				json: {
					conversation,
					issue: { id: 'issue-1', identifier: 'ENG-1', title: 'Implement search', status: 'todo', description: '' },
					messages: [],
					agent_messages: [],
					cursor: 0,
					has_more: false
				}
			});
		if (path.endsWith('/agent-tasks/task-1/workflow'))
			return route.fulfill({
				json: {
					workflow_id: 'standard',
					name: 'Standard',
					version: 1,
					builtin: true,
					graph: standard,
					node: task.state === 'awaiting_review' ? 'review' : 'implement',
					status: task.state,
					visits: {},
					iterations: 1,
					sequence: 0,
					steps: [],
					profiles: [],
					can_decide: false,
					task_state: task.state,
					task_reason: task.reason,
					task_generation: 1
				}
			});
		if (path.includes('/agent-tasks/task-1')) {
			if (path.endsWith('/history')) return route.fulfill({ json: { transitions: [] } });
			if (path.endsWith('/runs')) return route.fulfill({ json: { runs: [] } });
			if (path.endsWith('/live-messages')) return route.fulfill({ json: { messages: [] } });
			if (path.endsWith('/sessions')) return route.fulfill({ json: { sessions: [] } });
			if (path.endsWith('/logs')) return route.fulfill({ json: { logs: [] } });
			if (path.endsWith('/publication')) return route.fulfill({ json: { step: null } });
			if (path.endsWith('/signals')) return route.fulfill({ json: [] });
			return route.fulfill({ json: task });
		}
		if (path === '/api/workspaces/test/agent-messages') return route.fulfill({ json: { messages: [] } });
		return route.fulfill({ json: [] });
	});
	let cursor = 0;
	return {
		// Waits for the conversation's stream to have connected before announcing.
		async advance() {
			await expect.poll(() => sockets.length).toBeGreaterThan(0);
			task.state = 'running';
			task.updated_at = '2026-11-01T00:05:00Z';
			const event = { id: `event-${++cursor}`, conversation_id: 'chat-1', cursor, type: 'task.state_changed', payload: task };
			sockets.at(-1)!.send(JSON.stringify(event));
		}
	};
}
