import { expect, test, type Page, type Route } from '@playwright/test';
import { owner, signIn } from '../helpers/helpers.ts';
import { api } from '../helpers/api.ts';

// A Library title opens from what HolyArrs stores while the metadata server is down, and fills in once it is back.

const tmdb = 900035;
const name = 'Marigold Bellows';

async function libraryMovie(page: Page): Promise<number> {
	const call = await api(page);
	const { titles } = (await (await call('GET', '/titles')).json()) as { titles: { id: number; name: string; kind: string }[] };
	const have = titles.find((x) => x.kind === 'movie' && x.name === name)?.id;
	if (have) return have;
	const added = await call('POST', '/titles', { id: `tmdb:${tmdb}`, search_on_add: false, keep_up_to_date: false, follow: false });
	expect(added.status(), await added.text()).toBe(201);
	return ((await added.json()) as { title: { id: number } }).title.id;
}

/** Answers the metadata calls as a server that is down until `up` is set. */
async function serverDown(page: Page) {
	const state = { up: false, asked: 0 };
	const answer = (r: Route) => {
		state.asked++;
		return state.up ? r.continue() : r.fulfill({ status: 503, json: { error: 'metadata server is down' } });
	};
	await page.route('**/api/v1/metadata/movie/**', answer);
	await page.route('**/api/v1/titles/lookup**', answer);
	await page.route('**/api/v1/metadata/health', (r) => (state.up ? r.continue() : r.fulfill({ json: { up: false } })));
	return state;
}

for (const width of [1280, 390]) {
	test(`a Library title opens while the metadata server is down and fills in when it is back (${width}px)`, async ({ page }) => {
		await page.setViewportSize({ width, height: width > 400 ? 900 : 844 });
		await signIn(page, owner());
		const id = await libraryMovie(page);
		const server = await serverDown(page);
		await page.goto(`/library/${id}`);
		await expect(page.getByTestId('title-detail')).toBeVisible({ timeout: 20_000 });
		await expect(page.getByRole('heading', { name })).toBeVisible();
		const line = page.getByTestId('details-offline');
		await expect(line).toBeVisible();
		await expect(line).toContainText('Metadata offline');
		await expect(page.getByText(/Could not load this/)).toHaveCount(0);
		// The Library tab (files, Versions) is still there.
		await expect(page.getByTestId('own-tabs')).toBeVisible();
		// The line fits the screen.
		const box = await line.boundingBox();
		expect(box && box.x + box.width).toBeLessThanOrEqual(width);
		if (process.env.SHOT_DIR) await page.screenshot({ path: `${process.env.SHOT_DIR}/after-${width}.png`, fullPage: false });
		// While down, the page does not ask over and over: nothing more in a quiet 5 s between health checks.
		await page.waitForTimeout(2_000);
		const settled = server.asked;
		await page.waitForTimeout(5_000);
		expect(server.asked - settled).toBeLessThanOrEqual(3);
		// The server comes back: the next health check (10 s while down) refills the page without a reload.
		await page.evaluate(() => ((window as unknown as { mark: boolean }).mark = true));
		server.up = true;
		await expect(line).toHaveCount(0, { timeout: 30_000 });
		await expect(page.getByRole('heading', { name })).toBeVisible();
		expect(await page.evaluate(() => (window as unknown as { mark?: boolean }).mark)).toBe(true);
	});
}

// Marigold Bellows leaves the Library again: the Requests specs ask for it as a movie not in the Library.
test.afterAll(async ({ browser }) => {
	const page = await browser.newPage();
	await signIn(page, owner());
	const call = await api(page);
	const { titles } = (await (await call('GET', '/titles')).json()) as { titles: { id: number; name: string; kind: string }[] };
	for (const t of titles.filter((x) => x.kind === 'movie' && x.name === name)) {
		expect((await call('POST', `/titles/${t.id}/delete`, { delete_files: true, never_add: false, apply: true })).ok()).toBe(true);
	}
	await page.close();
});
