import { expect, test, type Page } from '@playwright/test';
import { owner, signIn } from '../helpers/helpers.ts';
import { mdblistKey, mdblistPort, traktKey } from '../fakes/index.mjs';

// Outside lists settings against the fake TMDB and fake Trakt in fakes/.
// Runs after the movie tests, so the owner, the Movies folder and the TMDB
// key exist.
test.describe.configure({ mode: 'serial' });

let page: Page;

test.beforeAll(async ({ browser }) => {
	page = await (await browser.newContext()).newPage();
	await signIn(page, owner());
});

test('a TMDB list adds its movies by itself and skips the Never-add list', async () => {
	await page.goto('/settings');
	await page.getByTestId('settings-group').filter({ hasText: 'Connected Apps' }).click();
	await page.locator('main').getByRole('link', { name: /^Lists & Tracking/ }).first().click();
	await expect(page.getByRole('heading', { level: 1, name: 'Lists & Tracking' })).toBeVisible();
	await expect(page.getByText('No Outside lists', { exact: true })).toBeVisible();

	// Salt Choir must never be added.
	await page.getByLabel('TMDB number').fill('900005');
	await page.getByLabel('Name', { exact: true }).fill('Salt Choir');
	await page.getByLabel('Reason').fill('not for this house');
	await page.getByRole('button', { name: 'Add to the Never-add list' }).click();
	await expect(page.getByTestId('never-add')).toContainText('Salt Choir');

	await page.getByRole('button', { name: 'Add a list' }).first().click();
	await page.getByLabel('Name', { exact: true }).first().fill('Lab list');
	await page.getByLabel('Which list').fill('https://www.themoviedb.org/list/501-lab-list');
	await page.locator('form.sc-form').getByRole('button', { name: 'Save', exact: true }).click();
	const row = page.getByTestId('outside-list');
	await expect(row).toContainText('Lab list');
	await expect(row).toContainText('read every 12 hours');
	await expect(row.getByTestId('list-result')).toContainText('1 added', { timeout: 15_000 });
	await expect(row.getByTestId('list-result')).toContainText('1 on the Never-add list');

	await page.goto('/library');
	await expect(page.locator('[data-testid="library-card"], [data-testid="library-row"]', { hasText: 'Ember Road' })).toBeVisible();
	await expect(page.locator('[data-testid="library-card"], [data-testid="library-row"]', { hasText: 'Salt Choir' })).toHaveCount(0);
});

test('a Trakt list needs the Trakt key, then adds its movie', async () => {
	await page.goto('/settings/outside-lists');
	await page.getByRole('button', { name: 'Add a list' }).first().click();
	await page.getByLabel('Name', { exact: true }).first().fill('Trakt favourites');
	await page.getByLabel('Kind').selectOption('trakt_list');
	await expect(page.getByText('Add a Trakt key below first')).toBeVisible();
	await page.getByLabel('Which list').fill('lab/favourites');
	await page.locator('form.sc-form').getByRole('button', { name: 'Save', exact: true }).click();
	const row = page.getByTestId('outside-list').filter({ hasText: 'Trakt favourites' });
	await expect(row).toContainText('Trakt key', { timeout: 15_000 });

	await page.locator('#trakt-card').getByTestId('card-fold').click();
	await page.getByLabel('Paste the Trakt key').fill(traktKey);
	await page.locator('form').filter({ has: page.locator('#trakt') }).getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByText('Trakt key saved').first()).toBeVisible();
	await expect(page.locator('body')).not.toContainText(traktKey);
	await row.getByRole('button', { name: 'Read now' }).click();
	await expect(row.getByTestId('list-result')).toContainText('1 added', { timeout: 15_000 });
	await page.goto('/library');
	await expect(page.locator('[data-testid="library-card"], [data-testid="library-row"]', { hasText: 'Northern Kettle' })).toBeVisible();
});

