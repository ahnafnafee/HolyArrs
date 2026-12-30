import { expect, test, type Locator, type Page } from '@playwright/test';
import { mkdirSync, rmSync } from 'node:fs';
import { join } from 'node:path';
import { owner, signIn } from '../helpers/helpers.ts';
import { api, type Call } from '../helpers/api.ts';
import { tmp } from '../helpers/data-folder.ts';

// Settings > Folders: Add a folder sits above the folder groups and opens its form in a sheet in the middle of the screen,
// on a desktop and on a phone; each folder is a card that opens its own settings in a sheet the same way.
test.describe.configure({ mode: 'serial', timeout: 120_000 });

const root = join(tmp, 'folder-add-sheet');
let page: Page;
let call: Call;

/** centred checks the open sheet sits in the middle of the window and fits inside it. The page keeps a lane for its
 * scrollbar, so the sheet is centred beside that lane: equal margins on both sides, and on the top and bottom. */
async function centred(p: Page, sheet: Locator) {
	const box = (await sheet.boundingBox())!;
	const view = p.viewportSize()!;
	expect(box.x).toBeGreaterThanOrEqual(0);
	expect(box.y).toBeGreaterThanOrEqual(0);
	expect(box.x + box.width).toBeLessThanOrEqual(view.width);
	expect(box.y + box.height).toBeLessThanOrEqual(view.height);
	const m = await sheet.evaluate((el) => { const cs = getComputedStyle(el); return [cs.marginLeft, cs.marginRight, cs.marginTop, cs.marginBottom].map(parseFloat); });
	expect(Math.abs(m[0] - m[1])).toBeLessThanOrEqual(1);
	expect(Math.abs(m[2] - m[3])).toBeLessThanOrEqual(1);
	expect(m[0]).toBeGreaterThan(0);
}

async function folders(): Promise<{ id: number; path: string; label: string }[]> {
	return ((await (await call('GET', '/library-folders')).json()) as { library_folders: { id: number; path: string; label: string }[] }).library_folders;
}

test.beforeAll(async ({ browser }) => {
	rmSync(root, { recursive: true, force: true });
	mkdirSync(root, { recursive: true });
	page = await (await browser.newContext({ viewport: { width: 1280, height: 900 } })).newPage();
	await signIn(page, owner());
	call = await api(page);
});

test.afterAll(async () => {
	for (const f of await folders()) if (f.path.startsWith(root)) await call('DELETE', `/library-folders/${f.id}`);
});

test('the button sits above the first group, opens a centred sheet, and Cancel puts focus back on it', async () => {
	await page.goto('/settings/library-folders');
	const add = page.getByRole('button', { name: 'Add a folder' });
	const group = page.locator('#main .fl-group').first();
	await expect(group).toBeVisible();
	expect((await add.boundingBox())!.y).toBeLessThan((await group.boundingBox())!.y);

	await add.click();
	const sheet = page.locator('dialog[open]');
	await expect(sheet.getByRole('heading', { name: 'Add a Library folder' })).toBeVisible();
	await centred(page, sheet);
	await expect(add).toBeAttached();
	await sheet.getByLabel('Folder path').fill(join(root, 'cancelled'));
	await sheet.getByRole('button', { name: 'Cancel' }).click();
	await expect(page.locator('dialog[open]')).toHaveCount(0);
	await expect(add).toBeFocused();

	// Escape closes it the same way.
	await add.click();
	await expect(sheet.getByLabel('Folder path')).toBeVisible();
	await page.keyboard.press('Escape');
	await expect(page.locator('dialog[open]')).toHaveCount(0);
	await expect(add).toBeFocused();
	expect((await folders()).some((f) => f.path.includes('cancelled'))).toBe(false);
});

