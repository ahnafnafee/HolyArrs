// History: the address it reads, the "who did it" filter, a row's step and extra piece, and the actions a row's details offer.
import { shownPerson } from '#lib/core/plain.ts';
import { t as say, lang, appLocale } from '#lib/core/i18n/i18n.svelte.ts';
import { readFilter, type HistoryRow } from './history.ts';
import { fineCheck, historyTabs, tabKinds } from './history-tabs.ts';
import { cap, episodeBits, missingLine, plainWhy, resolutionOf, withNote } from './history-lines.ts';
import type { Verb } from './history-kinds.ts';
import { serverWords } from '#lib/core/i18n/server-words.ts';
import { bytes } from '../core/format.ts';
import type { EventRecord } from '../core/types.ts';

const W = (en: string) => say('downloads.hk.' + en.replace(/[^A-Za-z0-9 ]/g, ' ').trim().split(/\s+/).map((x, i) => (i ? x[0].toUpperCase() + x.slice(1) : x[0].toLowerCase() + x.slice(1))).join(''));

/** Who made an Event happen, as the Filter offers it. */
export type Who = '' | 'me' | 'people' | 'ai' | 'holyarrs';
export const whoLabels: Record<Who, string> = {
	get [''](){ return say('downloads.hs.who.all'); },
	get me() { return say('downloads.hs.who.me'); },
	get people() { return say('downloads.hs.who.people'); },
	get ai() { return say('downloads.hs.who.ai'); },
	holyarrs: 'HolyArrs'
};

export function whoOf(v: string | null): Who {
	return v === 'me' || v === 'people' || v === 'ai' || v === 'holyarrs' ? v : '';
}

/** Keeps an Event made by the picked kind of actor. */
export function whoMatches(e: Pick<EventRecord, 'Actor'>, who: Who, me?: number): boolean {
	const user = e.Actor?.kind === 'user';
	if (who === 'me') return user && e.Actor?.id != null && e.Actor.id === me;
	if (who === 'people') return user;
	// An AI app acts with a member's key, so it is neither the member nor HolyArrs on its own.
	if (who === 'ai') return e.Actor?.kind === 'ai';
	if (who === 'holyarrs') return !user && e.Actor?.kind !== 'ai';
	return true;
}

type Params = { get(name: string): string | null; toString(): string };

/** The address for a change, dropping empty values. */
export function dirQuery(params: Params, change: Record<string, string | number | undefined>): string {
	const q = new URLSearchParams(params.toString());
	for (const [k, v] of Object.entries(change)) {
		if (v === undefined || v === '' || v === 0) q.delete(k);
		else q.set(k, String(v));
	}
	q.delete('offset');
	const s = q.toString();
	return s ? '?' + s : '';
}

const str = (v: unknown) => (typeof v === 'string' ? v : '');
const num = (v: unknown) => (typeof v === 'number' && Number.isFinite(v) ? v : 0);
const first = (row: HistoryRow, read: (d: Record<string, unknown>) => string) => {
	for (const e of row.events) {
		const v = read(e.Data ?? {});
		if (v) return v;
	}
	return '';
};

/** A table cell for one row; '' when the Events did not keep it. */
export function releaseOf(row: HistoryRow): string {
	return first(row, (d) => str(d.release));
}
export function qualityOf(row: HistoryRow): string {
	return first(row, (d) => str(d.quality)) || resolutionOf(releaseOf(row));
}
export function sizeOf(row: HistoryRow): number {
	for (const e of row.events) {
		const d = e.Data ?? {};
		const n = num(d.size_bytes) || num(d.size) || num(d.bytes);
		if (n > 0) return n;
	}
	return 0;
}
export const sizeText = (row: HistoryRow) => (sizeOf(row) ? bytes(sizeOf(row)) : '');
/** The episode ("S04 E12 Name", as the details show it) or album a row is about. */
export function partOf(row: HistoryRow): string {
	return episodeBits(row.head.episode).join(' · ') || first(row, (d) => str(d.album)) || '';
}

/* The History search: a search bar, a Filter with steps, type, who and dates, and a chip per active filter. Routine work (searches, refreshes, scans) is left out. */

