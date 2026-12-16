import { describe, expect, it, vi } from 'vitest';
import { createClient } from '../core/api.ts';
import { keptGrid, libraryGrid } from './owned.ts';
import { live } from '../core/live.svelte.ts';

const client = () => createClient(async (url) => new Response(JSON.stringify({ titles: [{ id: String(url).includes('movie') ? 1 : 2 }] }), { headers: { 'Cache-Control': 'private, no-cache' } }), () => undefined);

describe('keptGrid', () => {
	it('keeps each kind for its person, stale after a change or a minute', async () => {
		vi.useFakeTimers({ toFake: ['Date'] });
		const c = client();
		await libraryGrid(c, 'movie', '1 en');
		await libraryGrid(c, 'show', '1 en');
		expect(keptGrid(c, 'movie', '1 en')).toEqual({ titles: [{ id: 1 }], fresh: true });
		expect(keptGrid(c, 'show', '1 en')?.titles).toEqual([{ id: 2 }]);
		expect(keptGrid(c, 'movie', '2 en')).toBeUndefined();
		await c.post('/titles/1/refresh');
		expect(keptGrid(c, 'movie', '1 en')?.fresh).toBe(false);
		await libraryGrid(c, 'movie', '1 en');
		live.dispatch(JSON.stringify({ topic: 'download', data: {} }));
		c.forget();
		expect(keptGrid(c, 'movie', '1 en')?.fresh).toBe(true);
		live.dispatch(JSON.stringify({ topic: 'slot', data: {} }));
		expect(keptGrid(c, 'movie', '1 en')?.fresh).toBe(false);
		await libraryGrid(c, 'movie', '1 en');
		vi.advanceTimersByTime(61_000);
		expect(keptGrid(c, 'movie', '1 en')?.fresh).toBe(false);
		vi.useRealTimers();
	});

	it('serves a kind from the whole Library and holds each title once', async () => {
		const c = client();
		await libraryGrid(c, 'movie', '1 en');
		await libraryGrid(c, 'all', '1 en');
		expect(keptGrid(c, 'show', '1 en')?.titles).toEqual([{ id: 2 }]);
		await libraryGrid(c, 'movie', '1 en');
		expect(keptGrid(c, 'show', '1 en')).toBeUndefined();
	});
});
