import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { api } from './api.ts';
import { createLive } from './live.svelte.ts';

const stream = () => createLive(() => ({ onopen: null, onerror: null, onmessage: null, close() {} }));

describe('live stream and shared reads', () => {
	let asked: string[] = [];
	beforeEach(() => {
		asked = [];
		vi.stubGlobal('fetch', async (url: string) => {
			asked.push(url.replace(/^.*\/api\/v1/, ''));
			return new Response('{}');
		});
		api.forget();
	});
	afterEach(() => vi.unstubAllGlobals());

	it('forgets shared reads before listeners reload', () => {
		const forget = vi.spyOn(api, 'forget');
		const l = stream();
		let seen = 0;
		l.on('title', () => {
			expect(forget).toHaveBeenCalled();
			seen++;
		});
		l.dispatch(JSON.stringify({ topic: 'title', data: {} }));
		expect(seen).toBe(1);
	});

	it.each(['dl', 'download'])('keeps pages fetched ahead while %s messages come in, and reads the rest again', async (topic) => {
		const ahead = ['/metadata/movie/603', '/titles/lookup?term=tmdb%3A603', '/shows/lookup?term=tmdb%3A1396&source=tmdb', '/explore/new?type=all&page=0'];
		const rest = ['/titles/5', '/downloads/view?limit=100', '/imports?limit=100', '/searches', '/asks?limit=200', '/home'];
		for (const p of [...ahead, ...rest]) await api.warm(p, 30_000);
		asked = [];
		stream().dispatch(JSON.stringify({ topic, data: {} }));
		for (const p of [...ahead, ...rest]) await api.get(p);
		expect(asked).toEqual(rest);
	});

	it.each([
		['job', '/schedules'],
		['job', '/titles/5/releases?limit=25&offset=0'],
		['releases', '/held?limit=25&offset=0'],
		['releases', '/turned-down?limit=25&offset=0'],
		['event', '/holding?title_id=5'],
		['event', '/subtitle-sites'],
		['ask', '/metadata/movie/603'],
		['slot', '/metadata/movie/603']
	])('%s reads %s again', async (topic, path) => {
		await api.warm(path, 30_000);
		asked = [];
		stream().dispatch(JSON.stringify({ topic, data: {} }));
		await api.get(path);
		expect(asked).toEqual([path]);
	});
});
