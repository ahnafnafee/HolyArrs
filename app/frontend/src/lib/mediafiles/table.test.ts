import { describe, expect, it } from 'vitest';
import type { TitleView } from '../core/types.ts';
import { readFilter } from './library-url.ts';
import { activeCount, applyLayout, bulkSearchBody, folderFor, chosenColumns, columnsFor, columnSort, fitColumns, rowTitleFloor, filterCounts, loadColumns, loadSaved, moveColumn, noFilter, passes, playsFarOff, sameFilter, saveColumns, saveSaved, sortLabel, sortLabels, sortsFor, sortTitles, startDir, statusCount, tableMinWidth, type FilterContext, type FilterState } from './table.ts';

function memory() {
	const m = new Map<string, string>();
	return { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v), m };
}

function movie(id: number, name: string, extra: Partial<TitleView> = {}): TitleView {
	return { id, kind: 'movie', name, ids: null, keep_up_to_date: true, why_added: '', release_gate: '', gate_delay_days: 0, stage: '', gate_open: true, gate_reason: '', artwork: [], versions: [], slots: [], ...extra } as TitleView;
}
function show(id: number, name: string, s: Partial<NonNullable<TitleView['show']>>, extra: Partial<TitleView> = {}): TitleView {
	return movie(id, name, { kind: 'show', show: { details_source: '', episode_order: '', new_seasons: '', status: '', seasons: [], episodes: 10, missing: 0, not_out_yet: 0, in_library: 0, better_wanted: 0, ...s }, ...extra });
}

describe('column layout', () => {
	it('is saved per member and library, and read back in the saved order', () => {
		const store = memory();
		const cols = moveColumn(columnsFor('show'), 3, 0).map((c) => (c.id === 'network' ? { ...c, on: false } : c));
		saveColumns(7, 'show', cols, store);
		expect([...store.m.keys()]).toEqual(['holyarrs.library-columns.7.show']);
		const back = loadColumns(7, 'show', store);
		expect(back.map((c) => c.id)).toEqual(cols.map((c) => c.id));
		expect(back.find((c) => c.id === 'network')?.on).toBe(false);
		expect(loadColumns(8, 'show', store)).toEqual(columnsFor('show'));
		expect(loadColumns(7, 'movie', store)).toEqual(columnsFor('movie'));
	});
	it('drops unknown columns and keeps ones added since', () => {
		const got = applyLayout('artist', [{ id: 'size', on: false }, { id: 'nope' as never, on: true }]);
		expect(got[0]).toMatchObject({ id: 'status', on: true });
		expect(got.find((c) => c.id === 'size')).toMatchObject({ on: false });
		expect(got.map((c) => c.id).sort()).toEqual(columnsFor('artist').map((c) => c.id).sort());
	});
	it('survives broken storage', () => {
		expect(loadColumns(1, 'movie', { getItem: () => '{nope' })).toEqual(columnsFor('movie'));
		expect(() => saveColumns(1, 'movie', columnsFor('movie'), { setItem: () => { throw new Error('full'); } })).not.toThrow();
	});
	it('moves a column within bounds', () => {
		const ids = (c: ReturnType<typeof columnsFor>) => c.map((x) => x.id);
		const base = columnsFor('movie');
		expect(ids(moveColumn(base, 0, 99)).at(-1)).toBe('status');
		expect(moveColumn(base, -1, 2)).toBe(base);
	});
});

