import { describe, expect, it } from 'vitest';
import { addPath, addWords, foldGroup } from './groups.ts';

describe('followed groups', () => {
	it('searches by the name and year the release gives', () => {
		expect(addWords({ parsed_title: 'Salt Choir', year: 2024 })).toBe('Salt Choir 2024');
		expect(addPath({ parsed_title: 'Salt Choir', year: 2024 })).toBe('/search?q=Salt%20Choir%202024');
		expect(addPath({ parsed_title: 'Lantern Road' })).toBe('/search?q=Lantern%20Road');
	});

	it('has no Add search when the name gives no title', () => {
		expect(addPath({ parsed_title: '  ' })).toBe('');
	});

	it('folds names the way the server matches them', () => {
		expect(foldGroup('QxR')).toBe(foldGroup('qxr'));
		expect(foldGroup('F.L.U.X')).toBe('flux');
		expect(foldGroup('...')).toBe('');
	});
});
