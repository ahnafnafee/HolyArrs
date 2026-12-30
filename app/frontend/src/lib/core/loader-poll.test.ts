import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { pollVisible } from './loader.ts';

let doc: EventTarget & { visibilityState: string };
const show = (on: boolean) => {
	doc.visibilityState = on ? 'visible' : 'hidden';
	doc.dispatchEvent(new Event('visibilitychange'));
};

beforeEach(() => {
	vi.useFakeTimers();
	doc = Object.assign(new EventTarget(), { visibilityState: 'visible' });
	vi.stubGlobal('document', doc);
});
afterEach(() => {
	vi.unstubAllGlobals();
	vi.useRealTimers();
});

describe('pollVisible', () => {
	it('reads every turn on screen and never while hidden', () => {
		const read = vi.fn();
		const stop = pollVisible(read, 1000);
		vi.advanceTimersByTime(3000);
		expect(read).toHaveBeenCalledTimes(3);
		show(false);
		vi.advanceTimersByTime(60_000);
		expect(read).toHaveBeenCalledTimes(3);
		stop();
	});

	it('reads once at once when a tab that missed turns comes back, and not after a short look away', () => {
		const read = vi.fn();
		const stop = pollVisible(read, 1000);
		show(false);
		vi.advanceTimersByTime(500);
		show(true);
		expect(read).toHaveBeenCalledTimes(0);
		show(false);
		vi.advanceTimersByTime(5000);
		show(true);
		expect(read).toHaveBeenCalledTimes(1);
		show(false);
		show(true);
		expect(read).toHaveBeenCalledTimes(1);
		stop();
		vi.advanceTimersByTime(5000);
		show(false);
		show(true);
		expect(read).toHaveBeenCalledTimes(1);
	});
});
