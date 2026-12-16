import { afterEach, expect, it } from 'vitest';
import { lang, pluralOr, englishLine } from './i18n.svelte.ts';

const start = { value: lang.value, words: lang.words };
afterEach(() => {
	lang.value = start.value;
	lang.words = start.words;
});

const base = 'discover.calendar.searchMissing';
const en = (k: string) => englishLine(k) ?? '';
const pack = (extra: Record<string, string>) => {
	lang.value = 'es';
	lang.words = { ...start.words, ...extra };
};

it('keeps an older pack translated while it has only the single line (#2220)', () => {
	pack({ [base]: 'Buscar {n} que faltan' });
	expect(pluralOr(base, 1, base, { n: 1 })).toBe('Buscar 1 que faltan');
});

it('takes the plural form once the pack has it', () => {
	pack({ [base]: 'Buscar {n} que faltan', [`${base}.one`]: 'Buscar {n} que falta', [`${base}.other`]: 'Buscar {n} que faltan' });
	expect(pluralOr(base, 1, base, { n: 1 })).toBe('Buscar 1 que falta');
	expect(pluralOr(base, 3, base, { n: 3 })).toBe('Buscar 3 que faltan');
});

it('shows English in English, and when no pack line exists at all', () => {
	lang.value = 'en';
	expect(pluralOr(base, 1, base, { n: 1 })).toBe(en(`${base}.one`).replace('{n}', '1'));
	pack({});
	expect(pluralOr(base, 2, base, { n: 2 })).toBe(en(`${base}.other`).replace('{n}', '2'));
});

it('has every plural form, so Polish and Russian never show a raw key (#2220)', () => {
	lang.value = 'pl';
	lang.words = start.words;
	for (const n of [0, 1, 2, 3, 5, 22, 1.5]) expect(pluralOr(base, n, base, { n })).toBe(`Search ${n} missing`);
	lang.value = 'ar';
	for (const n of [0, 1, 2, 3, 11, 100]) expect(pluralOr(base, n, base, { n })).toBe(`Search ${n} missing`);
});
