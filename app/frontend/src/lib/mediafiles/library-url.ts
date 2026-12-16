// Reads the Library's filters from the page address; odd values fall back to the defaults.
import { copyCodecs } from './copies.ts';
import { filters, kinds, type Filter, type Kind } from './library.ts';
import { defaultSort, loadSort, sortsFor, startDir, type FilterState, type Kept, type SortDir, type SortKey } from './table.ts';
import type { View } from './library-view.ts';

export function readFilter(p: Pick<URLSearchParams, 'get'>): FilterState {
	const status = p.get('show') as Filter;
	const kept = p.get('kept') as Kept;
	const asker = p.get('requester');
	const series = Number(p.get('series'));
	const folder = Number(/^[1-9]\d*$/.test(p.get('folder') ?? '') ? p.get('folder') : 0);
	// Codecs are known for movies only; subtitles for movies and TV shows (never Music).
	const k = p.get('kind');
	const codec = p.get('codec') ?? '';
	const resolution = Number(p.get('resolution'));
	return {
		folder: Number.isSafeInteger(folder) ? folder : 0,
		codec: k === 'movie' && codec !== 'all' && (copyCodecs as readonly string[]).includes(codec) ? codec : '',
		resolution: (k === 'movie' || k === 'show') && Number.isSafeInteger(resolution) && resolution > 0 ? resolution : 0,
		subs: (k === 'movie' || k === 'show') && p.get('subs') === 'missing',
		watched: k !== 'artist' && p.get('watched') === 'anyone',
		mine: p.get('mine') === '1',
		copies: k !== 'artist' && p.get('copies') === '1',
		length: (k === null || k === 'all' || k === 'movie') && p.get('length') === 'off',
		status: filters.some(([f]) => f === status) ? status : 'all',
		kept: kept === 'on' || kept === 'off' || kept === 'later' ? kept : 'any',
		asker: asker === 'me' || (asker && /^[1-9]\d*$/.test(asker)) ? asker : 'anyone',
		series: Number.isSafeInteger(series) && series > 0 ? series : 0
	};
}

/** Reads ?kind=; anything unknown is All. */
export function readKind(v: string | null): Kind {
	return kinds.some(([k]) => k === v) ? (v as Kind) : 'all';
}

/** Reads the sort from the address; with none there, the sort person me picked last in this library is used. */
export function readLibrarySort(p: Pick<URLSearchParams, 'get'>, k: Kind, me: number | undefined): { key: SortKey; dir: SortDir } {
	const mine = p.get('sort') ? null : loadSort(me, k);
	const key = (p.get('sort') ?? mine?.key) as SortKey;
	const d = defaultSort(k === 'all' ? 'all' : k);
	const ok = sortsFor(k === 'all' ? 'all' : k).includes(key) ? key : d.key;
	const dir = p.get('sort') ? p.get('dir') : mine?.dir;
	return { key: ok, dir: dir === 'asc' || dir === 'desc' ? dir : ok === d.key ? d.dir : startDir(ok) };
}

// Show missing: a collection's movies the Library lacks, under its heading; only = the headings and those movies.
export const readMissing = (v: string | null): 'off' | 'on' | 'only' => (v === 'on' || v === 'only' ? v : 'off');

/** The view the address asks for (?layout=), else saved: the view picked last on this page, saved to the account so every device opens on it. Rows is the view everyone starts on; a view picked before that default was set is not carried over. */
export function readLibraryView(asked: string | null, saved: () => unknown): View {
	if (asked === 'rows') return 'rows';
	if (asked === 'list' || asked === 'table' || asked === 'banners') return 'table';
	if (asked === 'grid' || asked === 'posters') return 'posters';
	if (asked === 'overview') return 'overview';
	const v = saved();
	return v === 'posters' || v === 'overview' || v === 'table' ? v : 'rows';
}

/** The Library address for what is chosen now; defaults stay out of it, and the old layout word goes. */
export function libraryAddress(from: { href: string }, s: { kind: Kind; filter: FilterState; q: string; sort: { key: SortKey; dir: SortDir }; groupSets: boolean; missingMode: 'off' | 'on' | 'only' }): URL {
	const { kind, filter, q, sort, groupSets, missingMode } = s;
	const url = new URL(from.href);
	const set = (k: string, v: string | null) => (v ? url.searchParams.set(k, v) : url.searchParams.delete(k));
	set('kind', kind === 'all' ? null : kind);
	set('show', filter.status === 'all' ? null : filter.status);
	set('kept', filter.kept === 'any' ? null : filter.kept);
	set('requester', filter.asker === 'anyone' ? null : filter.asker);
	set('series', filter.series ? String(filter.series) : null);
	set('folder', filter.folder ? String(filter.folder) : null);
	set('codec', filter.codec || null);
	set('resolution', filter.resolution ? String(filter.resolution) : null);
	set('subs', filter.subs ? 'missing' : null);
	set('watched', filter.watched ? 'anyone' : null);
	set('mine', filter.mine ? '1' : null);
	set('copies', filter.copies ? '1' : null);
	set('length', filter.length ? 'off' : null);
	set('q', q || null);
	const d = defaultSort(kind === 'all' ? 'all' : kind);
	set('sort', sort.key === d.key ? null : sort.key);
	set('dir', sort.dir === (sort.key === d.key ? d.dir : startDir(sort.key)) ? null : sort.dir);
	set('group', groupSets ? 'series' : null);
	set('missing', groupSets && missingMode !== 'off' ? missingMode : null);
	url.searchParams.delete('layout');
	return url;
}
