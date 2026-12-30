// Library table: column layout, sorting, filtering and saved views.
import type { ShowInfo, TitleView } from '../core/types.ts';
import { filters, filterStatuses, matches, ofKind, type Filter, type Kind } from './library.ts';
import { airedEpisodes, allEpisodes, keepLook, libraryState } from './library-state.ts';
import { shownScore } from '../core/rating.ts';
import { t as tr } from '../core/i18n/i18n.svelte.ts';

export type LibKind = 'movie' | 'show' | 'artist';

export type ColumnId =
	| 'status' | 'network' | 'rules' | 'next' | 'last' | 'seasons' | 'episodes' | 'added' | 'year' | 'size' | 'genres' | 'rating' | 'score' | 'path'
	| 'release' | 'cinema' | 'digital' | 'physical' | 'runtime' | 'series' | 'albums' | 'tracks' | 'latest' | 'requested' | 'quality' | 'showstate' | 'activity' | 'codec' | 'audio';

export interface Column {
	id: ColumnId;
	label: string;
	// CSS grid track size.
	width: string;
	// Right-aligned values.
	numeric?: boolean;
	on: boolean;
}

export type ColumnLayout = { id: ColumnId; on: boolean }[];

export type SortKey = 'status' | 'name' | 'year' | 'added' | 'size' | 'next' | 'last' | 'progress' | 'release' | 'cinema' | 'digital' | 'physical' | 'runtime' | 'network' | 'rules' | 'score';
export type SortDir = 'asc' | 'desc';

// later: added for later (#1527), not kept up to date and nothing in the Library yet.
export type Kept = 'any' | 'on' | 'off' | 'later';

/** A title added for later: not kept up to date and no file yet, so nothing downloads until someone chooses Download now. */
export const forLater = (t: TitleView) => !t.keep_up_to_date && !filterStatuses(t).have;

export interface FilterState {
	status: Filter;
	kept: Kept;
	// "anyone", "me" or a member id.
	asker: string;
	// Collection id, 0 for any.
	series: number;
	// Library folder assigned to any Version, 0 for any.
	folder: number;
	// Codec name, empty for any.
	codec: string;
	// Resolution of a present movie copy, 0 for any.
	resolution: number;
	// Only titles that still miss subtitles.
	subs: boolean;
	// Only titles anybody watched on a media server (owner and admins); ignored until that list is known.
	watched: boolean;
	// My Stuff: what the person follows or watched.
	mine?: boolean;
	// Only titles with more than one copy: extra copies found on disk, or files in several Versions.
	copies: boolean;
	// Only movies with a file whose play length is far from the movie's run time (see playsFarOff).
	length: boolean;
}

export interface FilterContext {
	askers: (t: TitleView) => number[];
	me?: number;
	seriesOf: (t: TitleView) => number | undefined;
	// Set only when the subtitles part is on.
	subsMissing?: (t: TitleView) => boolean;
	// Set only for the owner and admins while watch history is on.
	watchedAnyone?: (t: TitleView) => boolean;
	// Ignored until the person's follows are known.
	mine?: (t: TitleView) => boolean;
}

export interface FilterCounts {
	status: Record<Filter, number>;
	kept: Record<Kept, number>;
	askers: Map<number, number>;
	series: Map<number, number>;
	folders: Map<number, number>;
	codecs: Map<string, number>;
	resolutions: Map<number, number>;
	subs: number;
	watched: number;
	mine: number;
	copies: number;
	length: number;
}

export interface SavedFilter {
	name: string;
	filter: FilterState;
	// The sort saved with the filter; older saves have none and leave the sort as it is.
	sort?: { key: SortKey; dir: SortDir };
}

// Each label reads its words when used, so it follows the language.
export const sortLabels = {} as Record<SortKey, string>;
for (const k of ['status', 'name', 'year', 'added', 'size', 'next', 'last', 'progress', 'release', 'cinema', 'digital', 'physical', 'runtime', 'network', 'rules', 'score'] as SortKey[]) {
	Object.defineProperty(sortLabels, k, { get: () => tr(`mediafiles.sort.${k}`), enumerable: true });
}

