import { expect, test } from '@playwright/test';
import { owner, signIn } from '../helpers/helpers.ts';
import { movieGridFixture } from '../helpers/movie-grid.ts';

test('Movies jumps to an unloaded title and selects matches across pages', async ({ page }) => {
	await signIn(page, owner());
	const titles = Array.from({ length: 1024 }, (_, i) => ({
		id: i + 1, kind: 'movie', name: (i < 900 ? 'Amber ' : 'Zebra ') + String(i + 1).padStart(4, '0'),
		year: 2024, ids: {}, keep_up_to_date: true, why_added: 'by_hand', stage: 'released', gate_open: true,
		gate_reason: '', artwork: [], genres: [], versions: [{ id: i + 1, label: 'Main', main: true }], slots: []
	}));
	const reads: URL[] = [], full: URL[] = [];
	let changeView = false;
	await page.route('**/api/v1/library-folders', route => route.fulfill({json:{library_folders:[
		{id:10,kind:'movie',label:'Movies',path:'/movies'}, {id:20,kind:'movie',label:'Archive',path:'/archive'}
	]}}));
	await page.route('**/api/v1/library/grid?**', route => {
		const url = new URL(route.request().url());
		reads.push(url);
		if (changeView && url.searchParams.get('mode') === 'ids') {
			changeView = false;
			titles.splice(700);
			return route.fulfill({ status: 409, json: { error: 'grid order changed' } });
		}
		return route.fulfill({ json: movieGridFixture(url, titles) });
	});
	page.on('request', request => {
		const url = new URL(request.url());
		if (url.pathname.endsWith('/api/v1/titles') && url.searchParams.has('grid')) full.push(url);
	});
	await page.goto('/library?kind=movie&sort=name');
	await expect(page.locator('.library [data-title-id="1"]')).toBeVisible();
	await expect(page.locator('.library [data-title-id="901"]')).toHaveCount(0);
	const facetReads = () => reads.filter(url => url.searchParams.get('mode') === 'facets').length;
	await expect.poll(facetReads).toBe(1);
	const first = page.locator('.library [data-title-id="1"]');
	await first.focus();
	await first.press('End');
	const last = page.locator('.library [data-title-id="1024"]');
	await expect(last).toBeFocused();
	await last.press('Home');
	await expect(first).toBeFocused();
	await page.getByTestId('letter-rail').locator('[data-letter="Z"]').click();
	const zebra = page.locator('.library [data-title-id="901"]');
	await expect(zebra).toBeInViewport();
	expect(reads.some(url => url.searchParams.get('locate') === '901')).toBe(true);
	expect(facetReads()).toBe(1);
	changeView = true;
	await page.getByTestId('library-select').click();
	await page.getByTestId('select-bar').getByRole('button', { name: /select all/i }).click();
	await expect(page.getByTestId('select-delete')).toContainText('700');
	expect(reads.filter(url => url.searchParams.get('mode') === 'ids')).toHaveLength(2);
	const nearest = page.locator('.library [data-title-id="700"]');
	await expect(nearest).toBeInViewport();
	await nearest.click();
	await expect(page.getByTestId('select-delete')).toContainText('699');
	await page.goto('/library?kind=movie&q=Amber+0700');
	await expect(nearest).toBeVisible();
	expect(full).toEqual([]);
});

test('Movies reuses facets across sort changes and refetches on folder filter', async ({ page }) => {
	await signIn(page, owner());
	const titles = [
		{ id: 1, kind: 'movie', name: 'Amber Harbour', year: 2024, ids: {}, keep_up_to_date: true, why_added: 'by_hand', stage: 'released', gate_open: true, gate_reason: '', artwork: [], genres: [], versions: [{ id: 11, label: 'Main', main: true, library_folder_id: 10 }], slots: [] },
		{ id: 2, kind: 'movie', name: 'Night Market', year: 2023, ids: {}, keep_up_to_date: true, why_added: 'by_hand', stage: 'released', gate_open: true, gate_reason: '', artwork: [], genres: [], versions: [{ id: 21, label: 'Main', main: true, library_folder_id: 20 }], slots: [] },
		{ id: 3, kind: 'movie', name: 'Signal Hill', year: 2022, ids: {}, keep_up_to_date: true, why_added: 'by_hand', stage: 'released', gate_open: true, gate_reason: '', artwork: [], genres: [], versions: [{ id: 31, label: 'Main', main: true, library_folder_id: 10 }, { id: 32, label: 'Archive', main: false, library_folder_id: 20 }], slots: [] }
	];
	const reads: URL[] = [];
	await page.route('**/api/v1/library-folders', route => route.fulfill({ json: { library_folders: [
		{ id: 10, kind: 'movie', label: 'Movies', path: '/movies' },
		{ id: 20, kind: 'movie', label: 'Archive', path: '/archive' }
	] } }));
	await page.route('**/api/v1/library/grid?**', route => {
		const url = new URL(route.request().url());
		reads.push(url);
		return route.fulfill({ json: movieGridFixture(url, titles) });
	});
	const facetReads = () => reads.filter(url => url.searchParams.get('mode') === 'facets');
	await page.goto('/library?kind=movie&sort=name');
	await expect(page.locator('.library [data-title-id="1"]')).toBeVisible();
	await expect.poll(() => facetReads().length).toBe(1);
	expect(facetReads()[0].searchParams.has('sort')).toBe(false);
	expect(facetReads()[0].searchParams.has('dir')).toBe(false);

	await page.getByRole('button', { name: /Sort/ }).first().click();
	const added = page.getByRole('region', { name: 'Sort' }).getByRole('button', { name: /^Added/ });
	await added.click();
	await expect(added).toHaveAttribute('aria-pressed', 'true');
	await expect.poll(() => reads.some(url => url.searchParams.get('mode') !== 'facets' && url.searchParams.get('sort') === 'added')).toBe(true);
	await expect(page.locator('.library [data-title-id="1"]')).toBeVisible();
	expect(facetReads()).toHaveLength(1);

	await page.keyboard.press('Escape');
	await page.getByTestId('library-folder-row').getByRole('button', { name: /^Archive/ }).click();
	await expect(page).toHaveURL(/folder=20/);
	await expect.poll(() => facetReads().length).toBe(2);
	expect(facetReads()[1].searchParams.get('folder')).toBe('20');
	expect(facetReads()[1].searchParams.has('sort')).toBe(false);
	await expect(page.locator('.library [data-title-id="2"]')).toBeVisible();
});
