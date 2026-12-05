import { describe, expect, it } from 'vitest';
import type { SeasonSummary } from '#lib/core/types.ts';
import { seasonMarks, staleSeasons } from './season-marks.ts';

const se = (number: number, more: Partial<SeasonSummary> = {}): SeasonSummary => ({ number, name: '', keep_up_to_date: true, episodes: 10, aired: 10, in_library: 4, missing: 6, not_out_yet: 0, better_wanted: 0, ...more });

// #1323: after a match, undo, rescan, rename or import, only the seasons that changed reload.
describe('season marks', () => {
	const cases: [string, SeasonSummary[], number, SeasonSummary[], number, number[]][] = [
		['nothing changed', [se(1), se(2)], 0, [se(1), se(2)], 0, []],
		['leftover matched into season 2', [se(1), se(2)], 0, [se(1), se(2, { in_library: 5, missing: 5 })], 0, [2]],
		['file replaced or renamed: counts same, files changed', [se(1), se(2)], 0, [se(1), se(2)], 1, [1, 2]],
		['download started', [se(1)], 0, [se(1, { downloading: 1 })], 0, [1]],
		['import landed: download done, file in', [se(1, { downloading: 1 })], 0, [se(1, { in_library: 5, missing: 5 })], 0, [1]],
		['download failed', [se(1)], 0, [se(1, { failed: 1 })], 0, [1]],
		['better copy wanted after a match', [se(1)], 0, [se(1, { better_wanted: 1 })], 0, [1]],
		['new season appears: loads when opened', [se(1)], 0, [se(1), se(2)], 0, []],
		['season removed', [se(1), se(2)], 0, [se(1)], 0, []],
		['specials (season 0)', [se(0)], 0, [se(0, { in_library: 1, missing: 9 })], 0, [0]],
		['first load (no record before)', [], 0, [se(1)], 0, []]
	];
	it.each(cases)('%s', (_, before, r0, after, r1, want) => {
		expect(staleSeasons(seasonMarks(before, r0), seasonMarks(after, r1))).toEqual(want);
	});

	it('movies and music have no seasons', () => {
		expect(seasonMarks(undefined, 3).size).toBe(0);
		expect(staleSeasons(new Map(), seasonMarks(undefined, 3))).toEqual([]);
	});

	it('copes with huge shows', () => {
		const many = Array.from({ length: 2000 }, (_, i) => se(i));
		const moved = many.map((s) => (s.number === 1500 ? { ...s, in_library: 9 } : s));
		expect(staleSeasons(seasonMarks(many, 0), seasonMarks(moved, 0))).toEqual([1500]);
	});
});