// Which sort a column header click uses; columns missing here are not sortable.
export const columnSort: Partial<Record<ColumnId, SortKey>> = {
	status: 'status',
	year: 'year', added: 'added', size: 'size', next: 'next', last: 'last', episodes: 'progress', tracks: 'progress',
	release: 'release', cinema: 'cinema', digital: 'digital', physical: 'physical', runtime: 'runtime', network: 'network', rules: 'rules', latest: 'next', score: 'score'
};

// Sorts whose own column joins the view right after the status while they are picked.
const sortShowsColumn: SortKey[] = ['score', 'cinema', 'digital', 'physical'];

export const noFilter: FilterState = { status: 'all', kept: 'any', asker: 'anyone', series: 0, folder: 0, codec: '', resolution: 0, subs: false, watched: false, copies: false, length: false };

// The label is the column's words in the current language at the time the columns are built.
const col = (id: ColumnId, width: string, on: boolean, numeric = false): Column => ({ id, label: tr(`mediafiles.col.${id}`), width, on, numeric });

const time = (s?: string) => (s ? Date.parse(s) || 0 : 0);

export function columnsFor(kind: LibKind): Column[] {
	if (kind === 'show')
		return [
			col('status', '170px', true),
			col('rules', '120px', true),
			col('episodes', '150px', true),
			col('next', '118px', true, true),
			col('size', '84px', true, true),
			col('added', '104px', true, true),
			col('network', '120px', false),
			col('seasons', '76px', false, true),
			col('last', '110px', false, true),
			col('year', '64px', false, true),
			col('genres', '160px', false),
			col('rating', '88px', false),
			col('score', '84px', false, true),
			col('requested', '130px', false),
			col('quality', '130px', false),
			col('showstate', '100px', false),
			col('activity', '110px', false, true),
			col('path', 'minmax(160px, 1fr)', false)
		];
	if (kind === 'artist')
		return [
			col('status', '170px', true),
			col('rules', '120px', true),
			col('tracks', '150px', true),
			col('latest', '118px', true, true),
			col('size', '84px', true, true),
			col('added', '104px', true, true),
			col('albums', '84px', false, true),
			col('requested', '130px', false),
			col('activity', '110px', false, true),
			col('path', 'minmax(160px, 1fr)', false)
		];
	return [
		col('status', '170px', true),
		col('rules', '120px', true),
		col('release', '176px', true),
		col('size', '84px', true, true),
		col('added', '104px', true, true),
		col('year', '64px', true, true),
		col('runtime', '84px', false, true),
		col('cinema', '118px', false, true),
		col('digital', '118px', false, true),
		col('physical', '118px', false, true),
		col('rating', '88px', false),
		col('score', '84px', false, true),
		col('series', '160px', false),
		col('genres', '160px', false),
		col('requested', '130px', false),
		col('quality', '130px', false),
		col('codec', '84px', false),
		col('audio', '150px', false),
		col('activity', '110px', false, true),
		col('path', 'minmax(160px, 1fr)', false)
	];
}

// The columns that are on; while sorting by score or a release date its column shows right after the status, for this view only.
export function chosenColumns(cols: Column[], key: SortKey): Column[] {
	const joins = sortShowsColumn.includes(key) ? cols.find((c) => c.id === key) : undefined;
	const on = cols.filter((c) => c.on && c !== joins);
	if (joins) on.splice(on[0]?.id === 'status' ? 1 : 0, 0, { ...joins, on: true });
	return on;
}

