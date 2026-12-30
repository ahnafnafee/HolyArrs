import AxeBuilder from '@axe-core/playwright';
import { devices, expect, test, type Page } from '@playwright/test';
import { noSidewaysScroll, owner, signIn, openAdvanced, addFromSearch } from '../helpers/helpers.ts';
import { createServer } from 'node:net';
import { movieReleaseHash, qbitPort, sabKey, sabPort } from '../fakes/index.mjs';

// A port nothing listens on right now: taken from the system, then let go (a fixed number can belong to another app).
async function closedPort(): Promise<number> {
	const s = createServer();
	await new Promise<void>((ok) => s.listen(0, '127.0.0.1', ok));
	const port = (s.address() as { port: number }).port;
	await new Promise((ok) => s.close(ok));
	return port;
}

// Settings > Downloaders against the fake qBittorrent and SABnzbd in
// fakes/, then a movie whose download is marked failed: the next
// Release is sent by itself. Runs after search.spec.ts (the Lab Torznab
// Source is there).
test.describe.configure({ mode: 'serial' });

let page: Page;
const qbit = `http://127.0.0.1:${qbitPort}`;

test.beforeAll(async ({ browser }) => {
	page = await (await browser.newContext()).newPage();
	await signIn(page, owner());
});

const row = (name: string) => page.getByTestId('downloader').filter({ hasText: name });
// Iron Lullaby's page, once it is in the Library (the tags test tags it through the API).
let ironPage = '';

async function addDownloader(kind: 'qBittorrent' | 'SABnzbd', name: string, url: string, secret = '', category = '') {
	await page.getByRole('button', { name: 'Add a Downloader' }).first().click();
	await page.getByRole('radio', { name: new RegExp(kind) }).check();
	await page.getByLabel('Name', { exact: true }).fill(name);
	await page.getByLabel('Address', { exact: true }).fill(url);
	// SABnzbd and qBittorrent (its default way in) both take an API key.
	if (secret) await page.getByRole('textbox', { name: 'API key', exact: true }).fill(secret);
	if (category) await page.getByLabel('Category', { exact: true }).fill(category);
	await page.locator('form.sc-form').first().getByRole('button', { name: 'Save', exact: true }).click();
}

