import { describe, expect, it, vi } from 'vitest';

vi.mock('svelte', async (orig) => ({ ...(await orig<any>()), setContext: () => {} }));
vi.mock('#lib/core/api.ts', async (orig) => ({
	...(await orig<any>()),
	api: {
		get: vi.fn(async (path: string) =>
			path === '/downloaders'
				? { downloaders: [
					{ id: 1, name: 'Old qBit', kind: 'qbittorrent', health: { state: 'paused' } },
					{ id: 2, name: 'SAB', kind: 'sabnzbd', health: { state: 'working' } }
				] }
				: {}
		),
		onSignedOut: vi.fn()
	}
}));

import { createWelcomeSources } from './welcome-sources.svelte.ts';

describe('Setup, Done', () => {
	it('lists a paused Downloader as still to do, not as set up', async () => {
		const s = createWelcomeSources({ busy: false, listDownloaders: async () => [], reload: async () => {} });
		await s.loadTodo();
		expect(s.haveSet).toEqual(['SABnzbd']);
		expect(s.todo.find((i) => i.label.startsWith('Old qBit'))).toEqual({ label: 'Old qBit · Paused', path: '/settings/downloaders', end: 'Resume' });
		expect(s.todo.some((i) => i.label.startsWith('SAB'))).toBe(false);
	});
});
