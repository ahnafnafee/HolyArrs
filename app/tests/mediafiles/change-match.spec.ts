import { expect, test, type Page } from '@playwright/test';
import { existsSync, mkdirSync, rmSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { api } from '../helpers/api.ts';
import { axe } from '../helpers/axe.ts';
import { tmp } from '../helpers/data-folder.ts';
import { noSidewaysScroll, owner, signIn, titleAction } from '../helpers/helpers.ts';

// Change match: a movie, a show and an artist were adopted as another one
// with the same name. The owner picks the right one from the title's More
// actions; the files stay on disk where they are and belong to the right one.
test.describe.configure({ mode: 'serial' });

const root = join(tmp, 'change-match');
const files = {
	movie: join(root, 'movies', 'Tin Observatory', 'Tin.Observatory.2024.1080p.WEB-DL.H264-LAB.mkv'),
	one: join(root, 'shows', 'Amber Causeway', 'Season 1', 'Amber.Causeway.S01E01.1080p.WEB-DL.H264-LAB.mkv'),
	gone: join(root, 'shows', 'Amber Causeway', 'Season 1', 'Amber.Causeway.S01E02.1080p.WEB-DL.H264-LAB.mkv'),
	later: join(root, 'shows', 'Amber Causeway', 'Season 2', 'Amber.Causeway.S02E01.1080p.WEB-DL.H264-LAB.mkv'),
	song: join(root, 'music', 'Pale Kites', 'Long String (2015)', '01 - Song 1.1.mp3'),
	song2: join(root, 'music', 'Pale Kites', 'Long String (2015)', '02 - Song 1.2.mp3')
};
const ids = { movie: 0, show: 0, artist: 0 };
let page: Page;

/** adopt adds a Library folder and adopts one folder in it as the given id. */
async function adopt(p: Page, kind: 'movie' | 'show' | 'music', dir: string, folder: string, id: string): Promise<number> {
	const call = await api(p);
	const made = await call('POST', '/library-folders', { path: join(root, dir), kind, label: `Match ${dir}` });
	expect(made.ok(), await made.text()).toBe(true);
	const lf = ((await made.json()) as { id: number }).id;
	const res = await call('POST', `/library-folders/${lf}/adopt`, { folders: [kind === 'movie' ? { folder, tmdb_id: id } : { folder, id }] });
	expect(res.ok(), await res.text()).toBe(true);
	let found = 0;
	await expect(async () => {
		const list = (await (await p.request.get(`/api/v1/titles?kind=${kind === 'music' ? 'artist' : kind}`)).json()) as { titles: { id: number; name: string }[] };
		found = list.titles.find((t) => t.name === folder)?.id ?? 0;
		expect(found).toBeGreaterThan(0);
	}).toPass({ timeout: 30_000 });
	return found;
}

test.beforeAll(async ({ browser }) => {
	rmSync(root, { recursive: true, force: true });
	for (const f of Object.values(files)) {
		mkdirSync(dirname(f), { recursive: true });
		writeFileSync(f, `lab ${f}`);
	}
	page = await (await browser.newContext()).newPage();
	await signIn(page, owner());
	ids.movie = await adopt(page, 'movie', 'movies', 'Tin Observatory', '900721');
	ids.show = await adopt(page, 'show', 'shows', 'Amber Causeway', 'tmdb:800721');
	ids.artist = await adopt(page, 'music', 'music', 'Pale Kites', 'mbid:a7777777-0000-4000-8000-000000000007');
});

test('a wrong movie becomes the right one, opened by the wrong one\'s address', async () => {
	await page.goto('/title/movie/900721');
	await expect(page.getByText('A tin dome that sees only the stars of 1972.').first()).toBeVisible();
	// The manager items join the menu once the Library record is read.
	await expect(page.getByTestId('own-tabs')).toBeVisible();
	await titleAction(page, 'More actions', 'Change match');
	const sheet = page.getByRole('dialog', { name: 'Change match' });
	const rows = sheet.getByRole('listitem');
	await expect(rows.filter({ hasText: 'Tin Observatory (1972)' })).toContainText('Matched now');
	await axe(page, 'change match');
	await sheet.getByRole('button', { name: 'Use Tin Observatory (2024)' }).click();
	await expect(page.getByText('Now matched to Tin Observatory (2024)')).toBeVisible();
	await expect(sheet).toBeHidden();
	await expect(page).toHaveURL(new RegExp(`/library/${ids.movie}`));
	await expect(page.getByText('The tin dome opens again, onto a new sky.').first()).toBeVisible();
	const t = await (await page.request.get(`/api/v1/titles/${ids.movie}`)).json();
	expect(t.year).toBe(2024);
	expect(t.slots[0].file).toBeTruthy();
	expect(existsSync(files.movie)).toBe(true);
	// Nothing on the page leads back to the wrong movie.
	await expect(page.locator('a[href*="/title/movie/900721"]')).toHaveCount(0);
	// The wrong one is no longer in the Library, and a reload shows the right one.
	await page.reload();
	await expect(page.getByText('The tin dome opens again, onto a new sky.').first()).toBeVisible();
	await page.goto(`/downloads/history?title=${ids.movie}`);
	await page.getByRole('button', { name: /^Tin Observatory Changed/ }).click();
	await expect(page.getByText('Now matched to Tin Observatory (2024), it was Tin Observatory (1972)').first()).toBeVisible();
});

test('a wrong show becomes the right one: files keep their episode number, the rest are leftovers', async () => {
	await page.goto(`/library/${ids.show}`);
	await expect(page.getByTestId('own-tabs')).toBeVisible();
	await titleAction(page, 'More actions', 'Change match');
	await page.getByRole('dialog', { name: 'Change match' }).getByRole('button', { name: 'Use Amber Causeway (2020)' }).click();
	await expect(page.getByText('Now matched to Amber Causeway (2020)')).toBeVisible();
	await expect(page.getByText('The road of amber is laid once more.').first()).toBeVisible();
	await expect(async () => {
		const slots = async (n: number) => ((await (await page.request.get(`/api/v1/titles/${ids.show}/episodes?season=${n}`)).json()) as { episodes: { number: number; name: string; slots: { file_id?: number }[] }[] }).episodes;
		const [first] = await slots(1);
		const [later] = await slots(2);
		expect(first.name).toBe('New Stone');
		expect(first.slots[0].file_id).toBeTruthy();
		expect(later.name).toBe('Far Shore');
		expect(later.slots[0].file_id).toBeTruthy();
		const left = (await (await page.request.get(`/api/v1/titles/${ids.show}/leftovers`)).json()) as { leftovers: { relative_path: string }[] };
		expect(left.leftovers.map((l) => l.relative_path.split('/').pop())).toEqual(['Amber.Causeway.S01E02.1080p.WEB-DL.H264-LAB.mkv']);
	}).toPass({ timeout: 30_000 });
	for (const f of [files.one, files.gone, files.later]) expect(existsSync(f)).toBe(true);
});

test('a wrong artist becomes the right one and its files fill the right album', async () => {
	await page.goto(`/library/${ids.artist}`);
	await titleAction(page, 'More actions', 'Change match');
	const sheet = page.getByRole('dialog', { name: 'Change match' });
	await sheet.getByRole('button', { name: 'Use Pale Kites (lab rock band)' }).click();
	await expect(page.getByText('Now matched to Pale Kites (lab rock band)')).toBeVisible();
	await expect(async () => {
		const got = (await (await page.request.get(`/api/v1/titles/${ids.artist}/albums`)).json()) as { albums: { name: string; in_library: number }[] };
		expect(got.albums.map((a) => [a.name, a.in_library])).toEqual([['Long String', 2]]);
	}).toPass({ timeout: 30_000 });
	await page.reload();
	await expect(page.getByText('Long String').first()).toBeVisible();
	expect(existsSync(files.song)).toBe(true);
});

test('the picker fits a phone, and a name with no match says what to try', async ({ browser }) => {
	const phone = await (await browser.newContext({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true })).newPage();
	await signIn(phone, owner());
	await phone.goto(`/library/${ids.movie}`);
	await expect(phone.getByTestId('own-tabs')).toBeVisible();
	await titleAction(phone, 'More actions', 'Change match');
	const sheet = phone.getByRole('dialog', { name: 'Change match' });
	await expect(sheet.getByText('Matched now')).toBeVisible();
	await noSidewaysScroll(phone);
	await axe(phone, 'change match on a phone');
	await sheet.getByRole('textbox').fill('zzqx nothing');
	await sheet.getByRole('button', { name: 'Look up' }).click();
	await expect(sheet.getByRole('alert')).toContainText('Nothing found');
	await phone.context().close();
});