test('an empty path says what is needed and keeps the sheet open', async () => {
	await page.goto('/settings/library-folders');
	await page.getByRole('button', { name: 'Add a folder' }).click();
	const sheet = page.locator('dialog[open]');
	await sheet.getByLabel('Folder path').fill('');
	await sheet.getByRole('button', { name: 'Add', exact: true }).click();
	await expect(sheet.getByRole('alert')).toHaveText('The path inside the container, if you use Docker.');
	await expect(sheet).toBeVisible();
	// Closing and opening again starts without the old error.
	await sheet.getByRole('button', { name: 'Cancel' }).click();
	await expect(page.locator('dialog[open]')).toHaveCount(0);
	await page.getByRole('button', { name: 'Add a folder' }).click();
	await expect(sheet.getByRole('alert')).toHaveCount(0);
	// Also when it opens again before it had time to close.
	await sheet.getByRole('button', { name: 'Add', exact: true }).click();
	await expect(sheet.getByRole('alert')).toBeVisible();
	await page.evaluate(() => {
		const press = (e: Element | undefined | null) => (e as HTMLElement).click();
		press([...document.querySelectorAll('dialog[open] button')].find((b) => b.textContent!.trim() === 'Cancel'));
		press(document.querySelector('.fl-add button'));
	});
	await expect(sheet.getByRole('alert')).toHaveCount(0);
	await expect(sheet).toBeVisible();
	await page.keyboard.press('Escape');
});

test('adding a folder closes the sheet and shows its card with the full path', async () => {
	const path = join(root, 'a-rather-long-folder-name-that-has-to-wrap-inside-its-card', 'and-one-more-level-of-nesting', 'Movies');
	mkdirSync(path, { recursive: true });
	await page.goto('/settings/library-folders');
	await page.getByRole('button', { name: 'Add a folder' }).click();
	const sheet = page.locator('dialog[open]');
	await sheet.getByLabel('Folder path').fill(path);
	await sheet.getByRole('textbox', { name: /^Name/ }).fill('Sheet movies');
	await sheet.getByRole('button', { name: 'Add', exact: true }).click();
	await expect(page.locator('dialog[open]')).toHaveCount(0);
	await expect(page.getByText('Library folder added')).toBeVisible();
	const made = (await folders()).find((f) => f.path === path)!;
	const card = page.locator(`#main #folder-${made.id}`);
	await expect(card).toBeVisible();
	await expect(card.locator('.name')).toHaveText('Sheet movies');
	await expect(card.locator('.where')).toHaveText(path);
	// The path wraps inside the card instead of running out of it.
	const where = (await card.locator('.where').boundingBox())!;
	const box = (await card.boundingBox())!;
	expect(where.x + where.width).toBeLessThanOrEqual(box.x + box.width);
	await expect(page.getByRole('button', { name: 'Add a folder' })).toBeFocused();
});

test('a folder card opens its settings in a wide centred sheet, and closing puts focus back on the card', async () => {
	const made = (await folders()).find((f) => f.label === 'Sheet movies')!;
	await page.goto('/settings/library-folders');
	const open = page.locator(`#main #folder-${made.id}`).getByTestId('folder-open');
	await expect(open).toHaveAccessibleName('Sheet movies');
	await open.click();
	const sheet = page.locator('dialog[open]');
	await expect(sheet.getByRole('heading', { name: 'Sheet movies' })).toBeVisible();
	await centred(page, sheet);
	// Wider than the old 560px box on a large screen.
	expect((await sheet.boundingBox())!.width).toBeGreaterThan(700);
	const settings = sheet.getByTestId('folder-settings');
	await expect(settings.getByTestId('folder-quality')).toBeVisible();
	await expect(settings.getByRole('button', { name: 'Remove' })).toBeVisible();
	await expect(settings.getByLabel('Tags for new titles')).toBeVisible();
	// Rename from the sheet; the card and the sheet's title follow.
	await settings.getByRole('button', { name: 'Rename' }).click();
	await settings.getByRole('textbox', { name: 'Name' }).fill('Sheet movies two');
	await settings.getByRole('button', { name: 'Save' }).click();
	await expect(sheet.getByRole('heading', { name: 'Sheet movies two' })).toBeVisible();
	await page.keyboard.press('Escape');
	await expect(page.locator('dialog[open]')).toHaveCount(0);
	await expect(open).toBeFocused();
	await expect(page.locator(`#main #folder-${made.id} .name`)).toHaveText('Sheet movies two');
});

