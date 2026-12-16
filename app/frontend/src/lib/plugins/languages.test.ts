import { describe, expect, it } from 'vitest';
import { englishName, installedCodes, languageAction, matchLanguage, sortLanguageRows } from './languages.ts';
import type { LanguageRow } from '#lib/core/i18n/language-packs.svelte.ts';

const rows: LanguageRow[] = [
	{ code: 'en', state: 'built_in' },
	{ code: 'es', state: 'available' },
	{ code: 'fr', state: 'failed', error: 'x' },
	{ code: 'de', state: 'installed', version: '1.2.1', size: 9000 },
	{ code: 'ja', state: 'installing' }
];

describe('language pack cards', () => {
	it('puts English, then installed packs, then the rest in the app order', () => {
		expect(sortLanguageRows(rows).map((r) => r.code)).toEqual(['en', 'de', 'es', 'fr', 'ja']);
	});
	it('names a language in English, regions included', () => {
		expect(englishName('de')).toBe('German');
		expect(englishName('pt-br')).toContain('Portuguese');
	});
	it('counts English and installed packs as installed for the picker', () => {
		expect([...installedCodes(rows)].sort()).toEqual(['de', 'en']);
	});
});

describe('language search and focus', () => {
	it('finds a language by its own name, English name or code', () => {
		expect(matchLanguage('de', 'GERM')).toBe(true);
		expect(matchLanguage('de', 'deu')).toBe(true);
		expect(matchLanguage('de', ' de ')).toBe(true);
		expect(matchLanguage('de', 'tailscale')).toBe(false);
	});
	it('finds the button in the card of the language just changed', () => {
		const seen: string[] = [];
		const root = { querySelector: (sel: string) => (seen.push(sel), null) } as unknown as ParentNode;
		expect(languageAction(root, 'pt-br')).toBeNull();
		expect(seen[0]).toContain('[data-id="pt-br"]');
		expect(seen[0]).toContain('button');
	});
});

import { languageAfterRemove } from './languages.ts';
describe('removing the language in use', () => {
	it('goes back to the newest earlier language still installed', () => {
		expect(languageAfterRemove(['fr', 'de', 'es'], 'fr', ['en', 'de', 'es'])).toBe('de');
		expect(languageAfterRemove(['fr', 'ja', 'es'], 'fr', ['en', 'es'])).toBe('es');
	});
	it('falls back to English when no earlier one is left', () => {
		expect(languageAfterRemove(['fr'], 'fr', ['en'])).toBe('en');
		expect(languageAfterRemove([], 'fr', ['en', 'de'])).toBe('en');
	});
});
