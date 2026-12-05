import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';

const sheet = readFileSync(new URL('./ReleaseSheet.svelte', import.meta.url), 'utf8');
const show = readFileSync(new URL('./ShowReleases.svelte', import.meta.url), 'utf8');

describe('release lists filter by Source on the server (#1476)', () => {
	for (const [name, src, picked] of [
		['Choose a release', sheet, 'from'],
		['episode, season and album list', show, 'from']
	] as const) {
		it(`${name} asks the server for the picked Source only`, () => {
			expect(src).toContain('${' + picked + " ? `&source_id=${" + picked + "}` : ''}");
		});
		it(`${name} drops a list that arrives after another Source was picked`, () => {
			expect(src).toMatch(/if \(from !== (src|source)\) return/);
		});
		it(`${name} lists every Source the server names, by id`, () => {
			expect(src).toContain('{#each sources as s (s.id)}<option value={s.id}>{s.name}</option>{/each}');
		});
	}
	it('the episode list goes back to every Source when the picked one has nothing left', () => {
		expect(show).toContain('if (from && !sources.some((s) => s.id === from)) return pickSource(0);');
	});
});
