import { expect, test } from '@playwright/test';
import { movieGridFixture } from '../helpers/movie-grid.ts';
import { owner, signIn } from '../helpers/helpers.ts';

const film = (id: number, name: string, resolutions: number[]) => ({
	id, kind: 'movie', name, year: 2024, ids: { tmdb: String(id) }, keep_up_to_date: true,
	why_added: 'by_hand', stage: 'released', gate_open: true, gate_reason: '', artwork: [],
	versions: [{ id, label: 'Main', main: true }],
	slots: resolutions.map((resolution, i) => ({
		id: id * 10 + i, version: 'Main', version_id: id, state: 'in_library', state_label: 'In library',
		file: { ID: id * 10 + i, State: 'present', Quality: { resolution } }
	}))
});

const tvShow = (id: number, name: string, resolutions: number[]) => ({
	id, kind: 'show', name, year: 2024, ids: { tmdb: String(id) }, keep_up_to_date: true, why_added: 'by_hand', stage: 'released',
	artwork: [], versions: [{ id, label: 'Main', main: true }], slots: [], resolutions,
	show: { status: 'continuing', seasons: [{ number: 1, keep_up_to_date: true, aired: 2 }] }
});

const titles = [film(1, 'Amber Harbour', [720]), film(2, 'Cedar Park', [1080]), film(3, 'Night Market', [2160]), film(4, 'Signal Hill', [1080, 2160]), film(5, 'Missing Hills', []), tvShow(6, 'Harbour Lights', [720, 1080]), tvShow(7, 'Copper Coast', [2160])];

test.beforeEach(async ({ page }) => {
	// The server sends a signed-out page load to /login, so sign in for real; the API answers below are this test's own.
	await signIn(page, owner());
	await page.route('**/api/v1/**', async (route) => {
		const path = new URL(route.request().url()).pathname.replace('/api/v1', '');
		const answers: Record<string, unknown> = {
			'/library/grid': movieGridFixture(new URL(route.request().url()), titles),
			'/auth/me': { id: 1, name: 'Library tester', role: 'owner', csrf: 'test', views: {} },
			'/my/profile': { display_name: 'Library tester', language: 'en' },
			'/parts': { parts: ['movies', 'shows', 'music'].map((part) => ({ part, on: true, state: 'running' })), screens: {}, safe_mode: false },
			'/titles': { titles },
			'/collections': { collections: [] },
			'/holding': { count: 0 },
			'/library/leaving-soon': { titles: [] },
			'/library/watched-by-anyone': { enabled: false, titles: [] }
		};
		if (path in answers) await route.fulfill({ json: answers[path] });
		else await route.fulfill({ status: 404, json: { error: 'not used by this test' } });
	});
	await page.route(/\/live(?:\?|$)/, (route) => route.fulfill({ contentType: 'text/event-stream', body: '' }));
});

test('resolution filters count movies, survive reload and save with a filter', async ({ page }) => {
	test.setTimeout(90_000);
	await page.goto('/library?kind=movie');
	const cards = page.locator('.library [data-title-id]');
	await expect(cards).toHaveCount(5, { timeout: 60_000 });
	await page.getByRole('button', { name: /Sort.*filter/i }).first().click();
	const resolutions = page.getByRole('group', { name: 'Resolution', exact: true });
	await expect(resolutions.getByRole('button', { name: /^720p/ })).toHaveText(/720p\s*,\s*1$/);
	await expect(resolutions.getByRole('button', { name: /^1080p/ })).toHaveText(/1080p\s*,\s*2$/);
	await expect(resolutions.getByRole('button', { name: /^4K/ })).toHaveText(/4K\s*,\s*2$/);
	await resolutions.getByRole('button', { name: /^4K/ }).click();
	await expect(page).toHaveURL(/resolution=2160/);
	await expect(cards).toHaveCount(2);
	await expect(page.locator('.library [data-title-id="3"]')).toBeVisible();
	await expect(page.locator('.library [data-title-id="4"]')).toBeVisible();
	await page.reload();
	await expect(cards).toHaveCount(2);
	await page.getByRole('button', { name: /Sort.*filter/i }).first().click();
	await expect(resolutions.getByRole('button', { name: /^4K/ })).toHaveAttribute('aria-pressed', 'true');
	await resolutions.scrollIntoViewIfNeeded();
	await page.screenshot({ path: test.info().outputPath('resolution-filter.png') });
	await page.getByRole('button', { name: 'Save this filter' }).first().click();
	const dialog = page.locator('dialog[open]').last();
	await dialog.getByRole('textbox').fill('My 4K movies');
	await dialog.getByRole('button', { name: /^Save/ }).last().click();
	await page.getByRole('button', { name: /Sort.*filter/i }).first().click();
	await resolutions.getByRole('button', { name: /^1080p/ }).click();
	await expect(page).toHaveURL(/resolution=1080/);
	await expect(page.getByRole('button', { name: 'My 4K movies', exact: true }).first()).toHaveAttribute('aria-pressed', 'false');
	await page.getByRole('button', { name: 'My 4K movies', exact: true }).first().click();
	await expect(page).toHaveURL(/resolution=2160/);
	await expect(page.getByRole('button', { name: 'My 4K movies', exact: true }).first()).toHaveAttribute('aria-pressed', 'true');
	await expect(cards).toHaveCount(2);
	await resolutions.getByRole('button', { name: /^4K/ }).click();
	await expect(page).not.toHaveURL(/resolution=/);
	await expect(cards).toHaveCount(5);
	const bounds = await resolutions.boundingBox();
	expect(bounds).not.toBeNull();
	expect(bounds!.x).toBeGreaterThanOrEqual(0);
	expect(bounds!.x + bounds!.width).toBeLessThanOrEqual(page.viewportSize()!.width);
	await resolutions.getByRole('button', { name: /^720p/ }).click();
	await expect(cards).toHaveCount(1);
	await page.keyboard.press('Escape');
	await page.getByRole('button', { name: 'Remove 720p', exact: true }).click();
	await expect(page).not.toHaveURL(/resolution=/);
	await expect(cards).toHaveCount(5);
});

test('resolution filters count TV shows by the resolutions their episodes are at', async ({ page }) => {
	test.setTimeout(90_000);
	await page.goto('/library?kind=show');
	const cards = page.locator('.library [data-title-id]');
	await expect(cards).toHaveCount(2, { timeout: 60_000 });
	await page.getByRole('button', { name: /Sort.*filter/i }).first().click();
	const resolutions = page.getByRole('group', { name: 'Resolution', exact: true });
	await expect(resolutions.getByRole('button', { name: /^4K/ })).toHaveText(/4K\s*,\s*1$/);
	await expect(resolutions.getByRole('button', { name: /^1080p/ })).toHaveText(/1080p\s*,\s*1$/);
	await expect(resolutions.getByRole('button', { name: /^720p/ })).toHaveText(/720p\s*,\s*1$/);
	await resolutions.getByRole('button', { name: /^720p/ }).click();
	await expect(page).toHaveURL(/resolution=720/);
	await expect(cards).toHaveCount(1);
	await expect(page.locator('.library [data-title-id="6"]')).toBeVisible();
	await page.reload();
	await expect(cards).toHaveCount(1);
});
