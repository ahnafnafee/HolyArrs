import { expect, test, type BrowserContext, type Page } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';
import { oldKey, oldRadarrPort } from '../fakes/index.mjs';
import { axe } from '../helpers/axe.ts';
import { finishFirstRun, moviesDir, newOwner, owner, plainForm, signIn, signOut, noSidewaysScroll, libraryStatus, libraryView, addFromSearch, reachSetupAccount } from '../helpers/helpers.ts';

test.describe.configure({ mode: 'serial' });

let page: Page;
let context: BrowserContext;

async function scanFirstRun() {
	await expect(page.locator('main')).toHaveCount(1);
	await expect(page.locator('#main')).toHaveCount(1);
	// The first page fades in as the loader leaves; scan it once it is solid (the picture's endless loops are not waited for).
	await page.waitForFunction(() => !document.documentElement.classList.contains('hl-arrive') && document.getAnimations().every((a) => a.playState !== 'running' || a.effect?.getTiming().iterations === Infinity));
	const result = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa']).analyze();
	expect(result.violations.map((v) => `${v.id}: ${v.help} ${v.nodes.map((n) => n.target.join(" ") + " " + n.failureSummary).join(" | ")}`)).toEqual([]);
}

test.beforeAll(async ({ browser }, info) => {
	context = await browser.newContext();
	page = await context.newPage();
	// The desktop project runs after setup, which ran the first test (the owner
	// is made there); its later tests start from a signed-in page.
	if (info.project.name === 'desktop') await signIn(page, owner());
});
test.afterAll(async () => {
	await context.close();
});

// The setup card keeps room (12 px or more) around the /config warning, at desktop and phone width.
async function setupSpacing() {
	await page.route('**/auth/state', async (r) => {
		const res = await r.fetch();
		await r.fulfill({ response: res, json: { ...(await res.json()), config_unmapped: true } });
	});
	for (const width of [1280, 390]) {
		await page.setViewportSize({ width, height: 844 });
		await page.reload();
		await reachSetupAccount(page);
		const warning = page.locator('.panel .step > .form-error');
		await expect(warning).toBeVisible();
		// The lead above the warning and the sign-in choices under it; polled while the card settles in.
		const gaps = () => warning.evaluate((w) => {
			const r = w.getBoundingClientRect();
			const above = Math.round(r.top - w.previousElementSibling!.getBoundingClientRect().bottom);
			const below = Math.round(w.nextElementSibling!.getBoundingClientRect().top - r.bottom);
			return above >= 12 && below >= 12 ? 'room' : `${above} above, ${below} under`;
		});
		await expect.poll(gaps, { message: `gaps around the warning at ${width}` }).toBe('room');
	}
	await page.unroute('**/auth/state');
	await page.setViewportSize({ width: 1280, height: 720 });
	await page.reload();
	await reachSetupAccount(page);
	for (const width of [1280, 390]) {
		await page.setViewportSize({ width, height: 844 });
		await expect(page.getByLabel('Confirm password')).toBeVisible();
		const between = () => page.locator('.panel .field').evaluateAll((fs) => {
			// The account form pairs fields in rows at desktop width: only gaps between rows (not side by side) count.
			const g = fs.slice(1).map((f, i) => Math.round(f.getBoundingClientRect().top - fs[i].getBoundingClientRect().bottom)).filter((x) => x > 0);
			return new Set(g).size === 1 && g[0] >= 8 ? 'equal' : g.join('/');
		});
		await expect.poll(between, { message: `field gaps at ${width}` }).toBe('equal');
	}
	// Tab from Password goes straight to Confirm password; the eye button is skipped by Tab but still works on click.
	await page.setViewportSize({ width: 1280, height: 720 });
	const pwBox = page.getByLabel('Password', { exact: true });
	await pwBox.fill('tab-check-pw');
	await pwBox.focus();
	await page.keyboard.press('Tab');
	await expect(page.getByLabel('Confirm password')).toBeFocused();
	await expect(pwBox).toHaveAttribute('type', 'password');
	await page.getByRole('button', { name: 'Show password' }).click();
	await expect(pwBox).toHaveAttribute('type', 'text');
	await page.setViewportSize({ width: 1280, height: 720 });
	await page.goto('/login');
	await reachSetupAccount(page);
}