test('an MDBList list adds its movie without a key, then reads through the API once a key is saved', async () => {
	const hits = async () => (await (await fetch(`http://127.0.0.1:${mdblistPort}/hits`)).json()) as { site: number; api: number };
	await page.goto('/settings/outside-lists');
	const card = page.locator('#mdblist-card');
	await expect(card).toContainText('Not set');
	await page.getByRole('button', { name: 'Add a list' }).first().click();
	await page.getByLabel('Name', { exact: true }).first().fill('MDB picks');
	await page.getByLabel('Kind').selectOption('mdblist_list');
	await page.getByLabel('Which list').fill('https://mdblist.com/lists/lab/mdb-picks');
	await page.locator('form.sc-form').getByRole('button', { name: 'Save', exact: true }).click();
	const row = page.getByTestId('outside-list').filter({ hasText: 'MDB picks' });
	await expect(row.getByTestId('list-result')).toContainText('1 added', { timeout: 15_000 });
	expect((await hits()).api).toBe(0);

	await card.getByTestId('card-fold').click();
	await card.getByLabel('Paste your MDBList API key').fill(mdblistKey);
	await card.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByText('MDBList key saved').first()).toBeVisible();
	await expect(card).toContainText('Saved');
	await expect(page.locator('body')).not.toContainText(mdblistKey);
	const before = await hits();
	await row.getByRole('button', { name: 'Read now' }).click();
	await expect(row.getByTestId('list-result')).toContainText('1 already in the Library', { timeout: 15_000 });
	const after = await hits();
	expect(after.api).toBeGreaterThan(before.api);
	expect(after.site).toBe(before.site);

	await card.getByRole('button', { name: 'Remove the key' }).click();
	await expect(card).toContainText('Not set');
	await page.goto('/library');
	await expect(page.locator('[data-testid="library-card"], [data-testid="library-row"]', { hasText: 'Hollow Barometer' })).toBeVisible();
});

test('change, turn off and remove a list; take a movie off the Never-add list', async () => {
	await page.goto('/settings/outside-lists');
	const row = page.getByTestId('outside-list').filter({ hasText: 'Lab list' });
	await row.getByRole('button', { name: 'Change' }).click();
	await page.getByLabel('Read every').fill('48');
	await page.getByRole('checkbox', { name: /^Read this list/ }).uncheck();
	await page.locator('form.sc-form').getByRole('button', { name: 'Save', exact: true }).click();
	await expect(row).toContainText('every 2 days');
	await expect(row).toContainText('Off');
	await expect(row.getByRole('button', { name: 'Read now' })).toBeDisabled();

	await row.getByRole('button', { name: 'Remove' }).click();
	await page.getByTestId('ask-yes').click();
	await expect(page.getByTestId('outside-list').filter({ hasText: 'Lab list' })).toHaveCount(0);

	await page.getByRole('button', { name: 'Take off Salt Choir' }).click();
	await expect(page.getByTestId('never-add')).toHaveCount(0);
});

test('a list can make Requests instead, without the Library choices', async () => {
	const shots = process.env.SHOTS_DIR;
	await page.goto('/settings/outside-lists');
	await page.getByRole('button', { name: 'Add a list' }).first().click();
	const form = page.locator('form.sc-form');
	await page.getByLabel('Name', { exact: true }).first().fill('Ask first');
	await page.getByLabel('Which list').fill('501');
	await expect(form.getByLabel('Library folder')).toBeVisible();
	if (shots) await page.screenshot({ path: `${shots}/off-desktop.png`, fullPage: true });
	await form.getByRole('checkbox', { name: /^Make Requests instead/ }).check();
	await expect(form.getByLabel('Library folder')).toBeHidden();
	await expect(form.getByRole('checkbox', { name: /^Search when added/ })).toBeHidden();
	if (shots) await form.screenshot({ path: `${shots}/on-desktop.png` });
	await page.setViewportSize({ width: 390, height: 844 });
	if (shots) await form.screenshot({ path: `${shots}/on-phone.png` });
	await page.setViewportSize({ width: 1280, height: 720 });
	await form.getByRole('button', { name: 'Save', exact: true }).click();
	const row = page.getByTestId('outside-list').filter({ hasText: 'Ask first' });
	await expect(row).toContainText('Requests');
	await expect(row.getByTestId('list-result')).toContainText('1 requested', { timeout: 15_000 });
	if (shots) await page.screenshot({ path: `${shots}/row-desktop.png` });
});