/** A step of a download's life as the Filter offers it, with the Event kinds it covers. */
/** Problems that wait on a person get their own step (Needs you), so Failed means what actually went wrong. */
const decideKinds = ['needs_decision', 'stopped_looking'];
/** The steps the Filter offers, one past-tense verb each: download steps first, in the order Sonarr and Radarr show them, then asks and the Library (stepBreak), System last. */
export const searchSteps: { key: string; label: string; kinds: string[] }[] = [
	{ key: 'sent', get label() { return W('Sent'); }, kinds: ['release_chosen', 'release_chosen_by_hand', 'download_sent', 'download_queued'] },
	{ key: 'downloaded', get label() { return W('Downloaded'); }, kinds: ['download_finished', 'download_seeding'] },
	{ key: 'imported', get label() { return W('Imported'); }, kinds: ['import_done', 'import_partly_done', 'adopted', 'media_server_told'] },
	{ key: 'upgraded', get label() { return W('Upgraded'); }, kinds: ['file_replaced'] },
	{ key: 'renamed', get label() { return W('Renamed'); }, kinds: ['renamed', 'rename_planned'] },
	{ key: 'deleted', get label() { return W('Deleted'); }, kinds: ['title_removed', 'episodes_removed', 'movie_file_removed', 'file_held', 'holding_cleaned'] },
	{ key: 'declined', get label() { return W('Turned down'); }, kinds: ['ask_turned_down', 'release_turned_down', 'ai_ask_turned_down', 'subtitle_turned_down'] },
	{ key: 'failed', get label() { return W('Failed'); }, kinds: (tabKinds('problems') ?? []).filter((k) => !decideKinds.includes(k)) },
	{ key: 'stalled', get label() { return W('Stalled'); }, kinds: ['download_stalled'] },
	{ key: 'asked', get label() { return W('Asked'); }, kinds: ['ask_made', 'ai_ask_made'] },
	{ key: 'approved', get label() { return W('Approved'); }, kinds: ['ask_approved', 'ai_ask_approved'] },
	{ key: 'added', get label() { return W('Added'); }, kinds: ['title_added', 'list_synced', 'version_changed', 'gate_opened'] },
	// Subtitled counts only a subtitle file written beside the video; searches that found nothing keep their own word.
	{ key: 'subtitles', get label() { return W('Subtitled'); }, kinds: ['subtitle_saved', 'subtitle_upgraded', 'subtitle_synced', 'subtitle_sync_undone', 'subtitle_translated', 'subtitle_cleaned'] },
	{ key: 'reported', get label() { return W('Reported'); }, kinds: ['report_*'] },
	{ key: 'decide', get label() { return W('Needs you'); }, kinds: decideKinds },
	{ key: 'system', get label() { return W('System'); }, kinds: tabKinds('changes', 'system') ?? [] }
];
/** Where the second block of steps (asks and the Library) starts. */
export const stepBreak = searchSteps.findIndex((s) => s.key === 'asked');
/** Steps merged into others; old links still pick the step they became. */
const mergedSteps: Record<string, string> = { out: 'added', chosen: 'sent', media: 'imported' };

/** Every kind but routine work: what the search shows with no step picked. */
export const nonRoutineKinds = historyTabs.filter((t) => t.key !== 'routine').flatMap((t) => t.subs.flatMap((s) => s.kinds));

/** What the picked steps ask the server for; every kind but routine when none is picked, plus the searches and feed checks that say which Sources they left out (":noted"). */
export function stepKinds(steps: string[]): string[] {
	const picked = searchSteps.filter((s) => steps.includes(s.key));
	return picked.length ? [...new Set(picked.flatMap((s) => s.kinds))] : [...nonRoutineKinds, 'search_done:noted', 'feed_checked:noted'];
}

export type MediaType = '' | 'movies' | 'shows' | 'music';
export const typeLabels: Record<Exclude<MediaType, ''>, string> = {
	get movies() { return say('downloads.kind.movies'); },
	get shows() { return say('downloads.hs.shows'); },
	get music() { return say('downloads.kind.music'); }
};

/** Keeps an Event about a title of the picked type (movie, show, artist or album). */
export function typeMatches(kind: string | undefined, type: MediaType): boolean {
	if (!type) return true;
	if (type === 'movies') return kind === 'movie';
	if (type === 'shows') return kind === 'show';
	return kind === 'artist' || kind === 'album' || kind === 'music';
}