test('first run makes the owner, adds the key and folder, then returns Home', async () => {
	// Home's first visit waits (30 s at most) for Explore's lists, which the fake metadata server is slow to give.
	test.setTimeout(120_000);
	// The card is see-through, so axe can't judge its words over the pictures, nor words under a row's clear click area: both are hidden. Behind the card goes what makes its words hardest to read: nothing (a near-black page) for the light card, and for the dark card a white picture, as bright as the glass lets it through.
	const inTheWay = page.locator('[data-testid="signin-art"], .lhit');
	const card = page.locator('[data-signin-panel]');
	const readableOnCard = async (text: string) => {
		await expect(page.locator(text).first()).toBeVisible();
		await inTheWay.evaluateAll((all) => all.forEach((el) => (el.style.display = 'none')));
		for (const theme of ['light', 'dark'] as const) {
			await page.emulateMedia({ colorScheme: theme });
			await expect.poll(() => card.evaluate((el) => (el.classList.contains('light') ? 'light' : 'dark'))).toBe(theme);
			await card.evaluate((el) => {
				const white = 255 * Number(/brightness\((.+?)\)/.exec(getComputedStyle(el).backdropFilter)![1]);
				el.parentElement!.style.background = el.classList.contains('light') ? '' : `rgb(${white} ${white} ${white})`;
			});
			await axe(page, `${text} on the ${theme} setup card`, { include: text, only: ['color-contrast'], strict: true });
		}
		await card.evaluate((el) => (el.parentElement!.style.background = ''));
		await inTheWay.evaluateAll((all) => all.forEach((el) => (el.style.display = '')));
		await page.emulateMedia({ colorScheme: 'light' });
	};
	// In a short window the step's button is in view with nothing to scroll, and no row of the list above it lies over any part of it.
	const pressable = async (id: string, sizes: [width: number, height: number][]) => {
		const button = page.getByTestId(id);
		for (const [width, height] of sizes) {
			await page.setViewportSize({ width, height });
			const where = `${id} at ${width}x${height}`;
			const over = () => button.evaluate((b) => {
				const r = b.getBoundingClientRect();
				return [0.1, 0.3, 0.5, 0.7, 0.9].map((y) => document.elementFromPoint(r.left + r.width / 2, r.top + r.height * y)).filter((e) => !b.contains(e)).map((e) => (e instanceof HTMLElement ? e.dataset.testid || e.className : 'outside the window'));
			});
			await expect.soft(button, where).toBeInViewport({ ratio: 0.9 });
			await expect.soft.poll(over, { message: `what lies over ${where}` }).toEqual([]);
		}
		await page.setViewportSize({ width: 1280, height: 720 });
	};
	// In a very low window (a browser zoomed far in) the list keeps room for a whole row, so the last one can still be scrolled into view.
	const reachable = async (id: string) => {
		await page.setViewportSize({ width: 1280, height: 420 });
		await page.getByTestId(id).scrollIntoViewIfNeeded();
		await expect.soft(page.getByTestId(id), `${id} in a very low window`).toBeInViewport({ ratio: 0.9 });
		await page.setViewportSize({ width: 1280, height: 720 });
	};
	await page.goto('/');
	await expect(page).toHaveURL(/\/login/);
	// The bar walks Language, Welcome, then Account; each opens with its one button.
	await expect(page.getByTestId('setup-bar')).toHaveAttribute('data-phase', 'language');
	await expect(page.getByRole('heading', { name: 'Pick your languages' })).toBeVisible();
	await readableOnCard('.panel .hint');
	await page.getByTestId('setup-lang-go').click();
	await expect(page.getByTestId('setup-bar')).toHaveAttribute('data-phase', 'welcome');
	// Get started stays in view on a short window.
	const start = page.getByTestId('setup-start');
	await expect(start).toBeInViewport({ ratio: 0.9 });
	await start.click();
	await expect(page.getByRole('heading', { name: 'Your HolyArrs account' })).toBeVisible();

	// A laptop window (1080p at 150% leaves about 600 px): every field and the button are in view with nothing to scroll.
	for (const height of [720, 600]) {
		await page.setViewportSize({ width: 1280, height });
		for (const id of ['#name', '#display', '#password', '#pwAgain']) await expect(page.locator(id)).toBeInViewport({ ratio: 1 });
		await expect(page.getByRole('button', { name: 'Create account and continue' })).toBeInViewport({ ratio: 0.9 });
	}
	await page.setViewportSize({ width: 1280, height: 720 });

	// No setup code: whoever opens a fresh HolyArrs first makes the owner.
	const o = newOwner();
	await expect(page.getByLabel('Setup code')).toHaveCount(0);
	await setupSpacing();
	// The step bar: Account is lit on the form. Its stops are not links.
	await expect(page.getByTestId('setup-bar')).toHaveAttribute('data-phase', 'signin');
	await expect(page.getByTestId('setup-bar').getByRole('link')).toHaveCount(0);
	await readableOnCard('[data-testid="setup-bar"]');
	await readableOnCard('.pic .under');
	await page.getByLabel('Username').fill(o.name);
	await page.getByLabel('Password', { exact: true }).fill(o.password);
	// A password typed wrong: the message shows and the button stays in view under it.
	await page.getByLabel('Confirm password').fill(`${o.password}x`);
	const create = page.getByRole('button', { name: 'Create account and continue' });
	await create.click();
	await expect(page.getByRole('alert')).toBeInViewport({ ratio: 1 });
	await expect(create).toBeInViewport({ ratio: 0.9 });
	await page.getByLabel('Confirm password').fill(o.password);
	await create.click();

	// The wizard opens at Media server (optional), then Parts with the two ways in (import or start fresh).
	await expect(page).toHaveURL(/\/welcome\?first=1&step=server$/);
	const bar = page.getByTestId('setup-bar');
	await expect(bar).toHaveAttribute('data-phase', 'server');
	await expect(bar.locator('li.done')).toHaveCount(3);
	await expect(page.getByRole('heading', { name: 'Connect your media servers', level: 1 })).toBeVisible();
	await pressable('link-continue', [[1280, 600], [1280, 560]]);
	await reachable('link-silo');
	await page.setViewportSize({ width: 1280, height: 900 });
	await readableOnCard('.lwords .desc');
	await page.setViewportSize({ width: 1280, height: 720 });
	await page.getByTestId('link-continue').click();
	await expect(page).toHaveURL(/\/welcome\?first=1&step=parts$/);
	await expect(bar).toHaveAttribute('data-phase', 'parts');
	await expect(bar.locator('li.done')).toHaveCount(4);
	await expect(page.getByRole('heading', { name: 'What should HolyArrs do?', level: 1 })).toBeVisible();
	await expect(page.getByTestId('welcome-bring')).toBeVisible();
	await expect(page.getByTestId('welcome-fresh')).toBeVisible();
	await expect(page.getByText(/TMDB|read access token/)).toHaveCount(0);
	await expect(page.getByRole('navigation', { name: 'Main' })).toHaveCount(0);
	await scanFirstRun();
	// Phone width: the bar folds to one line and nothing scrolls sideways.
	for (const width of [390, 1280]) {
		await page.setViewportSize({ width, height: width === 390 ? 844 : 720 });
		await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
	}
	// An address past the first unfinished step (Done) opens Folders instead.
	await page.goto('/welcome?first=1&step=done');
	await expect(page).toHaveURL(/\/welcome\?first=1&step=folders$/);
	await expect(page.getByRole('heading', { name: /^Where.s your media\?$/, level: 1 })).toBeVisible();
	// Folders can be skipped or left to Hands-off mode on this step, but an address past it still opens it.
	await expect(page.getByTestId('folders-skip')).toBeVisible();
	// One button: no Continue while no folder is checked.
	await expect(page.getByTestId('folders-continue')).toHaveCount(0);
	await expect(page.getByTestId('folders-hands-off')).toBeVisible();
	await expect(bar).toHaveAttribute('data-phase', 'folders');
	await readableOnCard('.tiles .sub');
	await readableOnCard('.skip-setup');
	// A folder HolyArrs can't see says so in red, and the folder window follows the theme.
	const movies = page.getByRole('textbox', { name: 'Movies folder' });
	await movies.fill('/not/here');
	await readableOnCard('.seen.bad');
	await movies.fill('');
	await page.getByTestId('folder-new-movie-browse').click();
	await readableOnCard('.fb-title');
	await page.keyboard.press('Escape');
	await expect(page.getByTestId('folder-browse')).toHaveCount(0);
	// While an import still runs, every step says so under its title.
	await page.route('**/api/v1/migrate/moves', (r) => r.fulfill({ json: { moves: [{ id: 1, state: 'running' }] } }));
	await page.reload();
	await readableOnCard('[data-testid="import-running"]');
	await page.unroute('**/api/v1/migrate/moves');
	await page.setViewportSize({ width: 390, height: 844 });
	await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
	await page.setViewportSize({ width: 1280, height: 720 });
	// Back walks to Parts. Import: Continue works in every short window, and the last app can still be reached.
	await page.getByRole('button', { name: 'Back' }).click();
	await page.getByTestId('welcome-bring').click();
	await pressable('apps-continue', [[1280, 600], [1280, 720], [1280, 820], [1440, 789], [1440, 860]]);
	await reachable('welcome-import-bazarr');
	// One app's form: a refused key, then what comes over. Clearing the key drops what the check read, so nothing is imported.
	await page.getByTestId('welcome-import-radarr').click();
	await page.locator('#rs-host').fill('127.0.0.1');
	await page.locator('#rs-port').fill(String(oldRadarrPort));
	await page.locator('#move-key').fill('not-the-key');
	await page.getByTestId('read-check').click();
	await readableOnCard('.setup-read .form-error');
	await page.locator('#move-key').fill(oldKey);
	await page.getByTestId('read-check').click();
	await expect(page.getByTestId('read-reconnect')).toBeVisible();
	await readableOnCard('.setup-read .conn-ok');
	await readableOnCard('.setup-read .key-get');
	// Under the pointer it gets darker. axe can't see a brightness filter, so there must be none.
	await page.locator('.setup-read .key-get').hover();
	await expect(page.locator('.setup-read .key-get')).toHaveCSS('filter', 'none');
	await readableOnCard('.setup-read .key-get');
	await readableOnCard('.setup-read .hint');
	await readableOnCard('[data-testid="brings-counts"]');
	const dropped = page.waitForResponse((r) => r.request().method() === 'DELETE' && r.url().includes('/migrate/snapshots/'));
	await page.locator('#move-key').fill('');
	await dropped;
	await page.getByRole('button', { name: 'Back' }).click();
	await page.getByRole('button', { name: 'Back' }).click();
	await page.getByTestId('welcome-fresh').click();
	await expect(page.locator('.tile.on .tile-desc').first()).toBeVisible();
	await readableOnCard('.tiles');
	await page.getByRole('button', { name: 'Back' }).click();
	// The browser tests use every part: Music here, Requests through Invite family.
	await finishFirstRun(page, moviesDir, {
		tv: true,
		music: true,
		invite: true,
		onSubtitles: async () => {
			await readableOnCard('.wants .none');
			// The longest step in a MacBook's browser window.
			await page.goto('/welcome?first=1&step=sources');
			await expect(page.getByTestId('suggested-sites')).toBeVisible();
			await pressable('sources-continue', [[1440, 789]]);
			await page.goto('/welcome?first=1&step=subtitles');
		}
	});

	await page.goto('/');
	await expect(page).toHaveURL(/\/$/);
	await expect(page.getByRole('heading', { level: 1, name: 'Home' })).toBeVisible();
	await expect(page.getByTestId('home-greeting')).toContainText(/luis/i);
	const gettingStarted = page.getByRole('region', { name: 'Welcome to HolyArrs' });
	await expect(gettingStarted.getByText('1 of 4 done', { exact: true })).toBeVisible({ timeout: 35_000 });
	await expect(gettingStarted.getByText(/TMDB/)).toHaveCount(0);
	await expect(page.getByText('Metadata server is down')).toHaveCount(0);
	await expect(gettingStarted.getByRole('link', { name: /Choose a Library folder.*\(done\)/ })).toBeVisible();
});

