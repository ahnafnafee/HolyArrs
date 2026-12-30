import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { filePointsWhy, type FilePointsView } from './file-points.ts';

const base: FilePointsView = { step: '1080p_web', good_enough_at: '1080p_web', step_reached: true, points: 1675, good_enough_points: 1500, good_enough: true, meets_version: true, traits: [], names: {} };
const step = (s: string) => s.toUpperCase();

describe('filePointsWhy', () => {
	it('says nothing for a file that is good enough', () => {
		expect(filePointsWhy(base, step)).toEqual([]);
	});
	it('names the step, the points short and the version', () => {
		const why = filePointsWhy({ ...base, step: '720p_web', step_reached: false, points: 75, good_enough_points: 1600, good_enough: false, meets_version: false }, step);
		expect(why).toHaveLength(3);
		expect(why[0]).toContain('720P_WEB');
		expect(why[0]).toContain('1080P_WEB');
		expect(why[1]).toContain('1525');
	});
	it('reads an unknown step and no points bar', () => {
		const why = filePointsWhy({ ...base, step: '', step_reached: false, good_enough_points: null, good_enough: false }, step);
		expect(why).toHaveLength(1);
	});
	it('names a missing wanted language', () => {
		const why = filePointsWhy({ ...base, good_enough: false, meets_language: false }, step);
		expect(why).toEqual(["Misses the Pick rules' wanted language"]);
	});
});

describe('Title page parts on a live update', () => {
	// Each download progress update replaces the page's copy of the title, so these loads run again. They have to: an upgrade
	// or other Quality Rules change the answer under the same address. But what is on screen stays until the new answer is
	// here, or the row shrinks for a moment and everything below it jumps (#2625).
	const effect = (file: string) => {
		const src = readFileSync(new URL(file, import.meta.url), 'utf8');
		const start = src.indexOf('$effect(() => {');
		return src.slice(start, src.indexOf('\n\t});', start));
	};
	it('reads the points again, and empties them only for another Slot', () => {
		const load = effect('./FilePoints.svelte');
		expect(load).toContain('`/titles/${titleId}/points?slot=${slotId}`');
		expect(load).toContain('if (url !== shown) fp = null;');
		expect(load).not.toMatch(/^\t\tfp = null;/m);
		expect(load).toContain('return () => ask.abort();');
	});
	it('empties the media server buttons only for another title', () => {
		const load = effect('../mediaservers/WatchLinks.svelte');
		expect(load).toContain('if (id !== shown) links = [];');
		expect(load).not.toMatch(/^\t\tlinks = \[\];/m);
	});
});