/** Keeps an Event whose title, summary, episode, source, release, list or person holds the text. */
export function textMatches(e: EventRecord, q: string, people?: Map<number, string>): boolean {
	const t = q.trim().toLowerCase();
	if (!t) return true;
	const d = e.Data ?? {};
	const who = e.Actor?.kind === 'user' ? (e.Actor.id != null ? people?.get(e.Actor.id) : '') || shownPerson(e.actor_name) : '';
	return [e.title_name, e.Summary, e.episode, who, str(d.source_name), str(d.indexer), str(d.source), str(d.release), str(d.client), str(d.list_name)].some((v) => v?.toLowerCase().includes(t));
}

/** Everything the Search view reads from the address. */
export interface SearchState {
	q: string;
	steps: string[];
	type: MediaType;
	who: Who;
	from?: string;
	to?: string;
}

export function readSearch(params: Params): SearchState {
	const f = readFilter(params);
	const steps = [...new Set((params.get('step') ?? '').split(',').map((k) => mergedSteps[k] ?? k))].filter((k) => searchSteps.some((s) => s.key === k));
	const t = params.get('type');
	const type: MediaType = t === 'movies' || t === 'shows' || t === 'music' ? t : '';
	return { q: params.get('q') ?? '', steps, type, who: whoOf(params.get('who')), from: f.from, to: f.to };
}

/** The ?step= value with one step switched on or off. */
export function toggleStep(steps: string[], key: string): string {
	return (steps.includes(key) ? steps.filter((s) => s !== key) : [...steps, key]).join(',');
}

/** A date as the viewer's calendar has it, the way the date inputs write it. */
const day = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;

/** A span back from now ('' is All time), or Custom (From and To). */
export const whenSpans: { days: number; label: string }[] = [
	{ days: 0, get label() { return say('downloads.hs.allTime'); } },
	{ days: 1, get label() { return say('downloads.hs.24h'); } },
	{ days: 7, get label() { return say('downloads.hs.days', { n: 7 }); } },
	{ days: 30, get label() { return say('downloads.hs.days', { n: 30 }); } }
];
/** The From date for a span back from now. */
export const whenFrom = (days: number, now = new Date()) => day(new Date(now.getTime() - days * 86400000));
/** The When choice the address holds: a span's days, 0 for All time, or 'custom'. */
export function whenOf(from?: string, to?: string, now = new Date()): number | 'custom' {
	if (!from && !to) return 0;
	if (from && !to) for (const w of whenSpans) if (w.days && from === whenFrom(w.days, now)) return w.days;
	return 'custom';
}

/** Names a date range ("7 days" when it runs from 7 days ago to now). */
export function dateLabel(from?: string, to?: string, now = new Date()): string {
	if (from && !to) {
		for (const n of [1, 7, 30, 90]) {
			if (from === day(new Date(now.getTime() - n * 86400000))) return n === 1 ? say('downloads.hs.24h') : say('downloads.hs.days', { n });
		}
		return say('downloads.hs.from', { date: from });
	}
	if (from && to) return say('downloads.hs.fromTo', { from, to });
	return to ? say('downloads.hs.until', { date: to }) : '';
}

/** One removable chip: its label and the address change that clears it. */
export interface Chip {
	key: string;
	label: string;
	change: Record<string, string | undefined>;
}

/** A chip per active filter; the search text has its own box. */
export function searchChips(s: SearchState, now = new Date()): Chip[] {
	const out: Chip[] = [];
	for (const st of searchSteps) if (s.steps.includes(st.key)) out.push({ key: 'step.' + st.key, label: st.label, change: { step: toggleStep(s.steps, st.key) } });
	if (s.type) out.push({ key: 'type', label: typeLabels[s.type], change: { type: undefined } });
	if (s.who) out.push({ key: 'who', label: whoLabels[s.who], change: { who: undefined } });
	if (s.from || s.to) out.push({ key: 'date', label: dateLabel(s.from, s.to, now), change: { from: undefined, to: undefined } });
	return out;
}

export const clearChips = { step: undefined, type: undefined, who: undefined, from: undefined, to: undefined, source: undefined };

/* The Search row: the step in plain words, then at most one extra piece. */