test('a SABnzbd is added and tested, a wrong key is said in plain words, it pauses and resumes', async () => {
	await page.goto('/settings/downloaders');
	await expect(page.getByRole('heading', { level: 1, name: 'Downloaders' })).toBeVisible();

	await addDownloader('SABnzbd', 'Lab SABnzbd', `http://127.0.0.1:${sabPort}`, sabKey, 'movies');
	const r = row('Lab SABnzbd');
	await expect(r.getByTestId('downloader-version')).toHaveText('SABnzbd v5.1.3');
	await expect(r.getByTestId('downloader-state')).toHaveText('Working');
	await expect(r).toContainText('Usenet');
	await expect(r).not.toContainText(sabKey);

	// A wrong key.
	await r.hover(); // row buttons show on hover
	await r.getByRole('button', { name: 'Change' }).click();
	await page.getByLabel('API key', { exact: true }).fill('not-the-key');
	await page.locator('form.sc-form').first().getByRole('button', { name: 'Save', exact: true }).click();
	await expect(r.getByTestId('downloader-test')).toContainText('Key or password refused');
	await expect(r.getByTestId('downloader-state')).toHaveText('Sign-in refused');

	// A category SABnzbd does not have.
	await r.hover(); // row buttons show on hover
	await r.getByRole('button', { name: 'Change' }).click();
	await page.getByLabel('API key', { exact: true }).fill(sabKey);
	await page.getByLabel('Category', { exact: true }).fill('holyarrs');
	await page.locator('form.sc-form').first().getByRole('button', { name: 'Save', exact: true }).click();
	await expect(r.getByTestId('downloader-test')).toContainText('Category missing');
	await r.hover(); // row buttons show on hover
	await r.getByRole('button', { name: 'Change' }).click();
	await page.getByLabel('Category', { exact: true }).fill('movies');
	await page.locator('form.sc-form').first().getByRole('button', { name: 'Save', exact: true }).click();
	await expect(r.getByTestId('downloader-state')).toHaveText('Working');

	// A name with nothing behind its port: the line shows what the name turned into and links to the fix.
	await r.hover(); // row buttons show on hover
	await r.getByRole('button', { name: 'Change' }).click();
	const shut = await closedPort();
	await page.getByLabel('Address', { exact: true }).fill(`http://localhost:${shut}`);
	await page.getByLabel('API key', { exact: true }).fill(sabKey);
	await page.locator('form.sc-form').first().getByRole('button', { name: 'Save', exact: true }).click();
	await expect(r.getByTestId('downloader-test')).toContainText(new RegExp(`localhost → \\S+ → refused on port ${shut}\\. The name works`));
	await expect(r.getByTestId('connect-help')).toHaveAttribute('href', /docs\.holyarrs\.com\/start\/connect\/#if-it-does-not-work:~:text=Not%20answering$/);
	await r.hover(); // row buttons show on hover
	await r.getByRole('button', { name: 'Change' }).click();
	await page.getByLabel('Address', { exact: true }).fill(`http://127.0.0.1:${sabPort}`);
	await page.getByLabel('API key', { exact: true }).fill(sabKey);
	await page.locator('form.sc-form').first().getByRole('button', { name: 'Save', exact: true }).click();
	await expect(r.getByTestId('downloader-state')).toHaveText('Working');

	await r.getByRole('button', { name: 'Pause' }).click();
	await expect(r.getByTestId('downloader-state')).toHaveText('Paused');
	await expect(r.getByTestId('downloader-text')).toContainText('Paused by you');
	await r.getByRole('button', { name: 'Resume' }).click();
	await expect(r.getByTestId('downloader-state')).toHaveText('Working');
});

// The two stall fields and Save, on a fresh load of the page with Advanced open. The card shows
// once the settings load, so it is waited for before Advanced is opened.
async function stallFields() {
	await page.goto('/settings/download-handling');
	await expect(page.locator('#wrong-card details.advanced > summary')).toBeVisible();
	await openAdvanced(page.locator('#wrong-card'));
	return {
		stalled: page.getByLabel('Stalled after'),
		tryNext: page.getByLabel('Try the next Release after'),
		save: page.getByTestId('savebar').getByRole('button', { name: 'Save' }),
		saved: page.getByText('Downloader settings saved')
	};
}

test('the settings for downloads that go wrong are saved and checked', async () => {
	let { stalled, tryNext, save, saved } = await stallFields();
	await expect(stalled).toHaveValue('6');
	await expect(tryNext).toHaveValue('24');
	await stalled.fill('8');
	await tryNext.fill('4');
	await save.click();
	await expect(page.getByRole('alert')).toContainText('no sooner than it counts as stalled');
	// The refusal sits on the field that has to change, and the cursor goes there.
	const error = page.locator('#st-act-error');
	await expect(error).toContainText('no sooner than it counts as stalled');
	await expect(tryNext).toBeFocused();
	await expect(tryNext).toHaveAttribute('aria-invalid', 'true');
	// With Advanced closed, a refused save opens it again so the field and its message show.
	const advanced = page.locator('#wrong-card details.advanced');
	await advanced.evaluate((d) => ((d as HTMLDetailsElement).open = false));
	await save.click();
	await expect(advanced).toHaveAttribute('open', '');
	await expect(tryNext).toBeFocused();
	// Discard puts the saved values back and takes the message away; so does editing the field.
	await page.getByTestId('savebar').getByRole('button', { name: 'Discard' }).click();
	await expect(error).toHaveCount(0);
	await expect(tryNext).toHaveValue('24');
	await stalled.fill('8');
	await tryNext.fill('4');
	await save.click();
	await expect(error).toContainText('no sooner than it counts as stalled');
	await tryNext.fill('30');
	await expect(error).toHaveCount(0);
	await save.click();
	await expect(saved).toBeVisible();
	({ stalled, tryNext, save, saved } = await stallFields());
	await expect(stalled).toHaveValue('8');
	await stalled.fill('6');
	await tryNext.fill('24');
	await save.click();
	await expect(saved).toBeVisible();
});

test('a higher Stalled after raises Try the next Release after on save, when that one was left as it was', async () => {
	let { stalled, tryNext, save, saved } = await stallFields();
	await stalled.fill('1');
	await tryNext.fill('1');
	await save.click();
	await expect(saved).toBeVisible();
	({ stalled, tryNext, save, saved } = await stallFields());
	await expect(stalled).toHaveValue('1');
	await expect(tryNext).toHaveValue('1');
	// Both at 1: a higher Stalled after used to be refused until the other field went up by hand.
	// Now the other field follows as it is typed, before Save, and comes back down with it.
	await stalled.fill('3');
	await expect(tryNext).toHaveValue('3');
	await stalled.fill('2');
	await expect(tryNext).toHaveValue('2');
	await stalled.fill('0.5');
	await expect(tryNext).toHaveValue('1');
	await stalled.fill('');
	await expect(tryNext).toHaveValue('1');
	await stalled.fill('169');
	await expect(tryNext).toHaveValue('1');
	await stalled.fill('3');
	await expect(tryNext).toHaveValue('3');
	await save.click();
	await expect(saved).toBeVisible();
	await expect(tryNext).toHaveValue('3');
	// The same with Save pressed by script while the cursor is still in the field (no change event
	// first), and with Enter in the field.
	({ stalled, tryNext, save, saved } = await stallFields());
	await expect(tryNext).toHaveValue('3');
	await stalled.fill('5');
	await save.evaluate((b) => (b as HTMLButtonElement).click());
	await expect(saved).toBeVisible();
	await expect(tryNext).toHaveValue('5');
	({ stalled, tryNext, save, saved } = await stallFields());
	await expect(tryNext).toHaveValue('5');
	await stalled.fill('7');
	await stalled.press('Enter');
	await expect(saved).toBeVisible();
	await expect(tryNext).toHaveValue('7');
	// A number the field doesn't take is never copied over: the browser stops that save.
	await stalled.fill('169');
	await save.click();
	await expect(tryNext).toHaveValue('7');
	expect(await stalled.evaluate((i) => (i as HTMLInputElement).validity.valid)).toBe(false);
	// Back to the defaults for the tests after this one.
	({ stalled, tryNext, save, saved } = await stallFields());
	await expect(stalled).toHaveValue('7');
	await expect(tryNext).toHaveValue('7');
	await tryNext.fill('24');
	await stalled.fill('6');
	await save.click();
	await expect(saved).toBeVisible();
	await expect(tryNext).toHaveValue('24');
});

test('a Try the next Release after changed by hand is kept, and the save says why it is refused', async () => {
	let { stalled, tryNext, save, saved } = await stallFields();
	await expect(stalled).toHaveValue('6');
	await expect(tryNext).toHaveValue('24');
	// Lowering Stalled after, but not enough, never overwrites what was typed in the other field.
	// Save is pressed by script with the cursor still in Stalled after: the message has to stay
	// when the cursor then moves to the other field and Stalled after reports its change.
	await tryNext.fill('4');
	await stalled.fill('5');
	await save.evaluate((b) => (b as HTMLButtonElement).click());
	await expect(tryNext).toBeFocused();
	await expect(page.locator('#st-act-error')).toContainText('no sooner than it counts as stalled');
	await expect(tryNext).toHaveValue('4');
	// Discard puts the saved values back, and a higher Stalled after then raises the other field again.
	await page.getByTestId('savebar').getByRole('button', { name: 'Discard' }).click();
	await expect(tryNext).toHaveValue('24');
	await stalled.fill('30');
	await expect(tryNext).toHaveValue('30');
	// Lowering it again puts the saved value back, never lower.
	await stalled.fill('10');
	await expect(tryNext).toHaveValue('24');
	// A number typed by hand after Discard is theirs, even when it is the one followed before.
	await page.getByTestId('savebar').getByRole('button', { name: 'Discard' }).click();
	await tryNext.fill('30');
	await stalled.fill('31');
	await expect(tryNext).toHaveValue('30');
	await page.getByTestId('savebar').getByRole('button', { name: 'Discard' }).click();
	await stalled.fill('30');
	await save.click();
	await expect(saved).toBeVisible();
	await expect(tryNext).toHaveValue('30');
	// Back to the defaults for the tests after this one.
	({ stalled, tryNext, save, saved } = await stallFields());
	await expect(tryNext).toHaveValue('30');
	await tryNext.fill('24');
	await stalled.fill('6');
	await save.click();
	await expect(saved).toBeVisible();
});

// With only Usenet Downloaders, settings that do something only for torrents are left out. The import tests may
// have added a torrent one before this file runs, so the page is told of the Usenet ones only.
test('Download Handling leaves out torrent settings while only Usenet Downloaders are added', async () => {
	await page.route('**/api/v1/downloaders', async (route) => {
		const res = await route.fetch();
		const { downloaders, ...rest } = (await res.json()) as { downloaders: { protocol: string }[] };
		await route.fulfill({ response: res, json: { ...rest, downloaders: downloaders.filter((d) => d.protocol === 'usenet') } });
	});
	await page.goto('/settings/download-handling');
	await expect(page.locator('#wrong-card details.advanced > summary')).toBeVisible();
	await openAdvanced(page.locator('#wrong-card'));
	await expect(page.getByLabel('Stalled after')).toBeVisible();
	await expect(page.locator('#pack-episodes')).toHaveCount(0);
	await expect(page.locator('#remove-stalled')).toHaveCount(0);
	await expect(page.locator('#dead-rule')).toHaveCount(0);
	await expect(page.locator('#st-prefer')).toHaveCount(0);
	await page.unroute('**/api/v1/downloaders');
});

test('a movie downloads through qBittorrent; Mark failed sends the next Release by itself', async () => {
	await page.goto('/settings/downloaders');
	// A new qBittorrent needs its API key; the fake one accepts any.
	await addDownloader('qBittorrent', 'Lab qBittorrent', qbit, 'e2e-any-key');
	await expect(row('Lab qBittorrent').getByTestId('downloader-version')).toHaveText('qBittorrent v5.2.4');

	// Add a movie and let it search now.
	const dialog = await addFromSearch(page, 'iron lullaby', 'Iron Lullaby');
	await dialog.getByLabel('Search when added').check();
	await dialog.getByRole('button', { name: 'Add to Library' }).click();
	await expect(page).toHaveURL(/\/library\/\d+/);
	await expect(page.getByRole('heading', { level: 1 })).toContainText('Iron Lullaby');
	ironPage = page.url();

	// The download is on the Downloads screen, in the Active tab.
	await page.goto('/downloads');
	const dl = page.locator('[data-testid="dl-table-row"]').filter({ hasText: 'Iron Lullaby' }).first();
	await expect(dl.locator('[data-col="status"]')).toContainText('Downloading', { timeout: 30_000 });
	await expect(dl.locator('[data-col="progress"]')).toContainText('40%');
	const first = movieReleaseHash(900011, 1);
	const second = movieReleaseHash(900011, 2);
	await expect.poll(async () => {
		const state = await (await fetch(`${qbit}/state`)).json();
		return state.added.filter((hash: string) => hash === first).length;
	}, { timeout: 30_000 }).toBe(1);
	let state = await (await fetch(`${qbit}/state`)).json();
	expect(state.added.filter((hash: string) => hash === first)).toHaveLength(1);

	await dl.getByTestId('dl-line').click();
	await page.getByTestId('dl-pane').getByRole('button', { name: 'More actions' }).click();
	await page.getByRole('menuitem', { name: 'Mark failed' }).click();
	await page.getByTestId('ask-yes').click();
	await expect(page.getByText('Marked failed')).toBeVisible();
	// The failed one leaves qBittorrent and the 720p copy is sent instead.
	await expect.poll(async () => {
		const state = await (await fetch(`${qbit}/state`)).json();
		return {
			first: state.added.filter((hash: string) => hash === first).length,
			second: state.added.filter((hash: string) => hash === second).length
		};
	}, { timeout: 30_000 }).toEqual({ first: 1, second: 1 });
	state = await (await fetch(`${qbit}/state`)).json();
	expect(state.added.filter((hash: string) => hash === first)).toHaveLength(1);
	expect(state.added.filter((hash: string) => hash === second)).toHaveLength(1);
	expect(state.deleted).toContain(first);
	await expect(dl.locator('[data-col="status"]')).toContainText('Downloading', { timeout: 30_000 });

	// The failed Release is on the Turned down list with the reason.
	await page.goto('/library/turned-down');
	const td = page.getByTestId('listed-release').filter({ hasText: 'Iron.Lullaby.2015.1080p' });
	await expect(td).toBeVisible();
	await expect(td).toContainText('marked failed by');
});


// Once a qBittorrent is added, the torrent settings and the Usenet or torrent preference show again.
test('Download Handling shows torrent settings again once a qBittorrent is added', async () => {
	await page.goto('/settings/download-handling');
	await expect(page.locator('#wrong-card details.advanced > summary')).toBeVisible();
	await openAdvanced(page.locator('#wrong-card'));
	await expect(page.locator('#pack-episodes')).toBeVisible();
	await expect(page.locator('#remove-stalled')).toBeVisible();
	await expect(page.locator('#dead-rule')).toBeVisible();
	await expect(page.locator('#st-prefer')).toBeVisible();
});
test('the Downloaders page and the Downloads screen pass the accessibility scan and fit a phone', async ({ browser }) => {
	for (const scheme of ['light', 'dark'] as const) {
		const ctx = await browser.newContext({ colorScheme: scheme });
		await ctx.addInitScript((t) => localStorage.setItem('holyarrs-theme', t), scheme);
		const p = await ctx.newPage();
		await signIn(p, owner());
		for (const where of ['/settings/downloaders', 'movie']) {
			if (where === 'movie') {
				await p.goto('/downloads');
				await expect(p.getByTestId('dl-line').first()).toBeVisible();
			} else {
				await p.goto(where);
				await expect(p.getByTestId('downloader').first()).toBeVisible();
			}
			await p.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
			const r = await new AxeBuilder({ page: p }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa']).analyze();
			const bad = r.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical');
			expect.soft(bad.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ')).slice(0, 3).join(', ')}`), `${where} (${scheme})`).toEqual([]);
		}
		await ctx.close();
	}
	const phone = await browser.newContext({ ...devices['Pixel 7'] });
	const p = await phone.newPage();
	await signIn(p, owner());
	await p.goto('/settings/downloaders');
	await expect(p.getByTestId('downloader').first()).toBeVisible();
	await noSidewaysScroll(p);
	await p.getByRole('button', { name: 'Add a Downloader' }).first().click();
	await noSidewaysScroll(p);
	await p.goto('/downloads');
	await expect(p.getByTestId('dl-line').first()).toBeVisible();
	await noSidewaysScroll(p);
	await phone.close();
});

// Tags: a Downloader and a title get tags from their forms; the
// Downloader row says them, the title keeps them. Both are cleared at the
// end, pass or fail, so the next projects route as before.
test('tags are set on a Downloader and on a title, and shown where they are kept', async () => {
	test.setTimeout(90_000); // two forms, a reload and the clean-up
	const me = (await (await page.request.get('/api/v1/auth/me')).json()) as { csrf: string };
	const call = (method: string, path: string, data?: unknown) => page.request.fetch(`/api/v1${path}`, { method, data, headers: { 'X-CSRF-Token': me.csrf } });
	try {
		await page.goto('/settings/downloaders');
		const sab = row('Lab SABnzbd');
		await sab.hover(); // row buttons show on hover
		await sab.getByRole('button', { name: 'Change' }).click();
		const tags = page.getByTestId('dl-tags-input');
		await tags.fill('Kids');
		await tags.press('Enter');
		// A comma adds one too, typed or pasted.
		await tags.fill('4K Only,');
		await expect(page.getByTestId('dl-tags').getByRole('button', { name: 'Remove 4k-only' })).toBeVisible();
		await page.locator('form.sc-form').first().getByRole('button', { name: 'Save', exact: true }).click();
		await expect(sab.getByTestId('downloader-tags')).toHaveText('tags 4k-only, kids');

		expect(ironPage).not.toBe('');
		// A title's tags set through the API show in the Tags row of its Library tab.
		const titleId = ironPage.match(/\/library\/(\d+)/)?.[1];
		const tagged = await call('PUT', `/titles/${titleId}`, { tags: ['kids'] });
		expect(tagged.ok(), await tagged.text()).toBe(true);
		expect(((await (await call('GET', `/titles/${titleId}`)).json()) as { tags: string[] }).tags).toEqual(['kids']);
		await page.goto(ironPage);
		await page.getByTestId('own-tabs').getByRole('tab', { name: 'Settings' }).click();
		await expect(page.getByTestId('tags-row')).toContainText('kids');
		const cleared = await call('PUT', `/titles/${titleId}`, { tags: [] });
		expect(cleared.ok(), await cleared.text()).toBe(true);
	} finally {
		const ds = ((await (await call('GET', '/downloaders')).json()) as { downloaders: { id: number; name: string; kind: string; url: string; category: string; priority: number; allow_local_network: boolean }[] }).downloaders;
		for (const d of ds.filter((x) => x.name === 'Lab SABnzbd'))
			await call('PUT', `/downloaders/${d.id}`, { name: d.name, kind: d.kind, url: d.url, category: d.category, priority: d.priority, allow_local_network: d.allow_local_network, tags: [] });
		const id = ironPage.match(/\/library\/(\d+)/)?.[1];
		if (id) await call('PUT', `/titles/${id}`, { tags: [] });
	}
	await page.goto('/settings/downloaders');
	await expect(row('Lab SABnzbd').getByTestId('downloader-tags')).toHaveCount(0);
});

test('space for unpacking is optional and saves a separate output folder', async () => {
	test.skip(!process.env.HOLYARRS_FLAGS?.split(',').includes('unpack_space'), 'Held back');
	await page.goto('/settings/download-handling');
	const toggle = page.getByTestId('reserve-space');
	await expect(toggle).not.toBeChecked();
	await toggle.check();
	const download = page.locator('input[id^="space-from-"]').filter({ visible: true }).first();
	const output = page.locator('input[id^="space-to-"]').first();
	await download.fill('/downloads');
	await output.fill('/unpack');
	await page.locator('#space-estimate').fill('152');
	const save = page.getByTestId('savebar').getByRole('button', { name: 'Save' });
	await save.click();
	await expect(page.getByText('Downloader settings saved')).toBeVisible();
	await page.reload();
	await expect(toggle).toBeChecked();
	await expect(output).toHaveValue('/unpack');
	await expect(page.locator('#space-estimate')).toHaveValue('152');
	await toggle.uncheck();
	await save.click();
	await expect(page.getByText('Downloader settings saved')).toBeVisible();
});
