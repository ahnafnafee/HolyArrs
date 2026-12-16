import { describe, expect, it } from 'vitest';
import { playSteps } from './play-days.ts';

const on = (day: string, plays = 1) => ({ day, plays, watch_ms: plays * 1000 });
const total = (bars: { plays: number }[]) => bars.reduce((n, b) => n + b.plays, 0);

describe('playSteps', () => {
	it('shows quiet days inside the range as zero', () => {
		const { step, bars } = playSteps([on('2026-12-02', 3)], '2026-12-01', '2026-12-07');
		expect(step).toBe('day');
		expect(bars.map((b) => b.plays)).toEqual([0, 3, 0, 0, 0, 0, 0]);
	});
	it('adds 90 days up into weeks that start on Monday and loses no play', () => {
		const { step, bars } = playSteps([on('2026-09-16'), on('2026-10-04'), on('2026-10-05'), on('2026-12-14', 2)], '2026-09-16', '2026-12-14');
		expect(step).toBe('week');
		expect(bars.every((b) => new Date(b.day).getUTCDay() === 1)).toBe(true);
		expect(bars.find((b) => b.day === '2026-09-28')?.plays).toBe(1);
		expect(total(bars)).toBe(5);
	});
	it('uses months for long histories, across a new year', () => {
		const { step, bars } = playSteps([on('2025-11-30'), on('2026-01-01'), on('2026-12-31')], '', '');
		expect(step).toBe('month');
		expect(bars).toHaveLength(14);
		expect(total(bars)).toBe(3);
	});
	it('draws no endless row for a mistyped year', () => {
		expect(playSteps([on('2026-11-30'), on('2026-12-02')], '0001-01-01', '9999-12-31').bars).toHaveLength(3);
	});
	it('has nothing to draw without plays or with a broken range', () => {
		expect(playSteps([], '2026-12-01', '2026-12-07').bars).toEqual([]);
		expect(playSteps([on('2026-12-02')], '2026-12-07', '2026-12-01').bars).toEqual([]);
	});
});