/** What a row's step is: its word, icon and whether it went wrong. */
export interface RowStep {
	label: string;
	icon: 'wish' | 'check' | 'declined' | 'plus' | 'calendarDay' | 'search' | 'upload' | 'download' | 'folder' | 'copy' | 'subtitle' | 'tv' | 'sparkle' | 'trash' | 'x' | 'alert' | 'info';
	failed: boolean;
	/** It waits for a choice: counted with the failed ones, shown in amber. */
	needs?: boolean;
}
const problemKinds = new Set(tabKinds('problems') ?? []);
/** Whether a kind is one of the Problems tab's kinds. */
export function isProblem(kind: string): boolean {
	return problemKinds.has(kind) || [...problemKinds].some((k) => k.endsWith('*') && kind.startsWith(k.slice(0, -1)));
}
const kindStep: [RegExp, Omit<RowStep, 'failed'>][] = [
	[/^(ai_)?ask_made$/, { get label() { return W('Asked'); }, icon: 'wish' }],
	[/^(ai_)?ask_approved$/, { get label() { return W('Approved'); }, icon: 'check' }],
	[/^(ask|release|ai_ask|subtitle)_turned_down$/, { get label() { return W('Turned down'); }, icon: 'declined' }],
	[/^report_(made|reopened)$/, { get label() { return W('Reported'); }, icon: 'alert' }],
	[/^(report_fixed|health_recovered|file_back)$/, { get label() { return W('Fixed'); }, icon: 'check' }],
	[/^(title_added|list_synced|version_changed)$/, { get label() { return W('Added'); }, icon: 'plus' }],
	[/^gate_opened$/, { get label() { return W('Out now'); }, icon: 'calendarDay' }],
	[/^release_chosen(_by_hand)?$/, { get label() { return W('Chosen'); }, icon: 'upload' }],
	[/^download_(sent|queued)$/, { get label() { return W('Sent'); }, icon: 'upload' }],
	[/^download_(downloading|stalled|paused)$/, { get label() { return W('Downloading'); }, icon: 'download' }],
	[/^download_(finished|seeding)$/, { get label() { return W('Downloaded'); }, icon: 'download' }],
	[/^(import_done|import_partly_done|adopted)$/, { get label() { return W('Imported'); }, icon: 'folder' }],
	[/^(renamed|rename_planned)$/, { get label() { return W('Renamed'); }, icon: 'copy' }],
	[/^subtitle_none_good_enough$/, { get label() { return W('None passed'); }, icon: 'search' }],
	[/^subtitle_held$/, { get label() { return W('Held'); }, icon: 'folder' }],
	[/^subtitle_/, { get label() { return W('Subtitles'); }, icon: 'subtitle' }],
	[/^media_server_told$/, { get label() { return W('In media server'); }, icon: 'tv' }],
	[/^file_replaced$/, { get label() { return W('Upgraded'); }, icon: 'sparkle' }],
	[/^(title_removed|episodes_removed|movie_file_removed|file_held|holding_cleaned|download_removed)$/, { get label() { return W('Deleted'); }, icon: 'trash' }],
	[/^(signed_in|sign_in_failed|signed_out|api_key_created|api_key_deleted|settings_changed|secrets_imported|account_changed|backup_used|file_saved)$/, { get label() { return W('System'); }, icon: 'info' }]
];
/** Names a row's newest step; a folded download reads its furthest step. */
export function rowStep(row: HistoryRow, fallback = ''): RowStep {
	const kinds = row.events.map((e) => e.Kind);
	const imported = row.steps.length ? kinds.indexOf('import_done') : -1;
	// A successful retry settles earlier download/import failures, which remain in the details.
	const bad = row.events.find((e, i) => isProblem(e.Kind) && !fineCheck(e) &&
		(imported < 0 || i < imported || !/^(download_(failed|vanished)|import_(failed|rejected)|file_hold_failed|free_space_low|needs_decision)$/.test(e.Kind)))?.Kind;
	// Low space and a check's warning stay under the Filter's Failed but read Warning, as on the Health page, never Failed (#1554).
	// A paused subtitle site waits and comes back on its own.
	if (bad === 'subtitle_site_paused' && row.steps.length === 0) return { label: W('Paused'), icon: 'alert', failed: false };
	if (bad && row.steps.length === 0 && (bad === 'free_space_low' || (bad === 'health_broken' && row.head.Data?.state === 'warning'))) return { label: say('downloads.hl.tag.warning'), icon: 'alert', failed: false };
	if (bad || row.steps.some((s) => s.state === 'failed')) return { label: bad === 'needs_decision' ? W('Needs you') : W('Failed'), icon: bad === 'needs_decision' ? 'alert' : 'x', failed: true, ...(bad === 'needs_decision' && { needs: true }) };
	const pick = row.steps.length ? (kinds.includes('file_replaced') ? 'file_replaced' : kinds.find((k) => /^import_/.test(k)) ?? kinds.find((k) => /^download_(finished|seeding)$/.test(k)) ?? row.head.Kind) : row.head.Kind;
	// Taken off Downloads and left in the download app: nothing was deleted (#3360).
	if (pick === 'download_removed' && row.head.Data?.left === true) return { label: say('downloads.hl.leftThere'), icon: 'info', failed: false };
	const hit = kindStep.find(([re]) => re.test(pick));
	return hit ? { ...hit[1], failed: false } : { label: fallback || W('Changed'), icon: 'info', failed: false };
}
/** The extra piece after a row's step: who for asks and adds, quality when chosen or sent, size when imported, old → new quality when upgraded, language for subtitles, otherwise the reason. */
export function rowExtra(row: HistoryRow, step: RowStep, who: (e: EventRecord) => string = () => '', line = ''): string {
	const extra = withNote(extraOf(row, step, who) || (row.head.TitleID ? '' : line), row);
	// A past download an import brought from Sonarr or Radarr says so ("7.5 GB · From Radarr").
	const app = String(row.head.Data?.moved_from ?? '');
	return app ? [extra, say('downloads.hl.fromApp', { app })].filter(Boolean).join(' · ') : extra;
}
/** A row's step as the mark its details show, so both name the same step. */
export function stepVerb(row: HistoryRow, tag: Verb): Verb {
	const s = rowStep(row, tag.word);
	return { word: s.label, icon: s.icon, tone: s.failed ? 'fail' : tag.tone };
}

