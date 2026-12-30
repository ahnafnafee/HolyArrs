import { describe, expect, it, vi, beforeEach } from 'vitest';

const calls: { m: string; path: string; body?: any }[] = [];
let testOk = true;
vi.mock('#lib/core/api.ts', async (orig) => ({
	...(await orig<any>()),
	api: {
		get: vi.fn(async (path: string) => {
			calls.push({ m: 'get', path });
			return { downloaders: [{ id: 7, name: 'SABnzbd', kind: 'sabnzbd', url: 'http://sab:8080', username: '', secret: '', category: 'tv', priority: 1, path_map: [], tags: [], health: { state: 'paused' } }, { id: 8, name: 'On', health: { state: 'working' } }] };
		}),
		post: vi.fn(async (path: string) => {
			calls.push({ m: 'post', path });
			if (path.endsWith('/test')) return { ok: testOk, text: testOk ? '4.4' : "Can't reach" , health: { state: 'paused' } };
			return {};
		}),
		put: vi.fn(async (path: string, body: any) => {
			calls.push({ m: 'put', path, body });
			return {};
		}),
		del: vi.fn(),
		onSignedOut: vi.fn()
	}
}));

import { checkBrought, hiddenWhere, pausedDownloaders, resumeBrought, saveHiddenKey } from './brought.ts';

describe('brought Downloaders', () => {
	beforeEach(() => {
		calls.length = 0;
		testOk = true;
	});

	it('tests one that answers or not, and resumes neither', async () => {
		expect(await checkBrought(7)).toMatchObject({ ok: true, paused: true });
		expect(calls.map((c) => c.path)).toEqual(['/downloaders/7/test']);
		calls.length = 0;
		testOk = false;
		expect((await checkBrought(7)).ok).toBe(false);
		expect(calls.map((c) => c.path)).toEqual(['/downloaders/7/test']);
	});

	it('saves the pasted key on that row, keeping the rest, then tests it', async () => {
		const r = await saveHiddenKey(7, ' abc ');
		expect(r.ok).toBe(true);
		const put = calls.find((c) => c.m === 'put')!;
		expect(put.path).toBe('/downloaders/7');
		expect(put.body.secret).toBe('abc');
		expect(put.body.category).toBe('tv');
		expect(calls.at(-1)!.path).toBe('/downloaders/7/test');
	});

	it('lists only the paused ones, and Resume asks for that one', async () => {
		expect(await pausedDownloaders()).toEqual([{ id: 7, name: 'SABnzbd', url: 'http://sab:8080' }]);
		expect(await resumeBrought(7)).toBe('');
		expect(calls.at(-1)!.path).toBe('/downloaders/7/resume');
	});

	it('names where SABnzbd shows its key', () => {
		expect(hiddenWhere('sabnzbd')).toBe('SABnzbd > Config > General');
	});
});