/** One fit rule for every view: chosen columns keep the person's order and show while they fit; the rest are cut at this width, from the end. The first column always shows, and so does `keep` (the one the list is sorted by). */
export function fitColumns(cols: Column[], room: number, widthOf: (c: Column) => number, gap = 12, keep?: string): { shown: Column[]; cut: Column[] } {
	const kept = cols.find((c) => c.id === keep);
	if (kept) {
		const all = fitColumns(cols, room, widthOf, gap);
		if (all.shown.includes(kept)) return all;
		const left = room - widthOf(kept) - gap;
		const others = cols.filter((c) => c !== kept);
		// With no room for both, the sorted column shows alone.
		const rest = others.length && left >= widthOf(others[0]) + gap ? fitColumns(others, left, widthOf, gap).shown : [];
		return { shown: cols.filter((c) => c === kept || rest.includes(c)), cut: cols.filter((c) => c !== kept && !rest.includes(c)) };
	}
	let i = 0;
	for (; i < cols.length; i++) {
		const w = widthOf(cols[i]) + gap;
		if (i > 0 && room < w) break;
		room -= w;
	}
	return { shown: cols.slice(0, i), cut: cols.slice(i) };
}

/** Rows: the title keeps 190px, or 110px where that is what brings the status in next to the sorted column (a tablet held upright). */
export const rowTitleFloor = (statusFits: (title: number) => boolean): number => (!statusFits(190) && statusFits(110) ? 110 : 190);

export function columnsKey(member: number | undefined, kind: LibKind): string {
	return `holyarrs.library-columns.${member ?? 'me'}.${kind}`;
}

// Applies a saved order and on/off state to the current columns; unknown ids are dropped and new columns slot in at their default place.
export function applyLayout(kind: LibKind, saved: ColumnLayout | null | undefined): Column[] {
	const base = columnsFor(kind);
	if (!Array.isArray(saved)) return base;
	const byId = new Map(base.map((c) => [c.id, c]));
	const out: Column[] = [];
	for (const s of saved) {
		const c = s && byId.get(s.id);
		if (!c) continue;
		out.push({ ...c, on: !!s.on });
		byId.delete(s.id);
	}
	base.forEach((c, i) => {
		if (byId.has(c.id)) out.splice(Math.min(i, out.length), 0, c);
	});
	return out;
}

export function loadColumns(member: number | undefined, kind: LibKind, store: Pick<Storage, 'getItem'> | undefined = globalThis.localStorage): Column[] {
	try {
		return applyLayout(kind, JSON.parse(store?.getItem(columnsKey(member, kind)) ?? 'null'));
	} catch {
		return columnsFor(kind);
	}
}

export function saveColumns(member: number | undefined, kind: LibKind, cols: Column[], store: Pick<Storage, 'setItem'> | undefined = globalThis.localStorage) {
	try {
		store?.setItem(columnsKey(member, kind), JSON.stringify(cols.map((c) => ({ id: c.id, on: c.on }))));
	} catch {
		// Storage can be blocked or full; the layout just will not be remembered.
	}
}

export function moveColumn(cols: Column[], from: number, to: number): Column[] {
	if (from === to || from < 0 || from >= cols.length) return cols;
	const next = [...cols];
	const [c] = next.splice(from, 1);
	next.splice(Math.max(0, Math.min(next.length, to)), 0, c);
	return next;
}

// The artist "next" sort is about releases, not episodes.
export function sortLabel(k: SortKey, kind: LibKind | 'all'): string {
	return k === 'next' && kind === 'artist' ? tr('mediafiles.sort.nextRelease') : sortLabels[k];
}

export function sortsFor(kind: LibKind | 'all'): SortKey[] {
	if (kind === 'show') return ['status', 'name', 'next', 'last', 'progress', 'added', 'year', 'score', 'size', 'network', 'rules'];
	if (kind === 'artist') return ['status', 'name', 'progress', 'added', 'size', 'next'];
	if (kind === 'movie') return ['status', 'name', 'year', 'score', 'release', 'cinema', 'digital', 'physical', 'added', 'size', 'runtime', 'rules'];
	return ['name', 'year', 'score', 'added', 'size'];
}

// Drops a leading article so "The Wire" sorts under W.
export function sortName(name: string): string {
	return name.trim().replace(/^(the|a|an)\s+/i, '').toLocaleLowerCase();
}

// A show's aired episodes, one rule for every count: specials only when kept up to date (as the episodes in the Library count them), and an episode whose air time has not passed is not aired yet.
export { airedEpisodes };

