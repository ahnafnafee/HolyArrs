// Library page filters, kinds, title search and poster status.

import type { TitleView } from '../core/types.ts';
import type { StatusKind } from '#lib/ui/StatusPill.svelte';
import { audienceStatus, factsOf, titleStatus, type Audience, type TitleStatus } from '#lib/ui/title-status.ts';
import { libraryState } from './library-state.ts';
import { unit } from './organise.ts';
import { t as tr } from '../core/i18n/i18n.svelte.ts';

export type Filter = 'all' | 'missing' | 'gaps' | 'file_missing' | 'not_out_yet' | 'better' | 'have';

export type Kind = 'all' | 'movie' | 'show' | 'artist';

export interface AddChoices {
	release_gate: string;
}

export interface SecondVersion {
	label: string;
	pick_rules_id: number;
	library_folder_id: number;
}

// A [value, label] choice whose label reads its words when used, so it follows the language.
function pair<V extends string>(value: V, key: string): [V, string] {
	const row = [value, ''] as [V, string];
	Object.defineProperty(row, 1, { get: () => tr(key), enumerable: true });
	return row;
}

// Filter chips and their labels.
export const filters: [Filter, string][] = [
	pair('all', 'mediafiles.filter.all'),
	pair('missing', 'mediafiles.filter.missing'),
	pair('gaps', 'mediafiles.filter.gaps'),
	pair('file_missing', 'mediafiles.filter.fileMissing'),
	pair('not_out_yet', 'mediafiles.filter.upcoming'),
	pair('better', 'shows.list.belowGoodEnough'),
	pair('have', 'mediafiles.filter.have')
];

// Slot states that count as owned.
const haveStates = ['in_library', 'better_wanted'];

// Slot states that count as still missing, because the file is not there yet.
const busyStates = ['searching', 'held', 'chosen', 'downloading', 'stalled', 'failed', 'importing', 'needs_a_decision', 'rejected'];

export const kinds: [Kind, string][] = [
	pair('all', 'mediafiles.kinds.all'),
	pair('movie', 'mediafiles.kinds.movie'),
	pair('show', 'mediafiles.kinds.show'),
	pair('artist', 'mediafiles.kinds.artist')
];

// Browser storage key for the Add form choices.
const key = 'holyarrs.add-choices';

export const letters = [...'ABCDEFGHIJKLMNOPQRSTUVWXYZ', '#'];

// The status each filter already implies, so the poster only shows what is different.
const viewDefault: Record<Filter, StatusKind[]> = {
	all: ['in_library'],
	have: ['in_library'],
	missing: ['missing'],
	gaps: ['missing'],
	file_missing: [],
	not_out_yet: ['coming_soon'],
	better: ['in_library']
};

export function ofKind(t: Pick<TitleView, 'kind'>, k: Kind): boolean {
	return k === 'all' || t.kind === k;
}

type FileSlot = { state?: string; file_missing?: boolean; file?: Record<string, any> | null } | null | undefined;
const lost = (s: FileSlot) => !!s?.file_missing || s?.file?.State === 'missing';

// Whether a Slot holds a file that is there: it can be saved, and its quality is the one you have.
export const fileHere = (s: FileSlot): boolean => !!s?.file && !lost(s);

// Whether a Slot's file is recorded as missing, with nothing on the way to replace it.
export function fileGone(s: FileSlot): boolean {
	if (!s || !lost(s)) return false;
	return !['chosen', 'searching', 'downloading', 'stalled', 'importing', 'failed', 'needs_a_decision'].includes(s.state ?? '');
}

