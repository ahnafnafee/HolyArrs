import { expect, test, type Page, type Route } from '@playwright/test';
import { owner, signIn } from '../helpers/helpers.ts';

// Check releases on a movie not in the Library: picking other Pick rules
// keeps the same window open, clears the old list, and the next check uses the
// new rules. A list for the old rules that answers late is dropped. The check
// calls are answered here, so no Source is needed.

test.describe.configure({ mode: 'serial' });

const release = (id: number, name: string) => ({
	id, name, size: 4_000_000_000, seeders: 40, peers: 50, protocol: 'torrent', state: 'found', found_by: 'search',
	source_id: 1, source_name: 'Lab Source', outcome: 'chosen', passed: true, rank: 1, points: 100,
	good_enough: true, needs_force: false, gate_skipped: false, reasons: [], created_at: new Date().toISOString()
});

async function openCheck(page: Page) {
	await signIn(page, owner());
	// Iron Lullaby is not in the Library when this runs (see movies.spec).
	await page.goto('/title/movie/900011');
	await page.getByRole('button', { name: 'More actions' }).click();
	await page.getByRole('menuitem', { name: 'Check releases' }).click();
	const sheet = page.getByRole('dialog', { name: 'Check releases' });
	await expect(sheet).toBeVisible();
	const rules = sheet.getByTestId('check-rules');
	const options = await rules.locator('option').evaluateAll((os) => os.map((o) => ({ v: (o as HTMLOptionElement).value, t: o.textContent ?? '' })));
	expect(options.length, 'the lab offers more than one Pick rules').toBeGreaterThan(1);
	// Mark the open window: a rebuilt window would not carry the mark.
	await sheet.evaluate((el) => ((el as HTMLElement).dataset.probe = 'same'));
	return { sheet, rules, options };
}

test('picking other Pick rules keeps the window open and clears the list', async ({ page }) => {
	const asked: number[] = [];
	await page.route('**/api/v1/releases/check', async (r: Route) => {
		asked.push(Number(JSON.parse(r.request().postData() ?? '{}').pick_rules_id));
		await r.fulfill({ json: { job_ids: [7000 + asked.length] } });
	});
	await page.route(/\/api\/v1\/releases\/check\/\d+$/, (r) => r.fulfill({ json: { releases: [release(1, 'Iron.Lullaby.2015.1080p.WEB-DL')], total: 1, limit: 100, offset: 0, running_job_ids: [] } }));
	const { sheet, rules, options } = await openCheck(page);

	await sheet.getByTestId('release-sheet-search').click();
	await expect(sheet.getByText('Iron.Lullaby.2015.1080p.WEB-DL')).toBeVisible();
	const first = asked[0];

	const other = options.find((o) => Number(o.v) !== first)!;
	await rules.selectOption(other.v);
	// Same window, still open, the new choice shown, the old list gone.
	await expect(sheet).toBeVisible();
	await expect(sheet).toHaveAttribute('data-probe', 'same');
	await expect(rules).toHaveValue(other.v);
	await expect(sheet.getByText('Iron.Lullaby.2015.1080p.WEB-DL')).toHaveCount(0);

	await sheet.getByTestId('release-sheet-search').click();
	await expect.poll(() => asked.length).toBe(2);
	expect(asked[1]).toBe(Number(other.v));
	await expect(sheet).toHaveAttribute('data-probe', 'same');
});

test('a list for the old Pick rules that answers late is dropped', async ({ page }) => {
	let letGo: () => void = () => {};
	const held = new Promise<void>((r) => (letGo = r));
	await page.route('**/api/v1/releases/check', (r) => r.fulfill({ json: { job_ids: [7101] } }));
	await page.route(/\/api\/v1\/releases\/check\/7101$/, async (r) => {
		await held;
		await r.fulfill({ json: { releases: [release(2, 'Iron.Lullaby.2015.OLD.RULES')], total: 1, limit: 100, offset: 0, running_job_ids: [] } }).catch(() => {});
	});
	const { sheet, rules, options } = await openCheck(page);
	const asked = page.waitForRequest(/\/api\/v1\/releases\/check\/7101$/);
	await sheet.getByTestId('release-sheet-search').click();
	await asked;
	const now = await rules.inputValue();
	await rules.selectOption(options.find((o) => o.v !== now)!.v);
	letGo();
	await page.waitForTimeout(1500);
	await expect(sheet).toHaveAttribute('data-probe', 'same');
	await expect(sheet.getByText('Iron.Lullaby.2015.OLD.RULES')).toHaveCount(0);
});