describe('sorting', () => {
	const ts = [
		movie(1, 'The Zebra', { year: 2001, size_bytes: 10, added_at: '2026-01-02T00:00:00Z' }),
		movie(2, 'Alpha', { year: 2020, size_bytes: 30, added_at: '2026-03-01T00:00:00Z' }),
		movie(3, 'a Beta', { size_bytes: 20 })
	];
	it('sorts names without a leading article', () => {
		expect(sortTitles(ts, 'name').map((t) => t.id)).toEqual([2, 3, 1]);
		expect(sortTitles(ts, 'name', 'desc').map((t) => t.id)).toEqual([1, 3, 2]);
	});
	it('keeps blanks last in both directions', () => {
		expect(sortTitles(ts, 'year', 'desc').map((t) => t.id)).toEqual([2, 1, 3]);
		expect(sortTitles(ts, 'year', 'asc').map((t) => t.id)).toEqual([1, 2, 3]);
		expect(sortTitles(ts, 'added', 'asc').map((t) => t.id)).toEqual([1, 2, 3]);
	});
	it('sorts by size and by episode progress', () => {
		expect(sortTitles(ts, 'size', 'desc').map((t) => t.id)).toEqual([2, 3, 1]);
		const shows = [show(4, 'Half', { in_library: 5 }), show(5, 'Full', { in_library: 10 }), show(6, 'None', { in_library: 0 })];
		expect(sortTitles(shows, 'progress', 'desc').map((t) => t.id)).toEqual([5, 4, 6]);
	});
	it('puts shows with no next episode last', () => {
		const shows = [show(7, 'Ended', {}), show(8, 'Soon', { next_air_date: '2026-11-01' }), show(9, 'Sooner', { next_air_date: '2026-10-25' })];
		expect(sortTitles(shows, 'next').map((t) => t.id)).toEqual([9, 8, 7]);
	});
	it('sorts by score, highest first, with unscored and low-vote titles last both ways', () => {
		const scored = [
			movie(1, 'Mid', { score: 7.4, votes: 900 }),
			movie(2, 'None', {}),
			movie(3, 'Top', { score: 8.1, votes: 5000 }),
			movie(4, 'Few votes', { score: 9.5, votes: 3 }),
			movie(5, 'Low', { score: 6, votes: 40 }),
			movie(6, 'Zero', { score: 0, votes: 0 })
		];
		expect(startDir('score')).toBe('desc');
		expect(sortTitles(scored, 'score', 'desc').map((t) => t.id)).toEqual([3, 1, 5, 4, 2, 6]);
		expect(sortTitles(scored, 'score', 'asc').map((t) => t.id)).toEqual([5, 1, 3, 4, 2, 6]);
	});
	it('breaks score ties by name', () => {
		const tie = [movie(1, 'Zulu', { score: 7, votes: 100 }), movie(2, 'Alpha', { score: 7, votes: 100 })];
		expect(sortTitles(tie, 'score', 'desc').map((t) => t.id)).toEqual([2, 1]);
	});
	it('offers score for movies, shows and All, never for music', () => {
		for (const k of ['movie', 'show', 'all'] as const) expect(sortsFor(k)).toContain('score');
		expect(sortsFor('artist')).not.toContain('score');
		expect(columnSort.score).toBe('score');
		expect(columnsFor('movie').find((c) => c.id === 'score')?.on).toBe(false);
		expect(columnsFor('show').find((c) => c.id === 'score')?.on).toBe(false);
		expect(columnsFor('artist').some((c) => c.id === 'score')).toBe(false);
	});
});

describe('search all', () => {
	const slot = (state: string) => [{ id: 1, version: 'Main', version_id: 1, state, state_label: '' }] as TitleView['slots'];
	const ts = [
		movie(1, 'Low copy', { slots: slot('better_wanted') }),
		movie(2, 'Good copy', { slots: slot('in_library') }),
		movie(3, 'Not yet', { slots: slot('wanted') }),
		show(4, 'Low episodes', { better_wanted: 3, in_library: 10 }),
		show(5, 'Fine show', { in_library: 10 })
	];
	const ctx: FilterContext = { askers: () => [], seriesOf: () => undefined };
	it('counts the Better copy titles of the kind shown', () => {
		expect(statusCount(ts, 'all', 'better', ctx)).toBe(2);
		expect(statusCount(ts, 'movie', 'better', ctx)).toBe(1);
		expect(statusCount(ts, 'show', 'better', ctx)).toBe(1);
		expect(statusCount(ts, 'artist', 'better', ctx)).toBe(0);
		expect(statusCount(ts, 'all', 'missing', ctx)).toBe(1);
	});
	it('sends the kind shown, and nothing for every kind', () => {
		expect(bulkSearchBody('all')).toBeUndefined();
		expect(bulkSearchBody('all', 4)).toEqual({ library_folder_id: 4 });
		expect(bulkSearchBody('movie', 4)).toEqual({ kind: 'movie', library_folder_id: 4 });
		expect(bulkSearchBody('movie', 0)).toEqual({ kind: 'movie' });
		expect(['movie', 'show', 'artist'].map((k) => bulkSearchBody(k as 'movie'))).toEqual([{ kind: 'movie' }, { kind: 'show' }, { kind: 'artist' }]);
	});
});

