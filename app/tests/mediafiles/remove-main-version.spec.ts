import { expect, test } from '@playwright/test';
import { existsSync, mkdirSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { addFromSearch, inLibrary, noSidewaysScroll, openLibraryTab, owner, signIn } from '../helpers/helpers.ts';
import { api } from '../helpers/api.ts';
import { axe } from '../helpers/axe.ts';

// Main's files are deleted through HolyArrs, then Main itself is removed: a
// movie whose 4K Version holds a file or still waits for one, on a desktop,
// and a show whose 4K Version still waits, on a phone.
test.describe.configure({ timeout: 120_000 });

for (const c of [
	{ kind: 'movie', words: 'tansy gondola', name: 'Tansy Gondola', file: 'Movie', filled: true, phone: false },
	{ kind: 'movie', words: 'umber turnstile', name: 'Umber Turnstile', file: 'Movie', filled: false, phone: false },
	{ kind: 'show', words: 'plover viaduct', name: 'Plover Viaduct', file: 'Season 01/Plover Viaduct - S01E01', filled: false, phone: true }
] as const) {
	test(`a ${c.kind}: 4K, ${c.filled ? 'with its file' : 'still waiting'}, takes over once Main's files are deleted`, async ({ page }, info) => {
		await signIn(page, owner());
		const call = await api(page);
		const dialog = await addFromSearch(page, c.words, c.name, c.kind);
		await dialog.getByLabel('Also keep a second Version').check();
		await dialog.getByLabel('Search when added').uncheck();
		await dialog.getByRole('button', { name: 'Add to Library' }).click();
		await expect(dialog).toBeHidden();
		await page.goto(`/library?kind=${c.kind}`);
		await (await inLibrary(page, c.name)).click();
		await openLibraryTab(page);
		const id = Number(page.url().match(/library\/(\d+)/)?.[1]);
		type V = { id: number; label: string; main: boolean; folder_path: string; hands_main_to?: number };
		const versions = async () => ((await (await call('GET', `/titles/${id}`)).json()) as { versions: V[] }).versions;
		const [main, other] = await versions();
		for (const v of c.filled ? [main, other] : [main]) {
			const path = join(v.folder_path, `${c.file} ${v.label}.mkv`);
			mkdirSync(join(path, '..'), { recursive: true });
			writeFileSync(path, 'video');
		}
		// An extra stays on disk, and does not keep Main.
		const extra = join(main.folder_path, 'Featurettes', 'Making of.mkv');
		mkdirSync(join(extra, '..'), { recursive: true });
		writeFileSync(extra, 'video');
		await call('POST', `/titles/${id}/rescan`, {});
		await expect.poll(async () => (await versions())[0].hands_main_to ?? 0, { timeout: 60_000 }).toBe(0);

		if (c.phone) await page.setViewportSize({ width: 390, height: 844 });
		const card = page.getByTestId(`${c.kind}-versions`);
		const openMain = async () => {
			await page.reload();
			await openLibraryTab(page);
			await card.getByTestId('version').first().locator('summary').click();
			await card.getByRole('button', { name: /actions for Main/ }).click();
			await expect(page.getByRole('menuitem').first()).toBeVisible();
		};
		await openMain();
		await expect(page.getByRole('menuitem', { name: 'Remove Main' })).toHaveCount(0);
		await page.getByRole('menuitem', { name: 'Stop Main and delete its files' }).click();
		await page.getByRole('button', { name: 'Stop and delete' }).click();
		await expect.poll(async () => (await versions())[0].hands_main_to).toBe(other.id);

		await openMain();
		if (c.phone) await noSidewaysScroll(page);
		await info.attach('menu', { body: await page.screenshot(), contentType: 'image/png' });
		await page.getByRole('menuitem', { name: 'Remove Main' }).click();
		await expect(page.getByText('4K becomes the main Version.')).toBeVisible();
		await axe(page, `remove the main Version of a ${c.kind}`);
		await info.attach('question', { body: await page.screenshot(), contentType: 'image/png' });
		await page.getByTestId('ask-yes').click();
		await expect(page.getByText(/Recently deleted still has 1 file of Main/)).toBeVisible();
		await page.getByTestId('ask-yes').click();
		// A movie with one Version and no file shows no Versions list.
		const listed = c.filled || c.kind === 'show';
		await expect(card.getByTestId('version')).toHaveCount(listed ? 1 : 0);
		if (listed) await expect(card.getByTestId('version')).toContainText('4K');
		expect((await versions()).map((v) => [v.id, v.main])).toEqual([[other.id, true]]);
		expect(existsSync(extra)).toBe(true);
		await info.attach('after', { body: await page.screenshot(), contentType: 'image/png' });
		// Leave the shared app as it was.
		await call('POST', `/titles/${id}/delete`, { delete_files: true, apply: true });
	});
}