/** The Filter's step a kind belongs to (key and word), or undefined for routine work. */
export function filterStep(kind: string): { key: string; label: string } | undefined {
	return searchSteps.find((st) => st.kinds.some((k) => (k.endsWith('*') ? kind.startsWith(k.slice(0, -1)) : k === kind)));
}

/** Row words that only repeat the Filter's mark ("Subtitles" under Subtitled); a row never shows them twice. */
export const sameWords = { has: (w: string) => ['Chosen', 'Subtitles', 'In media server', 'Reported problems'].some((x) => W(x) === w) };
/** Row words the Filter calls by another name (merged steps). */
const filterWordOf = (w: string): string | undefined => ({ 'Out now': 'Added', Chosen: 'Sent', Subtitles: 'Subtitled', 'In media server': 'Imported', 'Reported problems': 'Reported' } as Record<string, string>)[['Out now', 'Chosen', 'Subtitles', 'In media server', 'Reported problems'].find((x) => W(x) === w) ?? ''] ? W(({ 'Out now': 'Added', Chosen: 'Sent', Subtitles: 'Subtitled', 'In media server': 'Imported', 'Reported problems': 'Reported' } as Record<string, string>)[['Out now', 'Chosen', 'Subtitles', 'In media server', 'Reported problems'].find((x) => W(x) === w) ?? '']) : undefined;
/** A row's step mark in the Filter's words: its furthest step, Failed when any step failed, renamed where the Filter merged it ("Out now" is Added). */
export function filterVerb(row: HistoryRow, tag: Verb): Verb {
	const v = stepVerb(row, tag);
	if (v.tone === 'fail' || row.head.Data?.left === true) return v;
	const word = filterWordOf(v.word) ?? v.word;
	if (searchSteps.some((st) => st.label === word)) return { ...v, word };
	// A row word the Filter has no step for ("Fixed" on a report) takes the step its Event belongs to, unless it is a failure.
	const st = filterStep(row.head.Kind);
	return { ...v, word: st && st.key !== 'failed' ? st.label : word };
}
/** A failure's short words when it kept no reason. */
const failedWords: Record<string, string> = {
	get download_vanished() { return say('downloads.hs.disappeared'); },
	get file_hold_failed() { return say('downloads.hl.holdFailed'); }
};
function extraOf(row: HistoryRow, step: RowStep, who: (e: EventRecord) => string): string {
	if (step.failed) {
		if (row.head.Kind === 'download_not_removed') return (row.head.Summary && serverWords(row.head.Summary.trim())) || say('downloads.hl.notRemoved');
		for (const e of row.events) {
			const d = e.Data ?? {};
			const why = str(d.reason) || str(d.error) || str(d.message);
			if (why) {
				return cap(plainWhy(why));
			}
		}
		const at = row.steps.find((x) => x.state === 'failed')?.key;
		if (row.head.Kind === 'file_missing') return missingLine(row.head);
		return failedWords[row.head.Kind] ?? (at === 'imported' || /^import_(failed|rejected)$/.test(row.head.Kind) ? say('downloads.hl.nothingPlaced') : at ? say('downloads.hl.dlFailed') : '');
	}
	switch (step.label) {
		case W('Asked'): {
			const d = row.head.Data ?? {};
			return [who(row.head), cap(str(d.albums) || str(d.seasons))].filter(Boolean).join(' · ');
		}
		case W('Approved'):
		case W('Turned down'): return who(row.head);
		case W('Added'): return who(row.head) || (str(row.head.Data?.why_added) === 'list' && str(row.head.Data?.list_name) ? say('downloads.hp.fromListNamed', { list: str(row.head.Data?.list_name) }) : '');
		case W('Chosen'):
		case W('Sent'): return qualityOf(row);
		case W('Upgraded'): {
			const was = first(row, (d) => str(d.old_quality));
			const now = first(row, (d) => str(d.new_quality));
			return was && now ? `${was} → ${now}` : qualityOf(row);
		}
		// Found on disk keeps no size; show what was found instead ("45 tracks · 4 albums").
		case W('Imported'): {
			if (sizeText(row)) return sizeText(row);
			const d = row.head.Data ?? {};
			const files = num(d.files), albums = num(d.albums);
			return row.head.Kind === 'adopted' && files ? [say(`downloads.hl.pl.${albums ? 'track' : 'file'}.${files === 1 ? 'one' : 'other'}`, { count: files }), albums && say(`downloads.hl.pl.album.${albums === 1 ? 'one' : 'other'}`, { count: albums })].filter(Boolean).join(' · ') : '';
		}
		case W('Subtitles'): return first(row, (d) => str(d.language));
		case W('Reported'): return row.head.Kind === 'report_reopened' ? say('downloads.hp.openedAgain') : '';
	}
	return '';
}
/** Short relative time: "now", "2m", "3h", "Yesterday", then the date. */
export function agoShort(at: string, now = new Date()): string {
	const t = new Date(at);
	const s = Math.max(0, (now.getTime() - t.getTime()) / 1000);
	if (s < 60) return say('alerts.time.now');
	if (s < 3600) return say('alerts.time.minutes', { n: Math.floor(s / 60) });
	const y = new Date(now);
	y.setDate(y.getDate() - 1);
	if (t.toDateString() === now.toDateString()) return say('alerts.time.hours', { n: Math.floor(s / 3600) });
	if (t.toDateString() === y.toDateString()) return say('downloads.day.yesterday');
	return t.toLocaleDateString(appLocale('en-US'), { month: 'short', day: 'numeric', ...(t.getFullYear() !== now.getFullYear() ? { year: 'numeric' } : {}) });
}