test('sign out, wrong password, then sign in', async () => {
	await signOut(page);
	await expect(page).toHaveURL(/\/login/);
	await plainForm(page);
	await page.getByLabel('Name').fill('luis');
	await page.getByLabel('Password', { exact: true }).fill('wrong password');
	await page.getByRole('button', { name: 'Sign in', exact: true }).click();
	await expect(page.getByRole('alert')).toContainText(/wrong name or password/i);
	await signIn(page, owner());
});

test('the desktop menu reaches every destination and Back works', async () => {
	const nav = page.getByRole('navigation', { name: 'Main' }).first();
	const places: [string, RegExp, string][] = [
		['Movies', /\/library\?kind=movie$/, 'Movies'],
		['Downloads', /\/downloads$/, 'Downloads'],
		['Calendar', /\/calendar(\?view=[a-z]+)?$/, 'Calendar'],
		['History', /\/downloads\/history$/, 'History'],
		['Home', /\/$/, 'Home']
	];
	// A menu link may carry a status ("Settings, needs attention": a fresh
	// install has no key kit yet), so match the label up to the comma.
	const link = (label: string) => nav.getByRole('link', { name: new RegExp(`^${label}(,|$)`) });
	for (const [label, url, heading] of places) {
		await link(label).click();
		await expect(page).toHaveURL(url);
		await expect(page.getByRole('heading', { level: 1 })).toContainText(heading);
		await expect(link(label)).toHaveAttribute('aria-current', 'page');
		await expect(page.locator('.ui-sidebar a[aria-current="page"]')).toHaveCount(1);
	}
	// Search lives in the top bar; the rest are one level down.
	await page.getByTestId('search-box').click();
	await expect(page).toHaveURL(/\/search/);
	await page.getByTestId('search-close').click();
	await expect(page).not.toHaveURL(/\/search/);
	// Needs a decision lives on the Downloads rows now: its old address opens Downloads on Problems, then Review.
	await page.goto('/downloads/decide');
	await expect(page).toHaveURL(/\/downloads\?show=problems\.decide$/);
	await expect(page.getByRole('heading', { level: 1 })).toContainText('Downloads');
	// Settings swaps the side panel for its own sections, so it is checked here, not in the loop above.
	await link('Settings').click();
	await expect(page).toHaveURL(/\/settings$/);
	await expect(page.getByRole('heading', { level: 1 })).toContainText('Settings');
	await page.getByRole('navigation', { name: 'Main' }).first().getByRole('link', { name: 'Where to Send', exact: true }).click();
	await expect(page).toHaveURL(/\/settings\/alerts$/);
	await expect(page.getByRole('heading', { level: 1 })).toContainText('Where to Send');
	await page.goBack();
	await expect(page).toHaveURL(/\/settings$/);
	await page.goBack();
	await expect(page).toHaveURL(/\/downloads\?show=problems\.decide$/);
});