// a show is kept when anything in it is ticked (keepLook), whatever its switch says.
const isKept = (t: TitleView) => (t.kind === 'show' ? keepLook(t) !== 'off' : t.keep_up_to_date);

// Episodes and tracks not out yet do not count against completeness (total); a show's written count is of
// every episode (all), as its show page counts them.
export function progressOf(t: TitleView): { have: number; total: number; all?: number } {
	if (t.kind === 'show' && t.show) return { have: t.show.in_library, total: airedEpisodes(t.show), all: allEpisodes(t.show) };
	if (t.kind === 'artist' && t.artist) return { have: t.artist.in_library, total: Math.max(0, t.artist.tracks - t.artist.not_out_yet) };
	const have = t.slots.some((s) => s.state === 'in_library' || s.state === 'better_wanted') ? 1 : 0;
	return { have, total: 1 };
}

export function releaseDate(t: TitleView): string | undefined {
	return t.digital_date ?? t.physical_date ?? t.cinema_date;
}

// Titles with no value always sink to the bottom, whichever way the sort goes; ties fall back to name, then id.
export function sortTitles(ts: TitleView[], key: SortKey, dir: SortDir = 'asc'): TitleView[] {
	const sign = dir === 'asc' ? 1 : -1;
	return ts
		.map((t) => ({ t, v: sortValue(t, key), n: sortName(t.name) }))
		.sort((a, b) => {
			if (a.v === null && b.v !== null) return 1;
			if (b.v === null && a.v !== null) return -1;
			if (a.v !== null && b.v !== null && a.v !== b.v) return (a.v < b.v ? -1 : 1) * sign;
			return a.n < b.n ? -1 : a.n > b.n ? 1 : a.t.id - b.t.id;
		})
		.map((x) => x.t);
}

// Text sorts start A to Z; dates, sizes and counts start with the biggest or newest.
export function startDir(key: SortKey): SortDir {
	return key === 'status' || key === 'name' || key === 'next' || key === 'network' || key === 'rules' || key === 'progress' ? 'asc' : 'desc';
}

export function defaultSort(kind: LibKind | 'all'): { key: SortKey; dir: SortDir } {
	return kind === 'show' ? { key: 'next', dir: 'asc' } : kind === 'all' ? { key: 'name', dir: 'asc' } : { key: 'added', dir: 'desc' };
}

// "skip" leaves one filter out, so its own counts show what picking it would give.
// The folder choice kept for a shelf: none for people who cannot manage the Library or for a known folder of another kind; an unknown (removed) one stays so it can be cleared.
export function folderFor(folder: number, kind: Kind, folders: { id: number; kind: string }[], canManage: boolean): number {
	const k = folders.find((f) => f.id === folder)?.kind;
	return canManage && !(k && kind !== 'all' && k !== (kind === 'artist' ? 'music' : kind)) ? folder : 0;
}

// The Versions of t in a Library folder, or undefined for any folder.
function inFolder(t: TitleView, folder: number): Set<number> | undefined {
	return folder ? new Set((t.versions ?? []).filter((v) => v.library_folder_id === folder).map((v) => v.id)) : undefined;
}

export function passes(t: TitleView, f: FilterState, ctx: FilterContext, skip?: keyof FilterState): boolean {
	return (skip === 'status' || matches(t, f.status, inFolder(t, f.folder))) && passesOtherFilters(t, f, ctx, skip);
}

// Whether the title passes one filter other than the status.
function fits(key: OtherFilter, t: TitleView, f: FilterState, ctx: FilterContext): boolean {
	switch (key) {
		case 'kept':
			return f.kept === 'any' || (f.kept === 'later' ? forLater(t) : isKept(t) === (f.kept === 'on'));
		case 'asker': {
			if (f.asker === 'anyone') return true;
			const id = f.asker === 'me' ? ctx.me : Number(f.asker);
			return id !== undefined && ctx.askers(t).includes(id);
		}
		case 'series':
			return !f.series || ctx.seriesOf(t) === f.series;
		case 'folder':
			return !f.folder || !!t.versions?.some((v) => v.library_folder_id === f.folder);
		case 'codec':
			return !f.codec || t.copy?.codec === f.codec;
		case 'resolution':
			return !f.resolution || titleResolutions(t).has(f.resolution);
		case 'subs':
			return !f.subs || !!ctx.subsMissing?.(t);
		case 'watched':
			return !f.watched || !ctx.watchedAnyone || ctx.watchedAnyone(t);
		case 'mine':
			return !f.mine || !ctx.mine || ctx.mine(t);
		case 'copies':
			return !f.copies || moreThanOneCopy(t);
		case 'length':
			return !f.length || playsFarOff(t);
	}
}