const routineKinds = new Set(tabKinds('routine') ?? []);
/** Whether a kind is background routine work (feed checks, searches, refreshes, scans). */
export function isRoutine(kind: string): boolean {
	return routineKinds.has(kind) || [...routineKinds].some((k) => k.endsWith('*') && kind.startsWith(k.slice(0, -1)));
}

const findKind = /^(release_chosen(_by_hand)?|download_\w+|import_\w+|file_replaced)$/;
/** Drops the member's ask row that an AI app's action also wrote (ask_made beside ai_ask_made for the same ask), so one AI ask is one row credited to the app. */
export function dropAiTwins(events: EventRecord[]): EventRecord[] {
	const twins = new Set<string>();
	for (const e of events) {
		const id = e.Data?.ask_id;
		if (e.Kind.startsWith('ai_ask_') && typeof id === 'number') twins.add(`${e.Kind.slice(3)}:${id}`);
	}
	if (!twins.size) return events;
	return events.filter((e) => !(e.Actor?.kind === 'user' && typeof e.Data?.ask_id === 'number' && twins.has(`${e.Kind}:${e.Data.ask_id}`)));
}

/** The row is about an actual release (a release name or a download id), so another one can be looked for. */
export function canFind(row: HistoryRow): boolean {
	// Only the remove from the Downloader was refused: the download itself was fine.
	const bad = row.events.filter((e) => isProblem(e.Kind));
	if (bad.length && bad.every((e) => e.Kind === 'download_not_removed')) return false;
	return row.events.some((e) => {
		if (!findKind.test(e.Kind)) return false;
		const d = e.Data ?? {};
		return !!str(d.release) || e.DownloadID != null || typeof d.download_id === 'number';
	});
}

