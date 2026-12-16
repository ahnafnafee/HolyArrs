import { describe, expect, it } from 'vitest';
import { entryWords, resultKey, searchSettings, settingIndex, type SettingEntry } from './settings-search.ts';
import { lang } from '#lib/core/i18n/i18n.svelte.ts';
import enIndex from '#lib/core/i18n/messages/en/settings-index.json';
import deIndex from '#lib/core/i18n/test-words/de/settings-index.json';
import { sections } from '#lib/core/settings.ts';

// The Settings home puts each page in front of the hand-made entries (see +page.svelte), so the same list is searched here.
const index: SettingEntry[] = [...sections.map((s) => ({ label: s.label, href: s.href, anchor: '', words: s.about })), ...settingIndex];

describe('Clean-up rules in Settings search', () => {
	it.each(['clean-up', 'clean up', 'cleanup', 'leaving soon'])('finds the rules card for "%s"', (query) => {
		expect(searchSettings(query, () => true, () => '', index)).toContainEqual(
			expect.objectContaining({ href: '/settings/cleanup', anchor: 'cleanup' })
		);
	});
});

describe('Settings search result keys (#268)', () => {
	it('gives every entry its own key', () => {
		const keys = index.map(resultKey);
		const twice = keys.filter((k, i) => keys.indexOf(k) !== i);
		expect(twice).toEqual([]);
	});

	it('typing one letter returns rows with no repeated key', () => {
		for (const q of ['d', 'p', 's', 'pick', 'schedules']) {
			const keys = searchSettings(q, () => true, () => '', index).map(resultKey);
			expect(new Set(keys).size, q).toBe(keys.length);
		}
	});
});

describe('Settings search lines', () => {
	const withId = settingIndex.filter((e) => e.id);

	it('every hand-made entry has its label and words line, and no line is left over', () => {
		const en = enIndex as Record<string, string>;
		const missing = withId.flatMap((e) => [`${e.id}.label`, `${e.id}.words`]).filter((k) => !(k in en));
		expect(missing).toEqual([]);
		const ids = new Set(withId.map((e) => e.id));
		const orphans = Object.keys(en).filter((k) => k.startsWith('settings.index.') && !ids.has(k.replace(/\.(label|words)$/, '')));
		expect(orphans).toEqual([]);
	});

	it('the built-in words still find an entry in English and in another language', () => {
		const before = lang.words;
		try {
			for (const pack of [enIndex, { ...(enIndex as Record<string, string>), ...(deIndex as Record<string, string>) }]) {
				lang.words = pack as Record<string, string>;
				for (const e of withId) {
					const found = entryWords(e).toLowerCase().split(/\s+/);
					for (const w of (e.words ?? '').toLowerCase().split(/\s+/).filter(Boolean)) expect(found, `${e.id}: ${w}`).toContain(w);
				}
			}
		} finally {
			lang.words = before;
		}
	});
});
