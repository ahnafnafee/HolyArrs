import { expect, test, type Browser, type Page } from '@playwright/test';
import { mkdirSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { subsPort } from '../fakes/index.mjs';
import { moviesDir, noSidewaysScroll, owner, signIn, libraryTool, openSeasonNamed, episodeAction, openAdvanced, openLibraryTab, openOwnTab, openSubtitles } from '../helpers/helpers.ts';
import { axe as scan } from '../helpers/axe.ts';

// Subtitles (4.16): the owner sets English and Spanish as the default
// languages, reads what the Pass mark means, adds the lab's fake Subtitle
// site (and one that needs an account, which waits for its key, and a
// plugin's site at plugin://), sees every
// movie missing Spanish and searches them all, then on a movie page picks
// the movie's own languages, chooses a subtitle by hand, fixes its timing
// and turns one down; an episode gets its own languages from the show page.
// Phone width, accessibility, and members see none of it. Every subtitle
// comes from cmd/holyarrs-fakesubs; no real site is reached.
test.describe.configure({ mode: 'serial' });

let page: Page;
const showsDir = join(moviesDir, '..', 'shows');
const files = {
	movie: join(moviesDir, 'Quill Atlas (2011)', 'Quill.Atlas.2011.1080p.BluRay.x264-LAB.mkv'),
	episode: join(showsDir, 'Fennel Clock (2020)', 'Season 1', 'Fennel.Clock.S01E01.1080p.WEB-DL.H264-LAB.mkv')
};
const siteURL = `http://127.0.0.1:${subsPort}`;

async function fresh(browser: Browser, width = 1280) {
	const ctx = await browser.newContext({ viewport: { width, height: 900 } });
	return ctx.newPage();
}

const axe = (p: Page, where: string, include?: string) => scan(p, where, { include, waitAll: true });
// Opens More options and every card's advanced part.
async function openAll(p: Page) {
	await p.getByTestId('more-options').evaluate((d) => ((d as HTMLDetailsElement).open = true));
	await openAdvanced(p);
}
async function adopt(folderLabel: string, name: string, button: string, doneText: string) {
	await page.goto('/library/import');
	const lf = page.getByLabel('Library folder');
	await lf.selectOption((await lf.locator('option', { hasText: folderLabel }).first().getAttribute('value')) ?? '');
	await page.getByRole('button', { name: 'Scan', exact: true }).click();
	const plan = page.getByTestId('adopt-plan');
	await expect(plan).toBeVisible({ timeout: 30_000 });
	await expect(plan.getByRole('checkbox', { name: `Adopt ${name}` })).toBeChecked();
	// Last to first: unchecking a box shifts the later "checked" matches, not the earlier ones.
	for (const box of (await plan.getByRole('checkbox', { checked: true }).all()).reverse()) {
		if (!(await box.getAttribute('aria-label'))?.includes(name)) await box.uncheck();
	}
	await page.getByRole('button', { name: button }).click();
	await expect(page.getByTestId('adopt-results')).toContainText(doneText, { timeout: 30_000 });
}

test.beforeAll(async ({ browser }) => {
	for (const f of Object.values(files)) {
		mkdirSync(dirname(f), { recursive: true });
		writeFileSync(f, `video ${f}`);
	}
	page = await fresh(browser);
	await signIn(page, owner());
});

test('Settings > Subtitles: English and Spanish become the default languages; the Pass marks say what they mean', async () => {
	await page.goto('/settings');
	// Open the Libraries section first; its page lists the pages inside it.
	await page.getByTestId('settings-group').filter({ hasText: 'Libraries' }).click();
	await page.getByTestId('section-pages').getByRole('link', { name: /^Subtitles/ }).click();
	await expect(page.getByRole('heading', { level: 1, name: 'Subtitles' })).toBeVisible();
	const editor = page.getByTestId('wish-editor').first();
	await expect(editor).toContainText('No languages yet. Add one to get subtitles.');
	await page.getByRole('button', { name: 'Add a language' }).click();
	await page.getByRole('button', { name: 'Add a language' }).click();
	await expect(editor.getByTestId('wish-row')).toHaveCount(2);
	await page.locator('#def-lang-0').selectOption('en');
	await page.locator('#def-lang-1').selectOption('es');
	await openAll(page);
	await expect(page.getByLabel('Pass mark for episodes')).toHaveValue('90');
	await expect(page.getByLabel('Pass mark for movies')).toHaveValue('70');
	await page.getByTestId('pass-mark-help').locator('summary').click();
	await expect(page.getByTestId('pass-mark-help')).toContainText('match score from 0 to 100');
	await expect(page.getByLabel('Frame rate from')).toHaveValue('25');
	await expect(page.getByLabel('Frame rate to')).toHaveValue('23.976');
	await expect(page.getByLabel('Files per run, at most')).toHaveValue('100');
	await page.getByLabel('Files per run, at most').fill('50');
	await expect(page.locator('#slow-down')).toBeChecked();
	await page.locator('#slow-down').uncheck();
	await expect(page.locator('#hi-suffix')).toHaveValue('hi');
	await page.locator('#hi-suffix').selectOption('sdh');
	await page.getByTestId('savebar').getByRole('button', { name: 'Save' }).click();
	await expect(page.getByText('Subtitle settings saved')).toBeVisible();
	await page.reload();
	await expect(page.locator('#def-lang-0')).toHaveValue('en');
	await expect(page.locator('#def-lang-1')).toHaveValue('es');
	await openAll(page);
	await expect(page.getByLabel('Files per run, at most')).toHaveValue('50');
	await expect(page.locator('#slow-down')).not.toBeChecked();
	await expect(page.locator('#hi-suffix')).toHaveValue('sdh');
	// Back to the defaults the later tests count on.
	await page.getByLabel('Files per run, at most').fill('100');
	await page.locator('#slow-down').check();
	await page.locator('#hi-suffix').selectOption('hi');
	await page.getByTestId('savebar').getByRole('button', { name: 'Save' }).click();
	await expect(page.getByText('Subtitle settings saved')).toBeVisible();
	await axe(page, 'settings subtitles');
});

for (const locale of ['en', 'de']) {
	test(`Saved and new subtitle pickers show their selections in ${locale}`, async ({ page }) => {
		await signIn(page, owner());
		if (locale === 'de') {
			// A small named pack keeps the test independent of downloaded translations.
			const words = {
				'subtitles.wants.add': 'Sprache hinzufügen',
				'subtitles.wants.language': 'Sprache',
				'subtitles.wants.hi': 'Untertitelart',
				'subtitles.wants.forced': 'Nur fremdsprachige Stellen',
				'subtitles.hi.normal': 'Zuerst normale (für Hörgeschädigte, wenn es nur die gibt)',
				'subtitles.hi.either': 'Egal'
			};
			await page.route('**/api/v1/languages/de/pack', (route) => route.fulfill({ json: { keys: Object.keys(words), values: Object.values(words) } }));
			await page.route('**/api/v1/my/profile', (route) => route.fulfill({ json: { language: 'de', display_name: '' } }));
		}
		const languages = page.waitForResponse('**/api/v1/subtitles/languages');
		await page.goto('/settings/subtitles');
		expect((await languages).status()).toBe(200);
		await expect(page.locator('#def-lang-0')).toHaveValue('en');
		await expect(page.locator('#def-hi-0')).toHaveValue('normal');
		await page.getByRole('button', { name: locale === 'de' ? 'Sprache hinzufügen' : 'Add a language' }).click();
		for (const [i, code, name] of [[0, 'de', locale === 'de' ? 'Deutsch' : 'German'], [2, 'it', locale === 'de' ? 'Italienisch' : 'Italian']] as const) {
			const language = page.locator(`#def-lang-${i}`);
			const type = page.locator(`#def-hi-${i}`);
			// The label sits above its picker, never beside or over it.
			for (const id of [`def-lang-${i}`, `def-hi-${i}`]) {
				const label = (await page.locator(`label[for="${id}"]`).boundingBox())!;
				expect(label.y + label.height).toBeLessThanOrEqual((await page.locator(`#${id}`).boundingBox())!.y + 1);
			}
			// selectOption also works on a picker squeezed down to its arrow.
			for (const picker of [language, type]) {
				expect(await picker.evaluate((el) => el.clientWidth)).toBeGreaterThan(120);
			}
			await language.selectOption(code);
			await expect(language.locator('option:checked')).toHaveText(name);
			await type.selectOption('either');
			await expect(type.locator('option:checked')).toHaveText(locale === 'de' ? 'Egal' : 'No preference');
		}
	});
}

test('Subtitle sites: the lab site is added and tested; a site that needs your account waits for its key; pause and remove', async () => {
	await page.getByRole('button', { name: 'Add a Subtitle site' }).click();
	await page.getByRole('radio', { name: /^Lab subtitle site \(/ }).check();
	await page.getByRole('textbox', { name: 'Address' }).fill(siteURL);
	// Its call limits start at the defaults and can be changed.
	await page.getByTestId('site-limits').locator('summary').click();
	await expect(page.getByLabel('Calls per window, at most')).toHaveValue('60');
	await expect(page.getByLabel('Window (seconds)')).toHaveValue('3600');
	await page.getByLabel('Wait between calls (ms)').fill('10');
	await page.getByLabel('Calls per window, at most').fill('5000');
	await page.getByLabel('Downloads a day (0 for no limit)').fill('500');
	await page.getByLabel(/Reach the local network/).check();
	await page.locator('form[aria-labelledby="h-site-form"]').getByRole('button', { name: 'Save', exact: true }).click();
	const lab = page.getByTestId('subtitle-site').filter({ hasText: 'Lab subtitle site' }).first();
	await expect(lab.getByTestId('subtitle-site-state')).toHaveText('On');
	await expect(lab).toContainText(/of 500/);
	await expect(lab.getByTestId('subtitle-site-test')).toHaveText(/· \d+ subtitles?$/, { timeout: 15_000 });

	// A site that needs your account: refused until the key is there; the key field is masked.
	await page.getByRole('button', { name: 'Add a Subtitle site' }).click();
	const acctRadio = page.getByRole('radio', { name: /with an account/ });
	await acctRadio.check();
	await expect(page.locator('form').getByText('Needs your account').first()).toBeVisible();
	const key = page.getByTestId('site-account').getByLabel('API key');
	await expect(key).toHaveAttribute('type', 'password');
	await page.getByRole('textbox', { name: 'Address' }).fill(siteURL);
	await page.getByLabel(/Reach the local network/).check();
	await page.locator('form[aria-labelledby="h-site-form"]').getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('alert')).toContainText('needs your account');
	await key.fill('xxxx-xxxx');
	await page.locator('form[aria-labelledby="h-site-form"]').getByRole('button', { name: 'Save', exact: true }).click();
	const acct = page.getByTestId('subtitle-site').filter({ hasText: 'with an account' });
	await expect(acct).toContainText('account saved');
	await expect(acct.getByTestId('subtitle-site-test')).toHaveText(/· \d+ subtitles?$/, { timeout: 15_000 });
	await expect(page.locator('body')).not.toContainText('xxxx-xxxx');
	await acct.getByRole('button', { name: /^Pause / }).click();
	await expect(acct.getByTestId('subtitle-site-state')).toHaveText('Paused');
	await expect(acct.getByTestId('subtitle-site-text')).toContainText('Paused by you');
	await acct.getByRole('button', { name: /^Remove / }).click();
	await page.getByTestId('ask-yes').click();
	await expect(page.getByTestId('subtitle-site')).toHaveCount(1);

	// A plugin's site: its address is plugin:// and the plugin's id, and its machine-made switch starts on.
	await page.getByRole('button', { name: 'Add a Subtitle site' }).click();
	await page.getByRole('radio', { name: /^Plugin \(/ }).check();
	const address = page.getByRole('textbox', { name: 'Address' });
	await expect(address).toHaveValue('plugin://');
	await expect(page.getByTestId('site-machine-made')).toBeChecked();
	await address.fill('https://whisper.example');
	await page.locator('form[aria-labelledby="h-site-form"]').getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('alert')).toContainText('plugin://');
	await address.fill('plugin://whisper-subtitles');
	await page.locator('form[aria-labelledby="h-site-form"]').getByRole('button', { name: 'Save', exact: true }).click();
	const plugin = page.getByTestId('subtitle-site').filter({ hasText: 'plugin://whisper-subtitles' });
	await expect(plugin).toBeVisible();
	await plugin.getByRole('button', { name: /^Remove / }).click();
	await page.getByTestId('ask-yes').click();
	await expect(page.getByTestId('subtitle-site')).toHaveCount(1);
});

test('Missing subtitles: every movie missing Spanish, by show too, and Search all with its progress', async () => {
	test.setTimeout(180_000); // its own waits add up to more than the default
	await adopt(moviesDir, 'Quill Atlas', 'Adopt 1 movie', '1 movie is now in the Library');
	await adopt(showsDir, 'Fennel Clock', 'Adopt 1 show', '1 show is now in the Library');
	await page.goto('/library');
	await libraryTool(page, 'Missing subtitles');
	await expect(page.getByRole('heading', { level: 1, name: 'Missing subtitles' })).toBeVisible();
	await page.getByLabel('Language').selectOption('es');
	await page.getByLabel('Kind').selectOption('movie');
	await expect(page).toHaveURL(/language=es&kind=movie/);
	const rows = page.getByTestId('missing-subtitle');
	await expect(async () => {
		await page.reload();
		await expect(rows.filter({ hasText: 'Quill Atlas' })).toHaveCount(1, { timeout: 2000 });
	}).toPass({ timeout: 30_000 });
	for (const r of await rows.all()) await expect(r.getByTestId('missing-language')).toHaveText('Spanish');
	await expect(rows.filter({ hasText: /S\d\dE\d\d/ })).toHaveCount(0);

	// One show: its episode misses English and Spanish.
	await page.getByLabel('Kind').selectOption('');
	await page.getByLabel('Language').selectOption('');
	// The title filter is a search box: the page never reads its list with the rows or on
	// filter changes, only once on first use; typing narrows it and a choice filters the rows.
	let listReads = 0;
	page.on('request', (r) => {
		if (r.url().includes('titles_only=1')) listReads++;
	});
	const rowsRead = () => page.waitForResponse((r) => r.url().includes('/subtitles/missing?') && r.url().includes('titles=0'));
	const box = page.getByRole('combobox', { name: 'Movie or show' });
	// Named from the list, the box carries the year as the option does; named from the rows, it has none.
	const fennelYear = /^Fennel Clock \(\d{4}\)$/;
	const options = page.getByRole('listbox', { name: 'Movie or show' }).getByRole('option');
	let read = rowsRead();
	await page.reload();
	await read;
	// Tabbing into the box does not read the list either.
	await box.focus();
	read = rowsRead();
	await page.getByLabel('Kind').selectOption('episode');
	await read;
	read = rowsRead();
	await page.getByLabel('Kind').selectOption('movie');
	await read;
	expect(listReads).toBe(0);
	// The app reuses a read it made a moment ago, so no response is awaited here.
	await page.getByLabel('Kind').selectOption('');
	const status = page.locator(`[id="${await box.getAttribute('aria-describedby')}"]`);
	await expect(status).toHaveAttribute('role', 'status');
	const listRead = page.waitForResponse((r) => r.url().includes('titles_only=1'));
	await box.click();
	await listRead;
	await expect(options.first()).toHaveText('All of them');
	await box.fill('fennel');
	await expect(options).toHaveText(['All of them', /^Fennel Clock \(\d{4}\)\s*2 missing$/]);
	await expect(status).toHaveText('1 result');
	read = rowsRead();
	await options.filter({ hasText: 'Fennel Clock' }).click();
	await read;
	await expect(rows).toHaveCount(2);
	await expect(rows.first()).toContainText('Fennel Clock S01E01');
	await expect(box).toHaveValue(fennelYear);
	expect(listReads).toBe(1);

	// Opened on one title: the box names it from the rows, with no list read.
	await expect(page).toHaveURL(/title=\d+/);
	const fennel = new URL(page.url()).searchParams.get('title');
	listReads = 0;
	read = rowsRead();
	await page.reload();
	await read;
	await expect(box).toHaveValue('Fennel Clock');
	read = rowsRead();
	await page.getByLabel('Language').selectOption('es');
	await read;
	expect(listReads).toBe(0);
	// A filter that leaves its rows out keeps the name, still with no list read.
	read = rowsRead();
	await page.getByLabel('Kind').selectOption('movie');
	await read;
	await expect(page.getByTestId('missing-subtitle')).toHaveCount(0);
	await expect(box).toHaveValue('Fennel Clock');
	expect(listReads).toBe(0);
	await page.getByLabel('Kind').selectOption('');
	await page.getByLabel('Language').selectOption('');
	await expect(rows).toHaveCount(2);
	await axe(page, 'missing subtitles');

	// A link to one title with no rows under the other filters still names it, from the list.
	read = rowsRead();
	await page.goto(`/library/missing-subtitles?kind=movie&title=${fennel}`);
	await read;
	await expect(page.getByTestId('missing-subtitle')).toHaveCount(0);
	await expect(box).toHaveValue(fennelYear);

	// The clear button goes back to all of them; the keyboard picks a title again.
	await page.getByTestId('title-filter-clear').click();
	await expect(page).not.toHaveURL(/title=/);
	await expect(box).toHaveValue('');
	await page.getByLabel('Kind').selectOption('');
	// Typing and Enter, with no option on, picks the first match.
	await box.click();
	await box.fill('fennel');
	await box.press('Enter');
	await expect(page).toHaveURL(new RegExp(`title=${fennel}`));
	await page.getByTestId('title-filter-clear').click();
	await expect(page).not.toHaveURL(/title=/);
	await box.click();
	await box.fill('fennel');
	// A press on the list's padding keeps it open.
	await options.first().locator('..').locator('..').click({ position: { x: 3, y: 30 } }); // clear of the rounded corner
	await expect(options.first()).toBeVisible();
	await box.press('ArrowDown');
	await box.press('Enter');
	await expect(page).toHaveURL(new RegExp(`title=${fennel}`));
	await expect(box).toHaveValue(fennelYear);
	// Focus stays in the box, and typing replaces the chosen name, right away or after a click.
	await expect(box).toBeFocused();
	await page.keyboard.type('quill');
	await expect(box).toHaveValue('quill');
	await expect(options.filter({ hasText: 'Quill Atlas' })).toHaveCount(1);
	await box.press('Escape');
	await expect(box).toHaveValue(fennelYear);
	await box.click();
	// The name is selected just after the click.
	await expect.poll(() => box.evaluate((e: HTMLInputElement) => (e.selectionEnd ?? 0) - (e.selectionStart ?? 0) === e.value.length)).toBe(true);
	await page.keyboard.type('quill');
	await expect(options.filter({ hasText: 'Quill Atlas' })).toHaveCount(1);
	await box.press('Escape');

	// A list that cannot be read says so.
	await page.route(/titles_only=1/, (route) => route.fulfill({ status: 500, json: { error: 'down' } }));
	read = rowsRead();
	await page.reload();
	await read;
	await box.click();
	await expect(status).toHaveText('Could not load this.');
	await expect(page.locator('.panel .note')).toHaveText('Could not load this.');
	await page.unroute(/titles_only=1/);
	await box.press('Escape');

	// Back to every movie missing Spanish (an emptied box and Enter); Search all follows its Jobs.
	await box.click();
	await box.fill('');
	await box.press('Enter');
	await expect(page).not.toHaveURL(/title=/);
	await page.getByLabel('Language').selectOption('es');
	await page.getByLabel('Kind').selectOption('movie');
	await page.getByTestId('search-all-subtitles').click();
	const progress = page.getByTestId('search-all-progress');
	await expect(progress).toContainText(/Done: searched \d+ files?\./, { timeout: 60_000 });
	await expect(async () => {
		await page.reload();
		await expect(rows.filter({ hasText: 'Quill Atlas' })).toHaveCount(0, { timeout: 2000 });
	}).toPass({ timeout: 30_000 });
});

const title = (id: number, name: string) => ({ id, name, kind: 'movie', count: 1 });

// fakeLive answers the page's live stream. Its first request after reset gets an event
// from one server run; later ones answer 204 until restart, which sends one event from a
// new run (missed news) and moves the page clock until reads() reaches one more. Routed
// before sign-in, so no request reaches the real stream.
async function fakeLive(p: Page) {
	let served = 0;
	let restart = false;
	const event = (id: string) => `id: ${id}\ndata: {"topic":"ping","data":{}}\n\n`;
	await p.route(/\/live(?:\?|$)/, (route) => {
		if (served++ === 0) return route.fulfill({ contentType: 'text/event-stream', body: event('before-1') });
		if (!restart) return route.fulfill({ status: 204 });
		restart = false;
		return route.fulfill({ contentType: 'text/event-stream', body: event('after-1') });
	});
	return {
		reset: () => (served = 0),
		// The list is read again at most every 30 seconds; the clock jumps past the stream's retry and that wait.
		async restart(reads: () => number) {
			const want = reads() + 1;
			restart = true;
			await expect
				.poll(async () => {
					await p.clock.fastForward(10_000);
					return reads();
				}, { timeout: 30_000 })
				.toBe(want);
			expect(restart).toBe(false);
		}
	};
}

test('Missing subtitles: after the live stream may have missed news, the title list is read again and the arrow keys stay on their title', async ({ browser }) => {
	const p = await fresh(browser);
	const live = await fakeLive(p);
	await signIn(p, owner());
	// The second read of the title list no longer has the first title.
	const lists = [
		[title(901, 'Alder Bay'), title(902, 'Birch Hollow'), title(903, 'Cedar Point')],
		[title(902, 'Birch Hollow'), title(903, 'Cedar Point')]
	];
	let listReads = 0;
	await p.route(/titles_only=1/, (route) => route.fulfill({ json: { titles: lists[Math.min(listReads++, 1)] } }));
	await p.clock.install();
	live.reset();
	await p.goto('/library/missing-subtitles');
	const box = p.getByRole('combobox', { name: 'Movie or show' });
	const options = p.getByRole('listbox', { name: 'Movie or show' }).getByRole('option');
	await box.click();
	await expect(options).toHaveText(['All of them', /^Alder Bay/, /^Birch Hollow/, /^Cedar Point/]);
	await box.press('ArrowDown');
	await box.press('ArrowDown');
	await box.press('ArrowDown');
	await expect(box).toHaveAttribute('aria-activedescendant', (await options.nth(2).getAttribute('id')) ?? '');
	await live.restart(() => listReads);
	await expect(options).toHaveText(['All of them', /^Birch Hollow/, /^Cedar Point/]);
	await box.press('Enter');
	await expect(p).toHaveURL(/title=902(&|$)/);
	// Punctuation alone is nothing to search for: no option is on and Enter picks nothing.
	await box.click();
	await box.fill('?');
	await expect(box).not.toHaveAttribute('aria-activedescendant');
	await box.press('Enter');
	await expect(box).toHaveValue('?');
	await expect(p).toHaveURL(/title=902(&|$)/);
	await p.context().close();
});

test('Missing subtitles: a title list that could not load is read again after the live stream may have missed news', async ({ browser }) => {
	const p = await fresh(browser);
	const live = await fakeLive(p);
	await signIn(p, owner());
	let listReads = 0;
	await p.route(/titles_only=1/, (route) =>
		listReads++ === 0 ? route.fulfill({ status: 500, json: { error: 'down' } }) : route.fulfill({ json: { titles: [title(902, 'Birch Hollow')] } })
	);
	await p.clock.install();
	live.reset();
	await p.goto('/library/missing-subtitles');
	const box = p.getByRole('combobox', { name: 'Movie or show' });
	await box.click();
	await expect(box).toHaveAccessibleDescription('Could not load this.');
	await live.restart(() => listReads);
	await expect(p.getByRole('listbox', { name: 'Movie or show' }).getByRole('option')).toHaveText(['All of them', /^Birch Hollow/]);
	await p.context().close();
});

test('Movie page: its own languages, every result with score and reasons, Choose a subtitle, Sync fix, Turn down, History', async () => {
	await page.goto('/library');
	await page.getByRole('link', { name: /Quill Atlas/ }).first().click();
	const card = await openSubtitles(page);
	await expect(card.getByTestId('subtitle-wish')).toContainText('English · Spanish · the default languages');
	await expect(card.getByTestId('subtitle-row').filter({ hasText: 'Spanish' })).toContainText('From Lab subtitle site');
	await expect(card.getByTestId('subtitle-row').filter({ hasText: 'Spanish' })).toContainText(/\d+\/100/);

	// Its own languages: English and French.
	await card.getByTestId('subtitle-wish-change').click();
	await card.getByRole('radio', { name: /Its own languages/ }).check();
	await card.getByRole('button', { name: 'Take Spanish off' }).click();
	await card.getByRole('button', { name: 'Add a language' }).click();
	await card.locator('select[id$="-lang-1"]').selectOption('fr');
	// French only without French audio: this file's audio is unread, so it stays wanted.
	await card.locator('select[id$="-audio-1"]').selectOption({ label: 'Only without French audio' });
	await card.getByRole('button', { name: 'Save languages' }).click();
	await expect(page.getByText('Subtitle languages saved')).toBeVisible();
	await expect(card.getByTestId('subtitle-wish')).toContainText('English · French, only without French audio · set for this movie');
	await expect(card.getByTestId('subtitle-missing')).toContainText('French');

	// Choose a subtitle by hand: every result with its score and reasons.
	await card.getByTestId('subtitle-choose').click();
	const choices = card.getByTestId('subtitle-choices');
	await expect(choices.getByRole('heading', { name: 'French' })).toBeVisible({ timeout: 30_000 });
	await expect(choices.getByTestId('subtitle-choice').first()).toContainText('matches');
	await expect(choices.getByTestId('subtitle-choice-score').first()).toHaveText(/\d+\/100/);
	await axe(page, 'choose a subtitle', '[data-testid="subtitles"]'); // the card; the Library tab's other tools have their own checks
	await choices.locator('ul[data-lang="fr"]').getByRole('button', { name: /^Choose / }).first().click();
	await expect(page.getByRole('status').filter({ hasText: 'Subtitle saved' })).toContainText(/\.fr\.srt/, { timeout: 30_000 });
	const fr = card.getByTestId('subtitle-row').filter({ hasText: 'French' });
	await expect(fr).toContainText('Chosen by hand from Lab subtitle site');

	// Sync fix: one second later.
	await fr.getByRole('button', { name: 'Sync fix for French' }).click();
	await fr.getByRole('button', { name: '500 ms later' }).click();
	await fr.getByRole('button', { name: '500 ms later' }).click();
	await expect(fr).toContainText('1 second later');
	await axe(page, 'sync fix', '[data-testid="subtitles"]'); // the card; the Library tab's other tools have their own checks
	await fr.getByRole('button', { name: 'Fix the timing' }).click();
	await expect(page.getByText('Timing fixed')).toBeVisible();

	// Turn down: it goes to the holding folder and is never chosen again.
	const fr2 = card.getByTestId('subtitle-row').filter({ hasText: 'French' });
	await fr2.getByRole('button', { name: 'Turn down French' }).click();
	await fr2.getByLabel('Why (optional)').fill('out of sync');
	await fr2.getByTestId('subtitle-turn-down-yes').click();
	await expect(page.getByText('Subtitle turned down')).toBeVisible();

	// History lists the subtitle Events.
	await page.reload();
	await openOwnTab(page, 'History');
	// The title's history has its own tab.
	const hist = page.getByTestId('title-history');
	await expect(hist).toContainText('Subtitles');
	// Its rows are short; the full History page says what happened.
	await hist.getByText('Subtitles', { exact: false }).first().click();
	await expect(page).toHaveURL(/\/downloads\/history\?title=\d+/);
	const down = page.locator('[data-testid="history-row"][data-kind="subtitle_turned_down"]');
	await expect(down).toHaveCount(1, { timeout: 15_000 });
	await down.click();
	await expect(page.getByRole('main')).toContainText(/Turned down .*\.fr\.srt from Lab subtitle site/);
});

test('Cleanup: English gets its own steps, the other languages keep theirs; Clean again on a subtitle and a title', async () => {
	await page.goto('/settings/subtitles');
	await openAll(page);
	const card = page.locator('#clean-subs');
	await expect(card.getByLabel('Steps for')).toHaveValue('*');
	await expect(card.getByLabel('Remove ad and credit lines')).toBeChecked();
	await expect(card.getByLabel('Remove hearing-impaired text')).not.toBeChecked();
	await card.getByLabel('Steps for').selectOption('en');
	await card.getByLabel('Remove hearing-impaired text').check();
	await page.getByTestId('savebar').getByRole('button', { name: 'Save' }).click();
	await expect(page.getByText('Subtitle settings saved')).toBeVisible();
	await page.reload();
	await openAll(page);
	await expect(card.getByLabel('Remove hearing-impaired text')).not.toBeChecked(); // every other language
	await card.getByLabel('Steps for').selectOption('en');
	await expect(card.getByLabel('Remove hearing-impaired text')).toBeChecked();
	await axe(page, 'cleanup settings', '#clean-subs');

	await page.goto('/library');
	await page.getByRole('link', { name: /Quill Atlas/ }).first().click();
	const subs = await openSubtitles(page);
	await expect(subs.getByTestId('subtitle-clean').first()).toHaveAccessibleName(/^Clean the .+ subtitle$/);
	await subs.getByTestId('subtitle-clean').first().click();
	await expect(page.getByRole('status').filter({ hasText: /Subtitle cleaned|Nothing to clean/ })).toBeVisible();
	await subs.getByTestId('subtitle-clean-all').click();
	await expect(page.getByRole('status').filter({ hasText: /Subtitles cleaned|Nothing to clean/ }).first()).toBeVisible();
});

test('Show page: the show follows the default languages', async () => {
	await page.goto('/library?kind=show');
	await page.getByRole('link', { name: /Fennel Clock/ }).first().click();
	const showCard = await openSubtitles(page);
	await expect(showCard.getByTestId('subtitle-wish')).toContainText('English · Spanish · the default languages');
	await expect(showCard.getByTestId('subtitle-missing-link')).toContainText('2 subtitles missing');
});

test('Shows can have default languages of their own, and go back to following', async () => {
	await page.goto('/settings/subtitles');
	await page.getByTestId('subtitle-shows-own').check();
	// The list for shows starts as a copy; take Spanish off it.
	await expect(page.locator('#def-shows-lang-1')).toHaveValue('es');
	await page.getByTestId('wish-editor').nth(1).getByTestId('wish-row').nth(1).getByRole('button', { name: /Spanish/ }).click();
	await page.getByTestId('savebar').getByRole('button', { name: 'Save' }).click();
	await expect(page.getByText('Subtitle settings saved')).toBeVisible();
	await page.reload();
	await expect(page.locator('#def-shows-lang-0')).toHaveValue('en');
	await expect(page.locator('#def-lang-1')).toHaveValue('es');
	await axe(page, 'settings subtitles, shows own');
	// With search off for shows, their list does nothing, so it hides; switching back brings it back.
	await page.getByTestId('subtitle-search-shows').uncheck();
	await expect(page.locator('#def-shows-lang-0')).toHaveCount(0);
	await expect(page.getByTestId('subtitle-shows-own')).toHaveCount(0);
	await expect(page.locator('#def-lang-0')).toHaveValue('en');
	await page.getByTestId('subtitle-search-movies').uncheck();
	await page.getByTestId('subtitle-search-shows').check();
	await expect(page.locator('#def-lang-0')).toHaveCount(0);
	await expect(page.locator('#def-shows-lang-0')).toHaveValue('en');
	await page.getByTestId('subtitle-search-movies').check();
	await expect(page.locator('#def-lang-1')).toHaveValue('es');
	await page.goto('/library?kind=show');
	await page.getByRole('link', { name: /Fennel Clock/ }).first().click();
	await expect((await openSubtitles(page)).getByTestId('subtitle-wish')).toContainText('English · the default languages');
	await page.goto('/settings/subtitles');
	await page.getByTestId('subtitle-shows-own').uncheck();
	await page.getByTestId('savebar').getByRole('button', { name: 'Save' }).click();
	await expect(page.getByText('Subtitle settings saved')).toBeVisible();
	await page.reload();
	await expect(page.getByTestId('subtitle-shows-own')).not.toBeChecked();
});

test('Show page: one episode gets its own subtitle languages in its sheet', async () => {
	await page.goto('/library');
	await page.getByRole('link', { name: /Fennel Clock/ }).first().click();
	await openLibraryTab(page);
	await openSeasonNamed(page, 'Season 1');
	// The episode's sheet holds its own Subtitles card.
	await episodeAction(page, 'S01E01', 'History');
	await page.getByTestId('episode-subtitles-row').getByRole('button', { name: 'Subtitle options' }).click();
	await page.getByRole('menuitem', { name: 'Choose languages…' }).click();
	const sheet = page.getByTestId('episode-subtitles');
	await expect(sheet.getByRole('heading', { name: 'Subtitles of S01E01' })).toBeVisible();
	await expect(sheet.getByTestId('subtitle-missing')).toHaveCount(2);
	await sheet.getByTestId('subtitle-wish-change').click();
	await sheet.getByRole('radio', { name: /Its own languages/ }).check();
	await sheet.getByRole('button', { name: 'Take Spanish off' }).click();
	await sheet.getByRole('button', { name: 'Save languages' }).click();
	await expect(sheet.getByTestId('subtitle-wish')).toContainText('English · set for this episode');
	await expect(sheet.getByTestId('subtitle-missing')).toHaveCount(1);
	await axe(page, 'episode subtitles', '[data-testid="episode-subtitles"]');
	await sheet.getByTestId('subtitle-search').click();
	await expect(page.getByText('Searching for subtitles')).toBeVisible();
	await page.keyboard.press('Escape');
});

test('An episode loads only its own subtitles, and Clean all still asks about the whole show', async () => {
	const asked: string[] = [];
	const cleans: string[] = [];
	const found = (id: number, name: string) => ({ ID: id, language: 'en', forced: false, hearing_impaired: false, place: 'beside', origin: 'found', state: 'present', relative_path: name, score_parts: [], tries: 0, sync: {} });
	// The lab show has one episode file, so a second one is added to the whole show's answer.
	await page.route(/\/api\/v1\/titles\/\d+\/subtitles(\?|$)/, async (route) => {
		const url = new URL(route.request().url());
		asked.push(url.search);
		const res = await route.fetch();
		const body = await res.json();
		const own = body.files[0];
		own.subtitles = [...own.subtitles, found(900001, 'S01E01.en.srt')];
		if (!url.searchParams.has('item_id')) body.files.push({ ...own, file_id: 900000, item_id: 900000, subtitles: [found(900002, 'S01E02.en.srt')] });
		await route.fulfill({ response: res, json: body });
	});
	await page.route(/\/subtitles\/clean(\?|$)/, (route) => {
		cleans.push(new URL(route.request().url()).search);
		return route.fulfill({ json: { changed: 0 } });
	});
	await page.goto('/library');
	await page.getByRole('link', { name: /Fennel Clock/ }).first().click();
	await openLibraryTab(page);
	await openSeasonNamed(page, 'Season 1');
	await page.waitForLoadState('networkidle');
	asked.length = 0;
	await episodeAction(page, 'S01E01', 'History');
	await page.getByTestId('episode-subtitles-row').getByRole('button', { name: 'Subtitle options' }).click();
	await page.getByRole('menuitem', { name: 'Choose languages…' }).click();
	const sheet = page.getByTestId('episode-subtitles');
	await expect(sheet.getByTestId('subtitle-file')).toHaveCount(1);
	expect(asked.length).toBeGreaterThan(0);
	expect(asked.every((q) => /^\?item_id=\d+$/.test(q)), asked.join(' ')).toBe(true);
	await sheet.getByTestId('subtitle-clean-all').click();
	const ask = page.getByRole('dialog').filter({ hasText: 'Subtitles saved by another app' });
	await expect(ask).toContainText('another app: 2.');
	expect(asked.at(-1)).toBe('');
	expect(cleans).toEqual([]);
	await ask.getByRole('button', { name: 'Clean all' }).click();
	await expect.poll(() => cleans).toEqual(['?found=true']);
	await page.unrouteAll({ behavior: 'wait' });
	await page.keyboard.press('Escape');
});

test('search off for shows: the show wants nothing and leaves the missing list; on again it is back', async () => {
	const save = async (on: boolean) => {
		await page.goto('/settings/subtitles');
		await page.getByTestId('subtitle-search-shows').setChecked(on);
		await page.getByTestId('savebar').getByRole('button', { name: 'Save' }).click();
		await expect(page.getByText('Subtitle settings saved').first()).toBeVisible();
	};
	const openShow = async () => {
		await page.goto('/library?kind=show');
		await page.getByRole('link', { name: /Fennel Clock/ }).first().click();
		return openSubtitles(page);
	};
	await save(false);
	await expect((await openShow()).getByTestId('subtitle-wish')).toContainText('None · search is off for shows');
	await expect(page.getByTestId('subtitle-off-link')).toHaveAttribute('href', /\/settings\/subtitles$/);
	await page.goto('/library/missing-subtitles');
	await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
	await page.waitForLoadState('networkidle');
	await expect(page.locator('main')).not.toContainText('Fennel Clock');
	await save(true);
	await expect(async () => {
		await expect((await openShow()).getByTestId('subtitle-wish')).toContainText('English · set for this episode', { timeout: 2_000 });
	}).toPass({ timeout: 30_000 });
});

test('the subtitle screens fit a phone and pass the accessibility scan', async ({ browser }) => {
	const ph = await fresh(browser, 390);
	await signIn(ph, owner());
	for (const url of ['/settings/subtitles', '/library/missing-subtitles']) {
		await ph.goto(url);
		await expect(ph.getByRole('heading', { level: 1 })).toBeVisible();
		await ph.waitForLoadState('networkidle');
		if (url === '/settings/subtitles') await openAll(ph); // the Cleanup card's steps and language picker
		await noSidewaysScroll(ph);
		await axe(ph, `phone ${url}`);
	}
	await ph.goto('/library');
	await ph.getByRole('link', { name: /Quill Atlas/ }).first().click();
	const card = await openSubtitles(ph);
	await card.getByTestId('subtitle-choose').click();
	await expect(card.getByTestId('subtitle-choice').first()).toBeVisible({ timeout: 30_000 });
	await card.getByTestId('subtitle-wish-change').click();
	await card.getByRole('radio', { name: /Its own languages/ }).check();
	await noSidewaysScroll(ph);
	await axe(ph, 'phone movie subtitles');
	await ph.context().close();
});

test('a long translator error wraps inside its card on a small phone', async ({ browser }) => {
	const ph = await fresh(browser, 360);
	await signIn(ph, owner());
	const word = 'invalid_api_key_provided_please_check_your_settings_and_try_again_' + 'a'.repeat(40);
	await ph.route('**/api/v1/settings/subtitles/translator', (rt) =>
		rt.request().method() === 'GET' ? rt.fulfill({ json: { kind: 'openai', url: 'http://192.168.1.20:11434/v1', model: 'm', has_key: false, built_in_auto: false } }) : rt.continue()
	);
	await ph.route('**/api/v1/settings/subtitles/translator/test', (rt) => rt.fulfill({ json: { ok: false, message: word, models: [] } }));
	await ph.goto('/settings/subtitles');
	await ph.getByTestId('translator-test-button').click();
	const line = ph.getByTestId('translator-test');
	await expect(line).toContainText(word);
	const fits = await ph.locator('#translator-card').evaluate((card) => {
		const c = card.getBoundingClientRect();
		return [...card.querySelectorAll('[data-testid=translator-test] *')].every((e) => e.getBoundingClientRect().right <= c.right + 1);
	});
	expect(fits).toBe(true);
	await noSidewaysScroll(ph);
	await ph.context().close();
});

test('with a translator set up, each language row keeps its labels on one line at desktop width', async ({ browser }) => {
	const ph = await fresh(browser, 1440);
	await signIn(ph, owner());
	await ph.route('**/api/v1/settings/subtitles/translator', (rt) =>
		rt.request().method() === 'GET' ? rt.fulfill({ json: { kind: 'openai', url: 'http://192.168.1.20:11434/v1', model: 'm', has_key: false, built_in_auto: false } }) : rt.continue()
	);
	await ph.goto('/settings/subtitles');
	const row = ph.getByTestId('wish-row').first();
	await expect(row.getByTestId('wish-translate-from')).toBeVisible();
	const tall = await row.locator('.field > label').evaluateAll((ls) => ls.filter((l) => l.getBoundingClientRect().height > (parseFloat(getComputedStyle(l).lineHeight) || 20) * 1.8).map((l) => l.textContent));
	expect(tall).toEqual([]);
	await ph.context().close();
});

test('members see none of it', async ({ browser }) => {
	await page.goto('/settings/users');
	await page.getByRole('button', { name: 'Invite someone' }).click();
	await page.getByLabel('Note for yourself').fill('Uma');
	await page.getByRole('button', { name: 'Make an invite link' }).click();
	const link = (await page.locator('.fresh code').textContent())!.trim();
	const uma = await fresh(browser);
	const pw = `e2e-${Math.random().toString(36).slice(2)}-pw`;
	await uma.goto(new URL(link).pathname);
	await uma.getByLabel('Name').fill('uma');
	await uma.getByLabel('Password', { exact: true }).fill(pw);
	await uma.getByLabel('Confirm password').fill(pw);
	await uma.getByRole('button', { name: 'Join and sign in' }).click();
	await expect(uma).toHaveURL(/\/$/);
	await uma.goto('/library');
	await expect(uma.getByRole('link', { name: 'Missing subtitles' })).toHaveCount(0);
	await uma.getByRole('link', { name: /Quill Atlas/ }).first().click();
	await expect(uma.getByRole('heading', { level: 1 })).toContainText('Quill Atlas');
	await expect(uma.getByTestId('subtitles')).toHaveCount(0);
	for (const url of ['/library/missing-subtitles']) {
		await uma.goto(url);
		await expect(uma).not.toHaveURL(new RegExp(url.replace(/\//g, '\\/') + '$'));
	}
	// A Settings page they may not open shows a note in place of the page.
	await uma.goto('/settings/subtitles');
	await expect(uma.getByRole('heading', { name: "You can't change this" })).toBeVisible();
	for (const path of ['/api/v1/subtitles/missing', '/api/v1/subtitle-sites', '/api/v1/settings/subtitles']) {
		expect((await uma.request.get(path)).status(), path).toBe(403);
	}
	await uma.context().close();
});
