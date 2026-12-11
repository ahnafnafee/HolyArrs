import { expect, test } from '@playwright/test';
import { owner, signIn } from '../helpers/helpers.ts';
import { api } from '../helpers/api.ts';

// #1617: a show's settings change where its details come from. The save
// answer is stood in for, so the shared show keeps its source for later tests.

type Title = { id: number; kind: string; name: string; show?: Record<string, unknown> };

async function titles(page: import('@playwright/test').Page) {
	const call = await api(page);
	const { titles } = (await (await call('GET', '/titles')).json()) as { titles: Title[] };
	const show = titles.find((x) => x.kind === 'show');
	expect(show, 'an earlier project adds a show').toBeTruthy();
	return { call, show: show!, other: titles.find((x) => x.kind === 'movie') };
}

test('Details from: picking TVMaze saves details_source and shows it', async ({ page }) => {
	await signIn(page, owner());
	const { call, show } = await titles(page);
	let sent: Record<string, unknown> | null = null;
	await page.route(`**/api/v1/titles/${show.id}`, async (r) => {
		if (r.request().method() !== 'PUT') return r.fallback();
		sent = r.request().postDataJSON() as Record<string, unknown>;
		const real = (await (await call('GET', `/titles/${show.id}`)).json()) as Title;
		await r.fulfill({ json: { title: { ...real, show: { ...real.show, details_source: 'tvmaze' } }, changes: {} } });
	});

	await page.goto(`/library/${show.id}?tab=library`);
	const row = page.getByTestId('details-source-row');
	await row.getByRole('button', { name: 'Details from' }).click();
	await page.getByRole('menuitemradio', { name: 'TVMaze' }).or(page.getByRole('menuitem', { name: 'TVMaze' })).click();
	await expect.poll(() => sent).toEqual({ details_source: 'tvmaze' });
	await expect(row.getByRole('button')).toContainText('TVMaze');
});

test('Details from: a slow save does not land on the title opened meanwhile', async ({ page }) => {
	await signIn(page, owner());
	const { call, show, other } = await titles(page);
	expect(other?.kind, 'an earlier project adds a movie').toBe('movie');
	let release = () => {};
	const held = new Promise<void>((ok) => (release = ok));
	await page.route(`**/api/v1/titles/${show.id}`, async (r) => {
		if (r.request().method() !== 'PUT') return r.fallback();
		await held;
		const real = (await (await call('GET', `/titles/${show.id}`)).json()) as Title;
		await r.fulfill({ json: { title: { ...real, show: { ...real.show, details_source: 'tvmaze' } }, changes: {} } });
	});

	await page.goto(`/library/${show.id}?tab=library`);
	await page.getByTestId('details-source-row').getByRole('button', { name: 'Details from' }).click();
	const answered = page.waitForResponse((r) => r.url().endsWith(`/api/v1/titles/${show.id}`) && r.request().method() === 'PUT');
	await page.getByRole('menuitemradio', { name: 'TVMaze' }).or(page.getByRole('menuitem', { name: 'TVMaze' })).click();

	// Open the movie in the same page, then let the first save answer: each title gets its own page, so nothing lands on the movie.
	await page.evaluate((href) => {
		const a = document.createElement('a');
		a.href = href;
		document.body.append(a);
		a.click();
	}, `/library/${other!.id}?tab=library`);
	await expect(page).toHaveURL(new RegExp(`/library/${other!.id}`));
	await expect(page.getByTestId('lib-pane')).toBeVisible();
	release();
	await answered;
	await page.waitForTimeout(500);
	// The movie's settings stay the movie's: no show rows from the first title.
	await expect(page.getByTestId('lib-pane')).toBeVisible();
	await expect(page.getByTestId('details-source-row')).toHaveCount(0);
	await expect(page.getByTestId('season-packs-row')).toHaveCount(0);
});
