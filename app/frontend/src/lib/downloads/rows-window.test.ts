import { describe, expect, it } from 'vitest';
import { rowAt, rowSpan, rowTops } from './rows-window.ts';

const ids = (n: number) => Array.from({ length: n }, (_, i) => i);

describe('the rows of a long list', () => {
	it('adds up each row as drawn, and the estimate for one not drawn', () => {
		expect(rowTops(ids(3), new Map([[1, 71]]), 55)).toEqual([0, 55, 126, 181]);
	});

	it('draws what is in view and a margin, starting on an even row', () => {
		const tops = rowTops(ids(300), new Map(), 45);
		expect(rowSpan(tops, 0, 900, 10)).toEqual({ a: 0, b: 30 });
		expect(rowSpan(tops, 4500, 900, 10)).toEqual({ a: 90, b: 130 });
		expect(rowSpan(tops, 4545, 900, 10)).toEqual({ a: 90, b: 131 });
		expect(rowSpan(tops, -40, 900, 10)).toEqual({ a: 0, b: 30 });
		expect(rowSpan(tops, 300 * 45, 900, 10)).toEqual({ a: 288, b: 300 });
	});

	it('names the row at a height', () => {
		const tops = rowTops(ids(3), new Map([[1, 71]]), 55);
		expect([-5, 0, 54, 55, 125, 126, 900].map((y) => rowAt(tops, y))).toEqual([0, 0, 0, 1, 1, 2, 2]);
	});

	it('covers the view when rows are of different heights', () => {
		const heights = new Map(ids(300).map((i) => [i, i % 3 ? 55 : 81]));
		const tops = rowTops(ids(300), heights, 55);
		for (let off = 0; off < tops[300] - 900; off += 37) {
			const { a, b } = rowSpan(tops, off, 900, 10);
			expect(tops[a]).toBeLessThanOrEqual(off);
			expect(tops[b]).toBeGreaterThanOrEqual(off + 900);
			expect(a % 2).toBe(0);
		}
	});
});
