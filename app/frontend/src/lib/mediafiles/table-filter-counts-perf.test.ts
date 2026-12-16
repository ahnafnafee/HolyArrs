import { describe, expect, it } from 'vitest';
import { filterCounts, noFilter, type FilterContext, type FilterState } from './table.ts';
import type { TitleView } from '../core/types.ts';

describe('filterCounts single-pass', () => {
	it('evaluates each context callback at most once per title and keeps cross-filter counts exact', () => {
		const titles = [
			{ id: 1, kind: 'movie', name: 'A', state: 'active', keep_up_to_date: true, copy: { codec: 'hevc' }, slots: [] },
			{ id: 2, kind: 'movie', name: 'B', state: 'active', keep_up_to_date: false, copy: { codec: 'h264' }, slots: [] },
			{ id: 3, kind: 'movie', name: 'C', state: 'active', keep_up_to_date: true, copy: { codec: 'hevc' }, slots: [] }
		] as unknown as TitleView[];

		const calls = { askers: 0, seriesOf: 0, subsMissing: 0, watchedAnyone: 0 };
		const ctx: FilterContext = {
			me: 7,
			askers: (t) => {
				calls.askers++;
				return t.id === 1 ? [7, 7] : [9];
			},
			seriesOf: (t) => {
				calls.seriesOf++;
				return t.id === 1 ? 10 : undefined;
			},
			subsMissing: (t) => {
				calls.subsMissing++;
				return t.id !== 2;
			},
			watchedAnyone: (t) => {
				calls.watchedAnyone++;
				return t.id === 1;
			}
		};

		const f: FilterState = { ...noFilter, kept: 'on', codec: 'hevc' };
		const got = filterCounts(titles, f, ctx);

		expect(calls.askers).toBeLessThanOrEqual(titles.length);
		expect(calls.seriesOf).toBeLessThanOrEqual(titles.length);
		expect(calls.subsMissing).toBeLessThanOrEqual(titles.length);
		expect(calls.watchedAnyone).toBeLessThanOrEqual(titles.length);

		expect(got.status.all).toBe(2); // ids 1 and 3 match kept=on & codec=hevc
		expect(got.kept).toEqual({ any: 2, on: 2, off: 0, later: 0 });
		expect(got.codecs.get('hevc')).toBe(2);
		expect(got.codecs.get('h264')).toBeUndefined(); // id 2 fails kept=on as well
		expect(got.askers.get(7)).toBe(1);
		expect(got.askers.get(9)).toBe(1);
		expect(got.series.get(10)).toBe(1);
		expect(got.subs).toBe(2);
		expect(got.watched).toBe(1);
	});
	it('runs each lookup once per title even when every filter is on', () => {
		const titles = Array.from({ length: 50 }, (_, i) => ({ id: i + 1, kind: 'movie', name: 'T' + i, state: 'active', keep_up_to_date: i % 2 === 0, copy: { codec: 'hevc' }, slots: [] })) as unknown as TitleView[];
		const calls = { askers: 0, seriesOf: 0, subsMissing: 0, watchedAnyone: 0 };
		const ctx: FilterContext = {
			me: 7,
			askers: (t) => (calls.askers++, t.id % 3 ? [7] : [9]),
			seriesOf: (t) => (calls.seriesOf++, t.id % 4 ? 1 : undefined),
			subsMissing: (t) => (calls.subsMissing++, t.id % 5 !== 0),
			watchedAnyone: (t) => (calls.watchedAnyone++, t.id % 2 === 0)
		};
		filterCounts(titles, { ...noFilter, asker: 'me', series: 1, subs: true, watched: true }, ctx);
		for (const n of Object.values(calls)) expect(n).toBeLessThanOrEqual(titles.length);
	});
});
