import { expect, test, type Page } from '@playwright/test';

const workspaceId = '00000000-0000-0000-0000-000000000002';
const teamId = '00000000-0000-0000-0000-000000000010';
const workflowId = '00000000-0000-0000-0000-000000000030';
const labelId = '00000000-0000-0000-0000-000000000020';

async function mockAutomationsApi(page: Page, options: { pipelines?: boolean } = {}) {
	const state = {
		rules: [] as any[],
		created: [] as any[],
		patches: [] as any[],
		approvals: 0,
		replays: 0,
		history: [{
			id: 'failed-1', automation_id: 'rule-1', automation_name: 'Agent label', issue_identifier: 'ENG-8',
			issue_title: 'Retry import', issue_id: 'issue-8', status: 'failed', attempts: 3, replays: 0, can_replay: true,
			error: 'Temporary failure contacting the coding task service', workflow_name: 'Review loop', pinned_version: 3,
			created_at: '2026-11-19T08:30:00Z'
		}, {
			id: 'started-1', automation_id: 'rule-1', automation_name: 'Agent label', issue_identifier: 'ENG-9',
			issue_title: 'Import labels', issue_id: 'issue-9', status: 'started', attempts: 1, replays: 0,
			task_id: 'task-9', workflow_name: 'Review loop', task_version: 3, task_step: 'review', task_state: 'running',
			created_at: '2026-11-18T08:30:00Z'
		}],
		runs: [
			{
				id: 'run-1',
				automation_id: 'rule-0',
				automation_name: 'Nightly fixer',
				issue_id: 'issue-1',
				issue_identifier: 'ENG-7',
				issue_title: 'Flaky login test',
				status: 'pending_approval',
				created_at: '2026-10-27T10:00:00Z'
			}
		] as any[]
	};
	// Keep the live channel offline, as other suites do; an unstubbed upgrade reaches the preview proxy.
	await page.routeWebSocket('**/ws', () => {});
	await page.route('https://raw.githubusercontent.com/carbogninalberto/kuayle/main/UI/static/releases.json', (route) =>
		route.fulfill({ json: [] })
	);
	await page.route('**/api/**', async (route) => {
		const request = route.request();
		const path = new URL(request.url()).pathname;
		if (path === '/api/auth/me') {
			return route.fulfill({
				json: {
					id: '00000000-0000-0000-0000-000000000001',
					email: 'owner@example.com',
					name: 'Owner',
					display_name: 'Owner',
					avatar_url: null
				}
			});
		}
		if (path === '/api/preferences') {
			return route.fulfill({
				json: {
					font_size: 'default',
					pointer_cursors: true,
					theme_mode: 'dark',
					light_theme: 'light',
					dark_theme: 'dark',
					workflow_sort_mode: 'default',
					workflow_sort_order: ['backlog', 'unstarted', 'started', 'completed', 'cancelled'],
					team_workflow_sort_overrides: {},
					issues_group_by: 'status'
				}
			});
		}
		if (path === '/api/workspaces') {
			return route.fulfill({ json: [{ id: workspaceId, name: 'Test Workspace', slug: 'test' }] });
		}
		if (path === '/api/workspaces/test') {
			return route.fulfill({
				json: { id: workspaceId, name: 'Test Workspace', slug: 'test', current_user_role: 'owner' }
			});
		}
		if (path === '/api/notifications') {
			return route.fulfill({ json: { notifications: [], unread_count: 0 } });
		}
		if (path === '/api/workspaces/test/workflows')
			return route.fulfill({
				json: {
					workflows: [
						{ id: workflowId, name: 'Review loop', latest_version: 3, graph: { kind: 'pipeline', phases: [], roster: [] } },
						{ id: 'pipeline-1', name: 'Team', latest_version: 1, graph: { kind: 'pipeline', phases: [], roster: [] } }
					],
					pipelines_enabled: options.pipelines ?? true
				}
			});
		if (path === '/api/workspaces/test/teams')
			return route.fulfill({ json: [{ id: teamId, name: 'Engineering', key: 'ENG' }] });
		if (path === '/api/workspaces/test/labels')
			return route.fulfill({ json: [{ id: labelId, name: 'agent', color: '#000000' }] });
		if (path === `/api/workspaces/test/teams/${teamId}/statuses`) return route.fulfill({ json: [] });
		if (['projects', 'members', 'views'].some((part) => path === `/api/workspaces/test/${part}`)) {
			return route.fulfill({ json: [] });
		}
		if (path === '/api/workspaces/test/agent-automations' && request.method() === 'GET')
			return route.fulfill({ json: state.rules });
		if (path === '/api/workspaces/test/agent-automations' && request.method() === 'POST') {
			const input = request.postDataJSON();
			state.created.push(input);
			const rule = { id: 'rule-1', owner_id: 'u', enabled: true, created_at: '2026-10-27T10:00:00Z', next_run_at: '2026-11-23T08:30:00Z', pinned_version: 3, ...input };
			state.rules.push(rule);
			return route.fulfill({ status: 201, json: rule });
		}
		if (path === '/api/workspaces/test/agent-automations/rule-1' && request.method() === 'PATCH') {
			const input = request.postDataJSON();
			state.patches.push(input);
			return route.fulfill({ json: { ...state.rules[0], ...input } });
		}
		if (path === '/api/workspaces/test/agent-automation-runs/failed-1/replay') {
			state.replays++;
			Object.assign(state.history[0], { status: 'starting', can_replay: false, error: '', attempts: 0, replays: 1 });
			return route.fulfill({ json: state.history[0] });
		}
		if (path === '/api/workspaces/test/agent-automation-runs' && new URL(request.url()).searchParams.get('automation_id') === 'rule-1')
			return route.fulfill({ json: state.history });
		if (path === '/api/workspaces/test/agent-automation-runs') return route.fulfill({ json: state.runs });
		if (path === '/api/workspaces/test/agent-automation-runs/run-1/approve') {
			state.approvals++;
			return route.fulfill({ json: { ...state.runs[0], status: 'started', task_id: 'task-1' } });
		}
		if (path === '/api/workspaces/test/dev-machine-policy') {
			return route.fulfill({
				json: {
					workspace_id: workspaceId,
					enabled: true,
					max_concurrent_machines: 5,
					max_machines_per_user: 2,
					max_daily_agent_runs: 25,
					max_disk_gb: 100,
					allowed_providers: ['opencode'],
					allowed_repositories: [],
					allow_custom_providers: false,
					allow_unattended_automations: false,
					disk_quota_mode: 'hard'
				}
			});
		}
		if (path === '/api/workspaces/test/github/status') {
			return route.fulfill({ json: { configured: true, installed: true, global_app: false, repos: [] } });
		}
		if (path === '/api/workspaces/test/dev-machine-scope-setting') {
			return route.fulfill({ json: { workspace_id: workspaceId } });
		}
		return route.fulfill({ status: 404, json: { error: { message: `Unhandled ${request.method()} ${path}` } } });
	});
	return state;
}

