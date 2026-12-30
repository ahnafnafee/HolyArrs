import { expect, test } from '@playwright/test';
import { owner, signIn } from '../helpers/helpers.ts';

// History's weekly failed strip, read from faked Events only, so it needs nothing but the first run.
// A file smaller than its name said gets its own group; other rejections stay under the Pick rules group.

let id = 9000;
const at = new Date(Date.now() - 60 * 60 * 1000).toISOString();
const ev = (Kind: string, extra: Record<string, unknown> = {}) => ({ ID: id--, At: at, Kind, Summary: Kind, TitleID: 1, ...extra });
const download = (d: number) => [ev('download_finished', { DownloadID: d }), ev('download_sent', { DownloadID: d, Data: { release_id: d } })];
const rejected = (d: number, run: number, reason: string, SlotID = d) => ev('import_rejected', { DownloadID: d, SlotID, Summary: 'Import rejected: ' + reason, Data: { import_id: run, release_id: d, reason } });
const missing = 'episode not found in the download';

const events = [
	// A movie whose header shows a smaller picture than the Release name.
	rejected(11, 110, 'file is 1440p (2560x1440), the Release name said 2160p'), ...download(11),
	// The short form.
	rejected(12, 120, 'file is 720p, name said 1080p'), ...download(12),
	// A show pack: one episode smaller than its name, the others missing; the row counts once.
	rejected(13, 130, missing, 1), rejected(13, 130, 'file is 576p (720x436, shown as 1018x436), its file name said 1080p; as 720p web it is not allowed by the Pick rules "Import 4K"', 2), rejected(13, 130, missing, 3), ...download(13),
	// A pack with only missing episodes, and a file below the copy in place: both stay under the rules.
	rejected(14, 140, missing, 4), rejected(14, 140, missing, 5), ...download(14),
	rejected(15, 150, 'file is 1080p web, lower than the copy in place (2160p bluray)'), ...download(15),
	// A newer import failure wins over an older mismatch on the same download.
	ev('import_failed', { DownloadID: 16, Data: { reason: 'no space left' } }), rejected(16, 160, 'file is 720p, name said 1080p'), ...download(16)
];

test('the failed strip groups files that were not what the name said on their own', async ({ page }) => {
	await signIn(page, owner());
	await page.route('**/api/v1/events?*', (route) => route.fulfill({ json: { events, total: events.length } }));
	await page.goto('/downloads/history');
	const strip = page.getByTestId('history-failed');
	await expect(strip).toContainText('6 failed this week');
	await expect(strip.locator('.why')).toHaveText('Not what the name said 3 · No copy met your rules 2 · Import failed 1');

	// Show failed still lists the failed rows.
	await page.getByTestId('history-show-failed').click();
	await expect(page).toHaveURL(/step=failed/);
	await expect(page.getByTestId('history-show-failed')).toHaveCount(0);
	await expect(strip.locator('.why')).toHaveText('Not what the name said 3 · No copy met your rules 2 · Import failed 1');
	await expect(page.getByTestId('history-row').first()).toBeVisible();
});

test('a phone shows why the week failed, in full and without a sideways scroll', async ({ page }) => {
	await page.setViewportSize({ width: 390, height: 844 });
	await signIn(page, owner());
	await page.route('**/api/v1/events?*', (route) => route.fulfill({ json: { events, total: events.length } }));
	await page.goto('/downloads/history');
	const why = page.getByTestId('history-failed').locator('.why');
	await expect(why).toBeVisible();
	await expect(why).toContainText('Not what the name said 3');
	expect(await why.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
	expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
	await expect(page.getByTestId('history-show-failed')).toBeInViewport();
});