const otherFilters = ['kept', 'asker', 'series', 'folder', 'codec', 'resolution', 'subs', 'watched', 'mine', 'copies', 'length'] as const;
type OtherFilter = (typeof otherFilters)[number];

function passesOtherFilters(t: TitleView, f: FilterState, ctx: FilterContext, skip?: keyof FilterState): boolean {
	return otherFilters.every((key) => key === skip || fits(key, t, f, ctx));
}

// once keeps each lookup's answer per title for one count, so none runs twice.
function once<T>(fn: (t: TitleView) => T): (t: TitleView) => T {
	const seen = new Map<TitleView, T>();
	return (t) => {
		if (!seen.has(t)) seen.set(t, fn(t));
		return seen.get(t) as T;
	};
}

// The one other filter a title fails, '' when it fails none, undefined when it fails two or more (it counts nowhere then).
function failedFilter(t: TitleView, f: FilterState, ctx: FilterContext): OtherFilter | '' | undefined {
	let failed: OtherFilter | '' = '';
	for (const key of otherFilters) {
		if (fits(key, t, f, ctx)) continue;
		if (failed) return undefined;
		failed = key;
	}
	return failed;
}

// A title has more than one copy with extra copies found on disk, or files in more than one Version.
export function moreThanOneCopy(t: TitleView): boolean {
	if ((t.extra_copies ?? 0) > 0) return true;
	const withFile = new Set((t.slots ?? []).filter((s) => s.file && s.file.State === 'present').map((s) => s.version_id));
	return withFile.size > 1 || (t.file_versions ?? 0) > 1;
}

// A movie file that plays far from the movie's runtime: the server marks it
// with the limits of the check on a download (importer.LengthOff), which
// files adopted from disk never pass.
export function playsFarOff(t: TitleView): boolean {
	return t.kind === 'movie' && (t.slots ?? []).some((s) => !!s.length_off);
}

// A movie with several copies, or a show with episodes at several resolutions, appears once in each resolution it has on disk.
function titleResolutions(t: TitleView): Set<number> {
	const out = new Set<number>();
	if (t.kind === 'show') for (const n of t.resolutions ?? []) if (Number.isSafeInteger(n) && n > 0) out.add(n);
	if (t.kind !== 'movie') return out;
	for (const s of t.slots ?? []) {
		if (!s.file || s.file.State && s.file.State !== 'present') continue;
		const n = Number(s.file.Quality?.resolution);
		if (Number.isSafeInteger(n) && n > 0) out.add(n);
	}
	return out;
}

export const resolutionLabel = (n: number): string => n === 2160 ? '4K' : n === 4320 ? '8K' : `${n}p`;

// How many titles of the kind shown have a status: what Search all missing and Search for better copies would search.
export function statusCount(ts: TitleView[], kind: Kind, status: Filter, ctx: FilterContext, folder = 0): number {
	return ts.filter((t) => ofKind(t, kind) && passes(t, { ...noFilter, status, folder }, ctx)).length;
}

// The body of POST /search/missing and /search/better: nothing searches every kind; a Library folder keeps it to that folder's Versions.
export function bulkSearchBody(kind: Kind, folder = 0): { kind?: LibKind; library_folder_id?: number } | undefined {
	const body = { ...(kind === 'all' ? {} : { kind }), ...(folder > 0 ? { library_folder_id: folder } : {}) };
	return Object.keys(body).length ? body : undefined;
}