// Shows and artists use their totals; movies read their slots, only those of the given Versions when set (a Library folder's).
export function filterStatuses(t: TitleView, versions?: Set<number>): Record<Filter, boolean> {
	const status = { all: true, missing: false, gaps: false, file_missing: false, not_out_yet: false, better: false, have: false };
	if (t.kind === 'show' || t.kind === 'artist') {
		const totals = t.kind === 'show' ? t.show : t.artist;
		if (totals) {
			status.have = totals.in_library > 0;
			status.file_missing = !!totals.file_missing;
			status.better = totals.better_wanted > 0;
			status.not_out_yet = totals.not_out_yet > 0;
			status.missing = totals.missing > 0;
			status.gaps = t.kind === 'show' && (t.show?.gaps ?? 0) > 0;
		}
		return status;
	}
	for (const slot of t.slots) {
		if (versions && !versions.has(slot.version_id)) continue;
		status.have ||= haveStates.includes(slot.state) && !lost(slot);
		status.better ||= slot.state === 'better_wanted';
		status.not_out_yet ||= slot.state === 'not_out_yet';
		status.missing ||= slot.state === 'wanted' || busyStates.includes(slot.state);
		status.file_missing ||= slot.file?.State === 'missing';
	}
	return status;
}

export function matches(t: TitleView, f: Filter, versions?: Set<number>): boolean {
	return f === 'all' || filterStatuses(t, versions)[f];
}

export function counts(ts: TitleView[]): Record<Filter, number> {
	const out = { all: 0, missing: 0, gaps: 0, file_missing: 0, not_out_yet: 0, better: 0, have: 0 };
	for (const t of ts) {
		const status = filterStatuses(t);
		for (const [f] of filters) if (status[f]) out[f]++;
	}
	return out;
}

export function byName(t: TitleView, q: string): boolean {
	const words = q.toLowerCase().split(/\s+/).filter(Boolean);
	const name = t.name.toLowerCase();
	return words.every((w) => name.includes(w) || String(t.year ?? '') === w);
}

// Caps the search text so a huge paste cannot reach the server.
export function titleQuery(q: string): string {
	return q.slice(0, 256).trim().split(/\s+/).filter(Boolean).slice(0, 16).join(' ');
}

// A title also matches when the server search found it by something other than its name.
export function matchesTitleQuery(t: TitleView, q: string, indexed: ReadonlySet<number>): boolean {
	return !q || byName(t, q) || indexed.has(t.id);
}

// Bad or missing storage gives no remembered choices.
export function loadChoices(store: Pick<Storage, 'getItem'> | undefined = globalThis.localStorage): Partial<AddChoices> {
	try {
		const v = JSON.parse(store?.getItem(key) ?? '{}');
		return v && typeof v === 'object' && typeof v.release_gate === 'string' ? { release_gate: v.release_gate } : {};
	} catch {
		return {};
	}
}

export function saveChoices(c: AddChoices, store: Pick<Storage, 'setItem'> | undefined = globalThis.localStorage) {
	try {
		store?.setItem(key, JSON.stringify(c));
	} catch {
	}
}

// Keeps the remembered id only while it is still offered.
export function pickId(remembered: number | undefined, offered: { id: number }[], fallback: number): number {
	return remembered && offered.some((o) => o.id === remembered) ? remembered : fallback;
}

// Guesses a 4K rules set and folder for the second version.
export function secondVersion(
	rules: { id: number; name: string; movie_folder_id?: number; show_folder_id?: number }[],
	folders: { id: number; label: string; path: string; kind?: string }[],
	mainFolder: number
): SecondVersion {
	const fourK = rules.find((r) => r.name.toLowerCase() === '4k') ?? rules.find((r) => /4k|2160|uhd/i.test(r.name));
	const folder = folders.find((f) => f.id !== mainFolder && /4k|2160|uhd/i.test(`${f.label} ${f.path}`));
	// The folder set on those rules comes before the guess by name.
	const set = fourK?.[folders[0]?.kind === 'show' ? 'show_folder_id' : 'movie_folder_id'];
	return { label: '4K', pick_rules_id: fourK?.id ?? rules[0]?.id ?? 0, library_folder_id: folders.find((f) => f.id === set)?.id ?? folder?.id ?? mainFolder };
}

