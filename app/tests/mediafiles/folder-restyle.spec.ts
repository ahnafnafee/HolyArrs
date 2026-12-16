import { expect, test, type Page } from '@playwright/test';
import { existsSync, mkdirSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { owner, signIn, libraryTool } from '../helpers/helpers.ts';
import { tmp } from '../helpers/data-folder.ts';

// #1633: switching to the Jellyfin style renames an existing movie folder on
// Rename files (shown in the preview first), with everything in it; a folder
// that also holds another video keeps its name and says why.
test.describe.configure({ mode: 'serial', timeout: 120_000 });

const lib = join(tmp, 'restyle-library');
let page: Page;
let namingBefore: unknown;

// size: a bigger stand-in, so a folder's main video is the biggest, as on a real disk
// (the biggest video becomes the File; equal sizes would leave it to name order).
function put(folder: string, name: string, size = 64) {
	mkdirSync(join(lib, folder, name, '..'), { recursive: true });
	writeFileSync(join(lib, folder, name), 'stand-in '.repeat(size));
}

test.beforeAll(async ({ browser }) => {
	rmSync(lib, { recursive: true, force: true });
	put('Garnet Sextant (2013)', 'Garnet.Sextant.2013.1080p.WEB-DL.H264-HOLYARRS.mkv');
	put('Garnet Sextant (2013)', 'poster.jpg');
	put('Garnet Sextant (2013)', 'Extras/making of.mkv');
	put('Tamarind Quay (2013)', 'Tamarind.Quay.2013.720p.BluRay.x264-OLD.mkv', 128);
	put('Tamarind Quay (2013)', 'Old copy/Tamarind.Quay.2013.480p.DVDRip.mkv');
	page = await (await browser.newContext({ viewport: { width: 1280, height: 900 } })).newPage();
	await signIn(page, owner());
	namingBefore = await (await page.request.get('/api/v1/settings/naming')).json();
	await page.goto('/settings/library-folders');
	await page.getByRole('button', { name: 'Add a folder' }).click();
	await page.getByLabel('Folder path').fill(lib);
	await page.getByRole('textbox', { name: /^Name/ }).fill('Restyle library');
	await page.getByRole('button', { name: 'Add', exact: true }).click();
	await expect(page.locator('#main .folder').filter({ hasText: 'Restyle library' })).toBeVisible();
});

test('Jellyfin style, then Rename files renames the folder with its extras', async () => {
	await page.goto('/library');
	await libraryTool(page, 'Import a library');
	await page.getByLabel('Library folder').selectOption({ label: `Restyle library (${lib})` });
	await page.getByRole('button', { name: 'Scan', exact: true }).click();
	const plan = page.getByTestId('adopt-plan');
	await expect(plan).toBeVisible({ timeout: 30_000 });
	for (const box of await plan.getByRole('checkbox').all()) if (await box.isEnabled() && !(await box.isChecked())) await box.check();
	await page.getByRole('button', { name: /^Adopt \d movies?$/ }).click();
	await expect(page.getByTestId('adopt-results')).toBeVisible({ timeout: 30_000 });

	await page.goto('/settings/naming');
	await page.getByRole('button', { name: 'Jellyfin', exact: true }).click();
	await page.getByRole('button', { name: 'Save' }).click();
	await expect(page.getByText('Naming settings saved')).toBeVisible();

	await page.goto('/library/rename');
	const marble = page.getByTestId('rename-step').filter({ hasText: 'Garnet Sextant' });
	await expect(marble.locator('.new')).toContainText(/Garnet Sextant \(2013\) \[tmdbid-\d+\]\//);
	await expect(page.getByTestId('rename-folder-kept').or(page.getByTestId('rename-skip')).filter({ hasText: 'another video' }).filter({ hasText: 'Tamarind Quay' })).toBeVisible();
	await page.screenshot({ path: join(tmp, '1633-preview.png'), fullPage: true });

	const n = await page.getByTestId('rename-step').count();
	await page.getByRole('button', { name: n === 1 ? 'Rename 1 file' : `Rename ${n} files` }).click();
	await expect(page.getByText(/renamed/).first()).toBeVisible({ timeout: 30_000 });
	const moved = () => readdirSync(lib).find((d) => /^Garnet Sextant \(2013\) \[tmdbid-\d+\]$/.test(d));
	await expect.poll(() => moved(), { timeout: 30_000 }).toBeTruthy();
	expect(existsSync(join(lib, moved()!, 'poster.jpg'))).toBe(true);
	expect(existsSync(join(lib, moved()!, 'Extras', 'making of.mkv'))).toBe(true);
	expect(existsSync(join(lib, 'Garnet Sextant (2013)'))).toBe(false);
	// Tamarind Quay holds two videos: its folder keeps its name.
	// Its File is renamed where it is; the other video stays untouched.
	expect(readdirSync(join(lib, 'Tamarind Quay (2013)')).sort()).toEqual(['Old copy', expect.stringMatching(/^Tamarind Quay \(2013\) \[tmdbid-\d+\].*\.mkv$/)]);
	expect(readdirSync(join(lib, 'Tamarind Quay (2013)', 'Old copy'))).toEqual(['Tamarind.Quay.2013.480p.DVDRip.mkv']);
	expect(readdirSync(lib).filter((d) => d.startsWith('Tamarind Quay (2013) ['))).toEqual([]);

	// The folder-extras run before this one left Opal Weathercock in a {quality}
	// folder whose Extras video a scan has since noted: it moves too, whole.
	const extras = join(tmp, 'extras-library');
	if (existsSync(join(extras, 'Opal Weathercock (2014) 1080p WEB'))) {
		await expect.poll(() => existsSync(join(extras, 'Opal Weathercock (2014) 1080p WEB')), { timeout: 30_000 }).toBe(false);
		const m = readdirSync(extras).find((d) => d.startsWith('Opal Weathercock (2014) [tmdbid-'))!;
		expect(existsSync(join(extras, m, 'Extras', 'making of.mkv'))).toBe(true);
	}

	// Done once: a fresh preview has nothing left for Garnet Sextant.
	await page.goto('/library/rename');
	await expect(page.getByTestId('rename-step').filter({ hasText: 'Garnet Sextant' })).toHaveCount(0);
});

test('phone: the preview with a new folder fits at 390 wide', async ({ browser }) => {
	const ph = await (await browser.newContext({ viewport: { width: 390, height: 844 }, isMobile: true })).newPage();
	await signIn(ph, owner());
	await ph.goto('/library/rename');
	await expect(ph.getByTestId('rename-skip').or(ph.getByTestId('rename-folder-kept')).first()).toBeAttached();
	expect(await ph.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
	await ph.screenshot({ path: join(tmp, '1633-phone.png'), fullPage: true });
});

// The naming settings go back to how they were: later specs expect the default names.
test.afterAll(async () => {
	const me = (await (await page.request.get('/api/v1/auth/me')).json()) as { csrf: string };
	const put = await page.request.put('/api/v1/settings/naming', { data: namingBefore, headers: { 'X-CSRF-Token': me.csrf } });
	expect(put.ok(), await put.text()).toBe(true);
});
