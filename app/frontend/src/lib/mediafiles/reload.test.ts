import { describe, expect, it, vi } from 'vitest';
import { createReloader } from './reload.ts';

describe('createReloader', () => {
	it('coalesces a burst while running into one extra reload', async () => {
		let resolveFirst!: (v: boolean) => void;
		let runs = 0;
		const run = vi.fn(() => {
			runs++;
			if (runs === 1) return new Promise<boolean>((res) => (resolveFirst = res));
			return Promise.resolve(true);
		});
		const r = createReloader(run, 100, 1000);
		r.trigger();
		r.trigger();
		r.trigger();
		expect(run).toHaveBeenCalledTimes(1);
		resolveFirst(true);
		await Promise.resolve();
		await Promise.resolve();
		expect(run).toHaveBeenCalledTimes(2);
	});

	it('backs off exponentially after failures and resets on success', async () => {
		vi.useFakeTimers();
		try {
			let next = false;
			const run = vi.fn(async () => next);
			const r = createReloader(run, 1000, 4000);

			r.trigger();
			await Promise.resolve();
			expect(run).toHaveBeenCalledTimes(1);

			r.trigger();
			expect(run).toHaveBeenCalledTimes(1);
			await vi.advanceTimersByTimeAsync(999);
			expect(run).toHaveBeenCalledTimes(1);
			await vi.advanceTimersByTimeAsync(1);
			expect(run).toHaveBeenCalledTimes(2);

			r.trigger();
			await vi.advanceTimersByTimeAsync(1999);
			expect(run).toHaveBeenCalledTimes(2);
			await vi.advanceTimersByTimeAsync(1);
			expect(run).toHaveBeenCalledTimes(3);

			r.trigger();
			await vi.advanceTimersByTimeAsync(3999);
			expect(run).toHaveBeenCalledTimes(3);
			await vi.advanceTimersByTimeAsync(1);
			expect(run).toHaveBeenCalledTimes(4);

			r.trigger();
			next = true;
			await vi.advanceTimersByTimeAsync(4000);
			expect(run).toHaveBeenCalledTimes(5);

			r.trigger();
			expect(run).toHaveBeenCalledTimes(6);
		} finally {
			vi.useRealTimers();
		}
	});

	it('clears backoff on reset and stops scheduling after stop', async () => {
		vi.useFakeTimers();
		try {
			const run = vi.fn(async () => false);
			const r = createReloader(run, 1000, 8000);

			r.trigger();
			await Promise.resolve();
			expect(run).toHaveBeenCalledTimes(1);

			r.trigger();
			r.reset();
			await vi.advanceTimersByTimeAsync(2000);
			expect(run).toHaveBeenCalledTimes(1);

			r.trigger();
			await Promise.resolve();
			expect(run).toHaveBeenCalledTimes(2);

			r.trigger();
			r.stop();
			await vi.advanceTimersByTimeAsync(5000);
			expect(run).toHaveBeenCalledTimes(2);
		} finally {
			vi.useRealTimers();
		}
	});
});
