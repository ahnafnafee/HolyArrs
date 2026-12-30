import { expect, test, type Page } from '@playwright/test';
import { mkdirSync, rmSync } from 'node:fs';
import { join } from 'node:path';
import { owner, signIn } from '../helpers/helpers.ts';
import { api } from '../helpers/api.ts';
import { tmp } from '../helpers/data-folder.ts';

type Recipe = { default_audio?: string; keep_audio?: boolean };

async function recipeOf(page: Page, id: number): Promise<Recipe> {
	const all = (await (await page.request.get('/api/v1/library-folders')).json()) as { library_folders: { id: number; process_recipe?: Recipe }[] };
	return all.library_folders.find((f) => f.id === id)?.process_recipe ?? {};
}

// A movie folder's change after import (held back, on in the test server):
// the default audio language saves as typed, and dropping other audio tracks
// waits for the folder's "Audio for new titles".
test('Default audio after import saves, and dropping tracks needs the folder languages', async ({ page }) => {
	const lib = join(tmp, 'process-library');
	rmSync(lib, { recursive: true, force: true });
	mkdirSync(lib, { recursive: true });
	await signIn(page, owner());
	const made = await (await api(page))('POST', '/library-folders', { path: lib, kind: 'movie', label: 'Process library' });
	expect(made.ok()).toBeTruthy();
	const id = ((await made.json()) as { id: number }).id;

	await page.goto('/settings/library-folders');
	// Each folder is a card; its settings open in a sheet.
	const open = () => page.locator('#main .folder').filter({ hasText: 'Process library' }).getByTestId('folder-open').click();
	await open();
	const row = page.getByTestId('folder-settings');
	const keep = row.getByTestId(`pk-${id}`);
	await expect(keep).toBeDisabled();

	await row.getByLabel('Default audio after import').fill('FR');
	await row.getByLabel('Default audio after import').press('Tab');
	await expect.poll(async () => (await recipeOf(page, id)).default_audio).toBe('fr');

	await row.getByTestId(`na-${id}`).fill('fr, en');
	await row.getByTestId(`na-${id}`).press('Tab');
	await expect(keep).toBeEnabled();
	await keep.check();
	await expect.poll(async () => (await recipeOf(page, id)).keep_audio).toBe(true);

	await page.reload();
	await open();
	await expect(row.getByLabel('Default audio after import')).toHaveValue('fr');
	await expect(keep).toBeChecked();
});