// Lists from plugins are held back: the kind shows only once turned on, and
// then offers the lists running plugins serve. The API is played here, so
// nothing is saved and the serial lists above are left alone.
test('a plugin list is offered only while turned on, and saves the picked list', async ({ browser }) => {
	const p = await (await browser.newContext()).newPage();
	await signIn(p, owner());
	await p.goto('/settings/outside-lists');
	await p.getByRole('button', { name: 'Add a list' }).first().click();
	await expect(p.getByLabel('Kind').locator('option', { hasText: 'From a plugin' })).toHaveCount(0);

	await p.route('**/api/v1/auth/me', async (route) => {
		const me = await (await route.fetch()).json();
		return route.fulfill({ json: { ...me, held: (me.held ?? []).filter((f: string) => f !== 'plugin_lists') } });
	});
	await p.route('**/api/v1/outside-lists/plugin-lists', (route) =>
		route.fulfill({ json: { lists: [{ plugin: 'mdblist', plugin_name: 'MDBList', ref: 'plugin://mdblist/ana/top', name: "Ana's top", title_kind: 'movie' }] } })
	);
	const sent: Record<string, unknown>[] = [];
	await p.route('**/api/v1/outside-lists', async (route) => {
		if (route.request().method() !== 'POST') return route.fallback();
		sent.push(route.request().postDataJSON());
		return route.fulfill({ status: 201, json: { id: 999, ...route.request().postDataJSON() } });
	});
	await p.reload();
	await p.getByRole('button', { name: 'Add a list' }).first().click();
	await p.getByLabel('Name', { exact: true }).first().fill('Ana via plugin');
	await p.getByLabel('Kind').selectOption('plugin_list');
	// Picking the plugin's list takes its kind: a movie list sets Adds back to movies.
	await p.getByLabel('Adds').selectOption('show');
	await p.getByLabel('Which list').selectOption('plugin://mdblist/ana/top');
	await expect(p.getByLabel('Adds')).toHaveValue('movie');
	await p.locator('form.sc-form').getByRole('button', { name: 'Save', exact: true }).click();
	await expect.poll(() => sent.length).toBe(1);
	expect(sent[0]).toMatchObject({ kind: 'plugin_list', ref: 'plugin://mdblist/ana/top', title_kind: 'movie' });
	await p.context().close();
});

// The Ask first list asked for Salt Choir and the owner's ask was approved: take
// the list off and Salt Choir out of the Library, as later specs (requests,
// settings, kid) need it never added.
test.afterAll(async () => {
	const me = (await (await page.request.get('/api/v1/auth/me')).json()) as { csrf: string };
	const headers = { 'X-CSRF-Token': me.csrf };
	await page.goto('/settings/outside-lists');
	const row = page.getByTestId('outside-list').filter({ hasText: 'Ask first' });
	if (await row.count()) {
		await row.getByRole('button', { name: 'Remove' }).click();
		await page.getByTestId('ask-yes').click();
		await expect(row).toHaveCount(0);
	}
	const { titles } = (await (await page.request.get('/api/v1/titles')).json()) as { titles: { id: number; name: string; kind: string }[] };
	for (const t of titles.filter((x) => x.kind === 'movie' && x.name === 'Salt Choir')) {
		const del = await page.request.post(`/api/v1/titles/${t.id}/delete`, { data: { delete_files: true, never_add: false, apply: true }, headers });
		expect(del.ok(), await del.text()).toBe(true);
	}
	const { asks } = (await (await page.request.get('/api/v1/asks')).json()) as { asks: { id: number; name: string }[] };
	const ids = asks.filter((a) => a.name === 'Salt Choir').map((a) => a.id);
	if (ids.length) {
		const gone = await page.request.post('/api/v1/asks/remove', { data: { ids }, headers });
		expect(gone.ok(), await gone.text()).toBe(true);
	}
});
