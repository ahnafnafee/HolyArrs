import { describe, expect, it } from 'vitest';
import { percent, slices } from './slices.ts';
import type { StoragePart } from './types.ts';

const part = (id: StoragePart['id'], bytes: number): StoragePart => ({ id, bytes, items: 0, clearable: false });

describe('slices', () => {
	it('orders by size and the arcs add up to the whole', () => {
		const s = slices([part('artwork', 100), part('metadata', 300), part('explore', 0), part('history', 100)]);
		expect(s.map((x) => x.id)).toEqual(['metadata', 'artwork', 'history']);
		expect(s[0].start).toBe(0);
		expect(s[1].start).toBeCloseTo(0.6);
		expect(s.reduce((n, x) => n + x.share, 0)).toBeCloseTo(1);
	});
	it('has no arcs for an empty folder', () => {
		expect(slices([part('metadata', 0)])).toEqual([]);
	});
	it('never shows a small part as nothing', () => {
		expect(percent(0.002)).toBe('<1');
		expect(percent(0)).toBe('0');
		expect(percent(0.456)).toBe('46');
	});
});