describe('filter counts', () => {
	const ts = [
		show(1, 'Missing kept', { missing: 2 }, { keep_up_to_date: true }),
		show(2, 'Missing not kept', { missing: 1 }, { keep_up_to_date: false }),
		show(3, 'Have it', { in_library: 10 }, { keep_up_to_date: true }),
		movie(4, 'Series film', { slots: [{ id: 1, version: 'Main', version_id: 1, state: 'in_library', state_label: '' }] as TitleView['slots'] })
	];
	const ctx: FilterContext = { askers: (t) => (t.id === 1 ? [5] : t.id === 3 ? [5, 6] : []), me: 6, seriesOf: (t) => (t.id === 4 ? 40 : undefined) };
	it('counts every choice', () => {
		const c = filterCounts(ts, noFilter, ctx);
		expect(c.status).toEqual({ all: 4, missing: 2, gaps: 0, file_missing: 0, not_out_yet: 0, better: 0, have: 2 });
		expect(c.kept).toEqual({ any: 4, on: 3, off: 1, later: 1 });
		expect(Object.fromEntries(c.askers)).toEqual({ 5: 2, 6: 1 });
		expect(Object.fromEntries(c.series)).toEqual({ 40: 1 });
	});
	it('counts the other groups only among titles of the picked status', () => {
		const c = filterCounts(ts, { ...noFilter, status: 'missing' }, ctx);
		expect(c.kept).toEqual({ any: 2, on: 1, off: 1, later: 1 });
		expect(Object.fromEntries(c.askers)).toEqual({ 5: 1 });
		expect(Object.fromEntries(c.series)).toEqual({});
		expect(c.status).toEqual({ all: 4, missing: 2, gaps: 0, file_missing: 0, not_out_yet: 0, better: 0, have: 2 });
	});
	it('counts each group under the other choices already made', () => {
		const f = { ...noFilter, kept: 'on' as const };
		const c = filterCounts(ts, f, ctx);
		expect(c.status.missing).toBe(1);
		expect(c.kept).toEqual({ any: 4, on: 3, off: 1, later: 1 });
		expect(ts.filter((t) => passes(t, { ...f, asker: 'me' }, ctx)).map((t) => t.id)).toEqual([3]);
		expect(ts.filter((t) => passes(t, { ...noFilter, series: 40 }, ctx)).map((t) => t.id)).toEqual([4]);
	});
	it('filters movies by codec and titles by missing subtitles', () => {
		const copy = (codec: string) => ({ file_id: 1, version_id: 1, codec, container: 'matroska', audio_languages: ['en'], protected: false });
		const films = [movie(10, 'HEVC film', { copy: copy('hevc') }), movie(11, 'H.264 film', { copy: copy('h264') }), movie(12, 'No file', {})];
		const sub: FilterContext = { ...ctx, subsMissing: (t) => t.id === 11 };
		expect(films.filter((t) => passes(t, { ...noFilter, codec: 'hevc' }, sub)).map((t) => t.id)).toEqual([10]);
		expect(films.filter((t) => passes(t, { ...noFilter, subs: true }, sub)).map((t) => t.id)).toEqual([11]);
		const c = filterCounts(films, { ...noFilter, subs: true }, sub);
		expect(Object.fromEntries(c.codecs)).toEqual({ h264: 1 });
		expect(c.subs).toBe(1);
	});
	it('filters to My Stuff, and ignores the filter until the follows are known', () => {
		const films = [movie(20, 'A'), movie(21, 'B')];
		const known: FilterContext = { ...ctx, mine: (t) => t.id === 20 };
		expect(films.filter((t) => passes(t, { ...noFilter, mine: true }, known)).map((t) => t.id)).toEqual([20]);
		expect(filterCounts(films, noFilter, known).mine).toBe(1);
		expect(films.filter((t) => passes(t, { ...noFilter, mine: true }, ctx)).length).toBe(2);
		expect(activeCount({ ...noFilter, mine: true })).toBe(1);
		expect(sameFilter({ ...noFilter, mine: true }, noFilter)).toBe(false);
	});
	it('filters titles anybody watched, and ignores the filter until that list is known', () => {
		const films = [movie(20, 'Seen'), movie(21, 'Unseen')];
		const any: FilterContext = { ...ctx, watchedAnyone: (t) => t.id === 20 };
		expect(films.filter((t) => passes(t, { ...noFilter, watched: true }, any)).map((t) => t.id)).toEqual([20]);
		expect(filterCounts(films, noFilter, any).watched).toBe(1);
		expect(films.filter((t) => passes(t, { ...noFilter, watched: true }, ctx)).length).toBe(2);
		expect(activeCount({ ...noFilter, watched: true })).toBe(1);
	});
	it('filters titles with more than one copy: extra copies found, or files in two Versions', () => {
		const slot = (version_id: number, state = 'present') => ({ id: version_id, version_id, state: 'in_library', file: { ID: version_id, State: state } }) as unknown as TitleView['slots'][number];
		const films = [
			movie(30, 'Extra copy', { extra_copies: 2 }),
			movie(31, 'Two Versions', { slots: [slot(1), slot(2)] }),
			movie(32, 'One copy', { slots: [slot(1)] }),
			movie(33, 'Second gone', { slots: [slot(1), slot(2, 'missing')] })
		];
		expect(films.filter((t) => passes(t, { ...noFilter, copies: true }, ctx)).map((t) => t.id)).toEqual([30, 31]);
		expect(filterCounts(films, noFilter, ctx).copies).toBe(2);
		// A show's grid row carries how many Versions have a present file (its slots are not sent).
		const shows = [movie(34, 'Show in HD and 4K', { kind: 'show', slots: [], file_versions: 2 }), movie(35, 'Show in one', { kind: 'show', slots: [], file_versions: 1 }), movie(36, 'Show with extra', { kind: 'show', slots: [], file_versions: 1, extra_copies: 1 })];
		expect(shows.filter((t) => passes(t, { ...noFilter, copies: true }, ctx)).map((t) => t.id)).toEqual([34, 36]);
		expect(activeCount({ ...noFilter, copies: true })).toBe(1);
		expect(sameFilter({ ...noFilter, copies: true }, noFilter)).toBe(false);
		expect(readFilter(new URLSearchParams('kind=movie&copies=1')).copies).toBe(true);
		expect(readFilter(new URLSearchParams('kind=artist&copies=1')).copies).toBe(false);
	});
});