test('a link to #folder-ID opens that folder', async () => {
	const made = (await folders()).find((f) => f.path.startsWith(root))!;
	// Arrive from another page, as from a Library card: a new hash on the open page alone does not load it again.
	await page.goto('/settings');
	await page.goto(`/settings/library-folders#folder-${made.id}`);
	const sheet = page.locator('dialog[open]');
	await expect(sheet.getByTestId('folder-settings')).toHaveAttribute('data-id', String(made.id));
	await page.keyboard.press('Escape');
	await expect(page.locator(`#main #folder-${made.id} .open`)).toBeFocused();
});

test('the card gets the focus back even when the browser hands it to something else', async () => {
	const [a] = await two();
	await page.goto('/settings');
	await page.goto(`/settings/library-folders#folder-${a.id}`);
	await expect(page.locator('dialog[open]').getByTestId('folder-settings')).toHaveAttribute('data-id', String(a.id));
	// What a link does now and then: another control holds the focus as the window closes.
	await page.evaluate(() => document.addEventListener('close', () => document.querySelector<HTMLElement>('.fl-add button')!.focus(), { capture: true, once: true }));
	await page.keyboard.press('Escape');
	await expect(page.locator('dialog[open]')).toHaveCount(0);
	await expect(page.locator(`#main #folder-${a.id} .open`)).toBeFocused();
});

/** two gives two folders side by side, for what must not cross from one to the other. */
async function two(): Promise<{ id: number; path: string }[]> {
	const have = await folders();
	return Promise.all(['first', 'second'].map(async (name) => {
		const path = join(root, name);
		mkdirSync(path, { recursive: true });
		return have.find((f) => f.path === path) ?? ((await (await call('POST', '/library-folders', { kind: 'movie', path, label: `The ${name} folder` })).json()) as { id: number; path: string });
	}));
}
const openCard = (id: number) => page.locator(`#main #folder-${id}`).getByTestId('folder-open').click();
const refused = { status: 500, contentType: 'application/json', body: JSON.stringify({ error: { code: 'internal', message: 'The disk said no' } }) };

for (const [name, box] of [['Look only', 'look-only'], ['Movies are files right in this folder', 'flat']]) {
	test(`${name}: a tick the server refused goes back, and never shows on another folder`, async () => {
		const [a, b] = await two();
		await page.goto('/settings/library-folders');
		await page.route(`**/api/v1/library-folders/${a.id}`, (r) => (r.request().method() === 'PUT' ? r.fulfill(refused) : r.continue()));
		await openCard(a.id);
		const tick = page.getByTestId(`${box}-${a.id}`);
		await tick.click();
		await expect(page.getByText("Couldn't save")).toBeVisible();
		await expect(tick).not.toBeChecked();
		await page.keyboard.press('Escape');
		await openCard(b.id);
		await expect(page.getByTestId(`${box}-${b.id}`)).not.toBeChecked();
		await page.unrouteAll({ behavior: 'wait' });
	});
}

test('a slow save on one folder leaves the next one alone', async () => {
	const [a, b] = await two();
	await page.goto('/settings/library-folders');
	let answer = () => {};
	const held = new Promise<void>((done) => (answer = done));
	await page.route(`**/api/v1/library-folders/${a.id}`, async (r) => { if (r.request().method() === 'PUT') await held; await r.continue(); });
	await openCard(a.id);
	const saved = page.waitForResponse((r) => r.url().endsWith(`/library-folders/${a.id}`) && r.request().method() === 'PUT');
	await page.getByTestId(`na-${a.id}`).fill('it');
	await page.getByTestId(`na-${a.id}`).press('Tab');
	await page.keyboard.press('Escape');
	await openCard(b.id);
	const other = page.getByTestId(`na-${b.id}`);
	await expect(other).toHaveValue('');
	answer();
	await saved;
	await page.waitForTimeout(300);
	await expect(other).toHaveValue('');
	await page.unrouteAll({ behavior: 'wait' });
	await call('PUT', `/library-folders/${a.id}`, { new_title_audio: [] });
});

