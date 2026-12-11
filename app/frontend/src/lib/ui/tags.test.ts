import { describe, expect, it } from 'vitest';
import { addTags, cleanTag, retag, sameTags, suggestTags, switchDropped } from './tags.ts';

describe('tags', () => {
	it('cleans a label as the server does', () => {
		expect(cleanTag('  Kids ')).toBe('kids');
		expect(cleanTag('4K  Only')).toBe('4k-only');
		expect(cleanTag(',anime,')).toBe('anime');
		expect(cleanTag('x'.repeat(50))).toHaveLength(40);
	});
	it('adds comma-separated labels without repeats', () => {
		expect(addTags(['kids'], 'Kids, 4k , ,anime')).toEqual(['kids', '4k', 'anime']);
		expect(addTags(Array.from({ length: 20 }, (_, i) => `t${i}`), 'one-more')).toHaveLength(20);
	});
	it('offers the tags in use that are not chosen, the ones starting with the typed words first', () => {
		const known = ['bigfan', 'mazepa', 'toloka', 'ua', 'ua-dub', 'kids-ua'];
		expect(suggestTags(known, ['toloka'], '')).toEqual(['bigfan', 'mazepa', 'ua', 'ua-dub', 'kids-ua']);
		expect(suggestTags(known, [], 'UA')).toEqual(['ua', 'ua-dub', 'kids-ua']);
		// Typed words are read as the saved tag would be: lower case, spaces as dashes.
		expect(suggestTags(known, ['ua'], 'Ua Du')).toEqual(['ua-dub']);
		expect(suggestTags(known, [], 'zzz')).toEqual([]);
	});
	it('adds chosen tags to a title or takes them off, keeping its other tags', () => {
		expect(retag(['kids'], ['ua', 'Toloka'], 'add')).toEqual(['kids', 'ua', 'toloka']);
		expect(retag(['kids', 'ua'], ['ua'], 'add')).toEqual(['kids', 'ua']);
		expect(retag(['kids', 'ua', 'toloka'], ['ua', 'toloka'], 'remove')).toEqual(['kids']);
		expect(retag(['kids'], ['ua'], 'remove')).toEqual(['kids']);
		expect(retag(['kids', 'ua'], ['Toloka', 'ua'], 'replace')).toEqual(['toloka', 'ua']);
		expect(retag(['kids', 'ua'], [], 'replace')).toEqual([]);
		expect(retag(Array.from({ length: 20 }, (_, i) => `t${i}`), ['one-more'], 'add')).toHaveLength(20);
		expect(sameTags(['a', 'b'], ['b', 'a'])).toBe(true);
		expect(sameTags(['a'], ['a', 'b'])).toBe(false);
	});
	it('knows when taking the last tag away switched "only these tags" off', () => {
		expect(switchDropped({ tags: ['anime'], only: true }, [])).toBe(true);
		expect(switchDropped({ tags: ['anime', 'subs'], only: true }, ['subs'])).toBe(false);
		expect(switchDropped({ tags: ['anime'], only: false }, [])).toBe(false);
		expect(switchDropped({ tags: [], only: true }, [])).toBe(false);
	});
});
