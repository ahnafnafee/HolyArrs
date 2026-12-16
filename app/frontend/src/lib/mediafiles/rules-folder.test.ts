import { describe, expect, it } from 'vitest';
import { folderForRules, startChoices } from './title-defaults.ts';
import { secondVersion } from './library.ts';
import type { LibraryFolder, PickRulesView } from '../core/types.ts';

const folders = [
	{ id: 1, kind: 'movie', label: 'Movies', path: '/m', health: 'ok' },
	{ id: 2, kind: 'movie', label: 'Old', path: '/old', health: 'ok' }
] as LibraryFolder[];
const rules = [
	{ id: 5, name: 'HD', kinds: ['movie'], preset: true },
	{ id: 6, name: '4K', kinds: ['movie'], preset: true, movie_folder_id: 2 }
] as PickRulesView[];
const defaults = { movie: { library_folder_id: 1, pick_rules_id: 5, keep_up_to_date: true, search_on_add: true }, show: { library_folder_id: 0, pick_rules_id: 0, keep_up_to_date: true, search_on_add: false } };

describe('the folder set on Pick rules', () => {
	it('is followed when other rules are picked, and left again after', () => {
		expect(startChoices(defaults, folders, rules, 'movie').folderId).toBe(1);
		expect(startChoices({ ...defaults, movie: { ...defaults.movie, pick_rules_id: 6 } }, folders, rules, 'movie').folderId).toBe(2);
		const on = folderForRules(1, false, rules, 6, folders, 'movie', () => 1);
		expect(on).toEqual({ folderId: 2, byRules: true });
		expect(folderForRules(on.folderId, on.byRules, rules, 5, folders, 'movie', () => 1)).toEqual({ folderId: 1, byRules: false });
	});

	it('places a second Version before the guess by name', () => {
		expect(secondVersion(rules, folders, 1).library_folder_id).toBe(2);
	});
});
