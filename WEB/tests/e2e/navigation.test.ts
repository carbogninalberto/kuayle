import { expect, test } from '@playwright/test';

test('desktop navbar menus open and close from the keyboard and lead to their pages', async ({ page }) => {
	await page.setViewportSize({ width: 1280, height: 900 });
	await page.goto('/compare');
	const nav = page.getByRole('navigation', { name: 'Main' });
	const trigger = nav.getByRole('button', { name: 'Compare' });
	await trigger.focus();
	await page.keyboard.press('Enter');
	await expect(trigger).toHaveAttribute('aria-expanded', 'true');
	const linear = nav.getByRole('link', { name: /^Linear/ });
	await expect(linear).toBeVisible();
	await page.keyboard.press('Escape');
	await expect(trigger).toHaveAttribute('aria-expanded', 'false');

	const docs = nav.getByRole('button', { name: 'Docs' });
	await docs.focus();
	await page.keyboard.press('Enter');
	await nav.getByRole('link', { name: /^Security/ }).click();
	await expect(page).toHaveURL(/\/security$/);
});

test('mobile menu sheet exposes every navigation group and closes after navigating', async ({ page }) => {
	await page.setViewportSize({ width: 375, height: 812 });
	await page.goto('/');
	await page.getByRole('button', { name: 'Open menu' }).click();
	const sheet = page.getByRole('dialog', { name: 'Menu' });
	await expect(sheet).toBeVisible();
	const group = sheet.getByRole('button', { name: 'Compare' });
	await group.focus();
	await page.keyboard.press('Enter');
	await sheet.getByRole('link', { name: 'Jira', exact: true }).click();
	await expect(page).toHaveURL(/\/jira-alternative$/);
	await expect(sheet).not.toBeVisible();
	expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
});

test('the comparison section is labelled Compare in navigation, footer and breadcrumbs', async ({ page }) => {
	await page.setViewportSize({ width: 1280, height: 900 });
	await page.goto('/alternatives');

	const nav = page.getByRole('navigation', { name: 'Main' });
	await expect(nav.getByRole('button', { name: 'Compare' })).toBeVisible();

	const hubBreadcrumb = page.getByRole('navigation', { name: 'Breadcrumb' });
	await expect(hubBreadcrumb.getByText('Compare', { exact: true })).toHaveAttribute(
		'aria-current',
		'page'
	);

	const footer = page.getByRole('navigation', { name: 'Compare' });
	await expect(footer.getByRole('link', { name: 'Compare all 28 tools' })).toHaveAttribute('href', '/compare');

	await page.goto('/linear-alternative');
	const breadcrumb = page.getByRole('navigation', { name: 'Breadcrumb' });
	await expect(breadcrumb.getByRole('link', { name: 'Compare' })).toHaveAttribute('href', '/alternatives');
});

test('pricing calculator recomputes list-price costs for the chosen team size', async ({ page }) => {
	await page.setViewportSize({ width: 1280, height: 900 });
	await page.goto('/#pricing');
	const pricing = page.locator('#pricing');
	await pricing.getByRole('radio', { name: '100 people' }).click();
	// Asana Starter: $10.99 × 12 months × 100 people.
	await expect(pricing.getByText('$13,188')).toBeVisible();
	await pricing.getByRole('radio', { name: '10 people' }).click();
	await expect(pricing.getByText('$1,319')).toBeVisible();
	await expect(pricing.getByText(/Entry paid plans at list price for 10 people/)).toBeVisible();
});

test('the developer platform page renders its commands and the homepage grid links to it', async ({ page }) => {
	await page.setViewportSize({ width: 1280, height: 900 });
	await page.goto('/features/developer-platform');
	await expect(page.getByRole('heading', { level: 1, name: 'Developer Platform' })).toBeVisible();
	for (const name of ['The kuayle CLI', 'MCP server for coding agents', 'Webhooks']) {
		await expect(page.getByRole('heading', { level: 2, name })).toBeVisible();
	}
	await expect(page.locator('pre', { hasText: 'curl -fsSL https://raw.githubusercontent.com/carbogninalberto/kuayle/main/CLI/install.sh | sh' })).toBeVisible();
	await expect(page.locator('pre', { hasText: 'claude mcp add --transport http kuayle' })).toBeVisible();
	await expect(page.locator('pre', { hasText: 'bearer_token_env_var = "KUAYLE_TOKEN"' })).toBeVisible();
	await expect(page.getByText('issue.triaged', { exact: false }).first()).toBeVisible();

	await page.goto('/');
	const grid = page.locator('#features');
	for (const name of ['Signed webhooks', 'kuayle CLI for people and agents', 'MCP server for coding agents']) {
		await expect(grid.getByRole('link', { name })).toHaveAttribute('href', '/features/developer-platform');
	}
	await grid.getByRole('link', { name: 'Signed webhooks' }).click();
	await expect(page).toHaveURL(/\/features\/developer-platform$/);
});
