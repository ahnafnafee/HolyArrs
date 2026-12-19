import { every, listKinds, listKindsWith, listLink, listSeasons, pluginListLabel, titleKinds } from './lists.ts';
import { describe, expect, it } from 'vitest';

describe('outside lists', () => {
	it('links each list to its own site', () => {
		expect(listLink('tmdb_list', '42')).toBe('https://www.themoviedb.org/list/42');
		expect(listLink('trakt_list', 'ana/favourites')).toBe('https://trakt.tv/users/ana/lists/favourites');
		expect(listLink('trakt_list', 'ana/watchlist')).toBe('https://trakt.tv/users/ana/watchlist');
		expect(listLink('trakt_list', 'broken')).toBe('');
		expect(listLink('trakt_list', 'chart:trending')).toBe('https://trakt.tv/movies/trending');
		expect(listLink('trakt_list', 'chart:watched-weekly', 'show')).toBe('https://trakt.tv/shows/watched/weekly');
		expect(listLink('mdblist_list', 'lab/top-picks')).toBe('https://mdblist.com/lists/lab/top-picks');
		expect(listLink('mdblist_list', 'bad')).toBe('');
	});
	it('offers MDBList and Simkl lists beside TMDB and Trakt', () => {
		expect(listKinds.map(([k]) => k)).toEqual(['tmdb_list', 'trakt_list', 'mdblist_list', 'simkl_list']);
	});
	it('offers plugin lists only while turned on, or for a list that already is one', () => {
		expect(listKindsWith(false).map(([k]) => k)).not.toContain('plugin_list');
		expect(listKindsWith(true).map(([k]) => k).at(-1)).toBe('plugin_list');
		expect(listKindsWith(false, 'plugin_list').map(([k]) => k)).toContain('plugin_list');
		expect(listLink('plugin_list', 'plugin://mdblist/ana/top')).toBe('');
	});
	it('names a plugin list by its plugin and list, or its ref when no plugin offers it now', () => {
		const offered = [{ plugin: 'mdblist', plugin_name: 'MDBList', ref: 'plugin://mdblist/ana/top', name: "Ana's top", title_kind: 'movie' as const }];
		expect(pluginListLabel('plugin://mdblist/ana/top', offered)).toBe("MDBList: Ana's top");
		expect(pluginListLabel('plugin://gone/x', offered)).toBe('plugin://gone/x');
	});
	it('offers the show season choices plus the first season', () => {
		expect(listSeasons.map(([v]) => v)).toEqual(['all', 'future', 'latest', 'first', 'none']);
		expect(titleKinds.map(([v]) => v)).toEqual(['movie', 'show']);
	});
	it('says how often a list is read', () => {
		expect(every(12)).toBe('every 12 hours');
		expect(every(24)).toBe('every day');
		expect(every(72)).toBe('every 3 days');
	});
});