test('admins create, pause and approve agent automations', async ({ page }) => {
	const state = await mockAutomationsApi(page);
	await page.goto('/test/settings/dev-machines?tab=policy');
	// Automations have their own tab, not a section under the policy.
	await expect(page.getByRole('heading', { name: 'Workspace defaults' })).toBeVisible();
	await expect(page.getByRole('region', { name: 'Automations' })).toHaveCount(0);
	await page.getByRole('tab', { name: 'Automations' }).click();
	await expect(page).toHaveURL(/tab=automations/);
	const section = page.getByRole('region', { name: 'Automations' });
	await expect(section.getByText('No automations yet.')).toBeVisible();
	await section.getByRole('button', { name: 'New automation' }).click();
	const create = section.getByRole('button', { name: 'Create automation' });
	await section.getByLabel('Name').fill('Agent label');
	await section.getByRole('combobox', { name: 'Team' }).click();
	await page.getByRole('option', { name: 'Engineering' }).click();
	await section.getByLabel('Instructions for the agent').fill('Fix the issue and add tests');
	await expect(section.getByText('Choose a label, a status, or both.')).toBeVisible();
	await expect(create).toBeDisabled();
	await section.getByRole('combobox', { name: 'Label' }).click();
	await page.getByRole('option', { name: 'agent' }).click();
	await expect(section.getByRole('switch', { name: 'Start without approval' })).toBeDisabled();
	await expect(section.getByText('Allow unattended automations in the workspace policy')).toBeVisible();
	await section.getByRole('combobox', { name: 'Workflow', exact: true }).click();
	await page.getByRole('option', { name: 'Review loop' }).click();
	await section.getByRole('switch', { name: 'Pin the current version' }).click();
	await section.getByRole('combobox', { name: 'When' }).click();
	await page.getByRole('option', { name: 'Cron', exact: true }).click();
	await section.getByLabel('Cron expression').fill('30 9 * * 1-5');
	await section.getByLabel('Timezone').fill('Europe/Rome');
	await create.click();
	await expect.poll(() => state.created.length).toBe(1);
	expect(state.created[0]).toEqual({
		team_id: teamId,
		name: 'Agent label',
		workflow_id: workflowId,
		version_policy: 'pin',
		cron: '30 9 * * 1-5',
		timezone: 'Europe/Rome',
		label_id: labelId,
		instructions: 'Fix the issue and add tests',
		unattended: false,
		max_active: 1
	});
	await expect(section.getByText('Engineering · label agent · 30 9 * * 1-5 · Europe/Rome')).toBeVisible();

	await expect(section.getByText(/Next run:.*09:30|Next run:.*9:30/)).toBeVisible();
	await expect(section.getByText('Review loop · Version 3')).toBeVisible();

	await section.getByRole('button', { name: 'Run history' }).click();
	const history = section.getByRole('region', { name: 'Run history' });
	await expect(history.getByRole('link', { name: 'ENG-8 · Retry import' })).toBeVisible();
	await expect(history.getByText('Temporary failure contacting the coding task service')).toBeVisible();
	await expect(history.getByText(/Review loop · Version 3 · review/)).toBeVisible();
	await expect(history.getByText(/Attempts: 3/)).toBeVisible();
	await history.getByRole('button', { name: 'Retry', exact: true }).click();
	await expect.poll(() => state.replays).toBe(1);
	await expect(history.getByText('Starting')).toBeVisible();
	await section.getByRole('switch', { name: 'Enable Agent label' }).click();
	await expect.poll(() => state.patches).toEqual([{ enabled: false }]);

	const pending = section.getByRole('region', { name: 'Waiting for approval' });
	await expect(pending.getByText('ENG-7 · Flaky login test')).toBeVisible();
	await pending.getByRole('button', { name: 'Approve' }).click();
	await expect.poll(() => state.approvals).toBe(1);
	await expect(section.getByText('ENG-7 · Nightly fixer · Started')).toBeVisible();
	await expect(pending).toHaveCount(0);
});

