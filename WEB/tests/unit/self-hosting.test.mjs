import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';

import { selfHosting } from '../../src/lib/data/self-hosting.ts';
import { KUAYLE, KUAYLE_FEATURE_GROUPS } from '../../src/lib/data/kuayle-facts.ts';

const text = (page) =>
	[page.intro, ...page.sections.flatMap((s) => [s.heading, s.body, ...(s.list ?? [])])].join('\n');

test('the backups guide covers the built-in scheduler documented in docs/backups.md', () => {
	const page = selfHosting.backups;
	assert.equal(page.slug, 'backups');
	const body = text(page);
	for (const topic of ['cron', 'weekly', 'S3', 'passphrase', 'Verify', 'Back up now', 'retention', 'pre_upgrade']) {
		assert.match(body, new RegExp(topic, 'i'), `backups guide must mention ${topic}`);
	}
});

test('the configuration guide documents instance configuration and its 90 second rollback', () => {
	const body = text(selfHosting.configuration);
	assert.match(body, /Instance configuration/);
	assert.match(body, /Check changes/);
	assert.match(body, /Apply and restart/);
	assert.match(body, /90 seconds/);
	assert.match(body, /RESTART_SUPERVISED/);
	assert.match(body, /VAPID_SUBJECT/);
	assert.match(body, /33 languages/);
});

test('the updating guide documents the digest-pinned published-release updater', () => {
	const body = text(selfHosting.updating);
	assert.match(body, /RELEASE_UPDATER\.md/);
	assert.match(body, /digest/i);
	assert.match(body, /GHCR/);
	assert.match(body, /health/i);
});

test('self-hosting content no longer says backups are manual only', () => {
	const stale = /Persistence is not a backup|You run backups|No built-in backup scheduler/i;
	for (const page of Object.values(selfHosting)) assert.doesNotMatch(text(page), stale, page.slug);
	assert.doesNotMatch(KUAYLE.data.text, stale);
	assert.match(KUAYLE.data.text, /backups/i);
});

test('every guide link points to a registered page', () => {
	for (const page of Object.values(selfHosting)) {
		for (const section of page.sections) {
			for (const link of section.links ?? []) {
				if (!link.href.startsWith('/self-hosting/')) continue;
				assert.ok(selfHosting[link.href.split('/').pop()], `${page.slug} links to ${link.href}`);
			}
		}
	}
});

test('the homepage feature groups list backups and push notifications', () => {
	const items = (group) => KUAYLE_FEATURE_GROUPS.find((g) => g.group === group).items.map((i) => i.label);
	assert.ok(items('Deploy').includes('Scheduled encrypted backups'));
	assert.ok(items('Collaborate').includes('Installable app with push notifications'));
});

test('the SEO validator checks the new backups route', () => {
	const script = readFileSync(new URL('../../scripts/validate-seo.mjs', import.meta.url), 'utf8');
	assert.match(script, /'\/self-hosting\/backups'/);
});
