// Explore with a filter: Back from a title returns to the same title, on a phone and on a computer.
import { expect, test } from '@playwright/test';
import { owner, signIn } from '../helpers/helpers.ts';

const card = (i: number) => ({ tmdb_id: String(9_900_000 + i), kind: 'movie', name: `Catalog film ${i}`, year: 2020, poster: null, in_library: false });

for (const [name, viewport] of [['phone', { width: 390, height: 844 }], ['computer', { width: 1280, height: 900 }]] as const) {
	test(`Back to a filtered Explore finds the same title (${name})`, async ({ page }) => {
		await page.setViewportSize(viewport);
		await signIn(page, owner());
		await page.route('**/api/v1/explore/catalog*', (r) => {
			const n = Number(new URL(r.request().url()).searchParams.get('page') ?? 1);
			return r.fulfill({ json: { items: Array.from({ length: 40 }, (_, i) => card((n - 1) * 40 + i)), next: n < 6 ? n + 1 : 0 } });
		});
		await page.goto('/explore?type=movie&sort=newest');
		const rows = page.getByTestId('catalog').locator('.grid > li');
		await expect(async () => {
			await page.evaluate(() => scrollTo(0, document.body.scrollHeight));
			expect(await rows.count()).toBe(240);
		}).toPass({ timeout: 20_000 });
		const spot = rows.nth(150);
		await spot.evaluate((e) => e.scrollIntoView({ block: 'center' }));
		await expect(spot).toBeInViewport();
		await page.waitForTimeout(500);
		const top = () => spot.evaluate((e) => e.getBoundingClientRect().top);
		const before = await top();
		await spot.getByRole('link').first().click();
		await expect(page).toHaveURL(/\/title\/movie\//);
		await page.goBack();
		await expect(rows).toHaveCount(240);
		await expect.poll(async () => Math.abs((await top()) - before)).toBeLessThan(40);
		// Still there once the rows off screen are left undrawn.
		await expect(page.getByTestId('catalog').locator('.grid.skip')).toHaveCount(1);
		await page.waitForTimeout(300);
		expect(Math.abs((await top()) - before)).toBeLessThan(40);
	});
}