export function filterCounts(ts: TitleView[], f: FilterState, ctx: FilterContext): FilterCounts {
	const out: FilterCounts = {
		status: { all: 0, missing: 0, gaps: 0, file_missing: 0, not_out_yet: 0, better: 0, have: 0 },
		kept: { any: 0, on: 0, off: 0, later: 0 },
		askers: new Map(),
		series: new Map(),
		folders: new Map(),
		codecs: new Map(),
		resolutions: new Map(),
		subs: 0,
		watched: 0,
		mine: 0,
		copies: 0,
		length: 0
	};
	ctx = { ...ctx, askers: once(ctx.askers), seriesOf: once(ctx.seriesOf), subsMissing: ctx.subsMissing && once(ctx.subsMissing), watchedAnyone: ctx.watchedAnyone && once(ctx.watchedAnyone), mine: ctx.mine && once(ctx.mine) };
	for (const t of ts) {
		const failed = failedFilter(t, f, ctx);
		if (failed === undefined) continue;
		// A filter's own counts leave that filter out.
		const counts = (key: OtherFilter) => !failed || failed === key;
		const status = filterStatuses(t, inFolder(t, f.folder));
		// Each folder counts the titles whose Versions there match the status.
		if (counts('folder')) for (const id of new Set((t.versions ?? []).map((v) => v.library_folder_id).filter((id) => Number.isSafeInteger(id) && id > 0))) if (matches(t, f.status, inFolder(t, id))) out.folders.set(id, (out.folders.get(id) ?? 0) + 1);
		if (!failed) for (const [key] of filters) if (status[key]) out.status[key]++;
		if (!status[f.status]) continue;
		if (counts('kept')) {
			out.kept.any++;
			out.kept[isKept(t) ? 'on' : 'off']++;
			if (forLater(t)) out.kept.later++;
		}
		if (counts('asker')) for (const id of new Set(ctx.askers(t))) out.askers.set(id, (out.askers.get(id) ?? 0) + 1);
		if (counts('series')) {
			const series = ctx.seriesOf(t);
			if (series) out.series.set(series, (out.series.get(series) ?? 0) + 1);
		}
		if (t.copy && counts('codec')) out.codecs.set(t.copy.codec, (out.codecs.get(t.copy.codec) ?? 0) + 1);
		if (counts('resolution')) for (const n of titleResolutions(t)) out.resolutions.set(n, (out.resolutions.get(n) ?? 0) + 1);
		if (counts('subs') && ctx.subsMissing?.(t)) out.subs++;
		if (counts('watched') && ctx.watchedAnyone?.(t)) out.watched++;
		if (counts('mine') && ctx.mine?.(t)) out.mine++;
		if (counts('copies') && moreThanOneCopy(t)) out.copies++;
		if (counts('length') && playsFarOff(t)) out.length++;
	}
	return out;
}

// Whether two filters pick the same titles: marks the saved filter that is on.
export const sameFilter = (a: FilterState, b: FilterState): boolean =>
	a.status === b.status && a.kept === b.kept && a.asker === b.asker && a.series === b.series && (a.folder ?? 0) === (b.folder ?? 0) && (a.codec ?? '') === (b.codec ?? '') && (a.resolution ?? 0) === (b.resolution ?? 0) && !!a.subs === !!b.subs && !!a.watched === !!b.watched && !!a.mine === !!b.mine && !!a.copies === !!b.copies && !!a.length === !!b.length;

export function activeCount(f: FilterState): number {
	return Number(f.status !== 'all') + Number(f.kept !== 'any') + Number(f.asker !== 'anyone') + Number(!!f.series) + Number(!!f.codec) + Number(!!f.resolution) + Number(!!f.subs) + Number(!!f.watched) + Number(!!f.mine) + Number(!!f.copies) + Number(!!f.length) + Number(!!f.folder);
}

export function savedKey(member: number | undefined, kind: string): string {
	return `holyarrs.library-filters.${member ?? 'me'}.${kind}`;
}

