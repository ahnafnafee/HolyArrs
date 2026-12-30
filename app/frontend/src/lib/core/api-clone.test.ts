import { afterEach, describe, expect, it, vi } from 'vitest';
import { createClient } from './api.ts';

describe('api client copies', () => {
	afterEach(() => vi.restoreAllMocks());

	it('skips structuredClone for uncached single-caller responses and isolates shared ones', async () => {
		const cloneSpy = vi.spyOn(globalThis, 'structuredClone');
		vi.stubGlobal('fetch', async (url: string) => {
			const isNoStore = url.includes('nostore');
			return new Response(JSON.stringify({ items: [1, 2, 3] }), {
				headers: {
					'Content-Type': 'application/json',
					'Cache-Control': isNoStore ? 'no-store' : 'private, max-age=30'
				}
			});
		});
		const client = createClient();
		const a = await client.get<{ items: number[] }>('/nostore');
		expect(a.items).toEqual([1, 2, 3]);
		expect(cloneSpy).toHaveBeenCalledTimes(0);

		const b = await client.get<{ items: number[] }>('/cached');
		b.items.push(99);
		const c = await client.get<{ items: number[] }>('/cached');
		expect(c.items).toEqual([1, 2, 3]);
		expect(cloneSpy.mock.calls.length).toBeGreaterThanOrEqual(1);
		vi.unstubAllGlobals();
	});
});
