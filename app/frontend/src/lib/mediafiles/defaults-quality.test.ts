import { describe, expect, it } from 'vitest';
import type { LibraryFolder, PickRulesView } from '../core/types.ts';
import { builtInDefaults, defaultsQuality, startChoices } from './title-defaults.ts';

const rules = [
	{ id: 1, name: 'Standard', kinds: ['movie', 'show'] },
	{ id: 2, name: '4K', kinds: ['movie', 'show'] }
] as PickRulesView[];
const folder = { id: 9, kind: 'movie', health: 'ok', default_pick_rules_id: 2 } as LibraryFolder;
const saved = (id: number) => ({ ...builtInDefaults, movie: { ...builtInDefaults.movie, pick_rules_id: id } });

describe('Quality on Movies and TV defaults', () => {
	it("does not offer the folder's quality in hands-off mode with no Library folder, and shows the set an add uses", () => {
		const q = defaultsQuality(saved(0), [], rules, 'movie', true);
		expect(q).toEqual({ folderOwn: false, value: 1 });
		expect(q.value).toBe(startChoices(saved(0), [], rules, 'movie').rulesId);
	});

	it('shows a saved set as it is, and replaces one that is gone', () => {
		expect(defaultsQuality(saved(2), [], rules, 'movie', true).value).toBe(2);
		expect(defaultsQuality(saved(7), [], rules, 'movie', true).value).toBe(1);
	});

	it("keeps the folder's quality when there is a folder of the kind, or hands-off mode is off", () => {
		expect(defaultsQuality(saved(0), [folder], rules, 'movie', true)).toEqual({ folderOwn: true, value: 0 });
		expect(defaultsQuality(saved(0), [], rules, 'movie', false)).toEqual({ folderOwn: true, value: 0 });
		expect(defaultsQuality(saved(0), [folder], rules, 'show', true).folderOwn).toBe(false);
	});
});
