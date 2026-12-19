import { expect, test, type Page } from '@playwright/test';
import { owner, signIn } from '../helpers/helpers.ts';
import { api } from '../helpers/api.ts';

// #1972: a custom quality set with a long name (Bring my apps adds the old app's address)
// must not squeeze Lite, Standard and Best; the name moves to its own line instead.

const names = ['1080p (192.168.100.200:8989)', 'SuperlongUnbrokenImportedProfileNameFromSonarr4K (sonarr-anime.home.example.org:8989)'];

/** fits says how each button of a row's segment fits: clipped text, and whether the segment stays inside the row. */
async function fits(page: Page, testId: string) {
	return page.getByTestId(testId).evaluate((row) => {
		const seg = row.querySelector('[role=radiogroup]') as HTMLElement;
		const box = seg.getBoundingClientRect();
		const clipped = [...seg.querySelectorAll(':scope > button, .more .trigger')].filter((b) => b.scrollWidth > b.clientWidth + 1).map((b) => b.textContent);
		const more = seg.querySelector('.more') as HTMLElement;
		const trigger = seg.querySelector('.more i') as HTMLElement;
		const inside = box.right <= row.getBoundingClientRect().right + 1 && more.getBoundingClientRect().right <= box.right + 1;
		return { display: getComputedStyle(row).display, clipped, inside, custom: trigger.clientWidth, title: trigger.getAttribute('title') };
	});
}

test('a long custom quality set name leaves the presets readable, desktop and phone', async ({ page }) => {
	await signIn(page, owner());
	const call = await api(page);
	// Its own movie, found by name, so other specs' titles keep their sets.
	const { titles } = (await (await call('GET', '/titles')).json()) as { titles: { id: number; name: string; kind: string }[] };
	let id = titles.find((x) => x.kind === 'movie' && x.name === 'Marigold Bellows')?.id;
	if (!id) {
		const added = await call('POST', '/titles', { id: 'tmdb:900035', search_on_add: false, keep_up_to_date: false, follow: false });
		expect(added.status(), await added.text()).toBe(201);
		id = ((await added.json()) as { title: { id: number } }).title.id;
	}
	const before = ((await (await call('GET', `/titles/${id}`)).json()) as { pick_rules_id: number }).pick_rules_id;
	const std = ((await (await call('GET', `/pick-rules/${before}`)).json()) as Record<string, unknown>);
	const made: number[] = [];
	const codes = ['en', 'es', 'fr', 'de', 'it', 'pt', 'nl', 'sv', 'pl', 'ja'];
	try {
		const wish = await call('PUT', `/titles/${id}/subtitle-wish`, { languages: codes.map((language) => ({ language, hearing_impaired: 'normal', forced: false })) });
		expect(wish.ok(), await wish.text()).toBe(true);
		for (const name of names) {
			const r = await call('POST', '/pick-rules', { ...std, id: undefined, name, preset: false });
			expect(r.ok(), await r.text()).toBe(true);
			const set = (await r.json()) as { id: number };
			made.push(set.id);
			expect((await call('PUT', `/titles/${id}`, { pick_rules_id: set.id })).ok()).toBe(true);
			for (const width of [1280, 390, 320]) {
				await page.setViewportSize({ width, height: 900 });
				await page.goto(`/library/${id}?tab=settings`);
				await expect(page.getByTestId('quality-row')).toBeVisible({ timeout: 20_000 });
				const q = await fits(page, 'quality-row');
				expect(q.display, `${name} at ${width}`).toBe('grid');
				expect(q.clipped, `${name} at ${width}`).toEqual([]);
				expect(q.inside, `${name} at ${width}`).toBe(true);
				// The name shows at least a few letters and its full text on hover.
				expect(q.custom, `${name} at ${width}`).toBeGreaterThan(60);
				expect(q.title).toBe(name);
				const s = await fits(page, 'subtitles-row');
				expect(s.clipped, `subtitles at ${width}`).toEqual([]);
				expect(s.inside, `subtitles at ${width}`).toBe(true);
				expect(s.title).toBe(codes.join(', ').toUpperCase());
			}
		}
	} finally {
		await call('PUT', `/titles/${id}`, { pick_rules_id: before });
		await call('PUT', `/titles/${id}/subtitle-wish`, { inherit: true });
		for (const m of made) await call('DELETE', `/pick-rules/${m}`);
	}
});

// #2209: a ready-made set whose steps were edited is described by what it picks, in full on a phone.
test('an edited ready-made set says what it picks', async ({ page }) => {
	await signIn(page, owner());
	const call = await api(page);
	const { titles } = (await (await call('GET', '/titles')).json()) as { titles: { id: number; name: string }[] };
	const id = titles.find((x) => x.name === 'Marigold Bellows')!.id;
	const rules = ((await (await call('GET', `/titles/${id}`)).json()) as { pick_rules_id: number }).pick_rules_id;
	const set = (await (await call('GET', `/pick-rules/${rules}`)).json()) as { name: string; kinds: string[]; body: { steps: { quality: string; allowed: boolean }[]; good_enough_at: string } };
	const on = ['720p_tv', '720p_web', '2160p_web'];
	const body = { ...set.body, steps: set.body.steps.map((x) => ({ ...x, allowed: on.includes(x.quality) })), good_enough_at: '2160p_web' };
	const row = page.getByTestId('quality-row').locator('small');
	try {
		expect((await call('PUT', `/pick-rules/${rules}`, { name: set.name, kinds: set.kinds, body })).ok()).toBe(true);
		for (const width of [1280, 390, 320]) {
			await page.setViewportSize({ width, height: 900 });
			await page.goto(`/library/${id}?tab=settings`);
			await expect(row).toHaveText('Edited: 720p TV to 720p web · 4K web (2160p). Good enough at 4K web (2160p)', { timeout: 20_000 });
			expect(await row.evaluate((e) => e.scrollWidth > e.clientWidth + 1), `cut off at ${width}`).toBe(false);
			expect((await fits(page, 'quality-row')).clipped, `at ${width}`).toEqual([]);
		}
		await expect(page.getByText(`${set.name}, edited`, { exact: true })).toBeVisible();
	} finally {
		expect((await call('PUT', `/pick-rules/${rules}`, { name: set.name, kinds: set.kinds, body: set.body })).ok()).toBe(true);
	}
	await page.reload();
	await expect(row).not.toContainText('Edited', { timeout: 20_000 });
});