test('a check started just before other Pick rules are picked is not kept', async ({ page }) => {
	let letGo: () => void = () => {};
	const held = new Promise<void>((r) => (letGo = r));
	const asked: number[] = [];
	await page.route('**/api/v1/releases/check', async (r) => {
		const n = asked.push(Number(JSON.parse(r.request().postData() ?? '{}').pick_rules_id));
		if (n === 1) await held;
		await r.fulfill({ json: { job_ids: [7200 + n] } }).catch(() => {});
	});
	await page.route(/\/api\/v1\/releases\/check\/7201$/, (r) => r.fulfill({ json: { releases: [release(3, 'Iron.Lullaby.2015.STARTED.EARLY')], total: 1, limit: 100, offset: 0, running_job_ids: [] } }));
	await page.route(/\/api\/v1\/releases\/check\/7202$/, (r) => r.fulfill({ json: { releases: [release(4, 'Iron.Lullaby.2015.NEW.RULES')], total: 1, limit: 100, offset: 0, running_job_ids: [] } }));
	const { sheet, rules, options } = await openCheck(page);
	await sheet.getByTestId('release-sheet-search').click();
	await expect.poll(() => asked.length).toBe(1);
	const now = await rules.inputValue();
	const other = options.find((o) => o.v !== now)!.v;
	await rules.selectOption(other);
	letGo();
	await page.waitForTimeout(1500);
	await expect(sheet.getByText('Iron.Lullaby.2015.STARTED.EARLY')).toHaveCount(0);
	await sheet.getByTestId('release-sheet-search').click();
	await expect(sheet.getByText('Iron.Lullaby.2015.NEW.RULES')).toBeVisible();
	expect(asked[1]).toBe(Number(other));
	await expect(sheet).toHaveAttribute('data-probe', 'same');
});

test('a resolution filter the new list does not have is dropped', async ({ page }) => {
	const withRes = (id: number, name: string, resolution: number) => ({ ...release(id, name), read: { resolution } });
	let n = 0;
	await page.route('**/api/v1/releases/check', (r) => r.fulfill({ json: { job_ids: [7300 + ++n] } }));
	await page.route(/\/api\/v1\/releases\/check\/7301$/, (r) => r.fulfill({ json: { releases: [withRes(5, 'Iron.Lullaby.2015.2160p.UHD', 2160), withRes(6, 'Iron.Lullaby.2015.1080p.WEB', 1080)], total: 2, limit: 100, offset: 0, running_job_ids: [] } }));
	await page.route(/\/api\/v1\/releases\/check\/7302$/, (r) => r.fulfill({ json: { releases: [withRes(7, 'Iron.Lullaby.2015.1080p.BluRay', 1080)], total: 1, limit: 100, offset: 0, running_job_ids: [] } }));
	const { sheet, rules, options } = await openCheck(page);
	await sheet.getByTestId('release-sheet-search').click();
	await expect(sheet.getByText('Iron.Lullaby.2015.2160p.UHD')).toBeVisible();
	// The chips say what they filter, so they do not read as a second Pick rules choice (#1713).
	await expect(sheet.getByRole('group', { name: 'Resolution' }).getByText('Resolution', { exact: true })).toBeVisible();
	// Keep only the 2160p one with the resolution chip.
	const chips = sheet.locator('.rs-chips button');
	const uhd = chips.filter({ hasText: /4K|2160/i });
	await expect(uhd).toHaveCount(1);
	await uhd.click();
	await expect(sheet.getByText('Iron.Lullaby.2015.1080p.WEB')).toHaveCount(0);
	const now = await rules.inputValue();
	await rules.selectOption(options.find((o) => o.v !== now)!.v);
	await sheet.getByTestId('release-sheet-search').click();
	// Only 1080p came back: the 2160p filter must not hide it.
	await expect(sheet.getByText('Iron.Lullaby.2015.1080p.BluRay')).toBeVisible();
});