// A Slot whose import was asked for again keeps the reason of its card while it imports; that reason is not shown meanwhile.
export const staleWhileImporting = (s: { state?: string; reason?: string | null }) => s.state === 'importing' && !!s.reason && s.reason !== 'importing';

// Release gate notes are left out; they are shown elsewhere.
export function slotNotes(slots: { state?: string; reason?: string | null }[]): string[] {
	return [...new Set(slots.filter((s) => !staleWhileImporting(s)).map((s) => s.reason ?? '').filter((r) => r && !r.startsWith('release gate:')))];
}

// Strips accents so a name starting with an accented letter files under its plain letter.
export function letterOf(name: string): string {
	const c = name.trim().normalize('NFD').replace(/[̀-ͯ]/g, '').charAt(0).toUpperCase();
	return c >= 'A' && c <= 'Z' ? c : '#';
}

export function firstOfLetter(ts: Pick<TitleView, 'id' | 'name'>[]): Map<string, number> {
	const out = new Map<string, number>();
	for (const t of ts) {
		const l = letterOf(t.name);
		if (!out.has(l)) out.set(l, t.id);
	}
	return out;
}

// Hides the chip when it just repeats the filter, unless it carries a number.
export function exceptionChip<T extends { kind: StatusKind; label: string }>(f: Filter, chip: T | null): T | null {
	if (!chip) return null;
	return viewDefault[f].includes(chip.kind) && !/\d/.test(chip.label) ? null : chip;
}

// Staff see the Library state; others see the audience status.
export function posterStatus(t: TitleView, who: Audience): TitleStatus | null {
	if (who === 'staff') {
		const ls = libraryState(t);
		return ls ? { kind: ls.pill, label: ls.label } : null;
	}
	const facts = factsOf(t);
	if (t.kind !== 'show' && t.kind !== 'artist') return titleStatus({ ...facts, titleKind: 'movie' }, who);
	const s = t.kind === 'show' ? t.show : t.artist;
	const titleKind = t.kind;
	if (!s) return null;
	if (s.missing > 0) {
		const st = audienceStatus('missing', who, { tracked: true, ask: facts.ask });
		return { kind: st.kind, label: `${st.label} · ${unit(t.kind === 'show' ? 'episode' : 'track', s.missing)}` };
	}
	if (s.in_library > 0 || s.not_out_yet > 0 || facts.ask) return titleStatus({ titleKind, tracked: true, ask: facts.ask, inLibrary: s.in_library > 0, comingSoon: s.not_out_yet > 0 }, who);
	return null;
}

// Episodes still wanted or busy: those kept up to date, or every one when unkept is set (specials only when kept).
export function missingEpisodes<E extends { season?: number; keep_up_to_date: boolean; air_date?: string; slots: { state: string }[] }>(eps: E[], unkept = false): E[] {
	// A wanted episode is missing only once it has aired, as the server counts it.
	const aired = (e: E) => !!e.air_date && Date.parse(e.air_date) <= Date.now();
	return eps.filter((e) => (e.keep_up_to_date || (unkept && e.season !== 0)) && e.slots.some((s) => (s.state === 'wanted' && aired(e)) || busyStates.includes(s.state)));
}

export type AddKind = 'movie' | 'show' | 'artist';
const addParts: Record<AddKind, string> = { movie: 'movies', show: 'shows', artist: 'music' };
const addSearch: Record<AddKind, string> = { movie: '/search?kind=movie', show: '/search?kind=show', artist: '/search?kind=music' };

/** The add buttons on an empty Library page: a kind's own page offers that kind; All offers every part that is on, movies first. */
export function emptyAdds(kind: Kind, partOff: (part: string) => boolean): { kind: AddKind; href: string }[] {
	const kinds: AddKind[] = kind === 'all' ? (['movie', 'show', 'artist'] as AddKind[]).filter((k) => !partOff(addParts[k])) : [kind];
	return kinds.map((k) => ({ kind: k, href: addSearch[k] }));
}
