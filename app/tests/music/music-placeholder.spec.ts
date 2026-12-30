import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';
import { existsSync } from 'node:fs';
import { join } from 'node:path';
import { moviesDir, newOwner, noSidewaysScroll, owner, signIn, finishFirstRun, reachSetupAccount } from '../helpers/helpers.ts';

// A cover or photo no source has shows the one shared placeholder art (no
// broken picture), on desktop and at phone widths 390 and 360. The fake
// metadata server has no pictures for the lab artists.
const artist = 'a2222222-0000-4000-8000-000000000002'; // Moss Choir
const album = 'b2222222-0000-4000-8000-000000000001'; // Slow Green

test.describe.configure({ mode: 'serial' });

// Run alone (no other project first): make the owner the first-run way,
// with Music on, when no earlier test did.
test.beforeAll(async ({ browser }) => {
	if (existsSync(join(moviesDir, '..', 'owner.json'))) return;
	const page = await browser.newPage();
	await page.goto('/');
	await reachSetupAccount(page);
	const o = newOwner();
	await page.getByLabel('Username').fill(o.name);
	await page.getByLabel('Password', { exact: true }).fill(o.password);
	await page.getByLabel('Confirm password').fill(o.password);
	await page.getByRole('button', { name: 'Create account and continue' }).click();
	await expect(page).toHaveURL(/\/welcome\?first=1/);
	await finishFirstRun(page, moviesDir, { music: true });
	await expect(page).toHaveURL(/\/$/);
	await page.close();
});

for (const width of [1280, 390, 360]) {
	test(`missing photo and cover show the placeholder at ${width}`, async ({ browser }) => {
		const ctx = await browser.newContext({ viewport: { width, height: width < 600 ? 844 : 900 } });
		const p = await ctx.newPage();
		await signIn(p, owner());
		await p.goto(`/music/artist/${artist}`);
		const photo = p.getByTestId('artist-photo-placeholder');
		await expect(photo).toBeVisible({ timeout: 30_000 });
		await expect(photo.getByTestId('art-placeholder')).toHaveCount(1);
		const round = await photo.evaluate((el) => getComputedStyle(el).borderRadius);
		expect(round).toBe('50%');
		const box = await photo.boundingBox();
		expect(box && Math.abs(box.width - box.height) < 2 && box.width > 40).toBeTruthy();
		await noSidewaysScroll(p);
		await p.goto(`/music/album/${album}?artist=${artist}`);
		const hero = p.getByRole('main').getByTestId('art-placeholder').first();
		await expect(hero).toBeVisible({ timeout: 30_000 });
		await expect(p.locator('main img[alt$=" cover"]')).toHaveCount(0);
		await noSidewaysScroll(p);
		await ctx.close();
	});
}

// #2542: the artist About window keeps a dark base under its white text in
// both themes (the lab artist has no photo, so the page has no tint).
for (const scheme of ['light', 'dark'] as const) {
	test(`the artist About window is readable in ${scheme} mode`, async ({ browser }) => {
		const ctx = await browser.newContext({ colorScheme: scheme, reducedMotion: 'reduce' });
		const p = await ctx.newPage();
		await signIn(p, owner());
		await p.goto(`/music/artist/${artist}`);
		await p.getByTestId('artist-about-open').click();
		const sheet = p.getByTestId('artist-about-sheet');
		await expect(sheet).toBeVisible();
		const base = await sheet.evaluate((el) => getComputedStyle(el.closest('.ui-sheet')!).backgroundColor);
		const [r, g, b] = base.match(/[\d.]+/g)!.map(Number);
		expect(Math.max(r, g, b), `window base ${base}`).toBeLessThan(60);
		const contrast = await new AxeBuilder({ page: p }).include('[data-testid="artist-about-sheet"]').withRules(['color-contrast']).analyze();
		expect(contrast.violations).toHaveLength(0);
		await ctx.close();
	});
}
