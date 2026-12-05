import { describe, expect, it } from 'vitest';
import { seasonRows, selectAll } from './season-list.ts';

describe('season list (#994)', () => {
	it('orders seasons and marks asked ones', () => {
		expect(seasonRows([{ number: 2 }, { number: 0 }, { number: 1 }], [2], true)).toEqual([
			{ number: 0, asked: false },
			{ number: 1, asked: false },
			{ number: 2, asked: true }
		]);
	});
	it('a whole-show ask covers every season', () => {
		expect(seasonRows([{ number: 1 }, { number: 2 }], [], true).every((r) => r.asked)).toBe(true);
		expect(seasonRows([{ number: 1 }], undefined, false)).toEqual([{ number: 1, asked: false }]);
	});
	it('no seasons gives an empty list', () => {
		expect(seasonRows(undefined, undefined, false)).toEqual([]);
	});
	it('select all leaves Specials and asked seasons off', () => {
		expect(selectAll(seasonRows([{ number: 0 }, { number: 1 }, { number: 2 }], [2], true))).toEqual([1]);
	});
	it('a specials-only show selects Specials', () => {
		expect(selectAll([{ number: 0, asked: false }])).toEqual([0]);
	});
});