test('empty pages say what to do next', async () => {
	await page.goto('/library');
	await expect(page.getByRole('heading', { name: 'No movies yet' })).toBeVisible();
	await page.goto('/downloads');
	await expect(page.getByRole('heading', { name: 'No downloads yet' })).toBeVisible();
	// With no download at all, Held files is still one click away (no status row, no phone bar).
	await expect(page.getByRole('link', { name: 'Held files' })).toHaveAttribute('href', /\/library\/held$/);
	await page.setViewportSize({ width: 390, height: 844 });
	await expect(page.getByRole('link', { name: 'Held files' })).toBeVisible();
	await page.setViewportSize({ width: 1280, height: 720 });
	await page.goto('/calendar');
	await expect(page.getByRole('heading', { name: 'Nothing coming up' })).toBeVisible();
	await page.goto('/search');
	await expect(page.getByRole('heading', { name: 'Search', level: 1 })).toBeVisible();
	await expect(page.getByRole('combobox', { name: 'Search for a title, an artist or a person' })).toBeVisible();
});

test('searching Settings for Leaving soon opens Clean-up rules', async () => {
	await page.goto('/settings?q=leaving+soon');
	await page.getByTestId('setting-result').filter({ hasText: 'Clean-up rules' }).click();
	await expect(page).toHaveURL(/\/settings\/cleanup#cleanup$/);
	await expect(page.locator('#cleanup')).toBeInViewport();
});

test('settings pages render their forms', async () => {
	const pages: [string, string][] = [
		['/settings/library-folders', 'Folders'],
		['/settings/sources', 'Indexers'],
		['/settings/downloaders', 'Downloaders'],
		['/settings/download-handling', 'Download Handling'],
		['/settings/tmdb', 'Posters & Info'],
		['/settings/cleanup', 'Free up space'],
		['/settings/backups', 'Backups'],
		['/settings/sign-in', 'Sign-in'],
		['/settings/account', 'Account'],
		['/settings/home-explore', 'Home & Explore'],
		['/settings/email', 'Email'],
		['/settings/this-app', 'General']
	];
	for (const [url, heading] of pages) {
		await page.goto(url);
		await expect(page.getByRole('heading', { level: 1, name: heading })).toBeVisible();
	}
	await page.goto('/settings/tmdb');
	await expect(page.getByText('Answering', { exact: true })).toBeVisible();
	// Answering mode shows the optional OMDb key, and the TVDB key and PIN folded away until asked for; no TMDB token field.
	await expect(page.locator('#mk-tmdb_token')).toHaveCount(0);
	await expect(page.locator('input[type=password]')).toHaveCount(1);
	await page.getByTestId('metadata-tvdb-open').click();
	await expect(page.locator('input[type=password]')).toHaveCount(3);
	for (const id of ['#mk-tvdb_key', '#mk-omdb_key', '#mk-tvdb_pin']) await expect(page.locator(id)).toBeVisible();
	await expect(page.getByText(/read access token|TMDB key/i)).toHaveCount(0);
	// No credit lines in the app: they live on GitHub.
	await page.goto('/settings/backups');
	for (const p of ['Balanced', 'Light', 'Careful']) await expect(page.getByText(p, { exact: true })).toBeVisible();
	await page.goto('/settings/sign-in');
	await expect(page.getByText('Skip sign-in on my local network')).toBeVisible();
	await page.goto('/health?tab=about');
	await expect(page.getByText('0.0.0-skeleton', { exact: true })).toBeVisible();
	await page.goto('/settings/parts');
	const stages = page.getByTestId('control-stages');
	await expect(stages.getByRole('heading', { name: 'Background work' })).toBeVisible();
	for (const name of ['Backups', 'Download sync', 'Schedules', 'Session clean-up', 'Core workers']) {
		await expect(stages.getByTestId('control-stage').filter({ hasText: name })).toHaveAttribute('data-state', 'running');
	}
	// A running stage shows no state word (only states that are not the normal one do).
	await expect(stages.getByTestId('control-stage').filter({ hasText: 'Backups' })).toHaveAttribute('data-state', 'running');
	await expect(page.getByTestId('control-links').getByRole('heading', { name: 'Linked apps' })).toBeVisible();
});

test('the first-run Library folder keeps its health', async () => {
	await page.goto('/settings/library-folders');
	await expect(page.locator('#main').getByRole('listitem').getByText('Movies', { exact: true })).toBeVisible();
	await expect(page.locator('#main .folder .st span').first()).not.toHaveText(''); // the health word next to the status dot
});

test('make and revoke an API key', async () => {
	await page.goto('/settings/api');
	await page.getByLabel('Key name').fill('e2e script');
	await page.getByRole('button', { name: 'Make a key' }).click();
	await expect(page.getByText('It is shown only once')).toBeVisible();
	await expect(page.locator('code.key')).toContainText('hak_');
	await page.getByRole('button', { name: 'Revoke' }).click();
	await page.getByTestId('ask-yes').click();
	await expect(page.getByText('No API keys')).toBeVisible();
});

test('make a backup and see it listed', async () => {
	await page.goto('/settings/backups');
	await page.getByRole('button', { name: 'Back up now' }).click();
	await expect(page.getByRole('link', { name: 'Download' }).first()).toBeVisible();
	await page.getByRole('radio', { name: /Careful/ }).check();
	await expect(page.getByText('Backup plan saved')).toBeVisible();
});

test('download the key kit from Backups', async () => {
	await page.goto('/settings/backups');
	const got = page.waitForEvent('download');
	await page.getByRole('button', { name: 'Download key kit' }).click();
	expect((await got).suggestedFilename()).toMatch(/\.key$/);
	await expect(page.getByText('Key kit downloaded')).toBeVisible();
});

test('search, add a movie, and the Library updates live', async ({ browser }) => {
	// A second tab watches the Library while the first adds a movie.
	const watcher = await browser.newPage();
	await signIn(watcher, owner());
	await watcher.goto('/library');
	await expect(watcher.getByRole('heading', { name: 'No movies yet' })).toBeVisible();

	const dialog = await addFromSearch(page, 'Driftwood Moon', 'Driftwood Moon');
	await dialog.getByLabel('Search when added').uncheck();
	await dialog.getByRole('button', { name: 'Add to Library' }).click();
	await expect(page).toHaveURL(/\/library\/\d+/);

	await expect(watcher.locator('[data-testid="library-card"], [data-testid="library-row"]').first()).toBeVisible();
	await watcher.close();

	await expect(page.getByTestId('hero-library')).toBeVisible();
	await page.getByRole('button', { name: 'More actions', exact: true }).click();
	// A movie is added kept up to date, so the menu offers to stop that.
	await expect(page.getByRole('menuitem', { name: 'Stop keeping up to date' })).toBeVisible();
	await page.keyboard.press('Escape');
});

test('Home reads its rows from one bounded answer', async () => {
	const fullLibrary: string[] = [];
	const record = (request: import('@playwright/test').Request) => {
		if (new URL(request.url()).pathname === '/api/v1/titles') fullLibrary.push(request.url());
	};
	// Let the movie page the last test left finish its own reads first.
	await page.waitForLoadState('networkidle');
	page.on('request', record);
	try {
		const response = page.waitForResponse((answer) => new URL(answer.url()).pathname === '/api/v1/home' && answer.status() === 200);
		await page.goto('/');
		const home = await (await response).json();
		expect(Array.isArray(home.rows)).toBe(true);
		await expect(page.getByRole('heading', { level: 1 })).toContainText('Home');
		// Missing is not on Home: it has its own page and a sidebar link.
		expect(home.rows).not.toContain('missing');
		await expect(page.getByTestId('home-missing')).toHaveCount(0);
		expect(fullLibrary).toEqual([]);
	} finally {
		page.off('request', record);
	}
});

test('Library search debounces the indexed query and ignores stale results', async () => {
	await page.goto('/library');
	const canonical = await page.evaluate(async () => {
		const response = await fetch('/api/v1/titles');
		return (await response.json()).titles;
	});
	const driftwood = canonical.find((title: { name: string }) => title.name === 'Driftwood Moon');
	expect(driftwood).toBeTruthy();

	const calls: string[] = [];
	let answerSlow: (() => void) | undefined;
	const slow = new Promise<void>((resolve) => (answerSlow = resolve));
	await page.route('**/api/v1/titles?*', async (route) => {
		const query = new URL(route.request().url()).searchParams.get('q') ?? '';
		calls.push(query);
		if (query === 'slow alias') await slow;
		if (query === 'broken') return route.fulfill({ status: 500, json: { error: 'Library search failed.' } });
		const titles = query === 'alias café' || query === 'slow alias' ? [driftwood] : [];
		return route.fulfill({ json: { titles } });
	});

	const find = page.getByTestId('library-find-input');
	await libraryView(page, 'Posters');
	const cards = page.getByTestId('library-card');
	await find.fill('alias café');
	await page.waitForTimeout(100);
	expect(calls).not.toContain('alias café');
	await expect.poll(() => calls).toContain('alias café');
	await expect(cards.filter({ hasText: 'Driftwood Moon' })).toBeVisible();
	await libraryStatus(page, 'missing');
	await expect(cards.filter({ hasText: 'Driftwood Moon' })).toBeVisible();
	await libraryStatus(page, 'have');
	await expect(cards.filter({ hasText: 'Driftwood Moon' })).toHaveCount(0);
	await libraryStatus(page, 'all');

	await find.fill('drift');
	await expect(cards.filter({ hasText: 'Driftwood Moon' })).toBeVisible();
	await expect.poll(() => calls).toContain('drift');
	await expect(cards.filter({ hasText: 'Driftwood Moon' })).toBeVisible();
	await find.fill(String(driftwood.year));
	await expect(cards.filter({ hasText: 'Driftwood Moon' })).toBeVisible();

	await find.fill('slow alias');
	await expect.poll(() => calls).toContain('slow alias');
	await find.fill('nothing');
	await expect.poll(() => calls).toContain('nothing');
	await expect(cards).toHaveCount(0);
	answerSlow?.();
	await page.waitForTimeout(50);
	await expect(cards).toHaveCount(0);

	const beforeClear = calls.length;
	await find.fill('clear before debounce');
	await find.clear();
	await page.waitForTimeout(250);
	expect(calls).toHaveLength(beforeClear);
	await expect(cards).toHaveCount(canonical.length);

	await find.fill('broken');
	await expect(page.getByRole('alert')).toContainText('Library search failed.');
	// The Filter menu and the layout switch stay usable after a failed search.
	await expect(page.getByRole('button', { name: 'Sort & filter' })).toBeVisible();
	await expect(page.getByRole('radiogroup', { name: 'View' })).toBeVisible();
	await page.unroute('**/api/v1/titles?*');
});

test('desktop pages never scroll sideways', async () => {
	for (const url of ['/', '/library', '/search', '/downloads', '/calendar', '/settings']) {
		await page.goto(url);
		await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
		await noSidewaysScroll(page);
	}
});

test('a narrow desktop window with long words: the calendar never scrolls sideways', async () => {
	// The hover tips on the right-edge buttons used to stick out past the edge.
	const size = page.viewportSize();
	const me = await (await page.request.get('/api/v1/auth/me')).json();
	const lang = (language: string) => page.request.put('/api/v1/my/language', { data: { language }, headers: { 'X-CSRF-Token': me.csrf } });
	await lang('ru');
	try {
		for (const width of [390, 360]) {
			await page.setViewportSize({ width, height: 800 });
			await page.goto('/calendar');
			await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
			await noSidewaysScroll(page);
		}
	} finally {
		// Back to no kept language (as after the first run), so later specs' browser language choice counts.
		await lang('');
		if (size) await page.setViewportSize(size);
	}
});