describe('Library folder filters', () => {
	const ctx: FilterContext = { askers: () => [], seriesOf: () => undefined };
	const versions = (...folders: number[]) => folders.map((id, i) => ({ id: i + 1, library_folder_id: id })) as TitleView['versions'];
	const titles = [movie(1, 'Two folders', { versions: versions(10, 20, 20) }), movie(2, 'Second folder', { versions: versions(20) }), movie(3, 'Unassigned'), show(4, 'Show', {}, { versions: versions(30) })];
	it('matches any assigned Version, even without files, once per title', () => {
		expect(titles.filter((t) => passes(t, { ...noFilter, folder: 10 }, ctx)).map((t) => t.id)).toEqual([1]);
		expect(titles.filter((t) => passes(t, { ...noFilter, folder: 20 }, ctx)).map((t) => t.id)).toEqual([1, 2]);
		expect(titles.filter((t) => passes(t, { ...noFilter, folder: 30 }, ctx)).map((t) => t.id)).toEqual([4]);
		expect(titles.filter((t) => passes(t, noFilter, ctx))).toHaveLength(4);
	});
	it('counts distinct titles per folder under the other filters', () => {
		const f = { ...noFilter, folder: 10 };
		expect(Object.fromEntries(filterCounts(titles, f, ctx).folders)).toEqual({ 10: 1, 20: 2, 30: 1 });
		// The Search all missing count follows the folder, as the search does.
		expect(statusCount(titles, 'all', 'all', ctx, 20)).toBe(2);
		expect(statusCount(titles, 'movie', 'all', ctx, 30)).toBe(0);
		expect(Object.fromEntries(filterCounts(titles, { ...f, subs: true }, { ...ctx, subsMissing: (t) => t.id === 2 }).folders)).toEqual({ 20: 1 });
		expect(activeCount(f)).toBe(1);
		expect(filterCounts(titles, f, ctx).kept.any).toBe(1);
	});
	it('drops a folder of another shelf and keeps a removed one', () => {
		const fs = [{ id: 1, kind: 'movie' }, { id: 2, kind: 'show' }, { id: 3, kind: 'music' }];
		expect([folderFor(1, 'movie', fs, true), folderFor(1, 'show', fs, true), folderFor(1, 'all', fs, true), folderFor(3, 'artist', fs, true), folderFor(2, 'artist', fs, true)]).toEqual([1, 0, 1, 3, 0]);
		expect(folderFor(99, 'show', fs, true)).toBe(99);
		expect(folderFor(1, 'movie', fs, false)).toBe(0);
	});
	it('reads movie status from the Versions in the chosen folder', () => {
		// Movies in /movies, a 4K Version in /movies-4k still missing.
		const slot = (id: number, version_id: number, state: string) => ({ id, version_id, state }) as TitleView['slots'][number];
		const both = movie(9, 'Both', { versions: [{ id: 91, library_folder_id: 10 }, { id: 92, library_folder_id: 20 }] as TitleView['versions'], slots: [slot(1, 91, 'in_library'), slot(2, 92, 'wanted')] });
		expect(passes(both, { ...noFilter, status: 'missing' }, ctx)).toBe(true);
		expect(passes(both, { ...noFilter, status: 'missing', folder: 10 }, ctx)).toBe(false);
		expect(passes(both, { ...noFilter, status: 'have', folder: 10 }, ctx)).toBe(true);
		expect(passes(both, { ...noFilter, status: 'missing', folder: 20 }, ctx)).toBe(true);
		expect(statusCount([both], 'movie', 'missing', ctx, 10)).toBe(0);
		expect(statusCount([both], 'movie', 'missing', ctx, 20)).toBe(1);
		const c = filterCounts([both], { ...noFilter, status: 'missing' }, ctx);
		expect(Object.fromEntries(c.folders)).toEqual({ 20: 1 });
		expect(filterCounts([both], { ...noFilter, folder: 10 }, ctx).status.missing).toBe(0);
	});
	it('reads valid folder IDs from URLs and keeps them in saved filters', () => {
		for (const kind of ['', 'movie', 'show', 'artist']) expect(readFilter(new URLSearchParams(`kind=${kind}&folder=20`)).folder).toBe(20);
		for (const id of ['', '0', '-1', 'text', '1.5', '1e2', '0x10', '9007199254740992']) expect(readFilter(new URLSearchParams(`folder=${id}`)).folder).toBe(0);
		const store = memory();
		saveSaved(3, 'movie', [{ name: 'Anime movies', filter: { ...noFilter, folder: 20 } }], store);
		expect(loadSaved(3, 'movie', store)[0].filter.folder).toBe(20);
		store.setItem('holyarrs.library-filters.3.movie', JSON.stringify([{ name: 'Old', filter: { status: 'all' } }]));
		expect(loadSaved(3, 'movie', store)[0].filter.folder).toBe(0);
		for (const folder of ['20', null, -1, 1.5]) {
			store.setItem('holyarrs.library-filters.3.movie', JSON.stringify([{ name: 'Bad folder', filter: { folder } }]));
			expect(loadSaved(3, 'movie', store)[0].filter.folder).toBe(0);
		}
	});
});

