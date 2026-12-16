import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { onlyVersion, seasonOf, versionRows, versionScope } from './episode-points.ts';

// #1973: a show kept in HD and 4K shows one Version at a time on its Library tab.
const ep = (id: number, hd: Record<string, unknown>, uhd: Record<string, unknown>) => ({ id, slots: [{ id: id * 10, version_id: 1, ...hd }, { id: id * 10 + 1, version_id: 2, ...uhd }] });

describe('onlyVersion', () => {
	const e = ep(7, {}, {});
	it('keeps the picked Version alone', () => {
		expect(onlyVersion(e, 2).slots.map((s) => s.id)).toEqual([71]);
		expect(onlyVersion(e, 2).id).toBe(7);
	});
	it('never shows another Version for one the episode does not have', () => {
		expect(onlyVersion(e, 3).slots).toEqual([]);
	});
	it('leaves a show with one Version as it is', () => {
		expect(onlyVersion(e, 0)).toBe(e);
	});
	it('does not change the episode it was given', () => {
		onlyVersion(e, 2);
		expect(e.slots).toHaveLength(2);
	});
});

describe('versionRows', () => {
	// Episode 1: HD below good enough, 4K fine. Episode 2: HD fine, 4K below.
	const eps = [ep(1, { file_id: 1, good_enough: false }, { file_id: 2, good_enough: true }), ep(2, { file_id: 3, good_enough: true }, { file_id: 4, good_enough: false })];
	it('filters "Below good enough" by the picked Version only', () => {
		expect(versionRows(eps, 1, true).map((e) => e.id)).toEqual([1]);
		expect(versionRows(eps, 2, true).map((e) => e.id)).toEqual([2]);
	});
	it('shows every episode, one copy each, with the filter off', () => {
		const rows = versionRows(eps, 2, false);
		expect(rows.map((e) => e.id)).toEqual([1, 2]);
		expect(rows.every((e) => e.slots.length === 1 && e.slots[0].version_id === 2)).toBe(true);
	});
	it('with one Version, filters as before', () => {
		expect(versionRows(eps, 0, true).map((e) => e.id)).toEqual([1, 2]);
	});
});

describe('seasonOf', () => {
	const se = { number: 1, in_library: 2, missing: 0, downloading: 0, by_version: { '2': { in_library: 1, missing: 0, better_wanted: 0, downloading: 1, failed: 0 } } };
	it('shows the picked Version counts', () => {
		expect(seasonOf(se, 2)).toMatchObject({ number: 1, in_library: 1, downloading: 1 });
	});
	it('keeps the main counts when none were sent for that Version', () => {
		expect(seasonOf(se, 1).in_library).toBe(2);
		const plain: { number: number; in_library: number; by_version?: Record<string, object> } = { number: 3, in_library: 4 };
		expect(seasonOf(plain, 2).in_library).toBe(4);
	});
});

describe('versionScope', () => {
	it('narrows a season search to the picked Version', () => {
		expect(versionScope({ season: 1 }, 2)).toEqual({ season: 1, version_id: 2 });
		expect(versionScope({ season: 1 }, 0)).toEqual({ season: 1 });
	});
});

describe('the Library tab', () => {
	const src = readFileSync(new URL('./TitleLibrary.svelte', import.meta.url), 'utf8');
	it('offers the Version switch and reads rows, counts and the sheet through it', () => {
		expect(src).toContain('data-testid="version-switch"');
		expect(src).toContain('versionRows(splitOutside(');
		expect(src).toContain('seasonOf(x, ver)');
		expect(src).toContain('ep={epPicked && onlyVersion(epPicked, ver)} version={verLabel}');
	});
});
