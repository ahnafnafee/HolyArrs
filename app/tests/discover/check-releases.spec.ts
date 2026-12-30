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

test("a row shown while the next check runs is picked from its own check", async ({ page }) => {
	let n = 0;
	let letGo: () => void = () => {};
	const held = new Promise<void>((r) => (letGo = r));
	const picks: { path: string; release_id: number }[] = [];
	await page.route('**/api/v1/releases/check', (r) => r.fulfill({ json: { job_ids: [7700 + ++n] } }));
	await page.route(/\/api\/v1\/releases\/check\/7701$/, (r) => r.fulfill({ json: { releases: [release(1, 'Iron.Lullaby.2015.OLD.ONE'), release(2, 'Iron.Lullaby.2015.OLD.TWO')], total: 2, limit: 100, offset: 0, running_job_ids: [] } }));
	await page.route(/\/api\/v1\/releases\/check\/7702$/, async (r) => {
		await held;
		await r.fulfill({ json: { releases: [release(1, 'Iron.Lullaby.2015.NEW.ONE')], total: 1, limit: 100, offset: 0, running_job_ids: [] } }).catch(() => {});
	});
	// The add and the pick are answered here, so the movie stays out of the Library.
	await page.route('**/api/v1/titles', (r) => r.fulfill({ json: { title: { id: 990011, kind: 'movie', name: 'Iron Lullaby' } } }));
	await page.route(/\/api\/v1\/releases\/check\/\d+\/pick$/, (r) => {
		picks.push({ path: new URL(r.request().url()).pathname, release_id: JSON.parse(r.request().postData() ?? '{}').release_id });
		return r.fulfill({ status: 410, json: { error: 'these results are no longer kept; check releases again' } });
	});
	await page.route(/\/api\/v1\/titles\/990011\/search$/, (r) => r.fulfill({ json: {} }));
	const { sheet } = await openCheck(page);
	await sheet.getByTestId('release-sheet-search').click();
	await expect(sheet.getByText('Iron.Lullaby.2015.OLD.TWO')).toBeVisible();
	const asked = page.waitForRequest(/\/api\/v1\/releases\/check\/7702$/);
	await sheet.getByRole('button', { name: 'Search again' }).click();
	await asked;
	// The new check has not listed yet: the old row's number is the old check's.
	await sheet.getByTestId('release').filter({ hasText: 'Iron.Lullaby.2015.OLD.TWO' }).getByRole('button', { name: 'Pick', exact: true }).click();
	await page.getByRole('button', { name: 'Add and choose a release' }).click();
	await expect.poll(() => picks.length).toBe(1);
	letGo();
	expect(picks).toEqual([{ path: '/api/v1/releases/check/7701/pick', release_id: 2 }]);
});

test("a checked release's files are read through its check", async ({ page }) => {
	const read: string[] = [];
	await page.route('**/api/v1/releases/check', (r) => r.fulfill({ json: { job_ids: [7401] } }));
	await page.route(/\/api\/v1\/releases\/check\/7401$/, (r) => r.fulfill({ json: { releases: [release(1, 'Iron.Lullaby.2015.1080p.WEB-DL')], total: 1, limit: 100, offset: 0, running_job_ids: [] } }));
	await page.route(/\/api\/v1\/(releases\/check\/\d+\/files\/\d+|release-files\/\d+)$/, (r) => {
		read.push(new URL(r.request().url()).pathname);
		return r.fulfill({ json: { files: [{ path: 'Iron.Lullaby.2015.1080p.WEB-DL.mkv', size: 4_000_000_000 }], total: 1 } });
	});
	const { sheet } = await openCheck(page);
	await sheet.getByTestId('release-sheet-search').click();
	await sheet.getByTestId('release-files').click();
	await expect(sheet.getByTestId('release-file-list')).toContainText('Iron.Lullaby.2015.1080p.WEB-DL.mkv');
	// The check numbers its releases from 1: a stored release with that id is another one.
	expect(read).toEqual(['/api/v1/releases/check/7401/files/1']);
});

test("a new check closes the old check's file list, and gone results say so", async ({ page }) => {
	let n = 0;
	await page.route('**/api/v1/releases/check', (r) => r.fulfill({ json: { job_ids: [7500 + ++n] } }));
	await page.route(/\/api\/v1\/releases\/check\/750\d$/, (r) => {
		const id = Number(new URL(r.request().url()).pathname.split('/').pop());
		return r.fulfill({ json: { releases: [release(1, `Iron.Lullaby.2015.CHECK${id}`)], total: 1, limit: 100, offset: 0, running_job_ids: [] } });
	});
	await page.route(/\/api\/v1\/releases\/check\/7501\/files\/1$/, (r) => r.fulfill({ json: { files: [{ path: 'first.mkv', size: 1 }], total: 1 } }));
	await page.route(/\/api\/v1\/releases\/check\/7502\/files\/1$/, (r) => r.fulfill({ status: 410, json: { error: 'these results are no longer kept; check releases again' } }));
	const { sheet } = await openCheck(page);
	await sheet.getByTestId('release-sheet-search').click();
	await expect(sheet.getByText('Iron.Lullaby.2015.CHECK7501')).toBeVisible();
	await sheet.getByTestId('release-files').click();
	await expect(sheet.getByTestId('release-file-list')).toContainText('first.mkv');

	await sheet.getByRole('button', { name: 'Search again' }).click();
	await expect(sheet.getByText('Iron.Lullaby.2015.CHECK7502')).toBeVisible();
	// The new row 1 is another release: its panel is closed, not stuck on loading.
	await expect(sheet.getByTestId('release-file-list')).toHaveCount(0);
	await expect(sheet.getByTestId('release-files')).toHaveAttribute('aria-expanded', 'false');
	await sheet.getByTestId('release-files').click();
	await expect(sheet.getByTestId('release-file-list')).toHaveText('these results are no longer kept; check releases again');
});

