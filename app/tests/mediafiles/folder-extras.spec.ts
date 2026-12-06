import { expect, test, type Page } from '@playwright/test';
import { existsSync, mkdirSync, rmSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { owner, signIn, libraryTool } from '../helpers/helpers.ts';
import { tmp } from '../helpers/data-folder.ts';

// #1502: an imported movie folder follows a folder pattern with file words
// together with everything in it (.nfo, artwork, an Extras folder, notes); a
// folder that also holds another video keeps its name and the Rename files
// preview says why.
test.describe.configure({ mode: 'serial' });

const lib = join(tmp, 'extras-library');
let page: Page;

function put(folder: string, name: string) {
	mkdirSync(join(lib, folder, name, '..'), { recursive: true });
	writeFileSync(join(lib, folder, name), 'stand-in '.repeat(64));
}

test.beforeAll(async ({ browser }) => {
	rmSync(lib, { recursive: true, force: true });
	put('Marble Comet (2014)', 'Marble.Comet.2014.1080p.WEB-DL.H264-HOLYARRS.mkv');
	put('Marble Comet (2014)', 'movie.nfo');
	put('Marble Comet (2014)', 'poster.jpg');
	put('Marble Comet (2014)', 'Extras/making of.mkv');
	put('Marble Comet (2014)', 'notes.txt');
	put('Cinder Waltz (2012)', 'Cinder.Waltz.2012.720p.BluRay.x264-OLD.mkv');
	put('Cinder Waltz (2012)', 'Old copy/Cinder.Waltz.2012.480p.DVDRip.mkv');
	page = await (await browser.newContext({ viewport: { width: 1280, height: 900 } })).newPage();
	await signIn(page, owner());
	await page.goto('/settings/library-folders');
	await page.getByRole('button', { name: 'Add a folder' }).click();
	await page.getByLabel('Folder path').fill(lib);
	await page.getByRole('textbox', { name: /^Name/ }).fill('Extras library');
	await page.getByRole('button', { name: 'Add', exact: true }).click();
	await expect(page.locator('#main .folder').filter({ hasText: 'Extras library' })).toBeVisible();
});

test('import the folders, then the folder pattern with {quality} moves the folder with its extras', async () => {
	await page.goto('/library');
	await libraryTool(page, 'Import a library');
	await page.getByLabel('Library folder').selectOption({ label: `Extras library (${lib})` });
	await page.getByRole('button', { name: 'Scan', exact: true }).click();
	const plan = page.getByTestId('adopt-plan');
	await expect(plan).toBeVisible({ timeout: 30_000 });
	for (const box of await plan.getByRole('checkbox').all()) if (await box.isEnabled() && !(await box.isChecked())) await box.check();
	await page.getByRole('button', { name: /^Adopt \d movies?$/ }).click();
	await expect(page.getByTestId('adopt-results')).toBeVisible({ timeout: 30_000 });

	await page.goto('/settings/naming');
	await page.getByLabel('Folder name pattern', { exact: true }).fill('{title} ({year}) {quality}');
	await page.getByRole('button', { name: 'Save' }).click();
	await expect(page.getByText('Naming settings saved')).toBeVisible();

	await page.goto('/library/rename');
	const marble = page.getByTestId('rename-step').filter({ hasText: 'Marble Comet' });
	await expect(marble.locator('.new')).toContainText('Marble Comet (2014) 1080p WEB/');
	await expect(page.getByTestId('rename-folder-kept').or(page.getByTestId('rename-skip')).filter({ hasText: 'another video' })).toBeVisible();
	await page.screenshot({ path: join(tmp, '1502-preview.png'), fullPage: true });

	const n = await page.getByTestId('rename-step').count();
	await page.getByRole('button', { name: n === 1 ? 'Rename 1 file' : `Rename ${n} files` }).click();
	await expect(page.getByText(/renamed/).first()).toBeVisible({ timeout: 30_000 });
	await expect.poll(() => existsSync(join(lib, 'Marble Comet (2014) 1080p WEB', 'movie.nfo')), { timeout: 30_000 }).toBe(true);
	expect(existsSync(join(lib, 'Marble Comet (2014) 1080p WEB', 'poster.jpg'))).toBe(true);
	expect(existsSync(join(lib, 'Marble Comet (2014) 1080p WEB', 'Extras', 'making of.mkv'))).toBe(true);
	expect(existsSync(join(lib, 'Marble Comet (2014) 1080p WEB', 'notes.txt'))).toBe(true);
	expect(existsSync(join(lib, 'Marble Comet (2014)'))).toBe(false);
	expect(existsSync(join(lib, 'Cinder Waltz (2012)', 'Old copy', 'Cinder.Waltz.2012.480p.DVDRip.mkv'))).toBe(true);
});

test('phone: the kept-folder reason fits at 390 wide', async ({ browser }) => {
	const ph = await (await browser.newContext({ viewport: { width: 390, height: 844 }, isMobile: true })).newPage();
	await signIn(ph, owner());
	await ph.goto('/library/rename');
	const why = ph.getByTestId('rename-skip').or(ph.getByTestId('rename-folder-kept')).filter({ hasText: 'another video' });
	await why.first().scrollIntoViewIfNeeded().catch(() => {});
	await ph.locator('details:has([data-testid="rename-skip"])').first().evaluate((d) => ((d as HTMLDetailsElement).open = true));
	await expect(why.first()).toBeVisible();
	expect(await ph.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
	await ph.screenshot({ path: join(tmp, '1502-phone.png'), fullPage: true });
});
