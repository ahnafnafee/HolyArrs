import { expect, test, type Page } from '@playwright/test';
import { join } from 'node:path';
import { signIn, setUpFresh } from '../helpers/helpers.ts';
import { dataDir } from '../helpers/data-folder.ts';

// Home's Requests tile. Without the personal view it is a count; with it, each
// of the person's own open requests shows a colour and a plain reason.
// Own fresh app: npx playwright test -c ../tests/setups/personal-requests.config.ts
// PERSONAL_SHOTS=<folder> saves the tile and Home at 1280 and 390.
test.describe.configure({ mode: 'serial' });

const tmp = dataDir('phone');
const pw = `e2e-${Math.random().toString(36).slice(2)}-pw`;
const owner = () => ({ name: 'luis', password: pw });

const who = { id: 1, name: 'luis' };
const base = { kind: 'movie', tmdb_id: '1', state_label: '', asked_by: who, asked_at: '2026-12-01T10:00:00Z', people: [], auto_approved: false, mine: true };
const asks = [
	{ ...base, id: 1, name: 'The Long Dark', state: 'approved', title_id: 11, step: { kind: 'downloading' } },
	{ ...base, id: 2, name: 'Quiet Harbour', state: 'asked' },
	{ ...base, id: 3, name: 'Midnight Run', state: 'approved', title_id: 12, step: { kind: 'waiting', failed: true, searched_at: '2026-12-14T10:00:00Z' } },
	{ ...base, id: 6, name: 'Spring Tide', state: 'approved', title_id: 14, step: { kind: 'not_out', out_at: '2027-03-05T00:00:00Z' } },
	{ ...base, id: 4, name: 'Old Gold', state: 'approved', title_id: 13, problem: 'It was deleted from the Library after it was approved.' },
	{ ...base, id: 5, name: 'Late Show', state: 'turned_down' }
];

async function mock(page: Page, personal: boolean) {
	await page.route('**/api/**/asks?mine=1', (r) => r.fulfill({ json: { asks, counts: { pending: 1, processing: 3, turned_down: 1 } } }));
	if (personal) {
		await page.route('**/api/**/home', async (r) => {
			const res = await r.fetch();
			await r.fulfill({ response: res, json: { ...(await res.json()), personal: true } });
		});
	}
}

test.beforeAll(async ({ browser }) => {
	test.setTimeout(240_000);
	const page = await browser.newPage();
	await setUpFresh(page, owner(), join(tmp, 'movies'), { invite: true });
	await page.context().close();
});

for (const [w, h] of [[1280, 900], [390, 844]] as const) {
	test(`requests tile, personal view off and on, ${w} wide`, async ({ page }) => {
		await page.setViewportSize({ width: w, height: h });
		await mock(page, false);
		await signIn(page, owner());
		await page.goto('/');
		const tile = page.locator('a.tile', { hasText: 'Your asks' });
		await expect(tile).toBeVisible();
		await expect(page.getByTestId('home-request-status')).toHaveCount(0);
		const dir = process.env.PERSONAL_SHOTS;
		if (dir) await page.screenshot({ path: join(dir, `before-${w}.png`) });

		await page.unrouteAll();
		await mock(page, true);
		await page.goto('/');
		const list = page.getByTestId('home-request-status');
		await expect(list).toBeVisible();
		// Red first, then yellow, then green; two requests and a count for the rest.
		const rows = list.locator('.req:not(.more)');
		await expect(rows).toHaveCount(2);
		await expect(rows.nth(0)).toHaveClass(/red/);
		await expect(list.locator('.more')).toContainText('+4 more');
		// Nothing spills out of the tile.
		const box = (await list.boundingBox())!;
		const outer = (await page.getByTestId('home-request-status').locator('xpath=ancestor::a[1]').boundingBox())!;
		expect(box.x + box.width).toBeLessThanOrEqual(outer.x + outer.width + 1);
		expect(box.y + box.height).toBeLessThanOrEqual(outer.y + outer.height + 1);
		if (dir) await page.screenshot({ path: join(dir, `after-${w}.png`) });
	});
}