describe('resolution filters', () => {
	const ctx: FilterContext = { askers: () => [], seriesOf: () => undefined };
	const file = (resolution: number, state = 'present'): TitleView['slots'][number] => ({
		id: 1, version: 'Main', version_id: 1, state: 'in_library', state_label: 'In library',
		file: { RelativePath: 'movie.mkv', Size: 1, AddedAt: '', Quality: { resolution }, State: state }
	});
	it('matches a movie with a present copy at the selected resolution', () => {
		const films = [
			movie(1, 'HD', { slots: [file(1080)] }),
			movie(2, 'HD and 4K', { slots: [file(1080), file(2160)] }),
			movie(3, '4K', { slots: [file(2160)] }),
			movie(4, 'Missing 4K file', { slots: [file(2160, 'missing')] }),
			movie(5, 'No file')
		];
		expect(films.filter((t) => passes(t, { ...noFilter, resolution: 2160 }, ctx)).map((t) => t.id)).toEqual([2, 3]);
	});
	it('counts each movie once per resolution under the other selected filters', () => {
		const films = [
			movie(1, 'Two HD copies', { slots: [file(1080), file(1080), file(720)] }),
			movie(2, 'Not kept 4K', { slots: [file(2160)], keep_up_to_date: false }),
			movie(3, 'HD', { slots: [file(1080)] }),
			movie(4, 'Missing 4K', { slots: [file(2160, 'missing')] }),
			movie(5, 'Unknown', { slots: [file(0)] })
		];
		const counts = filterCounts(films, { ...noFilter, kept: 'on', resolution: 1080 }, ctx);
		expect(Object.fromEntries(counts.resolutions)).toEqual({ 720: 1, 1080: 2 });
		expect(counts.status.all).toBe(2);
		expect(counts.kept.any).toBe(2);
		expect(activeCount({ ...noFilter, resolution: 1080 })).toBe(1);
	});
	it('For later shows titles added for later: not kept and nothing in the Library (#1527)', () => {
		const films = [
			movie(1, 'Added for later', { keep_up_to_date: false }),
			movie(2, 'Not kept but owned', { slots: [file(1080)], keep_up_to_date: false }),
			movie(3, 'Kept, missing'),
			movie(4, 'Kept, owned', { slots: [file(1080)] })
		];
		expect(films.filter((t) => passes(t, { ...noFilter, kept: 'later' }, ctx)).map((t) => t.id)).toEqual([1]);
		expect(filterCounts(films, noFilter, ctx).kept).toEqual({ any: 4, on: 2, off: 2, later: 1 });
		expect(readFilter(new URLSearchParams('kind=movie&kept=later')).kept).toBe('later');
	});
	it('reads movie resolutions from the address and ignores invalid or unrelated values', () => {
		expect(readFilter(new URLSearchParams('kind=movie&resolution=2160')).resolution).toBe(2160);
		expect(readFilter(new URLSearchParams('kind=show&resolution=720')).resolution).toBe(720);
		for (const query of ['kind=movie', 'kind=all&resolution=1080', 'kind=artist&resolution=1080', 'resolution=1080', 'kind=movie&resolution=-1', 'kind=movie&resolution=1080p', 'kind=movie&resolution=1.5']) {
			expect(readFilter(new URLSearchParams(query)).resolution, query).toBe(0);
		}
	});
	it('matches and counts a show once per resolution its episodes are at', () => {
		const shows = [show(1, 'HD and SD', {}, { resolutions: [720, 1080] }), show(2, 'UHD', {}, { resolutions: [2160] }), show(3, 'No files', {}), show(4, 'Odd', {}, { resolutions: [0, -1, 1.5] as number[] })];
		expect(shows.filter((t) => passes(t, { ...noFilter, resolution: 1080 }, ctx)).map((t) => t.id)).toEqual([1]);
		expect(Object.fromEntries(filterCounts(shows, noFilter, ctx).resolutions)).toEqual({ 720: 1, 1080: 1, 2160: 1 });
		// Movies never read resolutions, shows never read slots.
		expect(passes(movie(5, 'Field only', { resolutions: [1080] }), { ...noFilter, resolution: 1080 }, ctx)).toBe(false);
	});
	it('marks a saved filter on only when every choice matches, Watched by anyone included', () => {
		expect(sameFilter({ ...noFilter, resolution: 1080 }, { ...noFilter, resolution: 1080 })).toBe(true);
		expect(sameFilter({ ...noFilter, resolution: 1080 }, { ...noFilter, resolution: 2160 })).toBe(false);
		expect(sameFilter({ ...noFilter, watched: true }, noFilter)).toBe(false);
		expect(sameFilter({ ...noFilter, folder: 2 }, noFilter)).toBe(false);
		expect(sameFilter({ status: 'all', kept: 'any', asker: 'anyone', series: 0 } as FilterState, noFilter)).toBe(true);
	});
	it('saves and restores a resolution while older saved filters keep their defaults', () => {
		const store = memory();
		saveSaved(3, 'movie', [{ name: 'HD', filter: { ...noFilter, resolution: 1080 } }], store);
		expect(loadSaved(3, 'movie', store)[0].filter.resolution).toBe(1080);
		store.setItem('holyarrs.library-filters.3.movie', JSON.stringify([{ name: 'Old', filter: { status: 'have' } }]));
		expect(loadSaved(3, 'movie', store)[0].filter.resolution).toBe(0);
	});
});

