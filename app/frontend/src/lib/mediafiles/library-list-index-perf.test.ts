import { describe, expect, it } from 'vitest';
import { buildEntries, buildEntryIndexes } from './library-view.ts';
import type { TitleView } from '../core/types.ts';

describe('buildEntryIndexes', () => {
	it('matches findIndex semantics across grouped headings, rows, and missing ids', () => {
		const shown = [
			{ id: 10, kind: 'movie', name: 'Alpha' },
			{ id: 20, kind: 'movie', name: 'Beta' },
			{ id: 30, kind: 'movie', name: 'Gamma' }
		] as TitleView[];
		const seriesOfTitle = new Map<number, number>([
			[10, 1],
			[20, 1]
		]);
		const entries = buildEntries(shown, true, seriesOfTitle, () => 'Series A');
		const rowEntries = entries.filter((e) => e.type === 'row');
		const idx = buildEntryIndexes(entries, shown);

		for (const t of shown) {
			expect(idx.rowById.get(t.id)).toBe(rowEntries.findIndex((r) => r.t.id === t.id));
			expect(idx.entryById.get(t.id)).toBe(entries.findIndex((e) => e.type === 'row' && e.t.id === t.id));
			expect(idx.shownById.get(t.id)).toBe(shown.findIndex((s) => s.id === t.id));
		}
		for (const e of entries) {
			expect(idx.entryByKey.get(e.key)).toBe(entries.findIndex((x) => x.key === e.key));
		}
		expect(idx.rowById.get(999)).toBeUndefined();
		expect(idx.entryByKey.get('missing')).toBeUndefined();
	});

	it('cuts 44,414-title visible-row lookups from O(N) per row to O(1)', () => {
		const n = 44_414;
		const shown = Array.from({ length: n }, (_, i) => ({
			id: i + 1,
			kind: 'movie',
			name: `Movie ${i + 1}`
		})) as TitleView[];
		const entries = buildEntries(shown, false, new Map(), () => '');
		const rowEntries = entries.filter((e) => e.type === 'row');
		const visible = shown.slice(n - 40);

		const t0 = performance.now();
		let scanSum = 0;
		for (let frame = 0; frame < 30; frame++) {
			for (const t of visible) {
				scanSum += rowEntries.findIndex((r) => r.t.id === t.id);
			}
		}
		const scanMs = performance.now() - t0;

		const t1 = performance.now();
		const idx = buildEntryIndexes(entries, shown);
		const buildMs = performance.now() - t1;
		const t2 = performance.now();
		let mapSum = 0;
		for (let frame = 0; frame < 30; frame++) {
			for (const t of visible) {
				mapSum += idx.rowById.get(t.id) ?? -1;
			}
		}
		const lookupMs = performance.now() - t2;

		console.log(`BENCH_LIST_INDEXES scan_ms=${scanMs.toFixed(1)} build_ms=${buildMs.toFixed(1)} lookup_ms=${lookupMs.toFixed(2)}`);
		expect(mapSum).toBe(scanSum);
		expect(lookupMs).toBeLessThan(scanMs);
	});
});