/** The release to block, its Slot and its title for "Find another"; null when the Events did not keep them. */
export function findTarget(row: HistoryRow): { releaseId: number; slotId: number; titleId: number } | null {
	for (const e of row.events) {
		if (!findKind.test(e.Kind)) continue;
		const releaseId = num(e.Data?.release_id);
		const titleId = e.TitleID ?? row.head.TitleID ?? 0;
		if (releaseId > 0 && titleId > 0) return { releaseId, slotId: e.SlotID ?? row.head.SlotID ?? 0, titleId };
	}
	return null;
}

/** A place a row's details lead to. */
export interface GoLink {
	key: 'plan' | 'title' | 'downloads' | 'requests' | 'reports' | 'deleted';
	label: string;
	href: string;
}
/** The import plan for a decision, the title page, Downloads for releases and downloads (opening the download if known), Requests for asks, Problems for reports, and Recently deleted for a replaced or deleted copy. */
export function rowLinks(row: HistoryRow, titleHref?: string): GoLink[] {
	const out: GoLink[] = [];
	// A removed download leaves the Downloads list, so opening it by id would go nowhere.
	const left = /^(download_removed|download_not_removed)$/.test(row.head.Kind) && row.head.Data?.state === 'cleaned';
	const decide = row.events.find((e) => e.Kind === 'needs_decision');
	if (decide) {
		const slot = decide.SlotID ?? 0;
		const id = decide.DownloadID ?? (typeof decide.Data?.download_id === 'number' ? decide.Data.download_id : 0);
		out.push({ key: 'plan', get label() { return W('Import plan'); }, href: slot ? `/downloads?slot=${slot}` : id ? (left ? '/downloads' : `/downloads?open=${id}`) : '/downloads' });
	}
	if (titleHref) out.push({ key: 'title', get label() { return W('Title page'); }, href: titleHref });
	// A copy that was replaced or deleted waits in Recently deleted, shown for its title.
	const held = row.events.find((e) => (e.Kind === 'file_replaced' || e.Kind === 'file_held') && e.Data?.deleted !== true);
	if (held) out.push({ key: 'deleted', get label() { return W('Recently deleted'); }, href: held.TitleID ? `/library/deleted?title=${held.TitleID}` : '/library/deleted' });
	const dl = row.events.map((e) => e.DownloadID ?? (typeof e.Data?.download_id === 'number' ? e.Data.download_id : null)).find((v) => v != null);
	// Only rows about a release or a download lead to Downloads; a sign-in does not.
	if (dl != null || row.events.some((e) => findKind.test(e.Kind))) out.push({ key: 'downloads', get label() { return W('Downloads'); }, href: dl != null && !left ? `/downloads?open=${dl}` : '/downloads' });
	const ask = row.events.map((e) => (typeof e.Data?.ask_id === 'number' ? e.Data.ask_id : null)).find((v) => v != null);
	if (row.events.some((e) => /^(ai_)?ask_/.test(e.Kind))) out.push({ key: 'requests', get label() { return W('Requests'); }, href: ask ? `/requests?ask=${ask}` : '/requests' });
	if (row.events.some((e) => /^report_/.test(e.Kind))) out.push({ key: 'reports', get label() { return W('Problems'); }, href: '/requests/reports?show=all' });
	return out;
}