test("a row shown while the next check runs reads its own check's files", async ({ page }) => {
	let n = 0;
	let letGo: () => void = () => {};
	const held = new Promise<void>((r) => (letGo = r));
	const read: string[] = [];
	await page.route('**/api/v1/releases/check', (r) => r.fulfill({ json: { job_ids: [7600 + ++n] } }));
	await page.route(/\/api\/v1\/releases\/check\/7601$/, (r) => r.fulfill({ json: { releases: [release(1, 'Iron.Lullaby.2015.OLD.CHECK')], total: 1, limit: 100, offset: 0, running_job_ids: [] } }));
	await page.route(/\/api\/v1\/releases\/check\/7602$/, async (r) => {
		await held;
		await r.fulfill({ json: { releases: [release(1, 'Iron.Lullaby.2015.NEW.CHECK')], total: 1, limit: 100, offset: 0, running_job_ids: [] } }).catch(() => {});
	});
	await page.route(/\/api\/v1\/releases\/check\/760\d\/files\/1$/, (r) => {
		const path = new URL(r.request().url()).pathname;
		read.push(path);
		return r.fulfill({ json: { files: [{ path: path.includes('7601') ? 'old.mkv' : 'new.mkv', size: 1 }], total: 1 } });
	});
	const { sheet } = await openCheck(page);
	await sheet.getByTestId('release-sheet-search').click();
	await expect(sheet.getByText('Iron.Lullaby.2015.OLD.CHECK')).toBeVisible();
	const asked = page.waitForRequest(/\/api\/v1\/releases\/check\/7602$/);
	await sheet.getByRole('button', { name: 'Search again' }).click();
	await asked;
	// The new check has not listed yet: the old row's files are the old check's.
	await sheet.getByTestId('release-files').click();
	await expect(sheet.getByTestId('release-file-list')).toContainText('old.mkv');
	letGo();
	await expect(sheet.getByText('Iron.Lullaby.2015.NEW.CHECK')).toBeVisible();
	await expect(sheet.getByTestId('release-file-list')).toHaveCount(0);
	await sheet.getByTestId('release-files').click();
	await expect(sheet.getByTestId('release-file-list')).toContainText('new.mkv');
	expect(read).toEqual(['/api/v1/releases/check/7601/files/1', '/api/v1/releases/check/7602/files/1']);
});

test('a question or opened reasons on one release do not move to the next check', async ({ page }) => {
	const refused = { passed: false, needs_force: true, outcome: 'refused', reasons: ['first', 'second', 'third'].map((text) => ({ effect: 'fail', text })) };
	let n = 0;
	await page.route('**/api/v1/releases/check', (r) => r.fulfill({ json: { job_ids: [7800 + ++n] } }));
	await page.route(/\/api\/v1\/releases\/check\/7801$/, (r) => r.fulfill({ json: { releases: [{ ...release(1, 'Iron.Lullaby.2015.OLD.CAM'), ...refused }, { ...release(2, 'Iron.Lullaby.2015.OLD.WHY'), ...refused }], total: 2, limit: 100, offset: 0, running_job_ids: [] } }));
	await page.route(/\/api\/v1\/releases\/check\/7802$/, (r) => r.fulfill({ json: { releases: [{ ...release(1, 'Iron.Lullaby.2015.NEW.CAM'), ...refused }, { ...release(2, 'Iron.Lullaby.2015.NEW.WHY'), ...refused }], total: 2, limit: 100, offset: 0, running_job_ids: [] } }));
	const { sheet } = await openCheck(page);
	const row = (name: string) => sheet.getByTestId('release').filter({ hasText: `Iron.Lullaby.2015.${name}` });
	await sheet.getByTestId('release-sheet-search').click();
	await sheet.getByRole('tab', { name: /^All/ }).click();
	await row('OLD.CAM').getByRole('button', { name: 'Pick', exact: true }).click();
	await expect(row('OLD.CAM').getByRole('button', { name: 'Pick anyway' })).toBeVisible();
	await row('OLD.WHY').getByRole('button', { name: 'All 3 reasons' }).click();
	await expect(row('OLD.WHY').getByRole('button', { name: 'Fewer reasons' })).toBeVisible();

	await sheet.getByRole('button', { name: 'Search again' }).click();
	// The new rows have the old rows' numbers, but nobody clicked these releases yet: a refused one asks first again.
	await expect(row('NEW.CAM').getByRole('button', { name: 'Pick', exact: true })).toBeVisible();
	await expect(sheet.getByText('This one broke the rules above')).toHaveCount(0);
	await expect(row('NEW.WHY').getByRole('button', { name: 'All 3 reasons' })).toBeVisible();
});
