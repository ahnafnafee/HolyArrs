import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { settledSearch } from './library-indexed-search.svelte.ts';

beforeEach(() => void vi.useFakeTimers());
afterEach(() => void vi.useRealTimers());

describe('settledSearch', () => {
	it('holds the old words until typing pauses', () => {
		let q = '';
		const s = settledSearch(() => q);
		for (const next of ['a', 'am', 'amb']) {
			s.typed();
			q = next;
			vi.advanceTimersByTime(150);
			expect(s.words).toBe('');
		}
		vi.advanceTimersByTime(60);
		expect(s.words).toBe('amb');
	});

	it('takes a search from the address and an emptied box at once', () => {
		let q = 'amber';
		const s = settledSearch(() => q);
		expect(s.words).toBe('amber');
		q = 'cedar';
		expect(s.words).toBe('cedar');
		s.typed();
		q = '';
		expect(s.words).toBe('');
	});
});