for (const how of ['Enter', 'the button']) {
	test(`a refused Change path sent with ${how} is told even when the window was closed, and never under another folder`, async () => {
		const [a, b] = await two();
		await page.goto('/settings/library-folders');
		let answer = () => {};
		const held = new Promise<void>((done) => (answer = done));
		await page.route(`**/api/v1/library-folders/${a.id}/path`, async (r) => { await held; await r.fulfill(refused); });
		await openCard(a.id);
		await page.getByTitle('Change the path of').click();
		const form = page.locator('form.mv');
		await page.locator(`#mv-${a.id}`).fill('/somewhere/else');
		if (how === 'Enter') await page.locator(`#mv-${a.id}`).press('Enter');
		else await form.getByRole('button', { name: 'Change path' }).click();
		await expect(page.locator(`#mv-${a.id}`)).not.toBeEditable();
		// The check can take minutes on a big folder: Escape still closes the window.
		await page.keyboard.press('Escape');
		await expect(page.locator('dialog[open]')).toHaveCount(0);
		await openCard(b.id);
		await page.getByTitle('Change the path of').click();
		await expect(form.getByRole('button', { name: 'Change path' })).toBeEnabled();
		answer();
		await expect(page.getByText("Couldn't save")).toBeVisible();
		await expect(form).toBeVisible();
		await expect(form.locator('.form-error')).toHaveCount(0);
		await page.unrouteAll({ behavior: 'wait' });
	});
}

test('Look only that was saved stays ticked when the check after it fails, and says which of the two failed', async () => {
	const [a] = await two();
	await page.goto('/settings/library-folders');
	await page.route(`**/api/v1/library-folders/${a.id}/check`, (r) => r.fulfill(refused));
	await openCard(a.id);
	const tick = page.getByTestId(`look-only-${a.id}`);
	await tick.click();
	await expect(page.getByText("Couldn't check folder")).toBeVisible();
	await expect(tick).toBeChecked();
	await page.unrouteAll({ behavior: 'wait' });
	await call('PUT', `/library-folders/${a.id}`, { look_only: false });
});

test('a path check on one folder leaves the other free, and stays busy while the other saves', async () => {
	const [a, b] = await two();
	await page.goto('/settings/library-folders');
	let answer = () => {};
	const held = new Promise<void>((done) => (answer = done));
	await page.route(`**/api/v1/library-folders/${a.id}/path`, async (r) => { await held; await r.fulfill(refused); });
	await openCard(a.id);
	await page.getByTitle('Change the path of').click();
	await page.locator(`#mv-${a.id}`).fill('/somewhere/else');
	await page.locator(`#mv-${a.id}`).press('Enter');
	await page.keyboard.press('Escape');
	await openCard(b.id);
	const saved = page.waitForResponse((r) => r.url().endsWith(`/library-folders/${b.id}`) && r.request().method() === 'PUT');
	await page.getByTestId(`flat-${b.id}`).click();
	await saved;
	await expect(page.getByTestId(`flat-${b.id}`)).toBeEnabled();
	await page.keyboard.press('Escape');
	await openCard(a.id);
	await expect(page.getByTitle('Change the path of')).toBeDisabled();
	answer();
	await expect(page.getByTitle('Change the path of')).toBeEnabled();
	await page.unrouteAll({ behavior: 'wait' });
	await call('PUT', `/library-folders/${b.id}`, { flat: false });
});

test('a refused Add a folder is told even when the window was closed', async () => {
	await page.goto('/settings/library-folders');
	let answer = () => {};
	const held = new Promise<void>((done) => (answer = done));
	await page.route('**/api/v1/library-folders', async (r) => { if (r.request().method() !== 'POST') return r.continue(); await held; await r.fulfill(refused); });
	await page.getByRole('button', { name: 'Add a folder' }).click();
	await page.getByLabel('Folder path').fill('/somewhere/new');
	await page.getByLabel('Folder path').press('Enter');
	await page.keyboard.press('Escape');
	await expect(page.locator('dialog[open]')).toHaveCount(0);
	answer();
	await expect(page.getByText("Couldn't save")).toBeVisible();
	await page.unrouteAll({ behavior: 'wait' });
});

