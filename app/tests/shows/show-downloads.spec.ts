import { expect, test, type Page } from '@playwright/test';
import { mkdirSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { noSidewaysScroll, owner, signIn } from '../helpers/helpers.ts';
import { qbitPort } from '../fakes/index.mjs';
import { axe as scan } from '../helpers/axe.ts';
import { tmp } from '../helpers/data-folder.ts';

// Show downloads on the Downloads screen and Needs a decision (4.2.3,
// 4.2.4). Runs after show-search.spec.ts: the Moss Parade season pack fills
// S01E01 and S01E02 with one download and Harbour Lights S02E01 (720p) is
// downloading, both at 40% in the fake qBittorrent.
test.describe.configure({ mode: 'serial' });

let page: Page;
const qbit = `http://127.0.0.1:${qbitPort}`;
const dl = join(tmp, 'downloads');

// The fake indexer's info hash for a Release name (fakes/).
const hashOf = (name: string) => [...name].reduce((h, c) => (h * 31 + c.charCodeAt(0)) >>> 0, 7).toString(16).padStart(8, '0').repeat(5);

const axe = (p: Page, where: string) => scan(p, where, { waitAll: true });
test.beforeAll(async ({ browser }) => {
	page = await (await browser.newContext()).newPage();
	await signIn(page, owner());
});

// A table row by its Release name (the second line shows the episodes; the
// Release name is its tooltip), and the row's details panel (it opens in
// place under the row; one panel is open at a time; Escape closes it).
const row = (name: string) => page.getByTestId('dl-table-row').filter({ has: page.locator(`.rel[title*="${name}"]`) }).first();
const details = () => page.getByTestId('dl-panel');
const state = (r: ReturnType<typeof row>) => r.locator('[data-col="status"]');
async function open(r: ReturnType<typeof row>) {
	await r.getByTestId('dl-line').click();
	await expect(details()).toBeVisible();
}
async function close() {
	// Escape from the row closes its details (the redesign has no row toggle).
	await page.keyboard.press('Escape');
	await expect(details()).toBeHidden();
}

test('the Downloads screen names the show and the episodes each download covers', async () => {
	await page.goto('/downloads');
	const pack = row('Moss.Parade.S01.1080p');
	await expect(pack.locator('.tt')).toContainText('Moss Parade');
	await expect(pack.locator('.rel')).toContainText('S01E01-E02, 2 episodes');
	await expect(row('Harbour.Lights.S02E01.720p').locator('.rel')).toContainText('S02E01 Return of the Fog');
	// The details open in place and name the download.
	await open(pack);
	await expect(details()).toContainText('Moss.Parade.S01.1080p');
	await close();
	await axe(page, 'downloads with shows');
});

test('a finished episode is imported into its episode and the row says so', async () => {
	const name = 'Harbour.Lights.S02E01.720p.WEB.H264-HOLYARRS';
	mkdirSync(join(dl, name), { recursive: true });
	// At the size the Downloader lists (1000), so it does not read as still being copied.
	writeFileSync(join(dl, name, `${name}.mkv`), 'episode'.padEnd(1000, '.'));
	await fetch(`${qbit}/set?hash=${hashOf(name)}&progress=1&state=stalledUP&save_path=${encodeURIComponent(dl)}&files=${encodeURIComponent(`${name}/${name}.mkv`)}`);
	const r = row('Harbour.Lights.S02E01.720p');
	// A finished download leaves the Active tab for Done.
	await page.goto('/downloads?show=done');
	await expect(state(r)).toContainText('Done', { timeout: 30_000 });
});

// The imported episode shows its points against good enough on the title
// page's Library tab; on a phone they move into the row's meta line.
async function seasonTwo(p: Page, show: string) {
	await p.goto(show);
	await p.getByRole('tab', { name: 'Library' }).click();
	await p.locator('.main', { hasText: 'Season 2' }).click();
	return p.locator('.epr').filter({ hasText: 'Return of the Fog' });
}
test('the episode list shows points and filters to below good enough', async ({ browser }) => {
	await page.setViewportSize({ width: 1280, height: 900 });
	await page.goto('/library?kind=show');
	await page.getByRole('main').getByRole('link', { name: /Harbour Lights/ }).first().click();
	await expect(page.getByRole('heading', { level: 1 })).toContainText('Harbour Lights');
	const show = new URL(page.url()).pathname;
	const ep = await seasonTwo(page, show);
	await expect(ep.getByTestId('episode-points')).toHaveText(/Points\s*-?\d+(\/-?\d+)?/, { timeout: 30_000 });
	const filter = page.getByTestId('below-filter');
	if (await filter.isVisible()) {
		await filter.click();
		await expect(filter).toHaveAttribute('aria-pressed', 'true');
		await expect(ep).toBeVisible();
		await page.screenshot({ path: 'test-results/points-1280-filter.png' });
		await filter.click();
	}
	await page.screenshot({ path: 'test-results/points-1280.png' });
	const ctx = await browser.newContext({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });
	const phone = await ctx.newPage();
	await signIn(phone, owner());
	const pep = await seasonTwo(phone, show);
	await expect(pep.locator('[data-testid="episode-points"]')).toBeVisible({ timeout: 30_000 });
	await expect(pep.getByTestId('episode-points')).toBeHidden();
	await noSidewaysScroll(phone);
	await phone.screenshot({ path: 'test-results/points-390.png' });
	await ctx.close();
});

test('a pack whose files cannot be placed waits on Needs a decision as one card', async () => {
	// The pack reports a folder that is not here (a wrong path pair or mount):
	// neither file can be placed, so both episodes need a decision. Files missing
	// from a folder that is here only wait to arrive (#1330).
	const name = 'Moss.Parade.S01.1080p.WEB-DL.H264-HOLYARRS';
	const files = ['S01E01', 'S01E02'].map((e) => `${name}/Moss.Parade.${e}.1080p.WEB-DL.H264-HOLYARRS.mkv`).join('|');
	await fetch(`${qbit}/set?hash=${hashOf(name)}&progress=1&state=stalledUP&save_path=${encodeURIComponent(join(tmp, 'not-mounted'))}&files=${encodeURIComponent(files)}`);
	// The last test left the Done tab open: a pack that needs a decision is under Problems › Review.
	await page.goto('/downloads?show=problems.decide');
	const pack = row('Moss.Parade.S01.1080p');
	// The row says Review with what stopped it ("Review · import blocked · import failed: …").
	await expect(state(pack)).toContainText('Review', { timeout: 30_000 });
	await open(pack);
	// The choices are in the same panel; the panel stays open for the next test.
	const card = details().getByTestId('decision-pack');
	await expect(card).toContainText('2 of the 2 episodes in this download need a decision');
	await expect(card).toContainText('Season pack');
	// The pack's own Why? names the Release.
	await card.getByTestId('decision-why').first().click();
	await expect(card.getByTestId('decision-why-box').first()).toContainText('Release: Moss.Parade.S01.1080p.WEB-DL.H264-HOLYARRS');
	await expect(card.getByTestId('decision')).toHaveCount(2);
	await expect(card.getByTestId('decision').first()).toContainText('Moss Parade S01E01 Green Start');
	await card.getByTestId('decision').first().getByTestId('decision-why').click();
	await expect(card.getByTestId('decision').first().getByTestId('decision-why-box')).toContainText('The import could not finish on its own.');
	// A missing folder can be put right, so Import again leads; the rest is under More.
	await expect(card.getByTestId('decision-pack-fix')).toHaveText('Import again');
	await card.getByRole('button', { name: /^More/ }).first().click();
	for (const name of ['Search again for these episodes', 'Add the pack to Turned down', 'Stop looking for these episodes']) await expect(page.getByRole('menuitem', { name })).toBeVisible();
	await page.keyboard.press('Escape');
	await card.getByTestId('decision').first().getByRole('button', { name: /^More/ }).click();
	await expect(page.getByRole('menuitem', { name: 'Choose a release by hand' })).toHaveAttribute('href', /\/library\/\d+\?tab=library&pick=1#h-rel$/);
	await page.keyboard.press('Escape');
	await axe(page, 'needs a decision with a pack');
});

test('Needs a decision works from a phone', async ({ browser }) => {
	const ctx = await browser.newContext({ viewport: { width: 375, height: 812 }, isMobile: true, hasTouch: true });
	const phone = await ctx.newPage();
	await signIn(phone, owner());
	await phone.goto('/downloads?show=problems.decide');
	await phone.getByTestId('dl-list').locator('li').filter({ hasText: 'Moss Parade' }).getByTestId('dl-line').click();
	const sheet = phone.getByTestId('dl-panel');
	await expect(sheet.getByTestId('decision-pack')).toBeVisible();
	await noSidewaysScroll(phone);
	await axe(phone, 'needs a decision on a phone');
	await phone.goto('/downloads');
	// A phone row shows its short title (the release line is for wider screens).
	await expect(phone.getByTestId('dl-list').getByTestId('dl-line').first()).toBeVisible();
	await noSidewaysScroll(phone);
	await ctx.close();
});

test('one choice settles the whole pack: Add the pack to Turned down searches each episode again', async () => {
	const card = details().getByTestId('decision-pack');
	await card.getByRole('button', { name: /^More/ }).first().click();
	await page.getByRole('menuitem', { name: 'Add the pack to Turned down' }).click();
	await page.getByTestId('ask-yes').click();
	await expect(page.getByText('Searching again for these episodes')).toBeVisible();
	await expect(card).toHaveCount(0, { timeout: 30_000 });
	await page.goto('/library/turned-down');
	await expect(page.getByTestId('listed-release').filter({ hasText: 'Moss.Parade.S01.1080p' })).toBeVisible();
});

test('Settings > Naming and files shows the episode patterns with live examples', async () => {
	await page.goto('/settings/naming');
	await expect(page.getByRole('heading', { name: 'Show names' })).toBeVisible();
	const ex = page.getByTestId('episode-examples');
	await expect(ex).toContainText('Copper Valley (2025)/Season 1/Copper Valley - S01E02 - The Mill 1080p WEB.mkv');
	await expect(page.getByTestId('multi-style-example')).toContainText('S01E02-E03 - The Mill + Flood');
	// The season folder's word list holds the sorted words that pattern takes.
	await page.getByTestId('season-folder-pattern-help').click();
	for (const w of ['sort_title', 'title_year', 'sort_title_year']) await expect(page.locator('#show-names').getByRole('button', { name: `{${w}}` })).toBeVisible();
	await page.getByRole('textbox', { name: 'Episode file name pattern' }).fill('{title} {episode}');
	await expect(ex).toContainText('Copper Valley (2025)/Season 1/Copper Valley S01E02.mkv');
	await page.getByRole('textbox', { name: 'Episode file name pattern' }).fill('{title} {quality}');
	// The page shows one problem in one place (under Movie names); the examples point there.
	await expect(page.getByRole('alert').filter({ hasText: 'must hold {episode}' })).toBeVisible();
	await expect(ex).toContainText('See the error under Movie names');
	await page.getByRole('textbox', { name: 'Episode file name pattern' }).fill('{title} - {episode} - {episode_title} {quality}');
	await expect(ex).toContainText('Copper Valley - S01E02 - The Mill 1080p WEB.mkv');
	await axe(page, 'naming with shows');
});