describe('saved filters', () => {
	it('round-trip per member and library, filling choices added later', () => {
		const store = memory();
		saveSaved(3, 'show', [{ name: 'Missing, kept', filter: { ...noFilter, status: 'missing', kept: 'on' } }], store);
		expect(loadSaved(3, 'show', store)).toEqual([{ name: 'Missing, kept', filter: { status: 'missing', kept: 'on', asker: 'anyone', series: 0, folder: 0, codec: '', resolution: 0, subs: false, watched: false, copies: false, length: false } }]);
		expect(loadSaved(3, 'movie', store)).toEqual([]);
		store.setItem('holyarrs.library-filters.3.movie', JSON.stringify([{ name: 'Old', filter: { status: 'have' } }, { bad: 1 }]));
		expect(loadSaved(3, 'movie', store)).toEqual([{ name: 'Old', filter: { ...noFilter, status: 'have' } }]);
	});
});

describe('tableMinWidth', () => {
	it('adds column floors, gaps and padding', () => {
		expect(tableMinWidth(['420px', '28px', 'minmax(180px, 1fr)', '200px'])).toBe(420 + 28 + 180 + 200 + 48 + 20);
	});
	it('ignores widths with no px floor', () => {
		expect(tableMinWidth(['1fr'], 16, 0)).toBe(0);
	});
});

