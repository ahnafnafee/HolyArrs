import { describe, it, expect } from 'vitest';
import { LOCALES } from '#lib/core/i18n/i18n.svelte.ts';
import { flagSvg } from './flags.ts';
// Every language in the list gets flag artwork (1.4.0 Languages list).
describe('flagSvg', () => {
	it.each(LOCALES.map((l) => l.code))('%s has a flag', (c) => expect(flagSvg(c)).toMatch(/^<(rect|polygon|path|circle)/));
	it('unknown is empty', () => expect(flagSvg('xx')).toBe(''));
	it('stays small', () => expect(LOCALES.map((l) => flagSvg(l.code)).join('').length).toBeLessThan(40000));
});
