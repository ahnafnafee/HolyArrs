import { describe, expect, it } from 'vitest';
import { render } from 'svelte/server';
import BringApps from './BringApps.svelte';

const row = (over: object) => ({ key: 'qbittorrent', name: 'qBittorrent', done: false, line: 'qbit:8080 · Paused', from: ['Radarr'], open: () => {}, manage: () => {}, another: () => {}, ...over });
const html = (over: object) => render(BringApps as any, { props: { view: 'rows', rows: [row(over)], bring: {}, busy: false, appName: (k: string) => k } }).body;

describe('#3214 a paused Downloader in Setup', () => {
	it('is not ticked, and keeps its address, Paused and Manage', () => {
		const body = html({ look: true });
		expect(body).toContain('qbit:8080 · Paused');
		expect(body).toContain('tool-qbittorrent-manage');
		expect(body).toContain('aria-label="qBittorrent, Paused"');
		expect(body).toMatch(/class="app look|class="app[^"]* look/);
	});
	it('one not connected shows neither', () => {
		const body = html({ line: '' });
		expect(body).not.toContain('tool-qbittorrent-manage');
	});
});
