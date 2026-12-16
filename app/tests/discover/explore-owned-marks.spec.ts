import { expect, test, type APIResponse, type Browser, type Page } from '@playwright/test';
import { mkdirSync, rmSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { libraryTool, owner, signIn } from '../helpers/helpers.ts';
import { tmp } from '../helpers/data-folder.ts';

// #1396: a movie with its file reads "In your library" on Explore, by genre
// and on the main page, at desktop and phone width. The marks come from the
// light owned list (/titles/owned), whose word for a full title is "owned".

type Call = (method: 'GET' | 'POST' | 'PUT' | 'DELETE', path: string, data?: unknown) => Promise<APIResponse>;
const tinyPng = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==', 'base64');

async function api(page: Page): Promise<Call> {
	const me = (await (await page.request.get('/api/v1/auth/me')).json()) as { csrf: string };
	return (method, path, data) => page.request.fetch(`/api/v1${path}`, { method, data, headers: { 'X-CSRF-Token': me.csrf } });
}

/** ownedMovie puts Iron Lullaby in the Library and imports a file for it by hand; returns its Library id. */
async function ownedMovie(page: Page, call: Call): Promise<number> {
	const byHand = join(tmp, 'by-hand');
	const dir = join(byHand, 'iron-lullaby');
	rmSync(dir, { recursive: true, force: true });
	mkdirSync(dir, { recursive: true });
	const name = 'Iron.Lullaby.2015.1080p.WEB-DL.H264-LAB.mkv';
	writeFileSync(join(dir, name), 'stand-in video '.repeat(64));
	const now = (await (await call('GET', '/settings/import-folders')).json()) as { extra_folders?: string[] };
	if (!(now.extra_folders ?? []).includes(byHand)) expect((await call('PUT', '/settings/import-folders', { extra_folders: [...(now.extra_folders ?? []), byHand] })).ok()).toBe(true);
	const { titles } = (await (await call('GET', '/titles')).json()) as { titles: { id: number; name: string; kind: string }[] };
	for (const t of titles.filter((x) => x.kind === 'movie' && x.name === 'Iron Lullaby')) await call('POST', `/titles/${t.id}/delete`, { delete_files: true, never_add: false, apply: true });
	const added = await call('POST', '/titles', { id: 'tmdb:900011', search_on_add: false, keep_up_to_date: false, follow: false });
	expect(added.status(), await added.text()).toBe(201);
	const id = ((await added.json()) as { title: { id: number } }).title.id;

	await page.goto('/library');
	await libraryTool(page, 'Import files by hand');
	await page.getByLabel('Folder or file on the server').fill(dir);
	await page.getByRole('button', { name: 'Scan', exact: true }).click();
	const row = page.getByTestId('import-file').filter({ hasText: name });
	await expect(row.locator('.match')).toContainText('Iron Lullaby');
	const answer = page.waitForResponse((r) => r.request().method() === 'POST' && r.url().endsWith('/api/v1/manual-import'));
	await page.getByRole('button', { name: 'Import 1 file', exact: true }).click();
	const [res] = ((await (await answer).json()) as { results: { outcome: string; title_id?: number; error?: string }[] }).results;
	expect(res.outcome, res.error).toBe('placed');
	expect(res.title_id).toBe(id);
	return id;
}

function items(id: number) {
	return [
		{ tmdb_id: '900011', kind: 'movie', name: 'Iron Lullaby', year: 2015, poster: 'https://image.tmdb.org/t/p/w500/il.jpg', backdrop: 'https://image.tmdb.org/t/p/original/ilb.jpg', in_library: true, title_id: id },
		...Array.from({ length: 8 }, (_, i) => ({ tmdb_id: String(901000 + i), kind: 'movie', name: `Filler ${i}`, year: 2024, poster: `https://image.tmdb.org/t/p/w500/f${i}.jpg`, backdrop: `https://image.tmdb.org/t/p/original/fb${i}.jpg` }))
	];
}

/** marks opens Explore by genre and the main Movies tab and returns Iron Lullaby's mark on each. */
async function marks(browser: Browser, id: number, size: { width: number; height: number }) {
	const ctx = await browser.newContext({ viewport: size });
	const p = await ctx.newPage();
	await p.route('https://image.tmdb.org/**', (r) => r.fulfill({ body: tinyPng, contentType: 'image/png' }));
	await p.route('**/api/v1/artwork/tmdb/**', (r) => r.fulfill({ body: tinyPng, contentType: 'image/png' }));
	await p.route('**/api/v1/explore/head?**', (r) => r.fulfill({ json: { type: 'movies', building: false, seeds: 0, tail_cap: 0, tail_rows: 0, hero: [{ tmdb_id: '900099', kind: 'movie', name: 'Hero Movie', year: 2024, poster: 'https://image.tmdb.org/t/p/w500/h.jpg', backdrop: 'https://image.tmdb.org/t/p/original/hb.jpg' }], head: [{ id: 'row_movies', type: 'genre', title: 'Featured movies', items: items(id) }] } }));
	await p.route('**/api/v1/explore/genre?**', (r) => r.fulfill({ json: { type: 'movies', genre: { id: 28, name: 'Action', kind: 'movie' }, hero: [{ tmdb_id: '900098', kind: 'movie', name: 'Action Hero', year: 2024, poster: 'https://image.tmdb.org/t/p/w500/ah.jpg', backdrop: 'https://image.tmdb.org/t/p/original/ahb.jpg' }], rows: [{ id: 'action_picks', type: 'genre', title: 'Action picks', items: items(id) }] } }));
	// The fake TMDB movie has no genres, which sends Explore to the full list; real movies have them, so the light list stays. Keep the server's answer and add a real movie's genres.
	await p.route('**/api/v1/titles/owned', async (r) => {
		const res = await r.fetch();
		const body = (await res.json()) as { items: { genres?: string[] }[] };
		for (const it of body.items) it.genres = ['Action', 'Thriller'];
		return r.fulfill({ response: res, json: body });
	});
	await signIn(p, owner());
	await p.evaluate(() => localStorage.removeItem('holyarrs.explore.type'));
	const out: Record<string, { state: string | null; label: string | null }> = {};
	const read = async (where: string) => {
		const card = p.getByRole('main').getByRole('link', { name: /Iron Lullaby/ }).first();
		await expect(card).toBeVisible();
		const mark = p.getByRole('main').getByTestId('card-mark').first();
		await expect(mark).toBeVisible();
		out[where] = { state: await mark.getAttribute('data-state'), label: await mark.getAttribute('aria-label') };
	};
	await p.goto('/explore');
	await p.getByTestId('explore-type').getByRole('radio', { name: 'Movies' }).click();
	await expect(p).toHaveURL(/type=movies/);
	await read('main');
	await p.getByTestId('genre-picker').getByRole('button').first().click();
	await p.getByTestId('music-genre-tiles').getByRole('link', { name: 'Action', exact: true }).click();
	await expect(p).toHaveURL(/type=movies.*genre=28/);
	await read('genre');
	await ctx.close();
	return out;
}

// Iron Lullaby leaves the Library again: later specs (check releases, the downloaders) add it from Search.
test.afterAll(async ({ browser }) => {
	const page = await browser.newPage();
	await signIn(page, owner());
	const call = await api(page);
	const { titles } = (await (await call('GET', '/titles')).json()) as { titles: { id: number; name: string; kind: string }[] };
	for (const t of titles.filter((x) => x.kind === 'movie' && x.name === 'Iron Lullaby')) {
		expect((await call('POST', `/titles/${t.id}/delete`, { delete_files: true, never_add: false, apply: true })).ok()).toBe(true);
	}
	await page.close();
});

test('#1396: a movie with its file reads In your library on Explore by genre and on the main page, desktop and phone', async ({ page, browser }) => {
	await signIn(page, owner());
	const id = await ownedMovie(page, await api(page));
	const server = (await (await page.request.get('/api/v1/titles/owned')).json()) as { items: { id: number; state: string }[] };
	// The server's own word for a title with its file.
	expect(server.items.find((x) => x.id === id)?.state).toBe('owned');
	for (const size of [{ width: 1440, height: 900 }, { width: 390, height: 844 }]) {
		const got = await marks(browser, id, size);
		console.log(`#1396 ${size.width}px`, JSON.stringify(got));
		for (const where of ['genre', 'main'] as const) {
			expect(got[where].state, `${where} at ${size.width}px`).toBe('available');
			expect(got[where].label, `${where} at ${size.width}px`).toBe('In your library');
		}
	}
});
