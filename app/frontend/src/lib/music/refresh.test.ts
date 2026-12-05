import { beforeEach, expect, it, vi } from 'vitest';
import { api } from '#lib/core/api.ts';
import { refreshArtist } from './refresh.ts';

vi.mock('#lib/core/api.ts', () => ({ api: { post: vi.fn(), get: vi.fn() } }));
vi.mock('#lib/mediafiles/index.ts', async () => ({ followJob: (await import('#lib/mediafiles/organise.ts')).followJob }));

beforeEach(() => vi.resetAllMocks());

it('waits for every refresh job before the caller reloads album details', async () => {
	vi.mocked(api.post).mockResolvedValue({ job_ids: [7, 8] });
	vi.mocked(api.get).mockResolvedValue({ ID: 7, State: 'done', Progress: 1 });
	await refreshArtist(152);
	expect(api.post).toHaveBeenCalledWith('/titles/152/refresh');
	expect(api.get).toHaveBeenNthCalledWith(1, '/jobs/7');
	expect(api.get).toHaveBeenNthCalledWith(2, '/jobs/8');
});

it('reports a metadata failure instead of treating a queued refresh as success', async () => {
	vi.mocked(api.post).mockResolvedValue({ job_ids: [7] });
	vi.mocked(api.get).mockResolvedValue({ ID: 7, State: 'failed', Progress: 0, Error: { code: 'metadata', message: 'MusicBrainz is unavailable' } });
	await expect(refreshArtist(152)).rejects.toThrow('MusicBrainz is unavailable');
});
