import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';

// #1289: Choose a release marks freeleech torrents, as the older apps show their indexer flags.
describe('freeleech mark in the release sheet', () => {
	const src = readFileSync(new URL('./ReleaseSheet.svelte', import.meta.url), 'utf8');

	it('shows the mark only for a release the server called freeleech', () => {
		expect(src).toMatch(/\{#if r\.freeleech\}<span class="rs-free"[^>]*>\{t\('mediafiles\.release\.freeleech'\)\}<\/span>\{\/if\}/);
	});

});
