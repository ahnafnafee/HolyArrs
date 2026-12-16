import { describe, expect, it } from 'vitest';
import { buildEntries } from './library-view.ts';
import type { TitleView } from '../core/types.ts';

describe('buildEntries', () => {
	it('looks up each series name once when grouping and sorting', () => {
		const titles = Array.from({ length: 12 }, (_, i) => ({
			id: i + 1,
			kind: 'movie',
			name: `Movie ${i + 1}`
		})) as TitleView[];
		const seriesOfTitle = new Map<number, number>(titles.map((t, i) => [t.id, (i % 6) + 1]));
		let calls = 0;
		const seriesName = (id: number) => {
			calls++;
			return `Series ${String(7 - id).padStart(2, '0')}`;
		};

		const entries = buildEntries(titles, true, seriesOfTitle, seriesName);
		expect(calls).toBe(6);
		const heads = entries.filter((e) => e.type === 'head');
		expect(heads.map((h) => h.name)).toEqual([
			'Series 01',
			'Series 02',
			'Series 03',
			'Series 04',
			'Series 05',
			'Series 06'
		]);
	});
});