describe('chosenColumns', () => {
	it('shows the score right after the status while sorting by score, without saving it', () => {
		const cols = columnsFor('movie');
		const before = JSON.stringify(cols);
		const ids = chosenColumns(cols, 'score').map((c) => c.id);
		expect(ids.slice(0, 2)).toEqual(['status', 'score']);
		expect(ids.filter((id) => id === 'score')).toHaveLength(1);
		expect(JSON.stringify(cols)).toBe(before);
		const store = memory();
		saveColumns(1, 'movie', cols, store);
		expect(loadColumns(1, 'movie', store).find((c) => c.id === 'score')?.on).toBe(false);
	});
	it('moves a score column that is on to the front, and leads with it when status is off', () => {
		const on = columnsFor('movie').map((c) => (c.id === 'score' ? { ...c, on: true } : c));
		expect(chosenColumns(on, 'score').map((c) => c.id).slice(0, 2)).toEqual(['status', 'score']);
		const noStatus = on.filter((c) => c.id !== 'status');
		expect(chosenColumns(noStatus, 'score')[0].id).toBe('score');
	});
	it('shows the picked release date as its own column while sorting by it, for movies only', () => {
		for (const key of ['cinema', 'digital', 'physical'] as const) {
			const ids = chosenColumns(columnsFor('movie'), key).map((c) => c.id);
			expect(ids.slice(0, 2)).toEqual(['status', key]);
			expect(ids.filter((id) => id === key)).toHaveLength(1);
			expect(chosenColumns(columnsFor('show'), key)).toEqual(columnsFor('show').filter((c) => c.on));
		}
		expect(columnSort.physical).toBe('physical');
	});
	it('is only the columns that are on for any other sort, and for music', () => {
		const cols = columnsFor('movie');
		expect(chosenColumns(cols, 'name')).toEqual(cols.filter((c) => c.on));
		expect(chosenColumns(columnsFor('artist'), 'score')).toEqual(columnsFor('artist').filter((c) => c.on));
	});
});

describe('labels', () => {
	it('every sort and column has English words', () => {
		for (const [k, label] of Object.entries(sortLabels)) expect(label, k).not.toBe(`mediafiles.sort.${k}`);
		for (const kind of ['movie', 'show', 'artist'] as const) for (const c of columnsFor(kind)) expect(c.label, c.id).not.toBe(`mediafiles.col.${c.id}`);
		expect(sortLabels.score).toBe('Score');
	});
});

describe('sortLabel', () => {
	it('sorts movies by one release date, undated ones last either way', () => {
		const ts = [movie(1, 'a', { digital_date: '2026-05-01', cinema_date: '2026-01-01' }), movie(2, 'b', { cinema_date: '2026-03-01' }), movie(3, 'c', { digital_date: '2026-02-01', physical_date: '2026-09-01' })];
		expect(sortTitles(ts, 'digital', 'asc').map((t) => t.id)).toEqual([3, 1, 2]);
		expect(sortTitles(ts, 'digital', 'desc').map((t) => t.id)).toEqual([1, 3, 2]);
		expect(sortTitles(ts, 'cinema', 'desc').map((t) => t.id)).toEqual([2, 1, 3]);
		expect(sortTitles(ts, 'physical', 'asc').map((t) => t.id)).toEqual([3, 1, 2]);
		expect(sortsFor('movie')).toEqual(expect.arrayContaining(['cinema', 'digital', 'physical']));
		expect(sortsFor('show')).not.toContain('digital');
	});
	it('names the Music next sort a release', () => {
		expect(sortLabel('next', 'artist')).toBe('Next release');
		expect(sortLabel('next', 'show')).toBe('Next episode');
		expect(sortLabel('release', 'movie')).toBe('Out');
	});
});

