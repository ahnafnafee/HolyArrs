import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';

const src = readFileSync(new URL('./TitlePage.svelte', import.meta.url), 'utf8');

describe('Title page on a live update', () => {
	// The Library page hands the title page kind and tmdb as expressions over its own copy of the title. A live update
	// (or switching Keep up to date) replaces that copy with the same values; anything loaded by kind and TMDB id must
	// not empty itself and load again, or the logo blinks out.
	it('loads the logo, scores and awards once per title', () => {
		expect(src).toContain('const sameKind = $derived(kind);');
		expect(src).toContain('const sameTmdb = $derived(tmdb);');
		const reads = [...src.matchAll(/const k = (\w+), id = (\w+);\n(.*)\n/g)];
		expect(reads.length).toBeGreaterThanOrEqual(4);
		for (const [, k, id, next] of reads) {
			// Either the derived copies, or the main load, which checks the key itself.
			if (k === 'kind') expect(next).toContain('loadedKey');
			else expect([k, id]).toEqual(['sameKind', 'sameTmdb']);
		}
	});
});
