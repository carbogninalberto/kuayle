import assert from 'node:assert/strict';
import test from 'node:test';

import {
	alternativeSlug,
	annualLicenseCost,
	competitors,
	tierACompetitors
} from '../../src/lib/data/competitors.ts';

const expectedSlugs = [
	'linear',
	'jira',
	'asana',
	'github-projects',
	'gitlab',
	'shortcut',
	'clickup',
	'monday-dev',
	'youtrack',
	'trello',
	'notion-projects',
	'basecamp',
	'zenhub',
	'azure-devops-boards',
	'plane',
	'itsaplan',
	'huly',
	'openproject',
	'taiga',
	'vikunja',
	'leantime',
	'redmine',
	'focalboard',
	'gitea',
	'forgejo',
	'gogs',
	'kanboard',
	'wekan'
];

const expectedTierA = [
	'linear',
	'jira',
	'plane',
	'asana',
	'clickup',
	'youtrack',
	'openproject',
	'taiga',
	'gitlab',
	'trello',
	'itsaplan'
];

test('inventory covers every listed competitor once with current first-party sources', () => {
	assert.deepEqual(competitors.map((competitor) => competitor.slug).sort(), [...expectedSlugs].sort());
	assert.equal(new Set(competitors.map((competitor) => competitor.slug)).size, competitors.length);
	for (const competitor of competitors) {
		assert.ok(competitor.sources.length > 0, `${competitor.slug} has sources`);
		for (const source of competitor.sources) {
			assert.match(source.url, /^https:\/\//, `${competitor.slug} source uses HTTPS`);
			assert.equal(source.checkedAt, '2026-11-06');
			assert.ok(source.label.length > 0);
		}
	}
});

test('Tier A follows relevance without unapproved keyword-volume estimates', () => {
	assert.deepEqual(tierACompetitors.map((competitor) => competitor.slug).sort(), [...expectedTierA].sort());
	for (const competitor of tierACompetitors) {
		assert.equal(alternativeSlug(competitor), `${competitor.slug}-alternative`);
		assert.ok(competitor.tierJustification.length > 0);
	}
});

test('annual licence costs use annual-billing monthly list prices without hiding flat-price products', () => {
	const linear = competitors.find((competitor) => competitor.slug === 'linear');
	assert.ok(linear);
	assert.equal(annualLicenseCost(linear, 20), 20 * linear.pricing.monthlyPerSeatAnnualBillingUsd * 12);
	assert.equal(annualLicenseCost(linear, 0), 0);
	const basecamp = competitors.find((competitor) => competitor.slug === 'basecamp');
	assert.ok(basecamp);
	assert.equal(annualLicenseCost(basecamp, 20), null);
});

test('price summaries come from recorded pricing and never invent a per-seat figure', async () => {
	const { pricingSummary, mcpMark } = await import('../../src/lib/data/competitor-types.ts');
	const byslug = (slug) => competitors.find((competitor) => competitor.slug === slug);
	assert.equal(pricingSummary(byslug('linear')), 'From $10 per user a month, billed yearly');
	assert.equal(pricingSummary(byslug('jira')), 'From $8.48 per user a month, billed monthly');
	assert.equal(pricingSummary(byslug('itsaplan')), '$240 a year, flat');
	assert.equal(pricingSummary(byslug('redmine')), 'Free');
	assert.equal(mcpMark(byslug('linear')), 'yes');
	assert.equal(mcpMark({ mcp: null }), null);
	assert.equal(mcpMark({ mcp: 'no' }), 'no');
});

test('every Tier A competitor has exactly one alternative page with sourced, keyword-led content', async () => {
	const { alternativePages } = await import('../../src/lib/data/alternative-pages.ts');
	assert.deepEqual(alternativePages.map((page) => page.competitor).sort(), [...expectedTierA].sort());
	for (const page of alternativePages) {
		const competitor = competitors.find((item) => item.slug === page.competitor);
		assert.ok(competitor.sources.length >= 2 || page.competitor === 'itsaplan', `${page.competitor} has sources`);
		assert.match(page.title, /alternative/i, `${page.competitor} title targets "alternative"`);
		assert.ok(page.title.length <= 90, `${page.competitor} title length`);
		assert.ok(page.description.length >= 110 && page.description.length <= 170, `${page.competitor} description length ${page.description.length}`);
		assert.ok(page.faq.length >= 4, `${page.competitor} FAQ`);
		assert.ok(page.rows.length >= 8, `${page.competitor} table rows`);
		for (const other of page.others) {
			assert.ok(expectedTierA.includes(other) && other !== page.competitor, `${page.competitor} links ${other}`);
		}
	}
});

test('vendors that publish only monthly prices are costed at monthly billing, never as yearly list prices', async () => {
	const { annualCostAtMonthlyBilling } = await import('../../src/lib/data/competitor-types.ts');
	const jira = competitors.find((competitor) => competitor.slug === 'jira');
	assert.equal(annualLicenseCost(jira, 25), null);
	assert.equal(annualCostAtMonthlyBilling(jira, 25), 2544);
	assert.equal(annualCostAtMonthlyBilling(jira, 25, 'business'), 4668);
	const linear = competitors.find((competitor) => competitor.slug === 'linear');
	assert.equal(annualCostAtMonthlyBilling(linear, 25), null);
});

test('Kuayle facts describe the shipped Jira importer and Git forge connections', async () => {
	const { KUAYLE } = await import('../../src/lib/data/kuayle-facts.ts');
	assert.equal(KUAYLE.importers.mark, 'partial');
	assert.match(KUAYLE.importers.text, /Jira Cloud and Server\/Data Center/);
	assert.match(KUAYLE.importers.text, /No Linear, CSV or GitHub Issues importer/);
	assert.equal(KUAYLE.gitForges.mark, 'partial');
	for (const forge of ['GitLab', 'Gitea', 'Forgejo']) {
		assert.match(KUAYLE.gitForges.text, new RegExp(forge));
	}
	assert.match(KUAYLE.gitForges.text, /No Bitbucket/);
});

test('every part of an alternative page agrees with the Kuayle facts', async () => {
	const { alternativePages } = await import('../../src/lib/data/alternative-pages.ts');
	const text = (page) =>
		[
			page.intro,
			page.difference,
			...page.whyLeave.map((item) => `${item.heading} ${item.body}`),
			...page.rows.map((row) => `${row.dimension} ${row.text}`),
			...page.stayIf,
			...page.switchIf,
			...page.faq.map((item) => `${item.question} ${item.answer}`),
			...(page.migration ?? []).map((step) => `${step.heading} ${step.body}`)
		].join('\n');
	for (const page of alternativePages) {
		const content = text(page);
		assert.doesNotMatch(content, /no built-in jira importer/i, `${page.competitor} denies the Jira importer`);
		assert.doesNotMatch(content, /(gitlab|gitea|forgejo)[^.]*(not supported|not yet)/i, `${page.competitor} denies a shipped forge`);
		assert.doesNotMatch([...page.stayIf, ...page.switchIf].join('\n'), /(pull|merge)[- ]request linking with[^.]*(gitlab|gitea|forgejo)/i, `${page.competitor} lists a shipped forge as a gap`);
	}
	const jira = alternativePages.find((page) => page.competitor === 'jira');
	assert.match(text(jira), /Settings → Import/);
	assert.match(text(jira), /JQL/);
	assert.match(text(jira), /Server\/Data Center/);
	const gitlab = alternativePages.find((page) => page.competitor === 'gitlab');
	assert.match(text(gitlab), /Settings → Forge integrations/);
	assert.match(text(gitlab), /Gitea or Forgejo/);
	for (const page of alternativePages.filter((item) => !['jira', 'linear'].includes(item.competitor))) {
		assert.doesNotMatch(text(page), /Kuayle has no built-in Jira/i);
	}
});

test('the Jira importer and forge feature pages are registered, dated and say what is not shipped', async () => {
	const { features } = await import('../../src/lib/data/features.ts');
	const { readFile } = await import('node:fs/promises');
	const dates = JSON.parse(await readFile(new URL('../../src/lib/data/content-modified.json', import.meta.url), 'utf8'));
	const body = (slug) => features[slug].sections.map((section) => `${section.heading} ${section.body} ${(section.list ?? []).join(' ')}`).join('\n');
	for (const slug of ['jira-import', 'forge-integrations', 'github-integration']) {
		assert.equal(features[slug].slug, slug);
		assert.ok(dates[`/features/${slug}`], `${slug} has a modification date`);
	}
	assert.match(body('jira-import'), /dry-run preview/i);
	assert.match(body('jira-import'), /JQL/);
	assert.match(body('jira-import'), /Linear, CSV and GitHub Issues importers are not shipped/);
	assert.match(body('forge-integrations'), /GitLab, Gitea and Forgejo|Gitea and Forgejo/);
	assert.match(body('forge-integrations'), /No Bitbucket/);
	const bot = body('github-integration');
	for (const topic of [/name and picture/, /ability/i, /@mention/, /CI failure/, /Merge and release/, /App setup checker/, /merge method/i]) {
		assert.match(bot, topic);
	}
});
