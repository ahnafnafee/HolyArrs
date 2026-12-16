import { expect, test, type Page } from '@playwright/test';
import { noSidewaysScroll, owner, signIn, openAdvanced } from '../helpers/helpers.ts';
import { axe } from '../helpers/axe.ts';

// Music defaults for artists already in the Library: runs after
// music.spec.ts, so Tin Lanterns is in the Library with its live album left
// out. The owner ticks Live in Settings > Music, saves, and applies it to
// the existing artists without wanting the new albums: Live at the Pier is
// included at once but not wanted. The Library's select bar offers the same
// for picked artists, the card fits a phone, and Live is turned off again.
test.describe.configure({ mode: 'serial' });

let page: Page;
const live = () => page.getByRole('checkbox', { name: 'Live', exact: true });
const card = () => page.locator('#existing-artists');

async function tinLanterns(p: Page) {
	const { titles } = (await (await p.request.get('/api/v1/titles')).json()) as { titles: { id: number; name: string; kind: string }[] };
	const t = titles.find((x) => x.kind === 'artist' && x.name === 'Tin Lanterns');
	expect(t, 'Tin Lanterns is in the Library').toBeTruthy();
	const { albums } = (await (await p.request.get(`/api/v1/titles/${t!.id}/albums`)).json()) as { albums: { name: string; included: boolean; keep_up_to_date: boolean }[] };
	return albums.find((a) => a.name === 'Live at the Pier')!;
}

test.beforeAll(async ({ browser }) => {
	page = await (await browser.newContext()).newPage();
	await signIn(page, owner());
});

test('Settings > Music applies widened kinds to artists already added, without wanting the new albums', async () => {
	expect((await tinLanterns(page)).included).toBe(false);
	await page.goto('/settings/music');
	await expect(card().getByRole('heading', { name: 'Artists already in the Library' })).toBeVisible();
	const monitor = card().getByRole('checkbox', { name: 'Also want the albums this adds' });
	await expect(monitor).not.toBeChecked();
	const apply = card().getByRole('button', { name: 'Apply to existing artists' });
	await expect(apply).toBeEnabled();

	await openAdvanced(page);
	await live().check();
	// Unsaved changes are saved first, so what is applied is what is shown.
	await expect(apply).toBeDisabled();
	await expect(card()).toContainText('Save the settings first.');
	await page.getByRole('button', { name: 'Save' }).click();
	await expect(page.getByRole('status')).toContainText('Music settings saved');
	await expect(apply).toBeEnabled();

	await apply.click();
	await expect(page.getByText(/Applied to \d+ artists?/)).toBeVisible();
	const a = await tinLanterns(page);
	expect(a.included).toBe(true);
	expect(a.keep_up_to_date).toBe(false);
	// Scanned from the top: the Apply click leaves the Advanced boxes just under the sticky top bar.
	await page.evaluate(() => window.scrollTo(0, 0));
	await axe(page, 'settings music existing artists');
});

test('the Library select bar gives picked artists the music defaults', async () => {
	await page.goto('/library?kind=artist');
	await page.getByTestId('library-select').click();
	await page.locator('[data-testid="library-pick"][aria-label="Select Tin Lanterns"]').click();
	const bar = page.getByTestId('select-bar');
	await expect(bar).toContainText('1 selected');
	await bar.getByRole('button', { name: 'Album kinds' }).click();
	const menu = page.getByRole('menu', { name: 'Album kinds' });
	await expect(menu.getByRole('menuitem', { name: 'Use the music defaults and want the albums this adds' })).toBeVisible();
	await menu.getByRole('menuitem', { name: 'Use the music defaults', exact: true }).click();
	await expect(page.getByText('Applied to 1 artist', { exact: true })).toBeVisible();
	expect((await tinLanterns(page)).keep_up_to_date).toBe(false);
});

test('the card fits a phone, and Live is turned off again', async ({ browser }) => {
	const phone = await (await browser.newContext({ viewport: { width: 390, height: 844 } })).newPage();
	await signIn(phone, owner());
	await phone.goto('/settings/music');
	await expect(phone.locator('#existing-artists').getByRole('button', { name: 'Apply to existing artists' })).toBeVisible();
	await noSidewaysScroll(phone);
	await phone.screenshot({ path: 'test-results/738-settings-music-phone.png', fullPage: true });
	await phone.close();

	await page.goto('/settings/music');
	await openAdvanced(page);
	await live().uncheck();
	await page.getByRole('button', { name: 'Save' }).click();
	await expect(page.getByRole('status')).toContainText('Music settings saved');
	await card().getByRole('button', { name: 'Apply to existing artists' }).click();
	await expect(page.getByText(/Applied to \d+ artists?/)).toBeVisible();
	await expect.poll(async () => (await tinLanterns(page)).included, { timeout: 30_000 }).toBe(false);
});
