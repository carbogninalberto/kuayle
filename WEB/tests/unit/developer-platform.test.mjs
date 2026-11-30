import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';

import { features } from '../../src/lib/data/features.ts';
import { KUAYLE, KUAYLE_FEATURE_GROUPS } from '../../src/lib/data/kuayle-facts.ts';

const repoFile = (path) => readFileSync(new URL(`../../../${path}`, import.meta.url), 'utf8');
const page = features['developer-platform'];
const sectionOf = (heading) => page.sections.find((section) => section.heading.startsWith(heading));
const snippets = page.sections.flatMap((section) => section.code ?? []);
const snippet = (label) => snippets.find((item) => item.label.startsWith(label));
const pageText = JSON.stringify(page);

test('the developer platform page is registered under its own slug', () => {
	assert.equal(page.slug, 'developer-platform');
	assert.ok(page.heading && page.intro && page.description);
});

test('the install, connect and agent-skill commands are copied from the CLI docs', () => {
	const cliGuide = repoFile('docs/cli.md');
	const readme = repoFile('CLI/README.md');
	for (const label of ['Install on Linux and macOS', 'Install on Windows', 'Or build from source']) {
		const { text } = snippet(label);
		assert.ok(cliGuide.includes(text), `${label} is not in docs/cli.md`);
		assert.ok(readme.includes(text), `${label} is not in CLI/README.md`);
	}
	assert.ok(repoFile('CLI/install.sh').includes(snippet('Install on Linux').text));
	assert.ok(repoFile('CLI/install.ps1').includes(snippet('Install on Windows').text));
	for (const label of ['Connect with the link', 'Or log in with a personal access token']) {
		for (const line of snippet(label).text.split('\n')) assert.ok(cliGuide.includes(line), `missing from docs/cli.md: ${line}`);
	}
	assert.ok(cliGuide.includes(snippet('Install the bundled skill').text));
	assert.ok(readme.includes(snippet('Shell completions').text));
	for (const line of snippet('Everyday commands').text.split('\n')) {
		assert.ok(cliGuide.includes(line.replace(/\s+#.*$/, '')), `missing from docs/cli.md: ${line}`);
	}
	assert.ok(cliGuide.includes('kuayle self-update') && repoFile('CLI/crates/kuayle/src/cli.rs').includes('SelfUpdate'));
	assert.equal(snippet('Check for updates').text, 'kuayle self-update');
});

test('the MCP snippets match docs/mcp.md and the settings page generator', () => {
	const guide = repoFile('docs/mcp.md');
	const claude = snippet('Claude Code').text;
	const squash = (text) => text.replace(/\s+/g, ' ');
	assert.ok(squash(guide).includes(squash(claude)), 'Claude Code command differs from docs/mcp.md');
	assert.ok(claude.includes('--header "Authorization: Bearer kuayle_pat_YOUR_TOKEN"'));

	const setup = repoFile('UI/src/lib/features/mcp/setup.ts');
	assert.ok(setup.includes("file: '~/.cursor/mcp.json'") && setup.includes("file: '~/.codex/config.toml'"));
	assert.deepEqual(JSON.parse(snippet('Cursor').text), {
		mcpServers: {
			kuayle: {
				url: 'https://kuayle.example.com/mcp?workspace=acme',
				headers: { Authorization: 'Bearer kuayle_pat_YOUR_TOKEN' }
			}
		}
	});
	assert.equal(
		snippet('Codex').text,
		'[mcp_servers.kuayle]\nurl = "https://kuayle.example.com/mcp?workspace=acme"\nbearer_token_env_var = "KUAYLE_TOKEN"'
	);
});

test('the webhook section lists exactly the events the backend delivers', () => {
	const source = repoFile('BE/internal/service/webhook_events.go');
	const sourceEvents = [...source.matchAll(/=\s*"((?:issue|comment)\.[a-z]+)"/g)].map((m) => m[1]);
	assert.equal(sourceEvents.length, 7);
	const section = sectionOf('Webhooks');
	const eventsItem = section.list.find((item) => item.startsWith('Seven events'));
	for (const event of sourceEvents) assert.ok(eventsItem.includes(event), `${event} missing`);
	const docs = repoFile('docs/api.md');
	assert.ok(docs.includes('30 s, 2 min, 10 min, 30 min and 2 h'));
	assert.ok(section.list.some((item) => item.includes('30 s, 2 min, 10 min, 30 min and 2 h')));
	assert.ok(docs.includes('fails three times in a row is paused for five minutes'));
	assert.ok(section.list.some((item) => item.includes('three times in a row is paused for five minutes')));
	assert.ok(section.body.includes('X-Webhook-Signature') && repoFile('BE/internal/service/webhook.go').includes('"X-Webhook-Signature"'));
});

test('the CLI section names the documented areas and exit codes', () => {
	const section = sectionOf('The kuayle CLI');
	const text = JSON.stringify(section);
	for (const area of ['issues', 'comments', 'relations', 'labels', 'teams', 'projects', 'cycles', 'templates', 'views', 'assets', 'wiki', 'registry']) {
		assert.ok(text.includes(area), `${area} missing`);
	}
	assert.ok(text.includes('2 authentication, 3 not found, 4 invalid input, 5 forbidden, 6 rate limited, 7 network or server error'));
	assert.ok(pageText.includes('/cli/connect'));
});

test('the Integrate group links the webhook, CLI and MCP items to the page', () => {
	const integrate = KUAYLE_FEATURE_GROUPS.find((group) => group.group === 'Integrate');
	for (const label of ['Signed webhooks', 'kuayle CLI for people and agents', 'MCP server for coding agents']) {
		assert.equal(integrate.items.find((item) => item.label === label)?.href, '/features/developer-platform', label);
	}
});

test('every internal grid link points at an existing page', () => {
	const hubSource = repoFile('WEB/src/lib/data/routes.ts');
	const featureSlugs = Object.keys(features);
	for (const { items } of KUAYLE_FEATURE_GROUPS) {
		for (const { href } of items) {
			if (!href?.startsWith('/features/')) continue;
			const slug = href.slice('/features/'.length);
			assert.ok(featureSlugs.includes(slug), `${href} has no content`);
			assert.ok(hubSource.includes(`href: '${href}'`), `${href} is not in the route registry`);
		}
	}
});

test('the API comparison fact agrees with the webhook events the page lists', () => {
	const source = repoFile('BE/internal/service/webhook_events.go');
	const sourceEvents = [...source.matchAll(/=\s*"((?:issue|comment)\.[a-z]+)"/g)].map((m) => m[1]);
	assert.equal(KUAYLE.api.mark, 'yes');
	assert.ok(!/issue events are not sent/i.test(KUAYLE.api.text));
	for (const event of sourceEvents) assert.ok(KUAYLE.api.text.includes(event), `${event} missing from the api fact`);
	assert.ok(/have or had a private team/.test(KUAYLE.api.text) && /wiki/.test(KUAYLE.api.text));
});