// Stored data may be old or hand-edited, so bad rows are dropped, missing filter fields get defaults and names are cut to 60.
export function loadSaved(member: number | undefined, kind: string, store: Pick<Storage, 'getItem'> | undefined = globalThis.localStorage): SavedFilter[] {
	try {
		const v = JSON.parse(store?.getItem(savedKey(member, kind)) ?? '[]');
		return Array.isArray(v) ? v.filter((s) => s && typeof s.name === 'string' && s.filter).map((s) => ({ name: s.name.slice(0, 60), filter: { ...noFilter, ...s.filter, folder: Number.isSafeInteger(s.filter.folder) && s.filter.folder > 0 ? s.filter.folder : 0 }, ...(s.sort && typeof s.sort.key === 'string' && (s.sort.dir === 'asc' || s.sort.dir === 'desc') ? { sort: { key: s.sort.key, dir: s.sort.dir } } : {}) })) : [];
	} catch {
		return [];
	}
}

// The sort last picked in each library, per member and kept in this browser, so a reload, a closed tab or a change of page opens on it (the address still wins when it names a sort).
export function sortKey(member: number | undefined, kind: string): string {
	return `holyarrs.library-sort.${member ?? 'me'}.${kind}`;
}

export function loadSort(member: number | undefined, kind: string, store: Pick<Storage, 'getItem'> | undefined = globalThis.localStorage): { key: string; dir: string } | null {
	try {
		const v = JSON.parse(store?.getItem(sortKey(member, kind)) ?? 'null');
		return v && typeof v.key === 'string' ? { key: v.key, dir: v.dir } : null;
	} catch {
		return null;
	}
}

export function saveSort(member: number | undefined, kind: string, sort: { key: string; dir: string }, store: Pick<Storage, 'setItem'> | undefined = globalThis.localStorage) {
	try {
		store?.setItem(sortKey(member, kind), JSON.stringify({ key: sort.key, dir: sort.dir }));
	} catch {
		// Storage can be blocked or full; the sort just will not be remembered.
	}
}

// Keeps at most 20 saved views.
export function saveSaved(member: number | undefined, kind: string, list: SavedFilter[], store: Pick<Storage, 'setItem'> | undefined = globalThis.localStorage) {
	try {
		store?.setItem(savedKey(member, kind), JSON.stringify(list.slice(0, 20)));
	} catch {
		// Storage can be blocked or full; the view just will not be remembered.
	}
}

// Sums the fixed pixel tracks plus gaps and padding; flexible tracks add nothing. Defaults match the row gap and padding in CSS.
export function tableMinWidth(widths: string[], gap = 16, pad = 20): number {
	const sum = widths.reduce((n, w) => n + (Number(/(\d+(?:\.\d+)?)px/.exec(w)?.[1]) || 0), 0);
	return Math.ceil(sum + gap * Math.max(0, widths.length - 1) + pad);
}

function nextDate(t: TitleView): string | undefined {
	return t.kind === 'show' ? t.show?.next_air_date : t.kind === 'artist' ? t.artist?.next_release : undefined;
}

// Null means "no value", which sortTitles keeps at the bottom.
function sortValue(t: TitleView, key: SortKey): number | string | null {
	switch (key) {
		case 'status': return libraryState(t)?.rank ?? null;
		case 'name': return sortName(t.name);
		case 'year': return t.year ?? null;
		case 'added': return time(t.added_at) || null;
		case 'size': return t.size_bytes ?? 0;
		case 'next': return time(nextDate(t)) || null;
		case 'last': return time(t.show?.last_air_date) || null;
		case 'release': return time(releaseDate(t)) || null;
		case 'cinema': return time(t.cinema_date) || null;
		case 'digital': return time(t.digital_date) || null;
		case 'physical': return time(t.physical_date) || null;
		case 'runtime': return t.runtime_minutes || null;
		case 'network': return t.show?.network?.toLocaleLowerCase() || null;
		case 'rules': return t.pick_rules_name?.toLocaleLowerCase() || null;
		case 'score': return shownScore(t.score, t.votes) ?? null;
		case 'progress': {
			const p = progressOf(t);
			return p.total ? p.have / p.total : null;
		}
	}
}
