import { expect, test, type Page } from '@playwright/test';
import { owner, signIn } from '../helpers/helpers.ts';

// A Downloads list over 100 rows draws only the rows near the screen. Its rows
// are not all one height, on a made-up list, and it must still scroll from end
// to end and then rest.

const view = (id: number, o: Record<string, unknown> = {}) => ({
	id, phase: 'paused', state: 'paused', label: 'Paused', text: '', progress: 0.4, speed: 0, active: false,
	name: `Plain.Release.${id}.1080p.WEB-DL`, title: `Plain Title ${id}`, year: 2024, kind: 'movie', version: 'Main',
	downloader: 'qBittorrent', downloader_kind: 'qbittorrent', protocol: 'torrent', size: 1000, updated_at: '2026-01-01T00:00:00Z', can_act: true, ...o
});

const sizes = [{ name: 'wide', width: 1280, height: 800 }, { name: 'phone', width: 390, height: 844 }];
const count = 200;
const lists = [
	// A line under a row that waits for disk space: taller on both widths.
	{ name: 'rows waiting for disk space', on: sizes, rows: () => Array.from({ length: count }, (_, i) => view(i + 1)), waits: Array.from({ length: count }, (_, i) => i + 1).filter((id) => id % 3 === 0) },
	// A version tag makes a phone row one pixel or more taller.
	{ name: 'rows with a version tag', on: sizes.slice(1), rows: () => Array.from({ length: count }, (_, i) => view(i + 1, i % 3 ? {} : { version: '4K HDR' })), waits: [] as number[] }
];

// Every row the same height, or every third one waiting for disk space.
async function openLong(page: Page, total: number, waiting = false) {
	await page.setViewportSize({ width: 1280, height: 800 });
	await signIn(page, owner());
	const downloads = Array.from({ length: total }, (_, i) => view(i + 1));
	const spaceWaits = downloads.filter((d) => waiting && d.id % 3 === 0).map((d) => ({ name: d.name, download_id: d.id, short: 5_000_000_000 }));
	await page.route('**/api/v1/downloads/view**', (route) => route.fulfill({ json: { downloads, clients: [], totals: { speed: 0, up_speed: 0 }, space_waits: spaceWaits } }));
	await page.route('**/api/v1/needs-decision', (route) => route.fulfill({ json: { items: [], count: 0 } }));
	await page.goto('/downloads');
	await expect(page.getByTestId('dl-table-row').first()).toBeVisible();
}

const rest = (page: Page) => page.waitForTimeout(250);
const jump = async (page: Page, at: number) => {
	await page.getByTestId('dl-listbox').evaluate((el, at) => (el.scrollTop = (el.scrollHeight - el.clientHeight) * at), at);
	await rest(page);
};

// The furthest a row on screen lands from where a scroll of `step` pixels upwards should put it.
async function driftScrollingUp(page: Page, steps: number, step = 300) {
	const box = page.getByTestId('dl-listbox');
	let worst = 0;
	for (let i = 0; i < steps; i++) {
		const mark = await box.evaluate((el) => {
			const top = el.getBoundingClientRect().top;
			const row = [...el.querySelectorAll<HTMLElement>('[data-testid="dl-table-row"]')].find((r) => r.getBoundingClientRect().top > top + 40)!;
			return { id: row.dataset.dlId!, y: row.getBoundingClientRect().top };
		});
		await box.evaluate((el, step) => (el.scrollTop -= step), step);
		await rest(page);
		const y = await box.evaluate((el, id) => el.querySelector(`[data-testid="dl-table-row"][data-dl-id="${id}"]`)?.getBoundingClientRect().top, mark.id);
		expect(y, `row ${mark.id} is still drawn after step ${i}`).toBeDefined();
		worst = Math.max(worst, Math.abs(y! - mark.y - step));
	}
	return worst;
}

const listHeight = (page: Page) => page.getByTestId('dl-list').evaluate((el) => (el as HTMLElement).offsetHeight);
const rowHeight = (page: Page) => page.getByTestId('dl-table-row').first().evaluate((el) => (el as HTMLElement).offsetHeight);