// KUA-291: a rule chooses a pipeline only while the server has pipelines on;
// workflows are pipelines, so with them off only the issue default is left.
for (const pipelines of [false, true])
	test(`an automation is offered pipelines only while they are on (${pipelines ? 'on' : 'off'})`, async ({ page }) => {
		await mockAutomationsApi(page, { pipelines });
		await page.goto('/test/settings/dev-machines?tab=automations');
		const section = page.getByRole('region', { name: 'Automations' });
		await section.getByRole('button', { name: 'New automation' }).click();
		await section.getByRole('combobox', { name: 'Workflow', exact: true }).click();
		await expect(page.getByRole('option')).toHaveText(['Issue default', ...(pipelines ? ['Review loop', 'Team'] : [])]);
	});

for (const width of [1440, 390]) {
 test(`one workspace rule covers existing and future teams at ${width}px`, async ({ page }, testInfo) => {
  const state = await mockAutomationsApi(page, { pipelines: true });
  await page.setViewportSize({ width, height: 1000 });
  await page.goto('/test/settings/dev-machines?tab=automations');
  const section = page.getByRole('region', { name: 'Automations' });
  await section.getByRole('button', { name: 'New automation' }).click();
  await section.getByLabel('Name', { exact: true }).fill('Workspace pickup');
  await section.getByRole('combobox', { name: 'Team', exact: true }).click();
  await page.getByRole('option', { name: 'All teams (including future teams)', exact: true }).click();
  await section.getByLabel('Instructions for the agent', { exact: true }).fill('Implement, review and wait for human merge approval.');
  await section.getByRole('combobox', { name: 'Workflow', exact: true }).click();
  await page.getByRole('option', { name: 'Review loop', exact: true }).click();
  const create = section.getByRole('button', { name: 'Create automation', exact: true });
  await expect(create).toBeDisabled();
  await section.getByRole('combobox', { name: 'Label', exact: true }).click();
  await page.getByRole('option', { name: 'agent', exact: true }).click();
  await expect(section.getByRole('combobox', { name: 'Status category', exact: true })).toContainText('Unstarted');
  await create.click();
  await expect.poll(() => state.created.length).toBe(1);
  expect(state.created[0]).toMatchObject({ label_id: labelId, status_category: 'unstarted', workflow_id: workflowId, version_policy: 'latest', max_active: 1 });
  expect(state.created[0]).not.toHaveProperty('team_id');
  expect(state.created[0]).not.toHaveProperty('status_id');
  await expect(section.getByText(/All teams \(including future teams\).*Unstarted/)).toBeVisible();
  await page.screenshot({ path: testInfo.outputPath('workspace-pickup.png'), animations: 'disabled' });
 });
}
