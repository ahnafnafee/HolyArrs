import { expect, test, type Page } from '@playwright/test';
import { owner, signIn } from '../helpers/helpers.ts';

// With nothing on or after today, the Calendar opens at the end of the list,
// says so there, and Today scrolls back to it.

/** pastOnly answers the Calendar with one episode every ten days, all before today. */
async function pastOnly(page: Page) {
	const dates = Array.from({ length: 20 }, (_, i) => {
		const day = new Date(Date.now() - (i + 1) * 10 * 86_400_000).toISOString().slice(0, 10);
		return { title_id: 1, name: 'Old Show', kind: 'episode', date: `${day}T00:00:00Z`, air_day: day, item_id: i + 1, season: 1, episode: 20 - i };
	});
	await page.route(/\/api\/v1\/calendar\?/, (r) => r.fulfill({ json: { dates, my_follows: 0, people: 1 } }));
	await page.route(/\/api\/v1\/titles\?brief=1/, (r) => r.fulfill({ json: { titles: [{ id: 1, kind: 'show', name: 'Old Show' }] } }));
}

for (const size of [
	{ name: 'desktop', width: 1280, height: 800 },
	{ name: 'phone', width: 390, height: 844 }
]) {
	for (const view of ['cards', 'list']) {
		test(`${size.name} ${view}: Today goes to the end of a list with nothing from today on`, async ({ page }) => {
			await page.setViewportSize(size);
			await signIn(page, owner());
			await pastOnly(page);
			await page.goto(`/calendar?view=${view}`);
			const note = page.getByTestId('cal-nothing-ahead');
			await expect(note).toHaveText('Nothing from today on');
			await expect(note).toBeInViewport();
			const today = page.getByTestId('cal-today').filter({ visible: true });
			await expect(today).toHaveCount(0);

			// Part way up: a phone keeps Today in the slim bar, which hides at the very top.
			await page.mouse.wheel(0, -600);
			await expect(note).not.toBeInViewport();
			await today.first().click();
			await expect(note).toBeInViewport();
			await expect(today).toHaveCount(0);
			await page.screenshot({ path: `test-results/929-${size.name}-${view}.png` });

			if (size.name === 'phone') {
				// The day sheet's Today does the same from the very top.
				await page.mouse.wheel(0, -100_000);
				await expect(note).not.toBeInViewport();
				await page.getByRole('button', { name: 'Pick a day', exact: true }).first().click();
				await page.getByRole('dialog').getByRole('button', { name: 'Today', exact: true }).click();
				await page.keyboard.press('Escape');
				await expect(note).toBeInViewport();
			}
		});
	}
}

// Loading more dates must not read the whole Library again: one read per visit. The server
// answers the list with no-cache, as the real one does, so the shared copy is not kept.
test('the Library titles are read once while the Calendar loads more dates', async ({ page }) => {
	await signIn(page, owner());
	let reads = 0;
	const ranges = new Set<string>();
	await page.route(/\/api\/v1\/calendar\?/, (r) => (ranges.add(new URL(r.request().url()).search), r.fulfill({ json: { dates: [], my_follows: 0, people: 1 } })));
	await page.route(/\/api\/v1\/titles\?brief=1/, (r) => (reads++, r.fulfill({ headers: { 'Cache-Control': 'private, no-cache' }, json: { titles: [{ id: 1, kind: 'show', name: 'Old Show' }] } })));
	await page.goto('/calendar?view=cards');
	await expect.poll(() => ranges.size).toBeGreaterThan(2);
	await page.waitForTimeout(1500);
	expect(reads).toBe(1);
});
