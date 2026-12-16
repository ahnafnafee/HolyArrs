import { describe, expect, it } from 'vitest';
import { pluralKey } from '#lib/core/i18n/i18n.svelte.ts';

describe('pluralKey', () => {
	it('picks the form the language uses for the number', () => {
		expect(pluralKey('x', 1, 'en')).toBe('x.one');
		expect(pluralKey('x', 3, 'en')).toBe('x.other');
		expect(pluralKey('x', 3, 'ru')).toBe('x.few');
		expect(pluralKey('x', 5, 'ru')).toBe('x.many');
		expect(pluralKey('x', 2, 'ar')).toBe('x.two');
		expect(pluralKey('x', 3, 'ja')).toBe('x.other');
	});
});

