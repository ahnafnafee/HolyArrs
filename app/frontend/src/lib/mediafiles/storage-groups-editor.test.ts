import { describe, expect, it } from 'vitest';
import { kindTabs, moveWithin, openTab } from './storage-groups.ts';

// Folders 1-2 hold movies, 10-11 shows, 20 music.
const kindOf = (id: number) => (id < 10 ? 'movie' : id < 20 ? 'show' : id < 30 ? 'music' : '');
const word = (k: string) => ({ movie: 'Movies', show: 'Shows', music: 'Music' })[k] ?? k;

describe('storage group editor tabs', () => {
	it('gives each kind a tab that counts its ticked folders', () => {
		expect(kindTabs(['movie', 'show', 'music'], [1, 10, 2], kindOf, word)).toEqual([
			{ value: 'movie', label: 'Movies (2)' },
			{ value: 'show', label: 'Shows (1)' },
			{ value: 'music', label: 'Music' }
		]);
	});

	it('opens on the first kind the group holds, and keeps a tab that still has folders', () => {
		expect(openTab(['movie', 'show', 'music'], [20, 10], kindOf)).toBe('show');
		expect(openTab(['movie', 'show'], [], kindOf)).toBe('movie');
		expect(openTab(['show', 'music'], [], kindOf)).toBe('show');
		expect(openTab(['movie', 'show'], [1], kindOf, 'show')).toBe('show');
	});

	it('falls back when the open tab lost its last folder, and copes with no folders at all', () => {
		expect(openTab(['show'], [10], kindOf, 'movie')).toBe('show');
		expect(openTab([], [], kindOf, 'music')).toBe('movie');
	});

	it('reorders one kind without moving the others, as placement reads them per kind', () => {
		const shows = (x: number) => kindOf(x) === 'show';
		const ids = [1, 10, 2, 20, 11];
		const moved = moveWithin(ids, 11, -1, shows);
		expect(moved).toEqual([1, 11, 2, 20, 10]);
		expect(moved.filter((x) => kindOf(x) === 'movie')).toEqual([1, 2]);
		expect(moveWithin(ids, 99, 1, shows)).toBe(ids);
	});
});