test('wide: equal rows keep their place and the list its full height', async ({ page }) => {
	test.setTimeout(60_000);
	await openLong(page, 2000);
	const h = await rowHeight(page);
	await jump(page, 0.5);
	expect(await driftScrollingUp(page, 6)).toBeLessThanOrEqual(2);
	expect(Math.abs((await listHeight(page)) - 2000 * h)).toBeLessThanOrEqual(5);
});

test('wide: a wider Poster column is counted for the whole list', async ({ page }) => {
	test.setTimeout(60_000);
	await openLong(page, 2000);
	const low = await rowHeight(page);
	const grip = page.locator('[data-grip="poster"]').first();
	await grip.dblclick();
	await grip.dblclick();
	await expect.poll(() => rowHeight(page)).toBeGreaterThan(low + 30);
	const h = await rowHeight(page);
	await jump(page, 0.5);
	expect(await driftScrollingUp(page, 6)).toBeLessThanOrEqual(2);
	expect(Math.abs((await listHeight(page)) - 2000 * h)).toBeLessThanOrEqual(5);
});

test('wide: scrolling up after a jump keeps the rows on screen in place', async ({ page }) => {
	test.setTimeout(60_000);
	await openLong(page, 400, true);
	await jump(page, 0.8);
	expect(await driftScrollingUp(page, 12)).toBeLessThanOrEqual(2);
});

for (const list of lists) {
	for (const size of list.on) {
		test(`${size.name}: a long list with ${list.name} scrolls from end to end`, async ({ page }) => {
			test.setTimeout(60_000);
			await page.setViewportSize(size);
			await signIn(page, owner());
			const spaceWaits = list.waits.map((id) => ({ name: `Plain.Release.${id}.1080p.WEB-DL`, download_id: id, short: 5_000_000_000 }));
			await page.route('**/api/v1/downloads/view**', (route) => route.fulfill({ json: { downloads: list.rows(), clients: [], totals: { speed: 0, up_speed: 0 }, space_waits: spaceWaits } }));
			await page.route('**/api/v1/needs-decision', (route) => route.fulfill({ json: { items: [], count: 0 } }));
			await page.goto('/downloads');
			const rows = page.getByTestId('dl-table-row');
			await expect(rows.first()).toBeVisible();
			const box = page.getByTestId('dl-listbox');

			// Scrolls a screen at a time; the drawn rows must cover what is in view all the way.
			const look = () => box.evaluate((el) => {
				const drawn = [...el.querySelectorAll<HTMLElement>('[data-testid="dl-table-row"]')];
				const view = el.getBoundingClientRect();
				const atEnd = el.scrollTop + el.clientHeight >= el.scrollHeight - 2;
				const short = !atEnd && drawn[drawn.length - 1].getBoundingClientRect().bottom < view.bottom - 1;
				const late = el.scrollTop > 0 && drawn[0].getBoundingClientRect().top > view.top + 60;
				return { ids: drawn.map((r) => r.dataset.dlId!), atEnd, gap: short || late };
			});
			const seen = new Set<string>();
			let atEnd = false;
			for (let i = 0; i < 80 && !atEnd; i++) {
				const now = await look();
				expect(now.gap, `a blank stretch at step ${i}`).toBe(false);
				now.ids.forEach((id) => seen.add(id));
				atEnd = now.atEnd;
				await box.evaluate((el) => (el.scrollTop += el.clientHeight * 0.7));
				await page.waitForTimeout(80);
			}
			expect(atEnd).toBe(true);
			expect(seen.size).toBe(count);

			// At rest the drawn rows stay the same.
			for (const at of [0.5, 0.33, 0]) {
				await box.evaluate((el, at) => (el.scrollTop = (el.scrollHeight - el.clientHeight) * at), at);
				await page.waitForTimeout(400);
				const first = await look();
				await page.waitForTimeout(400);
				expect((await look()).ids).toEqual(first.ids);
				expect(first.gap).toBe(false);
			}
			await expect(rows.first()).toHaveAttribute('data-dl-id', seen.values().next().value!);
		});
	}
}