test('a music folder leaves out what only movies and shows have, and a long quality name is shown in full', async () => {
	const path = join(root, 'music');
	mkdirSync(path, { recursive: true });
	const { id } = (await (await call('POST', '/library-folders', { kind: 'music', path, label: 'Records' })).json()) as { id: number };
	const long = 'Lossless first, then the best lossy file until a better one turns up';
	const { pick_rules } = (await (await call('GET', '/pick-rules')).json()) as { pick_rules: { id: number; name: string; kinds: string[] }[] };
	const own = pick_rules.find((x) => x.kinds.includes('music'))!;
	await call('PUT', `/library-folders/${id}`, { default_pick_rules_id: own.id });
	await page.route('**/api/v1/pick-rules', (r) => r.fulfill({ json: { pick_rules: pick_rules.map((x) => (x.id === own.id ? { ...x, name: long } : x)) } }));
	await page.setViewportSize({ width: 390, height: 844 });
	await page.goto('/settings/library-folders');
	const value = page.locator(`#main #folder-${id} .qv`);
	await expect(value).toHaveText(long);
	expect(await value.evaluate((el) => el.scrollWidth <= el.clientWidth + 1)).toBe(true);
	await openCard(id);
	await expect(page.getByTestId(`look-only-${id}`)).toBeVisible();
	const inWindow = page.getByTestId('folder-quality').locator('.qv');
	await expect(inWindow).toHaveText(long);
	expect(await inWindow.evaluate((el) => el.scrollWidth <= el.clientWidth + 1)).toBe(true);
	await expect(page.getByTestId(`na-${id}`)).toHaveCount(0);
	await expect(page.getByTestId(`flat-${id}`)).toHaveCount(0);
	await expect(page.getByTestId('folder-process')).toHaveCount(0);
	await page.setViewportSize({ width: 1280, height: 900 });
	await page.unrouteAll({ behavior: 'wait' });
});

test('a folder on another drive, or one that cannot be written to, says so and shows no free space it does not have', async () => {
	const [a, b] = await two();
	await page.route('**/api/v1/library-folders', async (r) => {
		if (r.request().method() !== 'GET') return r.continue();
		const got = await r.fetch();
		const list = (await got.json()) as { library_folders: Record<string, unknown>[] };
		for (const f of list.library_folders) if (f.id === a.id) Object.assign(f, { health: 'missing', health_reason: 'server words', other_drive: true });
		for (const f of list.library_folders) if (f.id === b.id) Object.assign(f, { health: 'read_only', health_reason: 'cannot write here', free_space: 0 });
		await r.fulfill({ response: got, json: list });
	});
	await page.goto('/settings/library-folders');
	const card = page.locator(`#main #folder-${a.id}`);
	await expect(card).toContainText('Not the usual drive');
	await expect(card).not.toContainText('server words');
	await expect(card).toContainText('Check that the drive or share is mounted');
	// The disk under an absent drive is not this folder's free space.
	await expect(card).not.toContainText('free');
	const locked = page.locator(`#main #folder-${b.id}`);
	await expect(locked).toContainText('Cannot write here');
	await expect(locked).not.toContainText('free');
	await openCard(a.id);
	await expect(page.getByTestId(`other-drive-${a.id}`).getByRole('button')).toBeVisible();
	await page.unrouteAll({ behavior: 'wait' });
});

test('removing the last folder puts focus on Add a folder', async () => {
	const [a] = await two();
	await page.route('**/api/v1/library-folders', async (r) => {
		if (r.request().method() !== 'GET') return r.continue();
		const got = await r.fetch();
		const list = (await got.json()) as { library_folders: { id: number }[] };
		await r.fulfill({ response: got, json: { ...list, library_folders: list.library_folders.filter((f) => f.id === a.id) } });
	});
	await page.route(`**/api/v1/library-folders/${a.id}`, (r) => (r.request().method() === 'DELETE' ? r.fulfill({ status: 204 }) : r.continue()));
	await page.goto('/settings/library-folders');
	await openCard(a.id);
	// The window keeps its title until it is closed: it never goes blank first.
	const title = page.locator('dialog[open] h2').first();
	await title.evaluate((h) => new MutationObserver(() => { if (!h.textContent!.trim()) document.body.dataset.blank = 'yes'; }).observe(h, { childList: true, characterData: true, subtree: true }));
	await page.getByRole('button', { name: 'Remove' }).click();
	await page.getByRole('dialog').last().getByRole('button', { name: 'Remove', exact: true }).click();
	await expect(page.locator('dialog[open]')).toHaveCount(0);
	await expect(page.getByRole('button', { name: 'Add a folder' })).toBeFocused();
	expect(await page.evaluate(() => document.body.dataset.blank)).toBeUndefined();
	await page.unrouteAll({ behavior: 'wait' });
});

