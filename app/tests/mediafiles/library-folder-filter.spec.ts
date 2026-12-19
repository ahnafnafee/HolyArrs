import { expect, test } from '@playwright/test';
import { movieGridFixture } from '../helpers/movie-grid.ts';
import { owner, signIn } from '../helpers/helpers.ts';

const title = (id: number, kind: string, name: string, folders: number[]) => ({
	id, kind, name, year: 2024, ids: {}, keep_up_to_date: true, why_added: 'by_hand',
	stage: 'released', gate_open: true, gate_reason: '', artwork: [], slots: [],
	versions: folders.map((folder, i) => ({ id: id * 10 + i, main: !i, label: `Version ${i + 1}`, library_folder_id: folder }))
});
const titles = [title(1, 'movie', 'Amber Harbour', [10, 10]), title(2, 'movie', 'Night Market', [20]), title(3, 'movie', 'Signal Hill', [10, 20]), title(4, 'movie', 'Unassigned', []), title(5, 'show', 'Cedar Park', [30]), title(6, 'show', 'Broad Street', [40]), title(7, 'artist', 'One Artist', [50]), title(8, 'artist', 'Two Artist', [60])];
const folders = [
	{ id: 10, kind: 'movie', label: 'Movies', path: '/movies' },
	{ id: 20, kind: 'movie', label: 'Anime movies', path: '/anime-movies' },
	{ id: 21, kind: 'movie', label: '', path: '/archive/' + 'a-very-long-library-folder-name-'.repeat(6) },
	{ id: 30, kind: 'show', label: 'Shows', path: '/shows' },
	{ id: 40, kind: 'show', label: 'Anime shows', path: '/anime-shows' },
	{ id: 50, kind: 'music', label: 'Music', path: '/music' },
	{ id: 60, kind: 'music', label: 'Lossless', path: '/lossless' }
];

test('folder choices count titles and survive reload, saved filters and kind changes', async ({ page }) => {
	test.setTimeout(120_000);
	let role = 'owner';
	let folderReads = 0;
	const errors: string[] = [];
	page.on('pageerror', (e) => errors.push(e.message));
	// The server sends a signed-out page load to /login, so sign in for real; the API answers below are this test's own.
	await signIn(page, owner());
	await page.route('**/api/v1/**', async (route) => {
		const path = new URL(route.request().url()).pathname.replace('/api/v1', '');
		if (path === '/library-folders') folderReads++;
		const answers: Record<string, unknown> = {
			'/library/grid': movieGridFixture(new URL(route.request().url()), titles),
			'/auth/me': { id: 1, name: 'Library tester', role, csrf: 'test', views: {} },
			'/my/profile': { display_name: 'Library tester', language: 'en' },
			'/parts': { parts: ['movies', 'shows', 'music'].map((part) => ({ part, on: true, state: 'running' })), screens: {}, safe_mode: false },
			'/titles': { titles }, '/library-folders': { library_folders: folders },
			'/collections': { collections: [] }, '/holding': { count: 0 },
			'/library/leaving-soon': { titles: [] }, '/library/watched-by-anyone': { enabled: false, titles: [] }
		};
		await route.fulfill(path in answers ? { json: answers[path] } : { status: 404, json: { error: 'not used by this test' } });
	});
	await page.route(/\/live(?:\?|$)/, (route) => route.abort());
	await page.goto('/library?kind=movie');
	const cards = page.locator('.library [data-title-id]');
	await expect(cards).toHaveCount(4, { timeout: 60_000 });
	// #1808: a shelf with more than one Library folder shows them as one row above the list, with counts; Sort & filter no longer repeats them.
	const group = page.getByTestId('library-folder-row');
	const openPanel = () => page.getByRole('button', { name: /Sort.*filter/i }).first().click();
	await expect(group.getByRole('button', { name: /^Any folder/ })).toHaveAttribute('aria-pressed', 'true');
	await expect(group.getByRole('button', { name: /^Movies/ })).toHaveText(/Movies\s*,?\s*2$/);
	await expect(group.getByRole('button', { name: /^Anime movies/ })).toHaveText(/Anime movies\s*,?\s*2$/);
	await group.getByRole('button', { name: /^Anime movies/ }).click();
	await expect(page).toHaveURL(/folder=20/);
	await expect(cards).toHaveCount(2);
	await expect(page.locator('.library [data-title-id="3"]')).toBeVisible();
	// The row is the folder's only chip: the active-filter row does not repeat it.
	await expect(page.getByRole('button', { name: /Remove.*Anime movies/ })).toHaveCount(0);
	await page.reload();
	await expect(cards).toHaveCount(2);
	await expect(group.getByRole('button', { name: /^Anime movies/ })).toHaveAttribute('aria-pressed', 'true');
	await page.screenshot({ path: test.info().outputPath('folder-row.png') });
	// A long folder name stays inside the screen; the row scrolls sideways, the page does not.
	expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
	const bounds = await group.boundingBox();
	expect(bounds!.x).toBeGreaterThanOrEqual(0);
	expect(bounds!.x + bounds!.width).toBeLessThanOrEqual(page.viewportSize()!.width);
	await openPanel();
	await expect(page.getByRole('group', { name: 'Library folder', exact: true }).and(page.locator('.sf-folders'))).toHaveCount(0);
	await page.getByRole('button', { name: 'Save this filter' }).first().click();
	const dialog = page.locator('dialog[open]').last();
	await dialog.getByRole('textbox').fill('Anime films');
	await dialog.getByRole('button', { name: /^Save/ }).last().click();
	await group.getByRole('button', { name: /^Movies/ }).click();
	await expect(page).toHaveURL(/folder=10/);
	await openPanel();
	await expect(page.getByRole('button', { name: 'Anime films', exact: true }).first()).toHaveAttribute('aria-pressed', 'false');
	await page.getByRole('button', { name: 'Anime films', exact: true }).first().click();
	await expect(page).toHaveURL(/folder=20/);
	await page.keyboard.press('Escape');
	// A second tap on the chosen folder shows every folder again.
	await group.getByRole('button', { name: /^Anime movies/ }).click();
	await expect(cards).toHaveCount(4);
	await expect(page).not.toHaveURL(/folder=/);
	await page.goto('/library?kind=show');
	await expect(group.getByRole('button', { name: /^Anime movies/ })).toHaveCount(0);
	await group.getByRole('button', { name: /^Anime shows/ }).click();
	await expect(cards).toHaveCount(1);
	await expect(page.locator('.library [data-title-id="6"]')).toBeVisible();
	await page.goto('/library?kind=artist');
	await group.getByRole('button', { name: /^Lossless/ }).click();
	await expect(cards).toHaveCount(1);
	await expect(page.locator('.library [data-title-id="8"]')).toBeVisible();
	// A link to a folder that is gone shows nothing, and Any folder brings the shelf back.
	await page.goto('/library?kind=movie&folder=999');
	await expect(cards).toHaveCount(0);
	await group.getByRole('button', { name: /^Any folder/ }).click();
	await expect(cards).toHaveCount(4);
	role = 'member';
	const before = folderReads;
	// A manager's filtered link opens the whole shelf for someone who cannot manage the Library.
	await page.goto('/library?kind=movie&folder=20');
	await expect(cards).toHaveCount(4);
	await expect(group).toHaveCount(0);
	await openPanel();
	await expect(page.getByRole('group', { name: 'Library folder', exact: true })).toHaveCount(0);
	expect(folderReads).toBe(before);
	expect(errors).toEqual([]);
});
