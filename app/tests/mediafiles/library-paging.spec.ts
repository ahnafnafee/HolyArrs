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
