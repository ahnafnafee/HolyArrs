import { describe, expect, it, vi } from 'vitest';
import { ApiError } from '../api.ts';

const get = vi.fn();
vi.mock('../api.ts', async (orig) => ({ ...(await orig<typeof import('../api.ts')>()), api: { get: (...a: unknown[]) => get(...a), post: vi.fn(), warm: vi.fn(), onSignedOut: vi.fn(), setCsrf: vi.fn() } }));

const { loadUISettings } = await import('./autoplay.svelte.ts');

describe('UI settings', () => {
	// Read before sign-in, the settings are refused; once signed in they are asked again.
	it('asks again after a refused read and keeps the answer that came', async () => {
		get.mockRejectedValueOnce(new ApiError('sign in first', 401));
		await loadUISettings();
		expect(get).toHaveBeenCalledTimes(1);
		get.mockResolvedValueOnce({ autoplay_trailers: false });
		await loadUISettings();
		expect(get).toHaveBeenCalledTimes(2);
		await loadUISettings();
		expect(get).toHaveBeenCalledTimes(2);
	});
});
