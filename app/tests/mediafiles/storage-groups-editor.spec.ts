import { expect, test, type Locator, type Page } from '@playwright/test';
import { mkdirSync, readdirSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { owner, signIn } from '../helpers/helpers.ts';
import { api, type Call } from '../helpers/api.ts';
import { tmp } from '../helpers/data-folder.ts';

// #1733: the storage group editor shows one tab per kind of folder, orders each
// kind on its own, and is not closed by a drag that crosses its edge.
test.describe.configure({ mode: 'serial', timeout: 120_000 });

const root = join(tmp, 'storage-tabs');
const made: { kind: string; label: string }[] = [
	{ kind: 'movie', label: 'Tabs movies A' },
	{ kind: 'movie', label: 'Tabs movies B' },
	{ kind: 'show', label: 'Tabs shows A' },
	{ kind: 'show', label: 'Tabs shows B' }
];
let page: Page;
let call: Call;

async function openEditor(): Promise<Locator> {
	await page.goto('/settings/library-folders');
	const use = page.getByLabel('Use storage groups');
	const add = page.getByRole('button', { name: 'Add a group' });
	// The switch shows before the saved state has loaded; turn it on only when the groups stay hidden.
	await expect(use).toBeVisible();
	await expect(add).toBeVisible({ timeout: 3_000 }).catch(async () => {
		await use.click();
		await expect(add).toBeVisible();
	});
	await add.click();
	const sheet = page.locator('dialog[open]');
	await expect(sheet.getByTestId('storage-min-free')).toBeVisible();
	return sheet;
}

/** drag presses at from and lets go at to, with the mouse, as a text selection does. */
async function drag(from: { x: number; y: number }, to: { x: number; y: number }) {
	await page.mouse.move(from.x, from.y);
	await page.mouse.down();
	await page.mouse.move(to.x, to.y, { steps: 8 });
	await page.mouse.up();
}

test.beforeAll(async ({ browser }) => {
	page = await (await browser.newContext({ viewport: { width: 1280, height: 900 } })).newPage();
	await signIn(page, owner());
	call = await api(page);
	for (const f of made) {
		const path = join(root, f.label.replaceAll(' ', '-'));
		mkdirSync(path, { recursive: true });
		const r = await call('POST', '/library-folders', { kind: f.kind, label: f.label, path });
		expect(r.status(), await r.text()).toBe(201);
	}
});

test('a drag across the edge keeps the editor open; a click outside closes it', async () => {
	const sheet = await openEditor();
	const field = sheet.getByTestId('storage-min-free');
	const box = (await field.boundingBox())!;
	const inside = { x: box.x + 10, y: box.y + box.height / 2 };
	const outside = { x: 8, y: 450 };
	await drag(inside, outside);
	await expect(sheet).toBeVisible();
	await drag(outside, inside);
	await expect(sheet).toBeVisible();
	// Also when the drag ends on plain text rather than in a field.
	const text = (await sheet.getByText('How a folder is picked').boundingBox())!;
	await drag(outside, { x: text.x + 10, y: text.y + text.height / 2 });
	await expect(sheet).toBeVisible();
	await page.mouse.click(outside.x, outside.y);
	await expect(page.locator('dialog[open]')).toHaveCount(0);
});

test('each kind has its own tab, count and order, and the order is saved per kind', async () => {
	const sheet = await openEditor();
	const tabs = sheet.getByTestId('storage-folder-kind');
	await expect(tabs).toBeVisible();
	await sheet.getByLabel('Name').fill('Tabs group');
	for (const label of ['Tabs movies A', 'Tabs movies B']) await sheet.getByRole('checkbox', { name: label }).check();
	await expect(sheet.getByRole('checkbox', { name: 'Tabs shows A' })).toHaveCount(0);
	await tabs.getByRole('radio', { name: /^Shows/ }).click();
	for (const label of ['Tabs shows A', 'Tabs shows B']) await sheet.getByRole('checkbox', { name: label }).check();
	await expect(tabs.getByRole('radio', { name: /^Movies/ })).toContainText('(2)');
	await expect(tabs.getByRole('radio', { name: /^Shows/ })).toContainText('(2)');
	const order = sheet.locator('ol.order .what');
	await sheet.locator('ol.order li').filter({ hasText: 'Tabs shows B' }).getByRole('button', { name: 'Up' }).click();
	await expect(order).toHaveText(['Tabs shows B', 'Tabs shows A']);
	await tabs.getByRole('radio', { name: /^Movies/ }).click();
	await expect(order).toHaveText(['Tabs movies A', 'Tabs movies B']);
	const saved = page.waitForResponse((r) => r.url().endsWith('/api/v1/storage-groups') && r.request().method() === 'POST');
	await sheet.getByTestId('storage-save').click();
	const res = await saved;
	expect(res.status()).toBe(201);
	const ids = (res.request().postDataJSON() as { library_folder_ids: number[] }).library_folder_ids;
	const all = ((await (await call('GET', '/library-folders')).json()) as { library_folders: { id: number; label: string }[] }).library_folders;
	const name = (id: number) => all.find((f) => f.id === id)?.label;
	expect(ids.map(name).filter((n) => n?.startsWith('Tabs shows'))).toEqual(['Tabs shows B', 'Tabs shows A']);
	expect(ids.map(name).filter((n) => n?.startsWith('Tabs movies'))).toEqual(['Tabs movies A', 'Tabs movies B']);
	const groups = ((await (await call('GET', '/storage-groups')).json()) as { storage_groups?: { id: number; name: string }[] }).storage_groups ?? [];
	for (const g of groups.filter((x) => x.name === 'Tabs group')) await call('DELETE', `/storage-groups/${g.id}`);
});

test('the tabs fit on a phone in every language, right to left too', async () => {
	// Other languages live in HolyArrs-Languages now (#2102). With HOLYARRS_LANGUAGES_DIR pointing at its
	// languages folder every language is checked; without it, English plus the longest and the right-to-left
	// words from 1.4.0's packs.
	const words: Record<string, string[]> = {
		hy: ['Ֆիլմեր', 'Սերիալներ', 'Երաժշտություն'],
		sw: ['Filamu', 'Vipindi vya TV', 'Muziki'],
		fil: ['Mga Pelikula', 'Mga Show', 'Musika'],
		cy: ['Ffilmiau', 'Sioeau', 'Cerddoriaeth'],
		km: ['ភាពយន្ត', 'កម្មវិធីភាគ', 'តន្ត្រី'],
		zu: ['Amafilimu', 'Izinhlelo', 'Umculo'],
		fa: ['فیلم\u200cها', 'سریال\u200cها', 'موسیقی'],
		ar: ['أفلام', 'مسلسلات', 'موسيقى'],
		he: ['סרטים', 'סדרות', 'מוזיקה']
	};
	const read = (dir: string, l: string) => {
		const all: Record<string, string> = {};
		for (const f of readdirSync(join(dir, l)).filter((f) => f.endsWith('.json'))) Object.assign(all, JSON.parse(readFileSync(join(dir, l, f), 'utf8')));
		return ['movies', 'shows', 'music'].map((k) => all[`settings.libraryFolders.${k}`]);
	};
	words.en = read(join(dirname(fileURLToPath(import.meta.url)), '../../frontend/src/lib/core/i18n/messages'), 'en');
	const packs = process.env.HOLYARRS_LANGUAGES_DIR;
	if (packs) {
		for (const l of readdirSync(packs).filter((d) => !d.includes('.'))) words[l] = read(packs, l);
		expect(Object.keys(words).length).toBeGreaterThanOrEqual(50);
	}
	for (const [l, ws] of Object.entries(words)) expect(ws.every(Boolean), l).toBe(true);
	await page.setViewportSize({ width: 390, height: 844 });
	const sheet = await openEditor();
	// Each language's words, with a two-digit count, go into the real tabs one after another.
	const wide = await sheet.getByTestId('storage-folder-kind').evaluate((el, words) => {
		const buttons = [...el.querySelectorAll('button')];
		const bad: string[] = [];
		for (const [l, ws] of Object.entries(words)) {
			document.documentElement.dir = ['ar', 'fa', 'he', 'ur', 'ps', 'ckb', 'sd'].includes(l) ? 'rtl' : 'ltr';
			buttons.forEach((b, i) => (b.textContent = `${ws[i]} (12)`));
			buttons.forEach((b) => { if (b.scrollWidth > b.clientWidth + 1) bad.push(`${l}: ${b.textContent}`); });
		}
		document.documentElement.dir = 'ltr';
		return bad;
	}, words);
	expect(wide).toEqual([]);
});

test('on this page the editor sits in the middle of the screen, on a phone and on a desktop', async () => {
	for (const size of [{ width: 390, height: 844 }, { width: 1280, height: 900 }]) {
		await page.setViewportSize(size);
		const sheet = await openEditor();
		// Centred beside the page's scrollbar lane: equal margins on both sides and on the top and bottom, inside the window.
		const box = (await sheet.boundingBox())!;
		expect(box.x).toBeGreaterThanOrEqual(0);
		expect(box.x + box.width).toBeLessThanOrEqual(size.width);
		expect(box.y + box.height).toBeLessThanOrEqual(size.height);
		const m = await sheet.evaluate((el) => { const cs = getComputedStyle(el); return [cs.marginLeft, cs.marginRight, cs.marginTop, cs.marginBottom].map(parseFloat); });
		expect(Math.abs(m[0] - m[1])).toBeLessThanOrEqual(1);
		expect(Math.abs(m[2] - m[3])).toBeLessThanOrEqual(1);
		expect(m[0]).toBeGreaterThan(0);
		await expect(sheet.getByTestId('storage-save')).toBeAttached();
		await page.keyboard.press('Escape');
		await expect(page.locator('dialog[open]')).toHaveCount(0);
		await expect(page.getByRole('button', { name: 'Add a group' })).toBeFocused();
	}
});
