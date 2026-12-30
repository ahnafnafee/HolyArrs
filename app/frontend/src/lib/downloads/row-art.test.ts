import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import type { DownloadRow } from '../core/types.ts';
import { poster } from './row-art.ts';

const row = (r: Partial<DownloadRow>) => r as DownloadRow;

describe('posters on Downloads', () => {
	it("takes the row's own artwork, else its title's poster", () => {
		const art = new Map([[7, '/seven.jpg']]);
		expect(poster(row({ title_id: 7, artwork: '/own.jpg' }), art)).toBe('/own.jpg');
		expect(poster(row({ title_id: 7 }), art)).toBe('/seven.jpg');
		expect(poster(row({ title_id: 8 }), art)).toBeUndefined();
		expect(poster(row({}), art)).toBeUndefined();
	});
	it('never reads the whole Library for them', () => {
		const page = readFileSync(new URL('../../routes/downloads/+page.svelte', import.meta.url), 'utf8');
		expect(page).toContain('titleArtOf(');
		expect(page).not.toMatch(/libraryBrief|libraryTitles|titleArt\(/);
	});
});
