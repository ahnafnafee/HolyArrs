import { expect, test, type APIResponse, type Page } from '@playwright/test';
import { jellyKey, jellyfinPort } from '../fakes/index.mjs';
import { noSidewaysScroll, owner, signIn } from '../helpers/helpers.ts';

// Better copies of owned titles: the fake Jellyfin's owned library holds
// Cobalt Belvedere as a 720p HDTV copy. Its title page names that quality
// and offers Better copy; the add dialog says only a better release is
// downloaded, and the movie is added marked so. Checked at 390 wide.
// Cleans up the server and the movie. Title only this spec uses (fakes/):
// Cobalt Belvedere.

type Call = (method: 'GET' | 'POST' | 'PUT' | 'DELETE', path: string, data?: unknown) => Promise<APIResponse>;

async function api(page: Page): Promise<Call> {
	const me = (await (await page.request.get('/api/v1/auth/me')).json()) as { csrf: string };
	return (method, path, data) => page.request.fetch(`/api/v1${path}`, { method, data, headers: { 'X-CSRF-Token': me.csrf } });
}

const name = 'Lab Jellyfin quality';

test('an owned 720p copy shows its quality and offers a better copy', async ({ page }) => {
	await signIn(page, owner());
	const call = await api(page);
	const clean = async () => {
		const { media_servers } = (await (await call('GET', '/media-servers')).json()) as { media_servers: { id: number; name: string }[] };
		for (const m of media_servers.filter((x) => x.name === name)) expect((await call('DELETE', `/media-servers/${m.id}`)).ok()).toBe(true);
		const { titles } = (await (await call('GET', '/titles')).json()) as { titles: { id: number; name: string }[] };
		for (const t of titles.filter((x) => x.name === 'Cobalt Belvedere')) expect((await call('POST', `/titles/${t.id}/delete`, { delete_files: true, never_add: false, apply: true })).ok()).toBe(true);
	};
	await clean();
	const made = await call('POST', '/media-servers', { name, kind: 'jellyfin', url: `http://127.0.0.1:${jellyfinPort}`, token: jellyKey, on_import: false, on_rename: false, on_delete: false });
	expect(made.status(), await made.text()).toBe(201);
	const id = ((await made.json()) as { id: number }).id;
	expect((await call('PUT', `/media-servers/${id}/owned`, { keys: ['jf-owned'] })).ok()).toBe(true);

	await page.setViewportSize({ width: 390, height: 844 });
	// The read runs in the background right after the save.
	await expect(async () => {
		await page.goto('/title/movie/900416');
		await expect(page.getByTestId('server-copy')).toHaveText(/720p · H264 · AAC/, { timeout: 2000 });
	}).toPass({ timeout: 30_000 });
	await expect(page.getByTestId('server-copy')).toContainText(name);
	await noSidewaysScroll(page);

	await page.getByRole('button', { name: /Get a better copy of Cobalt Belvedere/ }).click();
	await expect(page.getByTestId('upgrade-hint').filter({ visible: true })).toBeVisible();
	await expect(page.getByTestId('add-later').filter({ visible: true })).toHaveCount(0);
	await noSidewaysScroll(page);

	// Added without starting a search here: the fake indexer is not part of this check.
	const added = await call('POST', '/titles', { id: 'tmdb:900416', upgrade_over_server: true, search_on_add: false, follow: false });
	expect(added.status(), await added.text()).toBe(201);
	await clean();
});
