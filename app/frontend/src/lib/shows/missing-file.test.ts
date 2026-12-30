import { describe, expect, it } from 'vitest';
import { seasonLine, seasonName, showProgress } from './labels.ts';
import { fileGone, fileHere, matches } from '../mediafiles/library.ts';
import { libraryState } from '../mediafiles/library-state.ts';
import { anyMissing, epQuality } from '../discover/title-library-words.ts';
import { albumStateOf, artistProgress } from '../music/labels.ts';
import type { SeasonSummary, ShowInfo, TitleView } from '../core/types.ts';

// A file deleted by hand, found gone by a rescan, is said to be missing.
const season = (o: Partial<SeasonSummary> = {}): SeasonSummary => ({ number: 1, name: seasonName(1), keep_up_to_date: true, episodes: 3, aired: 3, in_library: 2, file_missing: 1, file_missing_kept: 1, missing: 0, not_out_yet: 0, better_wanted: 0, ...o });
const info = (o: Partial<ShowInfo> = {}): ShowInfo => ({ details_source: 'tmdb', episode_order: 'aired', new_seasons: 'all', status: 'running', seasons: [season()], episodes: 3, missing: 0, not_out_yet: 0, in_library: 2, file_missing: 1, better_wanted: 0, ...o });
const show = (s: ShowInfo): TitleView => ({ id: 9, kind: 'show', name: 'S', ids: null, keep_up_to_date: true, why_added: 'by_hand', release_gate: 'released', gate_delay_days: 0, artwork: [], stage: 'running', gate_open: true, gate_reason: '', versions: [], slots: [], show: s });

describe('a missing file', () => {
	it('is counted on the season line and the show progress', () => {
		expect(seasonLine(season())).toBe('2 of 3 aired in the Library · Missing file: 1');
		expect(showProgress(info())).toBe('2 of 3 episodes in the Library · Missing file: 1');
		expect(seasonLine(season({ in_library: 3, file_missing: undefined }))).toBe('3 of 3 aired in the Library');
	});
	it('is what the Library list says of the show, also with every file gone', () => {
		for (const s of [info(), info({ in_library: 0, file_missing: 3 })]) {
			expect(libraryState(show(s))?.label).toBe('Missing file');
			expect(matches(show(s), 'file_missing')).toBe(true);
		}
		expect(matches(show(info({ file_missing: undefined })), 'file_missing')).toBe(false);
	});
	it('is said of a Slot unless something is on the way to replace it', () => {
		expect(fileGone({ state: 'in_library', file_missing: true })).toBe(true);
		expect(fileGone({ state: 'better_wanted', file: { State: 'missing' } })).toBe(true);
		expect(fileGone({ state: 'downloading', file_missing: true })).toBe(false);
		expect(fileGone({ state: 'searching', file_missing: true })).toBe(false);
		expect(fileGone({ state: 'in_library', file: { State: 'present' } })).toBe(false);
		expect(fileGone(undefined)).toBe(false);
	});
	it('is not a file you can save or whose quality you have, also while an upgrade failed', () => {
		const file = { State: 'present', Quality: { resolution: 1080, source: 'web_dl' } }, gone = { ...file, State: 'missing' };
		const ep = (f: Record<string, unknown>) => ({ slots: [{ id: 1, state: 'failed', state_label: 'Failed', file: f }] }) as unknown as Parameters<typeof epQuality>[0];
		expect([fileHere({ state: 'failed', file }), fileHere({ state: 'failed', file: gone }), fileHere({ state: 'in_library', file, file_missing: true }), fileHere(undefined)]).toEqual([true, false, false, false]);
		expect([epQuality(ep(file)), epQuality(ep(gone))]).toEqual(['1080p WEB', '']);
	});
	it('can be looked for with the rest of its season', () => {
		expect(anyMissing(season())).toBe(true);
		expect(anyMissing(season(), false)).toBe(false); // the show is off
		expect(anyMissing(season({ file_missing_kept: undefined }))).toBe(false); // deleted and no longer kept up to date
		expect(anyMissing(season({ file_missing_kept: 0, by_version: { 2: { in_library: 2, file_missing: 1, file_missing_kept: 1, missing: 0, better_wanted: 0, downloading: 0, failed: 0 } } }))).toBe(true);
	});
	it('is said of an artist and an album too', () => {
		const artist = { mbid: 'x', status: 'running', new_albums: 'all', album_types: [], secondary_types: [], release_statuses: [], albums: 1, included: 1, tracks: 3, in_library: 2, file_missing: 1, missing: 0, not_out_yet: 0, better_wanted: 0 };
		const view = { ...show(info()), kind: 'artist', show: undefined, artist } as unknown as TitleView;
		expect(libraryState(view)?.label).toBe('Missing file');
		expect(matches(view, 'file_missing')).toBe(true);
		expect(artistProgress(artist)).toContain('Missing file: 1');
		expect(albumStateOf({ state: 'partial', file_missing: 1 }).label).toBe('Missing file');
		expect(albumStateOf({ state: 'downloading', file_missing: 1 }).label).toBe('Downloading');
		expect(albumStateOf({ state: 'partial' }).label).toBe('Some tracks in');
	});
});