test('right to left on a phone: a folder\'s window mirrors, fits, and says why the folder cannot be used', async () => {
	const [a] = await two();
	await page.route('**/api/v1/library-folders', async (r) => {
		const got = await r.fetch();
		const list = (await got.json()) as { library_folders: { id: number }[] };
		await r.fulfill({ response: got, json: { ...list, library_folders: list.library_folders.map((f) => (f.id === a.id ? { ...f, health: 'read_only', free_space: 0 } : f)) } });
	});
	await page.setViewportSize({ width: 390, height: 844 });
	await page.goto('/settings/library-folders');
	await openCard(a.id);
	// Set once the page is up: loading sets the language's own direction.
	await page.evaluate(() => document.documentElement.setAttribute('dir', 'rtl'));
	const settings = page.getByTestId('folder-settings');
	await expect(settings.getByRole('link', { name: 'Why?' })).toHaveAttribute('href', /start\/folders\/#if-it-does-not-work$/);
	// Asked again until the opening animation has ended; both are read in one go, so they belong to the same frame.
	await expect.poll(() => settings.evaluate((el) => Math.abs(el.getBoundingClientRect().right - el.querySelector('.st')!.getBoundingClientRect().right))).toBeLessThanOrEqual(1);
	expect(await page.locator('dialog[open] .body').evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
	await page.keyboard.press('Escape');
	await page.setViewportSize({ width: 1280, height: 900 });
	await page.unrouteAll({ behavior: 'wait' });
});

test('?add opens the sheet straight away', async () => {
	await page.goto('/settings/library-folders?add');
	const sheet = page.locator('dialog[open]');
	await expect(sheet.getByLabel('Folder path')).toBeVisible();
	await centred(page, sheet);
	await sheet.getByRole('button', { name: 'Close' }).click();
	await expect(page.locator('dialog[open]')).toHaveCount(0);
	await expect(page.getByRole('button', { name: 'Add a folder' })).toBeVisible();
});

test('phone: the sheet is centred, scrolls, and its buttons stay in reach', async ({ browser }) => {
	const ph = await (await browser.newContext({ viewport: { width: 390, height: 664 }, isMobile: true, hasTouch: true })).newPage();
	await signIn(ph, owner());
	await ph.goto('/settings/library-folders?add');
	const sheet = ph.locator('dialog[open]');
	await expect(sheet.getByLabel('Folder path')).toBeVisible();
	await centred(ph, sheet);
	const body = sheet.locator('.body');
	expect(await body.evaluate((el) => el.scrollHeight > el.clientHeight)).toBe(true);
	await body.evaluate((el) => el.scrollTo(0, el.scrollHeight));
	await expect(sheet.getByLabel('Look only: never change files here')).toBeInViewport();
	await expect(sheet.getByRole('button', { name: 'Add', exact: true })).toBeInViewport();
	await sheet.getByRole('button', { name: 'Cancel' }).click();
	await expect(ph.locator('dialog[open]')).toHaveCount(0);
	// The folder cards fit the phone with no sideways scrolling, and a card's sheet is centred and scrolls too.
	expect(await ph.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
	const card = ph.locator('#main .folder').filter({ hasText: 'Sheet movies' }).getByTestId('folder-open');
	await card.click();
	const settings = ph.locator('dialog[open]');
	await expect(settings.getByTestId('folder-settings')).toBeVisible();
	await centred(ph, settings);
	const scroll = settings.locator('.body');
	await scroll.evaluate((el) => el.scrollTo(0, el.scrollHeight));
	await expect(settings.getByTestId('folder-settings').locator('.only').last()).toBeInViewport();
	await settings.getByRole('button', { name: 'Close' }).click();
	await expect(card).toBeFocused();
	await ph.context().close();
});
