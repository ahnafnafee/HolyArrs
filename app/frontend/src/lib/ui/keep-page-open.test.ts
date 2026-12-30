import { afterEach, expect, it, vi } from 'vitest';
import { keepPageOpen } from './plugin-cards.ts';

afterEach(() => vi.useRealTimers());

it('renews an open plugin page every minute, also after a no, and when shown again, until left or forgotten', async () => {
	vi.useFakeTimers();
	let shown: () => void = () => {};
	const doc = { visibilityState: 'visible', addEventListener: (_: string, f: () => void) => (shown = f), removeEventListener: () => (shown = () => {}) };
	const renew = vi.fn(() => Promise.reject(new Error('gone')));
	const stop = keepPageOpen(renew, doc as unknown as Document);
	expect(renew).not.toHaveBeenCalled();
	await vi.advanceTimersByTimeAsync(3 * 60 * 1000);
	expect(renew).toHaveBeenCalledTimes(3);
	shown();
	expect(renew).toHaveBeenCalledTimes(4);
	doc.visibilityState = 'hidden';
	shown();
	expect(renew).toHaveBeenCalledTimes(4);
	await vi.advanceTimersByTimeAsync(60 * 60 * 1000); // playing in the background
	expect(renew).toHaveBeenCalledTimes(64);
	await vi.advanceTimersByTimeAsync(48 * 60 * 60 * 1000); // forgotten
	const calls = renew.mock.calls.length;
	expect(calls).toBeLessThanOrEqual(4 + 24 * 60);
	doc.visibilityState = 'visible';
	shown();
	expect(renew).toHaveBeenCalledTimes(calls + 1);
	await vi.advanceTimersByTimeAsync(60 * 1000);
	expect(renew).toHaveBeenCalledTimes(calls + 2);
	stop();
	await vi.advanceTimersByTimeAsync(60 * 60 * 1000);
	expect(renew).toHaveBeenCalledTimes(calls + 2);
});
