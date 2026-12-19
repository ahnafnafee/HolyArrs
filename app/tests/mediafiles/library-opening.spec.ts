import { expect, test } from '@playwright/test';
import { movieGridFixture } from '../helpers/movie-grid.ts';
import { owner, signIn } from '../helpers/helpers.ts';

const movie = {
	id: 1, kind: 'movie', name: 'Amber Harbour', year: 2024, ids: { tmdb: '1' },
	keep_up_to_date: false, why_added: 'by_hand', stage: 'released', gate_open: true,
	gate_reason: '', artwork: [], genres: [], versions: [{ id: 1, label: 'Main', main: true, folder_path: '' }], slots: []
};
const show = { ...movie, id: 2, kind: 'show', name: 'Cedar Park', ids: { tmdb: '2' }, show: { seasons: [], episodes: 0, in_library: 0, missing: 0, downloading: 0, failed: 0 } };
const titles = [movie, show, { ...movie, id: 3, name: 'Night Market', ids: {} }, { ...show, id: 4, name: 'Signal Hill', ids: {} }];

test('account preference opens Library titles at management and keeps the filtered return link', async ({ page }) => {
	test.setTimeout(120_000);
	const saved: Record<string, unknown> = {};
	const errors: string[] = [];
	// The test's own page.goto can cut a page's navigation short, and browsers report a busy ResizeObserver; neither is a page fault.
	page.on('pageerror', (error) => { if (!/^navigation aborted$|^ResizeObserver loop/.test(error.message)) errors.push(error.message); });
	// The server sends a signed-out page load to /login, so sign in for real; the API answers below are this test's own.
	await signIn(page, owner());
	await page.route('**/api/v1/**', async (route) => {
		const path = new URL(route.request().url()).pathname.replace('/api/v1', '');
		if (path === '/my/views' && route.request().method() === 'PUT') Object.assign(saved, route.request().postDataJSON());
		const answers: Record<string, unknown> = {
			'/library/grid': movieGridFixture(new URL(route.request().url()), titles),
			'/auth/me': { id: 1, name: 'Library tester', role: 'owner', csrf: 'test', views: saved },
			'/my/profile': { display_name: 'Library tester', language: 'en' },
			'/my/views': saved,
			'/parts': { parts: ['movies', 'shows', 'music'].map((part) => ({ part, on: true, state: 'running' })), screens: {}, safe_mode: false },
			'/titles': { titles },
			...Object.fromEntries(titles.map((title) => [`/titles/${title.id}`, title])),
			'/titles/2/seasons': { seasons: [] },
			'/titles/4/seasons': { seasons: [] },
			'/metadata/movie/1': { ...movie, title: movie.name, overview: 'A quiet harbour.', runtime: 100, cast: [], similar: [] },
			'/metadata/show/2': { ...show, overview: 'A quiet park.', cast: [], similar: [] },
			'/collections': { collections: [] },
			'/holding': { count: 0 },
			'/events': { events: [], total: 0 },
			'/titles/3/releases': { releases: [], total: 0, running_job_ids: [] },
			'/library/leaving-soon': { titles: [] },
			'/library/watched-by-anyone': { enabled: false, titles: [] }
		};
		await route.fulfill(path in answers ? { json: answers[path] } : { status: 404, json: { error: 'not used by this test' } });
	});
	await page.route(/\/live(?:\?|$)/, (route) => route.abort());
	await page.goto('/settings/home-explore');
	const preference = page.getByRole('radiogroup', { name: 'Library titles open at', exact: true });
	const other = page.getByRole('radiogroup', { name: 'Other titles open at', exact: true });
	await expect(preference).toBeVisible({ timeout: 60_000 });
	// Defaults: the Library opens titles on their Library tab, every other page on Overview.
	await expect(preference.getByRole('radio', { name: 'Library', exact: true })).toHaveAttribute('aria-checked', 'true');
	await expect(other.getByRole('radio', { name: 'Overview', exact: true })).toHaveAttribute('aria-checked', 'true');
	await preference.getByRole('radio', { name: 'Overview', exact: true }).click();
	await expect.poll(() => saved['library.title.open']).toBe('overview');
	await preference.getByRole('radio', { name: 'Library', exact: true }).click();
	await expect.poll(() => saved['library.title.open']).toBe('library');
	await page.reload();
	await expect(preference.getByRole('radio', { name: 'Library', exact: true })).toHaveAttribute('aria-checked', 'true');
	await expect(page.locator('#hl')).toBeHidden();
	await preference.scrollIntoViewIfNeeded();
	const bounds = await preference.boundingBox();
	expect(bounds!.x).toBeGreaterThanOrEqual(0);
	expect(bounds!.x + bounds!.width).toBeLessThanOrEqual(page.viewportSize()!.width);
	await page.screenshot({ path: test.info().outputPath('opening-preference.png') });
	await page.goto('/library/1');
	await expect(page.getByRole('tab', { name: 'Overview', exact: true })).toHaveAttribute('aria-selected', 'true');
	await page.goto('/library?kind=movie&q=Amber');
	const card = page.locator('.library [data-title-id="1"]');
	await expect(card).toBeVisible();
	await card.getByRole('link').first().click();
	await expect(page).toHaveURL(/tab=library/);
	expect(new URL(page.url()).searchParams.get('returnTo')).toBe('/library?kind=movie&q=Amber');
	await expect(page.getByRole('tab', { name: 'Library', exact: true })).toHaveAttribute('aria-selected', 'true');
	await expect(page.getByTestId('lib-pane')).toBeVisible();
	await expect.poll(() => page.getByTestId('own-tabs').boundingBox().then((b) => b?.y)).toBeLessThan(180);
	await expect(page.locator('#hl')).toBeHidden();
	await page.screenshot({ path: test.info().outputPath('library-opening.png') });
	await page.getByRole('tab', { name: 'Overview', exact: true }).click();
	await expect(page).not.toHaveURL(/h-library|tab=library/);
	await page.getByRole('tab', { name: 'Library', exact: true }).click();
	await expect(page).toHaveURL(/tab=library/);
	await page.evaluate(() => window.scrollBy(0, 200));
	const position = await page.evaluate(() => window.scrollY);
	const backToLibrary = page.getByRole('link', { name: test.info().project.name === 'phone' ? 'Library' : 'Movies', exact: true }).first();
	await backToLibrary.click();
	await expect(page).toHaveURL(/\/library(?:\?|$)/);
	await page.goBack();
	await expect(page.getByTestId('lib-pane')).toBeVisible();
	await expect.poll(() => page.evaluate((y) => Math.abs(window.scrollY - y), position)).toBeLessThan(5);
	await page.reload();
	await expect(page.getByRole('tab', { name: 'Library', exact: true })).toHaveAttribute('aria-selected', 'true');
	await page.goBack();
	await expect(page).toHaveURL(/\/library\?kind=movie&q=Amber$/);
	await expect(card).toBeVisible();
	for (const title of titles.slice(1)) {
		await page.goto(`/library?kind=${title.kind}`);
		await page.locator(`.library [data-title-id="${title.id}"]`).getByRole('link').first().click();
		const section = page.getByTestId(title.id === 2 ? 'own-tabs' : 'title-library');
		await expect(section).toBeVisible();
		if (title.id === 2) await expect(section.getByRole('tab', { name: 'Library', exact: true })).toHaveAttribute('aria-selected', 'true');
		await expect.poll(() => section.evaluate((el) => el.getBoundingClientRect().top < 180 || window.scrollY + innerHeight >= document.documentElement.scrollHeight - 2)).toBe(true);
		await page.reload();
		await expect(section).toBeVisible();
		await expect.poll(() => section.evaluate((el) => el.getBoundingClientRect().top < 180 || window.scrollY + innerHeight >= document.documentElement.scrollHeight - 2)).toBe(true);
	}
	await page.goto('/settings/home-explore');
	await preference.getByRole('radio', { name: 'Overview', exact: true }).click();
	await expect.poll(() => saved['library.title.open']).toBe('overview');
	await page.goto('/library?kind=movie');
	await card.getByRole('link').first().click();
	await expect(page).not.toHaveURL(/tab=library/);
	await expect(page.getByRole('tab', { name: 'Overview', exact: true })).toHaveAttribute('aria-selected', 'true');
	// Other pages on the Library tab: a title opened without a tab in the address lands on its Library tab.
	await page.goto('/settings/home-explore');
	await other.getByRole('radio', { name: 'Library', exact: true }).click();
	await expect.poll(() => saved['title.open']).toBe('library');
	await page.goto('/library/1');
	await expect(page.getByRole('tab', { name: 'Library', exact: true })).toHaveAttribute('aria-selected', 'true');
	await expect.poll(() => page.getByTestId('own-tabs').boundingBox().then((b) => b?.y)).toBeLessThan(180);
	await page.getByRole('tab', { name: 'Overview', exact: true }).click();
	await expect(page).toHaveURL(/tab=overview/);
	await page.reload();
	await expect(page.getByRole('tab', { name: 'Overview', exact: true })).toHaveAttribute('aria-selected', 'true');
	expect(errors).toEqual([]);
});