describe('rowTitleFloor', () => {
	it('narrows the title only when that brings the status in', () => {
		expect(rowTitleFloor(() => true)).toBe(190);
		expect(rowTitleFloor((w) => w <= 110)).toBe(110);
		expect(rowTitleFloor(() => false)).toBe(190);
	});
});

describe('fitColumns (#483)', () => {
	const w = () => 100;
	const cols = columnsFor('movie');
	it('keeps the order and shows every chosen column that fits', () => {
		const r = fitColumns(cols.slice(0, 4), 1000, w);
		expect(r.shown.map((c) => c.id)).toEqual(cols.slice(0, 4).map((c) => c.id));
		expect(r.cut).toEqual([]);
	});
	it('cuts from the end, never from the middle, and says what was cut', () => {
		const r = fitColumns(cols.slice(0, 5), 340, w);
		expect(r.shown.map((c) => c.id)).toEqual(cols.slice(0, 3).map((c) => c.id));
		expect(r.cut.map((c) => c.id)).toEqual(cols.slice(3, 5).map((c) => c.id));
	});
	it('always shows the first column, even with no room', () => {
		expect(fitColumns(cols.slice(0, 3), 0, w).shown).toHaveLength(1);
		expect(fitColumns([], 500, w)).toEqual({ shown: [], cut: [] });
		// The column the list is sorted by is never the one cut.
		const five = cols.slice(0, 5);
		const kept = fitColumns(five, 340, w, 12, five[4].id);
		expect(kept.shown.at(-1)?.id).toBe(five[4].id);
		expect(kept.shown.length + kept.cut.length).toBe(5);
		expect(fitColumns(five, 120, w, 12, five[4].id).shown.map((c) => c.id)).toEqual([five[4].id]);
	});
	it('status is an ordinary column: it can be hidden or placed anywhere', () => {
		const noStatus = columnsFor('show').filter((c) => c.id !== 'status');
		expect(fitColumns(noStatus, 2000, w).shown.some((c) => c.id === 'status')).toBe(false);
		const last = [...noStatus.slice(0, 3), columnsFor('show')[0]];
		expect(fitColumns(last, 2000, w).shown.at(-1)?.id).toBe('status');
	});
	it('every column of every part can be chosen and shown at a wide width', () => {
		for (const k of ['movie', 'show', 'artist'] as const) {
			const all = columnsFor(k).map((c) => ({ ...c, on: true }));
			expect(fitColumns(chosenColumns(all, 'name'), 99999, w).shown).toHaveLength(all.length);
		}
	});
});

describe('playsFarOff', () => {
	const movie = (off: string | undefined, kind = 'movie') => ({ kind, slots: [{ length_off: off }] }) as unknown as TitleView;
	it('follows the mark the server sets', () => {
		expect(playsFarOff(movie('it plays 86 min but the title runs 39 min; check it is the right one'))).toBe(true);
		expect(playsFarOff(movie(undefined))).toBe(false);
		expect(playsFarOff(movie(''))).toBe(false);
		expect(playsFarOff(movie('x', 'show'))).toBe(false);
		expect(playsFarOff({ kind: 'movie' } as unknown as TitleView)).toBe(false);
	});
});

describe('length filter', () => {
	const t = (id: number, off: boolean) =>
		({ id, kind: 'movie', keep_up_to_date: true, versions: [], slots: [{ state: 'in_library', length_off: off ? 'it plays 40 min' : undefined, file: { State: 'present' } }] }) as unknown as TitleView;
	it('picks and counts only the movies that do not match', () => {
		const ctx = { askers: () => [], seriesOf: () => undefined };
		const list = [t(1, false), t(2, true)];
		expect(list.filter((x) => passes(x, { ...noFilter, length: true }, ctx)).map((x) => x.id)).toEqual([2]);
		expect(filterCounts(list, noFilter, ctx).length).toBe(1);
		expect(activeCount({ ...noFilter, length: true })).toBe(1);
		expect(readFilter(new URLSearchParams('kind=movie&length=off')).length).toBe(true);
		expect(readFilter(new URLSearchParams('kind=show&length=off')).length).toBe(false);
	});
});
