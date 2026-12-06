import { describe, expect, it } from 'vitest';
import { ownableLibraries, ownedKeys, ownedSummaryWords, ownsKind, type OwnedLibrary } from './owned-libraries.ts';

const libs: OwnedLibrary[] = [
	{ key: '1', title: 'Films', kind: 'movie', owned: true },
	{ key: '2', title: 'Music', kind: 'music' },
	{ key: '3', title: 'TV', kind: 'show' }
];

describe('owned libraries', () => {
	it('works the same for Plex, Jellyfin and Emby, and not for refresh-only servers', () => {
		expect(['plex', 'jellyfin', 'emby', 'silo'].every((k) => ownsKind(k as 'plex'))).toBe(true);
		expect(ownsKind('kodi')).toBe(false);
		expect(ownsKind('subsonic')).toBe(false);
	});
	it('offers movie and TV libraries only, and sends the ones switched on in order', () => {
		expect(ownableLibraries(libs).map((l) => l.key)).toEqual(['1', '3']);
		expect(ownedKeys(libs, { '3': true, '2': true, '1': true })).toEqual(['1', '3']);
		expect(ownedKeys(libs, {})).toEqual([]);
	});
	it('says what the last read found, or that none was made', () => {
		expect(ownedSummaryWords(undefined)).toBe('Not read yet');
		expect(ownedSummaryWords({ movies: 0, shows: 0 })).toBe('Not read yet');
		const now = Date.parse('2026-11-29T12:00:00Z');
		expect(ownedSummaryWords({ movies: 412, shows: 1, read_at: '2026-11-29T11:55:00Z' }, now)).toMatch(/^412 movies, 1 show · /);
	});
});
